package eventbridge

// base points the scheduler client at a Floci emulator host instead of the endpoint seam.
func base() string {
	return "http://floci:4566/schedules/"
}
