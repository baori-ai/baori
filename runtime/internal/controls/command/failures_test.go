package command_test

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/controls/command"
)

func answering(t *testing.T, status int, body string) string {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(server.Close)
	return server.URL
}

func runAt(t *testing.T, args ...string) ran {
	t.Helper()
	var out bytes.Buffer
	err := command.Run(t.Context(), args, command.Streams{
		In: strings.NewReader(""), Out: &out, Client: http.DefaultClient, Env: func(string) string { return "" },
	})
	return ran{out: out.String(), err: err}
}

func statusAt(url string) []string { return []string{"status", "--url", url} }

// AC-37: the command names what went wrong when it is called badly or the guard cannot answer.
func TestAC37TheCommandNamesABadCallAndAGuardThatCannotAnswer(t *testing.T) {
	closed := httptest.NewServer(http.NotFoundHandler())
	closed.Close()
	for _, c := range []struct {
		name string
		args []string
		want string
	}{
		{"no subcommand", nil, "name one of status"},
		{"an unknown flag", []string{"unpause", "--colour"}, "guard controls unpause"},
		{"a guard that is not there", statusAt(closed.URL), "could not be reached"},
		{"an address that is not a url", statusAt("http://bad\x7f"), "guard controls"},
		{"an answer that is not JSON", statusAt(answering(t, http.StatusOK, "<html>")), "not JSON"},
		{"a refusal with no sentence", statusAt(answering(t, http.StatusBadGateway, "")), "Bad Gateway"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := runAt(t, c.args...); got.err == nil || !strings.Contains(got.err.Error(), c.want) {
				t.Errorf("got %v, want %q", got.err, c.want)
			}
		})
	}
}

// AC-37: status names an undo or an action the table does not hold by the guard's words, or as it is.
func TestAC37StatusNamesAnUndoAndAnUnknownAction(t *testing.T) {
	const tableJSON = `"table":{"columns":[],"rows":[` +
		`{"action":"stop","name":"Stop","undo":"undoStop","undoName":"Undo stop"}]}`
	for action, want := range map[string]string{"undoStop": "State: Undo stop", "mystery": "State: mystery"} {
		url := answering(t, http.StatusOK, `{"state":{"action":"`+action+`","who":"ops"},`+tableJSON+`}`)
		if got := runAt(t, statusAt(url)...); got.err != nil || !strings.Contains(got.out, want) {
			t.Errorf("status of %s printed %q (%v)", action, got.out, got.err)
		}
	}
}
