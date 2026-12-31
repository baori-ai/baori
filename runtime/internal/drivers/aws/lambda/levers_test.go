package lambda_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers/aws/lambda"
)

// The function address calls the tests answer.
const (
	postURL = "POST /2021-10-31/functions/f/url"
	getURL  = "GET /2021-10-31/functions/f/url"
)

//nolint:gocognit,gocyclo,funlen // one scenario, read top to bottom
func TestTheLeversOfAFunction(t *testing.T) {
	fake, client := serve(t, map[string][]reply{
		"GET " + fn: {active("Successful")},
		"GET /2019-09-30/functions/f/concurrency": {
			{status: 200, body: `{"ReservedConcurrentExecutions":3}`},
			{status: 200, body: `{}`},
		},
		"DELETE /2017-10-31/functions/f/concurrency":             {{status: 404, body: bodyNotFound}},
		"DELETE /2019-09-30/functions/f/provisioned-concurrency": {{status: 404, body: bodyNotFound}},
		"DELETE " + fn: {{status: 404}},
		"GET " + fn + "/aliases/live": {
			{status: 200, body: `{"FunctionVersion":"4"}`},
			{status: 404, body: bodyNotFound},
		},
		postURL: {{status: 409, body: bodyConflict}},
		getURL: {{
			status: 200,
			body:   `{"FunctionUrl":"https://f.lambda-url","AuthType":"AWS_IAM","InvokeMode":"RESPONSE_STREAM"}`,
		}},
		"POST " + fn + "/policy": {{status: 409, body: bodyConflict}},
		"POST " + fn + "/invocations": {{status: 200, body: `{"ok":true}`}, {
			status: 200, body: `{}`,
			header: "Unhandled",
		}},
	})
	c := lambda.Client{Call: client}
	ctx := context.Background()
	if err := c.Memory(ctx, "f", 2048); err != nil {
		t.Fatal(err)
	}
	if err := c.Lanes(ctx, "f",
		0); err != nil || !strings.Contains(fake.bodies["PUT /2017-10-31/functions/f/concurrency"][0], `:0`) {
		t.Fatalf("the lanes gave %v", err)
	}
	if lanes, err := c.LanesOf(ctx, "f"); lanes != 3 || err != nil {
		t.Fatalf("the lanes read %d %v", lanes, err)
	}
	if lanes, err := c.LanesOf(ctx, "f"); lanes != -1 || err != nil {
		t.Fatalf("no cap read %d %v", lanes, err)
	}
	if err := c.ClearLanes(ctx, "f"); err != nil {
		t.Fatal(err)
	}
	if err := c.Warm(ctx, "f",
		2); err != nil || len(fake.bodies["PUT /2019-09-30/functions/f/provisioned-concurrency"]) != 1 {
		t.Fatalf("warming gave %v", err)
	}
	if err := c.Warm(ctx, "f", 0); err != nil {
		t.Fatal(err)
	}
	if err := c.Delete(ctx, "f"); err != nil {
		t.Fatal(err)
	}
	if version, err := c.Pointed(ctx, "f"); version != "4" || err != nil {
		t.Fatalf("the alias read %q %v", version, err)
	}
	if version, err := c.Pointed(ctx, "f"); version != "" || err != nil {
		t.Fatalf("no alias read %q %v", version, err)
	}
	if address, err := c.Address(ctx, "f"); address != "https://f.lambda-url" || err != nil {
		t.Fatalf("the address is %q %v", address, err)
	}
	if err := c.Allow(ctx, "f", "s", "apigateway.amazonaws.com", "arn:api"); err != nil {
		t.Fatal(err)
	}
	if answer, err := c.Invoke(ctx, "f",
		map[string]string{"baori": "wake"}); err != nil || string(answer) != `{"ok":true}` {
		t.Fatalf("the invoke gave %s %v", answer, err)
	}
	if _, err := c.Invoke(ctx, "f", nil); err == nil {
		t.Fatal("a function error was taken as an answer")
	}
	if _, err := c.Invoke(ctx, "f", func() {}); err == nil {
		t.Fatal("a payload that cannot be written was sent")
	}
}

