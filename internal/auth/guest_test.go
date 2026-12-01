package auth

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"cherry/internal/store"
)

// A guest start comes back to the callback without Discord; each one makes a new guest identity, which may sign up whatever
// auth.signup says. A forged or reused guest code is denied.
func TestGuestSignIn(t *testing.T) {
	env := newEnv(t, discordConfig(t)) // signup allowlist by default in discord mode
	guest := func() (code, ticket string) {
		t.Helper()
		rec := env.get(strings.Replace(startTarget(nil), "/auth/v1/discord/start", "/auth/v1/guest/start", 1), testIP)
		cb := rec.Header().Get("Location")
		if rec.Code != http.StatusFound || !strings.HasPrefix(cb, "/auth/v1/discord/callback?code=guest:") {
			t.Fatalf("guest start = %d %q", rec.Code, cb)
		}
		u, _ := url.Parse(cb)
		rec = env.get(cb, testIP)
		_, q := location(t, rec)
		if q.Get("ticket") == "" {
			t.Fatalf("guest callback = %v", q)
		}
		return u.Query().Get("code"), q.Get("ticket")
	}
	code, ticket := guest()
	if rec := env.exchange(ticket, testVerifier, testIP); rec.Code != http.StatusOK {
		t.Fatalf("exchange = %d %s", rec.Code, rec.Body.String())
	}
	_, ticket2 := guest()
	if rec := env.exchange(ticket2, testVerifier, testIP); rec.Code != http.StatusOK {
		t.Fatalf("second exchange = %d %s", rec.Code, rec.Body.String())
	}
	store.AccountsMu.Lock()
	guests := store.GuestAccountsLocked()
	store.AccountsMu.Unlock()
	if len(guests) != 2 || guests[0].Identity == guests[1].Identity {
		t.Fatalf("guest accounts = %d, want two different identities", len(guests))
	}
	for _, bad := range []string{"guest:forged", code} {
		rec := env.get(startTarget(nil), testIP) // a fresh attempt for the callback's state
		loc, _ := location(t, rec)
		u, _ := url.Parse(loc)
		rec = env.get("/auth/v1/discord/callback?code="+url.QueryEscape(bad)+"&state="+u.Query().Get("state"), testIP)
		if _, q := location(t, rec); q.Get("error") != "denied" {
			t.Errorf("code %q = %v, want error=denied", bad, q)
		}
	}
	if rec := env.get("/auth/v1/guest/start?challenge=x", testIP); rec.Code != http.StatusBadRequest {
		t.Errorf("malformed guest start = %d", rec.Code)
	}
}
