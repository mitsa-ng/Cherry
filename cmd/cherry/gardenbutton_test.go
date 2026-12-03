package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"cherry/internal/store"
	"cherry/internal/testutil"
)

// TestAdminGardenButtonChecks: the loopback route refuses a picture the client has not got and removing a button that is
// not there, and adds nothing on a refusal.
func TestAdminGardenButtonChecks(t *testing.T) {
	testutil.UseDatabase(t)
	post := func(form url.Values) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, "/admin/garden-button", strings.NewReader(form.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		handleAdminGardenButton(w, r)
		return w
	}
	if w := post(url.Values{"icon": {"no-such-picture"}, "label": {"Story"}, "link": {"goSomewhere(storygacha)"}}); w.Code != http.StatusBadRequest {
		t.Errorf("unknown picture = %d %s, want 400", w.Code, w.Body)
	}
	if w := post(url.Values{"remove": {"no-such-picture"}}); w.Code != http.StatusBadRequest {
		t.Errorf("remove a missing button = %d %s, want 400", w.Code, w.Body)
	}
	if list, err := store.GardenButtonList(); err != nil || len(list) != 0 {
		t.Errorf("buttons = %v, %v; want none", list, err)
	}
	w := httptest.NewRecorder()
	handleAdminGardenButton(w, httptest.NewRequest(http.MethodPut, "/admin/garden-button", nil))
	if w.Code != http.StatusMethodNotAllowed {
		t.Errorf("PUT = %d, want 405", w.Code)
	}
}
