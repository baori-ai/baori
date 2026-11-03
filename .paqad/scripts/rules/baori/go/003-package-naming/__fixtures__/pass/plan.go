// Package plan holds the compiled plan.
package plan

type Plan struct{ title string }

// Title returns the plan title.
func (p Plan) Title() string { return p.title }

func Getenv(key string) string { return key }
