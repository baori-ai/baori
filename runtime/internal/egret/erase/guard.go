package erase

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/subjects"
)

// errNoGuard lists the guard's stores as failed on a server that was given no guard to reach.
var errNoGuard = errors.New("this server reaches no guard, so the subject's stores on the guard were not erased; " +
	"set BAORI_GUARD_URL and BAORI_GUARD_API_KEY to a guard key holding personal-data")

// subjectsPath is the guard's subject erase, the one the guard's own subject:erase command uses.
const subjectsPath = "/api/subjects/erase"

// maxGuardAnswer bounds the guard's answer to a subject erase.
const maxGuardAnswer = 1 << 20

// Guard is the guard's subject registry reached over its API: the subject erase every store registers with
// (runtime/internal/subjects). The key must hold personal-data, as subject:erase needs it; operator does not imply it.
type Guard struct {
	Base   string
	Key    string
	Client *http.Client
}

var _ Subjects = Guard{}

// EraseSubject asks the guard to erase the subject from every store it holds and gives what each store erased.
func (g Guard) EraseSubject(ctx context.Context, target Target) (Reached, error) {
	if g.Base == "" || g.Key == "" {
		return Reached{}, errNoGuard
	}
	body, _ := json.Marshal(subjects.Asked{Kind: target.Subject.Kind, ID: target.Subject.ID})
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimSuffix(g.Base, "/")+subjectsPath,
		bytes.NewReader(body))
	if err != nil {
		return Reached{}, fmt.Errorf("the guard's subject erase could not be asked: %w", err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer "+g.Key)
	client := g.Client
	if client == nil {
		client = http.DefaultClient
	}
	answer, err := client.Do(request)
	if err != nil {
		return Reached{}, fmt.Errorf("the guard could not be reached for the subject erase: %w", err)
	}
	defer func() { _ = answer.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(answer.Body, maxGuardAnswer))
	if err != nil || answer.StatusCode != http.StatusOK {
		return Reached{}, fmt.Errorf("the guard's subject erase answered %d; check the guard key holds personal-data and "+
			"the guard log: %w", answer.StatusCode, errors.Join(err, errors.New(sentenceOf(raw))))
	}
	var erased subjects.Erased
	if err := json.Unmarshal(raw, &erased); err != nil || erased.Digest == "" {
		return Reached{}, fmt.Errorf("the guard's subject erase answered something that is not an erase: %w",
			errors.Join(err, errors.New("no subject digest")))
	}
	return Reached{Digest: erased.Digest, Parts: subjects.ReceiptParts(erased)}, nil
}

// sentenceOf is the sentence of a guard refusal, which never names the subject.
func sentenceOf(raw []byte) string {
	var refused struct {
		Error string `json:"error"`
	}
	if json.Unmarshal(raw, &refused) != nil || refused.Error == "" {
		return "the guard gave no sentence"
	}
	return refused.Error
}
