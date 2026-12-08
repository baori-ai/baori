// Package hidden keeps what a run's events and logs never carry in clear: every subject id a memory or knowledge line
// of the plan names, each shown as its digest instead (rule 5), and every personal field value a memory line recalls or
// remembers, shown as hidden:personal.
package hidden

import (
	"encoding/json"
	"maps"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/baori-ai/baori/runtime/internal/engine/scope"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/memory"
	"github.com/baori-ai/baori/runtime/internal/plan"
)

// shortest is the length from which a subject id is also hidden inside a longer word; a shorter id is hidden where it
// stands as a whole token.
const shortest = 4

// aboutRead is one context path a memory or knowledge line of the plan names its subject from.
type aboutRead struct {
	head, rest, kind string
}

// Set is what a run's events and logs never carry in clear (rule 5): every subject id a line of the plan names, each
// shown as its digest instead. Captured content follows the same rule, so the run input and the outputs of steps show
// the digest where the id was.
type Set struct {
	mu       sync.Mutex
	key      []byte
	reads    []aboutRead
	ids      map[string]string
	personal map[string][]string
}

// New starts the set of a run from the lines of its plan, the key subject ids are digested under and the run input.
func New(top *plan.Plan, key []byte, input any) *Set {
	h := &Set{key: key, ids: map[string]string{}, personal: map[string][]string{}}
	collectAbout(top.Steps, &h.reads)
	collectPersonal(top.Steps, h.personal)
	h.Learn(plan.InputRoot, input)
	return h
}

func collectAbout(steps []plan.Step, reads *[]aboutRead) {
	for i := range steps {
		s := &steps[i]
		if (s.Kind == plan.KindMemory || s.Kind == plan.KindKnowledge) && s.SubjectKind != "" {
			for _, read := range s.AboutReads {
				head, rest, _ := strings.Cut(read, ".")
				*reads = append(*reads, aboutRead{head: head, rest: rest, kind: s.SubjectKind})
			}
		}
		collectAbout(s.Steps, reads)
		if s.Plan != nil {
			collectAbout(s.Plan.Steps, reads)
		}
	}
}

// Learn takes the subject ids a value holds under a context key, before anything carries that value.
func (h *Set) Learn(key string, value any) {
	if h == nil {
		return
	}
	for _, read := range h.reads {
		if read.head != key {
			continue
		}
		found, ok := value, true
		if read.rest != "" {
			found, ok = scope.LookupIn(map[string]any{key: value}, key+"."+read.rest)
		}
		if ok {
			h.Add(read.kind, found)
		}
	}
}

// Add takes one subject id a line resolved.
func (h *Set) Add(kind string, value any) {
	if h == nil {
		return
	}
	id, err := memory.SubjectOf("", value)
	if err != nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, held := h.ids[id]; held {
		return
	}
	digest, err := memory.Digest(h.key, kind, id)
	if err != nil {
		digest = "hidden:" + kind
	}
	h.ids[id] = digest
}

func (h *Set) known() map[string]string {
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.ids) == 0 {
		return nil
	}
	copied := make(map[string]string, len(h.ids))
	for id, digest := range h.ids {
		copied[id] = digest
	}
	return copied
}

// Event is an event with every subject id it carries shown as its digest.
func (h *Set) Event(e events.Event) events.Event {
	ids := h.known()
	if ids == nil {
		return e
	}
	e.Input = hideIn(e.Input, ids)
	e.Output = hideIn(e.Output, ids)
	e.Result = hideIn(e.Result, ids)
	if e.Value != nil {
		e.Value, _ = hideIn(e.Value, ids).(map[string]any)
	}
	e.Error = hideText(e.Error, ids)
	e.Message = hideText(e.Message, ids)
	e.Content = hideText(e.Content, ids)
	e.Delta = hideText(e.Delta, ids)
	return e
}

// Text is a log or event sentence with every subject id shown as its digest.
func (h *Set) Text(sentence string) string {
	if h == nil {
		return sentence
	}
	return hideText(sentence, h.known())
}

func hideIn(value any, ids map[string]string) any {
	switch typed := value.(type) {
	case string:
		if digest, held := ids[typed]; held {
			return digest
		}
		return hideText(typed, ids)
	case float64:
		return hideNumber(typed, ids)
	case map[string]any:
		copied := make(map[string]any, len(typed))
		for name, item := range typed {
			copied[name] = hideIn(item, ids)
		}
		return copied
	case []any:
		return hideList(typed, ids)
	case nil, bool:
		return value
	default:
		data, err := json.Marshal(value)
		var plain any
		if err != nil || json.Unmarshal(data, &plain) != nil {
			return value
		}
		return hideIn(plain, ids)
	}
}

func hideList(list []any, ids map[string]string) []any {
	copied := make([]any, len(list))
	for i, item := range list {
		copied[i] = hideIn(item, ids)
	}
	return copied
}

func hideNumber(number float64, ids map[string]string) any {
	if number != float64(int64(number)) {
		return number
	}
	if digest, held := ids[strconv.FormatInt(int64(number), 10)]; held {
		return digest
	}
	return number
}

// hideText replaces every subject id in a text by its digest in one pass, trying the longest id first and then in
// lexical order, so the result is the same on every run.
func hideText(text string, ids map[string]string) string {
	order := slices.SortedFunc(maps.Keys(ids), func(a, b string) int {
		if len(a) != len(b) {
			return len(b) - len(a)
		}
		return strings.Compare(a, b)
	})
	var out strings.Builder
	for i := 0; i < len(text); {
		if id, found := idAt(text, i, order); found {
			out.WriteString(ids[id])
			i += len(id)
			continue
		}
		out.WriteByte(text[i])
		i++
	}
	return out.String()
}

func idAt(text string, at int, order []string) (string, bool) {
	for _, id := range order {
		if id != "" && strings.HasPrefix(text[at:], id) && (len(id) >= shortest || wholeToken(text, at, at+len(id))) {
			return id, true
		}
	}
	return "", false
}

func wholeToken(text string, start, end int) bool {
	return (start == 0 || !inToken(text[start-1])) && (end == len(text) || !inToken(text[end]))
}

func inToken(b byte) bool {
	return b == '_' || b == '-' || b >= 0x80 || ('0' <= b && b <= '9') || ('a' <= b && b <= 'z') || ('A' <= b && b <= 'Z')
}
