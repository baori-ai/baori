package keystore

import (
	"errors"
	"fmt"

	"github.com/baori-ai/baori/runtime/internal/cryptojob/keystore/awssm"
	"github.com/baori-ai/baori/runtime/internal/cryptojob/keystore/filestore"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/call"
)

// The hosts ForHost knows. Each has one backend (chief ruling C11): AWS keeps keys in Secrets Manager; Docker and
// self-hosted servers keep them in a folder on a persistent volume; local development keeps them in the dev session
// folder. A customer's own vault is a later backend behind the same interface.
const (
	HostAWS        = "aws"
	HostDocker     = "docker"
	HostSelfHosted = "self-hosted"
	HostLocal      = "local"
)

// HostConfig is what each backend needs: the key folder for a folder host, the Secrets Manager client and the name
// prefix for AWS. An empty prefix is awssm.Prefix.
type HostConfig struct {
	Dir       string
	AWS       *call.Client
	AWSPrefix string
}

// ErrHost refuses a host with no key store backend.
var ErrHost = errors.New("the host has no key store backend")

// ForHost gives the backend of a host.
func ForHost(host string, cfg HostConfig) (Backend, error) {
	switch host {
	case HostAWS:
		prefix := cfg.AWSPrefix
		if prefix == "" {
			prefix = awssm.Prefix
		}
		b, err := awssm.New(cfg.AWS, prefix)
		if err != nil {
			return nil, err
		}
		return b, nil
	case HostDocker, HostSelfHosted, HostLocal:
		b, err := filestore.New(cfg.Dir)
		if err != nil {
			return nil, err
		}
		return b, nil
	}
	return nil, fmt.Errorf("%w: %q is not one of %s, %s, %s or %s", ErrHost, host, HostAWS, HostDocker,
		HostSelfHosted, HostLocal)
}
