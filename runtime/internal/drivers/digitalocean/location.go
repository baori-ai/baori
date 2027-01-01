package digitalocean

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/drivercommon"
	"github.com/baori-ai/baori/runtime/internal/drivers/rest"
)

type project struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

func hashOf(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])[:hashLength]
}

// CreateLocation makes, or finds by name, the one DigitalOcean Project of the account and region, which holds
// everything the driver makes for inventory, and the account's Basic container registry. The project's description
// keeps the location's tags, since a project is the one place DigitalOcean lets an app be grouped. A second call
// gives the same location.
func (d *Driver) CreateLocation(ctx context.Context, location drivers.Location) (drivers.LocationRef, error) {
	if !regionShape.MatchString(location.Region) {
		return drivers.LocationRef{}, ErrLocation
	}
	found, err := d.ensureProject(ctx, projectName(location), location.Tags)
	if err != nil {
		return drivers.LocationRef{}, err
	}
	if _, err := d.ensureRegistry(ctx, location.Account); err != nil {
		return drivers.LocationRef{}, err
	}
	return drivers.LocationRef{ID: location.Region + ":" + found.ID}, nil
}

func projectName(location drivers.Location) string {
	return "baori-" + slug(location.Account, partLimit*2) + "-" + location.Region
}

func (d *Driver) findProject(ctx context.Context, name string) (project, error) {
	var held project
	err := d.each(ctx, "/v2/projects", "projects", func(raw json.RawMessage) error {
		var one project
		if err := json.Unmarshal(raw, &one); err != nil {
			return err
		}
		if one.Name == name {
			held = one
		}
		return nil
	})
	return held, err
}

func (d *Driver) ensureProject(ctx context.Context, name string, tags map[string]string) (project, error) {
	held, err := d.findProject(ctx, name)
	if err != nil || held.ID != "" {
		return held, err
	}
	note, _ := json.Marshal(tags)
	var made struct {
		Project project `json:"project"`
	}
	err = d.send(ctx, http.MethodPost, "/v2/projects", map[string]string{
		fieldName: name, "description": string(note), "purpose": "Service or API", "environment": "Production",
	}, &made)
	return made.Project, err
}

// tagsOf are the tags every item of a project carries: the location's own, the managed mark and the project.
func (d *Driver) tagsOf(ctx context.Context, where place) (map[string]string, error) {
	var read struct {
		Project project `json:"project"`
	}
	if err := d.get(ctx, "/v2/projects/"+where.project, &read); err != nil {
		return nil, err
	}
	tags := map[string]string{}
	if strings.HasPrefix(read.Project.Description, "{") {
		_ = json.Unmarshal([]byte(read.Project.Description), &tags)
	}
	tags[TagManaged], tags[TagDriver], tags[TagLocation] = statusOK, "digitalocean", where.project
	return tags, nil
}

func missing(err error) bool { return rest.IsStatus(err, http.StatusNotFound) }

var _ drivers.OwnerChecker = (*Driver)(nil)

// The kinds of item the driver lists.
const (
	kindApp      = "app"
	kindDatabase = "dbaas"
)

// tagEnvironment starts the database tag that names its environment. DigitalOcean's tags are plain words, so a key and
// its value share one with a colon between them.
const tagEnvironment = drivercommon.TagEnvironment + ":"

func ownerTags(environment drivers.Environment) []string {
	tags := []string{}
	held := drivercommon.OwnerTags(environment)
	for _, key := range slices.Sorted(maps.Keys(held)) {
		tags = append(tags, key+":"+held[key])
	}
	return tags
}

// CheckOwner reads whose the environment is, and writes nothing. A location that is not made yet holds none.
func (d *Driver) CheckOwner(ctx context.Context, location drivers.Location, environment drivers.Environment) error {
	held, err := d.findProject(ctx, projectName(location))
	if err != nil || held.ID == "" {
		return err
	}
	_, err = d.owned(ctx, drivers.LocationRef{ID: location.Region + ":" + held.ID}, environment)
	return err
}

// owned checks the environment's owner on its database's tags, since an app cannot be tagged. An app with no database
// beside it names no owner.
func (d *Driver) owned(ctx context.Context, location drivers.LocationRef, environment drivers.Environment) (
	drivercommon.Settled, error,
) {
	items := []drivers.Item{}
	err := d.each(ctx, "/v2/databases", "databases", func(raw json.RawMessage) error {
		var one cluster
		if err := json.Unmarshal(raw, &one); err != nil {
			return err
		}
		tags := map[string]string{}
		for _, key := range []string{drivercommon.TagEnvironment, drivercommon.TagOwner, drivercommon.TagProject} {
			for _, tag := range one.Tags {
				if value, found := strings.CutPrefix(tag, key+":"); found {
					tags[key] = value
				}
			}
		}
		items = append(items, drivers.Item{Kind: kindDatabase, ID: one.ID, Tags: tags})
		return nil
	})
	if err != nil {
		return drivercommon.Settled{}, err
	}
	err = d.each(ctx, "/v2/apps", "apps", func(raw json.RawMessage) error {
		var one app
		if err := json.Unmarshal(raw, &one); err != nil {
			return err
		}
		items = append(items, drivers.Item{Kind: kindApp, ID: one.ID, Tags: map[string]string{
			drivercommon.TagEnvironment: fmt.Sprint(one.Spec[fieldName]),
		}})
		return nil
	})
	if err != nil {
		return drivercommon.Settled{}, err
	}
	return drivercommon.Settle(items, environment, func(one drivers.Environment) string {
		return EnvironmentID(location, one)
	})
}

// claim tags the environment's database with its owner, when the person claimed it. A database not made yet is made
// with the tags.
func (d *Driver) claim(ctx context.Context, settled drivercommon.Settled) error {
	for _, item := range settled.Held {
		if !settled.Claim || item.Kind != kindDatabase {
			continue
		}
		for _, tag := range ownerTags(settled.Environment) {
			if err := d.send(ctx, http.MethodPost, "/v2/tags", map[string]any{fieldName: tag}, nil); err != nil {
				return err
			}
			if err := d.send(ctx, http.MethodPost, "/v2/tags/"+tag+"/resources", map[string]any{
				"resources": []map[string]string{{"resource_id": item.ID, "resource_type": "database"}},
			}, nil); err != nil {
				return err
			}
		}
	}
	return nil
}
