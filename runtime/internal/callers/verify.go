package callers

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/signing"
)

// ErrRefused marks a token that does not verify. It never says which part failed.
var ErrRefused = errors.New("the token could not be verified")

// MetadataPath is where the guard serves its OAuth Protected Resource Metadata.
const MetadataPath = "/.well-known/oauth-protected-resource"

// Person is who a verified token names: the kind it was checked as, the issuer's configured name, the subject, the
// client for the client kind, when the person last signed in, zero when the token does not say, and how, as the
// authentication method references the token names. ActionBound says a high-risk answer by this person is taken only
// with a step-up confirmation bound to it, never on a recent sign-in, and Confirmed is when such a confirmation was
// redeemed for the answer at hand, zero when none was.
type Person struct {
	Kind        string
	Issuer      string
	Subject     string
	Client      string
	AuthTime    time.Time
	AMR         []string
	ActionBound bool
	Confirmed   time.Time
}

// Name is the person as the guard names it: the issuer's configured name and the subject joined by #.
func (p Person) Name() string {
	return p.Issuer + "#" + p.Subject
}

// Actor is the run's actor for this person.
func (p Person) Actor() events.Actor {
	return events.Actor{Kind: p.Kind, Name: p.Name(), Client: p.Client}
}

// Verifier checks tokens against the listed issuers. Keys gives each issuer's key set by its name, and Resource is
// the guard's resource address, the audience every client token must name.
type Verifier struct {
	Issuers  []Issuer
	Keys     func(issuer string) signing.KeyLookup
	Resource string
}

// Presented is a token as a call presents it: the kind and the entry group of the route, and the time.
type Presented struct {
	Token string
	Kind  string
	Entry string
	Now   time.Time
}

type claims struct {
	signing.Window
	Issuer      string   `json:"iss"`
	Audience    audience `json:"aud"`
	AuthTime    int64    `json:"auth_time"`
	ClientID    string   `json:"client_id"`
	Azp         string   `json:"azp"`
	Nonce       string   `json:"nonce"`
	Environment string   `json:"environment"`
	Company     string   `json:"company"`
	AMR         []string `json:"amr"`
}

// UserVerified says a sign-in carried user verification, the authentication method reference OpenID Connect writes as
// uv, so a high-risk reconfirmation can refuse a sign-in that did not verify the person.
func (c claims) userVerified() bool {
	return slices.Contains(c.AMR, "uv")
}

type audience []string

func (a *audience) UnmarshalJSON(data []byte) error {
	var one string
	if json.Unmarshal(data, &one) == nil {
		*a = audience{one}
		return nil
	}
	var many []string
	err := json.Unmarshal(data, &many)
	*a = many
	return err
}

// Verify checks a token presented on a route: an issuer listed for the route's kind and entry, its signature under
// that issuer's keys, the issuer, the audience (the issuer's for a user, the guard's resource address for a client),
// the time window give or take signing.Tolerance, and a person. A client also needs its client id.
func (v *Verifier) Verify(p Presented) (Person, error) {
	issuer, listed := v.issuerOf(signing.PeekIssuer(p.Token), func(i Issuer) bool {
		return slices.Contains(i.Kinds, p.Kind) && slices.Contains(i.Entries, p.Entry)
	})
	if !listed {
		return Person{}, ErrRefused
	}
	want := issuer.Audience
	if p.Kind == KindClient {
		want = v.Resource
	}
	return v.check(p.Token, issuer, check{kind: p.Kind, audience: want, now: p.Now})
}

// IDCheck is what an ID token from the console sign-in must say: the nonce sent with the sign-in, the time, and
// whether this is a high-risk reconfirmation that must carry user verification.
type IDCheck struct {
	Nonce     string
	Now       time.Time
	Reconfirm bool
}

