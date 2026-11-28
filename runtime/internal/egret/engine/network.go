package engine

import (
	"context"
	"errors"
	"net/http"
	"net/url"
)

// Info is what the engine says about itself: the runtimes it has registered with their arguments, its version, the
// kernel and architecture it runs on and the machine's name.
type Info struct {
	Runtimes      map[string]Runtime `json:"Runtimes"`
	ServerVersion string             `json:"ServerVersion"`
	KernelVersion string             `json:"KernelVersion"`
	Architecture  string             `json:"Architecture"`
	Name          string             `json:"Name"`
}

// Runtime is one registered runtime: its binary and the arguments the engine passes it.
type Runtime struct {
	Path        string   `json:"path"`
	RuntimeArgs []string `json:"runtimeArgs"`
}

// Info reads the engine's own description.
func (c *Client) Info(ctx context.Context) (Info, error) {
	var info Info
	err := c.exchange(ctx, http.MethodGet, "/info", nil, &info)
	return info, err
}

// Network is a bridge network the builder makes: its name and whether it is internal, with no route out.
type Network struct {
	Name     string
	Internal bool
}

// The bridge options that keep the network's gateway address from answering for the host: with gateway mode
// isolated the host does not take part in the network's traffic. Engines before the option reads it ignore it or refuse
// it; CreateNetwork asks for it and, where the engine refuses it, makes the network without it.
//
//nolint:gochecknoglobals // a fixed pair of options, never changed
var isolation = map[string]string{
	"com.docker.network.bridge.gateway_mode_ipv4": "isolated",
	"com.docker.network.bridge.gateway_mode_ipv6": "isolated",
}

type networkBody struct {
	Name     string            `json:"Name"`
	Driver   string            `json:"Driver"`
	Internal bool              `json:"Internal"`
	Options  map[string]string `json:"Options,omitempty"`
}

// CreateNetwork creates a bridge network. An internal one asks for gateway isolation; an engine that refuses the
// option gets the same network without it, and the builder's host reach check then decides whether it is safe.
func (c *Client) CreateNetwork(ctx context.Context, network Network) error {
	body := networkBody{Name: network.Name, Driver: "bridge", Internal: network.Internal}
	if network.Internal {
		body.Options = isolation
	}
	err := c.exchange(ctx, http.MethodPost, "/networks/create", body, nil)
	var refused *APIError
	if body.Options != nil && errors.As(err, &refused) && refused.Status >= http.StatusBadRequest &&
		refused.Status != http.StatusConflict {
		body.Options = nil
		err = c.exchange(ctx, http.MethodPost, "/networks/create", body, nil)
	}
	return err
}

// Gateways gives the gateway addresses of a network, IPv4 and IPv6, as the engine's address plan names them.
func (c *Client) Gateways(ctx context.Context, name string) ([]string, error) {
	var read struct {
		IPAM struct {
			Config []struct {
				Gateway string `json:"Gateway"`
			} `json:"Config"`
		} `json:"IPAM"`
	}
	if err := c.exchange(ctx, http.MethodGet, "/networks/"+url.PathEscape(name), nil, &read); err != nil {
		return nil, err
	}
	var gateways []string
	for _, entry := range read.IPAM.Config {
		if entry.Gateway != "" {
			gateways = append(gateways, entry.Gateway)
		}
	}
	return gateways, nil
}

// Connect attaches a container to a network under an alias the other containers on it reach it by.
func (c *Client) Connect(ctx context.Context, network, container, alias string) error {
	body := map[string]any{"Container": container, "EndpointConfig": map[string]any{"Aliases": []string{alias}}}
	return c.exchange(ctx, http.MethodPost, "/networks/"+url.PathEscape(network)+"/connect", body, nil)
}

// Address gives a container's IP address on a network, or "" when it has none there. A sandbox under gVisor cannot
// use the engine's own DNS server, so the builder names the proxy to it by this address.
func (c *Client) Address(ctx context.Context, id, network string) (string, error) {
	var read struct {
		NetworkSettings struct {
			Networks map[string]struct {
				IPAddress string `json:"IPAddress"`
			} `json:"Networks"`
		} `json:"NetworkSettings"`
	}
	if err := c.exchange(ctx, http.MethodGet, "/containers/"+url.PathEscape(id)+"/json", nil, &read); err != nil {
		return "", err
	}
	return read.NetworkSettings.Networks[network].IPAddress, nil
}

// RemoveNetwork removes a network. A network that is gone is not an error.
func (c *Client) RemoveNetwork(ctx context.Context, name string) error {
	return gone(c.exchange(ctx, http.MethodDelete, "/networks/"+url.PathEscape(name), nil, nil))
}

// CreateVolume creates a named local volume.
func (c *Client) CreateVolume(ctx context.Context, name string) error {
	body := struct {
		Name   string `json:"Name"`
		Driver string `json:"Driver"`
	}{Name: name, Driver: "local"}
	return c.exchange(ctx, http.MethodPost, "/volumes/create", body, nil)
}

// RemoveVolume removes a named volume. A volume that is gone is not an error.
func (c *Client) RemoveVolume(ctx context.Context, name string) error {
	return gone(c.exchange(ctx, http.MethodDelete, "/volumes/"+url.PathEscape(name)+"?force=true", nil, nil))
}

// VolumeSize is how many bytes a named volume holds, as the engine's disk usage report says; a volume the report
// does not list holds nothing yet.
func (c *Client) VolumeSize(ctx context.Context, name string) (int64, error) {
	var usage struct {
		Volumes []struct {
			Name      string `json:"Name"`
			UsageData struct {
				Size int64 `json:"Size"`
			} `json:"UsageData"`
		} `json:"Volumes"`
	}
	if err := c.exchange(ctx, http.MethodGet, "/system/df?type=volume", nil, &usage); err != nil {
		return 0, err
	}
	for _, volume := range usage.Volumes {
		if volume.Name == name {
			return volume.UsageData.Size, nil
		}
	}
	return 0, nil
}
