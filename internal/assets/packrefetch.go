package assets

import (
	"fmt"
	"net"
	"net/http"
	"strconv"
	"time"

	"cherry/internal/httpx"
)

// Pack refetch (experiment, naot-server): the client downloads by comparing the list with its local records and never checks
// that the file still exists, so a pack the game's Optimize deleted is never asked for again. An address in a window gets the
// animation list with each pack under the alias path "../<dir>/./<name>" (same size and MD5): a record the client has not
// seen, so it fetches the pack again, and a new animation version in checkresource2 so it re-reads the list. Everyone else
// gets the original replies. The client asks /arts_animation_<lang>_<v>/../<dir>/./<name>; libcurl removes the dot segments,
// so it reaches the server as /<dir>/<name> (packRel also accepts the un-normalised form, which web/http.go sends to
// ServeRoute before the mux could redirect it).

const maxRefetchWindow = 12 * time.Hour

// aliasAnimation renders the animation list with the aliased pack records and its version.
func aliasAnimation(m *Manifest, ov *overlaySet, packs []PackEntry) (string, int) {
	alias := make([]PackEntry, len(packs))
	for i, p := range packs {
		p.Name = "./" + p.Name
		alias[i] = p
	}
	m = &Manifest{Cat: m.Cat, Entries: withOverlay(m.Entries, ov)}
	return m.IniBody(alias), AnimationVersion(m.Entries, alias)
}

// ArmPackRefetch opens the window for ip until the given time; a time not after now closes it.
func (s *Store) ArmPackRefetch(ip string, until, now time.Time) {
	s.refetchMu.Lock()
	defer s.refetchMu.Unlock()
	for k, t := range s.refetch {
		if !now.Before(t) {
			delete(s.refetch, k)
		}
	}
	if !now.Before(until) {
		delete(s.refetch, ip)
		return
	}
	if s.refetch == nil {
		s.refetch = map[string]time.Time{}
	}
	s.refetch[ip] = until
}

func (s *Store) refetchArmed(ip string, now time.Time) bool {
	s.refetchMu.Lock()
	defer s.refetchMu.Unlock()
	t, ok := s.refetch[ip]
	return ok && now.Before(t)
}

// HandleAdminPackRefetch: POST /admin/pack-refetch?ip=<address>&minutes=<0..720> opens the window (0 closes it); GET lists the
// open windows. Loopback admin port only.
func HandleAdminPackRefetch(w http.ResponseWriter, r *http.Request) {
	s := Archive
	if s == nil {
		httpx.WriteJSON(w, http.StatusServiceUnavailable, `{"error":"no archive"}`)
		return
	}
	now := time.Now()
	switch r.Method {
	case http.MethodGet:
		s.refetchMu.Lock()
		defer s.refetchMu.Unlock()
		out := "["
		for ip, t := range s.refetch {
			if now.Before(t) {
				if len(out) > 1 {
					out += ","
				}
				out += fmt.Sprintf(`{"ip":%q,"until":%q}`, ip, t.Format(time.RFC3339))
			}
		}
		httpx.WriteJSON(w, http.StatusOK, out+"]")
	case http.MethodPost:
		q := r.URL.Query()
		ip := net.ParseIP(q.Get("ip"))
		minutes, err := strconv.Atoi(q.Get("minutes"))
		d := time.Duration(minutes) * time.Minute
		if ip == nil || err != nil || d < 0 || d > maxRefetchWindow {
			httpx.WriteJSON(w, http.StatusBadRequest, `{"error":"want ip and minutes 0..720"}`)
			return
		}
		s.ArmPackRefetch(ip.String(), now.Add(d), now)
		httpx.WriteJSON(w, http.StatusOK, fmt.Sprintf(`{"ip":%q,"until":%q}`, ip.String(), now.Add(d).Format(time.RFC3339)))
	default:
		httpx.WriteJSON(w, http.StatusMethodNotAllowed, `{"error":"GET or POST"}`)
	}
}
