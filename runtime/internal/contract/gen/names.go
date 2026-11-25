package main

import (
	"sort"
	"strings"
)

// fileName is the file of one contract's types, so no generated file grows past the line limit.
func fileName(name string) string {
	if name == commonName {
		return "types_gen.go"
	}
	return "types_" + strings.ReplaceAll(name, "-", "_") + "_gen.go"
}

func sortedFiles(files map[string][]byte) []string {
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func firstLine(s string) string {
	s = strings.ReplaceAll(s, "\n", " ")
	if len(s) > 100 {
		s = s[:100]
		if i := strings.LastIndex(s, " "); i > 0 {
			s = s[:i]
		}
		s += "..."
	}
	return s
}

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func initialisms() map[string]string {
	return map[string]string{"id": "ID", "url": "URL", "ci": "CI", "sha": "SHA", "ip": "IP", "pid": "PID", "ai": "AI"}
}

func goName(s string) string {
	parts := strings.FieldsFunc(s, func(r rune) bool { return r == '_' || r == '-' || r == '.' || r == '/' })
	var b strings.Builder
	for _, p := range parts {
		if up, ok := initialisms()[strings.ToLower(p)]; ok {
			b.WriteString(up)
			continue
		}
		b.WriteString(strings.ToUpper(p[:1]) + p[1:])
	}
	return b.String()
}
