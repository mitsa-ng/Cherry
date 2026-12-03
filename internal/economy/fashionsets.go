package economy

import (
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"cherry/data"
	"cherry/internal/itemcode"
	"cherry/internal/opdata"
	"cherry/internal/store"
)

// Fashion Shop SET tab (GET shop/fashion/itemlist/SET) and its purchase. The row carries elementItems and
// elementItemCodes (sShopItem::SetParserJSON, sShopItemElement::SetParserJSON; research-CDE section D); a tap on
// buy posts POST purchase/set/buy, the route the Model House uses, so handleModelHouseBuy hands a GUCS code to
// fashionSetBuy and both kinds share buySet. Not device-verified: the row's itemID and element itemType values,
// and the itemType/isSetitem the fashion layer sends (the server ignores both and goes by the set code).

// FashionSets is the SET tab's list (data/fashionsets.json; an operator file replaces it). Strict JSON: unknown
// keys are an error. Cherry-made, not original game data.
//
//	origin       must be "cherry"
//	note         says the sets are Cherry-made; text for operators, not sent to the client
//	sets         zero or more sets; with none the tab stays empty
//	  code         GUCS and five base-36 characters (0-9, A-Z). CS is not one of the client's category letters, so no
//	               original item code equals it, and itemcode.ID refuses it.
//	  names        the set's name by language: "en" is required, "zh-Hant", "ja", "ko" and "th" are used when the
//	               request's Accept-Language starts with them (zh-TW and zh-HK count as zh-Hant), else "en"
//	  elements     1 to 12 Fashion Shop clothing codes (CU HA, ON, TO, PA, SH, AH, AE, FE): on sale, with art, no
//	               duplicates. The set's picture is the first element's art.
//	  price        Gems for the whole set (never Cash), at most the sum of the elements' table prices; the server
//	               checks the client's copy against it
type FashionSets struct {
	Origin string           `json:"origin"`
	Note   string           `json:"note"`
	Sets   []FashionSetData `json:"sets"`
}

// FashionSetData is one Cherry-made clothing set (see FashionSets).
type FashionSetData struct {
	Code     string            `json:"code"`
	Names    map[string]string `json:"names"`
	Elements []string          `json:"elements"`
	Price    int64             `json:"price"`
}

var fashionSetsFile = opdata.New("fashionsets.json", data.FashionSetsJSON, checkFashionSets, verifyFashionSets)

// ActiveFashionSets is the SET tab's list in use.
func ActiveFashionSets() *FashionSets { return fashionSetsFile.Get() }

const fashionSetCodePrefix = "GUCS"

// fashionSetSlots are the clothing categories a set may hold: what the Fashion Shop tabs sell, without faces.
var fashionSetSlots = []string{"HA", "ON", "TO", "PA", "SH", "AH", "AE", "FE"}

var fashionSetLangs = []string{"zh-Hant", "ja", "ko", "th"}

func checkFashionSets(m *FashionSets) error {
	if m.Origin != "cherry" {
		return errors.New(`origin must be "cherry": the fashion sets are Cherry-made`)
	}
	if strings.TrimSpace(m.Note) == "" {
		return errors.New("note must say that the sets are Cherry-made")
	}
	seen := map[string]bool{}
	for i, s := range m.Sets {
		where := fmt.Sprintf("sets[%d] (%s)", i+1, s.Code)
		if len(s.Code) != 9 || !strings.HasPrefix(s.Code, fashionSetCodePrefix) || strings.Trim(s.Code[4:], "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ") != "" {
			return fmt.Errorf("%s: code must be %s and five characters 0-9 A-Z", where, fashionSetCodePrefix)
		}
		if _, ok := itemcode.ID(s.Code); ok {
			return fmt.Errorf("%s: code decodes as a client item code: choose another", where)
		}
		switch {
		case seen[s.Code]:
			return fmt.Errorf("%s: code is used twice", where)
		case strings.TrimSpace(s.Names["en"]) == "":
			return fmt.Errorf("%s: names.en must not be empty", where)
		case s.Price < 1:
			return fmt.Errorf("%s: price must be at least 1 Gem", where)
		case len(s.Elements) < 1 || len(s.Elements) > 12:
			return fmt.Errorf("%s: elements must name 1 to 12 item codes", where)
		}
		for lang, name := range s.Names {
			if lang != "en" && !slices.Contains(fashionSetLangs, lang) || strings.TrimSpace(name) == "" {
				return fmt.Errorf("%s: names.%s must be en, zh-Hant, ja, ko or th and not empty", where, lang)
			}
		}
		seen[s.Code] = true
		elements := map[string]bool{}
		for _, code := range s.Elements {
			if _, ok := itemcode.ID(code); !ok || !strings.HasPrefix(code, "CU") || !slices.Contains(fashionSetSlots, code[2:4]) {
				return fmt.Errorf("%s: element %q must be a canonical clothing code (CU %s)", where, code, strings.Join(fashionSetSlots, ", "))
			}
			if elements[code] {
				return fmt.Errorf("%s: element %s is listed twice", where, code)
			}
			elements[code] = true
		}
	}
	return nil
}

