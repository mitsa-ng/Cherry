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

	"cherry/internal/itemcode"
	"cherry/internal/store"
	"cherry/internal/testutil"
)

// fashionSetFixture gives every element of the default sets a dress folder with a dp.png, so each is a Fashion
// Shop item with art. The operator file is reset when the test ends.
func fashionSetFixture(t *testing.T) {
	t.Helper()
	files := map[string][]string{}
	for _, s := range fashionSetsFile.Get().Sets {
		for _, code := range s.Elements {
			id, ok := itemcode.ID(code)
			if !ok {
				t.Fatalf("element %s is not a canonical item code", code)
			}
			files[fmt.Sprintf("dress/%d", id)] = []string{"dp.png"}
		}
	}
	shopFixture(t, files)
	t.Cleanup(fashionSetsFile.Reset)
}

func fashionSetList(t *testing.T, header http.Header) []map[string]any {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/v4/shop/fashion/itemlist/SET", nil)
	for k, v := range header {
		req.Header[k] = v
	}
	rec := httptest.NewRecorder()
	handleShopList(kindFashion)(rec, req)
	var out struct {
		Result struct {
			Items []map[string]any `json:"items"`
		} `json:"result"`
	}
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &out) != nil {
		t.Fatalf("SET list: status %d %s", rec.Code, rec.Body.String())
	}
	return out.Result.Items
}

// fashionSetBody is the purchase/set/buy body for a clothing set.
func fashionSetBody(s FashionSetData, price int64, coin string) string {
	items := make([]string, 0, len(s.Elements))
	for _, e := range s.Elements {
		items = append(items, fmt.Sprintf(`{"itemCode":%q}`, e))
	}
	return fmt.Sprintf(`{"deviceType":"Android","isSetitem":"1","itemType":"DRESS","language":"ja","price":%d,`+
		`"setitemCode":%q,"arrangement":"false","cpId":"avtplay","brandShopId":"","brandShopNo":"","coinUnit":%q,`+
		`"items":[%s]}`, price, s.Code, coin, strings.Join(items, ","))
}

func TestFashionSetsDefaultData(t *testing.T) {
	sets := fashionSetsFile.Get().Sets
	if len(sets) < 20 {
		t.Fatalf("%d default sets, want about 24", len(sets))
	}
	for _, s := range sets {
		var sum int64
		for _, code := range s.Elements {
			p, _, _, _ := ItemPrice(code)
			sum += p
		}
		if s.Price >= sum || s.Price < sum*8/10 {
			t.Errorf("%s: price %d vs elements %d, want a discount of up to 20 percent", s.Code, s.Price, sum)
		}
		for _, lang := range []string{"en", "zh-Hant", "ja", "ko", "th"} {
			if s.Names[lang] == "" {
				t.Errorf("%s: no %s name", s.Code, lang)
			}
		}
	}
}

// TestFashionSetList: the SET tab lists the sets with the keys the fashion parser reads, the first element's art,
// and a name in the request's language; an ANIMAL avatar sees only the sets without hair.
func TestFashionSetList(t *testing.T) {
	fashionSetFixture(t)
	sets := fashionSetsFile.Get().Sets
	rows := fashionSetList(t, nil)
	if len(rows) != len(sets) {
		t.Fatalf("SET rows = %d, want %d", len(rows), len(sets))
	}
	for i, row := range rows {
		s := sets[i]
		codes, _ := json.Marshal(row["elementItemCodes"])
		want, _ := json.Marshal(s.Elements)
		els, _ := row["elementItems"].([]any)
		var sum int64
		for _, code := range s.Elements {
			p, _, _, _ := ItemPrice(code)
			sum += p
		}
		if row["itemCode"] != s.Code || row["name"] != s.Names["en"] || row["price"] != float64(max(sum, s.Price)) || row["discountedPrice"] != float64(s.Price) ||
			row["discount"] != (sum > s.Price) ||
			row["paymentType"] != "GEM" || string(codes) != string(want) || len(els) != len(s.Elements) || row["itemID"] != float64(i+1) {
			t.Fatalf("row %d = %v, want set %s", i, row, s.Code)
		}
		img, _ := row["representImageURL"].(string)
		if img != itemImageURL(s.Elements[0], "example.com") || !strings.HasPrefix(img, "https://example.com/arts_item_dress_") || row["bigRepresentImageURL"] != img {
			t.Errorf("row %d picture %q, want the first element's dp.png", i, img)
		}
		el := els[0].(map[string]any)
		if el["itemCode"] != s.Elements[0] || el["itemId"] == float64(0) || el["existInven"] != false {
			t.Errorf("row %d element 0 = %v", i, el)
		}
	}
	h := http.Header{"Accept-Language": {"ja-JP,ja;q=0.9"}}
	if got := fashionSetList(t, h)[0]["name"]; got != sets[0].Names["ja"] {
		t.Errorf("ja name = %v, want %s", got, sets[0].Names["ja"])
	}
	if got := fashionSetName(sets[0], "zh-TW"); got != sets[0].Names["zh-Hant"] {
		t.Errorf("zh-TW name = %q", got)
	}

	animal, _ := servedFashionSets(NowFunc(), true)
	for _, s := range animal {
		if slices.ContainsFunc(s.Elements, itemcode.HumanOnly) {
			t.Errorf("animal list holds %s with hair", s.Code)
		}
	}
	if len(animal) == 0 || len(animal) >= len(sets) {
		t.Errorf("animal sees %d of %d sets, want some but not all", len(animal), len(sets))
	}
}

