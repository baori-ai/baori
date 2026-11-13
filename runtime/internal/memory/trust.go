package memory

import (
	"maps"
	"slices"

	"github.com/baori-ai/baori/runtime/internal/memory/wire"
)

// personal is the data class whose fields the guard seals and keeps for a year by default.
const personal = "personal"

// labelled is the trust of a record after a write, one level deep (rule 10). A set field is as trusted as the flow line
// that wrote it, an increment is always trusted, a removed field loses its label, and an appended list once given
// untrusted items stays untrusted.
func labelled(trust map[string]string, write Write) map[string]string {
	labels := maps.Clone(trust)
	if labels == nil {
		labels = map[string]string{}
	}
	for name, value := range write.Fields {
		switch {
		case value == nil && !slices.Contains(write.Append, name):
			delete(labels, name)
		case slices.Contains(write.Untrusted, name):
			labels[name] = wire.TrustUntrusted
		case !slices.Contains(write.Append, name) || labels[name] != wire.TrustUntrusted:
			labels[name] = wire.TrustTrusted
		}
	}
	for _, name := range write.Increment {
		labels[name] = wire.TrustTrusted
	}
	return labels
}

// Untrusted names the recalled fields a stored record labels untrusted, sorted, so a later run marks what reads them
// untrusted. A default the record does not hold is trusted.
func Untrusted(body wire.Body, found bool) []string {
	if !found {
		return nil
	}
	var names []string
	for name, label := range body.Envelope.Trust {
		if _, held := body.Fields[name]; held && label == wire.TrustUntrusted {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return names
}
