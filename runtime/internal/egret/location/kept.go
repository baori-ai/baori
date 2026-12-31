package location

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/assume"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// Attachment is what the gate keeps of an environment it attached: the location's account and region, where the
// customer's role is assumed, and the reference the driver gave, which Driver.Deploy is called on. It holds no key.
type Attachment struct {
	Account       string `json:"account"`
	Region        string `json:"region"`
	LocationID    string `json:"location_id"`
	EnvironmentID string `json:"environment_id"`
	// Location names the location that holds the attachment. One kept before this field was added has none.
	Location string `json:"location,omitempty"`
	// Environment is the environment's name. One kept before this field was added has none.
	Environment string `json:"environment,omitempty"`
	// Production is what the attach request called the environment. One kept before this field was added has none, and
	// neither has one a present person never spoke for since.
	Production *bool `json:"production,omitempty"`
}

// production says whether the environment is, or may be, production: one nobody said is a test environment counts.
func (a Attachment) production() bool {
	return a.Environment == Production || a.Production == nil || *a.Production
}

// Ref is the environment reference Driver.Deploy is called on.
func (a Attachment) Ref() drivers.EnvironmentRef {
	return drivers.EnvironmentRef{Location: drivers.LocationRef{ID: a.LocationID}, ID: a.EnvironmentID}
}

// Attached keeps which environments the gate attached to which location, across restarts as AttachedFiles does.
type Attached interface {
	Mark(location, environment string, attachment Attachment) error
	Of(location, environment string) (Attachment, bool, error)
	Forget(location, environment string) error
	Sharing(attachment Attachment) ([]Attachment, error)
	Named(environment string) ([]Attachment, error)
	All() ([]Attachment, error)
}

// The folders of what the gate keeps of each environment: its attachment, and the release live in it.
const (
	attachedFolder = "location-attached"
	deployedFolder = "location-deployed"
)

// AttachedFiles is the Attached of the connector: each attachment in <Dir>/location-attached/<sha256 hex>, mode 0600.
type AttachedFiles struct {
	Dir string
	mu  sync.Mutex
}

// Mark keeps an attachment, replacing an earlier one of the same environment in one step. The first one of a gate opens
// Egret's access; a record of it that is gone later is never made again here, so it refuses Egret.
func (a *AttachedFiles) Mark(location, environment string, attachment Attachment) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	attachment.Location, attachment.Environment = location, environment
	raw, err := json.Marshal(attachment)
	if err == nil {
		err = a.openFirst()
	}
	if err == nil {
		err = writeKept(a.path(location, environment), raw)
	}
	if err != nil {
		return errors.New("location: the attachment could not be kept; check the connector folder can be written")
	}
	return nil
}

// openFirst writes that Egret may ask, when the gate holds no environment and no such record yet.
func (a *AttachedFiles) openFirst() error {
	held, err := filepath.Glob(filepath.Join(a.Dir, attachedFolder, "*"))
	if err != nil || len(held) > 0 {
		return err
	}
	path := filepath.Join(a.Dir, accessFolder, accessRecord)
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		return err
	}
	raw, err := json.Marshal(access{State: accessOpen})
	if err != nil {
		return err
	}
	return writeKept(path, raw)
}

// Of gives the attachment of an environment, and false when the gate never attached it.
func (a *AttachedFiles) Of(location, environment string) (Attachment, bool, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	raw, err := os.ReadFile(a.path(location, environment))
	if errors.Is(err, os.ErrNotExist) {
		return Attachment{}, false, nil
	}
	var attachment Attachment
	if err == nil {
		err = json.Unmarshal(raw, &attachment)
	}
	return attachment, err == nil, err
}

// Forget drops what the gate keeps of an environment that was removed: which release was live in it, then its
// attachment. One already dropped is fine.
func (a *AttachedFiles) Forget(location, environment string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, path := range []string{
		filepath.Join(a.Dir, deployedFolder, keyOf(location, environment)), a.path(location, environment),
	} {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return errors.New("location: the attachment could not be dropped; check the connector folder can be written")
		}
	}
	return nil
}

func (a *AttachedFiles) path(location, environment string) string {
	return filepath.Join(a.Dir, attachedFolder, keyOf(location, environment))
}

