package digitalocean

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/drivercommon"
)

const (
	partLimit  = 6
	hashLength = 8
	appLimit   = 32
)

var (
	regionShape = regexp.MustCompile(`^[a-z]{3}[0-9]$`)
	idShape     = regexp.MustCompile(`^[0-9a-f-]{8,40}$`)
)

func slug(text string, limit int) string { return drivercommon.Slug(text, limit) }

// EnvironmentID is the name of the environment's app, and the stem of its database's name: baori, the company and
// environment names and a digest of the location, company, name and any named application, so two environments never
// share one. An app name is at most 32 characters, so this is at most 28.
func EnvironmentID(location drivers.LocationRef, environment drivers.Environment) string {
	return drivercommon.ShortEnvironmentID(location, environment, partLimit)
}

// place is a location read back: the region as a database names it, and the project.
type place struct {
	region  string
	project string
}

// appRegion is the region as an app names it: the letters of the database region, fra for fra1.
func (p place) appRegion() string { return p.region[:len(p.region)-1] }

func placeOf(location drivers.LocationRef) (place, error) {
	region, project, _ := strings.Cut(location.ID, ":")
	if !regionShape.MatchString(region) || !idShape.MatchString(project) {
		return place{}, fmt.Errorf("%w: %q is not <region>:<project id>", ErrLocation, location.ID)
	}
	return place{region: region, project: project}, nil
}

func namesOf(ref drivers.EnvironmentRef) (names, error) {
	where, err := drivercommon.Place(ref, placeOf, appLimit, ErrLocation)
	if err != nil {
		return names{}, err
	}
	return names{place: where, env: ref.ID}, nil
}

// names are the resources of one environment.
type names struct {
	place
	env string
}

func (n names) app() string      { return n.env }
func (n names) database() string { return n.env + "-db" }