// TestFashionSetBuy: one buy spends the set price once through the ledger and grants every element.
func TestFashionSetBuy(t *testing.T) {
	fashionSetFixture(t)
	testutil.UseDatabase(t)
	s := fashionSetsFile.Get().Sets[0]
	acc, _ := phaseEAccount(t, 2000, nil)

	rec := postAs(handleModelHouseBuy, fashionSetBody(s, s.Price, "GEM"))
	if rec.Code != http.StatusOK {
		t.Fatalf("buy: status %d %s", rec.Code, rec.Body.String())
	}
	if acc.Gems != 2000-s.Price {
		t.Errorf("gems = %d, want %d", acc.Gems, 2000-s.Price)
	}
	owned := store.AccountOwnedCodes(acc)
	for _, code := range s.Elements {
		if !slices.Contains(owned, code) {
			t.Errorf("element %s not granted", code)
		}
	}
	var out struct {
		Result struct {
			Balance  int64    `json:"balance"`
			BuyItems []string `json:"buyItems"`
		} `json:"result"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || out.Result.Balance != 2000-s.Price || !slices.Equal(out.Result.BuyItems, s.Elements) {
		t.Errorf("buy reply %q", rec.Body.String())
	}
	lines, err := store.LedgerLines()
	n := 0
	for _, l := range lines {
		if strings.HasPrefix(l.Reason, "shop:fashionset:"+s.Code) {
			n++
		}
	}
	if err != nil || n != 1 {
		t.Errorf("ledger has %d lines for %s (%v), want exactly one charge", n, s.Code, err)
	}
	// A sell-back never pays more than the discounted share was paid.
	var back int64
	for _, code := range s.Elements {
		back += soldPrice(code, acc.PaidPrices[code])
	}
	if back > s.Price {
		t.Errorf("selling the set back pays %d, more than its %d price", back, s.Price)
	}
	// All pieces owned now: a second buy is refused as already purchased, nothing charged.
	rec = postAs(handleModelHouseBuy, fashionSetBody(s, s.Price, "GEM"))
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), errOwned) || acc.Gems != 2000-s.Price {
		t.Errorf("second buy: status %d %s gems %d, want %s and no charge", rec.Code, rec.Body.String(), acc.Gems, errOwned)
	}
}

// TestFashionSetBuyOwnedPiece: an owned piece is not granted twice and the full set price is charged.
func TestFashionSetBuyOwnedPiece(t *testing.T) {
	fashionSetFixture(t)
	testutil.UseDatabase(t)
	s := fashionSetsFile.Get().Sets[1]
	acc, _ := phaseEAccount(t, 2000, []string{s.Elements[0]})
	if rec := postAs(handleModelHouseBuy, fashionSetBody(s, s.Price, "GEM")); rec.Code != http.StatusOK {
		t.Fatalf("buy: status %d %s", rec.Code, rec.Body.String())
	}
	count := 0
	for _, c := range store.AccountInventoryCodes(acc) {
		if c == s.Elements[0] {
			count++
		}
	}
	if acc.Gems != 2000-s.Price || count != 1 || len(store.AccountOwnedCodes(acc)) != len(s.Elements) {
		t.Errorf("gems %d, owned piece x%d, %d owned: want price charged, no duplicate, set complete", acc.Gems, count, len(store.AccountOwnedCodes(acc)))
	}
}

// TestFashionSetBuyRefusals: too few Gems, a wrong price, Cash, a changed element list and an unknown set are
// refused with nothing spent and nothing granted.
func TestFashionSetBuyRefusals(t *testing.T) {
	fashionSetFixture(t)
	testutil.UseDatabase(t)
	s := fashionSetsFile.Get().Sets[2]

	poor, _ := phaseEAccount(t, s.Price-1, nil)
	rec := postAs(handleModelHouseBuy, fashionSetBody(s, s.Price, "GEM"))
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), errNoMoney) {
		t.Errorf("not enough gems: status %d %s, want %s", rec.Code, rec.Body.String(), errNoMoney)
	}
	if poor.Gems != s.Price-1 || len(poor.InventoryCodes) != 0 {
		t.Errorf("not enough gems: gems %d, inventory %v: a refused buy changed the account", poor.Gems, poor.InventoryCodes)
	}

	acc, _ := phaseEAccount(t, 2000, nil)
	short := s
	short.Elements = s.Elements[:1]
	unknown := s
	unknown.Code = "GUCS0ZZZZ"
	for name, body := range map[string]string{
		"wrong price": fashionSetBody(s, s.Price-1, "GEM"),
		"cash":        fashionSetBody(s, s.Price, "CASH"),
		"elements":    fashionSetBody(short, s.Price, "GEM"),
		"unknown set": fashionSetBody(unknown, s.Price, "GEM"),
	} {
		if rec := postAs(handleModelHouseBuy, body); rec.Code != http.StatusBadRequest {
			t.Errorf("%s: status %d %s, want 400", name, rec.Code, rec.Body.String())
		}
		if acc.Gems != 2000 || len(acc.InventoryCodes) != 0 {
			t.Errorf("%s: gems %d, inventory %v: a refused buy changed the account", name, acc.Gems, acc.InventoryCodes)
		}
	}

	// An ANIMAL avatar cannot buy a set with hair.
	var withHair FashionSetData
	for _, x := range fashionSetsFile.Get().Sets {
		if slices.ContainsFunc(x.Elements, itemcode.HumanOnly) {
			withHair = x
			break
		}
	}
	acc.Gender = "ANIMAL"
	if rec := postAs(handleModelHouseBuy, fashionSetBody(withHair, withHair.Price, "GEM")); rec.Code != http.StatusBadRequest || acc.Gems != 2000 {
		t.Errorf("animal buys hair set: status %d gems %d", rec.Code, acc.Gems)
	}
}

func TestFashionSetsLoadRefuses(t *testing.T) {
	fashionSetFixture(t)
	good := fashionSetsFile.Get().Sets[0]
	set := func(code string, element string, price int64) string {
		return fmt.Sprintf(`{"code":%q,"names":{"en":"n"},"elements":[%q],"price":%d}`, code, element, price)
	}
	wrap := func(sets ...string) string {
		return `{"origin":"cherry","note":"x","sets":[` + strings.Join(sets, ",") + `]}`
	}
	cases := map[string]string{
		"origin":       `{"origin":"ops","note":"x","sets":[]}`,
		"prefix":       wrap(set("GUMH00001", good.Elements[0], 10)),
		"item code":    wrap(set("CUHA00001", good.Elements[0], 10)),
		"zero price":   wrap(set("GUCS00001", good.Elements[0], 0)),
		"not clothing": wrap(set("GUCS00001", "RUCH0011X", 10)),
		"face part":    wrap(set("GUCS00001", "CUEY0000Q", 10)),
		"no art":       wrap(set("GUCS00001", "CUTO0099Z", 10)),
		"above sum":    wrap(set("GUCS00001", good.Elements[0], 100000)),
		"language":     wrap(`{"code":"GUCS00001","names":{"en":"n","fr":"x"},"elements":["` + good.Elements[0] + `"],"price":10}`),
		"no en":        wrap(`{"code":"GUCS00001","names":{"ja":"x"},"elements":["` + good.Elements[0] + `"],"price":10}`),
		"unknown key":  `{"origin":"cherry","note":"x","sets":[],"extra":1}`,
	}
	for name, body := range cases {
		path := filepath.Join(t.TempDir(), "fashionsets.json")
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		fashionSetsFile.Reset()
		if err := fashionSetsFile.LoadFrom(path); err == nil {
			t.Errorf("%s: loaded, want a refusal", name)
		}
	}
}
