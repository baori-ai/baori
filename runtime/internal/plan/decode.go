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
	var head struct {
		Plan int `json:"plan"`
	}
	if err := json.Unmarshal(data, &head); err != nil {
		return nil, fmt.Errorf("the plan is not valid JSON: %w", err)
	}
	if head.Plan != Version {
		return nil, fmt.Errorf("%w: found plan version %d, this guard reads plan version %d", ErrVersion, head.Plan, Version)
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var p Plan
	if err := dec.Decode(&p); err != nil {
		return nil, fmt.Errorf("the plan does not match the contract: %w", err)
	}
	if err := checkInlineVersions(&p); err != nil {
		return nil, err
	}
	return &p, nil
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
