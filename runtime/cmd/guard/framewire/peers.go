package framewire

import (
	"cmp"
	"crypto"
	"crypto/ecdsa"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"

	"github.com/baori-ai/baori/runtime/internal/egret"
	"github.com/baori-ai/baori/runtime/internal/peers"
	"github.com/baori-ai/baori/runtime/internal/signing"
)

// The settings of calls between agents. Unset PeersList serves no peers route; set, every other one is needed.
const (
	// PeersList is the file the last verified who-may-call-whom list is kept in.
	PeersList = "BAORI_PEERS_LIST"
	// PeersDocumentKey is Egret's document public key the list is checked against, pinned as base64 of its DER form,
	// the same form as BAORI_EGRET_DOCUMENT_KEY, under the key id PeersDocumentKid. Pinned, the list verifies with no
	// fetch, so a restart with Egret down still serves the last verified list.
	PeersDocumentKey = "BAORI_PEERS_DOCUMENT_KEY"
	PeersDocumentKid = "BAORI_PEERS_DOCUMENT_KID"
	// PeersJWKS is Egret's published document key set, read only when no key is pinned, through the guard's fence.
	PeersJWKS = "BAORI_PEERS_JWKS"
	// PeersIssuer is the issuer the list names.
	PeersIssuer = "BAORI_PEERS_ISSUER"
	// PeersEnvironment is this runtime's environment id.
	PeersEnvironment = "BAORI_ENVIRONMENT"
	// PeersSigner is this runtime's P-256 key every reply is signed with, in the connector key form.
	PeersSigner = "BAORI_PEERS_SIGNER"
	// PeersAgentKey is the value of the agent-* key in keys.json the calls land on the front door with.
	PeersAgentKey = "BAORI_PEERS_AGENT_KEY"
	// PeersFeed is the file the connector hands each list it verified from Egret's synced documents to, on a volume
	// both share. Unset serves the list kept in PeersList alone.
	PeersFeed = "BAORI_PEERS_FEED"
	// PeersRoots is a file of PEM certificates the guard trusts, beside the system's, for the HTTPS front doors of the
	// runtimes it calls, such as a private certificate authority. Unset trusts the system's alone.
	PeersRoots = "BAORI_PEERS_ROOTS"
)

// Peers is what both directions of a call between agents share: the one verified list, this runtime's environment and
// signing key, and the agent key a landed call passes the front door with.
type Peers struct {
	list        *peers.List
	environment string
	signer      *ecdsa.PrivateKey
	agentKey    string
	roots       *x509.CertPool
}

// NewPeers reads the settings of calls between agents. Unset PeersList gives none and no error; set, a missing or
// broken setting is an error.
func NewPeers(in Inputs) (*Peers, error) {
	path := in.Env(PeersList)
	if path == "" {
		return nil, nil
	}
	issuer, environment := in.Env(PeersIssuer), in.Env(PeersEnvironment)
	agentKey, encoded := in.Env(PeersAgentKey), egret.Secret(in.Env, PeersSigner)
	if issuer == "" || environment == "" || agentKey == "" || encoded == "" {
		return nil, missing(PeersIssuer, PeersEnvironment, PeersSigner, PeersAgentKey)
	}
	signer, err := egret.ParseKey(encoded)
	if err != nil {
		return nil, fmt.Errorf("framewire: %s: %w", PeersSigner, err)
	}
	roots, err := rootsOf(in.Env(PeersRoots))
	if err != nil {
		return nil, err
	}
	documentKeys, err := listKeysOf(in)
	if err != nil {
		return nil, err
	}
	list, err := peers.NewList(peers.ListConfig{
		Keys: documentKeys, Issuer: issuer, Environment: environment, Store: peers.NewFileStore(path),
		Clock: in.Now, Logger: in.Logger,
	})
	if err != nil {
		return nil, fmt.Errorf("framewire: the calls list: %w", err)
	}
	return &Peers{list: list, environment: environment, signer: signer, agentKey: agentKey, roots: roots}, nil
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
	fed := feedOf(in, held.list, inbound)
	return []route{{peers.Pattern, func(s Server) http.Handler {
		front.Handler = s.FrontDoor()
		return fed
	}}}, nil
}

// lateFront is the front door a call lands on, known once the server is made.
type lateFront struct {
	http.Handler
}

// defaultDocumentKid is the key id Egret's document key is pinned under when PeersDocumentKid is not set, as on the
// connector.
const defaultDocumentKid = "egret-1"

// listKeysOf gives the keys the calls list is checked against: the pinned document key when one is set, otherwise
// Egret's published key set fetched through the guard's fence, never the open network.
func listKeysOf(in Inputs) (signing.KeyLookup, error) {
	if encoded := egret.Secret(in.Env, PeersDocumentKey); encoded != "" {
		der, err := base64.StdEncoding.DecodeString(encoded)
		if err != nil {
			return nil, fmt.Errorf("framewire: %s is not base64: %w", PeersDocumentKey, err)
		}
		public, err := egret.ParsePublicKey(der)
		if err != nil {
			return nil, fmt.Errorf("framewire: %s: %w", PeersDocumentKey, err)
		}
		return pinnedKey(cmp.Or(in.Env(PeersDocumentKid), defaultDocumentKid), public), nil
	}
	jwks := in.Env(PeersJWKS)
	if jwks == "" {
		return nil, missing(PeersDocumentKey + " or " + PeersJWKS)
	}
	if in.Fence == nil {
		return nil, errors.New("framewire: Egret's key set is fetched only through the guard's fence, and none is set")
	}
	return signing.NewKeySet(in.Fence("peers-list", jwks), jwks, in.Now).Key, nil
}

// pinnedKey answers the one pinned key under its key id and refuses every other id.
func pinnedKey(kid string, public crypto.PublicKey) signing.KeyLookup {
	return func(asked string) (signing.JWK, error) {
		if asked != kid {
			return signing.JWK{}, signing.ErrNoKey
		}
		return signing.JWK{Public: public}, nil
	}
}
