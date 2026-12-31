package mailconfirm_test

import (
	"encoding/base64"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	guardclock "github.com/baori-ai/baori/runtime/cmd/guard/clock"
	"github.com/baori-ai/baori/runtime/cmd/guard/framewire"
	"github.com/baori-ai/baori/runtime/internal/approvers"
	"github.com/baori-ai/baori/runtime/internal/channels"
	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/connector"
	"github.com/baori-ai/baori/runtime/internal/connector/mail"
	"github.com/baori-ai/baori/runtime/internal/connector/vendortest"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/events"
	"github.com/baori-ai/baori/runtime/internal/mailconfirm"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/server"
	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/memory"
	"github.com/baori-ai/baori/runtime/internal/worker/workertest"
)

const (
	mailHost   = "mail.example.com"
	mailSender = "agents@shop.example"
	mailPlan   = `{"plan":1,"agent":"refund","version":"1.0.0","input":{},"steps":[` +
		`{"id":"approval","kind":"approval","approvers":["support-lead"],"title":"Refund order 1042 to Nadia",` +
		`"via":{"mail":true}}]}`
	mailPeople = `{"format":1,"people":{` +
		`"sara":{"roles":["support-lead"],"channels":{},"emails":{"mail":"sara@shop.example"}},` +
		`"omar":{"roles":["finance"],"channels":{},"emails":{"mail":"omar@shop.example"}},` +
		`"maya":{"roles":["support-lead"],"channels":{}}}}`
)

// mailTable is one mail connection with a fixed sending address, on the fake mail server.
func mailTable() *connections.Table {
	at := func(port int) connections.Endpoint {
		return connections.Endpoint{Host: mailHost, Port: port, TLS: connections.TLSImplicit}
	}
	return &connections.Table{Format: connections.Format, Connections: map[string]connections.Connection{"mail": {
		Driver: "email", Hosts: []string{mailHost}, Mail: &connections.Mail{SMTP: at(465), IMAP: at(993), From: mailSender},
		Env: []connections.EnvKey{{Setting: "username", Key: "MAIL_USER"}, {Setting: "password", Key: "MAIL_PASS"}},
	}}}
}

// mailEnv is the guard's environment: the mail sign-in, the link key and the name of the environment.
func mailEnv() func(string) string {
	settings := map[string]string{
		"MAIL_USER": "desk", "MAIL_PASS": "fixture-pass", framewire.PeersEnvironment: "production",
		framewire.MailLinkKey: base64.StdEncoding.EncodeToString([]byte(strings.Repeat("m", mailconfirm.KeySize))),
	}
	return func(key string) string { return settings[key] }
}

// mailRig is the engine and API of a live guard whose approval emails and confirm page come from the guard's own
// wiring, with a fake mail server behind the mail connection.
type mailRig struct {
	realRig
	server *vendortest.Mail
	mails  interface{ Wait() }
}

// mailFiles gives the approvers file and the compiled tools of the mail connection.
func mailFiles(t *testing.T) (approvers.File, *connections.Tools) {
	t.Helper()
	people := filepath.Join(t.TempDir(), "approvers.json")
	if err := os.WriteFile(people, []byte(mailPeople), 0o600); err != nil {
		t.Fatal(err)
	}
	tools, err := connections.LoadTools("../connector/testdata/email-tools.json")
	if err != nil {
		t.Fatal(err)
	}
	return approvers.File{Path: people}, tools
}

