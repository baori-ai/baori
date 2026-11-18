package registration

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
)

// maxAnswer is the most of a vendor's answer read.
const maxAnswer = 1 << 20

// Doer sends one request: the connection's fenced client in the guard, a fixture in a test.
type Doer interface {
	Do(request *http.Request) (*http.Response, error)
}

// Client registers one connection's webhook with its vendor. Sign puts the connection's existing credential on each
// call; Doer is the connection's fenced network, so a call reaches only the connection's hosts.
type Client struct {
	Recipe Recipe
	Doer   Doer
	Sign   func(*http.Request) error
}

// held is one registration the vendor lists.
type held struct {
	id      string
	address string
	events  []string
}

// Check reads what the vendor holds against what the build names, and changes nothing.
func (c Client) Check(ctx context.Context, want Want) State {
	found, state, ok := c.find(ctx, want)
	if !ok {
		return state
	}
	return judge(found, want)
}

// Register makes the vendor hold the build's registration: it creates one when none is found, updates the one found
// at the address or at an old address when an event is missing or the address moved, and leaves a matching one as
// it is, so a second run changes nothing. Any secret the vendor issues on creating comes back in Issued.
func (c Client) Register(ctx context.Context, want Want) State {
	found, state, ok := c.find(ctx, want)
	if !ok {
		return state
	}
	judged := judge(found, want)
	switch judged.State {
	case StateRegistered:
		return judged
	case StateMissing:
		answer, failed := c.call(ctx, c.Recipe.Create, "", c.body(want))
		if failed != nil {
			return *failed
		}
		issued, _ := fieldAt(answer, c.Recipe.Secret).(string)
		return State{State: StateRegistered, Created: true, Issued: issued}
	default:
		if _, failed := c.call(ctx, c.Recipe.Update, found.id, c.body(want)); failed != nil {
			return *failed
		}
		return State{State: StateRegistered, Updated: true}
	}
}

// find lists the vendor's registrations and gives the one at the address, or else the one at an old address of the
// same route, the same path on another origin.
func (c Client) find(ctx context.Context, want Want) (*held, State, bool) {
	answer, failed := c.call(ctx, c.Recipe.List, "", nil)
	if failed != nil {
		return nil, *failed, false
	}
	list, _ := fieldAt(answer, c.Recipe.Items).([]any)
	var moved *held
	for _, item := range list {
		one := c.heldOf(item)
		if one.address == want.Address {
			return &one, State{}, true
		}
		if moved == nil && samePath(one.address, want.Address) {
			moved = &one
		}
	}
	return moved, State{}, true
}

func (c Client) heldOf(item any) held {
	address, _ := fieldAt(item, c.Recipe.Address).(string)
	listed, _ := fieldAt(item, c.Recipe.Events).([]any)
	events := []string{}
	for _, event := range listed {
		if name, ok := event.(string); ok {
			events = append(events, name)
		}
	}
	return held{id: idText(fieldAt(item, c.Recipe.ID)), address: address, events: events}
}

func judge(found *held, want Want) State {
	if found == nil {
		return State{State: StateMissing}
	}
	missing := []string{}
	for _, event := range want.Events {
		if !slices.Contains(found.events, event) && !slices.Contains(found.events, "*") {
			missing = append(missing, event)
		}
	}
	state := State{State: StateRegistered, Missing: missing}
	if found.address != want.Address {
		state.OldAddress = found.address
	}
	if len(missing) > 0 || state.OldAddress != "" {
		state.State = StateDrift
	}
	return state
}

func samePath(held, want string) bool {
	a, errA := url.Parse(held)
	b, errB := url.Parse(want)
	return errA == nil && errB == nil && a.Path == b.Path && a.Host != b.Host
}

// call sends one operation signed with the connection's credential and reads its JSON answer. A refused call names
// the scope the recipe declares; any other failure is reported by its status alone, never by the vendor's words.
func (c Client) call(ctx context.Context, operation Operation, id string, body []byte) (any, *State) {
	path := strings.ReplaceAll(operation.Path, "{id}", url.PathEscape(id))
	request, err := http.NewRequestWithContext(ctx, operation.Method, strings.TrimRight(c.Recipe.Server, "/")+path,
		bytes.NewReader(body))
	if err != nil {
		return nil, &State{State: StateFailed, Reason: "the registration call could not be made"}
	}
	request.Header.Set("Accept", "application/json")
	if body != nil {
		request.Header.Set("Content-Type", contentType(c.Recipe.Encoding))
	}
	if err := c.Sign(request); err != nil {
		return nil, &State{State: StateFailed, Reason: "the connection's credential is not set"}
	}
	response, err := c.Doer.Do(request)
	if err != nil {
		return nil, &State{State: StateFailed, Reason: "the vendor did not answer, or the fence refused the call"}
	}
	defer func() { _ = response.Body.Close() }()
	data, _ := io.ReadAll(io.LimitReader(response.Body, maxAnswer))
	switch {
	case response.StatusCode == http.StatusUnauthorized || response.StatusCode == http.StatusForbidden:
		return nil, &State{State: StateRefused, Status: response.StatusCode, Scope: c.Recipe.Scope}
	case response.StatusCode < 200 || response.StatusCode > 299:
		return nil, &State{
			State: StateFailed, Status: response.StatusCode,
			Reason: fmt.Sprintf("the vendor answered %d", response.StatusCode),
		}
	}
	var answer any
	if err := json.Unmarshal(data, &answer); err != nil {
		return nil, &State{State: StateFailed, Status: response.StatusCode, Reason: "the vendor's answer is not JSON"}
	}
	return answer, nil
}
