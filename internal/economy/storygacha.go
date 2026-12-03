package economy

import (
	"errors"
	"fmt"
	"io/fs"
	"log"
	"math/rand/v2"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"cherry/data"
	"cherry/internal/httpx"
	"cherry/internal/itemcode"
	"cherry/internal/opdata"
	"cherry/internal/room"
	"cherry/internal/store"
)

// Story Gacha (home menu goSomewhere(storygacha), storygachaList, storygachaDetail). Cherry-made content: no original
// story survives, so data/storygacha.json holds a Cherry-written story and data/storygacha/ Cherry-drawn pictures.
// Client facts, from libgame.so (arm64, symbolised; research-CDE section C and its JSON key traces, 2026-12-03):
//
//	GET  storybook/list                  items[] of stStoryBookBannerInfo (the Story Book tab: stories already played)
//	GET  shop/storygacha/list            items[] of stStoryGachaBannerInfo (the shop banners)
//	GET  shop/storygacha/detail/<id>     stStoryGachaStoryInfo: the entry step (and the secret step once open)
//	GET  storybook/<id>/<stepId>         the same shape for one step the account has reached (a replay)
//	GET  shop/storygacha/items/<id>/<n>  result is an ARRAY of {selectedItemGroup, items[3]} rows (NaStroyGachaItemListPopup
//	                                     ::ParseData reads result.size() and each row's items; the cell reads up to three)
//	POST purchase/storygacha/coin        body storyGachaId, stepId, choiceId, price, coinUnit; the reply is parsed TWICE:
//	                                     by SetStoryInfo (the NEXT step, so the screen plays on) and by
//	                                     stStoryGachaStoryPurchaseInfo (the reward). Its storyGachaSecretStep.type "S"
//	                                     raises the secret-ending flag, so that key is sent only when the secret opens.
//
// Currency: Gems. The step's gachaType picks the price unit (stStoryGachaStoryStepInfo::ParseJson 0x2083738: "C" or
// "CASH" = Cash, "E" or "ECOIN" = event coin, anything else = Gems), and ReqStoryGachaPurchase 0x1be3fe0 then sends
// coinUnit "GEM" or "CASH". Cherry sends gachaType "GEM" and refuses any other coinUnit.
//
// Types the traces leave open (no getter seen) are sent as JSON ints for ids and counts and JSON bools for the *Yn and
// *Complete flags, the types the same parsers use for the neighbouring keys. Ids stay below 2^31: the client keeps
// them in 32-bit ints. Step `type` is "N" (choices follow), "E" (an ending: no choices) or "S" (secret); the client
// tells "E" and "S" from anything else (0x2083738). Which of those the client expects for an ending is 未確認.

// StoryGacha is data/storygacha.json (an operator file in the config folder replaces it). Strict JSON: unknown keys are
// an error. Cherry-made, not original game data.
//
//	stories  zero or more; with none the lists answer with no rows
type StoryGacha struct {
	opdata.Provenance
	Stories []StoryBook `json:"stories"`
}

// StoryText is one text in several languages, keyed zh-Hant, en, ja, ko, th. zh-Hant and en are required.
type StoryText map[string]string

// StoryBook is one story (one book, one gacha banner).
//
//	id             inside the Cherry block (CherryStoryFirst..Last); every id of the story is in it and unique
//	book_color     RED, PURPLE, GREEN or BLUE (the book cover)
//	title, desc    banner text
//	banner         a picture name in data/storygacha (440x640 PNG, the book cover's shape): the Story Book tab stretches
//	               it over the small book
//	list_banner    the Choose Story picture (640x640 PNG): the list stretches it to the width of its cell over the big
//	               book, so the art sits in the cover's gold frame (x 112-548, y 10-630) and the rest is transparent
//	bgm_item_code  the story's background music item code; "" = none
//	price          Gems per pull from a step with choices (what the client sends back)
//	secret_price   Gems per pull from the secret step
//	secret_endings different endings (steps with no choices) an account must reach before the secret step opens
//	steps          the first non-secret step is where every account starts; at most one secret step
//	pool           the reward items: weights are odds within the normal pool, or within the secret pool (secret: true)
type StoryBook struct {
	ID            int64           `json:"id"`
	BookColor     string          `json:"book_color"`
	Title         StoryText       `json:"title"`
	Desc          StoryText       `json:"desc"`
	Banner        string          `json:"banner"`
	ListBanner    string          `json:"list_banner"`
	BGMItemCode   string          `json:"bgm_item_code"`
	Price         int64           `json:"price"`
	SecretPrice   int64           `json:"secret_price"`
	SecretEndings int             `json:"secret_endings"`
	Steps         []StoryStep     `json:"steps"`
	Pool          []StoryPoolItem `json:"pool"`
}

