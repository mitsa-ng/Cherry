package web

import (
	"net/http"
	"strings"
	"testing"
)

// TestAvatarChatMenuRowAndBadge: the home menu has a 1:1 chat row (label Chat, the messages picture), and CHAT in
// badge/infos is 0 without a session (the count itself is the talk list's, tested in lpn).
func TestAvatarChatMenuRowAndBadge(t *testing.T) {
	if n := len(homeLinks); n != 59 {
		t.Fatalf("home menu has %d rows, want 59", n)
	}
	if row, ok := homeRowOf("goSomewhere(avatarChat)"); !ok || row.Name != "Chat" || row.Image != "cherry/menu/messages.png" {
		t.Fatalf("chat row = %+v (found %t)", row, ok)
	}
	if rec := serve(t, http.MethodGet, "/v4/badge/infos/"); !strings.Contains(rec.Body.String(), `"CHAT":0`) {
		t.Fatalf("badge body %s has no CHAT 0", rec.Body.String())
	}
}

// homeRowOf is the home menu row of link type lt.
func homeRowOf(lt string) (homeIconRow, bool) {
	for _, row := range homeIconRows() {
		if row.LinkType == lt {
			return row, true
		}
	}
	return homeIconRow{}, false
}