// writeKept writes a kept file in one step: a 0600 file beside it, synced, then renamed over it, so a restart reads
// the old value or the new one and never half of either. Its folder is made 0700.
func writeKept(path string, raw []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".kept-*")
	if err != nil {
		return err
	}
	_, err = tmp.Write(raw)
	if err == nil {
		err = tmp.Sync()
	}
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Rename(tmp.Name(), path)
	}
	if err != nil {
		_ = os.Remove(tmp.Name())
	}
	return err
}

// keyOf is the sha256 hex of the parts, so no name or digest is a file name or a map key as it is.
func keyOf(parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(sum[:])
}

// live is what the memo keeps of one environment of one location: the release live there now, the pinned rollback's
// target, and the digest of the upload that made it live.
type live struct {
	Release string `json:"release"`
	Upload  string `json:"upload"`
}

// memo keeps, for each environment of each location, only the release live there now. A call is a repeat only when it
// names that release, so a deploy of A, then B, then A again deploys A the third time. With a Dir each environment's
// entry is also kept in <Dir>/location-deployed/<key>, mode 0600, one file per attached environment replaced in one
// step, so a restart keeps the repeat answers and the rollback target; the memory holds at most 1024 environments,
// the oldest going first, and reads the files again.
type memo struct {
	mu    sync.Mutex
	dir   string
	order []string
	kept  map[string]live
}

func (m *memo) of(key string) (live, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if value, ok := m.kept[key]; ok && !m.dropped(key) {
		return value, true
	}
	if m.dir == "" {
		return live{}, false
	}
	raw, err := os.ReadFile(m.path(key))
	var value live
	if err != nil || json.Unmarshal(raw, &value) != nil || value.Release == "" {
		return live{}, false
	}
	m.hold(key, value)
	return value, true
}

// dropped says that the file of an environment is gone, as after AttachedFiles.Forget, so its memory does not count.
func (m *memo) dropped(key string) bool {
	if m.dir == "" {
		return false
	}
	_, err := os.Stat(m.path(key))
	return errors.Is(err, os.ErrNotExist)
}

// put keeps the release now live in an environment, in memory first: the deploy already ran. A file that cannot be
// written is an error, which the route answers state-not-writable and lists in refused_releases, so a rollback target
// a restart would lose is never lost silently.
func (m *memo) put(key string, value live) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.hold(key, value)
	if m.dir == "" {
		return nil
	}
	raw, err := json.Marshal(value)
	if err == nil {
		err = writeKept(m.path(key), raw)
	}
	if err != nil {
		return errors.New("location: the live release could not be kept; check the connector folder can be written")
	}
	return nil
}

func (m *memo) hold(key string, value live) {
	if _, ok := m.kept[key]; !ok {
		m.order = append(m.order, key)
	}
	m.kept[key] = value
	if len(m.order) > 1024 {
		delete(m.kept, m.order[0])
		m.order = m.order[1:]
	}
}

func (m *memo) path(key string) string { return filepath.Join(m.dir, deployedFolder, key) }

// RoleDriver is the Options.DriverFor of a cloud driver: each gate call assumes the customer's role (assume.Role) in
// the location's region, with the location as the session name, and build makes the driver over the reader the
// assumed credentials answer. A role not set or not assumable refuses the call with its error, which the gate answers
// location-role-missing or location-role-refused; nothing falls back to the connector's own credentials.
func RoleDriver(role assume.Role, build func(env func(string) string) (drivers.Driver, error),
) func(context.Context, Place) (drivers.Driver, error) {
	return func(ctx context.Context, place Place) (drivers.Driver, error) {
		env, err := role.Credentials(ctx, place.Region, place.Location)
		if err != nil {
			return nil, err
		}
		return build(env)
	}
}

// Gates is the release gate of the deploy route's pipeline. A connector's release gate is bound to one environment and
// the deploy route serves any environment the gate attached, so Of makes the gate of each environment the first time a
// release for it comes, and that gate is kept.
type Gates struct {
	Of   func(environment string) chain.ReleaseGate
	mu   sync.Mutex
	made map[string]chain.ReleaseGate
}

// Admit admits the release through the gate of the desired state's environment.
func (g *Gates) Admit(ctx context.Context, desired egret.DesiredState, release, approval []byte) error {
	g.mu.Lock()
	gate, ok := g.made[desired.Environment]
	if !ok {
		if g.made == nil {
			g.made = map[string]chain.ReleaseGate{}
		}
		gate = g.Of(desired.Environment)
		g.made[desired.Environment] = gate
	}
	g.mu.Unlock()
	return gate.Admit(ctx, desired, release, approval)
}
