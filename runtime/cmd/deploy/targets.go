package main

import (
	"errors"
	"log/slog"
	"os"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/drivers"
	awsdriver "github.com/baori-ai/baori/runtime/internal/drivers/aws/driver"
	"github.com/baori-ai/baori/runtime/internal/drivers/server"
	dockerengine "github.com/baori-ai/baori/runtime/internal/egret/engine"
	"github.com/baori-ai/baori/runtime/internal/imagesig"
)

// Engine gives the container engine that installs one pinned image, with the runtime's settings.
type Engine func(Flags, drivers.ImageRef) (server.Engine, error)

// Options is what a target builds its driver from: the parsed flags, Baori's release key and the pinned image it
// installs, empty for an estimate.
type Options struct {
	Flags  Flags
	Key    cryptojob.PublicKey
	Log    *slog.Logger
	Engine Engine
	Env    func(string) string
	Image  drivers.ImageRef
}

// Target builds the driver of one --target.
type Target func(o Options) (drivers.Driver, error)

// errNoEngine says no container engine is wired into this build of the deploy command.
var errNoEngine = errors.New("no container engine is wired into this deploy command")

// Deps are what run reaches the targets through.
type Deps struct {
	// Engine gives the container engine the server target starts and stops containers through.
	Engine Engine
	// Targets are the places deploy reaches, by --target.
	Targets map[string]Target
	// Env reads the process settings: the test-only pin file and the AWS base image.
	Env func(string) string
}

func noEngine(Flags, drivers.ImageRef) (server.Engine, error) { return nil, errNoEngine }

// SocketKey is the environment key of the Docker Engine socket the server target reaches; empty is DefaultSocket.
const (
	SocketKey     = "BAORI_DOCKER_SOCKET"
	DefaultSocket = "/var/run/docker.sock"
)

// defaults are the shipped targets: the server, through the Docker Engine API of runtime/internal/egret/engine, and
// AWS, Azure, Google Cloud and DigitalOcean, each with the customer's own credentials.
func defaults() Deps {
	return Deps{
		Engine: dockerEngine(os.Getenv), Env: os.Getenv,
		Targets: map[string]Target{
			"server": serverTarget, awsdriver.Target: awsTarget, TargetAzure: azureTarget, TargetGCP: gcpTarget,
			TargetDigitalOcean: digitalOceanTarget,
		},
	}
}

// dockerEngine is the Docker Engine of the server target, pulling only the pinned image's own repository, by digest.
// An estimate names no image and starts nothing.
func dockerEngine(env func(string) string) Engine {
	return func(f Flags, image drivers.ImageRef) (server.Engine, error) {
		if image.Repository != "" {
			if _, _, err := imagesig.ParseRef(image.Repository + "@" + image.Digest); err != nil {
				return nil, err
			}
		}
		socket := env(SocketKey)
		if socket == "" {
			socket = DefaultSocket
		}
		return dockerengine.New(socket, image.Repository, f.Environment, image.Digest), nil
	}
}

// awsTarget is the AWS driver. The function holds the image being installed from attach on: with --image that is
// the project's agent image, so CreateFunction already holds the project's files and nobody copies the runtime by
// hand. Its key is the one that image is checked with: the customer's --image-key for an agent image, Baori's release
// key for the runtime and the connector.
func awsTarget(o Options) (drivers.Driver, error) {
	return awsdriver.ForDeploy(baseImageOf(o), o.Key, o.Flags.Credentials)
}

// envOf is the process settings a target reads, the process environment when none is given.
func envOf(o Options) func(string) string {
	if o.Env == nil {
		return os.Getenv
	}
	return o.Env
}

// baseImageOf is the settings the AWS driver reads, with the base image set to the image being installed, by digest.
func baseImageOf(o Options) func(string) string {
	env := envOf(o)
	return func(key string) string {
		if key == awsdriver.KeyBaseImage {
			return baseOf(o, key)
		}
		return env(key)
	}
}

// localEngine is the Docker Engine on this machine that --push reads the agent image from and pushes it through.
func localEngine(env func(string) string) *dockerengine.Client {
	socket := env(SocketKey)
	if socket == "" {
		socket = DefaultSocket
	}
	return dockerengine.Dial(socket)
}

func serverTarget(o Options) (drivers.Driver, error) {
	containers, err := o.Engine(o.Flags, o.Image)
	if err != nil {
		return nil, err
	}
	return server.New(server.Config{
		Key: o.Key, Engine: containers, Pins: server.KeepAll{}, State: server.File(o.Flags.State),
		Project: o.Flags.Project, Dir: o.Flags.Dir, Volumes: []string{"data"}, Who: "baori deploy", Log: o.Log,
	}), nil
}
