package location

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/contract"
	"github.com/baori-ai/baori/runtime/internal/drivers"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/imagesig"
)

const (
	egretKey       = "egret"
	egretNext      = "egret-next"
	operationsPath = locations + place + "/operations"
	plantedSecret  = "planted-driver-secret"
	berlin         = "berlin"
)

// cloud is the driver of the operations tests: it keeps each call by name, and fails or hangs when told to.
type cloud struct {
	drivers.Driver
	mu    sync.Mutex
	calls []string
	fail  bool
	hang  chan struct{}
	half  drivers.StopHalves
	pins  contract.PinnedRuns
	// lacks is a right the cloud refuses the setting of the sleep for.
	lacks string
	// issued is when the release the driver was asked for was signed, and old refuses it as older than the stop.
	issued time.Time
	old    bool
	// waiting is what a removal is refused with.
	waiting error
	// unnamed is why the kept parts cannot be named.
	unnamed error
	// guard keeps how long run folders stay, as the environment's own guard does.
	guard func(ctx context.Context, days int, asked drivers.Asked) (drivers.FolderDays, error)
	// choose does a person's choice for waiting runs, as the environment's own guard does.
	choose func(ctx context.Context, choice drivers.PinChoice, asked drivers.Asked) (drivers.PinsChosen, error)
}

func (d *cloud) ChoosePins(
	ctx context.Context, _ drivers.EnvironmentRef, choice drivers.PinChoice, asked drivers.Asked,
) (drivers.PinsChosen, error) {
	return d.choose(ctx, choice, asked)
}

func (d *cloud) KeepRunFolders(ctx context.Context, _ drivers.EnvironmentRef, days int, asked drivers.Asked) (
	drivers.FolderDays, error,
) {
	return d.guard(ctx, days, asked)
}

func (d *cloud) Remove(ctx context.Context, ref drivers.EnvironmentRef) (drivers.Removed, error) {
	if d.waiting != nil {
		return drivers.Removed{}, d.waiting
	}
	return drivers.Removed{
		KeptData: []drivers.Item{{Kind: "s3", ID: "arn:aws:s3:::" + ref.ID}},
	}, d.did(ctx, "remove", ref)
}

func (d *cloud) KeptParts(_ context.Context, ref drivers.EnvironmentRef) ([]drivers.Part, error) {
	return []drivers.Part{{Kind: "bucket", Name: ref.ID}, {Kind: "queue", Name: "arn:aws:sqs:" + ref.ID}}, d.unnamed
}

func (d *cloud) did(ctx context.Context, name string, ref drivers.EnvironmentRef) error {
	d.mu.Lock()
	d.calls = append(d.calls, name+" "+ref.ID)
	fail, hang := d.fail, d.hang
	d.fail = false
	d.mu.Unlock()
	if hang != nil {
		<-hang
		return ctx.Err()
	}
	if fail {
		return errors.New("lambda refused arn:aws:lambda:eu-west-1:123456789012 with " + plantedSecret)
	}
	return nil
}

func (d *cloud) made() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]string(nil), d.calls...)
}

func (d *cloud) SetSleep(ctx context.Context, ref drivers.EnvironmentRef, mode string) error {
	if d.lacks != "" {
		return &drivers.MissingRightError{Right: d.lacks, Err: errors.New(plantedSecret)}
	}
	return d.did(ctx, mode, ref)
}

func (d *cloud) WakeDatabase(ctx context.Context, ref drivers.EnvironmentRef) (string, error) {
	return drivers.DatabaseWaking, d.did(ctx, "wake", ref)
}

func (d *cloud) ReadPins(ctx context.Context, ref drivers.EnvironmentRef) (contract.PinnedRuns, error) {
	return d.pins, d.did(ctx, "pins", ref)
}

func (d *cloud) RaiseStop(ctx context.Context, ref drivers.EnvironmentRef, _ drivers.Asked) (
	drivers.StopHalves, error,
) {
	if d.half != (drivers.StopHalves{}) {
		return d.half, d.did(ctx, "raise", ref)
	}
	return drivers.StopHalves{Flag: drivers.FlagRaised, Capacity: drivers.CapacityLowered}, d.did(ctx, "raise", ref)
}

func (d *cloud) ReleaseStop(ctx context.Context, ref drivers.EnvironmentRef, asked drivers.Asked) (
	drivers.StopHalves, error,
) {
	if d.issued = asked.Issued; d.old {
		return drivers.StopHalves{}, drivers.ErrOldRelease
	}
	return drivers.StopHalves{Flag: drivers.FlagCleared, Capacity: drivers.CapacityRestored}, d.did(ctx, "release", ref)
}

func (d *cloud) Deploy(ctx context.Context, ref drivers.EnvironmentRef, _ drivers.ImageRef) (drivers.Release, error) {
	return drivers.Release{}, errors.Join(imagesig.ErrNoKey, d.did(ctx, "deploy", ref))
}

// opsRig is the operations route over one folder, with staging and production attached and Egret's gate key pinned.
type opsRig struct {
	w       world
	cloud   *cloud
	audit   *bytes.Buffer
	dir     string
	now     time.Time
	options OperationsOptions
	route   http.Handler
	count   int
}

