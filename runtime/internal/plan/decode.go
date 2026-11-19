package plan

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

// ErrVersion marks a plan in a format this guard does not read.
var ErrVersion = errors.New("plan version is not supported")

// Decode reads one plan and refuses an unknown field or a plan version other than the supported one.
func Decode(r io.Reader) (*Plan, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("reading the plan: %w", err)
	}
	if err := CheckVersion(data); err != nil {
		return nil, err
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var p Plan
	if err := dec.Decode(&p); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	if err := checkInlineVersions(&p); err != nil {
		return nil, err
	}
	if err := checkKinds(&p); err != nil {
		return nil, err
	}
	if err := checkLoops(&p); err != nil {
		return nil, err
	}
	if err := checkBinds(p.Steps, ""); err != nil {
		return nil, err
	}
	return &p, nil
}

// CheckVersion refuses a file that is not JSON or holds a plan version other than the supported one.
func CheckVersion(data []byte) error {
	var head struct {
		Plan int `json:"plan"`
	}
	if err := json.Unmarshal(data, &head); err != nil {
		return fmt.Errorf("%w: it is not valid JSON: %w", ErrInvalid, err)
	}
	if head.Plan != Version {
		return fmt.Errorf("%w: found plan version %d, this guard reads plan version %d", ErrVersion, head.Plan, Version)
	}
	return nil
}

func checkInlineVersions(p *Plan) error {
	var found error
	Walk(p, func(path string, s *Step) {
		if s.Plan != nil && s.Plan.Plan != Version && found == nil {
			found = fmt.Errorf("%w: step %s has plan version %d, this guard reads plan version %d",
				ErrVersion, path, s.Plan.Plan, Version)
		}
	})
	return found
}

// ErrKind marks a plan with a step of a kind the contract does not have.
var ErrKind = errors.New("step kind is not known")

func checkKinds(p *Plan) error {
	var found error
	Walk(p, func(path string, s *Step) {
		if !Known(s.Kind) && found == nil {
			found = fmt.Errorf("%w: step %s is of kind %q, and this guard reads only the kinds of the contract",
				ErrKind, path, s.Kind)
		}
	})
	return found
}