// StoryStep is a run of scenes; its choices (0 to 2) are what a pull buys. A step with no choices is an ending.
type StoryStep struct {
	ID      int64         `json:"id"`
	Secret  bool          `json:"secret"`
	Scenes  []StoryScene  `json:"scenes"`
	Choices []StoryChoice `json:"choices"`
}

// StoryScene is one picture (a name in data/storygacha, 640x1380 PNG) with its text lines.
type StoryScene struct {
	ID    int64       `json:"id"`
	Image string      `json:"image"`
	Lines []StoryLine `json:"lines"`
}

// StoryLine is one line of text. speaker is omitted for narration; player marks the player's own line.
type StoryLine struct {
	Speaker StoryText `json:"speaker,omitempty"`
	Player  bool      `json:"player"`
	Text    StoryText `json:"text"`
}

// StoryChoice is one pull: the choice the player pays for. next is the step it leads to; 0 ends the story there.
type StoryChoice struct {
	ID   int64     `json:"id"`
	Text StoryText `json:"text"`
	Next int64     `json:"next"`
}

// StoryPoolItem is one reward: an Interior Shop item code (RU...).
type StoryPoolItem struct {
	Code   string `json:"code"`
	Weight int64  `json:"weight"`
	Secret bool   `json:"secret"`
}

var storyGachaFile = opdata.New("storygacha.json", data.StoryGachaJSON, checkStoryGacha, verifyStoryGacha)

// ActiveStoryGacha is the story file in use.
func ActiveStoryGacha() *StoryGacha { return storyGachaFile.Get() }

// The Cherry block of Story Gacha ids (stories, steps, scenes and choices share it). It stays below 2^31: the client
// reads every one of them as a 32-bit int.
const (
	CherryStoryFirst int64 = 1990000000
	CherryStoryLast  int64 = 1990000999
)

// storyRoll returns a uniform value in [0, n). Tests replace it with a scripted source.
var storyRoll = func(n int64) int64 { return rand.Int64N(n) }

var storyColors = []string{"RED", "PURPLE", "GREEN", "BLUE"}

// storyLangs are the language keys a text may carry (the client's Accept-Language, see storyLang).
var storyLangs = []string{"zh-Hant", "en", "ja", "ko", "th"}

func checkStoryText(t StoryText, what string) error {
	for lang, s := range t {
		if !slices.Contains(storyLangs, lang) {
			return fmt.Errorf("%s: language %q is not one of %s", what, lang, strings.Join(storyLangs, ", "))
		}
		if strings.TrimSpace(s) == "" || !httpx.SafeText(s) {
			return fmt.Errorf("%s: the %s text must be non-empty and keep the text shape rule", what, lang)
		}
	}
	for _, lang := range []string{"zh-Hant", "en"} {
		if t[lang] == "" {
			return fmt.Errorf("%s: needs a %s text", what, lang)
		}
	}
	return nil
}

func checkStoryGacha(g *StoryGacha) error {
	if err := g.CheckOrigin(opdata.OriginCherry); err != nil {
		return err
	}
	used := map[int64]bool{}
	for i := range g.Stories {
		if err := checkStoryBook(&g.Stories[i], used); err != nil {
			return fmt.Errorf("story %d: %w", g.Stories[i].ID, err)
		}
	}
	return nil
}

