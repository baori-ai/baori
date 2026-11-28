package digitalocean

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/drivers"
)

const (
	partLimit  = 6
	hashLength = 8
	appLimit   = 32
)

var (
	slugDrop    = regexp.MustCompile(`[^a-z0-9]+`)
	regionShape = regexp.MustCompile(`^[a-z]{3}[0-9]$`)
	idShape     = regexp.MustCompile(`^[0-9a-f-]{8,40}$`)
)

func slug(text string, limit int) string {
	cleaned := strings.Trim(slugDrop.ReplaceAllString(strings.ToLower(text), "-"), "-")
	return strings.TrimRight(cleaned[:min(len(cleaned), limit)], "-")
}

// EnvironmentID is the name of the environment's app, and the stem of its database's name: baori, the company and
// environment names and a digest of the location, company and name, so two environments never share one. An app name
// is at most 32 characters, so this is at most 28.
func EnvironmentID(location drivers.LocationRef, environment drivers.Environment) string {
	sum := sha256.Sum256([]byte(location.ID + "\x00" + environment.Company + "\x00" + environment.Name))
	parts := []string{"baori", slug(environment.Company, partLimit), slug(environment.Name, partLimit)}
	kept := []string{}
	for _, part := range parts {
		if part != "" {
			kept = append(kept, part)
		}
	}
	return strings.Join(append(kept, hex.EncodeToString(sum[:])[:hashLength]), "-")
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

// names are the resources of one environment.
type names struct {
	place
	env string
}

func namesOf(ref drivers.EnvironmentRef) (names, error) {
	where, err := placeOf(ref.Location)
	if err != nil {
		return names{}, err
	}
	if !strings.HasPrefix(ref.ID, "baori-") || len(ref.ID) > appLimit {
		return names{}, fmt.Errorf("%w: %q is not an environment this driver attached", ErrLocation, ref.ID)
	}
	return names{place: where, env: ref.ID}, nil
}

func (n names) app() string      { return n.env }
func (n names) database() string { return n.env + "-db" }
