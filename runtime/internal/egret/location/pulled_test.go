package location

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers"
)

// puller keeps each pull its environments were told of.
type puller struct {
	drivers.Driver
	told []string
	away error
}

func (p *puller) PullRelease(_ context.Context, ref drivers.EnvironmentRef, digest string, asked drivers.Asked) error {
	p.told = append(p.told, ref.ID+" "+digest+" "+asked.Kind+" "+asked.Person)
	return p.away
}

// AC-106: a pull reaches the guard of each environment of its name at every location, and one that could not be
// reached is an error, so the pull is sent again.
//
// @obligation AC-106
func TestAC106APullReachesTheGuardOfEachEnvironmentOfItsNameAlone(t *testing.T) {
	r := newOpsRig(t)
	r.attach(t, berlin, staging, "baori-env-berlin")
	cloud := &puller{}
	o := r.options.Options
	o.DriverFor = func(context.Context, Place) (drivers.Driver, error) { return cloud, nil }
	if err := o.TellPulled(t.Context(), staging, "sha256:a", "sara"); err != nil {
		t.Fatal(err)
	}
	slices.Sort(cloud.told)
	want := []string{"baori-env-berlin sha256:a person sara", "baori-env-staging sha256:a person sara"}
	if !slices.Equal(cloud.told, want) {
		t.Fatalf("told %v, want %v", cloud.told, want)
	}
	cloud.away = errors.New("the guard is away")
	if err := o.TellPulled(t.Context(), staging, "sha256:a", "sara"); !errors.Is(err, cloud.away) {
		t.Fatalf("a guard that is away gave %v", err)
	}
	o.DriverFor = func(context.Context, Place) (drivers.Driver, error) { return nil, cloud.away }
	if err := o.TellPulled(t.Context(), staging, "sha256:a", "sara"); !errors.Is(err, cloud.away) {
		t.Fatalf("a role that cannot be taken gave %v", err)
	}
	o.DriverFor = func(context.Context, Place) (drivers.Driver, error) { return r.cloud, nil }
	if err := o.TellPulled(t.Context(), staging, "sha256:a", "sara"); err != nil {
		t.Fatalf("a driver with nothing to tell gave %v", err)
	}
	if err := (Options{}).TellPulled(t.Context(), staging, "sha256:a", "sara"); err != nil {
		t.Fatalf("a gate with no environments gave %v", err)
	}
}