func newMailRig(t *testing.T) *mailRig {
	t.Helper()
	directory, tools := mailFiles(t)
	fixture := vendortest.NewMail(465, vendortest.MailScript{SMTP: "implicit", IMAP: "implicit"}, mailHost)
	env := mailEnv()
	table, held, hub := mailTable(), memory.New(), events.NewHub()
	logger := slog.New(slog.DiscardHandler)
	live := &connector.Live{Mail: &mail.Executor{Tools: tools, Source: connector.Source{
		Table: table, Env: env, Logger: logger, Fence: connections.Fence{
			Resolver: vendortest.NewResolver().Answer(mailHost, "203.0.113.71"), Dial: fixture.Dial, Roots: fixture.Roots(),
		},
	}}}
	web := httptest.NewUnstartedServer(nil)
	address := "http://" + web.Listener.Addr().String()
	told := framewire.ApprovalMail(channels.New(channels.Options{
		Store: held, Console: address, Clock: guardclock.Guard(), Logger: logger, Env: env,
	}), framewire.Letters{
		Connector: live, Connections: table, Tools: tools, People: directory, Env: env, Now: time.Now,
		Runtime: address, Logger: logger,
	})
	e := engine.New(engine.Options{
		Store: held, Worker: workertest.New(), Hub: hub, Logger: logger, Mode: engine.ModeLive, Connections: table,
		Tools: tools, Connector: live, Approvers: directory, Channels: told,
	})
	t.Cleanup(e.Close)
	page, err := framewire.Build(framewire.Inputs{
		Env: env, Now: time.Now, Logger: logger, Store: held, Hub: hub, Answers: e, People: directory,
	})
	if err != nil {
		t.Fatal(err)
	}
	api := server.New(server.Options{Engine: e, Store: held, Hub: hub, Logger: logger})
	page.Mount(api)
	web.Config.Handler = api.Handler()
	web.Start()
	t.Cleanup(web.Close)
	waits, mailsOut := told.(interface{ Wait() })
	if !mailsOut {
		t.Fatal("a live guard with the link key and a mail connection sends no approval emails")
	}
	return &mailRig{realRig: realRig{t: t, store: held, engine: e, url: address}, server: fixture, mails: waits}
}

func (r *mailRig) start() {
	r.t.Helper()
	p, err := plan.Decode(strings.NewReader(mailPlan))
	if err != nil {
		r.t.Fatal(err)
	}
	if r.runID, err = r.engine.Start(engine.StartRequest{Plan: p, Input: map[string]any{}}); err != nil {
		r.t.Fatal(err)
	}
	r.engine.Wait()
	r.mails.Wait()
	r.server.Wait()
}

func TestAC154AnOpenedApprovalSendsOneEmailWhoseFirstSubmitAnswersAndSecondRecordsNothing(t *testing.T) {
	r := newMailRig(t)
	r.start()
	link := r.emailed()
	expectText(t, r.press(link), http.StatusOK, "Done. You approved Refund order 1042 to Nadia for run "+r.runID+".")
	if via := r.answered(); len(via) != 1 || via[0] != mailconfirm.Via {
		t.Fatalf("the run has answers through %v, want one through email", via)
	}
	if run, _, err := r.store.LoadRun(r.runID); err != nil || run.Status != store.RunCompleted {
		t.Fatalf("the run is %q (%v), want it gone on to its end", run.Status, err)
	}
	expectText(t, r.press(link), http.StatusOK, "Already answered by sara")
	r.mails.Wait()
	r.server.Wait()
	if via := r.answered(); len(via) != 1 || len(r.server.Deliveries()) != 1 {
		t.Fatalf("a second submit left %d answers and %d emails, want one of each", len(via), len(r.server.Deliveries()))
	}
}

// emailed is the link of the one email the fake mail server got, which holds no word of the approval itself.
func (r *mailRig) emailed() string {
	r.t.Helper()
	t := r.t
	sent := r.server.Deliveries()
	if len(sent) != 1 || !strings.Contains(sent[0].Data, "To: sara@shop.example") ||
		!strings.Contains(sent[0].Data, "From: "+mailSender) {
		t.Fatalf("the mail server got %+v, want one email to the one approver with an address", sent)
	}
	text := strings.ReplaceAll(sent[0].Data, "\r\n", "\n")
	body := strings.ReplaceAll(strings.ReplaceAll(text, "=\n", ""), "=3D", "=")
	for _, detail := range []string{"Refund order", "Nadia", "1042"} {
		if strings.Contains(body, detail) {
			t.Errorf("the email holds the business detail %q:\n%s", detail, body)
		}
	}
	start := strings.Index(body, r.url+mailconfirm.Prefix)
	if start < 0 {
		t.Fatalf("the email holds no link on the runtime's own address:\n%s", body)
	}
	link, _, _ := strings.Cut(body[start:], "\n")
	return strings.TrimSpace(link)
}
