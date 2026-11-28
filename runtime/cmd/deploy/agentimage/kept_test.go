package agentimage_test

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/cmd/deploy/agentimage"
	"github.com/baori-ai/baori/runtime/internal/drivers/drivertest"
	"github.com/baori-ai/baori/runtime/internal/imagesig"
)

// The target and environment the test records are for.
const (
	awsTarget       = "aws"
	prodEnvironment = "prod"
)

type keptWorld struct {
	customer, release *drivertest.Signer
}

func (w keptWorld) trust() agentimage.Trust {
	return agentimage.Trust{Customer: w.customer.Public(), Release: w.release.Public(), Repository: customerRepo}
}

func (w keptWorld) pin(t *testing.T, repository string, n int) agentimage.PinImage {
	t.Helper()
	image := w.release.Image(t, repository, drivertest.Digest(n))
	return agentimage.PinImage{
		Image: repository + "@" + image.Digest, Payload: image.Payload, Signature: image.Signature,
	}
}

func (w keptWorld) kept(t *testing.T, agent, runtime int) agentimage.Kept {
	t.Helper()
	body, err := json.Marshal(map[string]any{
		"critical": map[string]any{
			"identity": map[string]string{"docker-reference": customerRepo},
			"image":    map[string]string{"docker-manifest-digest": drivertest.Digest(agent)},
			"type":     imagesig.SimpleSigningType,
		},
		"optional": map[string]string{agentimage.RuntimeDigestKey: drivertest.Digest(runtime)},
	})
	if err != nil {
		t.Fatal(err)
	}
	return agentimage.Kept{
		Image: customerRepo + "@" + drivertest.Digest(agent), Digest: drivertest.Digest(agent),
		RuntimeDigest: drivertest.Digest(runtime), Payload: body, Signature: string(w.customer.Sign(t, body)),
		PinBundle: w.pin(t, "ghcr.io/baori-ai/runtime", runtime),
	}
}

func (w keptWorld) record(t *testing.T) agentimage.Record {
	t.Helper()
	back := drivertest.Digest(11)
	return agentimage.Record{
		Version: 1, Target: awsTarget, Environment: prodEnvironment, Live: drivertest.Digest(12), RollbackTo: &back,
		Releases: []agentimage.Kept{w.kept(t, 12, 2), w.kept(t, 11, 1)},
	}
}

func newKeptWorld(t *testing.T) keptWorld {
	t.Helper()
	return keptWorld{customer: drivertest.NewSigner(t), release: drivertest.NewSigner(t)}
}

func TestAC28AVerifiedRecordGivesTheNewestEarlierReleaseAndItsBoundRuntime(t *testing.T) {
	w := newKeptWorld(t)
	got, err := agentimage.Pick(w.record(t), w.trust())
	if err != nil || got.Image.Digest != drivertest.Digest(11) || got.Runtime != drivertest.Digest(1) {
		t.Fatalf("AC-28 a verified record gave %+v, %v", got, err)
	}
}

func TestAC28ARecordWithATamperedPartIsRefusedBeforeAnyCloudCall(t *testing.T) {
	w := newKeptWorld(t)
	other := newKeptWorld(t)
	cases := map[string]func(r *agentimage.Record){
		"the customer signature": func(r *agentimage.Record) {
			r.Releases[1].Signature = string(other.customer.Sign(t, r.Releases[1].Payload))
		},
		"the signed payload": func(r *agentimage.Record) { r.Releases[1].Payload = []byte(`{"critical":{}}`) },
		"the pin signature": func(r *agentimage.Record) {
			r.Releases[1].PinBundle = other.pin(t, "ghcr.io/baori-ai/runtime", 1)
		},
		"the bound runtime": func(r *agentimage.Record) {
			r.Releases[1].PinBundle = w.pin(t, "ghcr.io/baori-ai/runtime", 5)
		},
		"the live release": func(r *agentimage.Record) { r.Releases[0].Image = customerRepo + "@" + drivertest.Digest(40) },
		"the image name":   func(r *agentimage.Record) { r.Releases[1].Image = customerRepo + ":latest" },
		"the repository": func(r *agentimage.Record) {
			r.Releases[1].Image = "other.example/agents@" + drivertest.Digest(11)
		},
		"the pin name":   func(r *agentimage.Record) { r.Releases[1].PinBundle.Image = "ghcr.io/baori-ai/runtime:latest" },
		"the digest":     func(r *agentimage.Record) { r.Releases[1].Digest = drivertest.Digest(3) },
		"the runtime id": func(r *agentimage.Record) { r.Releases[1].RuntimeDigest = drivertest.Digest(3) },
	}
	for name, tamper := range cases {
		record := w.record(t)
		tamper(&record)
		if _, err := agentimage.Pick(record, w.trust()); !errors.Is(err, agentimage.ErrRecordUntrusted) {
			t.Errorf("AC-28 a record with tampered %s gave %v", name, err)
		}
	}
}

func TestAC28ARecordIsRefusedWithoutAReleaseKeyOrACustomerKey(t *testing.T) {
	w := newKeptWorld(t)
	for name, trust := range map[string]agentimage.Trust{
		"release key":  {Customer: w.customer.Public(), Repository: customerRepo},
		"customer key": {Release: w.release.Public(), Repository: customerRepo},
		"wrong keys":   {Customer: w.release.Public(), Release: w.customer.Public()},
	} {
		if _, err := agentimage.Pick(w.record(t), trust); !errors.Is(err, agentimage.ErrRecordUntrusted) {
			t.Errorf("AC-28 a record checked with the %s gave %v", name, err)
		}
	}
}

