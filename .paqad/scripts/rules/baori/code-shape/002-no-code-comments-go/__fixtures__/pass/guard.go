// Package guard runs the compiled plan.
package guard

//go:generate stringer -type=State

// State is where a run stands.
type State int

// Handler runs one step and reports its error.
type Handler func(step string) error

// Run calls h for each step, in order.
func Run(steps []string, h Handler) error {
	note := "a // inside a string"
	raw := `/* raw, still not a comment */`
	for _, s := range append(steps, note, raw) {
		if err := h(s); err != nil {
			return err
		}
	}
	return nil
}
