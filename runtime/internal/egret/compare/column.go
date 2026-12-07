package compare

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"

	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/egret/apply"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
)

// production is the environment whose live release is the production column.
const production = "production"

// keptFolder is the folder under the road's Dir that holds the desired uploads that ran, one file per release digest
// (apply.Pipeline.keep). The comparison reads that one store and keeps none of its own.
const keptFolder = "road-releases"

// scanLimit is the most kept files the reader opens: the road keeps ten, so this is never reached by a good store.
const scanLimit = 64

// digestFile is a kept file's name: the hex of the release digest and .json.
var digestFile = regexp.MustCompile(`^[0-9a-f]{64}\.json$`)

// Release is one release the road verified and kept for an environment: its digest, its sequence and the exact
// payload bytes.
type Release struct {
	Environment string
	Digest      string
	Sequence    int64
	Payload     []byte
}

// Releases is where the comparison reads releases. List gives the releases kept live for an environment, the one
// serving now first and then the older ones, newest first. It is read-only.
type Releases interface {
	List(ctx context.Context, environment string) ([]Release, error)
}

// DirReleases reads the releases the road kept under Dir, the folder the apply pipeline works in. Nothing is trusted
// that does not still match its digest: a kept file whose bundle or release no longer hashes to the digest the signed
// desired state names is skipped. Serving, when set, gives the digest serving an environment now, so a release the
// server rolled back to is first; with none the newest sequence is first.
type DirReleases struct {
	Dir     string
	Serving func(environment string) string
}

// keptFile is the part of a kept file this reader needs, as apply writes it.
type keptFile struct {
	Envelope      []byte `json:"envelope"`
	ReleaseBundle []byte `json:"release_bundle"`
}

// List reads the releases kept for the environment.
func (d DirReleases) List(_ context.Context, environment string) ([]Release, error) {
	entries, err := os.ReadDir(filepath.Join(d.Dir, keptFolder))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []Release
	for _, entry := range entries[:min(len(entries), scanLimit)] {
		if !digestFile.MatchString(entry.Name()) {
			continue
		}
		if one, ok := d.read(entry.Name(), environment); ok {
			out = append(out, one)
		}
	}
	slices.SortFunc(out, func(a, b Release) int { return int(b.Sequence - a.Sequence) })
	return d.servingFirst(out, environment), nil
}

// servingFirst puts the release serving the environment first, when the server says which one it is.
func (d DirReleases) servingFirst(releases []Release, environment string) []Release {
	if d.Serving == nil {
		return releases
	}
	serving := d.Serving(environment)
	i := slices.IndexFunc(releases, func(r Release) bool { return serving != "" && r.Digest == serving })
	if i <= 0 {
		return releases
	}
	return slices.Concat(releases[i:i+1], releases[:i], releases[i+1:])
}

// read opens one kept file and gives its release when it is for the environment and still matches its digests.
func (d DirReleases) read(name, environment string) (Release, bool) {
	raw, err := os.ReadFile(filepath.Join(d.Dir, keptFolder, name)) //nolint:gosec // a checked name in the road's folder
	if err != nil {
		return Release{}, false
	}
	var file keptFile
	var desired egret.DesiredState
	if json.Unmarshal(raw, &file) != nil || json.Unmarshal(apply.PayloadOf(string(file.Envelope)), &desired) != nil ||
		desired.Environment != environment || chain.DigestOf(file.ReleaseBundle) != desired.SigstoreBundleRef.Digest {
		return Release{}, false
	}
	envelope, err := dsse.EnvelopeOfBundle(file.ReleaseBundle)
	if err != nil {
		return Release{}, false
	}
	payload, ok := dsse.StrictBase64(envelope.Payload)
	if !ok || chain.DigestOf(payload) != desired.ReleaseDigest {
		return Release{}, false
	}
	return Release{
		Environment: environment, Digest: desired.ReleaseDigest, Sequence: desired.Sequence, Payload: payload,
	}, true
}

// Column heads one side of the comparison: its title and the release it shows.
type Column struct {
	Title    string `json:"title"`
	Release  string `json:"release"`
	Sequence int64  `json:"sequence"`
}

// columnOf is a release's column under a title.
func columnOf(title string, release Release) Column {
	return Column{
		Title: title + " (release " + strconv.FormatInt(release.Sequence, 10) + ")", Release: release.Digest,
		Sequence: release.Sequence,
	}
}
