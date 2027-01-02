package passkey

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
)

// deleteLine is the line of its own a refusal page of the enrol post carries.
const deleteLine = "If your browser made a new passkey for this server, delete the newest one on this device."

// askEnrol asks the challenge route for an enrol challenge with a code, or with none as a page left open over an
// upgrade does.
func askEnrol(h http.Handler, code string) *httptest.ResponseRecorder {
	ask := map[string]string{"purpose": string(PurposeEnrol), "binding": ""}
	if code != "" {
		ask["code"] = code
	}
	body, _ := json.Marshal(ask)
	return serve(h, http.MethodPost, chainPath(chain.ChallengePattern), jsonType, string(body))
}

// postEnrol posts a filled enrol form.
func postEnrol(h http.Handler, code string, reg Registration) *httptest.ResponseRecorder {
	form := url.Values{
		FieldCode: {code}, FieldChallenge: {reg.ChallengeID}, FieldCredential: {b64(reg.CredentialID)},
		FieldClientData: {b64(reg.ClientDataJSON)}, FieldAttestation: {b64(reg.AttestationObject)},
	}
	return serve(h, http.MethodPost, chainPath(chain.PasskeyEnrolPattern), formType, form.Encode())
}

// The refusals of an enrol code, as both routes say them.
func refusedForTheCode() said {
	return said{
		http.StatusForbidden, chain.CodePasskeyEnrolCode,
		"Ask for a new enrol code on the server; this one is used or older than 10 minutes.",
	}
}

func refusedForThePolicy() said {
	return said{
		http.StatusBadRequest, chain.CodePasskeyRefused, "This server's trust policy does not name you. Ask the " +
			"server owner to add you, then try again with a new code.",
	}
}

func refusedForThePasskey() said {
	return said{
		http.StatusConflict, "passkey-registered", "You already have a passkey on this server. Use it to confirm, or " +
			"ask the server owner to remove it.",
	}
}

// refusedCode is one way an enrol code is refused: what both routes say, and what makes the code over a rig.
type refusedCode struct {
	want said
	code func(r *rig) string
}

// expired is an enrol code of a person that ran out now.
func (r *rig) expired(person string) string {
	code := r.issue(person)
	r.clock.advance(CodeLife)
	return code
}

// refusedCodes are the ways an enrol code can be refused, each over a rig of its own.
func refusedCodes() map[string]refusedCode {
	enrolCode, outside, registered := refusedForTheCode(), refusedForThePolicy(), refusedForThePasskey()
	return map[string]refusedCode{
		"wrong":   {enrolCode, func(*rig) string { return "NOT-A-CODE" }},
		"missing": {enrolCode, func(*rig) string { return "" }},
		"expired": {enrolCode, func(r *rig) string { return r.expired(personA) }},
		"used": {enrolCode, func(r *rig) string {
			code := r.issue(personA)
			_, _ = r.v.Enrol(context.Background(), code, newAuthenticator(r.t).register(r.challenge(PurposeEnrol, "")))
			return code
		}},
		"outside the policy": {outside, func(r *rig) string {
			r.persons = []string{personB}
			return r.issue(personA)
		}},
		"outside the policy and expired": {enrolCode, func(r *rig) string {
			r.persons = []string{personB}
			return r.expired(personA)
		}},
		"registered": {registered, func(r *rig) string {
			r.enrol(personA)
			return r.issue(personA)
		}},
		"registered and expired": {enrolCode, func(r *rig) string {
			r.enrol(personA)
			return r.expired(personA)
		}},
		"registered and outside the policy": {outside, func(r *rig) string {
			r.enrol(personA)
			r.persons = []string{personB}
			return r.issue(personA)
		}},
	}
}

// TestAC3AnEnrolChallengeIsRefusedAsTheEnrolRouteRefuses proves the challenge route answers a refused enrol code with
// the status, the code and the sentence of the enrol route and makes no challenge, and that only a fresh code ever gets
// another answer than passkey-enrol-code.
func TestAC3AnEnrolChallengeIsRefusedAsTheEnrolRouteRefuses(t *testing.T) {
	for name, c := range refusedCodes() {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			h := r.handler()
			code := c.code(r)
			open := len(r.v.open)
			if got := saidByChallenge(t, askEnrol(h, code)); got != c.want {
				t.Fatalf("the challenge route said %+v, want %+v", got, c.want)
			}
			if len(r.v.open) != open {
				t.Fatalf("got %d open challenges after a refusal, want %d", len(r.v.open), open)
			}
			late := postEnrol(h, code, newAuthenticator(t).register(r.challenge(PurposeEnrol, "")))
			if got := saidByPage(t, late); got != c.want {
				t.Fatalf("the enrol route said %+v, want %+v", got, c.want)
			}
		})
	}
}

