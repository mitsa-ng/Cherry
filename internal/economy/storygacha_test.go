package economy

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"cherry/data"
	"cherry/internal/itemcode"
	"cherry/internal/opdata"
	"cherry/internal/store"
	"cherry/internal/testutil"
)

// Ids of the shipped story (data/storygacha.json).
const (
	tsStory    = 1990000001
	tsStep1    = 1990000011
	tsStep2    = 1990000012
	tsStepEndA = 1990000013 // ending reached by choice 202
	tsStepEndB = 1990000014 // ending reached by 201 then 203
	tsSecret   = 1990000016
	tsC201     = 1990000201 // step 1 -> 2
	tsC202     = 1990000202 // step 1 -> ending A
	tsC203     = 1990000203 // step 2 -> ending B
	tsC204     = 1990000204 // step 2 -> ending C
	tsC205     = 1990000205 // secret
)

// storyFixture gives every pool item an interior folder with art, so the reward pictures resolve.
func storyFixture(t *testing.T) {
	t.Helper()
	files := map[string][]string{}
	for _, b := range ActiveStoryGacha().Stories {
		for _, p := range b.Pool {
			id, ok := itemcode.ID(p.Code)
			if !ok {
				t.Fatalf("pool item %s is not a canonical item code", p.Code)
			}
			files[fmt.Sprintf("interior/%d", id)] = []string{"dp.png"}
		}
	}
	shopFixture(t, files)
	t.Cleanup(storyGachaFile.Reset)
	old := storyRoll
	storyRoll = func(int64) int64 { return 0 } // always the first item of the pool
	t.Cleanup(func() { storyRoll = old })
}

