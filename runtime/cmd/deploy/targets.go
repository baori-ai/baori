package main

import (
	"context"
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

// Options is what a target builds its driver from: the parsed flags and the checked trusted key.
type Options struct {
	Flags  Flags
	Key    *ecdsa.PublicKey
	Log    *slog.Logger
	Engine func(Flags) (egret.ContainerEngine, error)
}

// Rollbacker is a driver that can move the front door back to a kept release.
type Rollbacker interface {
	Rollback(ctx context.Context, environment drivers.EnvironmentRef) (drivers.Release, error)
}

// Target builds the driver of one --target.
type Target func(o Options) (drivers.Driver, error)

// errNoEngine says no container engine is wired into this build of the deploy command.
var errNoEngine = errors.New("no container engine is wired into this deploy command")

// Deps are what run reaches the targets through.
type Deps struct {
	// Engine gives the container engine the server target starts and stops containers through.
	Engine func(Flags) (egret.ContainerEngine, error)
	// Targets are the places deploy reaches, by --target.
	Targets map[string]Target
}

func noEngine(Flags) (egret.ContainerEngine, error) { return nil, errNoEngine }

// SocketKey is the environment key of the Docker Engine socket the server target reaches; empty is DefaultSocket.
const (
	SocketKey     = "BAORI_DOCKER_SOCKET"
	DefaultSocket = "/var/run/docker.sock"
)

// defaults are the shipped targets: the server, through the Docker Engine API of runtime/internal/egret/engine, and
// AWS, with the customer's own credentials.
func defaults() Deps {
	return Deps{Engine: dockerEngine(os.Getenv), Targets: map[string]Target{"server": serverTarget, "aws": awsTarget}}
}

// dockerEngine is the Docker Engine of the server target, pulling only from the image's own repository.
func dockerEngine(env func(string) string) func(Flags) (egret.ContainerEngine, error) {
	return func(f Flags) (egret.ContainerEngine, error) {
		repository, digest, err := imagesig.ParseRef(f.Image)
		if err != nil {
			return nil, err
		}
		socket := env(SocketKey)
		if socket == "" {
			socket = DefaultSocket
		}
		return dockerengine.New(socket, repository, f.Environment, digest), nil
	}
}

func awsTarget(o Options) (drivers.Driver, error) {
	return awsdriver.ForDeploy(os.Getenv, o.Key, o.Flags.Credentials)
}

func serverTarget(o Options) (drivers.Driver, error) {
	containers, err := o.Engine(o.Flags)
	if err != nil {
		return nil, err
	}
	return server.New(server.Config{
		Key: o.Key, Engine: containers, Pins: server.KeepAll{}, State: server.File(o.Flags.State),
		Project: o.Flags.Project, Dir: o.Flags.Dir, Volumes: []string{"data"}, Who: "baori deploy", Log: o.Log,
	}), nil
}
