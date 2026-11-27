package pages

import (
	"log/slog"
	"sync/atomic"
)

// The brands BAORI_BRAND may name, a fixed list built in. The key is the setting; the value is the top product's name
// the footer shows before "Baori by Eliyce", empty for Baori alone. Nothing outside this list is ever shown.
func brands() map[string]string {
	return map[string]string{
		"":      "",
		"baori": "",
		"egret": "Egret",
	}
}

// Options are the page settings the connector reads at start: Brand is BAORI_BRAND, a key of the fixed brand list
// (empty or unknown shows "Baori by Eliyce" alone), and Log takes the start line of an unknown brand (nil is
// slog.Default()).
type Options struct {
	Brand string
	Log   *slog.Logger
}

// shown is the top product name every page footer shows, empty for Baori alone.
var shown atomic.Pointer[string] //nolint:gochecknoglobals // set once at start; Render is a free function

// Configure sets the footer brand of every page from the fixed list. An unknown value falls back to "Baori by Eliyce"
// and logs one start line naming the keys it takes; the value itself is never shown.
func Configure(opts Options) {
	log := opts.Log
	if log == nil {
		log = slog.Default()
	}
	name, ok := brands()[opts.Brand]
	if !ok {
		log.Warn("BAORI_BRAND is not a known brand, so pages show \"Baori by Eliyce\"", "known", "baori, egret")
	}
	shown.Store(&name)
}

// product is the top product name the footer shows, empty for Baori alone.
func product() string {
	if name := shown.Load(); name != nil {
		return *name
	}
	return ""
}
