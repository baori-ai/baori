package dataapi

// New hardcodes the local-data-api emulator gateway: an emulator-only code path the rule forbids.
func New() string {
	return "http://127.0.0.1:4566"
}
