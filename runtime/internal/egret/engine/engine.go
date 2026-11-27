// Package engine is the connector's real egret.ContainerEngine (Egret build-brief section 36): it starts, stops and
// replaces the Baori containers through the Docker Engine API on the unix socket with the standard library alone. Every
// container is made from one fixed template set here, from a fixed repository pinned by the digest Egret named, and is
// labelled baori.environment, baori.release and baori.digest, which the server driver reads for its inventory and to
// keep pinned versions. No free image, no free path, no command and no shell ever reach the engine.
package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"time"

	"github.com/baori-ai/baori/runtime/internal/egret"
)

// The labels every container carries.
const (
	LabelEnvironment = "baori.environment"
	LabelRelease     = "baori.release"
	LabelDigest      = "baori.digest"
)

// DefaultSocket is where the Docker Engine API listens on a server.
const DefaultSocket = "/var/run/docker.sock"

// apiPrefix pins the Engine API version every call names.
const apiPrefix = "http://docker/v1.43"

// ErrRefused marks a spec the template will not take: a name or project that is not a plain code, or an image that is
// not a sha256 digest.
var ErrRefused = errors.New("engine: the container spec is not one the fixed template takes")

var (
	plainName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)
	digest    = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
)

// Docker reaches the Docker Engine API over a unix socket with the fixed repository and the environment and release
// every container is labelled with.
type Docker struct {
	repository  string
	environment string
	release     string
	client      *http.Client
}

// New returns an engine over the unix socket at socket, pulling only from repository.
func New(socket, repository, environment, release string) *Docker {
	dial := func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", socket)
	}
	client := &http.Client{Transport: &http.Transport{DialContext: dial}, Timeout: 5 * time.Minute}
	return &Docker{repository: repository, environment: environment, release: release, client: client}
}

// template is the whole body a container is created from: the pinned image, the three labels, a non-root user, a
// read-only root with a tmpfs scratch, every capability dropped and no new privileges, and with StartWith only, the
// runtime's checked BAORI_ settings. Nothing else is ever sent.
type template struct {
	Image      string            `json:"Image"`
	Env        []string          `json:"Env,omitempty"`
	Labels     map[string]string `json:"Labels"`
	User       string            `json:"User"`
	HostConfig hostConfig        `json:"HostConfig"`
}

type hostConfig struct {
	ReadonlyRootfs bool              `json:"ReadonlyRootfs"`
	Tmpfs          map[string]string `json:"Tmpfs"`
	CapDrop        []string          `json:"CapDrop"`
	SecurityOpt    []string          `json:"SecurityOpt"`
	RestartPolicy  map[string]string `json:"RestartPolicy"`
}

// Start pulls the pinned image, removes any container of the same name so a start is also a replace, then creates the
// container from the fixed template and starts it.
func (d *Docker) Start(spec egret.ContainerSpec) error {
	return d.start(spec, nil)
}

func (d *Docker) start(spec egret.ContainerSpec, env []string) error {
	name, err := nameOf(spec)
	if err != nil {
		return err
	}
	if !digest.MatchString(spec.Image) {
		return ErrRefused
	}
	image := d.repository + "@" + spec.Image
	if err := d.call(http.MethodPost, "/images/create?fromImage="+url.QueryEscape(image), nil); err != nil {
		return err
	}
	if err := d.remove(name); err != nil {
		return err
	}
	body := template{
		Image:  image,
		Env:    env,
		Labels: map[string]string{LabelEnvironment: d.environment, LabelRelease: d.release, LabelDigest: spec.Image},
		User:   "2000",
		HostConfig: hostConfig{
			ReadonlyRootfs: true, Tmpfs: map[string]string{"/tmp": ""}, CapDrop: []string{"ALL"},
			SecurityOpt: []string{"no-new-privileges"}, RestartPolicy: map[string]string{"Name": "unless-stopped"},
		},
	}
	if err := d.call(http.MethodPost, "/containers/create?name="+url.QueryEscape(name), body); err != nil {
		return err
	}
	return d.call(http.MethodPost, "/containers/"+name+"/start", nil)
}

// Stop stops the named container and removes it. A container that is not there is already stopped.
func (d *Docker) Stop(spec egret.ContainerSpec) error {
	name, err := nameOf(spec)
	if err != nil {
		return err
	}
	if err := d.call(http.MethodPost, "/containers/"+name+"/stop", nil); err != nil && !errors.Is(err, errMissing) {
		return err
	}
	return d.remove(name)
}

func (d *Docker) remove(name string) error {
	err := d.call(http.MethodDelete, "/containers/"+name+"?force=true", nil)
	if errors.Is(err, errMissing) {
		return nil
	}
	return err
}

func nameOf(spec egret.ContainerSpec) (string, error) {
	if !plainName.MatchString(spec.Project) || !plainName.MatchString(spec.Name) {
		return "", ErrRefused
	}
	return spec.Project + "-" + spec.Name, nil
}

// errMissing is a 404 or 304 from the engine: the container is not there or already stopped.
var errMissing = errors.New("engine: not there")

func (d *Docker) call(method, path string, body any) error {
	var reader io.Reader = http.NoBody
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(encoded)
	}
	request, err := http.NewRequestWithContext(context.Background(), method, apiPrefix+path, reader)
	if err != nil {
		return err
	}
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	answer, err := d.client.Do(request)
	if err != nil {
		return fmt.Errorf("engine: %s did not reach the Docker socket: %w", method, err)
	}
	defer func() { _ = answer.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(answer.Body, 1<<20))
	switch {
	case answer.StatusCode == http.StatusNotFound || answer.StatusCode == http.StatusNotModified:
		return errMissing
	case answer.StatusCode >= 300:
		return fmt.Errorf("engine: the Docker Engine API answered %d", answer.StatusCode)
	default:
		return nil
	}
}