func checkStoryBook(b *StoryBook, used map[int64]bool) error {
	claim := func(kind string, id int64) error {
		if !inCherryBlock(id, CherryStoryFirst, CherryStoryLast) || used[id] {
			return fmt.Errorf("%s %d: id must be unique and inside the Cherry block %d-%d", kind, id, CherryStoryFirst, CherryStoryLast)
		}
		used[id] = true
		return nil
	}
	if err := claim("story", b.ID); err != nil {
		return err
	}
	if !slices.Contains(storyColors, b.BookColor) {
		return fmt.Errorf("book_color must be one of %s", strings.Join(storyColors, ", "))
	}
	if err := checkStoryText(b.Title, "title"); err != nil {
		return err
	}
	if err := checkStoryText(b.Desc, "desc"); err != nil {
		return err
	}
	for _, f := range []string{b.Banner, b.ListBanner} {
		if _, err := fs.Stat(data.StoryGachaArt, "storygacha/"+f); f == "" || err != nil {
			return fmt.Errorf("banner %q is not a picture in data/storygacha", f)
		}
	}
	if b.BGMItemCode != "" && len(b.BGMItemCode) != 9 {
		return fmt.Errorf("bgm_item_code %q must be empty or a 9-character item code", b.BGMItemCode)
	}
	if b.Price < 1 || b.SecretPrice < 1 {
		return errors.New("price and secret_price must be at least 1 Gem")
	}
	stepIDs, stepSecret := map[int64]bool{}, map[int64]bool{}
	var normal, secret, endings int
	for _, s := range b.Steps {
		stepIDs[s.ID], stepSecret[s.ID] = true, s.Secret
	}
	for _, s := range b.Steps {
		where := fmt.Sprintf("step %d", s.ID)
		if err := claim("step", s.ID); err != nil {
			return err
		}
		switch {
		case len(s.Scenes) < 1:
			return fmt.Errorf("%s: needs at least one scene", where)
		case len(s.Choices) > 2:
			return fmt.Errorf("%s: at most 2 choices", where)
		case s.Secret && len(s.Choices) < 1:
			return fmt.Errorf("%s: the secret step needs a choice, or nothing can buy it", where)
		}
		if s.Secret {
			secret++
		} else {
			normal++
			if len(s.Choices) == 0 {
				endings++
			}
		}
		for _, sc := range s.Scenes {
			if err := claim("scene", sc.ID); err != nil {
				return fmt.Errorf("%s: %w", where, err)
			}
			if _, err := fs.Stat(data.StoryGachaArt, "storygacha/"+sc.Image); err != nil {
				return fmt.Errorf("%s: scene %d: image %q is not a picture in data/storygacha", where, sc.ID, sc.Image)
			}
			if len(sc.Lines) < 1 {
				return fmt.Errorf("%s: scene %d needs at least one line", where, sc.ID)
			}
			for n, l := range sc.Lines {
				if err := checkStoryText(l.Text, fmt.Sprintf("scene %d line %d", sc.ID, n+1)); err != nil {
					return err
				}
				if l.Speaker != nil {
					if l.Player {
						return fmt.Errorf("scene %d line %d: a player line has no speaker", sc.ID, n+1)
					}
					if err := checkStoryText(l.Speaker, fmt.Sprintf("scene %d line %d speaker", sc.ID, n+1)); err != nil {
						return err
					}
				}
			}
		}
		for _, c := range s.Choices {
			if err := claim("choice", c.ID); err != nil {
				return fmt.Errorf("%s: %w", where, err)
			}
			if err := checkStoryText(c.Text, fmt.Sprintf("choice %d", c.ID)); err != nil {
				return err
			}
			if c.Next != 0 && (!stepIDs[c.Next] || c.Next == s.ID || stepSecret[c.Next]) {
				return fmt.Errorf("choice %d: next %d must be another, non-secret step of the story, or 0", c.ID, c.Next)
			}
		}
	}
	switch {
	case normal < 1:
		return errors.New("needs a first, non-secret step")
	case secret > 1:
		return errors.New("at most one secret step")
	case secret == 1 && (b.SecretEndings < 1 || b.SecretEndings > endings):
		return fmt.Errorf("secret_endings must be 1 to %d (the endings the story has)", endings)
	}
	return checkStoryPool(b, secret == 1)
}

