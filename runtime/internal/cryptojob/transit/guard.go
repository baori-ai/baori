package transit

import (
	"fmt"
	"runtime/debug"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/cryptojob/suite"
)

// disabling lists, for each suite key exchange, the GODEBUG settings that take it out of Go's TLS. Go has no GODEBUG
// setting that turns TLS 1.3 off, so none is listed for the version.
var disabling = map[string]map[string]string{ //nolint:gochecknoglobals // a fixed table
	"x25519-mlkem768": {"tlsmlkem": "0"},
}

// setting is one GODEBUG name=value and where it was set.
type setting struct {
	value string
	from  string
}

// effective reads the GODEBUG Go uses: the binary's DefaultGODEBUG (from the go.mod godebug block and the //go:debug
// lines), with the GODEBUG environment variable laid over it, a later entry winning.
func effective(getenv func(string) string, info *debug.BuildInfo) map[string]setting {
	found := map[string]setting{}
	lay := func(list, from string) {
		for entry := range strings.SplitSeq(list, ",") {
			name, value, ok := strings.Cut(strings.TrimSpace(entry), "=")
			if ok && name != "" {
				found[name] = setting{value: value, from: from}
			}
		}
	}
	if info != nil {
		for _, s := range info.Settings {
			if s.Key == "DefaultGODEBUG" {
				lay(s.Value, "built into this binary (a godebug line in go.mod or a //go:debug line)")
			}
		}
	}
	if getenv != nil {
		lay(getenv("GODEBUG"), "in the environment")
	}
	return found
}

// Check is the start-up guard: it refuses, in one sentence naming the setting, when the effective GODEBUG turns off
// the suite's key exchange, so nothing listens or dials without it. Call it before anything listens, with
// os.Getenv and the build info from debug.ReadBuildInfo.
func Check(getenv func(string) string, info *debug.BuildInfo) error {
	s, err := suite.Load()
	if err != nil {
		return err
	}
	return check(s.Transit.KeyExchange, getenv, info)
}

func check(exchange string, getenv func(string) string, info *debug.BuildInfo) error {
	if _, ok := disabling[exchange]; !ok {
		return fmt.Errorf("start-up refused: the transit job does not know the key exchange %s; use one the "+
			"suite names", exchange)
	}
	found := effective(getenv, info)
	for name, off := range disabling[exchange] {
		if got, ok := found[name]; ok && got.value == off {
			return fmt.Errorf("start-up refused: GODEBUG=%s=%s %s turns off the suite's post-quantum key exchange "+
				"%s, so remove it and start again", name, off, got.from, exchange)
		}
	}
	return nil
}
