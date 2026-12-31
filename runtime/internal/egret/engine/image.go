package engine

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// ErrNoImage is an image build that ended without naming the image it made.
var ErrNoImage = errors.New("engine: the image build named no image")

// ErrNoDigest is an image push that ended without naming the manifest digest it pushed.
var ErrNoDigest = errors.New("engine: the image push named no manifest digest. Push again and read the engine log")

// PutArchive unpacks a tar stream into dir of a container, which may be a created container that has not started.
func (c *Client) PutArchive(ctx context.Context, id, dir string, tar io.Reader) error {
	answer, err := c.send(ctx, request{
		method: http.MethodPut, path: "/containers/" + url.PathEscape(id) + "/archive?path=" + url.QueryEscape(dir),
		body: tar, kind: "application/x-tar",
	})
	if err != nil {
		return err
	}
	return answer.Body.Close()
}

// Archive reads path of a container as a tar stream. The caller closes it.
func (c *Client) Archive(ctx context.Context, id, path string) (io.ReadCloser, error) {
	answer, err := c.send(ctx, request{
		method: http.MethodGet, path: "/containers/" + url.PathEscape(id) + "/archive?path=" + url.QueryEscape(path),
	})
	if err != nil {
		return nil, err
	}
	return answer.Body, nil
}

// ImageBuild is one image build: the tag it gets, none when empty, and the tar context holding its Dockerfile. The
// engine builds it with no network and pulls nothing.
type ImageBuild struct {
	Tag     string
	Context io.Reader
}

// BuildImage builds an image from a tar context and gives the image id the engine names.
func (c *Client) BuildImage(ctx context.Context, build ImageBuild) (string, error) {
	query := url.Values{"networkmode": {"none"}, "pull": {"0"}, "rm": {"1"}, "forcerm": {"1"}}
	if build.Tag != "" {
		query.Set("t", build.Tag)
	}
	answer, err := c.send(ctx, request{
		method: http.MethodPost, path: "/build?" + query.Encode(), body: build.Context, kind: "application/x-tar",
	})
	if err != nil {
		return "", err
	}
	defer func() { _ = answer.Body.Close() }()
	return imageOf(answer.Body)
}

// buildMessage is one line of the engine's build stream: an error, or the id of the image made.
type buildMessage struct {
	Error string `json:"error"`
	Aux   struct {
		ID string `json:"ID"`
	} `json:"aux"`
}

func imageOf(stream io.Reader) (string, error) {
	decoder := json.NewDecoder(stream)
	id := ""
	for {
		var message buildMessage
		err := decoder.Decode(&message)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return "", fmt.Errorf("engine: the image build stream does not read: %w", err)
		}
		if message.Error != "" {
			return "", fmt.Errorf("engine: the image build failed: %s", message.Error)
		}
		if message.Aux.ID != "" {
			id = message.Aux.ID
		}
	}
	if id == "" {
		return "", ErrNoImage
	}
	return id, nil
}

// TagImage gives an image one more name, repository:tag.
func (c *Client) TagImage(ctx context.Context, image, repository, tag string) error {
	query := url.Values{"repo": {repository}, "tag": {tag}}
	return c.exchange(ctx, http.MethodPost, "/images/"+url.PathEscape(image)+"/tag?"+query.Encode(), nil, nil)
}

// RemoveImage removes one name of an image, never with force: the engine deletes the image itself only once no other
// name and no container uses it, and refuses with 409 while a container does. An image that is gone is not an error.
func (c *Client) RemoveImage(ctx context.Context, ref string) error {
	return gone(c.exchange(ctx, http.MethodDelete, "/images/"+url.PathEscape(ref), nil, nil))
}

// RegistryAuth is the registry login a push sends in the X-Registry-Auth header. It lives in process memory only: it
// is never written to a docker config, an argument, a child's environment or a log, and it prints as redacted.
type RegistryAuth struct {
	Username      string `json:"username"`
	Password      string `json:"password"`
	ServerAddress string `json:"serveraddress"`
}

// String prints the server address only, so a formatted auth never shows the password.
func (a RegistryAuth) String() string {
	return "registry auth for " + a.ServerAddress + " (password redacted)"
}

// GoString keeps the password out of %#v as well.
func (a RegistryAuth) GoString() string {
	return a.String()
}

