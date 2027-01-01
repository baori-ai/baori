package lambdart_test

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/drivers/aws/lambdart"
	"github.com/baori-ai/baori/runtime/internal/proxied"
)

// goodKey is the only guard key the fake guard of these tests takes.
const goodKey = "Bearer good-key"

// unknownReport is the error an event no handler knows is answered with.
const unknownReport = `{"errorType":"Baori.UnknownEvent",` +
	`"errorMessage":"The runtime does not know this kind of invocation."}`

// doorEvent is a request through the API Gateway HTTP front door in payload format 2.0: no IAM caller, an execute-api
// domain.
func doorEvent(t *testing.T, method, path string, change func(map[string]any)) string {
	t.Helper()
	return urlEvent(t, func(e map[string]any) {
		e["rawPath"], e["rawQueryString"] = path, ""
		e["headers"] = map[string]string{typeHeader: jsonType}
		e["requestContext"] = map[string]any{
			fieldDomain: "abc123.execute-api.eu-west-3.amazonaws.com", "routeKey": "$default",
			"http": map[string]string{fieldMethod: method, fieldSource: sourceIP},
		}
		if change != nil {
			change(e)
		}
	})
}

// doorReply is the buffered payload 2.0 answer a front door invocation gets.
type doorReply struct {
	StatusCode int               `json:"statusCode"`
	Headers    map[string]string `json:"headers"`
	Cookies    []string          `json:"cookies"`
	Body       string            `json:"body"`
	Base64     bool              `json:"isBase64Encoded"`
}

func reply(t *testing.T, a answer) doorReply {
	t.Helper()
	var r doorReply
	if a.kind != kindReply || a.streamed || a.contentType != jsonType {
		t.Fatalf("the front door answer is not one buffered JSON answer: %+v", a)
	}
	if err := json.Unmarshal(a.raw, &r); err != nil {
		t.Fatalf("the front door answer %q is not JSON: %v", a.raw, err)
	}
	return r
}

// runsGuard is a fake guard that starts a run on POST /api/runs only with the good key, as the real guard does, and
// counts the runs it started.
func runsGuard(t *testing.T, started *atomic.Int32) func(http.ResponseWriter, *http.Request) {
	t.Helper()
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", jsonType)
		if r.Header.Get("Authorization") != goodKey {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = io.WriteString(w, `{"error":"unauthorized"}`)
			return
		}
		if r.Method == http.MethodPost {
			started.Add(1)
			w.WriteHeader(http.StatusAccepted)
		}
		raw, _ := json.Marshal(map[string]string{"path": r.URL.Path})
		_, _ = w.Write(raw)
	}
}

// @obligation AC-1 AC-2
// Covers AC-1
// Covers AC-2
func TestFrontDoorAC1AC2APostWithNoMalformedOrWrongKeyGetsTheGuards401AndStartsNoRun(t *testing.T) {
	keys := map[string]string{"no key": "", "a malformed key": "not-a-bearer", "a wrong key": "Bearer wrong-key"}
	for name, key := range keys {
		t.Run(name, func(t *testing.T) {
			var started atomic.Int32
			g := guard(t, runsGuard(t, &started))
			api := newFakeAPI(t, queued{id: "fd1", event: doorEvent(t, "POST", runsPath, func(e map[string]any) {
				if key != "" {
					e["headers"].(map[string]string)["baori-authorization"] = key
				}
			})})
			once(t, loop(api, g))
			r := reply(t, api.answered("fd1"))
			if r.StatusCode != http.StatusUnauthorized || r.Body != `{"error":"unauthorized"}` || started.Load() != 0 {
				t.Fatalf("a POST with %s got %+v and started %d runs", name, r, started.Load())
			}
		})
	}
}

