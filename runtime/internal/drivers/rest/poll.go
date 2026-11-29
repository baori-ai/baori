package rest

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"
)

// The defaults of a poll: the wait between two looks when the provider names none, and the overall deadline.
const (
	DefaultEvery        = 5 * time.Second
	DefaultPollDeadline = 30 * time.Minute
)

// ErrPollDeadline refuses an operation that did not finish before its poll's deadline.
var ErrPollDeadline = errors.New("the operation did not finish before its deadline")

// ErrNoOperation refuses an accepted answer that names no address to poll.
var ErrNoOperation = errors.New("the provider accepted the call but named no operation to poll")

// Progress is one look at an operation: whether it is done, and how long the provider asked to wait before the next.
type Progress struct {
	Done bool
	Wait time.Duration
}

// Poll is how an operation is waited on: what it is, for errors, the wait when the provider names none, and the
// overall deadline.
type Poll struct {
	What     string
	Every    time.Duration
	Deadline time.Duration
}

// OperationError is an operation that ended without success: its provider, what it was, the state it ended in and
// the provider's error code, never the provider's message.
type OperationError struct {
	Provider string
	What     string
	State    string
	Code     string
}

func (e *OperationError) Error() string {
	text := fmt.Sprintf("the %s operation %s ended %s", e.Provider, e.What, e.State)
	if e.Code != "" {
		text += " with " + e.Code
	}
	return text + "; read the operation in the provider's console for its message"
}

// Wait looks at an operation through check until it is done, waiting what the provider asked or poll.Every between
// looks, and refuses with ErrPollDeadline once the next wait would pass the deadline.
func (c *Client) Wait(ctx context.Context, check func(context.Context) (Progress, error), poll Poll) error {
	every, deadline := poll.Every, poll.Deadline
	if every <= 0 {
		every = DefaultEvery
	}
	if deadline <= 0 {
		deadline = DefaultPollDeadline
	}
	ends := c.clock().Now().Add(deadline)
	for {
		progress, err := check(ctx)
		if err != nil || progress.Done {
			return err
		}
		wait := progress.Wait
		if wait <= 0 {
			wait = every
		}
		if c.clock().Now().Add(wait).After(ends) {
			return fmt.Errorf("%w: %s %s after %s", ErrPollDeadline, c.Provider, poll.What, deadline)
		}
		if err := c.clock().Sleep(ctx, wait); err != nil {
			return fmt.Errorf("waiting on %s %s: %w", c.Provider, poll.What, err)
		}
	}
}

// AzureOperation waits on an Azure Resource Manager long-running operation from the answer that started it: its
// Azure-AsyncOperation address until the status is Succeeded, else its Location address until it stops answering 202,
// each look after the Retry-After the provider gave. An answer with neither is done unless it was a bare 202.
func (c *Client) AzureOperation(ctx context.Context, started Answer, poll Poll) error {
	if address := started.Header.Get("Azure-AsyncOperation"); address != "" {
		return c.Wait(ctx, func(ctx context.Context) (Progress, error) { return c.azureStatus(ctx, address, poll) }, poll)
	}
	if address := started.Header.Get("Location"); address != "" {
		return c.Wait(ctx, func(ctx context.Context) (Progress, error) { return c.azureLocation(ctx, address) }, poll)
	}
	if started.Status == http.StatusAccepted {
		return fmt.Errorf("%w: %s %s", ErrNoOperation, c.Provider, poll.What)
	}
	return nil
}

func (c *Client) azureStatus(ctx context.Context, address string, poll Poll) (Progress, error) {
	var status struct {
		Status string `json:"status"`
		Error  struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	answer, err := c.Call(ctx, Request{Method: http.MethodGet, Path: address}, &status)
	if err != nil {
		return Progress{}, err
	}
	switch status.Status {
	case "Succeeded":
		return Progress{Done: true}, nil
	case "Failed", "Canceled":
		return Progress{}, &OperationError{
			Provider: c.Provider, What: poll.What, State: status.Status, Code: cleanCode(status.Error.Code),
		}
	default:
		return Progress{Wait: retryAfter(answer.Header, c.clock().Now())}, nil
	}
}

func (c *Client) azureLocation(ctx context.Context, address string) (Progress, error) {
	answer, err := c.Do(ctx, Request{Method: http.MethodGet, Path: address})
	if err != nil {
		return Progress{}, err
	}
	if answer.Status == http.StatusAccepted {
		return Progress{Wait: retryAfter(answer.Header, c.clock().Now())}, nil
	}
	return Progress{Done: true}, nil
}

// GoogleOperation waits on a google.longrunning Operation, as Cloud Run's Admin API gives, by reading it at path
// until done is true; an operation done with an error ends as an *OperationError naming its status code.
func (c *Client) GoogleOperation(ctx context.Context, path string, poll Poll) error {
	return c.Wait(ctx, func(ctx context.Context) (Progress, error) {
		var operation struct {
			Done  bool `json:"done"`
			Error *struct {
				Code int `json:"code"`
			} `json:"error"`
		}
		if _, err := c.Call(ctx, Request{Method: http.MethodGet, Path: path}, &operation); err != nil {
			return Progress{}, err
		}
		if operation.Done && operation.Error != nil {
			return Progress{}, &OperationError{
				Provider: c.Provider, What: poll.What, State: "with an error",
				Code: "code " + strconv.Itoa(operation.Error.Code),
			}
		}
		return Progress{Done: operation.Done}, nil
	}, poll)
}

// DigitalOceanDeployment waits on an App Platform deployment by reading it at path until its phase is ACTIVE; ERROR,
// CANCELED and SUPERSEDED end it as an *OperationError, and every other phase is still under way.
func (c *Client) DigitalOceanDeployment(ctx context.Context, path string, poll Poll) error {
	return c.Wait(ctx, func(ctx context.Context) (Progress, error) {
		var answer struct {
			Deployment struct {
				Phase string `json:"phase"`
			} `json:"deployment"`
		}
		if _, err := c.Call(ctx, Request{Method: http.MethodGet, Path: path}, &answer); err != nil {
			return Progress{}, err
		}
		switch phase := answer.Deployment.Phase; phase {
		case "ACTIVE":
			return Progress{Done: true}, nil
		case "ERROR", "CANCELED", "SUPERSEDED":
			return Progress{}, &OperationError{Provider: c.Provider, What: poll.What, State: phase}
		default:
			return Progress{}, nil
		}
	}, poll)
}