func TestLeversReportRefusals(t *testing.T) {
	_, client := serve(t, map[string][]reply{
		"PUT " + fn + "/configuration": {{status: 403}}, "GET /2019-09-30/functions/f/concurrency": {{status: 403}},
		"POST " + fn + "/invocations": {{status: 403}},
	})
	c := lambda.Client{Call: client}
	ctx := context.Background()
	_, lanesErr := c.LanesOf(ctx, "f")
	_, invokeErr := c.Invoke(ctx, "f", nil)
	for _, err := range []error{c.Memory(ctx, "f", 1), lanesErr, invokeErr, c.Tell(ctx, "f", nil)} {
		if err == nil {
			t.Fatal("a refused lever went unnoticed")
		}
	}
}

// @obligation AC-11
func TestAC11ATellIsSentToTheLiveReleaseAndWaitsForNoAnswer(t *testing.T) {
	kinds := []string{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		kinds = append(kinds, r.Header.Get("X-Amz-Invocation-Type")+" "+r.URL.RawQuery)
		w.WriteHeader(http.StatusAccepted)
	}))
	defer server.Close()
	_, client := serve(t, nil)
	client.Settings.Endpoint = server.URL
	c := lambda.Client{Call: client}
	if err := c.Tell(context.Background(), "f", map[string]string{"baori": "wake"}); err != nil {
		t.Fatal(err)
	}
	if err := c.Tell(context.Background(), "f", func() {}); err == nil {
		t.Error("AC-11 a payload that cannot be written was sent")
	}
	if !slices.Equal(kinds, []string{"Event Qualifier=live"}) {
		t.Errorf("AC-11 the calls were %v, want one that waits for nothing", kinds)
	}
}

// @obligation AC-10
func TestAC10AFunctionAddressSetWrongIsSetBackToIAMAndStreaming(t *testing.T) {
	for name, held := range map[string]string{
		"open to anyone": `{"FunctionUrl":"https://f.lambda-url","AuthType":"NONE","InvokeMode":"RESPONSE_STREAM"}`,
		"buffered":       `{"FunctionUrl":"https://f.lambda-url","AuthType":"AWS_IAM","InvokeMode":"BUFFERED"}`,
	} {
		t.Run(name, func(t *testing.T) {
			fake, client := serve(t, map[string][]reply{
				postURL: {{status: 409, body: bodyConflict}},
				getURL:  {{status: 200, body: held}},
				"PUT /2021-10-31/functions/f/url": {{
					status: 200, body: `{"FunctionUrl":"https://f.lambda-url","AuthType":"AWS_IAM","InvokeMode":"RESPONSE_STREAM"}`,
				}},
			})
			address, err := lambda.Client{Call: client}.Address(context.Background(), "f")
			if err != nil || address != "https://f.lambda-url" {
				t.Fatalf("the address is %q %v", address, err)
			}
			put := fake.bodies["PUT /2021-10-31/functions/f/url"]
			if len(put) != 1 || !strings.Contains(put[0], `"AuthType":"AWS_IAM"`) ||
				!strings.Contains(put[0], `"InvokeMode":"RESPONSE_STREAM"`) {
				t.Fatalf("the address was set back with %v", put)
			}
		})
	}
}

func TestAFunctionAddressThatCannotBeReadIsAnError(t *testing.T) {
	_, client := serve(t, map[string][]reply{
		postURL: {{status: 409, body: bodyConflict}},
		getURL:  {{status: 404, body: bodyNotFound}},
	})
	if _, err := (lambda.Client{Call: client}).Address(context.Background(), "f"); err == nil {
		t.Fatal("an address that could not be read gave no error")
	}
}
