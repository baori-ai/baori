package guard

// Check runs the plan once.
// See #2045 for why the retry is capped.
func Check() int {
	return 3
}
