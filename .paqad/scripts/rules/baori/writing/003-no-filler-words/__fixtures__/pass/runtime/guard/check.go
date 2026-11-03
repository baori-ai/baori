package guard

import "errors"

// Check is simply a stub for now; the comment is not a message.
func Check() error {
	return errors.New("plan has no steps: add one step and compile again")
}
