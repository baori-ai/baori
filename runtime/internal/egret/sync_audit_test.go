package egret

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/cryptojob"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/wakes"
)

// auditSink records the batches the connector hands it, signs each with the signer it is given and answers fixed
// values.
type auditSink struct {
	batches   []string
	signed    [][]byte
	signErr   error
	answer    *AuditConfirmation
	asleepAt  int64
	versionOf int
}

func (s *auditSink) Take(_ context.Context, batch json.RawMessage, sign AuditSigner) {
	s.batches = append(s.batches, string(batch))
	signature, err := sign([]byte("confirmation bytes"))
	s.signed, s.signErr = append(s.signed, signature), err
}

func (s *auditSink) Confirmation() *AuditConfirmation { return s.answer }
func (s *auditSink) AsleepAt() int64                  { return s.asleepAt }
func (s *auditSink) SettingsSchemaVersion() int       { return s.versionOf }

const (
	auditCompany = "01m89htrxp29v1q0swgp814fr5"
	auditBatch   = `{"contract_version":"egret.audit.batch.v1","answer":"empty","company":"` + auditCompany +
		`","first_sequence":null,"last_sequence":null,"settings_version":1,"events":[]}`
)

func keyedConnector(t *testing.T, rt *recordingTransport) (*Connector, cryptojob.PrivateKey) {
	t.Helper()
	key := requestKey(t)
	client, err := NewClient("https://egret.example", key, fixedClock{now: time.Unix(1000, 0)},
		&http.Client{Transport: rt}, nonceSource())
	if err != nil {
		t.Fatalf("building the client: %v", err)
	}
	return NewConnector(client, &MemoryStore{}, fixedClock{now: time.Unix(1000, 0)}, wakes.Inside{}, noSpread()), key
}

func confirmed() *AuditConfirmation {
	return &AuditConfirmation{
		ContractVersion: AuditBatchVersion, Company: auditCompany, LastSequence: 2,
		LastHash: strings.Repeat("ab", 32), Signature: "c2ln",
	}
}

// @obligation AC-18
// TestAC18ADeliveredSyncHandsTheAuditBatchToTheSinkSignedWithTheServerKey hands the reply's batch over as it came,
// once, with a signer that signs with the server key every sync call is signed with, and the next report carries the
// sink's confirmation in observed state and in the sync report.
func TestAC18ADeliveredSyncHandsTheAuditBatchToTheSinkSignedWithTheServerKey(t *testing.T) {
	rt := &recordingTransport{replies: []string{`{"contract_version":"1","audit":` + auditBatch + `}`, bareReply}}
	conn, key := keyedConnector(t, rt)
	sink := &auditSink{}
	conn.SetAudit(sink)
	for range 2 {
		if _, _, err := conn.Sync(context.Background(), okReport()); err != nil {
			t.Fatalf("the sync failed: %v", err)
		}
		sink.answer = confirmed()
	}
	if len(sink.batches) != 1 || sink.batches[0] != auditBatch || sink.signErr != nil {
		t.Fatalf("the sink was given %v (%v), want the one batch once", sink.batches, sink.signErr)
	}
	sig := cryptojob.Signature{KeyID: key.ID(), Value: sink.signed[0]}
	if err := cryptojob.VerifyRequest(key.Public(), []byte("confirmation bytes"), sig); err != nil {
		t.Fatalf("the confirmation was not signed with the server key: %v", err)
	}
	body := syncBodyOf(t, rt.bodies[1])
	if *body.Observed.AuditConfirmation != *confirmed() || *body.Report.AuditConfirmation != *confirmed() {
		t.Fatalf("the next report carried %+v and %+v", body.Observed.AuditConfirmation, body.Report.AuditConfirmation)
	}
}