func storyCall(method, path, body, lang string) *httptest.ResponseRecorder {
	mux := http.NewServeMux()
	RegisterStoryGachaRoutes(mux)
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Cookie", `AV_AUTH="ptok"`)
	if lang != "" {
		req.Header.Set("Accept-Language", lang)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func storyBuyBody(story, step, choice, price int64, coin string) string {
	return fmt.Sprintf(`{"language":"zh-Hant","deviceType":"Android","storyGachaId":%d,"stepId":%d,"choiceId":%d,"price":%d,"coinUnit":%q}`,
		story, step, choice, price, coin)
}

func storyBuy(t *testing.T, step, choice, price int64) *httptest.ResponseRecorder {
	t.Helper()
	return storyCall(http.MethodPost, "/v4/purchase/storygacha/coin", storyBuyBody(tsStory, step, choice, price, "GEM"), "")
}

// Typed shapes: decoding into them is the JSON type check (an int where the client reads asInt, a bool where asBool...).
type tsLine struct {
	SceneID   int64  `json:"sceneId"`
	SpeakerNm string `json:"speakerNm"`
	UserYn    bool   `json:"userYn"`
	Message   string `json:"message"`
}
type tsScene struct {
	SceneID int64    `json:"sceneId"`
	ImgURL  string   `json:"imgUrl"`
	Storys  []tsLine `json:"storys"`
}
type tsChoice struct {
	ChoiceID       int64  `json:"choiceId"`
	ConStepID      int64  `json:"conStepId"`
	Message        string `json:"message"`
	SecretComplete bool   `json:"secretComplete"`
	Complete       bool   `json:"complete"`
}
type tsStepJSON struct {
	StepID               int64      `json:"stepId"`
	Type                 string     `json:"type"`
	ItemGroupID          int64      `json:"itemGroupId"`
	GachaType            string     `json:"gachaType"`
	Price                int64      `json:"price"`
	DcYn                 bool       `json:"dcYn"`
	DcPrice              int64      `json:"dcPrice"`
	ECoinCode            string     `json:"ecoinCode"`
	DcStartYmdt          string     `json:"dcStartYmdt"`
	Choices              []tsChoice `json:"choices"`
	Scenes               []tsScene  `json:"scenes"`
	SecretActionID       int64      `json:"secretActionId"`
	SecretActionPosition int64      `json:"secretActionPosition"`
}
type tsInfo struct {
	StoryGachaID int64       `json:"storyGachaId"`
	GachaTitle   string      `json:"gachaTitle"`
	BGMItemCode  string      `json:"bgmItemCode"`
	StartYmdt    string      `json:"startYmdt"`
	EndYmdt      string      `json:"endYmdt"`
	Step         *tsStepJSON `json:"storyGachaStep"`
	SecretStep   *tsStepJSON `json:"storyGachaSecretStep"`
}
type tsPurchase struct {
	tsInfo
	ItemCode        string `json:"itemCode"`
	Balance         int64  `json:"balance"`
	BalanceUnit     string `json:"balanceUnit"`
	DisplayImageURL string `json:"displayImageUrl"`
	ItemName        string `json:"itemName"`
	Grade           string `json:"grade"`
	Type            string `json:"type"`
	EventRewards    []any  `json:"eventRewards"`
}

func decodeResult[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var out struct {
		Result T `json:"result"`
	}
	dec := json.NewDecoder(strings.NewReader(rec.Body.String()))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	if err := dec.Decode(&out); err != nil {
		t.Fatalf("decode %s: %v", rec.Body.String(), err)
	}
	return out.Result
}

func TestStoryGachaDefaultFile(t *testing.T) {
	if _, err := opdata.Decode(data.StoryGachaJSON, checkStoryGacha); err != nil {
		t.Fatal(err)
	}
	b := ActiveStoryGacha().Stories[0]
	lines, choices := 0, 0
	for _, s := range b.Steps {
		choices += len(s.Choices)
		for _, sc := range s.Scenes {
			lines += len(sc.Lines)
		}
	}
	if len(b.Steps) < 2 || lines < 15 || choices < 4 || len(b.Pool) < 6 || len(b.Pool) > 8 {
		t.Errorf("story has %d steps, %d lines, %d choices, %d pool items; want 2+, 15+, 4+, 6 to 8", len(b.Steps), lines, choices, len(b.Pool))
	}
}

func TestStoryGachaFileRefusals(t *testing.T) {
	raw := string(data.StoryGachaJSON)
	for name, c := range map[string]struct{ from, to, want string }{
		"id outside the block": {`"id": 1990000001,`, `"id": 1980000001,`, "inside the Cherry block"},
		"id above 2^31":        {`"id": 1990000001,`, `"id": 2990000001,`, "inside the Cherry block"},
		"missing english":      {`"en": "Lumi"}, "text": {"zh-Hant": "你好呀`, `"ja": "ルミ"}, "text": {"zh-Hant": "你好呀`, "needs a en text"},
		"unknown language":     {`"banner": "banner`, `"banner": "nope.png", "x": 1, "y": "banner`, "unknown field"},
		"missing picture":      {`"banner": "banner-lantern-moth-cover.png"`, `"banner": "nope.png"`, "not a picture"},
		"pool not interior":    {`"code": "RUPL0004M"`, `"code": "CUTO0019U"`, "Interior Shop item code"},
		"too many endings":     {`"secret_endings": 2`, `"secret_endings": 9`, "secret_endings must be"},
		"free pull":            {`"price": 50`, `"price": 0`, "at least 1 Gem"},
		"choice to nowhere":    {`"next": 1990000013}`, `"next": 1990000999}`, "must be another"},
		"wrong origin":         {`"origin": "cherry"`, `"origin": "mixed"`, "origin"},
	} {
		if !strings.Contains(raw, c.from) {
			t.Fatalf("%s: fixture text %q is not in the default file", name, c.from)
		}
		_, err := opdata.Decode([]byte(strings.Replace(raw, c.from, c.to, 1)), checkStoryGacha)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err = %v, want %q", name, err, c.want)
		}
	}
}

func TestStoryGachaListsAndDetail(t *testing.T) {
	storyFixture(t)
	testutil.UseDatabase(t)
	phaseEAccount(t, 1000, nil)

	type banner struct {
		StoryGachaID   int64  `json:"storyGachaId"`
		BannerURL      string `json:"gachaMainBannerImageUrl"`
		Title          string `json:"gachaTitle"`
		Desc           string `json:"gachaDesc"`
		BookColor      string `json:"bookColor"`
		Discount       bool   `json:"discount"`
		BGMItemCode    string `json:"bgmItemCode"`
		StartYmdt      string `json:"startYmdt"`
		EndYmdt        string `json:"endYmdt"`
		EndingComplete bool   `json:"endingComplete"`
		SecretComplete bool   `json:"secretComplete"`
	}
	type list struct {
		Items []banner `json:"items"`
	}
	shop := decodeResult[list](t, storyCall(http.MethodGet, "/v4/shop/storygacha/list", "", ""))
	if len(shop.Items) != 1 || shop.Items[0].StoryGachaID != tsStory || shop.Items[0].BookColor != "RED" || shop.Items[0].Title != "The Lantern Moth Tea House" ||
		shop.Items[0].BannerURL != "cherry/storygacha/banner-lantern-moth-cover.png" {
		t.Errorf("shop list %+v", shop.Items)
	}
	if zh := decodeResult[list](t, storyCall(http.MethodGet, "/v4/shop/storygacha/list", "", "zh-Hant, en;q=0.8")); zh.Items[0].Title != "燈蛾茶屋" {
		t.Errorf("zh-Hant title %q", zh.Items[0].Title)
	}
	if ko := decodeResult[list](t, storyCall(http.MethodGet, "/v4/shop/storygacha/list", "", "ko")); ko.Items[0].Title != "The Lantern Moth Tea House" {
		t.Errorf("ko falls back to English, got %q", ko.Items[0].Title)
	}
	// Nothing played: the Story Book tab is an empty array, not null.
	if rec := storyCall(http.MethodGet, "/v4/storybook/list", "", ""); rec.Body.String() != `{"result":{"items":[]}}` {
		t.Errorf("empty book list = %s", rec.Body.String())
	}

	d := decodeResult[tsInfo](t, storyCall(http.MethodGet, fmt.Sprintf("/v4/shop/storygacha/detail/%d", tsStory), "", "zh-Hant"))
	if d.StoryGachaID != tsStory || d.GachaTitle != "燈蛾茶屋" || d.Step == nil || d.SecretStep != nil || d.StartYmdt != "0" || d.EndYmdt != storyEndYmdt(NowFunc()) {
		t.Fatalf("detail %+v", d)
	}
	s := d.Step
	if s.StepID != tsStep1 || s.Type != "N" || s.GachaType != "GEM" || s.Price != 50 || s.DcYn || len(s.Choices) != 2 || len(s.Scenes) != 2 {
		t.Errorf("step %+v", s)
	}
	for _, sc := range s.Scenes {
		if !strings.HasPrefix(sc.ImgURL, "cherry/storygacha/") || len(sc.Storys) == 0 {
			t.Errorf("scene %+v", sc)
		}
		if rec := storyCall(http.MethodGet, "/"+sc.ImgURL, "", ""); rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/png" {
			t.Errorf("picture %s: %d %s", sc.ImgURL, rec.Code, rec.Header().Get("Content-Type"))
		}
	}
	if !s.Scenes[0].Storys[2].UserYn || s.Scenes[0].Storys[0].UserYn {
		t.Errorf("userYn flags %+v", s.Scenes[0].Storys)
	}
	// Arrays stay arrays on an ending, and the unknown story is a 404.
	if raw := storyCall(http.MethodGet, fmt.Sprintf("/v4/storybook/%d/%d", tsStory, tsStepEndA), "", ""); raw.Code != http.StatusNotFound {
		t.Errorf("an unreached step: status %d", raw.Code)
	}
	if rec := storyCall(http.MethodGet, "/v4/shop/storygacha/detail/1990000777", "", ""); rec.Code != http.StatusNotFound {
		t.Errorf("unknown story: status %d", rec.Code)
	}

	type itemRow struct {
		SelectedItemGroup bool `json:"selectedItemGroup"`
		Items             []struct {
			ItemID         int64  `json:"itemId"`
			ItemCode       string `json:"itemCode"`
			ImageURL       string `json:"representImageUrl"`
			Name           string `json:"name"`
			Grade          string `json:"grade"`
			SpecialEffects string `json:"specialEffects"`
			SecretYn       bool   `json:"secretYn"`
			GainYn         bool   `json:"gainYn"`
		} `json:"items"`
	}
	rows := decodeResult[[]itemRow](t, storyCall(http.MethodGet, fmt.Sprintf("/v4/shop/storygacha/items/%d/1", tsStory), "", ""))
	total := 0
	for _, row := range rows {
		if len(row.Items) < 1 || len(row.Items) > 3 {
			t.Errorf("row of %d items, want 1 to 3", len(row.Items))
		}
		for _, it := range row.Items {
			total++
			if it.ItemID == 0 || it.ImageURL == "" || it.Grade == "" {
				t.Errorf("item %+v", it)
			}
			if it.GainYn != (it.ItemCode == "RUTA0004S") { // the test account owns this one table
				t.Errorf("gainYn of %s = %v", it.ItemCode, it.GainYn)
			}
		}
	}
	if total != len(ActiveStoryGacha().Stories[0].Pool) {
		t.Errorf("%d items listed, want %d", total, len(ActiveStoryGacha().Stories[0].Pool))
	}
}

