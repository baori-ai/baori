package location

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// environmentOf is the environment an attach asks the driver for: the location is its application, so two locations
// never share one, and one this gate attached before in the same account and region keeps the id it has.
func (h handler) environmentOf(doc contract.LocationRequest, asked contract.LocationRequestLocationEnvironmentDef) (
	drivers.Environment, error,
) {
	environment := drivers.Environment{
		Name: asked.Name, Company: h.o.Company, Application: doc.Location, Tags: environmentTags(asked),
	}
	if h.o.Attached == nil {
		return environment, nil
	}
	held, found, err := h.o.Attached.Of(doc.Location, asked.Name)
	if found && held.Account == doc.Account && held.Region == doc.Region {
		environment.Attached = held.EnvironmentID
	}
	return environment, err
}

// ownerCode asks the driver, before anything is written, whose the environment is, and gives the refusal code.
func ownerCode(
	ctx context.Context, driver drivers.Driver, place drivers.Location, environment drivers.Environment,
) string {
	checker, ok := driver.(drivers.OwnerChecker)
	if !ok {
		return ""
	}
	return attachCode(checker.CheckOwner(ctx, place, environment))
}

// attachCode is the refusal of an attach the driver would not do: location-environment-unclaimed for an environment
// with no owner, location-environment-shared for one another application has, and location-driver-failed otherwise.
func attachCode(err error) string {
	switch {
	case errors.Is(err, drivers.ErrUnclaimed):
		return chain.CodeLocationUnclaimed
	case errors.Is(err, drivers.ErrOtherOwner):
		return chain.CodeLocationShared
	}
	return codeOf(err)
}

// Sharing gives the attachments that hold the environment an attachment names, its own among them: more than one when
// two locations were given one environment before an environment knew its location.
func (a *AttachedFiles) Sharing(attachment Attachment) ([]Attachment, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	files, err := filepath.Glob(filepath.Join(a.Dir, attachedFolder, "*"))
	if err != nil {
		return nil, err
	}
	sharing := []Attachment{}
	for _, file := range files {
		raw, err := os.ReadFile(filepath.Clean(file))
		if err != nil {
			return nil, err
		}
		var one Attachment
		if json.Unmarshal(raw, &one) == nil && one.Ref() == attachment.Ref() {
			sharing = append(sharing, one)
		}
	}
	return sharing, nil
}

// sharedSentence names the locations that hold one environment. One attached before the record kept its location's name
// is called another location.
func sharedSentence(location string, sharing []Attachment) string {
	others := []string{}
	for _, one := range sharing {
		if one.Location != "" && one.Location != location {
			others = append(others, one.Location)
		}
	}
	other := "another location"
	if len(others) > 0 {
		other = slices.Min(others)
	}
	return "The locations " + location + " and " + other + " hold one environment, so nothing was changed. Attach one " +
		"of them under another environment name, then drop its old record as docs/drivers/aws.md says."
}

// secretsPathOf gives the secrets path the driver keeps for an attached environment, as its namer names it.
func (o Options) secretsPathOf(location, environment string) []Resource {
	if o.Names == nil || o.Attached == nil {
		return nil
	}
	held, found, err := o.Attached.Of(location, environment)
	if err != nil || !found {
		return nil
	}
	return slices.DeleteFunc(o.Names(held.Ref().Location, held.Ref()), func(one Resource) bool {
		return one.Kind != KindSecretsPath
	})
}