// header is the X-Registry-Auth value: the auth as JSON, base64url encoded, as the Docker Engine API reads it.
func (a RegistryAuth) header() (string, error) {
	encoded, err := json.Marshal(a) //nolint:gosec // the X-Registry-Auth header carries the login, in memory only
	if err != nil {
		return "", err
	}
	return base64.URLEncoding.EncodeToString(encoded), nil
}

// PushImage pushes ref, repository[:tag], to its registry with auth and gives the manifest digest the registry
// stored, sha256:<hex>. An error line in the push stream fails the push.
func (c *Client) PushImage(ctx context.Context, ref string, auth RegistryAuth) (string, error) {
	repository, tag := splitRef(ref)
	header, err := auth.header()
	if err != nil {
		return "", err
	}
	path := "/images/" + escapeRepository(repository) + "/push"
	if tag != "" {
		path += "?" + url.Values{"tag": {tag}}.Encode()
	}
	answer, err := c.send(ctx, request{method: http.MethodPost, path: path, auth: header})
	if err != nil {
		return "", err
	}
	defer func() { _ = answer.Body.Close() }()
	return digestOf(answer.Body)
}

// pushMessage is one line of the engine's push stream: an error, a status line, or the aux record naming the digest.
type pushMessage struct {
	Error  string `json:"error"`
	Status string `json:"status"`
	Aux    struct {
		Digest string `json:"Digest"`
	} `json:"aux"`
}

func digestOf(stream io.Reader) (string, error) {
	decoder := json.NewDecoder(stream)
	digest := ""
	for {
		var message pushMessage
		err := decoder.Decode(&message)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return "", fmt.Errorf("engine: the image push stream does not read: %w", err)
		}
		if message.Error != "" {
			return "", fmt.Errorf("engine: the image push failed: %s", message.Error)
		}
		if message.Aux.Digest != "" {
			digest = message.Aux.Digest
		} else if found := statusDigest(message.Status); found != "" {
			digest = found
		}
	}
	if !strings.HasPrefix(digest, "sha256:") {
		return "", ErrNoDigest
	}
	return digest, nil
}

// statusDigest reads the digest from a status line such as "latest: digest: sha256:<hex> size: 1234".
func statusDigest(status string) string {
	_, after, found := strings.Cut(status, "digest: ")
	if !found {
		return ""
	}
	digest, _, _ := strings.Cut(after, " ")
	return digest
}

// Layers gives the layer digests of an image, oldest first, as the engine's image inspect names them in
// RootFS.Layers.
func (c *Client) Layers(ctx context.Context, image string) ([]string, error) {
	var inspect struct {
		RootFS struct {
			Layers []string `json:"Layers"`
		} `json:"RootFS"`
	}
	if err := c.exchange(ctx, http.MethodGet, "/images/"+escapeRepository(image)+"/json", nil, &inspect); err != nil {
		return nil, err
	}
	return inspect.RootFS.Layers, nil
}

// PushedAs gives the digest a local image has in a repository it was pushed to or pulled from, empty when it was not,
// as the engine's image inspect names it in RepoDigests.
func (c *Client) PushedAs(ctx context.Context, image, repository string) (string, error) {
	var inspect struct {
		RepoDigests []string `json:"RepoDigests"`
	}
	if err := c.exchange(ctx, http.MethodGet, "/images/"+escapeRepository(image)+"/json", nil, &inspect); err != nil {
		return "", err
	}
	for _, one := range inspect.RepoDigests {
		if digest, found := strings.CutPrefix(one, repository+"@"); found {
			return digest, nil
		}
	}
	return "", nil
}

// splitRef splits repository[:tag] at the colon after the last slash, so a registry port stays in the repository.
func splitRef(ref string) (string, string) {
	slash := strings.LastIndex(ref, "/")
	colon := strings.LastIndex(ref, ":")
	if colon > slash {
		return ref[:colon], ref[colon+1:]
	}
	return ref, ""
}

// escapeRepository escapes each path segment of a repository name and keeps its slashes, as the engine routes a
// name such as registry.example.com/team/agent.
func escapeRepository(repository string) string {
	parts := strings.Split(repository, "/")
	for i, part := range parts {
		parts[i] = url.PathEscape(part)
	}
	return strings.Join(parts, "/")
}
