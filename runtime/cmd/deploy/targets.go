package main

import (
	"crypto/ecdsa"
	"errors"
	"log/slog"
	"os"

	"github.com/baori-ai/baori/runtime/internal/drivers"
	awsdriver "github.com/baori-ai/baori/runtime/internal/drivers/aws/driver"
	"github.com/baori-ai/baori/runtime/internal/drivers/server"
	"github.com/baori-ai/baori/runtime/internal/egret"
	dockerengine "github.com/baori-ai/baori/runtime/internal/egret/engine"
	"github.com/baori-ai/baori/runtime/internal/imagesig"
)

// Engine gives the container engine that installs one pinned image.
type Engine func(Flags, drivers.ImageRef) (egret.ContainerEngine, error)

// Options is what a target builds its driver from: the parsed flags, the checked trusted key and the pinned image it
// installs, empty for an estimate.
type Options struct {
	Flags  Flags
	Key    *ecdsa.PublicKey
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

func noEngine(Flags, drivers.ImageRef) (egret.ContainerEngine, error) { return nil, errNoEngine }

// SocketKey is the environment key of the Docker Engine socket the server target reaches; empty is DefaultSocket.
const (
	SocketKey     = "BAORI_DOCKER_SOCKET"
	DefaultSocket = "/var/run/docker.sock"
)

// defaults are the shipped targets: the server, through the Docker Engine API of runtime/internal/egret/engine, and
// AWS, with the customer's own credentials.
func defaults() Deps {
	return Deps{
		Engine: dockerEngine(os.Getenv), Targets: map[string]Target{"server": serverTarget, "aws": awsTarget},
		Env: os.Getenv,
	}
}

// dockerEngine is the Docker Engine of the server target, pulling only the pinned image's own repository, by digest.
// An estimate names no image and starts nothing.
func dockerEngine(env func(string) string) Engine {
	return func(f Flags, image drivers.ImageRef) (egret.ContainerEngine, error) {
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

// awsTarget is the AWS driver, whose function holds the pinned runtime from attach on.
func awsTarget(o Options) (drivers.Driver, error) {
	env := o.Env
	if env == nil {
		env = os.Getenv
	}
	pinned := func(key string) string {
		if key == awsdriver.KeyBaseImage && o.Image.Repository != "" {
			return o.Image.Repository + "@" + o.Image.Digest
		}
		return env(key)
	}
	return awsdriver.ForDeploy(pinned, o.Key, o.Flags.Credentials)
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
