package testenv

import (
	"maps"
	"slices"
	"strings"
)

// recipientFields are the fields of a mail tool's input that name who it goes to.
func recipientFields() []string { return []string{"to", "cc", "bcc"} }

// RecipientsOf reads every address a mail tool's input names, in its to, cc and bcc fields, each a text or a list of
// texts, sorted and with no repeats.
func RecipientsOf(input any) []string {
	fields, _ := input.(map[string]any)
	found := []string{}
	for _, name := range recipientFields() {
		switch value := fields[name].(type) {
		case string:
			found = append(found, value)
		case []string:
			found = append(found, value...)
		case []any:
			for _, item := range value {
				if text, ok := item.(string); ok {
					found = append(found, text)
				}
			}
		}
	}
	for at := range found {
		found[at] = strings.ToLower(strings.TrimSpace(found[at]))
	}
	slices.Sort(found)
	return slices.Compact(found)
}

// metadataFields are the only fields of a log line a real_copy system keeps: when, what and how much, never what the
// system answered or was asked.
func metadataFields() []string {
	return []string{"at", "connection", "host", "tool", "status", "bytes", "run"}
}

// Redact gives a log line as the system it names may be logged: whole for a system holding test data, metadata only
// for a real_copy one, and for a host the environment does not list, metadata only as well, since it is not known to
// hold test data.
func (g *Guard) Redact(host string, line map[string]any) map[string]any {
	if system, listed := g.System(host); listed && !system.RealCopy {
		return maps.Clone(line)
	}
	kept := map[string]any{}
	for _, field := range metadataFields() {
		if value, ok := line[field]; ok {
			kept[field] = value
		}
	}
	return kept
}