func TestStoryGachaPurchaseChargesAndGrantsOnce(t *testing.T) {
	storyFixture(t)
	testutil.UseDatabase(t)
	acc, _ := phaseEAccount(t, 1000, nil)
	items := len(acc.RoomItems)

	p := decodeResult[tsPurchase](t, storyBuy(t, tsStep1, tsC201, 50))
	if acc.Gems != 950 || len(acc.RoomItems) != items+1 {
		t.Fatalf("after one pull: gems %d, %d items; want 950 and %d", acc.Gems, len(acc.RoomItems), items+1)
	}
	first := ActiveStoryGacha().Stories[0].Pool[0].Code // storyRoll is scripted to 0
	if got := acc.RoomItems[items].Cd; got != first || p.ItemCode != first {
		t.Errorf("granted %s, replied %s, want %s", got, p.ItemCode, first)
	}
	if p.Balance != 950 || p.BalanceUnit != "GEM" || p.Type != "GEM" || p.DisplayImageURL == "" || p.Grade != "N" || p.EventRewards == nil || len(p.EventRewards) != 0 {
		t.Errorf("purchase reply %+v", p)
	}
	// The reply carries the NEXT step so the screen plays on: choice 201 leads to step 2, no secret step yet.
	if p.Step == nil || p.Step.StepID != tsStep2 || p.SecretStep != nil || p.StoryGachaID != tsStory {
		t.Errorf("next step %+v secret %+v", p.Step, p.SecretStep)
	}
	lines, err := store.LedgerLines()
	n := 0
	for _, l := range lines {
		if strings.HasPrefix(l.Reason, fmt.Sprintf("storygacha:%d:%d:%d:", tsStory, tsStep1, tsC201)) && l.Delta == -50 && l.Currency == "gems" {
			n++
		}
	}
	if err != nil || n != 1 {
		t.Errorf("ledger: %d matching lines (%v), want exactly 1: %+v", n, err, lines)
	}
}

