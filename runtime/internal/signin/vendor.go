package signin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// defaultTimeout bounds a token or revoke request of a connection that declares no live timeout.
const defaultTimeout = 30 * time.Second

// defaultExpiry is the access token lifetime assumed when neither the answer nor the declaration gives one.
const defaultExpiry = time.Hour

// errUnreachable marks a token or revoke address that did not answer, answered slowly or answered 5xx.
var errUnreachable = errors.New("the vendor could not be reached")

// refusal is a vendor's refusal, reduced to its error code, so no code, token or secret it echoes goes further.
type refusal struct {
	code string
}

func (r *refusal) Error() string {
	return "the vendor refused it (" + r.code + ")"
}

var errorCode = regexp.MustCompile(`^[a-z_]{1,40}$`)

func refusedWith(body []byte) *refusal {
	var answer struct {
		Error string `json:"error"`
	}
	if json.Unmarshal(body, &answer) != nil || !errorCode.MatchString(answer.Error) {
		return &refusal{code: "unknown"}
	}
	return &refusal{code: answer.Error}
}

type tokenAnswer struct {
	AccessToken  string  `json:"access_token"`
	RefreshToken string  `json:"refresh_token"`
	ExpiresIn    int     `json:"expires_in"`
	Scope        *string `json:"scope"`
}

func (s *Service) timeout(connection string) time.Duration {
	if limit := s.cfg.Table.Policy(connection).Timeout; limit > 0 {
		return limit
	}
	return defaultTimeout
}

// post sends one form to a vendor address through the connection's fenced network, once, with no retry.
func (s *Service) post(ctx context.Context, connection, address string, form url.Values) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, s.timeout(connection))
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, address, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, fmt.Errorf("%w: the address cannot be used", errUnreachable)
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.Header.Set("Accept", "application/json")
	response, err := s.cfg.Network(connection).RoundTrip(request)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errUnreachable, unwrapFence(err))
	}
	defer func() { _ = response.Body.Close() }()
	body, _ := io.ReadAll(io.LimitReader(response.Body, 1<<16))
	switch {
	case response.StatusCode >= http.StatusInternalServerError:
		return nil, fmt.Errorf("%w: it answered %d", errUnreachable, response.StatusCode)
	case response.StatusCode != http.StatusOK:
		return nil, refusedWith(body)
	}
	return body, nil
}

// unwrapFence keeps a fence refusal's sentence, which names no secret, and drops any other transport text.
func unwrapFence(err error) error {
	if errors.Is(err, context.DeadlineExceeded) {
		return context.DeadlineExceeded
	}
	return errors.New(strings.SplitN(err.Error(), ": ", 2)[0])
}

func (s *Service) tokens(ctx context.Context, connection string, form url.Values) (tokenAnswer, error) {
	if s.cfg.Fakes {
		return tokenAnswer{}, nil
	}
	declared, _ := s.signIn(connection)
	if declared.TokenScope {
		form.Set("scope", strings.Join(declared.Scopes, " "))
	}
	form.Set("client_id", s.clientID(connection))
	form.Set("client_secret", s.clientSecret(connection))
	body, err := s.post(ctx, connection, declared.Token, form)
	if err != nil {
		return tokenAnswer{}, err
	}
	var answer tokenAnswer
	if json.Unmarshal(body, &answer) != nil || answer.AccessToken == "" {
		return tokenAnswer{}, &refusal{code: "no_token"}
	}
	if answer.Scope != nil {
		granted := grantedOf(declared, *answer.Scope)
		answer.Scope = &granted
	}
	return answer, nil
}

func (s *Service) expiry(connection string, answer tokenAnswer) time.Time {
	declared, _ := s.signIn(connection)
	lifetime := defaultExpiry
	switch {
	case answer.ExpiresIn > 0:
		lifetime = time.Duration(answer.ExpiresIn) * time.Second
	case declared.Expires > 0:
		lifetime = time.Duration(declared.Expires) * time.Second
	}
	return s.cfg.Now().Add(lifetime)
}