// TestAC3APolicyThatCannotBeReadMakesNoChallenge proves the challenge route answers 500 with no detail when the people
// of the policy cannot be read.
func TestAC3APolicyThatCannotBeReadMakesNoChallenge(t *testing.T) {
	r := newRig(t)
	code := r.issue(personA)
	r.v.opts.Persons = func(context.Context) ([]string, error) { return nil, errors.New("disk detail") }
	answer := askEnrol(r.handler(), code)
	if answer.Code != http.StatusInternalServerError || strings.Contains(answer.Body.String(), "disk detail") ||
		!strings.Contains(answer.Body.String(), chain.CodeStateNotWritable) || len(r.v.open) != 0 {
		t.Fatalf("got %d %s, want state-not-writable and no challenge", answer.Code, answer.Body)
	}
}

// TestAC4TheLastStartIsKeptForTheEnrolPost proves a caller whose enrol challenge would take the last start of the
// minute is refused before the code is read, the same for a right and a wrong code, and that the code still works a
// minute later. The seventh start of a minute is refused on every passkey route.
func TestAC4TheLastStartIsKeptForTheEnrolPost(t *testing.T) {
	r := newRig(t)
	h := r.handler()
	code := r.issue(personA)
	serve(h, http.MethodGet, chainPath(chain.PasskeyEnrolPage), "", "")
	for range 4 {
		if got := askEnrol(h, "NOT-A-CODE"); got.Code != http.StatusForbidden {
			t.Fatalf("got %d %s, want the wrong code refused", got.Code, got.Body)
		}
	}
	sixth := askEnrol(h, code)
	if sixth.Code != http.StatusTooManyRequests || len(r.v.open) != 0 {
		t.Fatalf("got %d %s and %d challenges, want the last start kept", sixth.Code, sixth.Body, len(r.v.open))
	}
	if wrong := askEnrol(h, "NOT-A-CODE"); wrong.Code != sixth.Code || wrong.Body.String() != sixth.Body.String() {
		t.Fatalf("got %d %s for a wrong code, want the answer of the right one", wrong.Code, wrong.Body)
	}
	r.clock.advance(time.Minute)
	reg := newAuthenticator(t).register(enrolChallenge(t, h, code))
	if added := postEnrol(h, code, reg); added.Code != http.StatusCreated {
		t.Fatalf("got %d %s a minute later, want the passkey added", added.Code, added.Body)
	}
}

// TestAC4TheSeventhStartIsRefusedOnEveryPasskeyRoute proves the page, the challenge and the enrol route spend one
// budget for each caller.
func TestAC4TheSeventhStartIsRefusedOnEveryPasskeyRoute(t *testing.T) {
	h := newRig(t).handler()
	routes := map[string]func() *httptest.ResponseRecorder{
		"page": func() *httptest.ResponseRecorder {
			return serve(h, http.MethodGet, chainPath(chain.PasskeyEnrolPage), "", "")
		},
		"challenge": func() *httptest.ResponseRecorder {
			return serve(h, http.MethodPost, chainPath(chain.ChallengePattern), jsonType, `{"purpose":"show","binding":""}`)
		},
		"enrol": func() *httptest.ResponseRecorder { return postEnrol(h, "", Registration{}) },
	}
	for range chain.UploadsPerMinute / len(routes) {
		for name, ask := range routes {
			if got := ask(); got.Code == http.StatusTooManyRequests {
				t.Fatalf("got 429 from the %s route, want the first six starts taken", name)
			}
		}
	}
	for name, ask := range routes {
		if got := ask(); got.Code != http.StatusTooManyRequests {
			t.Fatalf("got %d from the %s route, want 429 past six starts", got.Code, name)
		}
	}
}

// earlyChecks are the log lines of the early check, each with its person and result.
func (r *rig) earlyChecks() [][2]string {
	r.t.Helper()
	var out [][2]string
	for line := range strings.Lines(r.log.String()) {
		var one struct {
			Event  string `json:"msg"`
			Person string `json:"person"`
			Result string `json:"result"`
		}
		if err := json.Unmarshal([]byte(line), &one); err != nil {
			r.t.Fatalf("reading the log line %s: %v", line, err)
		}
		if one.Event == "passkey enrol code" {
			out = append(out, [2]string{one.Person, one.Result})
		}
	}
	return out
}

