package plan

import (
	"encoding/json"
	"slices"
)

// InputRoot is the context key the run input sits under.
const InputRoot = "input"

// UntrustedInput lists the context paths of the run input whose values are untrusted (ruling A): each field the
// compiler stamped untrusted: true, such as input.body. It fails closed: a plan with no readable input schema has its
// whole input untrusted, and so has a field behind a $ref the guard does not follow, and so has a field whose value
// does not meet the id format it declares, so text is trusted as an id only once the guard has checked it.
func (p *Plan) UntrustedInput(input any) []string {
	var schema map[string]any
	if len(p.Input) == 0 || json.Unmarshal(p.Input, &schema) != nil || schema == nil {
		return []string{InputRoot}
	}
	var paths []string
	collectUntrusted(schema, input, InputRoot, &paths)
	slices.Sort(paths)
	return paths
}

func collectUntrusted(node map[string]any, value any, path string, paths *[]string) {
	if node["untrusted"] == true || node["$ref"] != nil || !ownHolds(node, value) {
		*paths = append(*paths, path)
		return
	}
	properties, _ := node["properties"].(map[string]any)
	fields, _ := value.(map[string]any)
	for name, schema := range properties {
		if field, ok := schema.(map[string]any); ok {
			collectUntrusted(field, fields[name], path+"."+name, paths)
		}
	}
}