// @obligation AC-3
// Covers AC-3
func TestFrontDoorAC3AGetAndAKeyedPostReachTheGuardAndItsRealAnswerComesBackBuffered(t *testing.T) {
	var started atomic.Int32
	g := guard(t, runsGuard(t, &started))
	keyed := func(e map[string]any) { e["headers"].(map[string]string)["baori-authorization"] = goodKey }
	api := newFakeAPI(t,
		queued{id: "get", event: doorEvent(t, "GET", runsPath, keyed)},
		queued{id: "post", event: doorEvent(t, "POST", runsPath, keyed)},
	)
	l := loop(api, g)
	once(t, l)
	once(t, l)
	get, post := reply(t, api.answered("get")), reply(t, api.answered("post"))
	if get.StatusCode != http.StatusOK || get.Body != `{"path":"/api/runs"}` || get.Headers["Content-Type"] != jsonType {
		t.Fatalf("the GET got %+v", get)
	}
	if post.StatusCode != http.StatusAccepted || started.Load() != 1 || strings.Contains(post.Body, "guard") {
		t.Fatalf("the POST got %+v and started %d runs", post, started.Load())
	}
}

// @obligation AC-1 AC-3
// Covers AC-1
// Covers AC-3
func TestFrontDoorAC1AC3AKeySentAsAuthorizationAsEveryBaoriClientSendsItReachesTheGuard(t *testing.T) {
	keys := map[string]int{goodKey: http.StatusAccepted, "Bearer wrong-key": http.StatusUnauthorized}
	for key, status := range keys {
		t.Run(key, func(t *testing.T) {
			var started atomic.Int32
			g := guard(t, runsGuard(t, &started))
			api := newFakeAPI(t, queued{id: "auth", event: doorEvent(t, "POST", runsPath, func(e map[string]any) {
				e["headers"].(map[string]string)["authorization"] = key
			})})
			once(t, loop(api, g))
			r := reply(t, api.answered("auth"))
			runs := int32(0)
			if status == http.StatusAccepted {
				runs = 1
			}
			if r.StatusCode != status || started.Load() != runs {
				t.Fatalf("a POST with Authorization %q got %+v and started %d runs", key, r, started.Load())
			}
		})
	}
}

// @obligation AC-4 AC-5
// Covers AC-4
// Covers AC-5
func TestFrontDoorAC4AC5AnUnknownEventPayload10AndAnEmptyBodyGetBaoriUnknownEventAndNeverReachTheGuard(t *testing.T) {
	events := map[string]string{
		"an unknown event": `{"source":"aws.scheduler"}`,
		"payload 1.0":      doorEvent(t, "GET", runsPath, func(e map[string]any) { e["version"] = "1.0" }),
		"an empty body":    "",
		"not JSON":         "plain words",
		"a JSON null":      "null",
		"a forged function address with no IAM caller": urlEvent(t, func(e map[string]any) {
			delete(e["requestContext"].(map[string]any), "authorizer")
		}),
		"a payload 2.0 request from a domain that is not execute-api": doorEvent(t, "GET", "/", func(e map[string]any) {
			e["requestContext"].(map[string]any)[fieldDomain] = "elsewhere.example.com"
		}),
		"a ping with more in it": `{"baori":"wake","also":1}`,
	}
	for name, event := range events {
		t.Run(name, func(t *testing.T) {
			g := guard(t, func(http.ResponseWriter, *http.Request) { t.Error("the guard was reached") })
			api := newFakeAPI(t, queued{id: "u", event: event})
			var logged []string
			l := loop(api, g)
			l.Logf = func(format string, args ...any) { logged = append(logged, fmt.Sprintf(format, args...)) }
			once(t, l)
			a := api.answered("u")
			if a.kind != kindError || a.errorType != unknownType || string(a.raw) == fixed ||
				string(a.raw) != unknownReport {
				t.Fatalf("%s got %+v %s", name, a, a.raw)
			}
			if len(logged) != 1 {
				t.Fatalf("the unknown event was logged %d times", len(logged))
			}
		})
	}
}