// verifyFashionSets checks each element against the item archive at startup (a Fashion Shop item with art, like a
// shop listing) and the price against the sum of the element prices.
func verifyFashionSets(m *FashionSets) error {
	for _, s := range m.Sets {
		var sum int64
		for _, code := range s.Elements {
			if _, k := classify(code); k != kindFashion || artVerifiable() && !itemAvailable(code) {
				return fmt.Errorf("sets (%s): element %s is not a Fashion Shop item with art in the item archive", s.Code, code)
			}
			p, cash, _, _ := ItemPrice(code)
			if cash {
				return fmt.Errorf("sets (%s): element %s is sold for Cash, a set is Gems only", s.Code, code)
			}
			sum += p
		}
		if s.Price > sum {
			return fmt.Errorf("sets (%s): price %d is above the elements' %d Gems", s.Code, s.Price, sum)
		}
	}
	return nil
}

// servedFashionSets are the sets offered now, in file order: every element is a catalog item and on sale, and for
// an ANIMAL avatar none is human-only (hair). The row index (itemID) is the set's place in the whole file.
func servedFashionSets(now time.Time, animal bool) (sets []FashionSetData, index []int) {
	c := loadCatalog()
	for i, s := range ActiveFashionSets().Sets {
		ok := true
		for _, code := range s.Elements {
			ok = ok && c.byCode[code] != nil && onSale(code, now) && !(animal && itemcode.HumanOnly(code))
		}
		if ok {
			sets, index = append(sets, s), append(index, i)
		}
	}
	return
}

// fashionSetName picks the name for the request's Accept-Language (the Android client sends its game language).
func fashionSetName(s FashionSetData, acceptLanguage string) string {
	tag := strings.ToLower(strings.TrimSpace(strings.SplitN(strings.SplitN(acceptLanguage, ",", 2)[0], ";", 2)[0]))
	lang := ""
	switch {
	case strings.HasPrefix(tag, "zh-tw"), strings.HasPrefix(tag, "zh-hk"), strings.HasPrefix(tag, "zh-hant"):
		lang = "zh-Hant"
	case strings.HasPrefix(tag, "ja"):
		lang = "ja"
	case strings.HasPrefix(tag, "ko"):
		lang = "ko"
	case strings.HasPrefix(tag, "th"):
		lang = "th"
	}
	if n := s.Names[lang]; n != "" {
		return n
	}
	return s.Names["en"]
}

