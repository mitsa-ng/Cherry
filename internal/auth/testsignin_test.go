package auth

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func (e *testEnv) armTest(target string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	e.s.HandleAdminTestSignIn(rec, httptest.NewRequest(http.MethodPost, target, nil))
	return rec
}

// The test window signs one address in without Discord, only while open; other addresses, a forged test code and a reused
// code still fail, and closing the window restores the Discord redirect.
func TestTestSignInWindow(t *testing.T) {
	env := newEnv(t, discordConfig(t))
	toDiscord := func(ip string) bool {
		rec := env.get(startTarget(nil), ip)
		return rec.Code == http.StatusFound && strings.HasPrefix(rec.Header().Get("Location"), "https://discord.com/")
	}
	if !toDiscord(testIP) {
		t.Fatal("start without a window does not go to Discord")
	}
	if rec := env.armTest("/admin/test-signin?ip=" + testIP + "&minutes=30&as=sim"); rec.Code != http.StatusOK {
		t.Fatalf("arm = %d %s", rec.Code, rec.Body.String())
	}
	for _, bad := range []string{"?ip=x&minutes=30", "?ip=" + testIP + "&minutes=99999", "?ip=" + testIP + "&minutes=5&as=bad%20name"} {
		if rec := env.armTest("/admin/test-signin" + bad); rec.Code != http.StatusBadRequest {
			t.Errorf("arm %s = %d, want 400", bad, rec.Code)
		}
	}
	if !toDiscord("198.51.100.9") {
		t.Fatal("another address skipped Discord")
	}
	rec := env.get(startTarget(nil), testIP)
	cb := rec.Header().Get("Location")
	if rec.Code != http.StatusFound || !strings.HasPrefix(cb, "/auth/v1/discord/callback?code=test:") {
		t.Fatalf("start in the window = %d %q, want the test callback", rec.Code, cb)
	}
	rec = env.get(cb, testIP)
	_, q := location(t, rec)
	ticket := q.Get("ticket")
	if ticket == "" || q.Get("error") != "" {
		t.Fatalf("test callback = %v, want a ticket", q)
	}
	if rec := env.exchange(ticket, testVerifier, testIP); rec.Code != http.StatusOK {
		t.Fatalf("exchange = %d %s", rec.Code, rec.Body.String())
	}
	// A forged code and a reused one are denied (the attempt has a fresh server state each time).
	u, _ := url.Parse(cb)
	for _, code := range []string{"test:forged", u.Query().Get("code")} {
		rec := env.get(startTarget(nil), testIP)
		_, sq := location(t, rec)
		rec = env.get("/auth/v1/discord/callback?code="+url.QueryEscape(code)+"&state="+sq.Get("state"), testIP)
		if _, q := location(t, rec); q.Get("error") != "denied" {
			t.Errorf("code %q = %v, want error=denied", code, q)
		}
	}
	env.now = env.now.Add(31 * time.Minute)
	if !toDiscord(testIP) {
		t.Fatal("start after the window does not go to Discord")
	}
	env.now = env.now.Add(-31 * time.Minute)
	env.armTest("/admin/test-signin?ip=" + testIP + "&minutes=0")
	if !toDiscord(testIP) {
		t.Fatal("start after closing does not go to Discord")
	}
}