func TestFrontDoorTheUnknownEventLogNamesTheKeysAndNeverTheirValues(t *testing.T) {
	const secret = "planted-secret-value"
	g := guard(t, func(http.ResponseWriter, *http.Request) { t.Error("the guard was reached") })
	api := newFakeAPI(t, queued{id: "keys", event: `{"source":"` + secret + `","detail":{"x":1}}`})
	var logged string
	l := loop(api, g)
	l.Logf = func(format string, args ...any) { logged += fmt.Sprintf(format, args...) }
	once(t, l)
	if !strings.Contains(logged, `["detail" "source"]`) || strings.Contains(logged, secret) {
		t.Fatalf("the log reads %q", logged)
	}
}

// @obligation AC-6
// Covers AC-6
func TestFrontDoorAC6AGuardThatCannotBeReachedGives502WithNoInternalDetail(t *testing.T) {
	closed := guard(t, func(http.ResponseWriter, *http.Request) {})
	closed.Close()
	api := newFakeAPI(t, queued{id: "502", event: doorEvent(t, "GET", runsPath, nil)})
	once(t, loop(api, closed))
	r := reply(t, api.answered("502"))
	if r.StatusCode != http.StatusBadGateway || r.Body != `{"error":"The runtime could not reach its guard."}` ||
		strings.Contains(r.Body, "127.0.0.1") || strings.Contains(r.Body, "answered") {
		t.Fatalf("an unreachable guard gave %+v", r)
	}
}

// @obligation AC-7 AC-8
// Covers AC-7
// Covers AC-8
func TestFrontDoorAC7AC8TheGuardSeesOnlyTheSourceAddressAndNoClientSentRuntimeHeaders(t *testing.T) {
	seen := make(chan http.Header, 1)
	g := guard(t, func(_ http.ResponseWriter, r *http.Request) { seen <- r.Header })
	api := newFakeAPI(t, queued{id: "hdr", event: doorEvent(t, "GET", runsPath, func(e map[string]any) {
		e["headers"] = map[string]string{
			"x-forwarded-for": "10.9.9.9", proxied.Header: "127.0.0.1", "baori-authorization": goodKey,
			"authorization": "Bearer smuggled",
		}
	})})
	once(t, loop(api, g))
	header := <-seen
	if header.Get(proxied.Header) != sourceIP || len(header.Values(proxied.Header)) != 1 ||
		header.Get(proxied.KeyHeader) != "" || header.Get("Authorization") != goodKey {
		t.Fatalf("the guard got the headers %v", header)
	}
}

// @obligation AC-11
// Covers AC-11
func TestFrontDoorAC11ABase64BodyAndCookiesGoInAndABinaryBodyAndSetCookieComeBack(t *testing.T) {
	binary := []byte{0xff, 0x00, 0xfe, 0x01}
	bodies, cookies := make(chan string, 1), make(chan string, 1)
	g := guard(t, func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		bodies <- string(body)
		cookies <- r.Header.Get("Cookie")
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Add("Set-Cookie", "a=1")
		w.Header().Add("Set-Cookie", "b=2")
		_, _ = w.Write(binary)
	})
	api := newFakeAPI(t, queued{id: "bin", event: doorEvent(t, "POST", "/api/files", func(e map[string]any) {
		e["body"], e["isBase64Encoded"] = base64.StdEncoding.EncodeToString([]byte(`{"name":"x"}`)), true
		e["cookies"] = []string{"s=1", "t=2"}
	})})
	once(t, loop(api, g))
	r := reply(t, api.answered("bin"))
	if body, cookie := <-bodies, <-cookies; body != `{"name":"x"}` || cookie != "s=1; t=2" {
		t.Fatalf("the guard got the body %q and the cookie %q", body, cookie)
	}
	decoded, err := base64.StdEncoding.DecodeString(r.Body)
	if err != nil || !r.Base64 || string(decoded) != string(binary) || strings.Join(r.Cookies, ",") != "a=1,b=2" {
		t.Fatalf("the answer is %+v (%v)", r, err)
	}
	if _, there := r.Headers["Set-Cookie"]; there {
		t.Fatal("Set-Cookie stayed in the headers")
	}
}

