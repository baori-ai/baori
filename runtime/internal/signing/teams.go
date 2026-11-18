package signing

import (
	"crypto/rsa"
	"encoding/json"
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
type TeamsKeys = KeyLookup

// TeamsKey is one published key and the channels it may sign for.
type TeamsKey = JWK

// TeamsToken is a Teams answer to check: its headers, the bot's app id the token must be meant for, the time and the
// keys.
type TeamsToken struct {
	Header http.Header
	AppID  string
	Now    time.Time
	Keys   TeamsKeys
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

func (c TeamsClaims) window() Window {
	return Window{Expires: c.Expires, NotBefore: c.NotBefore}
}

// VerifyTeams checks the bearer token of a Teams answer through VerifyJWT: RS256 under the published key it names,
// endorsed for Teams, from the Bot Framework, meant for this bot, and inside its time window give or take Tolerance.
// Any failure is ErrRefused.
func VerifyTeams(t TeamsToken) (TeamsClaims, error) {
	token, found := strings.CutPrefix(t.Header.Get("Authorization"), "Bearer ")
	if !found || t.AppID == "" || t.Keys == nil {
		return TeamsClaims{}, ErrRefused
	}
	payload, key, err := VerifyJWT(token, t.Keys)
	var claims TeamsClaims
	if err != nil || !slices.Contains(key.Endorsements, teamsChannel) || json.Unmarshal(payload, &claims) != nil ||
		!claims.valid(t) {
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

func (c TeamsClaims) valid(t TeamsToken) bool {
	return c.Issuer == TeamsIssuer && c.Audience == t.AppID && c.ServiceURL != "" && c.window().Within(t.Now)
}

// ParseTeamsKeys reads Microsoft's published key set as ParseKeys does.
func ParseTeamsKeys(data []byte) (map[string]TeamsKey, error) {
	return ParseKeys(data)
}

// SignTeams makes a token as the Bot Framework would, so the Teams fake plays its answers offline under a key made
// for the process.
func SignTeams(key *rsa.PrivateKey, kid string, claims TeamsClaims) (string, error) {
	return SignJWT(key, kid, claims)
}