func checkStoryPool(b *StoryBook, hasSecret bool) error {
	seen := map[string]bool{}
	var normal, secret int
	for _, p := range b.Pool {
		if _, ok := itemcode.ID(p.Code); !ok || !strings.HasPrefix(p.Code, "RU") {
			return fmt.Errorf("pool: %q must be a canonical Interior Shop item code (RU...)", p.Code)
		}
		if seen[p.Code] {
			return fmt.Errorf("pool: %s is listed twice", p.Code)
		}
		if p.Weight < 1 {
			return fmt.Errorf("pool: %s needs a weight of at least 1", p.Code)
		}
		seen[p.Code] = true
		if p.Secret {
			secret++
		} else {
			normal++
		}
	}
	switch {
	case normal < 1:
		return errors.New("pool: needs at least one normal item")
	case hasSecret && secret < 1:
		return errors.New("pool: the secret step needs at least one secret item")
	}
	return nil
}

// verifyStoryGacha checks every pool item against the item archive at startup: an Interior Shop item with art.
func verifyStoryGacha(g *StoryGacha) error {
	for _, b := range g.Stories {
		for _, p := range b.Pool {
			if _, k := classify(p.Code); k != kindInterior || artVerifiable() && !itemAvailable(p.Code) {
				return fmt.Errorf("story %d: pool item %s is not an Interior Shop item with art in the item archive", b.ID, p.Code)
			}
		}
	}
	return nil
}

// ---- story helpers ----

func (b *StoryBook) step(id int64) *StoryStep {
	i := slices.IndexFunc(b.Steps, func(s StoryStep) bool { return s.ID == id })
	if i < 0 {
		return nil
	}
	return &b.Steps[i]
}

// entry is the step every account starts at: the first that is not secret.
func (b *StoryBook) entry() *StoryStep {
	i := slices.IndexFunc(b.Steps, func(s StoryStep) bool { return !s.Secret })
	if i < 0 {
		return nil
	}
	return &b.Steps[i]
}

func (b *StoryBook) secretStep() *StoryStep {
	i := slices.IndexFunc(b.Steps, func(s StoryStep) bool { return s.Secret })
	if i < 0 {
		return nil
	}
	return &b.Steps[i]
}

// choice finds a choice inside a step.
func (s *StoryStep) choice(id int64) *StoryChoice {
	i := slices.IndexFunc(s.Choices, func(c StoryChoice) bool { return c.ID == id })
	if i < 0 {
		return nil
	}
	return &s.Choices[i]
}

// reached is the set of normal steps an account can read: the entry step and every step a paid choice led to.
func (b *StoryBook) reached(p store.StoryProgress) map[int64]bool {
	out := map[int64]bool{}
	if e := b.entry(); e != nil {
		out[e.ID] = true
	}
	for _, s := range b.Steps {
		for _, c := range s.Choices {
			if c.Next != 0 && slices.Contains(p.Choices, c.ID) {
				out[c.Next] = true
			}
		}
	}
	return out
}

// endingsReached counts the different endings (normal steps with no choices) the account has reached.
func (b *StoryBook) endingsReached(p store.StoryProgress) int {
	n := 0
	for id := range b.reached(p) {
		if s := b.step(id); s != nil && !s.Secret && len(s.Choices) == 0 {
			n++
		}
	}
	return n
}

func (b *StoryBook) secretDone(p store.StoryProgress) bool {
	s := b.secretStep()
	return s != nil && slices.ContainsFunc(s.Choices, func(c StoryChoice) bool { return slices.Contains(p.Choices, c.ID) })
}

func (b *StoryBook) stepPrice(s *StoryStep) int64 {
	if s.Secret {
		return b.SecretPrice
	}
	return b.Price
}

// storyLang maps the request's Accept-Language (the client sends its game language there: en, ja, ko, th, zh-Hant) to a
// text key.
func storyLang(r *http.Request) string {
	first, _, _ := strings.Cut(r.Header.Get("Accept-Language"), ",")
	first = strings.ToLower(strings.TrimSpace(first))
	switch {
	case strings.HasPrefix(first, "zh-hant"), first == "zh-tw", first == "zh-hk", first == "zh-mo", first == "tw":
		return "zh-Hant"
	case strings.HasPrefix(first, "ja"), first == "jp":
		return "ja"
	case strings.HasPrefix(first, "ko"), first == "kr":
		return "ko"
	case strings.HasPrefix(first, "th"):
		return "th"
	}
	return "en"
}

// pick is the text in lang, or English when the story has none in that language.
func (t StoryText) pick(lang string) string {
	if s := t[lang]; s != "" {
		return s
	}
	return t["en"]
}

