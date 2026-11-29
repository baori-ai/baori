package rest_test

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/drivers/rest"
)

func poll(what string) rest.Poll {
	return rest.Poll{What: what, Every: 2 * time.Second, Deadline: time.Minute}
}

func header(name, value string) http.Header {
	h := http.Header{}
	h.Set(name, value)
	return h
}

// @obligation AC-3
func TestAC3AnAzureAsyncOperationIsPolledAfterItsRetryAfterUntilSucceeded(t *testing.T) {
	client, rec, clock := serve(t,
		answer{status: 200, body: `{"status":"InProgress"}`, header: map[string]string{retryAfterKey: "4"}},
		answer{status: 200, body: `{"status":"InProgress"}`},
		answer{status: 200, body: `{"status":"Succeeded"}`})
	address := client.Base + "/operations/op1?api-version=1"
	started := rest.Answer{Status: 201, Header: header("Azure-AsyncOperation", address)}
	if err := client.AzureOperation(context.Background(), started, poll("deploy")); err != nil {
		t.Fatal(err)
	}
	got := clock.waits()
	if len(rec.calls()) != 3 || len(got) != 2 || got[0] != 4*time.Second || got[1] != 2*time.Second {
		t.Fatalf("polled %d times waiting %v", len(rec.calls()), got)
	}
	if rec.calls()[0].path != "/operations/op1?api-version=1" {
		t.Fatalf("polled %s", rec.calls()[0].path)
	}
}

// @obligation AC-3
func TestAC3AFailedAzureOperationNamesItsCodeNotItsMessage(t *testing.T) {
	client, _, _ := serve(t, answer{
		status: 200,
		body:   `{"status":"Failed","error":{"code":"ImagePullFailed","message":"` + bodySecret + `"}}`,
	})
	started := rest.Answer{Status: 201, Header: header("Azure-AsyncOperation", client.Base+"/operations/op1")}
	err := client.AzureOperation(context.Background(), started, poll("deploy"))
	var failed *rest.OperationError
	if !errors.As(err, &failed) || failed.Code != "ImagePullFailed" || strings.Contains(err.Error(), bodySecret) {
		t.Fatalf("got %v", err)
	}
}

// @obligation AC-3
func TestAC3AnAzureLocationIsPolledUntilItStopsAnswering202(t *testing.T) {
	client, rec, clock := serve(t,
		answer{status: 202, header: map[string]string{retryAfterKey: "10"}},
		answer{status: 200, body: `{}`})
	started := rest.Answer{Status: 202, Header: header("Location", client.Base+"/results/r1")}
	if err := client.AzureOperation(context.Background(), started, poll("remove")); err != nil {
		t.Fatal(err)
	}
	if len(rec.calls()) != 2 || clock.waits()[0] != 10*time.Second {
		t.Fatalf("polled %d times waiting %v", len(rec.calls()), clock.waits())
	}
}

func TestAnAzureAnswerWithNoOperationIsDoneUnlessItWasABare202(t *testing.T) {
	client, _, _ := serve(t, answer{status: 200})
	if err := client.AzureOperation(context.Background(), rest.Answer{Status: 200}, poll("x")); err != nil {
		t.Fatal(err)
	}
	err := client.AzureOperation(context.Background(), rest.Answer{Status: 202}, poll("x"))
	if !errors.Is(err, rest.ErrNoOperation) {
		t.Fatalf("got %v, want ErrNoOperation", err)
	}
}

// @obligation AC-3
func TestAC3AnAzureOperationAddressOnAnotherHostIsNeverPolled(t *testing.T) {
	client, rec, _ := serve(t, answer{status: 200})
	started := rest.Answer{Status: 201, Header: header("Azure-AsyncOperation", "http://localhost:1/operations/op1")}
	if err := client.AzureOperation(context.Background(), started, poll("x")); !errors.Is(err, rest.ErrForeignHost) {
		t.Fatalf("got %v, want ErrForeignHost", err)
	}
	if len(rec.calls()) != 0 {
		t.Fatalf("sent %d calls", len(rec.calls()))
	}
}

// @obligation AC-3
func TestAC3AGoogleOperationIsPolledUntilDone(t *testing.T) {
	client, rec, _ := serve(t,
		answer{status: 200, body: `{"name":"projects/p/locations/l/operations/o","done":false}`},
		answer{status: 200, body: `{"name":"projects/p/locations/l/operations/o","done":true,"response":{}}`})
	if err := client.GoogleOperation(context.Background(), "/v2/projects/p/locations/l/operations/o",
		poll("deploy")); err != nil {
		t.Fatal(err)
	}
	if len(rec.calls()) != 2 || rec.calls()[1].path != "/v2/projects/p/locations/l/operations/o" {
		t.Fatalf("polled %+v", rec.calls())
	}
}

