package slice

import "time"

// ProfileTestFast is the fast time profile of section 11.1.
const ProfileTestFast = "test-fast"

// Profile is a time profile: the ceiling of one invocation, its slice, the checkpoint interval and the park threshold.
type Profile struct {
	Ceiling         time.Duration
	Slice           time.Duration
	CheckpointEvery time.Duration
	ParkThreshold   time.Duration
}

func profiles() map[string]Profile {
	return map[string]Profile{
		ProfileTestFast: {
			Ceiling: 60 * time.Second, Slice: 45 * time.Second,
			CheckpointEvery: 5 * time.Second, ParkThreshold: 2 * time.Second,
		},
	}
}

// ProfileNamed gives the profile a plan names; false for a name that is no profile, which the build already refuses.
func ProfileNamed(name string) (Profile, bool) {
	p, ok := profiles()[name]
	return p, ok
}

// Policy is the standard policy with the profile's values.
func (p Profile) Policy() Standard {
	return Standard{Every: p.CheckpointEvery, Lanes: DefaultLanes, Slice: p.Slice}
}

// ForPlan is the policy for a plan's profile: the profile's values, or Default for none.
func ForPlan(profile string) Policy {
	if p, ok := ProfileNamed(profile); ok {
		return p.Policy()
	}
	return Default()
}
