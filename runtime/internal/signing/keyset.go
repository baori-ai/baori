package signing

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"math/big"
	"net/http"
	"sync"
	"time"
)

// The bounds of a key set: how much of it is read, how long a fetch may take, how long it is kept, and how soon an
// unknown key id may fetch it again.
const (
	keysLimit   = 1 << 20
	keysTimeout = 10 * time.Second
	keysKept    = 24 * time.Hour
	keysAgain   = time.Minute
)

// ErrNoKey marks a key id the published set does not hold.
var ErrNoKey = errors.New("the published key set holds no such key")

// KeySet is one issuer's published keys, fetched only from its one configured address through the fence the caller
// gives and kept a day; an unknown key id or a failed fetch tries the set again at most once a minute, so a forged id
// cannot flood the issuer.
type KeySet struct {
	http    *http.Client
	address string
	now     func() time.Time
	mu      sync.Mutex
	keys    map[string]JWK
	fetched time.Time
	tried   time.Time
}

// NewKeySet returns a key set read from the address through the transport.
func NewKeySet(transport http.RoundTripper, address string, now func() time.Time) *KeySet {
	return &KeySet{http: &http.Client{Transport: transport, Timeout: keysTimeout}, address: address, now: now}
}

// Key gives the published key of a key id.
func (k *KeySet) Key(kid string) (JWK, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	now := k.now()
	key, held := k.keys[kid]
	if held && now.Sub(k.fetched) < keysKept {
		return key, nil
	}
	if !k.tried.IsZero() && now.Sub(k.tried) < keysAgain {
		return JWK{}, ErrNoKey
	}
	k.tried = now
	if err := k.fetch(); err != nil {
		return JWK{}, err
	}
	if key, held = k.keys[kid]; !held {
		return JWK{}, ErrNoKey
	}
	return key, nil
}

func (k *KeySet) fetch() error {
	ctx, cancel := context.WithTimeout(context.Background(), keysTimeout)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, k.address, http.NoBody)
	if err != nil {
		return err
	}
	response, err := k.http.Do(request)
	if err != nil {
		return err
	}
	defer func() { _ = response.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(response.Body, keysLimit))
	if err != nil || response.StatusCode != http.StatusOK {
		return ErrRefused
	}
	keys, err := ParseKeys(data)
	if err != nil {
		return err
	}
	k.keys, k.fetched = keys, k.now()
	return nil
}

type publishedKey struct {
	Kty          string   `json:"kty"`
	Kid          string   `json:"kid"`
	N            string   `json:"n"`
	E            string   `json:"e"`
	Crv          string   `json:"crv"`
	X            string   `json:"x"`
	Y            string   `json:"y"`
	Endorsements []string `json:"endorsements"`
}

// ParseKeys reads a published key set, each RSA or P-256 key by its id; a key that cannot be read is left out.
func ParseKeys(data []byte) (map[string]JWK, error) {
	var set struct {
		Keys []publishedKey `json:"keys"`
	}
	if err := json.Unmarshal(data, &set); err != nil {
		return nil, ErrRefused
	}
	keys := map[string]JWK{}
	for _, one := range set.Keys {
		if public := one.public(); public != nil {
			keys[one.Kid] = JWK{Public: public, Endorsements: one.Endorsements}
		}
	}
	return keys, nil
}

func (p publishedKey) public() any {
	first, firstErr := base64.RawURLEncoding.DecodeString(p.N + p.X)
	second, secondErr := base64.RawURLEncoding.DecodeString(p.E + p.Y)
	if firstErr != nil || secondErr != nil || len(first) == 0 || len(second) == 0 {
		return nil
	}
	if p.Kty == "RSA" && p.X == "" && len(second) <= 4 {
		return &rsa.PublicKey{N: new(big.Int).SetBytes(first), E: int(new(big.Int).SetBytes(second).Int64())}
	}
	return p.curvePoint(first, second)
}

func (p publishedKey) curvePoint(x, y []byte) any {
	if p.Kty != "EC" || p.Crv != "P-256" || p.N != "" || len(x) != 32 || len(y) != 32 {
		return nil
	}
	key, err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), append([]byte{4}, append(x, y...)...))
	if err != nil {
		return nil
	}
	return key
}