// VerifyID checks the ID token of the console sign-in: the console's issuer, its client id as the audience, exactly the
// one environment and one company the console is for, the nonce sent with the sign-in, user verification on a
// reconfirmation, and a person.
func (v *Verifier) VerifyID(token string, console Console, want IDCheck) (Person, error) {
	if want.Nonce == "" {
		return Person{}, ErrRefused
	}
	return v.check(token, console.Issuer, check{
		kind: KindUser, audience: console.ClientID, nonce: want.Nonce, now: want.Now,
		environment: console.Environment, company: console.Company, reconfirm: want.Reconfirm, console: true,
	})
}

type check struct {
	kind        string
	audience    string
	nonce       string
	now         time.Time
	environment string
	company     string
	reconfirm   bool
	console     bool
}

func (v *Verifier) check(token string, issuer Issuer, want check) (Person, error) {
	if v.Keys == nil || want.audience == "" {
		return Person{}, ErrRefused
	}
	payload, _, err := signing.VerifyJWT(token, v.Keys(issuer.Name))
	var said claims
	var fields map[string]any
	if err != nil || json.Unmarshal(payload, &said) != nil || json.Unmarshal(payload, &fields) != nil {
		return Person{}, ErrRefused
	}
	subject, _ := fields[issuer.Person].(string)
	person := Person{
		Kind: want.kind, Issuer: issuer.Name, Subject: subject, Client: clientOf(said, want.kind),
		AMR: slices.Clone(said.AMR),
	}
	if said.AuthTime > 0 {
		person.AuthTime = time.Unix(said.AuthTime, 0)
	}
	if !said.holds(issuer, want) || !person.named() {
		return Person{}, ErrRefused
	}
	return person, nil
}

func (c claims) holds(issuer Issuer, want check) bool {
	return c.Issuer == issuer.URL && slices.Contains(c.Audience, want.audience) && c.Within(want.now) &&
		c.nonceHolds(want) && c.scopeHolds(want) && (!want.reconfirm || c.userVerified())
}

// nonceHolds says the ID-token nonce is the one the sign-in sent, when a nonce is wanted.
func (c claims) nonceHolds(want check) bool {
	return want.nonce == "" || c.Nonce == want.nonce
}

// scopeHolds says a console ID token names exactly the one environment and one company the console is for, and fails
// closed when either the wanted scope or the token's is empty.
func (c claims) scopeHolds(want check) bool {
	if !want.console {
		return true
	}
	return want.environment != "" && c.Environment == want.environment &&
		want.company != "" && c.Company == want.company
}

func (p Person) named() bool {
	return p.Subject != "" && (p.Kind != KindClient || p.Client != "")
}

func clientOf(said claims, kind string) string {
	if kind != KindClient {
		return ""
	}
	if said.ClientID != "" {
		return said.ClientID
	}
	return said.Azp
}

func (v *Verifier) issuerOf(url string, fits func(Issuer) bool) (Issuer, bool) {
	for _, issuer := range v.Issuers {
		if url != "" && issuer.URL == url && fits(issuer) {
			return issuer, true
		}
	}
	return Issuer{}, false
}

// Metadata is the guard's OAuth Protected Resource Metadata: its resource address and the authorization servers of
// the issuers that sign client tokens. The guard is a protected resource only.
func (v *Verifier) Metadata() map[string]any {
	servers := []string{}
	for _, issuer := range v.Issuers {
		if slices.Contains(issuer.Kinds, KindClient) && !slices.Contains(servers, issuer.URL) {
			servers = append(servers, issuer.URL)
		}
	}
	return map[string]any{
		"resource": v.Resource, "authorization_servers": servers, "bearer_methods_supported": []string{"header"},
	}
}

// Challenge is the WWW-Authenticate value a refused call on a route of a kind gets: a client is pointed at the
// resource metadata, so it knows where to sign in.
func (v *Verifier) Challenge(kind string) string {
	if kind != KindClient || v.Resource == "" {
		return "Bearer"
	}
	return `Bearer resource_metadata="` + strings.TrimRight(v.Resource, "/") + MetadataPath + `"`
}
