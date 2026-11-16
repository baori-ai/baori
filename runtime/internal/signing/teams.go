package signing

import (
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"slices"
	"strings"
	"time"
)

// SchemeTeams is the Bot Framework token every Teams answer carries, checked against Microsoft's published keys.
const SchemeTeams = "teams"

// TeamsIssuer is the issuer of the tokens the Bot Framework sends a bot.
const TeamsIssuer = "https://api.botframework.com"

// teamsChannel is the endorsement a key must carry to sign a token sent from Teams.
const teamsChannel = "msteams"

// TeamsKeys gives Microsoft's public key of a key id, fetched through the connection's fence and kept by the caller.
type TeamsKeys func(kid string) (TeamsKey, error)

// TeamsKey is one published key and the channels it may sign for.
type TeamsKey struct {
	Public       *rsa.PublicKey
	Endorsements []string
}

// TeamsToken is a Teams answer to check: its headers, the bot's app id the token must be meant for, the time and the
// keys.
type TeamsToken struct {
	Header http.Header
	AppID  string
	Now    time.Time
	Keys   TeamsKeys
}

type tokenHead struct {
	Alg string `json:"alg"`
	Kid string `json:"kid"`
}

// TeamsClaims are what a verified token says: the issuer, the app id it is meant for, its time window and the reply
// address of the conversation it came from.
type TeamsClaims struct {
	Issuer     string `json:"iss"`
	Audience   string `json:"aud"`
	Expires    int64  `json:"exp"`
	NotBefore  int64  `json:"nbf"`
	ServiceURL string `json:"serviceurl"`
}

// VerifyTeams checks the bearer token of a Teams answer: RS256 under the published key it names, endorsed for Teams,
// from the Bot Framework, meant for this bot, and inside its time window give or take Tolerance. Any failure is
// ErrRefused.
func VerifyTeams(t TeamsToken) (TeamsClaims, error) {
	signed, head, claims, signature, read := readToken(t)
	if !read {
		return TeamsClaims{}, ErrRefused
	}
	key, err := t.Keys(head.Kid)
	if err != nil || key.Public == nil || !slices.Contains(key.Endorsements, teamsChannel) {
		return TeamsClaims{}, ErrRefused
	}
	digest := sha256.Sum256([]byte(signed))
	if rsa.VerifyPKCS1v15(key.Public, crypto.SHA256, digest[:], signature) != nil || !claims.valid(t) {
		return TeamsClaims{}, ErrRefused
	}
	return claims, nil
}

// verifyTeams checks a Teams answer: its token for this bot, and the activity's reply address equal to the one the
// token names, so a body cannot point the reply elsewhere.
func verifyTeams(r Request) error {
	claims, err := VerifyTeams(TeamsToken{Header: r.Header, AppID: r.Secret, Now: r.Now, Keys: r.Keys})
	if err != nil {
		return err
	}
	var activity struct {
		ServiceURL string `json:"serviceUrl"`
	}
	if json.Unmarshal(r.Body, &activity) != nil || !sameAddress(activity.ServiceURL, claims.ServiceURL) {
		return ErrRefused
	}
	return nil
}

func sameAddress(left, right string) bool {
	return left != "" && strings.EqualFold(strings.TrimRight(left, "/"), strings.TrimRight(right, "/"))
}

func readToken(t TeamsToken) (string, tokenHead, TeamsClaims, []byte, bool) {
	var head tokenHead
	var claims TeamsClaims
	token, found := strings.CutPrefix(t.Header.Get("Authorization"), "Bearer ")
	parts := strings.Split(token, ".")
	if !found || len(parts) != 3 || t.AppID == "" || t.Keys == nil {
		return "", head, claims, nil, false
	}
	signature, err := base64.RawURLEncoding.DecodeString(parts[2])
	read := err == nil && decodePart(parts[0], &head) == nil && decodePart(parts[1], &claims) == nil &&
		head.Alg == "RS256"
	return parts[0] + "." + parts[1], head, claims, signature, read
}

func (c TeamsClaims) valid(t TeamsToken) bool {
	now := t.Now.Unix()
	slack := int64(Tolerance / time.Second)
	return c.Issuer == TeamsIssuer && c.Audience == t.AppID && c.ServiceURL != "" && now <= c.Expires+slack &&
		now >= c.NotBefore-slack
}

func decodePart(part string, into any) error {
	data, err := base64.RawURLEncoding.DecodeString(part)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, into)
}

type publishedKey struct {
	Kty          string   `json:"kty"`
	Kid          string   `json:"kid"`
	N            string   `json:"n"`
	E            string   `json:"e"`
	Endorsements []string `json:"endorsements"`
}

// ParseTeamsKeys reads Microsoft's published key set, each RSA key by its id; a key that cannot be read is left out.
func ParseTeamsKeys(data []byte) (map[string]TeamsKey, error) {
	var set struct {
		Keys []publishedKey `json:"keys"`
	}
	if err := json.Unmarshal(data, &set); err != nil {
		return nil, ErrRefused
	}
	keys := map[string]TeamsKey{}
	for _, one := range set.Keys {
		n, nErr := base64.RawURLEncoding.DecodeString(one.N)
		e, eErr := base64.RawURLEncoding.DecodeString(one.E)
		if one.Kty != "RSA" || nErr != nil || eErr != nil || len(e) == 0 || len(e) > 4 {
			continue
		}
		public := &rsa.PublicKey{N: new(big.Int).SetBytes(n), E: int(new(big.Int).SetBytes(e).Int64())}
		keys[one.Kid] = TeamsKey{Public: public, Endorsements: one.Endorsements}
	}
	return keys, nil
}

// SignTeams makes a token as the Bot Framework would, so the Teams fake plays its answers offline under a key made
// for the process.
func SignTeams(key *rsa.PrivateKey, kid string, claims TeamsClaims) (string, error) {
	head, _ := json.Marshal(tokenHead{Alg: "RS256", Kid: kid})
	body, _ := json.Marshal(claims)
	signed := base64.RawURLEncoding.EncodeToString(head) + "." + base64.RawURLEncoding.EncodeToString(body)
	digest := sha256.Sum256([]byte(signed))
	signature, err := rsa.SignPKCS1v15(nil, key, crypto.SHA256, digest[:])
	if err != nil {
		return "", err
	}
	return signed + "." + base64.RawURLEncoding.EncodeToString(signature), nil
}
