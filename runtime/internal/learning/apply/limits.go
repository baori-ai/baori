package apply

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/learning"
)

// The prefixes of a lesson target that names a limit of the agent.
const (
	TargetPermission = "permission:"
	TargetBudget     = "budget:"
	TargetThreshold  = "threshold:"
)

// Limits is what the live agent may do now: its granted connections as connection:access, its budget share and its
// thresholds by name.
type Limits struct {
	Grants     []string
	Budget     float64
	Thresholds map[string]float64
}

// LiveAgent gives the limits of an agent as it is deployed now.
type LiveAgent interface {
	Limits(ctx context.Context, tenant, agent string) (Limits, error)
}

// Guard says whether a lesson would widen the live agent.
type Guard interface {
	Widens(ctx context.Context, tenant string, l learning.Lesson) (bool, error)
}

// LimitCheck is the guard over a lesson's target, checked against the live agent at apply: a permission the agent
// is not granted, a budget share above its own, or a threshold below its own widens it. A target that names no limit
// widens nothing.
type LimitCheck struct {
	Live LiveAgent
}

var _ Guard = LimitCheck{}

// Widens reads the lesson's target and compares it with the live agent's limits.
func (c LimitCheck) Widens(ctx context.Context, tenant string, l learning.Lesson) (bool, error) {
	if !namesALimit(l.Target) {
		return false, nil
	}
	live, err := c.Live.Limits(ctx, tenant, l.Agent)
	if err != nil {
		return false, fmt.Errorf("reading the live limits of %s: %w", l.Agent, err)
	}
	switch {
	case strings.HasPrefix(l.Target, TargetPermission):
		return !slices.Contains(live.Grants, strings.TrimPrefix(l.Target, TargetPermission)), nil
	case strings.HasPrefix(l.Target, TargetBudget):
		share, ok := number(strings.TrimPrefix(l.Target, TargetBudget))
		return !ok || share > live.Budget, nil
	default:
		name, value, _ := strings.Cut(strings.TrimPrefix(l.Target, TargetThreshold), ":")
		threshold, ok := number(value)
		current, known := live.Thresholds[name]
		return !ok || !known || threshold < current, nil
	}
}

func namesALimit(target string) bool {
	return strings.HasPrefix(target, TargetPermission) || strings.HasPrefix(target, TargetBudget) ||
		strings.HasPrefix(target, TargetThreshold)
}

func number(text string) (float64, bool) {
	value, err := strconv.ParseFloat(text, 64)
	return value, err == nil
}