func TestAC29AKeptImageWhoseRuntimePredatesANonAdditiveMigrationIsRefusedWithANamedReason(t *testing.T) {
	w := newKeptWorld(t)
	record := w.record(t)
	record.Releases[0].Migration = &agentimage.Migration{Level: 4, Breaking: true}
	record.Releases[1].Migration = &agentimage.Migration{Level: 3}
	_, err := agentimage.Pick(record, w.trust())
	if !errors.Is(err, agentimage.ErrNotAdditive) || !strings.Contains(err.Error(), "never restores data") {
		t.Fatalf("AC-29 a rollback across a non-additive migration gave %v", err)
	}
	record.Releases[0].Migration = &agentimage.Migration{Level: 4}
	if _, err := agentimage.Pick(record, w.trust()); err != nil {
		t.Errorf("AC-29 an additive migration was refused: %v", err)
	}
}

func TestAC30ARecordNamingNoEarlierReleaseIsRefusedNamingTheRecovery(t *testing.T) {
	w := newKeptWorld(t)
	absent := drivertest.Digest(99)
	for name, rollbackTo := range map[string]*string{"none": nil, "unheld": &absent} {
		record := w.record(t)
		record.RollbackTo = rollbackTo
		_, err := agentimage.Pick(record, w.trust())
		if !errors.Is(err, agentimage.ErrNothingKept) || !strings.Contains(err.Error(), agentimage.Recovery) {
			t.Errorf("AC-30 a record with %s kept gave %v", name, err)
		}
	}
}

func TestAC28CheckPinnedVerifiesOneImageAgainstItsBundleBeforeAnyCloudCall(t *testing.T) {
	w := newKeptWorld(t)
	k := w.kept(t, 11, 1)
	signed, err := agentimage.Read(k.Image, signedFilesOf(t, w, k))
	if err != nil {
		t.Fatal(err)
	}
	runtime, err := agentimage.CheckPinned(signed, k.PinBundle, w.trust())
	if err != nil || runtime != drivertest.Digest(1) {
		t.Fatalf("AC-28 a verified image gave %q, %v", runtime, err)
	}
	if _, err := agentimage.CheckPinned(signed, w.pin(t, "ghcr.io/baori-ai/runtime", 6), w.trust()); !errors.Is(
		err, agentimage.ErrRuntimeMismatch) {
		t.Errorf("AC-28 a bundle for another runtime gave %v", err)
	}
}

func signedFilesOf(t *testing.T, w keptWorld, k agentimage.Kept) agentimage.Files {
	t.Helper()
	dir := t.TempDir()
	write := func(name string, data []byte) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	return agentimage.Files{
		Payload: write("p.json", k.Payload), Signature: write("p.sig", []byte(k.Signature)),
		Key: write("k.pub", w.customer.PublicPEM(t)),
	}
}

func writeRecord(t *testing.T, project, name string, body []byte) {
	t.Helper()
	dir := filepath.Join(project, agentimage.ReleasesDir)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), body, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestAC30ARecordFileIsReadFromTheReleasesFolderAndAMissingOneIsNothingKept(t *testing.T) {
	w := newKeptWorld(t)
	project := t.TempDir()
	if _, err := agentimage.ReadRecord(project, awsTarget, prodEnvironment); !errors.Is(err, agentimage.ErrNothingKept) {
		t.Fatalf("AC-30 a missing record gave %v", err)
	}
	body, err := json.Marshal(w.record(t))
	if err != nil {
		t.Fatal(err)
	}
	writeRecord(t, project, "aws-prod.json", body)
	record, err := agentimage.ReadRecord(project, awsTarget, prodEnvironment)
	if err != nil || len(record.Releases) != 2 {
		t.Fatalf("AC-30 reading the record gave %+v, %v", record, err)
	}
	if _, err := agentimage.Pick(record, w.trust()); err != nil {
		t.Errorf("AC-30 a record read from disk was refused: %v", err)
	}
}

func TestAC28AnUnreadableOrOversizedRecordFileOrBadNameIsRefused(t *testing.T) {
	project := t.TempDir()
	writeRecord(t, project, "aws-prod.json", []byte("{not json"))
	writeRecord(t, project, "aws-big.json", []byte(`{"target":"`+strings.Repeat("a", 5<<20)+`"}`))
	if err := os.Mkdir(filepath.Join(project, agentimage.ReleasesDir, "aws-dir.json"), 0o750); err != nil {
		t.Fatal(err)
	}
	for _, environment := range []string{prodEnvironment, "big", "dir"} {
		if _, err := agentimage.ReadRecord(project, awsTarget, environment); !errors.Is(err, agentimage.ErrRecordUntrusted) {
			t.Errorf("AC-28 the %s record file gave %v", environment, err)
		}
	}
	bad := [][2]string{{"../aws", prodEnvironment}, {awsTarget, "a/b"}, {"", prodEnvironment}, {awsTarget, "Prod"}}
	for _, bad := range bad {
		if _, err := agentimage.ReadRecord(project, bad[0], bad[1]); !errors.Is(err, agentimage.ErrBadRecordName) {
			t.Errorf("AC-28 the name %q gave %v", bad, err)
		}
	}
}
