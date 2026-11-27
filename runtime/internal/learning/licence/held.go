package licence

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"regexp"
)

// LicenceDir is the setting naming the folder the store agents' licences are held in, one file per agent named
// <agent>.json, each a DSSE envelope as Egret issued it.
const LicenceDir = "BAORI_LICENCE_DIR"

// The settings of the Egret connector's permission snapshot. A licence never reads them: they stay only so the guard's
// tests can show that a snapshot granting module.momo no longer lets Momo run.
const (
	ConnectorState = "BAORI_CONNECTOR_STATE"
	DocumentKey    = "BAORI_EGRET_DOCUMENT_KEY"
	DefaultKid     = "egret-1"
)

// maxLicence caps the bytes read from one licence file.
const maxLicence = 64 << 10

// agentName is the shape of a store agent's name, so a name never reaches outside the folder.
var agentName = regexp.MustCompile(`^[a-z][a-z0-9-]{0,63}$`)

// Folder holds the licences in one folder. No folder holds no licence.
type Folder struct {
	Dir string
}

var _ Source = Folder{}

// Licence reads the agent's licence file. A missing file is no licence; a name that is not an agent's name, or a file
// too large to be a licence, is an error.
func (f Folder) Licence(_ context.Context, agent string) ([]byte, bool, error) {
	if f.Dir == "" {
		return nil, false, nil
	}
	if !agentName.MatchString(agent) {
		return nil, false, errors.New("the store agent name is not a name; use the name keys.json lists")
	}
	raw, err := readIn(f.Dir, agent+".json")
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, false, nil
	case err != nil:
		return nil, false, err
	case len(raw) > maxLicence:
		return nil, false, errors.New("the licence file is too large to be a licence; fetch a fresh one from Egret")
	}
	return raw, true, nil
}

// readIn reads one file inside dir and never outside it.
func readIn(dir, name string) ([]byte, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()
	return root.ReadFile(name)
}

// FolderFrom reads the licence folder from the settings.
func FolderFrom(env func(string) string) Folder {
	if env == nil {
		return Folder{}
	}
	return Folder{Dir: env(LicenceDir)}
}
