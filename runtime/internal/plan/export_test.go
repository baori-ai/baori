package plan

// ContractSchema is the embedded copy, for the test that holds it equal to the contract's file.
func ContractSchema() []byte {
	return contractSchema
}

// ValidatorOf compiles another schema document, for the test of what happens when one does not compile.
func ValidatorOf(document []byte) (func(data []byte) error, error) {
	return validatorOf(document)
}