// storyArtPrefix is the picture path the client fetches from the static base; Cherry serves it (HandleStoryGachaImage).
const storyArtPrefix = "cherry/storygacha/"

// ---- reply shapes ----

func storyItemGrade(secret bool) string {
	if secret {
		return "R"
	}
	return "N"
}

// storyProgressFor reads the requester's progress in one story (zero when not signed in or not started).
func storyProgressFor(r *http.Request, id int64) store.StoryProgress {
	store.AccountsMu.Lock()
	defer store.AccountsMu.Unlock()
	acc := store.AccountByTokenLocked(httpx.CookieValue(r, "AV_AUTH"))
	if acc == nil {
		return store.StoryProgress{ID: id}
	}
	return progressOf(acc.StoryGacha, id)
}

func progressOf(list []store.StoryProgress, id int64) store.StoryProgress {
	if i := slices.IndexFunc(list, func(p store.StoryProgress) bool { return p.ID == id }); i >= 0 {
		return store.CloneStoryProgress(list[i : i+1])[0]
	}
	return store.StoryProgress{ID: id}
}

func storyStepReply(b *StoryBook, s *StoryStep, p store.StoryProgress, lang string) map[string]any {
	typ := "N"
	switch {
	case s.Secret:
		typ = "S"
	case len(s.Choices) == 0:
		typ = "E"
	}
	scenes := make([]any, 0, len(s.Scenes))
	for _, sc := range s.Scenes {
		lines := make([]any, 0, len(sc.Lines))
		for _, l := range sc.Lines {
			lines = append(lines, map[string]any{"sceneId": sc.ID, "speakerNm": l.Speaker.pick(lang), "userYn": l.Player, "message": l.Text.pick(lang)})
		}
		scenes = append(scenes, map[string]any{"sceneId": sc.ID, "imgUrl": storyArtPrefix + sc.Image, "storys": lines})
	}
	choices := make([]any, 0, len(s.Choices))
	for _, c := range s.Choices {
		done := slices.Contains(p.Choices, c.ID)
		choices = append(choices, map[string]any{"choiceId": c.ID, "conStepId": c.Next, "message": c.Text.pick(lang),
			"secretComplete": s.Secret && done, "complete": done})
	}
	return map[string]any{"stepId": s.ID, "type": typ, "itemGroupId": 1, "gachaType": "GEM", "price": b.stepPrice(s), "dcYn": false, "dcPrice": 0,
		"ecoinCode": "", "ecoinImagePath": "", "ecoinSmallImagePath": "", "ecoinSmallImage2Path": "", "dcStartYmdt": "", "dcEndYmdt": "",
		"choices": choices, "scenes": scenes, "secretActionId": 0, "secretActionPosition": 0}
}

// storyInfoReply is stStoryGachaStoryInfo: the story with one step to play, and the secret step when it is open.
func storyInfoReply(b *StoryBook, step *StoryStep, secretOpen bool, p store.StoryProgress, lang string) map[string]any {
	out := map[string]any{"storyGachaId": b.ID, "gachaTitle": b.Title.pick(lang), "bgmItemCode": b.BGMItemCode,
		"startYmdt": "0", "endYmdt": storyEndYmdt(NowFunc()), "storyGachaStep": storyStepReply(b, step, p, lang)}
	if sec := b.secretStep(); sec != nil && secretOpen {
		out["storyGachaSecretStep"] = storyStepReply(b, sec, p, lang)
	}
	return out
}

func storyBookByID(id int64) *StoryBook {
	g := ActiveStoryGacha()
	i := slices.IndexFunc(g.Stories, func(b StoryBook) bool { return b.ID == id })
	if i < 0 {
		return nil
	}
	return &g.Stories[i]
}

// trailingInts reads the "/"-separated integers after prefix; ok is false unless exactly n are there.
func trailingInts(path, prefix string, n int) ([]int64, bool) {
	parts := strings.Split(strings.TrimPrefix(path, prefix), "/")
	if len(parts) != n {
		return nil, false
	}
	out := make([]int64, n)
	for i, p := range parts {
		v, err := strconv.ParseInt(p, 10, 64)
		if err != nil {
			return nil, false
		}
		out[i] = v
	}
	return out, true
}

// ---- GET handlers ----