// fashionSetRow is one set as the fashion parser reads it (the keys of sShopItem and sShopItemElement). The row
// keeps the fashion casing representImageURL, not the Model House's representImageUrl.
func fashionSetRow(s FashionSetData, index int, r *http.Request, owned []string) map[string]any {
	c := loadCatalog()
	elements := make([]map[string]any, 0, len(s.Elements))
	var sum int64
	for _, code := range s.Elements {
		price, _, _, _ := ItemPrice(code)
		sum += price
		elements = append(elements, map[string]any{
			"itemId": c.byCode[code].ID, "itemCode": code, "conflictCode": "", "representImageURL": itemImageURL(code, r.Host),
			"name": "", "description": "", "sellingIconType": "", "itemType": "DRESS", "specialEffects": "", "sellingEnd": "",
			"price": price, "discountedPrice": price, "existInven": slices.Contains(owned, code),
			"soldout": false, "discount": false, "selling": true, "display": true,
		})
	}
	img := itemImageURL(s.Elements[0], r.Host)
	// The client strikes price through above discountedPrice, so price is the pieces' total.
	return map[string]any{
		"itemID": index + 1, "itemCode": s.Code, "name": fashionSetName(s, r.Header.Get("Accept-Language")),
		"representImageURL": img, "bigRepresentImageURL": img, "price": max(sum, s.Price), "discountedPrice": s.Price,
		"discount": sum > s.Price, "paymentType": "GEM", "sellingIconType": "", "specialEffects": "", "sellingEnd": "", "discountEnd": "",
		"roomSize": 0, "dyeType": 0, "soldout": false, "selling": true, "display": true,
		"elementItemCodes": s.Elements, "elementItems": elements,
	}
}

// fashionSetRows answers the SET tab.
func fashionSetRows(r *http.Request, now time.Time) []map[string]any {
	animal := requesterAnimal(r)
	served, index := servedFashionSets(now, animal)
	var owned []string
	store.AccountsMu.Lock()
	if acc := store.SessionAccountLocked(r); acc != nil {
		owned = store.AccountOwnedCodes(acc)
	}
	store.AccountsMu.Unlock()
	rows := make([]map[string]any, 0, len(served))
	for i, s := range served {
		rows = append(rows, fashionSetRow(s, index[i], r, owned))
	}
	return rows
}

// fashionSetBuy serves purchase/set/buy for a GUCS code. Gems only, at the set's price whatever the client's
// itemType. Owned elements: the pieces the player already has are not granted again and the price stays the set
// price (the popup shows one fixed price); a set whose every piece is owned is refused with 61009, as a single
// owned garment is. An ANIMAL avatar cannot buy a set with hair (refused as unknown, before any spend).
func fashionSetBuy(w http.ResponseWriter, r *http.Request, raw []byte, req modelHouseBuyReq) {
	served, _ := servedFashionSets(NowFunc(), false)
	i := slices.IndexFunc(served, func(s FashionSetData) bool { return s.Code == req.SetItemCode })
	if i < 0 {
		shopError(w, r, raw, errUnknown, "unknown set")
		return
	}
	s := served[i]
	var sum int64
	for _, code := range s.Elements {
		p, _, _, _ := ItemPrice(code)
		sum += p
	}
	buySet(w, r, raw, req, setOffer{
		ledger: "shop:fashionset:" + s.Code, price: s.Price, elements: s.Elements,
		begin: func(acc *store.Account) (string, error) {
			if acc.Gender == "ANIMAL" && slices.ContainsFunc(s.Elements, itemcode.HumanOnly) {
				return errUnknown, nil
			}
			owned := store.AccountOwnedCodes(acc)
			if !slices.ContainsFunc(s.Elements, func(code string) bool { return !slices.Contains(owned, code) }) {
				return errOwned, nil
			}
			return "", nil
		},
		grant: func(acc *store.Account) []string {
			owned := store.AccountOwnedCodes(acc)
			var missing []string
			paid := map[string]int64{} // the discount spread over the pieces, so a sell-back never pays more than was paid
			for _, code := range s.Elements {
				if slices.Contains(owned, code) {
					continue
				}
				missing = append(missing, code)
				if p, _, _, _ := ItemPrice(code); s.Price < sum {
					paid[code] = p * s.Price / sum
				}
			}
			acc.InventoryCodes = store.AppendUniqueItemCodes(store.AccountInventoryCodes(acc), missing)
			acc.PaidPrices = withPaid(acc.PaidPrices, paid)
			return s.Elements
		},
	})
}
