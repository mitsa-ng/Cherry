package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"cherry/internal/economy"
	"cherry/internal/store"
	"cherry/internal/web"
)

// handleAdminGardenButton is the loopback way to the Garden event buttons when the staff panel is off (naot-server):
// GET lists the buttons and the pictures to choose from; POST icon, label, link (a home menu link type) adds one, with the
// staff panel's checks; POST remove=<icon> removes one.
func handleAdminGardenButton(w http.ResponseWriter, r *http.Request) {
	reply := func(code int, v any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(code)
		_ = json.NewEncoder(w).Encode(v)
	}
	switch r.Method {
	case http.MethodGet:
		icons, err := economy.IconEffectSymbols()
		if err != nil {
			reply(http.StatusServiceUnavailable, map[string]string{"error": err.Error()})
			return
		}
		list, err := store.GardenButtonList()
		if err != nil {
			reply(http.StatusServiceUnavailable, map[string]string{"error": err.Error()})
			return
		}
		reply(http.StatusOK, map[string]any{"buttons": list, "icons": icons})
		return
	case http.MethodPost:
	default:
		reply(http.StatusMethodNotAllowed, map[string]string{"error": "GET or POST"})
		return
	}
	if icon := r.FormValue("remove"); icon != "" {
		if err := store.RemoveGardenButton(icon, "admin-loopback"); err != nil {
			reply(http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		reply(http.StatusOK, map[string]string{"removed": icon})
		return
	}
	b := store.GardenButton{Icon: r.FormValue("icon"), Label: r.FormValue("label")}
	if !economy.IsIconEffectSymbol(b.Icon) && !economy.GardenIconLive(b.Icon) {
		reply(http.StatusBadRequest, map[string]string{"error": "icon is not a Garden picture (GET lists them)"})
		return
	}
	for _, m := range web.MenuLinks() {
		if m.Link == r.FormValue("link") {
			b.Link, b.Detail = m.Link, m.Detail
		}
	}
	if b.Link == "" {
		reply(http.StatusBadRequest, map[string]string{"error": "link is not a home menu link type"})
		return
	}
	if err := store.AddGardenButton(b, "admin-loopback", time.Now()); err != nil {
		code := http.StatusServiceUnavailable
		if errors.Is(err, store.ErrBadInput) {
			code = http.StatusBadRequest
		}
		reply(code, map[string]string{"error": err.Error()})
		return
	}
	reply(http.StatusOK, b)
}
