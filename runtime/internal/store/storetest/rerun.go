package storetest

import "strings"

// NotRerunnable gives the schema step statements that would fail when a step runs again over a schema that holds it
// already: a CREATE or an ADD COLUMN without IF NOT EXISTS. A store whose recorded version is behind its tables, as a
// test that winds the version back leaves it, runs its steps again.
func NotRerunnable(steps [][]string) []string {
	var found []string
	for _, step := range steps {
		for _, statement := range step {
			head, _, _ := strings.Cut(strings.TrimSpace(statement), "(")
			makes := strings.HasPrefix(head, "CREATE ") || strings.Contains(head, " ADD COLUMN ")
			if makes && !strings.Contains(head, " IF NOT EXISTS ") {
				found = append(found, statement)
			}
		}
	}
	return found
}