// storyEndYmdt is the end date the banner prints ("~<date>"): the client always prints one ("0" read as 1970/1/1), and a
// story never ends, so it names the last second of the current month (epoch milliseconds, like the shop's sellingEnd).
func storyEndYmdt(now time.Time) string {
	y, m, _ := now.Date()
	return strconv.FormatInt(time.Date(y, m+1, 1, 0, 0, 0, 0, now.Location()).Add(-time.Second).UnixMilli(), 10)
}

func storyBannerRow(b StoryBook, lang string) map[string]any {
	return map[string]any{"storyGachaId": b.ID, "gachaMainBannerImageUrl": storyArtPrefix + b.Banner, "gachaTitle": b.Title.pick(lang),
		"gachaDesc": b.Desc.pick(lang), "bookColor": b.BookColor, "discount": false}
}

// handleStoryBookList serves GET storybook/list: the stories the account has started (the Story Book tab). An empty list
// is a success the client draws as a placeholder row.
func handleStoryBookList(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		httpx.ServeNotFound(w)
		return
	}
	lang := storyLang(r)
	rows := []any{}
	for _, b := range ActiveStoryGacha().Stories {
		p := storyProgressFor(r, b.ID)
		if len(p.Choices) == 0 {
			continue
		}
		row := storyBannerRow(b, lang)
		row["endingComplete"] = b.endingsReached(p) > 0
		row["secretComplete"] = b.secretDone(p)
		rows = append(rows, row)
	}
	httpx.WriteObj(w, map[string]any{"result": map[string]any{"items": rows}})
}

// handleStoryGachaList serves GET shop/storygacha/list: one banner per story.
func handleStoryGachaList(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		httpx.ServeNotFound(w)
		return
	}
	lang := storyLang(r)
	rows := []any{}
	for _, b := range ActiveStoryGacha().Stories {
		row := storyBannerRow(b, lang)
		row["gachaMainBannerImageUrl"] = storyArtPrefix + b.ListBanner
		row["bgmItemCode"], row["startYmdt"], row["endYmdt"] = b.BGMItemCode, "0", storyEndYmdt(NowFunc())
		rows = append(rows, row)
	}
	httpx.WriteObj(w, map[string]any{"result": map[string]any{"items": rows}})
}

// handleStoryGachaDetail serves GET shop/storygacha/detail/<id>.
func handleStoryGachaDetail(w http.ResponseWriter, r *http.Request) {
	ids, ok := trailingInts(r.URL.Path, "/v4/shop/storygacha/detail/", 1)
	if r.Method != http.MethodGet || !ok {
		httpx.ServeNotFound(w)
		return
	}
	b := storyBookByID(ids[0])
	if b == nil || b.entry() == nil {
		httpx.ServeNotFound(w)
		return
	}
	p := storyProgressFor(r, b.ID)
	httpx.WriteObj(w, map[string]any{"result": storyInfoReply(b, b.entry(), p.Secret, p, storyLang(r))})
}

// handleStoryBookStep serves GET storybook/<id>/<stepId>: a step the account has reached, to read again. The secret step
// is readable once it is open.
func handleStoryBookStep(w http.ResponseWriter, r *http.Request) {
	ids, ok := trailingInts(r.URL.Path, "/v4/storybook/", 2)
	if r.Method != http.MethodGet || !ok {
		httpx.ServeNotFound(w)
		return
	}
	b := storyBookByID(ids[0])
	if b == nil {
		httpx.ServeNotFound(w)
		return
	}
	step := b.step(ids[1])
	p := storyProgressFor(r, b.ID)
	if step == nil || step.Secret && !p.Secret || !step.Secret && !b.reached(p)[step.ID] {
		httpx.ServeNotFound(w)
		return
	}
	httpx.WriteObj(w, map[string]any{"result": storyInfoReply(b, step, p.Secret, p, storyLang(r))})
}

// storyPoolRows is the reward list the items popup shows: rows of three, as the cell reads them.
func storyPoolRows(b *StoryBook, owned map[string]bool, host string) []any {
	rows := []any{}
	for i := 0; i < len(b.Pool); i += 3 {
		items := []any{}
		for _, p := range b.Pool[i:min(i+3, len(b.Pool))] {
			id, _ := itemcode.ID(p.Code)
			items = append(items, map[string]any{"itemId": id, "itemCode": p.Code, "representImageUrl": itemImageURL(p.Code, host),
				"name": ItemName(p.Code), "grade": storyItemGrade(p.Secret), "specialEffects": "", "secretYn": p.Secret, "gainYn": owned[p.Code]})
		}
		rows = append(rows, map[string]any{"selectedItemGroup": false, "items": items})
	}
	return rows
}

