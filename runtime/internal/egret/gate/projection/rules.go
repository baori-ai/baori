package projection

import (
	"encoding/json"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// withinPattern reads an approval's within: a whole number and one unit, s, m, h or d.
var withinPattern = regexp.MustCompile(`^(\d+)([smhd])$`)

// dataClasses are the classes a projection lists, in its order.
func dataClasses() []string {
	return []string{"public", "internal", "personal", "secret"}
}

// unitSeconds are the seconds of each unit of an approval's within.
func unitSeconds() map[string]int64 {
	return map[string]int64{"s": 1, "m": 60, "h": 3600, "d": 86400}
}

func sentence(text any) map[string]any {
	out := map[string]any{"by": "person"}
	if text != nil {
		out["text"] = text
	}
	return out
}

func sentences(node any) []any {
	out := []any{}
	if list, ok := node.([]any); ok {
		for _, text := range list {
			out = append(out, sentence(text))
		}
	}
	return out
}

// toolsOf lists the tool steps as {name: <connection>/<tool>, access}, unique and sorted by name; the access is the
// first step's with that name.
func toolsOf(tools []object) []any {
	grant := func(step object) string { return jsString(step.get("connection")) + "/" + jsString(step.get("tool")) }
	names := make([]string, 0, len(tools))
	for _, step := range tools {
		names = append(names, grant(step))
	}
	out := []any{}
	for _, name := range sortedUnique(names) {
		first := tools[slices.IndexFunc(tools, func(step object) bool { return grant(step) == name })]
		entry := map[string]any{keyName: name}
		if access := first.get("access"); access != nil {
			entry["access"] = access
		}
		out = append(out, entry)
	}
	return out
}

func hostsOf(tools []object) []string {
	var hosts []string
	for _, step := range tools {
		hosts = append(hosts, stringsOf(step.get("hosts"))...)
	}
	return sortedUnique(hosts)
}

// classesOf lists the data classes that occur anywhere in the plan as a dataClass or inside a dataClasses list.
func classesOf(plan object) []string {
	found := map[string]bool{}
	collectClasses(plan, found)
	return slices.DeleteFunc(dataClasses(), func(class string) bool { return !found[class] })
}

func collectClasses(node any, found map[string]bool) {
	switch value := node.(type) {
	case []any:
		for _, item := range value {
			collectClasses(item, found)
		}
	case object:
		for _, one := range value {
			classesIn(one, found)
			collectClasses(one.value, found)
		}
	}
}

// classesIn adds the classes one member names: a dataClass string or each entry of a dataClasses list.
func classesIn(one member, found map[string]bool) {
	if text, ok := one.value.(string); ok && one.key == "dataClass" {
		found[text] = true
	}
	list, _ := one.value.([]any)
	if one.key != "dataClasses" {
		return
	}
	for _, class := range list {
		found[jsString(class)] = true
	}
}

// budgetOf is the run budget and, when the plan has one, the month budget, in minor units.
func budgetOf(budget object) map[string]any {
	out := map[string]any{}
	if perRun := minor(asObject(budget.get("run")).get("money")); perRun != nil {
		out["per_run"] = perRun
	}
	if perMonth := minor(asObject(budget.get("month")).get("money")); perMonth != nil {
		out["per_month"] = perMonth
	}
	return out
}

func minor(node any) map[string]any {
	money, ok := node.(object)
	if !ok {
		return nil
	}
	amount, _ := strconv.ParseFloat(jsString(money.get("amount")), 64)
	return map[string]any{"amount_minor": math.Floor(amount*100 + 0.5), "currency": money.get("currency")}
}

// approvalsOf lists the approval steps in plan order with who approves, the channels set, within in seconds and the
// number of approvers needed.
func approvalsOf(steps []object) []any {
	out := []any{}
	for _, step := range steps {
		if step.get("kind") != "approval" {
			continue
		}
		var channels []string
		for _, one := range asObject(step.get("via")) {
			if one.value != false {
				channels = append(channels, one.key)
			}
		}
		entry := map[string]any{
			"who":      strings.Join(stringsOf(step.get("approvers")), ","),
			"channel":  strings.Join(sortedUnique(channels), ","),
			"within_s": seconds(step.get("within")),
		}
		putIfSet(entry, "step", step.get("approval"))
		putIfSet(entry, "required_count", step.get("count"))
		out = append(out, entry)
	}
	return out
}

func seconds(within any) any {
	match := withinPattern.FindStringSubmatch(jsString(within))
	if match == nil {
		return nil
	}
	count, err := strconv.ParseInt(match[1], 10, 64)
	if err != nil {
		return nil
	}
	return count * unitSeconds()[match[2]]
}

// connectionsOf lists the names before the colon of the plan's connections, unique and sorted, each with the secrets
// of its tool steps.
func connectionsOf(plan object, tools []object) []any {
	var names []string
	for _, grant := range stringsOf(plan.get("connections")) {
		name, _, _ := strings.Cut(grant, ":")
		names = append(names, name)
	}
	out := []any{}
	for _, name := range sortedUnique(names) {
		var keys []string
		for _, step := range tools {
			if step.get("connection") == name {
				keys = append(keys, stringsOf(step.get("secrets"))...)
			}
		}
		out = append(out, map[string]any{keyName: name, "keys": sortedUnique(keys)})
	}
	return out
}

func putIfSet(entry map[string]any, key string, value any) {
	if value != nil {
		entry[key] = value
	}
}

func asObject(node any) object {
	value, _ := node.(object)
	return value
}

func stringsOf(node any) []string {
	list, _ := node.([]any)
	out := make([]string, 0, len(list))
	for _, item := range list {
		if text, ok := item.(string); ok {
			out = append(out, text)
		}
	}
	return out
}

// jsString is String(value) of JavaScript for the values a plan holds.
func jsString(value any) string {
	switch typed := value.(type) {
	case nil:
		return "undefined"
	case string:
		return typed
	case json.Number:
		return typed.String()
	case bool:
		return strconv.FormatBool(typed)
	default:
		return "[object Object]"
	}
}

func sortedUnique(values []string) []string {
	out := append([]string{}, values...)
	slices.Sort(out)
	return slices.Compact(out)
}