func TestStoryGachaPurchaseRefusals(t *testing.T) {
	storyFixture(t)
	testutil.UseDatabase(t)
	acc, _ := phaseEAccount(t, 1000, nil)
	items := len(acc.RoomItems)
	for name, c := range map[string]struct {
		body string
		want string
	}{
		"wrong price":      {storyBuyBody(tsStory, tsStep1, tsC201, 49, "GEM"), errUpdated},
		"cash":             {storyBuyBody(tsStory, tsStep1, tsC201, 50, "CASH"), errUnknown},
		"event coin":       {storyBuyBody(tsStory, tsStep1, tsC201, 50, "ECOIN"), errUnknown},
		"unknown story":    {storyBuyBody(tsStory+9, tsStep1, tsC201, 50, "GEM"), errUnknown},
		"choice of other":  {storyBuyBody(tsStory, tsStep1, tsC203, 50, "GEM"), errUnknown},
		"step not reached": {storyBuyBody(tsStory, tsStep2, tsC203, 50, "GEM"), errUnknown},
		"secret is shut":   {storyBuyBody(tsStory, tsSecret, tsC205, 200, "GEM"), errUnknown},
	} {
		rec := storyCall(http.MethodPost, "/v4/purchase/storygacha/coin", c.body, "")
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), c.want) {
			t.Errorf("%s: status %d %s, want 400 %s", name, rec.Code, rec.Body.String(), c.want)
		}
		if acc.Gems != 1000 || len(acc.RoomItems) != items || len(acc.StoryGacha) != 0 {
			t.Errorf("%s: a refused pull changed the account (gems %d, %d items, progress %v)", name, acc.Gems, len(acc.RoomItems), acc.StoryGacha)
		}
	}
	if rec := storyCall(http.MethodPost, "/v4/purchase/storygacha/coin", `{"storyGachaId":"x"}`, ""); rec.Code != http.StatusBadRequest {
		t.Errorf("garbage body: status %d", rec.Code)
	}

	poor, _ := phaseEAccount(t, 49, nil)
	rec := storyBuy(t, tsStep1, tsC201, 50)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), errNoMoney) {
		t.Errorf("49 Gems: status %d %s, want %s", rec.Code, rec.Body.String(), errNoMoney)
	}
	if poor.Gems != 49 || len(poor.RoomItems) != 1 || len(poor.StoryGacha) != 0 {
		t.Errorf("49 Gems: gems %d, %d items, progress %v: an unaffordable pull changed the account", poor.Gems, len(poor.RoomItems), poor.StoryGacha)
	}
}