// @obligation AC-9 AC-12
// Covers AC-9
// Covers AC-12
func TestFrontDoorAC9AC12AFunctionAddressAndAFrontDoorEventEachReachTheirOwnPath(t *testing.T) {
	g := guard(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "ok") })
	api := newFakeAPI(t,
		queued{id: "url", event: urlEvent(t, nil)},
		queued{id: "door", event: doorEvent(t, "GET", runsPath, nil)},
	)
	l := loop(api, g)
	once(t, l)
	once(t, l)
	if a := api.answered("url"); !a.streamed {
		t.Fatalf("the function address request was not streamed: %+v", a)
	}
	if r := reply(t, api.answered("door")); r.StatusCode != http.StatusOK || r.Body != "ok" {
		t.Fatalf("the front door request got %+v", r)
	}
}

// @obligation AC-13
// Covers AC-13
func TestFrontDoorAC13AnAnswerLargerThanTheBufferedLimitIsAnErrorNotATruncatedBody(t *testing.T) {
	g := guard(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		_, _ = io.WriteString(w, strings.Repeat("x", lambdart.MaxBuffered+10))
	})
	api := newFakeAPI(t, queued{id: "big", event: doorEvent(t, "GET", runsPath, nil)})
	once(t, loop(api, g))
	if a := api.answered("big"); a.kind != kindError || a.errorType != "Baori.SizeLimit" {
		t.Fatalf("an answer past the buffered limit gave %+v", a)
	}
}

func TestFrontDoorARequestTheGuardCannotTakeGets400(t *testing.T) {
	g := guard(t, func(http.ResponseWriter, *http.Request) { t.Error("the guard was reached") })
	api := newFakeAPI(t, queued{id: "bad", event: doorEvent(t, "GET", "no-slash", nil)})
	once(t, loop(api, g))
	if r := reply(t, api.answered("bad")); r.StatusCode != http.StatusBadRequest {
		t.Fatalf("a path with no slash got %+v", r)
	}
}

// @obligation AC-10
// Covers AC-10
func TestFrontDoorAC10TheDriversWarmUpPingStillGetsTheFixedAnswer(t *testing.T) {
	g := guard(t, func(http.ResponseWriter, *http.Request) { t.Error("the guard was reached") })
	api := newFakeAPI(t, queued{id: "ping", event: lambdart.PingEvent})
	once(t, loop(api, g))
	if a := api.answered("ping"); a.kind != kindReply || a.errorType != "" || string(a.raw) != fixed {
		t.Fatalf("the warm-up ping got %+v", a)
	}
}

func TestPingEventStillGetsTheFixedFallbackAnswerAndNotAnError(t *testing.T) {
	g := guard(t, func(http.ResponseWriter, *http.Request) { t.Error("the guard was reached") })
	api := newFakeAPI(t, queued{id: "drift", event: lambdart.PingEvent})
	once(t, loop(api, g))
	if a := api.answered("drift"); a.kind != kindReply || a.errorType != "" || string(a.raw) != fixed {
		t.Fatalf("PingEvent got %+v, want the fixed answer and no error", a)
	}
}

func TestARedirectOfTheGuardReachesTheCallerWithItsCookies(t *testing.T) {
	g := guard(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Set-Cookie", "state=s-1; Secure; HttpOnly")
		http.Redirect(w, r, "https://login.shop.example/a", http.StatusFound)
	})
	api := newFakeAPI(t, queued{id: "in", event: doorEvent(t, "GET", "/console/signin", nil)})
	once(t, loop(api, g))
	var got doorReply
	if err := json.Unmarshal(api.answered("in").raw, &got); err != nil {
		t.Fatal(err)
	}
	if got.StatusCode != http.StatusFound || got.Headers["Location"] != "https://login.shop.example/a" ||
		len(got.Cookies) != 1 {
		t.Fatalf("the redirect reached the caller as %+v", got)
	}
}
