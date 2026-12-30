package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/drivers/drivertest"
	"github.com/baori-ai/baori/runtime/internal/dsse"
	"github.com/baori-ai/baori/runtime/internal/egret/chain"
	"github.com/baori-ai/baori/runtime/internal/egret/location"
	"github.com/baori-ai/baori/runtime/internal/egret/policyapi"
	"github.com/baori-ai/baori/runtime/internal/egret/road"
	roadseams "github.com/baori-ai/baori/runtime/internal/egret/seams"
)

// sentUpload is what the release sender of the baori package made in its own test: the exact upload, the server it
// names, the time it was signed at, the key the image was signed with and the key of the desired state.
type sentUpload struct {
	Upload   []byte    `json:"upload"`
	Server   string    `json:"server"`
	Now      time.Time `json:"now"`
	ImageKey string    `json:"image_key"`
	Signer   struct {
		ID     string      `json:"id"`
		Scheme dsse.Scheme `json:"scheme"`
		PEM    string      `json:"pem"`
	} `json:"signer"`
}

// readSentUpload reads the upload the sender wrote, or makes one of the same form here when no file is named.
func readSentUpload(t *testing.T, path string) sentUpload {
	t.Helper()
	if path == "" {
		return madeUpload(t)
	}
	raw, err := os.ReadFile(path) //nolint:gosec // the path is given by the test that wrote the file
	var sent sentUpload
	if err == nil {
		err = json.Unmarshal(raw, &sent)
	}
	if err != nil {
		t.Fatal(err)
	}
	return sent
}

func madeUpload(t *testing.T) sentUpload {
	t.Helper()
	r := newKeyRig(t)
	der, err := base64.StdEncoding.DecodeString(r.one.spki)
	if err != nil {
		t.Fatal(err)
	}
	made := sentUpload{
		Upload: r.upload(t, 1), Server: r.server, Now: testNow(), ImageKey: string(r.signer.PublicPEM(t)),
	}
	made.Signer.ID, made.Signer.Scheme = r.one.id, dsse.SchemeECDSAP256SHA256
	made.Signer.PEM = string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}))
	return made
}

// signers verifies a desired state under the one key the sender signed with.
func (s sentUpload) signers(t *testing.T) roadseams.PolicySigners {
	t.Helper()
	key, err := dsse.KeyFromPEM(s.Signer.ID, s.Signer.Scheme, []byte(s.Signer.PEM))
	if err != nil {
		t.Fatal(err)
	}
	keys, err := dsse.NewKeySet(key)
	if err != nil {
		t.Fatal(err)
	}
	return func(_ context.Context, bundle []byte, pt dsse.PayloadType) (roadseams.SignedBy, error) {
		_, ids, err := dsse.VerifyBundle(bundle, keys, string(pt))
		return roadseams.SignedBy{KeyIDs: ids, Kind: roadseams.SignerTestKey}, err
	}
}

// The test packages/baori/test/cli-release-send-gate.test.ts runs this one over the upload it had the real sender make,
// named in BAORI_SENT_UPLOAD; on its own it makes one of the same form. The road, the gate and the AWS driver are the
// connector's own; the policy check and the release gate are left out, as the sender's project has a policy of its own.
//
// @obligation AC-51
func TestAC51TheUploadTheSenderMadePassesTheRealDriversImageCheck(t *testing.T) {
	sent := readSentUpload(t, os.Getenv("BAORI_SENT_UPLOAD"))
	for _, c := range []struct {
		name, key string
		status    int
		updates   int
	}{
		{"another key", string(drivertest.NewSigner(t).PublicPEM(t)), http.StatusConflict, 0},
		{"the key it was signed with", sent.ImageKey, http.StatusCreated, 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := newKeyRig(t)
			w, on, err := r.started(t, c.key)
			if err != nil {
				t.Fatal(err)
			}
			options := w.deployOptions(on, nil, w.locationOptions(on, policyapi.Signers(on.chain.policies)))
			options.Pipeline.ReleaseGate, options.Pipeline.PolicyCheck = nil, nil
			options.Road = func(runner roadseams.DesiredRunner, check roadseams.DesiredCheck) http.Handler {
				return road.NewDesiredHandler(road.DesiredOptions{
					Signers: sent.signers(t), Runner: runner, Check: check, Limiter: chain.NewLimiter(w.clock),
					Server: func() string { return sent.Server }, Now: func() time.Time { return sent.Now },
				})
			}
			mux := http.NewServeMux()
			mux.Handle(chain.LocationDeployPattern, location.NewDeployHandler(options))
			server := httptest.NewServer(mux)
			defer server.Close()
			got := sendTo(t, server.URL, http.MethodPut, deployPath, map[string]string{typeHeader: desiredType}, sent.Upload)
			if got.status != c.status || len(r.cloud.seen(gateRepository+"@sha256:")) != c.updates {
				t.Fatalf("AC-51 the deploy answered %d %s after %v", got.status, got.body, r.cloud.seen(""))
			}
		})
	}
}