// handleStoryGachaItems serves GET shop/storygacha/items/<id>/<n>. The second number is not understood (未確認); it does
// not change the list.
func handleStoryGachaItems(w http.ResponseWriter, r *http.Request) {
	ids, ok := trailingInts(r.URL.Path, "/v4/shop/storygacha/items/", 2)
	if r.Method != http.MethodGet || !ok {
		httpx.ServeNotFound(w)
		return
	}
	b := storyBookByID(ids[0])
	if b == nil {
		httpx.ServeNotFound(w)
		return
	}
	owned, _, _ := requesterOwned(r)
	httpx.WriteObj(w, map[string]any{"result": storyPoolRows(b, owned, r.Host)})
}

// ---- purchase ----

// storyPurchaseReq is the part of the purchase body the server reads; language and deviceType carry nothing it prices.
type storyPurchaseReq struct {
	StoryGachaID jsonInt `json:"storyGachaId"`
	StepID       jsonInt `json:"stepId"`
	ChoiceID     jsonInt `json:"choiceId"`
	Price        jsonInt `json:"price"`
	CoinUnit     string  `json:"coinUnit"`
}

// jsonInt accepts a JSON number or a numeric string, like lenientInt.
type jsonInt struct {
	n  int64
	ok bool
}

func (j *jsonInt) UnmarshalJSON(raw []byte) error {
	j.n, j.ok = lenientInt(raw)
	return nil
}

// storyRollItem picks one pool item by weight from the normal or the secret pool.
func storyRollItem(b *StoryBook, secret bool) StoryPoolItem {
	var pool []StoryPoolItem
	var total int64
	for _, p := range b.Pool {
		if p.Secret == secret {
			pool = append(pool, p)
			total += p.Weight
		}
	}
	n := storyRoll(total)
	for _, p := range pool {
		if n < p.Weight {
			return p
		}
		n -= p.Weight
	}
	return pool[len(pool)-1]
}