// TestStoryGachaSecretStep plays the story: two different endings open the secret step, which costs 200 Gems and draws
// from the secret pool; the reply that opens it carries the secret step (type "S").
func TestStoryGachaSecretStep(t *testing.T) {
	storyFixture(t)
	testutil.UseDatabase(t)
	acc, _ := phaseEAccount(t, 1000, nil)

	decodeResult[tsPurchase](t, storyBuy(t, tsStep1, tsC202, 50)) // ending A
	if len(acc.StoryGacha) != 1 || acc.StoryGacha[0].Secret {
		t.Fatalf("one ending must not open the secret: %+v", acc.StoryGacha)
	}
	d := decodeResult[tsInfo](t, storyCall(http.MethodGet, fmt.Sprintf("/v4/shop/storygacha/detail/%d", tsStory), "", ""))
	if d.SecretStep != nil || !d.Step.Choices[1].Complete || d.Step.Choices[0].Complete {
		t.Errorf("detail after one ending: secret %v, choices %+v", d.SecretStep, d.Step.Choices)
	}
	book := decodeResult[struct {
		Items []map[string]any `json:"items"`
	}](t, storyCall(http.MethodGet, "/v4/storybook/list", "", ""))
	if len(book.Items) != 1 || book.Items[0]["endingComplete"] != true || book.Items[0]["secretComplete"] != false {
		t.Errorf("book list after one pull: %v", book.Items)
	}
	ending := decodeResult[tsInfo](t, storyCall(http.MethodGet, fmt.Sprintf("/v4/storybook/%d/%d", tsStory, tsStepEndA), "", ""))
	if ending.Step.Type != "E" || len(ending.Step.Choices) != 0 || ending.Step.Choices == nil {
		t.Errorf("ending step %+v (choices must be an empty array)", ending.Step)
	}
	if rec := storyBuy(t, tsSecret, tsC205, 200); rec.Code != http.StatusBadRequest {
		t.Errorf("secret before the second ending: status %d", rec.Code)
	}

	decodeResult[tsPurchase](t, storyBuy(t, tsStep1, tsC201, 50)) // to step 2
	opens := decodeResult[tsPurchase](t, storyBuy(t, tsStep2, tsC203, 50))
	if !acc.StoryGacha[0].Secret || opens.SecretStep == nil || opens.SecretStep.Type != "S" || opens.SecretStep.Price != 200 || opens.Step.StepID != tsStepEndB {
		t.Fatalf("second ending: progress %+v, reply secret %+v step %+v", acc.StoryGacha, opens.SecretStep, opens.Step)
	}
	if acc.Gems != 1000-3*50 {
		t.Fatalf("gems %d", acc.Gems)
	}

	items := len(acc.RoomItems)
	secret := decodeResult[tsPurchase](t, storyBuy(t, tsSecret, tsC205, 200))
	pool := ActiveStoryGacha().Stories[0].Pool
	wantCode := pool[slices.IndexFunc(pool, func(p StoryPoolItem) bool { return p.Secret })].Code
	if acc.Gems != 1000-3*50-200 || len(acc.RoomItems) != items+1 || secret.ItemCode != wantCode || secret.Grade != "R" || secret.SecretStep == nil {
		t.Errorf("secret pull: gems %d, %d items, reply %+v", acc.Gems, len(acc.RoomItems), secret)
	}
	book = decodeResult[struct {
		Items []map[string]any `json:"items"`
	}](t, storyCall(http.MethodGet, "/v4/storybook/list", "", ""))
	if book.Items[0]["secretComplete"] != true {
		t.Errorf("book list after the secret: %v", book.Items)
	}
}

