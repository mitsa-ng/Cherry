package assets

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

func listAs(t *testing.T, s *Store, ip string) string {
	t.Helper()
	r := httptest.NewRequest(http.MethodGet, "/arts_animation_ini_00001/update_tw.ini", nil)
	r.RemoteAddr = ip + ":5555"
	rec := httptest.NewRecorder()
	if !s.ServeRoute(rec, r) {
		t.Fatal("list not handled")
	}
	return rec.Body.String()
}

func checkAs(s *Store, ip string) string {
	rec := httptest.NewRecorder()
	s.WriteCheckResource2For(rec, ip)
	return rec.Body.String()
}

func TestPackRefetchWindow(t *testing.T) {
	f := newFakeR2(t)
	entries := fixture(t, f)
	packs := packFixture(t, f)
	s, _ := webStore(t, f)
	plainList, plainCheck := listAs(t, s, "9.9.9.9"), checkAs(s, "9.9.9.9")
	now := time.Now()
	s.ArmPackRefetch("1.2.3.4", now.Add(time.Hour), now)

	for _, ip := range []string{"9.9.9.9", "1.2.3.40"} { // unarmed: byte-identical
		if listAs(t, s, ip) != plainList || checkAs(s, ip) != plainCheck {
			t.Errorf("%s got a changed reply", ip)
		}
	}
	list, check := listAs(t, s, "1.2.3.4"), checkAs(s, "1.2.3.4")
	p := packs[23]
	want := "[start=1,end=1,size=" + strconv.FormatInt(p.Size, 10) + ",/../" + p.Dir + "/" + strings.Repeat("./", PackGeneration+1) + p.Name + ":version=" + strings.ToUpper(p.MD5) + "]"
	if !strings.Contains(list, want) || strings.Contains(list, "/../"+p.Dir+"/"+strings.Repeat("./", PackGeneration)+p.Name+":") {
		t.Errorf("armed list lacks %s", want)
	}
	if check == plainCheck || strings.Contains(check, `"animation":"`+strconv.Itoa(AnimationVersion(entries["animation"], aliasPacks(packs, PackGeneration)))+`"`) {
		t.Errorf("armed checkresource2 = %s, plain %s", check, plainCheck)
	}
	if strings.Replace(check, `"animation":"`, "", 1) == "" || strings.Count(check, `"sound"`) != 1 {
		t.Errorf("bad check %s", check)
	}

	s.ArmPackRefetch("1.2.3.4", now.Add(-time.Second), now) // expired window = closed
	if listAs(t, s, "1.2.3.4") != plainList || checkAs(s, "1.2.3.4") != plainCheck {
		t.Error("closed window still aliased")
	}
	s.ArmPackRefetch("1.2.3.4", now.Add(time.Hour), now)
	s.refetch["1.2.3.4"] = now.Add(-time.Minute) // lapsed by the clock
	if listAs(t, s, "1.2.3.4") != plainList {
		t.Error("lapsed window still aliased")
	}
}

// The alias request, raw and as libcurl normalises it, serves the pack bytes and is never a redirect.
func TestPackAliasURLsServe(t *testing.T) {
	f := newFakeR2(t)
	fixture(t, f)
	packs := packFixture(t, f)
	s, _ := webStore(t, f)
	w := packs[23]
	for _, target := range []string{
		"/arts_animation_tw_00001/../world/./" + w.Name,
		"/arts_animation_tw_00001/../world/././" + w.Name, // generation 2 (a refetch window over PackGeneration 1)
		"/world/" + w.Name,
	} {
		rec, ok := get(t, s, target)
		if !ok || rec.Code != http.StatusOK || rec.Body.String() != string(f.objs["static/world/"+w.Name]) {
			t.Errorf("%s: handled=%v code=%d", target, ok, rec.Code)
		}
	}
}