// handleStoryGachaPurchase serves POST purchase/storygacha/coin. The server price is authoritative: the client's price
// must equal the step's, only Gems are taken, the step must be one the account can read and the choice one of its
// choices. The Gems, the room item and the progress are one saved change: a failed save restores the account.
func handleStoryGachaPurchase(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		httpx.ServeNotFound(w)
		return
	}
	raw, err := httpx.ReadNativeBody(r)
	var req storyPurchaseReq
	if err == nil {
		_, err = httpx.UnmarshalNativeJSON(raw, &req)
	}
	if err != nil || !req.StoryGachaID.ok || !req.StepID.ok || !req.ChoiceID.ok {
		httpx.WriteJSON(w, http.StatusBadRequest, httpx.BadRequestBody)
		return
	}
	b := storyBookByID(req.StoryGachaID.n)
	var step *StoryStep
	var choice *StoryChoice
	if b != nil {
		if step = b.step(req.StepID.n); step != nil {
			choice = step.choice(req.ChoiceID.n)
		}
	}
	if choice == nil {
		shopError(w, r, raw, errUnknown, "unknown story step or choice")
		return
	}
	if req.CoinUnit != "GEM" {
		shopError(w, r, raw, errUnknown, "story gacha is for Gems only")
		return
	}
	price := b.stepPrice(step)
	if !req.Price.ok || req.Price.n != price {
		shopError(w, r, raw, errUpdated, "shop updated")
		return
	}

	store.AccountsMu.Lock()
	defer store.AccountsMu.Unlock()
	acc := store.AccountByTokenLocked(httpx.CookieValue(r, "AV_AUTH"))
	if acc == nil {
		httpx.WriteJSON(w, http.StatusNotFound, httpx.UnknownSessionBody)
		return
	}
	prog := progressOf(acc.StoryGacha, b.ID)
	if step.Secret && !prog.Secret || !step.Secret && !b.reached(prog)[step.ID] {
		shopError(w, r, raw, errUnknown, "story step is not open")
		return
	}
	if err := room.EnsureRoomLocked(acc); err != nil { // furniture needs the starter room
		httpx.WriteJSON(w, http.StatusInternalServerError, httpx.SaveFailedBody)
		return
	}
	previous := *acc
	won := storyRollItem(b, step.Secret)
	lines, err := store.SpendLocked(acc, store.LedgerDeltas{Gems: -price},
		fmt.Sprintf("storygacha:%d:%d:%d:%s", b.ID, step.ID, choice.ID, won.Code))
	if err != nil {
		shopError(w, r, raw, errNoMoney, "insufficient balance")
		return
	}
	grantRoomItemsLocked(acc, []string{won.Code}, int64(price))
	if !slices.Contains(prog.Choices, choice.ID) {
		prog.Choices = append(prog.Choices, choice.ID)
	}
	unlocked := false
	if secret := b.secretStep(); secret != nil && !prog.Secret && !step.Secret && b.endingsReached(prog) >= b.SecretEndings {
		prog.Secret, unlocked = true, true
	}
	acc.StoryGacha = storyProgressWith(acc.StoryGacha, prog)
	if err := store.SaveLocked(lines, acc); err != nil {
		*acc = previous
		httpx.WriteJSON(w, http.StatusInternalServerError, httpx.SaveFailedBody)
		return
	}

	next := b.step(choice.Next)
	if next == nil { // the story ends at this choice: the screen stays on the step it paid from
		next = step
	}
	lang := storyLang(r)
	out := storyInfoReply(b, next, unlocked || step.Secret, prog, lang)
	for k, v := range map[string]any{"itemCode": won.Code, "balance": acc.Gems, "balanceUnit": "GEM", "displayImageUrl": itemImageURL(won.Code, r.Host),
		"itemName": ItemName(won.Code), "grade": storyItemGrade(won.Secret), "specialEffects": "", "type": "GEM",
		"ecoinCode": "", "ecoinImagePath": "", "ecoinSmallImagePath": "", "ecoinSmallImage2Path": "", "eventRewards": []any{}} {
		out[k] = v
	}
	log.Printf("cherry: storygacha: %s paid %d Gems at story %d step %d choice %d for %s", acc.Aid, price, b.ID, step.ID, choice.ID, won.Code)
	httpx.WriteObj(w, map[string]any{"result": out})
}

// storyProgressWith returns list with p replacing the entry of the same story (appended when new); list is not edited.
func storyProgressWith(list []store.StoryProgress, p store.StoryProgress) []store.StoryProgress {
	out := store.CloneStoryProgress(list)
	if i := slices.IndexFunc(out, func(q store.StoryProgress) bool { return q.ID == p.ID }); i >= 0 {
		out[i] = p
		return out
	}
	return append(out, p)
}

// HandleStoryGachaImage serves GET /cherry/storygacha/<name>: the Cherry-drawn pictures embedded from data/storygacha.
func HandleStoryGachaImage(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, "/cherry/storygacha/")
	b, err := fs.ReadFile(data.StoryGachaArt, "storygacha/"+name)
	if err != nil || r.Method != http.MethodGet || strings.Contains(name, "/") {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	_, _ = w.Write(b)
}

// RegisterStoryGachaRoutes serves the six Story Gacha routes and the pictures.
func RegisterStoryGachaRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/v4/storybook/list", handleStoryBookList)
	mux.HandleFunc("/v4/storybook/", handleStoryBookStep)
	mux.HandleFunc("/v4/shop/storygacha/list", handleStoryGachaList)
	mux.HandleFunc("/v4/shop/storygacha/detail/", handleStoryGachaDetail)
	mux.HandleFunc("/v4/shop/storygacha/items/", handleStoryGachaItems)
	mux.HandleFunc("/v4/purchase/storygacha/coin", handleStoryGachaPurchase)
	mux.HandleFunc("/cherry/storygacha/", HandleStoryGachaImage)
}

// StoryGachaLink is the link value of the storygachaDetail menu row: the first story's id ("" with no story).
func StoryGachaLink() string {
	if s := ActiveStoryGacha().Stories; len(s) > 0 {
		return strconv.FormatInt(s[0].ID, 10)
	}
	return ""
}
