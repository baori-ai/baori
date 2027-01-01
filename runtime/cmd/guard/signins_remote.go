package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/baori-ai/baori/runtime/internal/keys"
	"github.com/baori-ai/baori/runtime/internal/signin"
)

// verbStates reads the state of every connection, which is what baori doctor asks.
const verbStates = "states"

// errAddress is an address no request can be made to. It names no part of it, as it may hold a password.
var errAddress = errors.New("the address given with --url cannot be read; give it as http://127.0.0.1:<port>")

// remoteSignIns runs a verb on the running guard that holds the store, through its owner's sign-in routes, with the
// key the --key-env variable holds, or the dev key a guard on fakes takes.
func remoteSignIns(
	ctx context.Context, verb string, options signInOptions, out io.Writer, env func(string) string,
) error {
	if verb == verbKeep {
		return errors.New("guard store sign-in keep: a running guard holds the store; stop it, then keep the token")
	}
	key := keys.DevKey
	if options.keyEnv != "" {
		key = env(options.keyEnv)
	}
	data, err := askRunning(ctx, verb, options, key)
	if err != nil {
		return fmt.Errorf("guard store sign-in %s: %w", verb, err)
	}
	_, err = fmt.Fprintln(out, strings.TrimSpace(string(data)))
	return err
}

// askRunning sends a verb to the running guard and gives its answer, or an error that holds neither the key nor a
// user and password of the address.
func askRunning(ctx context.Context, verb string, options signInOptions, key string) ([]byte, error) {
	guard := "http://" + options.Addr
	if options.url != "" {
		guard = strings.TrimSuffix(options.url, "/")
	}
	address, err := url.Parse(guard)
	if err != nil || address.Host == "" {
		return nil, errAddress
	}
	shown := address.Scheme + "://" + address.Host + address.Path
	body, _ := json.Marshal(options.asked())
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, //nolint:gosec // the owner's own guard
		guard+signin.OwnerPrefix+verb, bytes.NewReader(body))
	if err != nil {
		return nil, errAddress
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer "+key)
	answer, err := (&http.Client{Timeout: 30 * time.Second}).Do(request) //nolint:gosec // the owner's own guard
	if err != nil {
		return nil, unanswered(verb, options, shown)
	}
	defer func() { _ = answer.Body.Close() }()
	data, _ := io.ReadAll(io.LimitReader(answer.Body, 1<<20))
	if answer.StatusCode != http.StatusOK {
		return nil, refusedBy(verb, answer, data, refusal{shown: shown, key: key, given: options.keyEnv != ""})
	}
	return data, nil
}

// unanswered says what to do when the running guard is not at the address that was asked. The advice names baori
// doctor for the verb doctor asks; an address the person gave is theirs to check.
func unanswered(verb string, options signInOptions, shown string) error {
	switch {
	case options.url != "":
		return fmt.Errorf("the running guard does not answer at %s; check the address", shown)
	case verb == verbStates:
		return fmt.Errorf("the running guard does not answer at %s; "+
			"run baori doctor --url http://127.0.0.1:<port> with the address baori dev printed", shown)
	}
	return fmt.Errorf("a running guard holds the store and does not answer at %s; give its address with --url", shown)
}

// refusal is the call a guard refused: where it went, with which key, and whether the person gave that key.
type refusal struct {
	shown string
	key   string
	given bool
}

// refusedBy is the sentence of an answer that is not 200: for doctor, how to give a key when the key was refused,
// else what the guard said, with the key taken out should the guard repeat it.
func refusedBy(verb string, answer *http.Response, data []byte, r refusal) error {
	denied := answer.StatusCode == http.StatusUnauthorized || answer.StatusCode == http.StatusForbidden
	if verb == verbStates && denied {
		if r.given {
			return fmt.Errorf("the guard at %s refused the key; give an operator key of that guard with --key", r.shown)
		}
		return fmt.Errorf("the guard at %s needs a key; give an operator key with --key", r.shown)
	}
	said := struct {
		Error string `json:"error"`
	}{Error: "the guard answered " + answer.Status}
	_ = json.Unmarshal(data, &said)
	if r.key != "" {
		said.Error = strings.ReplaceAll(said.Error, r.key, "(the key)")
	}
	return errors.New(said.Error)
}
