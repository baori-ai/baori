package connections

import (
	"encoding/json"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/plan"
)

// AddresseesKey is the reserved shown value an approval holds its addressee rows under, read by every channel.
const AddresseesKey = "baori.addressees"

// The words a row shows when it names nobody or cannot be read.
const (
	NobodyNamed = "nobody named"
	NotKnown    = "not known"
)

// addresseeRoles gives the roles an addressee field takes, each with its label, in the order a card shows them after
// From.
func addresseeRoles() [][2]string {
	return [][2]string{{"to", "To"}, {"cc", "Cc"}, {"bcc", "Bcc"}, {"replyTo", "Reply-To"}, {"invitees", "Invitees"}}
}

// SentFrom is where the From of a write that addresses people comes from: a setting of its compiled connection by
// dotted path, an input field by dotted path, or the account signed in to the connection.
type SentFrom struct {
	Connection string `json:"connection,omitempty"`
	Field      string `json:"field,omitempty"`
	SignedIn   bool   `json:"signedIn,omitempty"`
}

// Senders is what the guard names a write's sender from: the compiled connections and the person the run is for.
type Senders struct {
	Table  *Table
	Person string
}

// packageWrite gives the package write a step calls.
func (t *Tools) packageWrite(s *plan.Step) (Tool, bool) {
	if s == nil {
		return Tool{}, false
	}
	tool, ok := t.Find(s.Tool)
	return tool, ok && tool.Source == SourcePackage && tool.Access == plan.AccessWrite
}

// Addressed lays the rows of who a package write addresses over a copy of an approval's shown values, under
// AddresseesKey, whatever the plan's shows names: From, then To, Cc, Bcc, Reply-To and Invitees, each row its label,
// the names it holds and the words a card shows. A write that declares no addressee is given back as it is.
func (t *Tools) Addressed(s *plan.Step, shows, input map[string]any, from Senders) map[string]any {
	tool, ok := t.packageWrite(s)
	if !ok || (len(tool.Addresses) == 0 && tool.Sender == nil) {
		return shows
	}
	rows := []any{}
	if tool.Sender != nil {
		names, known := from.senderOf(tool, input)
		rows = append(rows, rowOf("From", names, known))
	}
	for _, role := range addresseeRoles() {
		paths := pathsOf(tool.Addresses, role[0])
		if len(paths) == 0 {
			continue
		}
		names, known := []string{}, true
		for _, path := range paths {
			found, read := gather(input, strings.Split(path, "."))
			names, known = append(names, found...), known && read
		}
		rows = append(rows, rowOf(role[1], names, known))
	}
	addressed := maps.Clone(shows)
	if addressed == nil {
		addressed = map[string]any{}
	}
	addressed[AddresseesKey] = rows
	return addressed
}

func pathsOf(addresses map[string]string, role string) []string {
	paths := []string{}
	for _, path := range slices.Sorted(maps.Keys(addresses)) {
		if addresses[path] == role {
			paths = append(paths, path)
		}
	}
	return paths
}

func rowOf(label string, names []string, known bool) map[string]any {
	text := strings.Join(names, ", ")
	switch {
	case !known:
		text, names = NotKnown, []string{}
	case len(names) == 0:
		text = NobodyNamed
	}
	listed := make([]any, 0, len(names))
	for _, name := range names {
		listed = append(listed, name)
	}
	return map[string]any{"label": label, "names": listed, "text": text}
}

// gather gives the names a dotted path holds in a value, walking objects and lists alike, and false when a value on
// the way is one no name can be read from.
func gather(value any, path []string) ([]string, bool) {
	switch typed := value.(type) {
	case nil:
		return nil, true
	case []any:
		names := []string{}
		for _, item := range typed {
			found, read := gather(item, path)
			if !read {
				return nil, false
			}
			names = append(names, found...)
		}
		return names, true
	case map[string]any:
		if len(path) == 0 {
			return nil, false
		}
		return gather(typed[path[0]], path[1:])
	}
	if len(path) > 0 {
		return nil, false
	}
	return leaf(value)
}

func leaf(value any) ([]string, bool) {
	switch typed := value.(type) {
	case string:
		if strings.TrimSpace(typed) == "" {
			return nil, true
		}
		return []string{typed}, true
	case float64:
		return []string{strconv.FormatFloat(typed, 'f', -1, 64)}, true
	default:
		return nil, false
	}
}

func (f Senders) senderOf(tool Tool, input map[string]any) ([]string, bool) {
	switch {
	case tool.Sender.Field != "":
		return gather(input, strings.Split(tool.Sender.Field, "."))
	case tool.Sender.SignedIn:
		return f.signedIn(tool.Connection)
	}
	return f.setting(tool.Connection, tool.Sender.Connection)
}

func (f Senders) signedIn(connection string) ([]string, bool) {
	held, ok := f.connection(connection)
	switch {
	case !ok:
		return nil, false
	case !held.EndUser:
		return []string{"the account signed in to connection " + connection}, true
	case f.Person == "":
		return nil, false
	}
	return []string{"the signed-in account of " + f.Person}, true
}

func (f Senders) setting(connection, path string) ([]string, bool) {
	held, ok := f.connection(connection)
	if !ok {
		return nil, false
	}
	encoded, _ := json.Marshal(held)
	var settings map[string]any
	_ = json.Unmarshal(encoded, &settings)
	names, read := gather(settings, strings.Split(path, "."))
	return names, read && len(names) > 0
}

func (f Senders) connection(name string) (Connection, bool) {
	if f.Table == nil {
		return Connection{}, false
	}
	held, ok := f.Table.Connections[name]
	return held, ok
}
