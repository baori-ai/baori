package guard

import "fmt"

// Describe names a step.
func Describe(id string) string {
	// Prefix the id so the log is greppable.
	label := fmt.Sprintf("step:%s", id)
	return label
}