func newOpsRig(t *testing.T) *opsRig {
	t.Helper()
	w := newWorld(t)
	w.keys[egretKey] = newKey(t, egretKey, []string{chain.ScopeStrict}, false)
	w.keys[egretNext] = newKey(t, egretNext, []string{chain.ScopeStrict}, false)
	r := &opsRig{w: w, cloud: &cloud{}, audit: &bytes.Buffer{}, dir: t.TempDir(), now: now}
	attached := &AttachedFiles{Dir: r.dir}
	for _, name := range []string{staging, Production} {
		r.attach(t, place, name, "baori-env-"+name)
	}
	r.options = OperationsOptions{
		Options: Options{
			Signers: w.signers, Attached: attached, Nonces: &NonceFiles{Dir: r.dir}, Audit: &AuditLog{W: r.audit},
			DriverFor: func(context.Context, Place) (drivers.Driver, error) { return r.cloud, nil },
			Now:       func() time.Time { return r.now },
		},
		Egret: r.pins(t, egretKey), Server: func() string { return server }, Dir: r.dir,
	}
	r.start()
	return r
}

// start mounts the route again over the same folder, as a restarted connector does.
func (r *opsRig) start() { r.route = NewOperationsHandler(r.options) }

func (r *opsRig) attach(t *testing.T, location, environment, id string) {
	t.Helper()
	if err := (&AttachedFiles{Dir: r.dir}).Mark(location, environment, Attachment{
		Account: "123456789012", Region: roleRegion, LocationID: "123456789012:" + roleRegion, EnvironmentID: id,
		Production: new(environment == Production),
	}); err != nil {
		t.Fatal(err)
	}
}

// pins are the gate keys this server trusts.
func (r *opsRig) pins(t *testing.T, names ...string) GateKeys {
	t.Helper()
	var keys []dsse.Key
	for _, name := range names {
		entry := r.w.keys[name].entry
		public, err := PolicyKey(entry)
		if err != nil {
			t.Fatal(err)
		}
		keys = append(keys, dsse.Key{ID: string(entry.KeyID), Scheme: dsse.SchemeECDSAP256SHA256, Public: public})
	}
	pinned, err := NewGateKeys(keys...)
	if err != nil {
		t.Fatal(err)
	}
	return pinned
}

// ask is a gate request for an operation on staging with a nonce and an idempotency key of its own.
func (r *opsRig) ask(operation string, change ...func(map[string]any)) map[string]any {
	r.count++
	n := strconv.Itoa(r.count)
	doc := map[string]any{
		"operation": operation, "server": server, "location": place, "environment": staging,
		"idempotency_key": "wish-0123456789-" + n, "nonce": "Zx8q2v7mF0xYp3LkT9wZb-" + n,
		"issued_at": r.now.Format(time.RFC3339), "expires_at": r.now.Add(300 * time.Second).Format(time.RFC3339),
		"contract_version": "1",
	}
	switch operation {
	case OpSleepSet:
		doc["values"] = map[string]any{"mode": drivers.SleepPause}
	case OpLifecycleSet:
		doc["values"] = map[string]any{"run_folder_days": 20}
	case OpPinnedChoose:
		doc["values"] = map[string]any{"release_digest": release(1), "choice": "keep"}
	case OpAccessEnd, OpAccessRestore:
		delete(doc, "environment")
	}
	for _, one := range change {
		one(doc)
	}
	return doc
}

func with(name string, value any) func(map[string]any) {
	return func(doc map[string]any) { doc[name] = value }
}

func mode(value string) func(map[string]any) { return with("values", map[string]any{"mode": value}) }

func (w world) gateBundle(t *testing.T, key string, doc any) []byte {
	t.Helper()
	payload, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	envelope, err := w.keys[key].signer.Sign(dsse.PayloadTypeGateRequest, payload)
	if err != nil {
		t.Fatal(err)
	}
	return wrap(envelope)
}

func (r *opsRig) post(t *testing.T, path, media string, body []byte) sent {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, path, bytes.NewReader(body))
	req.Header.Set("Content-Type", media)
	w := httptest.NewRecorder()
	mux := http.NewServeMux()
	mux.Handle(chain.LocationOperationsPattern, r.route)
	mux.ServeHTTP(w, req)
	raw, _ := io.ReadAll(w.Body)
	var refusal struct {
		Code string `json:"code"`
	}
	_ = json.Unmarshal(raw, &refusal)
	return sent{status: w.Code, raw: raw, header: w.Header(), code: refusal.Code}
}

// send posts a request signed with a key.
func (r *opsRig) send(t *testing.T, key string, doc map[string]any) sent {
	t.Helper()
	return r.post(t, operationsPath, dsse.BundleMediaType, r.w.gateBundle(t, key, doc))
}

// good is the answer of a request that went well, which must fit the contract.
func (s sent) good(t *testing.T) contract.GateUploadOperationAnswer {
	t.Helper()
	s.is(t, http.StatusOK, "")
	var answer contract.GateUploadOperationAnswer
	if err := json.Unmarshal(s.raw, &answer); err != nil {
		t.Fatal(err)
	}
	checker, err := contract.New(contract.Writer)
	if err == nil {
		err = checker.CheckBytes("gate-upload", "OperationAnswer", s.raw)
	}
	if err != nil {
		t.Fatalf("the answer %s does not fit the contract: %v", s.raw, err)
	}
	return answer
}

// lines are the audit lines so far.
func (r *opsRig) lines(t *testing.T) []OperationRecord {
	t.Helper()
	var out []OperationRecord
	for line := range strings.Lines(r.audit.String()) {
		var record OperationRecord
		if err := json.Unmarshal([]byte(line), &record); err != nil {
			t.Fatal(err)
		}
		out = append(out, record)
	}
	return out
}

// called fails unless the driver was called exactly so.
func (r *opsRig) called(t *testing.T, want ...string) {
	t.Helper()
	if got := strings.Join(r.cloud.made(), ", "); got != strings.Join(want, ", ") {
		t.Fatalf("the driver was called %q, want %q", got, strings.Join(want, ", "))
	}
}
