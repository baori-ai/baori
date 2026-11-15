package mail

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/mailtext"
)

// searchKeys are the search fields, each a plain value the guard writes as one IMAP search key. No raw search
// syntax is taken.
func searchKeys() [][2]string {
	return [][2]string{{fieldFrom, "FROM"}, {fieldSubject, "SUBJECT"}}
}

var uidText = regexp.MustCompile(`^[1-9][0-9]{0,9}$`)

// The defaults of a search: the newest ten messages, and never more than fifty.
const (
	defaultLimit = 10
	largestLimit = 50
)

func criteria(input map[string]any) (string, error) {
	parts := []string{}
	for _, key := range searchKeys() {
		if value := textOf(input, key[0]); value != "" {
			written, err := quoted(value)
			if err != nil {
				return "", err
			}
			parts = append(parts, key[1]+" "+written)
		}
	}
	for _, key := range [][2]string{{"since", "SINCE"}, {"before", "BEFORE"}} {
		if value := textOf(input, key[0]); value != "" {
			day, err := time.Parse(time.DateOnly, value)
			if err != nil {
				return "", fmt.Errorf("%w: %s is not a date like 2026-11-15", errProtocol, key[0])
			}
			parts = append(parts, key[1]+" "+day.Format("2-Jan-2006"))
		}
	}
	if len(parts) == 0 {
		return "ALL", nil
	}
	return strings.Join(parts, " "), nil
}

func limitOf(input map[string]any) int {
	limit, ok := input["limit"].(float64)
	if !ok || limit < 1 {
		return defaultLimit
	}
	return min(int(limit), largestLimit)
}

// found is the newest message ids a search answered. Only plain decimal UIDs are taken into a FETCH, so an answer
// carrying a range, a star or any other text is refused and nothing is fetched.
func found(responses []response, limit int) ([]string, error) {
	uids := []string{}
	for _, got := range responses {
		if rest, ok := strings.CutPrefix(got.text, "* SEARCH"); ok {
			uids = append(uids, strings.Fields(rest)...)
		}
	}
	for _, uid := range uids {
		if !uidText.MatchString(uid) {
			return nil, fmt.Errorf("%w: the search answered %q, which is not a message id, so nothing was fetched",
				errProtocol, uid)
		}
	}
	slices.SortFunc(uids, func(a, b string) int {
		left, _ := strconv.Atoi(a)
		right, _ := strconv.Atoi(b)
		return right - left
	})
	return uids[:min(limit, len(uids))], nil
}

func summary(id string, raw []byte, limit int) map[string]any {
	read, err := mailtext.ReadMessage(raw, limit)
	if err != nil {
		return map[string]any{"id": id}
	}
	return map[string]any{
		"id": id, fieldFrom: read.Headers[fieldFrom], fieldSubject: read.Headers[fieldSubject], "date": read.Headers["date"],
	}
}

// searchMail lists the newest messages the plain fields match, each by UID with its sender, subject and date.
func searchMail(ctx context.Context, s *session, input map[string]any) (any, error) {
	keys, err := criteria(input)
	if err != nil {
		return nil, stated(fmt.Errorf("connection %s: tool %s: %w", s.connection, s.grant, err))
	}
	return s.reading(ctx, func(w *wire) (any, error) {
		responses, err := w.command("UID SEARCH " + keys)
		if err != nil {
			return nil, err
		}
		uids, err := found(responses, limitOf(input))
		if err != nil {
			return nil, err
		}
		messages, err := fetch(w, uids)
		if err != nil {
			return nil, err
		}
		listed := []any{}
		for _, uid := range uids {
			if raw, ok := messages[uid]; ok {
				listed = append(listed, summary(uid, raw, int(s.policy.MaxAnswer)))
			}
		}
		return map[string]any{"messages": listed}, nil
	})
}

// readMail reads one message by UID: its headers and its decoded plain text, capped by the largest answer.
func readMail(ctx context.Context, s *session, input map[string]any) (any, error) {
	id := textOf(input, "id")
	if !uidText.MatchString(id) {
		return nil, stated(fmt.Errorf("connection %s: tool %s: the id is not a message id search-mail gave",
			s.connection, s.grant))
	}
	return s.reading(ctx, func(w *wire) (any, error) {
		messages, err := fetch(w, []string{id})
		if err != nil {
			return nil, err
		}
		raw, ok := messages[id]
		if !ok {
			return nil, fmt.Errorf("%w: no message has the id %s", errProtocol, id)
		}
		read, err := mailtext.ReadMessage(raw, int(s.policy.MaxAnswer))
		if err != nil {
			return nil, err
		}
		output := map[string]any{"id": id, "text": read.Text, "truncated": read.Truncated}
		for name, value := range read.Headers {
			output[name] = value
		}
		return output, nil
	})
}
