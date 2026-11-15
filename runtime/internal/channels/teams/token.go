package teams

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/channels"
)

// The scope of a Bot Connector token, and how long before its end a held token is fetched again.
const (
	botScope    = "https://api.botframework.com/.default"
	tokenMargin = 5 * time.Minute
)

type granted struct {
	Token   string `json:"access_token"`
	Expires int64  `json:"expires_in"`
}

// bearer gives the bot's client-credentials token, held in memory until shortly before it ends. A refused or
// unreadable token answer is permanent, by its reason only; the token and the secret never reach an error.
func (c *Client) bearer(ctx context.Context) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.now()
	if c.token != "" && now.Before(c.until) {
		return c.token, nil
	}
	form := url.Values{
		"grant_type": {"client_credentials"}, "client_id": {c.options.AppID()},
		"client_secret": {c.options.Password()}, "scope": {botScope},
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.options.TokenURL,
		strings.NewReader(form.Encode()))
	if err != nil {
		return "", &channels.SendError{Reason: "token_unbuilt", Permanent: true}
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response, err := c.http.Do(request)
	if err != nil {
		return "", &channels.SendError{Reason: "unreachable"}
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode == http.StatusTooManyRequests || response.StatusCode >= http.StatusInternalServerError {
		return "", &channels.SendError{Reason: "token_unavailable"}
	}
	var got granted
	decoded := json.NewDecoder(io.LimitReader(response.Body, answerLimit)).Decode(&got)
	if response.StatusCode != http.StatusOK || decoded != nil || got.Token == "" {
		return "", &channels.SendError{Reason: "token_refused", Permanent: true}
	}
	c.token, c.until = got.Token, now.Add(time.Duration(got.Expires)*time.Second-tokenMargin)
	return c.token, nil
}

func (c *Client) now() time.Time {
	if c.options.Now == nil {
		return time.Now()
	}
	return c.options.Now()
}