// TestAC5EachEarlyCheckWritesOneLineWithoutTheCode proves an accepted code, a refused one and one of a person who has
// a passkey each write one log line with the person when known and the result, and never the code.
func TestAC5EachEarlyCheckWritesOneLineWithoutTheCode(t *testing.T) {
	r := newRig(t)
	h := r.handler()
	r.enrol(personB)
	r.log.Reset()
	codes := []string{r.issue(personA), "NOT-A-CODE", r.issue(personB)}
	for _, code := range codes {
		askEnrol(h, code)
	}
	r.persons = []string{personB}
	askEnrol(h, codes[0])
	want := [][2]string{
		{personA, "accepted"},
		{"", chain.CodePasskeyEnrolCode},
		{personB, codeRegistered},
		{personA, chain.CodePasskeyRefused},
	}
	if got := r.earlyChecks(); !slices.Equal(got, want) {
		t.Fatalf("got the lines %v, want %v", got, want)
	}
	for _, code := range codes {
		if strings.Contains(r.log.String(), code) {
			t.Fatalf("got the code %s in the log %s", code, r.log)
		}
	}
}

// TestAC6ACodeWithAnotherPurposeIsRefused proves the challenge route takes a code for the purpose enrol alone.
func TestAC6ACodeWithAnotherPurposeIsRefused(t *testing.T) {
	r := newRig(t)
	code := r.issue(personA)
	answer := serve(r.handler(), http.MethodPost, chainPath(chain.ChallengePattern), jsonType,
		`{"purpose":"go-live","binding":"`+digestA+`","code":"`+code+`"}`)
	if got := saidByChallenge(t, answer); got.status != http.StatusBadRequest || got.code != chain.CodeWrongMediaType ||
		len(r.v.open) != 0 {
		t.Fatalf("got %+v, want the body refused as malformed and no challenge", got)
	}
}

// lateRefusals are the ways an enrol post can be refused after the browser made a passkey.
func lateRefusals() map[string]func(r *rig, c seams.Challenge) string {
	return map[string]func(r *rig, c seams.Challenge) string{
		"the code ran out": func(r *rig, _ seams.Challenge) string {
			_ = r.v.store.takeCode(r.code)
			return chain.CodePasskeyEnrolCode
		},
		"the challenge ran out": func(r *rig, _ seams.Challenge) string {
			r.clock.advance(ChallengeLife + time.Second)
			return chain.CodePasskeyRefused
		},
		"the challenge was dropped": func(r *rig, c seams.Challenge) string {
			delete(r.v.open, c.ID)
			return chain.CodePasskeyRefused
		},
		"the person got a passkey meanwhile": func(r *rig, _ seams.Challenge) string {
			r.enrol(personA)
			return codeRegistered
		},
		"the policy cannot be read": func(r *rig, _ seams.Challenge) string {
			r.v.opts.Persons = func(context.Context) ([]string, error) { return nil, errors.New("disk") }
			return codeFailed
		},
	}
}

// TestAC13ALateRefusalSaysToDeleteTheNewestPasskey proves the refusal page of an enrol post keeps the sentence of the
// refusal and holds the line on the newest passkey apart from it, and that no challenge answer holds that line.
func TestAC13ALateRefusalSaysToDeleteTheNewestPasskey(t *testing.T) {
	for name, late := range lateRefusals() {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			h := r.handler()
			r.code = r.issue(personA)
			c := enrolChallenge(t, h, r.code)
			want := late(r, c)
			page := postEnrol(h, r.code, newAuthenticator(t).register(c))
			got := saidByPage(t, page)
			if got.code != want || got.sentence == "" || strings.Contains(got.sentence, deleteLine) {
				t.Fatalf("got %+v, want %s with its own sentence", got, want)
			}
			if !strings.Contains(page.Body.String(), `<p class="restates">`+deleteLine+`</p>`) {
				t.Fatalf("got %s, want the line on the newest passkey", page.Body)
			}
			if early := askEnrol(h, r.code); strings.Contains(early.Body.String(), deleteLine) {
				t.Fatalf("got %s from the challenge route, want no line on a passkey", early.Body)
			}
		})
	}
}

// TestFR5AnotherRefusalOfTheEnrolRouteKeepsItsSentence proves only a person outside the policy reads the sentence on
// the policy: a challenge that ran out reads the sentence passkey-refused has on every page.
func TestFR5AnotherRefusalOfTheEnrolRouteKeepsItsSentence(t *testing.T) {
	r := newRig(t)
	code := r.issue(personA)
	c := r.challenge(PurposeEnrol, "")
	r.clock.advance(ChallengeLife + time.Second)
	got := saidByPage(t, postEnrol(r.handler(), code, newAuthenticator(t).register(c)))
	if got.sentence != chain.Sentence(chain.CodePasskeyRefused) {
		t.Fatalf("got %q, want the sentence of passkey-refused", got.sentence)
	}
}
