package eventbridge_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/wakes"
	"github.com/baori-ai/baori/runtime/internal/wakes/eventbridge"
)

const (
	serverError  = "InternalServerException"
	accessDenied = "AccessDeniedException"
	validation   = "ValidationException"
)

type statusCase struct {
	name     string
	answers  []answer
	requests int
	refused  int
	code     string
}

func statusCases() []statusCase {
	return []statusCase{
		{"429 then 200", []answer{{http.StatusTooManyRequests, "ThrottlingException"}}, 2, 0, ""},
		{"503 three times", []answer{
			{http.StatusServiceUnavailable, serverError},
			{http.StatusServiceUnavailable, serverError},
			{http.StatusServiceUnavailable, serverError},
		}, 3, 503, serverError},
		{"404 on create", []answer{{http.StatusNotFound, "ResourceNotFoundException"}}, 1, 404, "ResourceNotFoundException"},
		{"400", []answer{{http.StatusBadRequest, validation}}, 1, 400, validation},
		{"403", []answer{{http.StatusForbidden, accessDenied}}, 1, 403, accessDenied},
	}
}

func TestAC108AThrottleIsRetriedAServerErrorGivesUpAfterThreeAndARefusalFailsAtOnce(t *testing.T) {
	for _, tc := range statusCases() {
		t.Run(tc.name, func(t *testing.T) {
			f := newFake(t)
			client, at := driver(t, f)
			f.playing(tc.answers...)
			err := client.Once(context.Background(), wakes.ForPark("run_1", at.now.Add(time.Hour)))
			if len(f.requests()) != tc.requests {
				t.Fatalf("got %d requests, want %d", len(f.requests()), tc.requests)
			}
			var refusal *wakes.Refusal
			if tc.refused == 0 {
				if err != nil {
					t.Fatalf("got %v, want it armed", err)
				}
				return
			}
			if !errors.As(err, &refusal) || refusal.Status != tc.refused || refusal.Code != tc.code ||
				!strings.Contains(err.Error(), fmt.Sprint(tc.refused)) || !strings.Contains(err.Error(), tc.code) {
				t.Errorf("got %v, want %d %s", err, tc.refused, tc.code)
			}
		})
	}
}

func TestAC108TheBackoffStartsAt200MillisecondsAndAClosedEndpointIsRetriedThenNamed(t *testing.T) {
	f := newFake(t)
	client, at := driver(t, f)
	f.server.Close()
	err := client.Cancel(context.Background(), wakes.Wake{Name: "remind-a"})
	if err == nil || !strings.Contains(err.Error(), "did not reach the scheduler") ||
		fmt.Sprint(at.waits) != "[200ms 400ms]" {
		t.Errorf("got %v after the waits %v", err, at.waits)
	}
}

func TestAC107NoErrorTextHoldsTheSecretTheTokenOrTheAuthorization(t *testing.T) {
	for _, tc := range append(statusCases(), statusCase{name: "network"}) {
		t.Run(tc.name, func(t *testing.T) {
			f := newFake(t)
			client, at := driver(t, f)
			f.playing(tc.answers...)
			if tc.name == "network" {
				f.server.Close()
			}
			text := fmt.Sprint(client.Once(context.Background(), wakes.ForPark("run_1", at.now)),
				client.Cancel(context.Background(), routeWake()))
			secrets := []string{secretKey, tokenValue}
			for _, seen := range f.requests() {
				secrets = append(secrets, seen.Header.Get("Authorization"))
			}
			for _, secret := range secrets {
				if secret != "" && strings.Contains(text, secret) {
					t.Errorf("the error text %q holds a secret", text)
				}
			}
		})
	}
}

func TestACancelRefusedIsNamedAndADeleteOfAGoneScheduleIsDone(t *testing.T) {
	f := newFake(t)
	client, _ := driver(t, f)
	if err := client.Cancel(context.Background(), routeWake()); err != nil {
		t.Fatalf("a delete of a schedule already gone gave %v", err)
	}
	f.playing(answer{http.StatusForbidden, accessDenied})
	err := client.Cancel(context.Background(), routeWake())
	want := "DELETE /schedules/" + routeWake().Name + " answered 403 " + accessDenied
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("got %v", err)
	}
}

func TestAC104TheEndpointIsHttpsOrPlainHttpOnThisMachineOnly(t *testing.T) {
	cases := []struct {
		endpoint string
		ok       bool
	}{
		{"http://scheduler.example.com", false},
		{"http://10.0.0.5:4566", false},
		{"ftp://scheduler.example.com", false},
		{"://", false},
		{"http://127.0.0.1:4566", true},
		{"http://localhost:4566", true},
		{"http://[::1]:4566", true},
		{"https://scheduler.example.com", true},
		{"", true},
	}
	for _, tc := range cases {
		_, err := eventbridge.New(eventbridge.Settings{Region: region, Endpoint: tc.endpoint})
		if (err == nil) != tc.ok || (err != nil && !strings.Contains(err.Error(), tc.endpoint)) {
			t.Errorf("%q gave %v, want ok %v", tc.endpoint, err, tc.ok)
		}
	}
	if got := (eventbridge.Settings{Region: region}).EndpointOf(); got != "https://scheduler.eu-west-1.amazonaws.com" {
		t.Errorf("the default endpoint is %s", got)
	}
}

func TestAnErrorCodeIsReadFromTheBodyWhenNoHeaderNamesIt(t *testing.T) {
	cases := map[string]string{
		`{"__type":"com.amazonaws.scheduler#ValidationException"}`: validation,
		`{"__type":"ThrottlingException"}`:                         "ThrottlingException",
		`not json`:                                                 "",
	}
	for body, want := range cases {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(body))
		}))
		client, err := eventbridge.New(eventbridge.Settings{Region: region, Endpoint: server.URL, Group: group})
		if err != nil {
			t.Fatal(err)
		}
		err = client.Cancel(context.Background(), routeWake())
		var refusal *wakes.Refusal
		if !errors.As(err, &refusal) || refusal.Code != want {
			t.Errorf("%s gave %v, want the code %q", body, err, want)
		}
		server.Close()
	}
}
