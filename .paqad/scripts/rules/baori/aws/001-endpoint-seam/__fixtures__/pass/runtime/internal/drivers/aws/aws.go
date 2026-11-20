package aws

// From reads the one endpoint seam, empty in production.
func From(env func(string) string) string {
	return env("BAORI_DRIVERS_AWS_ENDPOINT")
}

// EndpointFor builds the real regional AWS host from the region when the seam is empty.
func EndpointFor(endpoint, service, region string) string {
	if endpoint != "" {
		return endpoint
	}
	return "https://" + service + "." + region + ".amazonaws.com"
}
