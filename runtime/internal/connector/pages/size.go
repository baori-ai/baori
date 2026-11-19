package pages

// SizeFor is the page size a read is sent under a guard's --page-size: the cap when the tool declares a page size
// field and a cap is set, else zero, which sends none and leaves the provider's own page size.
func SizeFor(fields Fields, capped int) int {
	if fields.Size == "" || capped <= 0 {
		return 0
	}
	return capped
}