// TestStoryGachaProgressPersists: progress and the granted item survive a restart (ReloadAccounts reads cherry.db).
func TestStoryGachaProgressPersists(t *testing.T) {
	storyFixture(t)
	testutil.UseDatabase(t)
	phaseEAccount(t, 1000, nil)
	decodeResult[tsPurchase](t, storyBuy(t, tsStep1, tsC201, 50))
	decodeResult[tsPurchase](t, storyBuy(t, tsStep2, tsC204, 50))

	if err := store.ReloadAccounts(); err != nil {
		t.Fatal(err)
	}
	store.AccountsMu.Lock()
	acc := store.AccountByAidLocked("9901")
	var got []store.StoryProgress
	var gems int64
	if acc != nil {
		got, gems = acc.StoryGacha, acc.Gems
	}
	store.AccountsMu.Unlock()
	if acc == nil || gems != 900 || len(got) != 1 || got[0].ID != tsStory || !slices.Equal(got[0].Choices, []int64{tsC201, tsC204}) || got[0].Secret {
		t.Fatalf("after reload: account %v, gems %d, progress %+v", acc != nil, gems, got)
	}
	d := decodeResult[tsInfo](t, storyCall(http.MethodGet, fmt.Sprintf("/v4/storybook/%d/%d", tsStory, tsStep2), "", ""))
	if d.Step.Choices[0].Complete || !d.Step.Choices[1].Complete {
		t.Errorf("replayed step 2 choices %+v, want only 204 complete", d.Step.Choices)
	}
}

// TestStoryGachaFailedSaveRestores: when the save fails, no Gems are taken, no item is granted and no progress is kept.
func TestStoryGachaFailedSaveRestores(t *testing.T) {
	storyFixture(t)
	acc, _ := phaseEAccount(t, 1000, nil)
	db := testutil.UseDatabase(t) // after the account is installed, as the ledger rollback test does
	items := len(acc.RoomItems)
	db.Close()
	rec := storyBuy(t, tsStep1, tsC201, 50)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status %d %s, want 500", rec.Code, rec.Body.String())
	}
	if acc.Gems != 1000 || len(acc.RoomItems) != items || len(acc.StoryGacha) != 0 {
		t.Errorf("failed save left gems %d, %d items, progress %v", acc.Gems, len(acc.RoomItems), acc.StoryGacha)
	}
}

// TestStoryGachaOperatorFile: a story in the operator file replaces the default, and with none the lists are empty arrays.
func TestStoryGachaOperatorFile(t *testing.T) {
	storyFixture(t)
	path := filepath.Join(t.TempDir(), "storygacha.json")
	if err := os.WriteFile(path, []byte(`{"origin":"cherry","note":"x","stories":[]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := storyGachaFile.LoadFrom(path); err != nil {
		t.Fatal(err)
	}
	if rec := storyCall(http.MethodGet, "/v4/shop/storygacha/list", "", ""); rec.Body.String() != `{"result":{"items":[]}}` {
		t.Errorf("no stories: %s", rec.Body.String())
	}
	if StoryGachaLink() != "" {
		t.Errorf("link %q", StoryGachaLink())
	}
}