// @obligation AC-3
func TestAC3AGoogleOperationDoneWithAnErrorNamesItsCode(t *testing.T) {
	client, _, _ := serve(t, answer{
		status: 200,
		body:   `{"done":true,"error":{"code":9,"message":"` + bodySecret + `"}}`,
	})
	err := client.GoogleOperation(context.Background(), "/v2/o", poll("deploy"))
	var failed *rest.OperationError
	if !errors.As(err, &failed) || failed.Code != "code 9" || strings.Contains(err.Error(), bodySecret) {
		t.Fatalf("got %v", err)
	}
}

// @obligation AC-3
func TestAC3ADigitalOceanDeploymentIsPolledByItsPhase(t *testing.T) {
	cases := []struct {
		name   string
		phases []string
		state  string
	}{
		{"active after building", []string{"PENDING_BUILD", "BUILDING", "DEPLOYING", "ACTIVE"}, ""},
		{"an error", []string{"DEPLOYING", "ERROR"}, "ERROR"},
		{"cancelled", []string{"CANCELED"}, "CANCELED"},
		{"superseded", []string{"SUPERSEDED"}, "SUPERSEDED"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			answers := []answer{}
			for _, phase := range tc.phases {
				answers = append(answers, answer{status: 200, body: `{"deployment":{"id":"d","phase":"` + phase + `"}}`})
			}
			client, rec, _ := serve(t, answers...)
			err := client.DigitalOceanDeployment(context.Background(), "/v2/apps/a/deployments/d", poll("deploy"))
			var failed *rest.OperationError
			if tc.state == "" && err != nil || tc.state != "" && (!errors.As(err, &failed) || failed.State != tc.state) {
				t.Fatalf("got %v, want state %q", err, tc.state)
			}
			if len(rec.calls()) != len(tc.phases) {
				t.Fatalf("polled %d times, want %d", len(rec.calls()), len(tc.phases))
			}
		})
	}
}

// @obligation AC-3
func TestAC3APollStopsAtItsOverallDeadline(t *testing.T) {
	client, rec, _ := serve(t, answer{status: 200, body: `{"done":false}`})
	err := client.GoogleOperation(context.Background(), "/v2/o", rest.Poll{
		What: "deploy", Every: 10 * time.Second,
		Deadline: 35 * time.Second,
	})
	if !errors.Is(err, rest.ErrPollDeadline) || len(rec.calls()) != 4 {
		t.Fatalf("got %v after %d looks, want ErrPollDeadline after four", err, len(rec.calls()))
	}
}

func TestAPollTakesItsDefaultsAndStopsWhenItsWaitIsCut(t *testing.T) {
	client, rec, clock := serve(t, answer{status: 200, body: `{"deployment":{"phase":"BUILDING"}}`})
	clock.refuse = true
	err := client.DigitalOceanDeployment(context.Background(), "/v2/apps/a/deployments/d", rest.Poll{What: "deploy"})
	if !errors.Is(err, context.Canceled) || len(rec.calls()) != 1 {
		t.Fatalf("got %v after %d looks", err, len(rec.calls()))
	}
}

func TestAPollPassesOnARefusedLook(t *testing.T) {
	cases := []struct {
		name string
		wait func(*rest.Client) error
	}{
		{"azure status", func(c *rest.Client) error {
			return c.AzureOperation(context.Background(), rest.Answer{Header: header("Azure-AsyncOperation",
				c.Base+"/o")}, poll("x"))
		}},
		{"azure location", func(c *rest.Client) error {
			return c.AzureOperation(context.Background(), rest.Answer{Header: header("Location", c.Base+"/o")}, poll("x"))
		}},
		{"google", func(c *rest.Client) error { return c.GoogleOperation(context.Background(), "/o", poll("x")) }},
		{"digitalocean", func(c *rest.Client) error {
			return c.DigitalOceanDeployment(context.Background(), "/o", poll("x"))
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			client, _, _ := serve(t, answer{status: 404})
			if err := tc.wait(client); !rest.IsStatus(err, 404) {
				t.Fatalf("got %v, want the 404", err)
			}
		})
	}
}
