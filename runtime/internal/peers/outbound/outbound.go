// Package outbound makes the calls between agents a run asks for: a tool of an agent connection, called by the guard
// through connector.Live, never by the worker. The call is checked against the who-may-call-whom calls of the verified
// policy feed before it leaves, signed with this runtime's key, sent over HTTPS through the connection's own fenced
// network with the step's operation id as its idempotency key, and its signed reply is checked under the callee's key
// from the same calls.
package outbound

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/connector"
	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/peers"
)

// Driver is the driver of a connection to an agent in another runtime.
const Driver = connector.DriverAgent

// The settings an agent connection's compiled form holds.
const (
	settingURL         = "url"
	settingEnvironment = "environment"
)

// ErrOff marks a call made on a guard that is not set up for calls between agents.
var ErrOff = errors.New("this runtime is not set up for calls between agents. Set BAORI_POLICY_FEED, " +
	"BAORI_ENVIRONMENT and BAORI_PEERS_SIGNER, " +
	"list the call with its caller_key in the trust policy, then start the guard again")

// Network gives the fenced network that reaches one declared server of a connection, and nothing else.
type Network func(connection string, server connections.Server) http.RoundTripper

// Seam is the connector seam of agent connections. With no List or Key it refuses every call with ErrOff, so an agent
// tool is never sent unsigned through another executor.
type Seam struct {
	Table       *connections.Table
	List        *peers.List
	Environment string
	Key         cryptojob.PrivateKey
	Network     Network
	Clock       func() time.Time
	Nonce       func() string
}

// Handles says whether a tool belongs to an agent connection.
func (s *Seam) Handles(tool connections.Tool) bool {
	return s.Table != nil && s.Table.Driver(tool.Connection) == Driver
}

// Expresses says whether this guard can make the call, or gives its refusal.
func (s *Seam) Expresses(tool connections.Tool) error {
	if s.List == nil || s.Key == nil || s.Network == nil {
		return fmt.Errorf("connection %s: %w", tool.Connection, ErrOff)
	}
	return nil
}

// Run makes one call between agents. A refusal before the call leaves is a stated failure, and so is the callee's
// signed refusal; a call that left with no verified answer, or a callee error, leaves it unknown whether the callee
// started a run, so a write parks and a retry sends the same idempotency key.
func (s *Seam) Run(ctx context.Context, tool connections.Tool, input any) (any, error) {
	if err := s.Expresses(tool); err != nil {
		return nil, stated(err)
	}
	peer, address, err := s.peerOf(tool.Connection)
	if err != nil {
		return nil, stated(err)
	}
	entry := strings.TrimPrefix(tool.Path, peers.Prefix)
	if err := s.List.MayCall(peer.Environment, entry); err != nil {
		return nil, stated(fmt.Errorf("connection %s: entry %s of %s: %w", tool.Connection, entry, peer.Environment,
			err))
	}
	if input == nil {
		input = map[string]any{}
	}
	body, err := json.Marshal(input)
	if err != nil {
		return nil, stated(fmt.Errorf("connection %s: the input cannot be sent: %w", tool.Connection, err))
	}
	reply, err := s.caller(tool.Connection, address).Call(ctx, peer, entry, body, connector.OperationOf(ctx))
	if err != nil {
		return nil, sorted(tool.Connection, err)
	}
	return answer(tool.Connection, reply)
}

func (s *Seam) peerOf(name string) (peers.Peer, *url.URL, error) {
	settings := s.Table.Connections[name].Settings
	raw, _ := settings[settingURL].(string)
	environment, _ := settings[settingEnvironment].(string)
	address, err := url.Parse(raw)
	if err != nil || address.Scheme != "https" || address.Host == "" || environment == "" {
		return peers.Peer{}, nil, fmt.Errorf("connection %s needs an https url and the callee's environment. Run "+
			"baori build again", name)
	}
	return peers.Peer{Environment: environment, Address: strings.TrimRight(raw, "/")}, address, nil
}

func (s *Seam) caller(name string, address *url.URL) *peers.Caller {
	transport := s.Network(name, connections.ServerOf(address, false))
	clock, nonce := s.Clock, s.Nonce
	if clock == nil {
		clock = time.Now
	}
	if nonce == nil {
		nonce = randomNonce
	}
	return &peers.Caller{
		Environment: s.Environment, Key: s.Key, Clock: clock, Nonce: nonce, PeerKey: s.List.KeyOf,
		Client: &http.Client{Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}},
	}
}

func randomNonce() string {
	raw := make([]byte, 16)
	_, _ = rand.Read(raw)
	return hex.EncodeToString(raw)
}

func stated(err error) error {
	return &connector.Failure{Message: err.Error()}
}

// sorted tells a call refused before it left from one that may have reached the callee.
func sorted(name string, err error) error {
	for _, before := range []error{peers.ErrNotHTTPS, peers.ErrNoKey, peers.ErrNoPeer} {
		if errors.Is(err, before) {
			return stated(fmt.Errorf("connection %s: %w", name, err))
		}
	}
	return fmt.Errorf("connection %s: the call between agents has no verified answer: %w", name, err)
}

// answer reads a verified reply: a run that finished or was accepted gives its body, the callee's own refusal is a
// stated failure in its words, and a callee error leaves the outcome unknown.
func answer(name string, reply peers.Reply) (any, error) {
	switch {
	case reply.Status == http.StatusOK || reply.Accepted():
		return outputOf(reply), nil
	case reply.Status >= http.StatusInternalServerError:
		return nil, fmt.Errorf("connection %s: the callee answered %d", name, reply.Status)
	}
	return nil, &connector.Failure{Untrusted: true, Message: fmt.Sprintf(
		"connection %s: the callee refused the call with %d, in its own words, which are not trusted: %s", name,
		reply.Status, reply.Body)}
}

func outputOf(reply peers.Reply) map[string]any {
	output := map[string]any{}
	if json.Unmarshal(reply.Body, &output) != nil {
		output = map[string]any{"text": string(reply.Body)}
	}
	if reply.Accepted() {
		output["accepted"] = true
	}
	return output
}
