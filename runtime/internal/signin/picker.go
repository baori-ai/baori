package signin

import (
	_ "embed"
	"html/template"
	"net/http"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/store"
)

// pendingPicker is the kind of record that admits the person who signed in to the Picker page, once.
const pendingPicker = "picker"

//go:embed picker.html
var pickerText string

// pickerShown is what the Picker page holds: the short-lived access token, the client id and the app id, never the
// refresh token or the client secret.
type pickerShown struct {
	Connection string
	Token      string
	Client     string
	App        string
	Nonce      string
}

// pickerTicket admits the person who signed in to a connection that picks files to its Picker page, once and
// for LinkLife; it is empty when the ticket cannot be kept.
func (s *Service) pickerTicket(row rowKey) string {
	value, err := RandomText(s.cfg.Random, 24)
	if err != nil {
		return ""
	}
	err = s.cfg.Store.SavePending(store.Pending{
		Kind: pendingPicker, Digest: digest(value), Connection: row.connection, Tenant: row.tenant, Actor: row.actor,
		ExpiresAt: s.cfg.Now().Add(LinkLife),
	})
	if err != nil {
		return ""
	}
	return value
}

// pickerPage serves the Picker to the holder of a ticket, once, with the access token alone, out of every cache and
// frame, and able to load only the vendor's Picker.
func (s *Service) pickerPage(w http.ResponseWriter, r *http.Request) {
	pending, err := s.cfg.Store.TakePending(pendingPicker, digest(r.URL.Query().Get("ticket")), s.cfg.Now())
	if err != nil {
		render(w, http.StatusGone, outcomePage(Outcome{Kind: outcomeExpired}), "")
		return
	}
	token, err := s.Token(r.Context(), pending.Connection, pending.Tenant, pending.Actor)
	nonce, failed := RandomText(s.cfg.Random, 18)
	if err != nil || failed != nil {
		render(w, http.StatusBadRequest, outcomePage(Outcome{Kind: outcomeRefused, Connection: pending.Connection}),
			"")
		return
	}
	client := s.clientID(pending.Connection)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'nonce-"+nonce+"' "+
		"https://apis.google.com; frame-src https://docs.google.com; connect-src https://www.googleapis.com; "+
		"img-src https://ssl.gstatic.com; style-src 'unsafe-inline'; form-action 'none'; frame-ancestors 'none'; "+
		"base-uri 'none'")
	w.WriteHeader(http.StatusOK)
	_ = template.Must(template.New("picker").Parse(pickerText)).Execute(w, pickerShown{
		Connection: pending.Connection, Token: token, Client: client, App: strings.SplitN(client, "-", 2)[0],
		Nonce: nonce,
	})
}
