package channels

import (
	"net/http"
)

// Verification is how the answers of a connection are checked: the scheme, the env key and the secret to check with,
// the fake secret on fakes. A connection that is no approval channel has none.
func (d *Desk) Verification(connection string) (Signing, string, bool) {
	signed, known := d.service.options.Signings[connection]
	if _, isChannel := d.service.options.Drivers[connection]; !known || !isChannel {
		return Signing{}, "", false
	}
	if d.service.options.FakeSecret != "" {
		return signed, d.service.options.FakeSecret, true
	}
	if d.service.options.Env == nil {
		return signed, "", true
	}
	return signed, d.service.options.Env(signed.Secret), true
}

// Fixture builds a press of a card signed with the fake secret, as the channel would send it, on fakes only.
func (d *Desk) Fixture(connection string, press Press) (http.Header, []byte, bool) {
	fixtures, isFake := d.service.options.Drivers[connection].(Fixtures)
	if !isFake || d.service.options.FakeSecret == "" {
		return nil, nil, false
	}
	shown := press
	if shown.Ref == "" {
		shown.Ref = d.refOf(press.Approval, connection)
	}
	header, body := fixtures.Fixture(shown, d.service.options.FakeSecret, d.service.options.Clock.Now())
	return header, body, true
}

// refOf is the reference of the newest card of an approval on a connection, for a reply to a press that came with
// none, such as a submitted change.
func (d *Desk) refOf(approvalID, connection string) string {
	cards := d.service.cardsOf(approvalID, connection)
	if len(cards) == 0 {
		return ""
	}
	return cards[len(cards)-1].Ref
}
