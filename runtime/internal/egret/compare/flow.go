package compare

import (
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strconv"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/contract"
)

// flowFacts are the facts of the flows of every agent of a release: what the agent does, how many steps it has, the
// tools, connections, hosts and data classes it names, and its never rules. They come from the release projection the
// road verified; no code line is read or shown. An empty value is shown as "yes" so a presence reads in words.
func flowFacts(release contract.Release) []fact {
	var out []fact
	for _, agent := range release.Projection.Agents {
		name := string(agent.Name)
		add := func(label, key, value string) {
			out = append(out, fact{agent: name, name: key, label: label, value: value})
		}
		add("What it does", "job", agent.Job.Text)
		add("Steps", "steps", strconv.FormatInt(agent.Steps, 10))
		if agent.Module != nil {
			add("Module", "module", string(*agent.Module))
		}
		if agent.Success != nil {
			add("What success looks like", "success", agent.Success.Text)
		}
		for _, tool := range agent.Tools {
			add("Tool", "tools."+tool.Name, tool.Access)
		}
		for _, connection := range agent.Connections {
			keys := slices.Clone(connection.Keys)
			slices.Sort(keys)
			add("Connection", "connections."+string(connection.Name), strings.Join(keys, ", "))
		}
		for _, host := range agent.Hosts {
			add("Host", "hosts."+host, "allowed")
		}
		for _, class := range agent.DataClasses {
			add("Data class", "data_classes."+class, "used")
		}
		for _, never := range agent.Never {
			sum := sha256.Sum256([]byte(never.Text))
			add("Never rule", "never."+hex.EncodeToString(sum[:4]), never.Text)
		}
	}
	return out
}

// agentsOf are the agent names of a release, in its order.
func agentsOf(release contract.Release) []string {
	names := make([]string, 0, len(release.Projection.Agents))
	for _, agent := range release.Projection.Agents {
		names = append(names, string(agent.Name))
	}
	return names
}
