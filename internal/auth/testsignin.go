package auth

import (
	"fmt"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"

	"cherry/internal/config"
	"cherry/internal/httpx"
)

// Test sign-in (naot-server): an operator on the host opens a short window for one client address through the loopback
// admin port; a sign-in start from that address during the window skips Discord and signs in as test-<name>. The callback
// code is a one-time random token the server minted, so nothing a client sends can choose the identity, and outside a
// window the discord mode is unchanged.

const maxTestWindow = 12 * time.Hour

type testSignIn struct {
	mu    sync.Mutex
	ip    string
	name  string
	until time.Time
	codes map[string]testCode // one-time callback codes
}

type testCode struct {
	identity string
	created  time.Time
}

// arm opens the window for ip until the given time, signing in as test-<name>.
func (t *testSignIn) arm(ip, name string, until time.Time) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.ip, t.name, t.until = ip, name, until
	if t.codes == nil {
		t.codes = map[string]testCode{}
	}
}

// mint returns a one-time callback code when ip is inside the open window.
func (t *testSignIn) mint(ip string, now time.Time) (string, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.ip == "" || ip != t.ip || !now.Before(t.until) {
		return "", false
	}
	for k, c := range t.codes {
		if now.Sub(c.created) > attemptTTL {
			delete(t.codes, k)
		}
	}
	code := "test:" + randomToken(32)
	t.codes[code] = testCode{identity: "test-" + t.name, created: now}
	return code, true
}

// take consumes a callback code the window minted.
func (t *testSignIn) take(code string, now time.Time) (string, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	c, ok := t.codes[code]
	delete(t.codes, code)
	if !ok || now.Sub(c.created) > attemptTTL {
		return "", false
	}
	return c.identity, true
}

// HandleAdminTestSignIn: POST /admin/test-signin?ip=<address>&minutes=<1..720>&as=<name> on the loopback admin port opens
// the window (minutes=0 closes it). It answers the identity and the end time.
func (s *Service) HandleAdminTestSignIn(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		httpx.WriteJSON(w, http.StatusMethodNotAllowed, `{"error":"POST"}`)
		return
	}
	q := r.URL.Query()
	ip := net.ParseIP(q.Get("ip"))
	minutes, err := strconv.Atoi(q.Get("minutes"))
	name := q.Get("as")
	if name == "" {
		name = "sim"
	}
	d := time.Duration(minutes) * time.Minute
	if ip == nil || err != nil || d < 0 || d > maxTestWindow || !config.ValidDevName(name) {
		httpx.WriteJSON(w, http.StatusBadRequest, `{"error":"want ip, minutes 0..720 and as=[A-Za-z0-9_-], 1..24"}`)
		return
	}
	until := s.Now().Add(d)
	s.test.arm(ip.String(), name, until)
	s.logger.Printf("cherry: auth test sign-in window for test-%s until %s", name, until.Format(time.RFC3339))
	httpx.WriteJSON(w, http.StatusOK, fmt.Sprintf(`{"identity":"test-%s","until":%q}`, name, until.Format(time.RFC3339)))
}
