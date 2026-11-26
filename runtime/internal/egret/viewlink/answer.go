package viewlink

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"html/template"
	"net/http"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/seams"
)

// answer reads what the link asks for: the people of the environment's people document (none when the policy names
// none or the server does not hold it), or the AI mark and diff (none when there is no AI release).
func (h *handler) answer(ctx context.Context, link Link, policy contract.TrustPolicy) (Answer, error) {
	answer := Answer{Purpose: link.Purpose, Environment: link.Environment}
	if link.Purpose == PurposeNames {
		names, err := h.names(ctx, string(policy.Environments[link.Environment].Reach.PeopleDocument))
		answer.Names = names
		return answer, err
	}
	return h.changes(ctx, answer)
}

// names are the people of a people document, none when the digest is empty or the server does not hold it.
func (h *handler) names(ctx context.Context, digest string) ([]string, error) {
	if digest == "" {
		return nil, nil
	}
	doc, err := h.opts.People.Get(ctx, digest)
	if errors.Is(err, seams.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return doc.People, nil
}

// changes adds the AI mark and diff of the answer's environment, no diff when there is no AI release.
func (h *handler) changes(ctx context.Context, answer Answer) (Answer, error) {
	mark, err := h.opts.Diffs.Mark(ctx, answer.Environment)
	if err != nil {
		return Answer{}, err
	}
	answer.ReleasesByAI = mark.ReleasesByAI
	diff, err := h.opts.Diffs.AIDiff(ctx, answer.Environment, MaxDiffLines)
	if errors.Is(err, seams.ErrNotFound) {
		return answer, nil
	}
	if err != nil {
		return Answer{}, err
	}
	answer.TotalLines, answer.Cut = diff.TotalLines, diff.Cut
	for _, file := range diff.Files {
		answer.Files = append(answer.Files, answerFile{Path: file.Path, Added: file.Added, Removed: file.Removed})
	}
	for _, line := range diff.Lines {
		answer.Lines = append(answer.Lines, answerLine{Op: string(line.Op), File: line.File, Text: line.Text})
	}
	return answer, nil
}

// readAssertion reads the passkey answer the page posts. A body over the limit is body-too-large; any other body that
// does not read is passkey-refused.
func readAssertion(r *http.Request) (seams.Assertion, error) {
	var body assertionBody
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&body); err != nil {
		if chain.IsTooLarge(err) {
			return seams.Assertion{}, chain.Refuse(chain.CodeBodyTooLarge)
		}
		return seams.Assertion{}, chain.Refuse(chain.CodePasskeyRefused)
	}
	values := make([][]byte, 0, 4)
	for _, field := range []string{body.CredentialID, body.ClientDataJSON, body.AuthenticatorData, body.Signature} {
		value, err := base64.RawURLEncoding.DecodeString(field)
		if err != nil || len(value) == 0 {
			return seams.Assertion{}, chain.Refuse(chain.CodePasskeyRefused)
		}
		values = append(values, value)
	}
	if body.ChallengeID == "" {
		return seams.Assertion{}, chain.Refuse(chain.CodePasskeyRefused)
	}
	return seams.Assertion{
		ChallengeID: body.ChallengeID, CredentialID: values[0], ClientDataJSON: values[1],
		AuthenticatorData: values[2], Signature: values[3],
	}, nil
}

// refusalBody is the JSON of a refused view: its code and the page sentence.
type refusalBody struct {
	Code     string `json:"code"`
	Sentence string `json:"sentence"`
}

// refuse answers a refused view with the status its route lists the code under, logs it with the person id when the
// link was read, and counts it. An error with no code is a 500 that names no detail; its error is logged, and no
// error here ever holds the link.
func (h *handler) refuse(w http.ResponseWriter, person string, err error) {
	code := CodeFailed
	var refusal egret.Refusal
	status := http.StatusInternalServerError
	if errors.As(err, &refusal) {
		code = refusal.Code
		status = chain.ViewRoute().Refuse(code).Status
	} else {
		h.opts.Log.Error("a viewing link could not finish", "person", person, "error", err)
	}
	h.logRefused(person, code)
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(refusalBody{Code: code, Sentence: sentenceOf(code)})
}

// logRefused logs and counts one refused view.
func (h *handler) logRefused(person, code string) {
	h.opts.Counts.add(code)
	at := time.Time{}
	if h.opts.Now != nil {
		at = h.opts.Now().UTC()
	}
	h.opts.Log.Warn("viewing link refused", "code", code, "person", person, "at", at)
}

// render executes the view page body into safe HTML for pages.Page.Body. Its data is fixed strings and a map of
// strings, so it always executes.
func render(t *template.Template, data pageData) template.HTML {
	var out strings.Builder
	_ = t.Execute(&out, data)
	return template.HTML(out.String()) //nolint:gosec // rendered by html/template, every value escaped
}
