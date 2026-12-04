package egressproxy

import (
	"net/http"
	"slices"
	"strings"
	"testing"
)

// ac18Case is one request through the proxy: what the build asks, what it gets, and what is logged as refused.
type ac18Case struct {
	name, method, target, host string
	want                       int
	refused                    string
}

func ac18Cases() []ac18Case {
	return append(fetchCases(), refusedCases()...)
}

// fetchCases are the package fetches that pass.
func fetchCases() []ac18Case {
	return []ac18Case{
		{"package metadata", http.MethodGet, leftPad, "", http.StatusOK, ""},
		{"a tarball", http.MethodGet, leftPad + "/-/left-pad-1.3.0.tgz", "", http.StatusOK, ""},
		{"a tarball head", http.MethodHead, leftPad + "/-/left-pad-1.3.0.tgz", "", http.StatusOK, ""},
		{"scoped metadata", http.MethodGet, "https://example.com/@types%2fnode", "", http.StatusOK, ""},
		{"scoped tarball", http.MethodGet, "https://example.com/@types/node/-/node-20.1.0.tgz", "", http.StatusOK, ""},
		{"the pip index", http.MethodGet, "https://example.com/simple/requests/", "", http.StatusOK, ""},
	}
}

// refusedCases are the requests that are refused.
func refusedCases() []ac18Case {
	return []ac18Case{
		{
			"a doubled slash", http.MethodGet, "https://example.com//left-pad", "", http.StatusForbidden,
			"GET //left-pad",
		},
		{
			"a long path", http.MethodGet, "https://example.com/" + strings.Repeat("a", maxPath), "",
			http.StatusForbidden, "GET an unnamed path",
		},
		{"a publish", http.MethodPut, leftPad, "", http.StatusForbidden, "PUT /left-pad"},
		{
			"an audit post", http.MethodPost, "https://example.com/-/npm/v1/security/audits", "",
			http.StatusForbidden, "POST /-/npm/v1/security/audits",
		},
		{
			"an unpublish", http.MethodDelete, leftPad + "/-rev/1", "", http.StatusForbidden,
			"DELETE /left-pad/-rev/1",
		},
		{"another path", http.MethodGet, "https://example.com/-/whoami", "", http.StatusForbidden, "GET /-/whoami"},
		{
			"a query", http.MethodGet, leftPad + "?write=true", "", http.StatusForbidden,
			"GET /left-pad",
		},
		{
			"dot segments", http.MethodGet, "https://example.com/simple/../../etc/passwd", "", http.StatusForbidden,
			"GET /simple/../../etc/passwd",
		},
		{
			"encoded dots", http.MethodGet, "https://example.com/%2e%2e/secret", "", http.StatusForbidden,
			"GET /%2e%2e/secret",
		},
		{
			"another Host inside", http.MethodGet, leftPad, "evil.example",
			http.StatusForbidden, "evil.example (GET /left-pad)",
		},
		{"another host", http.MethodGet, "https://evil.example/left-pad", "", 0, "evil.example:443"},
	}
}

// @obligation AC-18
// TestAC18ProxyAllowsOnlyRegistryHostAndPaths proves package fetches from the registry pass through the
// TLS-terminating proxy, and every other host, method, path, query, a path walking out with dot segments, a CONNECT to
// another host, a TLS name or Host other than the registry and a registry with an untrusted certificate are refused,
// logged as builder-host-refused and never reach the registry.
func TestAC18ProxyAllowsOnlyRegistryHostAndPaths(t *testing.T) {
	f := newFixture(t, true)
	for _, c := range ac18Cases() {
		t.Run(c.name, func(t *testing.T) { f.passesOrRefuses(t, c.method, c.target, c.host, c.want, c.refused) })
	}
	t.Run("another TLS name", func(t *testing.T) {
		if got, _ := f.fetch(t, f.buildClient(t, "evil.example"), http.MethodGet, leftPad,
			"", nil); got != 0 {
			t.Fatalf("got %d, want no answer", got)
		}
		if !strings.Contains(string(f.log.bytes()), `"host":"evil.example"`) {
			t.Fatalf("the TLS name was not logged: %s", f.log.bytes())
		}
	})
	t.Run("an untrusted registry certificate", func(t *testing.T) {
		untrusted := newFixture(t, false)
		got, body := untrusted.fetch(t, untrusted.client, http.MethodGet, leftPad, "", nil)
		if got != http.StatusBadGateway || len(untrusted.registry.requests()) != 0 {
			t.Fatalf("got %d (%s) and the registry saw %v", got, body, untrusted.registry.requests())
		}
		if refused := RefusedHosts(untrusted.log.bytes()); len(refused) != 1 ||
			!RegistryUnanswered(untrusted.log.bytes()) {
			t.Fatalf("refused %v, not as a registry that did not answer: %s", refused, untrusted.log.bytes())
		}
		if RegistryUnanswered(f.log.bytes()) {
			t.Fatalf("a refused host or path reads as a registry that did not answer: %s", f.log.bytes())
		}
	})
}

