package digitalocean

import (
	"context"
	"fmt"

	"github.com/baori-ai/baori/runtime/internal/drivers"
)

// PriceDate is the day the price table below was read from DigitalOcean's pricing pages.
const PriceDate = "28 November 2026"

// The fixed monthly prices, in US dollars, read on PriceDate: the smallest Managed PostgreSQL node (1 vCPU, 1 GiB)
// and the Basic container registry.
const (
	databaseMonthly = 15.15
	registryMonthly = 5.00
)

type instance struct {
	slug     string
	memoryMB int
	monthly  float64
}

// instances are the App Platform sizes of one container, smallest first, with their monthly price.
func instances() []instance {
	return []instance{
		{"apps-s-1vcpu-0.5gb", 512, 5},
		{"apps-s-1vcpu-1gb", 1024, 12},
		{"apps-s-1vcpu-2gb", 2048, 25},
		{"apps-s-2vcpu-4gb", 4096, 50},
		{"apps-d-2vcpu-8gb", 8192, 98},
		{"apps-d-4vcpu-16gb", 16384, 196},
		{"apps-d-8vcpu-32gb", 32768, 392},
	}
}

// instanceFor is the smallest size with at least memoryMB, or the size named when memoryMB is zero.
func instanceFor(memoryMB int, named string) (instance, bool) {
	for _, one := range instances() {
		if (memoryMB > 0 && one.memoryMB >= memoryMB) || (memoryMB <= 0 && one.slug == named) {
			return one, true
		}
	}
	return instance{}, false
}

// EstimateCost works the fixed monthly cost out from a static price table dated PriceDate, and labels it an
// estimate. One instance always runs, so the cost does not fall to zero when nothing is called: it is the instance,
// the smallest Managed PostgreSQL and the Basic registry, and no object storage. Traffic and extra bandwidth are
// not in it.
func (d *Driver) EstimateCost(_ context.Context, environment drivers.EnvironmentRef,
	scaling drivers.Scaling,
) (drivers.Estimate, error) {
	if environment != (drivers.EnvironmentRef{}) {
		if _, err := namesOf(environment); err != nil {
			return drivers.Estimate{}, err
		}
	}
	size, found := instanceFor(scaling.MemoryMB, d.size())
	if !found {
		size = instances()[len(instances())-1]
	}
	return drivers.Estimate{
		Label: drivers.EstimateLabel, Currency: "USD", Monthly: size.monthly + databaseMonthly + registryMonthly,
		Basis: []string{
			fmt.Sprintf("one always-on App Platform instance, %s, %.2f USD a month", size.slug, size.monthly),
			fmt.Sprintf("the smallest Managed PostgreSQL, %.2f USD a month", databaseMonthly),
			fmt.Sprintf("the Basic container registry, %.2f USD a month", registryMonthly),
			"no object storage, no extra bandwidth, prices read " + PriceDate,
		},
	}, nil
}
