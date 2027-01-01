package local

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode"

	"github.com/baori-ai/baori/runtime/internal/models/chat"
)

// listPath is where an OpenAI-compatible server lists the models it serves.
const listPath = "/v1/models"

// The limits of the list a sentence is made from: its bytes, the time it may take, and the names shown.
const (
	mostList      = 1 << 18
	listTime      = 5 * time.Second
	mostNames     = 8
	mostNameRunes = 64
)

// errNoList is a list that cannot be used. Why is never said, as it would be the server's own words.
var errNoList = errors.New("the server gave no usable list of models")

// served asks a local server which models it has, only to say so after a 404. No name in it ever chooses a model.
type served struct {
	url  string
	host string
	key  string
	doer chat.Doer
}

// unredirected is the doer with no redirect followed, so the list is read at the checked address or not at all.
func unredirected(doer chat.Doer) chat.Doer {
	client, ok := doer.(*http.Client)
	if !ok {
		return doer
	}
	still := *client
	still.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &still
}

// missing is the sentence of a 404: what the server has in place of the model asked for. It is empty when the list
// holds that model, as the 404 then has another cause.
func (s *served) missing(ctx context.Context, model string) string {
	ids, err := s.list(ctx)
	if err != nil {
		return s.unsure(model)
	}
	if len(ids) == 0 {
		return fmt.Sprintf("%s does not have %s; it has no models yet; add one to the server first.", s.host, model)
	}
	names := make([]string, 0, len(ids))
	for _, id := range ids {
		if id == model {
			return ""
		}
		if name := s.shown(id); name != "" {
			names = append(names, name)
		}
	}
	if len(names) == 0 {
		return s.unsure(model)
	}
	more := ""
	if past := len(names) - mostNames; past > 0 {
		names, more = names[:mostNames], fmt.Sprintf(" and %d more", past)
	}
	return fmt.Sprintf("%s does not have %s; it has: %s%s. Put one of these in config/models.ts.",
		s.host, model, strings.Join(names, ", "), more)
}

// unsure is the sentence of a 404 with no usable list: the model or the address may be wrong.
func (s *served) unsure(model string) string {
	return fmt.Sprintf("%s does not have %s, or LOCAL_MODEL_URL is not its plain address; check both, "+
		"and leave /v1 off the address.", s.host, model)
}

// shown is a name as a sentence may hold it: its printable characters, cut in length, or nothing when it holds the key.
func (s *served) shown(id string) string {
	name := strings.TrimSpace(strings.Map(func(r rune) rune {
		if !unicode.IsPrint(r) || r == unicode.ReplacementChar {
			return -1
		}
		return r
	}, id))
	if s.key != "" && (strings.Contains(name, s.key) || strings.Contains(id, s.key)) {
		return ""
	}
	if runes := []rune(name); len(runes) > mostNameRunes {
		return string(runes[:mostNameRunes])
	}
	return name
}

// list asks for the models once, in the time the call has left, and gives their ids as the server wrote them.
func (s *served) list(ctx context.Context) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, listTime)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, s.url, http.NoBody)
	if err != nil {
		return nil, errNoList
	}
	if s.key != "" {
		request.Header.Set("authorization", "Bearer "+s.key)
	}
	response, err := s.doer.Do(request)
	if err != nil {
		return nil, errNoList
	}
	defer func() { _ = response.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(response.Body, mostList+1))
	if err != nil || response.StatusCode != http.StatusOK || len(data) > mostList {
		return nil, errNoList
	}
	return idsOf(data)
}

// idsOf reads the ids of a list. A server with no models may write null for its data; an answer without data is none.
func idsOf(data []byte) ([]string, error) {
	var answer struct {
		Data json.RawMessage `json:"data"`
	}
	var entries []struct {
		ID *string `json:"id"`
	}
	if json.Unmarshal(data, &answer) != nil || json.Unmarshal(answer.Data, &entries) != nil {
		return nil, errNoList
	}
	ids := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.ID == nil {
			return nil, errNoList
		}
		ids = append(ids, *entry.ID)
	}
	return ids, nil
}
