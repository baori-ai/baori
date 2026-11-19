// Package aws is the one endpoint seam every AWS client reads. A single setting, baori.drivers.aws.endpoint, is read
// from the guard's environment as BAORI_DRIVERS_AWS_ENDPOINT, the same key the EventBridge wakes driver reads. Empty in
// production means the real regional AWS host; set means that endpoint verbatim, so there is no emulator-only code path.
package aws

// EndpointKey is the environment key the endpoint setting is read from.
const EndpointKey = "BAORI_DRIVERS_AWS_ENDPOINT"

// Settings is what every AWS client builds its host from: the region and the one endpoint override, empty in production.
type Settings struct {
	Region   string
	Endpoint string
}

// From reads the endpoint seam from the environment, with the region the caller already knows. A nil reader is empty.
func From(env func(string) string, region string) Settings {
	read := env
	if read == nil {
		read = func(string) string { return "" }
	}
	return Settings{Region: region, Endpoint: read(EndpointKey)}
}

// EndpointFor is the base host a client of service reaches: the override verbatim when it is set, or the real regional
// AWS host https://<service>.<region>.amazonaws.com when the override is empty, as it is in production.
func (s Settings) EndpointFor(service string) string {
	if s.Endpoint != "" {
		return s.Endpoint
	}
	return "https://" + service + "." + s.Region + ".amazonaws.com"
}
