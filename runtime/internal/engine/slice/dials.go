package slice

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// ErrDials means the slice policy file cannot be used, so the guard does not start.
var ErrDials = errors.New("the slice policy cannot be used")

// maxDialsBytes is far above any slice policy, which is one version and three numbers.
const maxDialsBytes = 4 << 10

const dialsVersion = "1"

// dial is one number of the slice policy file: its field, its bounds and where it goes. slice-policy.json in the
// contract holds the same bounds, and a test keeps the two equal.
type dial struct {
	field     string
	low, high int64
	set       func(*Standard, int64)
}

func dials() []dial {
	return []dial{
		{"lanes", 1, 8, func(s *Standard, n int64) { s.Lanes = int(n) }},
		{"checkpoint_seconds", 5, 60, func(s *Standard, n int64) { s.Every = time.Duration(n) * time.Second }},
		{"slice_seconds", 45, 840, func(s *Standard, n int64) { s.Slice = time.Duration(n) * time.Second }},
	}
}

// ReadDials reads the slice policy file of the runtime image and gives the policy it dials. No path and no file both
// give the default. A field it does not know, a wrong type or a number out of bounds is refused by name: a host that
// asked for a pace it does not get must not start.
func ReadDials(path string) (Standard, error) {
	if path == "" {
		return Default(), nil
	}
	file, err := os.Open(filepath.Clean(path))
	if errors.Is(err, fs.ErrNotExist) {
		return Default(), nil
	}
	if err != nil {
		return Standard{}, fmt.Errorf("%w: %w", ErrDials, err)
	}
	defer func() { _ = file.Close() }()
	raw, err := io.ReadAll(io.LimitReader(file, maxDialsBytes+1))
	if err != nil {
		return Standard{}, fmt.Errorf("%w: %w", ErrDials, err)
	}
	policy, err := parseDials(raw)
	if err != nil {
		return Standard{}, fmt.Errorf("%w: %s: %w", ErrDials, path, err)
	}
	return policy, nil
}

func parseDials(raw []byte) (Standard, error) {
	if len(raw) > maxDialsBytes {
		return Standard{}, fmt.Errorf("the file must be at most %d bytes", maxDialsBytes)
	}
	found, err := oneObject(raw)
	if err != nil {
		return Standard{}, err
	}
	if found["contract_version"] != dialsVersion {
		return Standard{}, fmt.Errorf("contract_version must be %q", dialsVersion)
	}
	delete(found, "contract_version")
	policy := Default()
	for _, d := range dials() {
		value, given := found[d.field]
		if !given {
			continue
		}
		n, ok := whole(value)
		if !ok || n < d.low || n > d.high {
			return Standard{}, fmt.Errorf("%s must be a whole number from %d to %d", d.field, d.low, d.high)
		}
		d.set(&policy, n)
		delete(found, d.field)
	}
	for field := range found {
		return Standard{}, fmt.Errorf("%q is no field of a slice policy; it takes lanes, checkpoint_seconds and "+
			"slice_seconds", field)
	}
	return policy, nil
}

func oneObject(raw []byte) (map[string]any, error) {
	var found map[string]any
	reader := json.NewDecoder(bytes.NewReader(raw))
	reader.UseNumber()
	if err := reader.Decode(&found); err != nil || found == nil {
		return nil, errors.New("the file must be one JSON object")
	}
	if _, err := reader.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("the file must be one JSON object and nothing after it")
	}
	return found, nil
}

func whole(value any) (int64, bool) {
	number, ok := value.(json.Number)
	if !ok {
		return 0, false
	}
	n, err := number.Int64()
	return n, err == nil
}

// ForPlan is the policy for a plan's profile: the profile's own slice and checkpoint on this host's lanes, or the
// host's dials for a plan with no profile.
func (s Standard) ForPlan(profile string) Policy {
	p, ok := ProfileNamed(profile)
	if !ok {
		return s
	}
	policy := p.Policy()
	if s.Lanes > 0 {
		policy.Lanes = s.Lanes
	}
	return policy
}
