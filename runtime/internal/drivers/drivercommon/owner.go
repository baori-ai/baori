package drivercommon

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"maps"
	"regexp"

	"github.com/baori-ai/baori/runtime/internal/drivers"
)

// The tags that say whose an environment is: its owner, the named application or else the project, and the project
// that attached it.
const (
	TagOwner   = "baori:owner"
	TagProject = "baori:project"
)

const ownerSlug = 40

// plainOwner is a name every cloud takes in a tag as it is.
var plainOwner = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)

// OwnerTag is an owner's name as a tag carries it: a plain name as it is, and any other cut to a slug with a digest of
// the whole name, so two names never share a tag.
func OwnerTag(name string) string {
	if name == "" || plainOwner.MatchString(name) {
		return name
	}
	sum := sha256.Sum256([]byte(name))
	return Slug(name, ownerSlug) + "-" + hex.EncodeToString(sum[:])[:hashLength]
}

// IsOwnerTag says whether a tag says whose an environment is, so it is never copied from what environments share.
func IsOwnerTag(key string) bool { return key == TagOwner || key == TagProject }

func ownerOf(environment drivers.Environment) string {
	if environment.Application != "" {
		return OwnerTag(environment.Application)
	}
	return OwnerTag(environment.Project)
}

// OwnerTags are the owner and project tags of an environment, without the ones it does not name.
func OwnerTags(environment drivers.Environment) map[string]string {
	tags := map[string]string{TagOwner: ownerOf(environment), TagProject: OwnerTag(environment.Project)}
	maps.DeleteFunc(tags, func(_, value string) bool { return value == "" })
	return tags
}

// Settled is the environment an attach works on once its owner is checked: the environment, its id, the resources it
// already has, and whether those take the owner tag now because the person claimed them.
type Settled struct {
	Environment drivers.Environment
	ID          string
	Held        []drivers.Item
	Claim       bool
}

// Settle checks whose the environment is before anything is written. items are the location's resources with their
// tags and idOf names an environment. An environment the project already has keeps its id whatever application is
// named now. One that another owner has, or that the project has under another application, is drivers.ErrOtherOwner.
// One whose resources name no owner is drivers.ErrUnclaimed, unless its id was kept from an earlier attach, the person
// claims it, or the caller names no owner at all.
func Settle(
	items []drivers.Item, environment drivers.Environment, idOf func(drivers.Environment) string,
) (Settled, error) {
	owners := ownersByID(items)
	settled := Settled{Environment: environment, ID: environment.Attached}
	if settled.ID == "" {
		var err error
		if settled.Environment, err = ownOf(items, owners, environment, idOf); err != nil {
			return Settled{}, err
		}
		settled.ID = idOf(settled.Environment)
	}
	for _, item := range items {
		if item.Tags[TagEnvironment] == settled.ID {
			settled.Held = append(settled.Held, item)
		}
	}
	owner := ownerOf(settled.Environment)
	for held := range owners[settled.ID] {
		if held != owner {
			return Settled{}, otherOwner(settled.ID, held)
		}
	}
	if len(settled.Held) == 0 || len(owners[settled.ID]) > 0 || owner == "" {
		return settled, nil
	}
	return unowned(settled)
}

// unowned settles an environment whose resources name no owner. One attached again on its kept id goes on naming none,
// so nothing the attach makes takes an owner the rest does not have.
func unowned(settled Settled) (Settled, error) {
	settled.Claim = settled.Environment.Claim
	switch {
	case settled.Claim:
		return settled, nil
	case settled.Environment.Attached == "":
		return Settled{}, fmt.Errorf("%w: %s", drivers.ErrUnclaimed, settled.ID)
	}
	settled.Environment.Application, settled.Environment.Project = "", ""
	return settled, nil
}

func otherOwner(id, held string) error {
	return fmt.Errorf("%w: %s belongs to %s", drivers.ErrOtherOwner, id, held)
}

func ownersByID(items []drivers.Item) map[string]map[string]bool {
	owners := map[string]map[string]bool{}
	for _, item := range items {
		id, owner := item.Tags[TagEnvironment], item.Tags[TagOwner]
		if id == "" || owner == "" {
			continue
		}
		if owners[id] == nil {
			owners[id] = map[string]bool{}
		}
		owners[id][owner] = true
	}
	return owners
}

// ownOf gives the environment the project already has under this company and name, or the one asked for when it has
// none, and refuses one it has under an application that is not the one named.
func ownOf(
	items []drivers.Item, owners map[string]map[string]bool, environment drivers.Environment,
	idOf func(drivers.Environment) string,
) (drivers.Environment, error) {
	project := OwnerTag(environment.Project)
	if project == "" || owners[idOf(environment)][ownerOf(environment)] {
		return environment, nil
	}
	unnamed := environment
	unnamed.Application = ""
	if owners[idOf(unnamed)][project] {
		return unnamed, nil
	}
	for _, item := range items {
		if item.Tags[TagProject] != project {
			continue
		}
		named := environment
		named.Application = item.Tags[TagOwner]
		if id := idOf(named); item.Tags[TagEnvironment] == id {
			return drivers.Environment{}, otherOwner(id, named.Application)
		}
	}
	return environment, nil
}

// Naming is how a cloud names an environment: its id at a location, and the names of what belongs to that id.
type Naming[N any] struct {
	ID    func(drivers.LocationRef, drivers.Environment) string
	Names func(drivers.EnvironmentRef) (N, error)
}

// SettleNamed settles whose the environment is, as Settle does, and gives the names of what belongs to it.
func SettleNamed[N any](
	items []drivers.Item, location drivers.LocationRef, environment drivers.Environment, naming Naming[N],
) (Settled, N, error) {
	settled, err := Settle(items, environment, func(one drivers.Environment) string { return naming.ID(location, one) })
	if err != nil {
		var none N
		return settled, none, err
	}
	names, err := naming.Names(drivers.EnvironmentRef{Location: location, ID: settled.ID})
	return settled, names, err
}