// @obligation AC-19
// TestAC19ARefusedBatchIsReportedAndTheConnectorKeepsSyncing carries the refusal code on the next report while the
// sync is delivered and waits the normal interval, never a backoff or a sleep; a batch on a failed sync is not taken.
func TestAC19ARefusedBatchIsReportedAndTheConnectorKeepsSyncing(t *testing.T) {
	refused := &AuditConfirmation{ContractVersion: AuditBatchVersion, Company: auditCompany, Refused: "audit-chain-broken"}
	rt := &recordingTransport{replies: []string{`{"contract_version":"1","audit":` + auditBatch + `}`, bareReply}}
	conn, _ := keyedConnector(t, rt)
	conn.SetAudit(&auditSink{answer: refused})
	for range 2 {
		_, wait, err := conn.Sync(context.Background(), okReport())
		if err != nil || conn.Outcome() != OutcomeDelivered || wait != time.Minute {
			t.Fatalf("a refused batch gave %v, outcome %v, wait %s", err, conn.Outcome(), wait)
		}
	}
	if body := syncBodyOf(t, rt.bodies[1]); body.Report.AuditConfirmation.Refused != "audit-chain-broken" {
		t.Fatalf("the report carried %+v, want the refusal code", body.Report.AuditConfirmation)
	}
	failed, _ := keyedConnector(t, &recordingTransport{
		replies: []string{`{"contract_version":"1","audit":` + auditBatch + `}`}, statuses: []int{500},
	})
	sink := &auditSink{}
	failed.SetAudit(sink)
	if _, _, err := failed.Sync(context.Background(), okReport()); !errors.Is(err, ErrBackoff) || len(sink.batches) != 0 {
		t.Fatalf("a failed sync gave %v and handed over %v", err, sink.batches)
	}
}

// @obligation AC-20
// TestAC20TheReportCarriesTheSleepNoticeAndTheSettingsVersion puts asleep_at and settings_schema_version on observed
// state and the sync report with the other asks blocks, and leaves both out when the sink has none, as with
// BAORI_EGRET_SETTINGS_DATABASE_URL unset; a connector with no sink carries no audit answer at all.
func TestAC20TheReportCarriesTheSleepNoticeAndTheSettingsVersion(t *testing.T) {
	rt := &recordingTransport{}
	conn, _ := keyedConnector(t, rt)
	conn.SetAudit(&auditSink{asleepAt: 1700, versionOf: 3})
	report := okReport()
	report.RefusedReleases = []RefusedRelease{{
		Release: "sha256:" + strings.Repeat("a", 64), Environment: "p",
		Code: "release-refused", At: 5,
	}}
	if _, _, err := conn.Sync(context.Background(), report); err != nil {
		t.Fatalf("the sync failed: %v", err)
	}
	body := syncBodyOf(t, rt.bodies[0])
	if slices.Contains([]bool{
		body.Observed.AsleepAt != 1700, body.Report.AsleepAt != 1700,
		body.Observed.SettingsSchemaVersion != 3, body.Report.SettingsSchemaVersion != 3,
		len(body.Report.RefusedReleases) != 1,
	}, true) {
		t.Fatalf("the report carried %+v and %+v", body.Observed, body.Report)
	}
	for _, sink := range []AuditSink{&auditSink{}, nil} {
		bare := &recordingTransport{}
		quiet, _ := keyedConnector(t, bare)
		quiet.SetAudit(sink)
		if _, _, err := quiet.Sync(context.Background(), okReport()); err != nil {
			t.Fatalf("the sync failed: %v", err)
		}
		payload := payloadOf(t, bare.bodies[0])
		for _, field := range []string{"settings_schema_version", "asleep_at", "audit_confirmation"} {
			if strings.Contains(payload, field) {
				t.Fatalf("an unset %s was sent: %s", field, payload)
			}
		}
	}
}

// @obligation AC-18
// TestAC18AConnectorWithNoServerKeySignsNothing refuses to sign a confirmation without the server key.
func TestAC18AConnectorWithNoServerKeySignsNothing(t *testing.T) {
	conn := &Connector{client: &Client{signer: otherSigner{}}}
	if _, err := conn.signAudit([]byte("x")); err == nil {
		t.Fatalf("a confirmation was signed with no server key")
	}
}

type otherSigner struct{}

func (otherSigner) KeyID() string                                 { return "other" }
func (otherSigner) Sign(dsse.PayloadType, []byte) ([]byte, error) { return nil, nil }

func payloadOf(t *testing.T, raw []byte) string {
	t.Helper()
	var envelope dsse.Envelope
	if err := json.Unmarshal(raw, &envelope); err != nil {
		t.Fatalf("the sync call is not an envelope: %v", err)
	}
	payload, _ := base64.StdEncoding.DecodeString(envelope.Payload)
	return string(payload)
}
