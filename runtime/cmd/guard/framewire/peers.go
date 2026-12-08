package framewire

import (
	"crypto/x509"
	"fmt"
	"net/http"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/peers"
)

// The settings of calls between agents and of a test environment. Unset PolicyFeedPath serves no peers route; set,
// every other peers setting is needed.
const (
	// PolicyFeedPath is the file the connector writes the signed trust policy and the signed people documents to, on a
	// volume the guard reads read-only (HT-6). The calls between agents, the reach, the run ceiling and the real_copy
	// systems of a test environment come only from it.
	PolicyFeedPath = "BAORI_POLICY_FEED"
	// GuardCounts is the file the guard writes its counts to for the connector: counts and opaque ids, never a name.
	GuardCounts = "BAORI_GUARD_COUNTS"
	// HeldFolder is where a test environment keeps its held messages, encrypted, and its day's state.
	HeldFolder = "BAORI_HELD_DIR"
	// PeersEnvironment is this runtime's environment id.
	PeersEnvironment = "BAORI_ENVIRONMENT"
	// PeersSigner is this runtime's P-256 key every reply is signed with, in the connector key form.
	PeersSigner = "BAORI_PEERS_SIGNER"
	// PeersAgentKey is the value of the agent-* key in keys.json the calls land on the front door with.
	PeersAgentKey = "BAORI_PEERS_AGENT_KEY"
	// PeersRoots is a file of PEM certificates the guard trusts, beside the system's, for the HTTPS front doors of the
	// runtimes it calls, such as a private certificate authority. Unset trusts the system's alone.
	PeersRoots = "BAORI_PEERS_ROOTS"
)

// Peers is what both directions of a call between agents share: the one list read from the policy feed, this runtime's
// environment and signing key, and the agent key a landed call passes the front door with.
type Peers struct {
	list        *peers.List
	environment string
	signer      cryptojob.PrivateKey
	agentKey    string
	roots       *x509.CertPool
}

// NewPeers reads the settings of calls between agents. Unset PolicyFeedPath gives none and no error; set, a missing or
// broken setting is an error. The list reads the verified policy feed before it decides a call.
func NewPeers(in Inputs) (*Peers, error) {
	feed := NewPolicyFeed(in)
	if feed == nil {
		return nil, nil
	}
	environment := in.Env(PeersEnvironment)
	agentKey, encoded := in.Env(PeersAgentKey), egret.Secret(in.Env, PeersSigner)
	if environment == "" || agentKey == "" || encoded == "" {
		return nil, missing(PeersEnvironment, PeersSigner, PeersAgentKey)
	}
	signer, err := egret.ParseKey(encoded)
	if err != nil {
		return nil, fmt.Errorf("framewire: %s: %w", PeersSigner, err)
	}
	roots, err := rootsOf(in.Env(PeersRoots))
	if err != nil {
		return nil, err
	}
	list, err := peers.NewList(peers.ListConfig{Environment: environment, Feed: callsOf(feed), Logger: in.Logger})
	if err != nil {
		return nil, fmt.Errorf("framewire: the calls list: %w", err)
	}
	return &Peers{list: list, environment: environment, signer: signer, agentKey: agentKey, roots: roots}, nil
}

// callsOf gives the list the calls of the verified feed and its policy sequence, false when the feed is closed.
func callsOf(feed *PolicyFeed) func() ([]contract.TrustPolicyCallsItem, int64, bool) {
	return func() ([]contract.TrustPolicyCallsItem, int64, bool) {
		verified, ok := feed.Current()
		return verified.Policy.Calls, verified.Sequence, ok
	}
}

func peersOf(in Inputs) ([]route, error) {
	held := in.Peers
	if held == nil {
		made, err := NewPeers(in)
		if made == nil || err != nil {
			return nil, err
		}
		held = made
	}
	front := &lateFront{}
	inbound, err := peers.NewInbound(peers.Inbound{
		Environment: held.environment, Signer: held.signer, AgentKey: held.agentKey, List: held.list, Front: front,
		Clock: in.Now, Logger: in.Logger,
	})
	if err != nil {
		return nil, fmt.Errorf("framewire: the peers route: %w", err)
	}
	return []route{{peers.Pattern, func(s Server) http.Handler {
		front.Handler = s.FrontDoor()
		return inbound
	}}}, nil
}

// lateFront is the front door a call lands on, known once the server is made.
type lateFront struct {
	http.Handler
}
