package main

import (
	"encoding/base64"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/cmd/guard/framewire"
	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/connector/vendortest"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const (
	mailHost   = "mail.example.com"
	mailPeople = `{"format":1,"people":{"sara":{"roles":["lead"],"channels":{},"emails":{"mail":"sara@shop.example"}}}}`
	mailedPlan = `{"plan":1,"agent":"refund","version":"1.0.0","input":{},"steps":[` +
		`{"id":"approval","kind":"approval","approvers":["lead"],"via":{"mail":true}}]}`
)

// mailingGuard is a live guard over its files, whose network is the fake mail server alone.
func mailingGuard(t *testing.T, fixture *vendortest.Mail) serving {
	t.Helper()
	at := connections.Endpoint{Host: mailHost, Port: 465, TLS: connections.TLSImplicit}
	table, err := json.Marshal(connections.Table{
		Format: connections.Format, Connections: map[string]connections.Connection{"mail": {
			Driver: "email", Settings: map[string]any{}, Hosts: []string{mailHost},
			Mail: &connections.Mail{SMTP: at, IMAP: at, From: "agents@shop.example"},
			Env:  []connections.EnvKey{{Setting: "username", Key: "MAIL_USER"}, {Setting: "password", Key: "MAIL_PASS"}},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	web := httptest.NewServer(workertest.New().Handler())
	t.Cleanup(web.Close)
	opts, folder := options(t), t.TempDir()
	opts.Mode, opts.Console, opts.Worker = engine.ModeLive, "https://ops.shop.example", web.URL
	opts.Tools = "../../internal/connector/testdata/email-tools.json"
	opts.Connections, opts.Approvers = filepath.Join(folder, "connections.json"), filepath.Join(folder, "approvers.json")
	for path, data := range map[string]string{opts.Connections: string(table), opts.Approvers: mailPeople} {
		if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	settings := map[string]string{
		"MAIL_USER": "agents", "MAIL_PASS": "fixture-pass", "BAORI_MEMORY_KEY": strings.Repeat("07", 32),
		framewire.MailLinkKey: base64.StdEncoding.EncodeToString([]byte(strings.Repeat("m", 32))),
	}
	return serving{
		options: opts, logger: discard(), env: func(key string) string { return settings[key] },
		fence: connections.Fence{
			Resolver: vendortest.NewResolver().Answer(mailHost, "203.0.113.71"), Dial: fixture.Dial, Roots: fixture.Roots(),
		},
	}
}

// awaitMail waits up to 5 seconds for the first email.
func awaitMail(t *testing.T, fixture *vendortest.Mail) {
	t.Helper()
	for tries := 0; len(fixture.Deliveries()) == 0 && tries < 500; tries++ {
		select {
		case <-t.Context().Done():
		case <-time.After(10 * time.Millisecond):
		}
	}
}

// TestAC154ALiveGuardMailsTheApproverOfAnOpenedApproval wires a whole guard from its files: the email carries a link
// on the console address.
func TestAC154ALiveGuardMailsTheApproverOfAnOpenedApproval(t *testing.T) {
	fixture := vendortest.NewMail(465, vendortest.MailScript{SMTP: "implicit", IMAP: "implicit"}, mailHost)
	e, _, err := wire(t.Context(), mailingGuard(t, fixture))
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	p, decoded := plan.Decode(strings.NewReader(mailedPlan))
	_, started := e.Start(engine.StartRequest{Plan: p, Input: map[string]any{}})
	if decoded != nil || started != nil {
		t.Fatal(decoded, started)
	}
	awaitMail(t, fixture)
	sent := fixture.Deliveries()
	if len(sent) != 1 || !strings.Contains(sent[0].Data, "sara@shop.example") ||
		!strings.Contains(sent[0].Data, "https://ops.shop.example/approve/") {
		t.Fatalf("the mail server got %+v, want one email with a link on the console address", sent)
	}
}