// @obligation AC-19
// TestAC19RefusalLogCarriesNoSecrets proves a refused request is logged with the build, host, method and path alone:
// its token, cookie, query and every header stay out of the log.
func TestAC19RefusalLogCarriesNoSecrets(t *testing.T) {
	f := newFixture(t, true)
	secret := http.Header{
		"Authorization": {"Bearer npm_s3cr3tT0ken"}, "Cookie": {"session=s3cr3tCookie"},
		"Npm-Otp": {"s3cr3tOtp"},
	}
	cases := []struct {
		name, method, target, want string
	}{
		{
			"a publish with a token", http.MethodPut, leftPad + "?token=s3cr3tQuery",
			`{"event":"builder-host-refused","build":"` + testBuild +
				`","host":"example.com:443","method":"PUT","path":"/left-pad"}`,
		},
		{
			"another host with a token", http.MethodGet, "https://evil.example/x?token=s3cr3tQuery",
			`{"event":"builder-host-refused","build":"` + testBuild +
				`","host":"evil.example:443","method":"CONNECT"}`,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f.fetch(t, f.client, c.method, c.target, "", secret)
			log := string(f.log.bytes())
			if !strings.Contains(log, c.want+"\n") {
				t.Fatalf("got log %s, want the line %s", log, c.want)
			}
			for _, leak := range []string{"s3cr3t", "Bearer", "Authorization", "Cookie", "token"} {
				if strings.Contains(log, leak) {
					t.Fatalf("the log holds %q: %s", leak, log)
				}
			}
		})
	}
}

// @obligation AC-20
// TestAC20RefusalIsShownInBuildOutput proves a build refused another host or a path is told, in the proxy's answer,
// one sentence naming what it asked for and that only the registry, and only package fetches from it, are allowed:
// as plain text for a host, and under error for a path inside the tunnel, the field npm prints in the build's
// output. The refused host is also what RefusedHosts gives the builder for its failure sentence.
func TestAC20RefusalIsShownInBuildOutput(t *testing.T) {
	f := newFixture(t, true)
	cases := []struct {
		name, method, target, want string
	}{
		{
			"a plain request for another host", http.MethodGet, f.proxy.URL + "/x",
			"The build asked for " + strings.TrimPrefix(f.proxy.URL, "http://") +
				", and a build may reach only the package registry example.com:443.\n",
		},
		{
			"a publish", http.MethodPut, leftPad,
			`{"error":"The build asked example.com:443 for PUT /left-pad, and a build may only fetch packages ` +
				`(GET or HEAD of package metadata and tarballs), never publish or reach any other path."}` + "\n",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got, body := f.fetch(t, f.client, c.method, c.target, "", nil); got != http.StatusForbidden ||
				body != c.want {
				t.Fatalf("got %d %q, want 403 %q", got, body, c.want)
			}
		})
	}
	t.Run("a CONNECT to another host", func(t *testing.T) {
		want := "The build asked for evil.example:443, and a build may reach only the package registry " +
			"example.com:443.\n"
		if got := connectBody(t, strings.TrimPrefix(f.proxy.URL, "http://"), "evil.example:443"); got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
		if got := RefusedHosts(f.log.bytes()); !slices.Contains(got, "evil.example:443") {
			t.Fatalf("the builder reads refused %v", got)
		}
	})
}
