package plan

// ValidatorOf compiles another schema document, for the test of what happens when one does not compile.
func ValidatorOf(document []byte) (func(data []byte) error, error) {
	return validatorOf(document)
}
