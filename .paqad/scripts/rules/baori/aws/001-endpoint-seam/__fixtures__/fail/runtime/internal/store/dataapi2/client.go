package dataapi2

// host hardcodes the koxudaxi local-data-api emulator, an emulator-only path the production build must never take.
func host() string {
	return "http://local-data-api:80"
}
