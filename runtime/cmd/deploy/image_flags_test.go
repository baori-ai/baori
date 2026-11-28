package main

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

const (
	seamAWS         = "aws"
	seamPushFlag    = "--push"
	seamImageFlag   = "--image"
	seamKeyFlag     = "--image-key"
	seamLocal       = "agent:local"
	seamPayloadFlag = "--image-payload"
	seamPayloadFile = "p.json"
	seamSigFile     = "p.sig"
	seamSigFlag     = "--image-signature"
	seamKeyFile     = "cosign.pub"
)

const seamImage = "123456789012.dkr.ecr.eu-west-1.amazonaws.com/agent@sha256:" +
	"0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

func TestAC1TheAgentImageFlagsParse(t *testing.T) {
	f, err := parse([]string{targetFlag, seamAWS, "--print-pin"})
	if err != nil || !f.PrintPin {
		t.Fatalf("--print-pin: %+v, %v", f, err)
	}
	f, err = parse([]string{targetFlag, seamAWS, seamPushFlag, seamLocal})
	if err != nil || f.Push != seamLocal {
		t.Fatalf("--push: %+v, %v", f, err)
	}
	f, err = parse([]string{
		targetFlag, seamAWS, seamImageFlag, seamImage, seamPayloadFlag, seamPayloadFile, seamSigFlag, seamSigFile,
		seamKeyFlag, seamKeyFile,
	})
	if err != nil || f.Image != seamImage || f.ImagePayload != seamPayloadFile || f.ImageSignature != seamSigFile ||
		f.ImageKey != seamKeyFile {
		t.Fatalf("--image: %+v, %v", f, err)
	}
}

func TestAC1AgentImageFlagsThatDoNotGoTogetherAreRefused(t *testing.T) {
	files := []string{seamPayloadFlag, seamPayloadFile, seamSigFlag, seamSigFile, seamKeyFlag, seamKeyFile}
	for _, args := range [][]string{
		{"--print-pin", seamPushFlag, seamLocal},
		append([]string{seamPushFlag, seamLocal, seamImageFlag, seamImage}, files...),
		append([]string{seamImageFlag, "repo/agent:latest"}, files...),
		{seamImageFlag, seamImage, seamPayloadFlag, seamPayloadFile},
		{seamKeyFlag, seamKeyFile},
	} {
		_, err := parse(append([]string{targetFlag, seamAWS}, args...))
		var r *refusal
		if !errors.As(err, &r) || r.code != CodeBadFlag || r.step != StepFlags {
			t.Errorf("%v gave %v, want a bad flag refusal", args, err)
		}
	}
}

func TestAC1TheResultCarriesPinAndPushedAndThePayloadBindsTheRuntimeDigest(t *testing.T) {
	data, _ := json.Marshal(Result{OK: true, Pin: "runtime@sha256:aa", Pushed: seamImage})
	if !strings.Contains(string(data), `"pin":"runtime@sha256:aa"`) || !strings.Contains(string(data), `"pushed":"`) {
		t.Fatalf("result = %s", data)
	}
	if plain, _ := json.Marshal(Result{OK: true}); strings.Contains(string(plain), "pin") ||
		strings.Contains(string(plain), "pushed") {
		t.Fatalf("an empty result names a pin or a push: %s", plain)
	}
	raw := `{"critical":{"identity":{"docker-reference":"repo/agent"},"image":{"docker-manifest-digest":"sha256:bb"},` +
		`"type":"cosign container image signature"},"optional":{"baori.runtime-digest":"sha256:aa"}}`
	var payload ImagePayload
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Critical.Identity.Reference != "repo/agent" || payload.Critical.Image.Digest != "sha256:bb" ||
		payload.Optional[RuntimeDigestKey] != "sha256:aa" {
		t.Fatalf("payload = %+v", payload)
	}
}
