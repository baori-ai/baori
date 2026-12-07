package keyless

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"math/big"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/sigstore/sigstore-go/pkg/fulcio/certificate"

	"github.com/baori-ai/baori/runtime/internal/dsse"
)

// The fixture CircleCI organisation, project and pipeline definition, and the Buildkite organisation and pipeline.
const (
	circleIssuer  = "https://oidc.circleci.com/org/0b8f2d6a-1c3e-4f5a-9b7c-2d4e6f8a0b1c"
	circleSubject = "https://circleci.com/api/v2/projects/6c1a2b3d-4e5f-4a7b-8c9d-0e1f2a3b4c5d/" +
		"pipeline-definitions/9d8c7b6a-5f4e-4d3c-8b2a-1f0e9d8c7b6a"
	buildkiteSubject = "https://buildkite.com/acme/refund-helper"
	githubIssuer     = "https://token.actions.githubusercontent.com"
	githubSubject    = "https://github.com/acme/shop/.github/workflows/release.yml@refs/heads/main"
	oidIssuerV2      = "1.3.6.1.4.1.57264.1.8"
	oidRunInvocation = "1.3.6.1.4.1.57264.1.21"
	oidSourceDigest  = "1.3.6.1.4.1.57264.1.13"
)

// fulcioShaped is a certificate shaped as Fulcio issues it: the subject as a URI SAN and each claim as a Fulcio
// extension holding a DER UTF8String, the issuer under 1.8. It reads through the same claimsOf and sigstore-go
// summary as a verified bundle's leaf.
func fulcioShaped(t *testing.T, issuer, subject string, claims map[string]string) signerOf {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	san, err := url.Parse(subject)
	if err != nil {
		t.Fatal(err)
	}
	all := map[string]string{oidIssuerV2: issuer}
	for oid, value := range claims {
		all[oid] = value
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{}, URIs: []*url.URL{san},
		NotBefore: time.Unix(0, 0), NotAfter: time.Unix(0, 0).Add(10 * time.Minute),
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageCodeSigning},
	}
	for oid, value := range all {
		der, err := asn1.MarshalWithParams(value, "utf8")
		if err != nil {
			t.Fatal(err)
		}
		template.ExtraExtensions = append(template.ExtraExtensions, pkix.Extension{Id: oidOf(t, oid), Value: der})
	}
	raw, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(raw)
	if err != nil {
		t.Fatal(err)
	}
	summary, err := certificate.SummarizeCertificate(cert)
	if err != nil {
		t.Fatalf("summarising the certificate: %v", err)
	}
	return signerOf{summary: summary, claims: claimsOf(cert)}
}

func oidOf(t *testing.T, dotted string) asn1.ObjectIdentifier {
	t.Helper()
	var oid asn1.ObjectIdentifier
	for _, part := range strings.Split(dotted, ".") {
		n, err := strconv.Atoi(part)
		if err != nil {
			t.Fatal(err)
		}
		oid = append(oid, n)
	}
	return oid
}

// circleCICert carries what Fulcio's circleci-job template writes: the per-organisation issuer, the subject and Build
// Signer URI of the project's pipeline definition, the run invocation URI. No 1.15 or 1.17.
func circleCICert(t *testing.T, issuer string) signerOf {
	t.Helper()
	return fulcioShaped(t, issuer, circleSubject, map[string]string{
		oidBuildSignerURI: circleSubject,
		oidRunInvocation:  "https://app.circleci.com/workflow/w-1/job/j-1",
	})
}

// buildkiteCert carries what Fulcio's buildkite-job template writes: the Buildkite issuer, the subject of the
// organisation and pipeline, the run invocation URI and the commit. No 1.9, 1.15 or 1.17.
func buildkiteCert(t *testing.T, subject string) signerOf {
	t.Helper()
	return fulcioShaped(t, issuerBuildkite, subject, map[string]string{
		oidRunInvocation: subject + "/builds/7#job-1",
		oidSourceDigest:  "0123456789abcdef0123456789abcdef01234567",
	})
}

func circlePin() Identity {
	return Identity{
		Issuer: circleIssuer, SubjectURI: circleSubject, Claims: map[string]string{oidBuildSignerURI: circleSubject},
		SubjectPinsIDs: true,
	}
}

func buildkitePin() Identity {
	return Identity{
		Issuer: issuerBuildkite, SubjectURI: buildkiteSubject, Claims: map[string]string{},
		SubjectPinsIDs: true,
	}
}

// @obligation AC-62
// TestAC62CircleCIAndBuildkiteCertificatesMatchOnExactIssuerAndSubject proves a CircleCI or Buildkite certificate,
// which Fulcio issues with no 1.15 or 1.17, matches a pin that sets SubjectPinsIDs on its exact issuer and subject,
// and that another organisation's issuer, another subject or a wildcard never matches.
func TestAC62CircleCIAndBuildkiteCertificatesMatchOnExactIssuerAndSubject(t *testing.T) {
	for name, c := range ciProviderCases(t) {
		if got := matchIdentity(c.pin, c.signer); got != c.want {
			t.Errorf("AC-62 %s: got %q, want %q", name, got, c.want)
		}
	}
}

// @obligation AC-62
// TestAC62AGitHubCertificateWithoutIdsStaysNameOnly proves SubjectPinsIDs changes nothing for GitHub or GitLab: a
// GitHub certificate without 1.15 and 1.17, or a pin without them, is identity-name-only even when the pin sets it.
func TestAC62AGitHubCertificateWithoutIdsStaysNameOnly(t *testing.T) {
	noIDs := fulcioShaped(t, githubIssuer, githubSubject, map[string]string{oidBuildSignerURI: githubSubject})
	withIDs := fulcioShaped(t, githubIssuer, githubSubject, map[string]string{
		oidBuildSignerURI: githubSubject, SourceRepositoryIdentifier: "11", SourceRepositoryOwnerIdentifier: "22",
	})
	gitlab := fulcioShaped(t, "https://gitlab.com", "https://gitlab.com/acme/shop//.gitlab-ci.yml@refs/heads/main", nil)
	ids := map[string]string{SourceRepositoryIdentifier: "11", SourceRepositoryOwnerIdentifier: "22"}
	cases := map[string]struct {
		pin    Identity
		signer signerOf
		want   dsse.Code
	}{
		"GitHub pin names ids, cert lacks them": {
			Identity{Issuer: githubIssuer, SubjectURI: githubSubject, Claims: ids}, noIDs, dsse.CodeIdentityNameOnly,
		},
		"GitHub pin sets the flag, no ids": {
			Identity{Issuer: githubIssuer, SubjectURI: githubSubject, Claims: map[string]string{}, SubjectPinsIDs: true},
			noIDs, dsse.CodeIdentityNameOnly,
		},
		"GitHub pin sets the flag, 1.9 = subject": {
			Identity{
				Issuer: githubIssuer, SubjectURI: githubSubject, SubjectPinsIDs: true,
				Claims: map[string]string{oidBuildSignerURI: githubSubject},
			}, withIDs, dsse.CodeIdentityNameOnly,
		},
		"GitLab pin sets the flag, no ids": {
			Identity{
				Issuer: "https://gitlab.com", SubjectURI: "https://gitlab.com/acme/shop//.gitlab-ci.yml@refs/heads/main",
				SubjectPinsIDs: true,
			}, gitlab, dsse.CodeIdentityNameOnly,
		},
		"GitHub pin names ids, cert has them": {
			Identity{Issuer: githubIssuer, SubjectURI: githubSubject, Claims: ids}, withIDs, "",
		},
	}
	for name, c := range cases {
		if got := matchIdentity(c.pin, c.signer); got != c.want {
			t.Errorf("AC-62 %s: got %q, want %q", name, got, c.want)
		}
	}
}

type matchCase struct {
	pin    Identity
	signer signerOf
	want   dsse.Code
}

// withPin is a copy of the pin, with its own claims, after change.
func withPin(pin Identity, change func(*Identity)) Identity {
	claims := map[string]string{}
	for oid, value := range pin.Claims {
		claims[oid] = value
	}
	pin.Claims = claims
	change(&pin)
	return pin
}

// ciProviderCases are the CircleCI and Buildkite pins and certificates, with the code each must give.
func ciProviderCases(t *testing.T) map[string]matchCase {
	t.Helper()
	cases := circleCICases(t)
	for name, c := range buildkiteCases(t) {
		cases[name] = c
	}
	return cases
}

func circleCICases(t *testing.T) map[string]matchCase {
	t.Helper()
	otherOrg := "https://oidc.circleci.com/org/11111111-2222-4333-8444-555555555555"
	nameOnly := dsse.CodeIdentityNameOnly
	return map[string]matchCase{
		"CircleCI exact":     {circlePin(), circleCICert(t, circleIssuer), ""},
		"CircleCI other org": {circlePin(), circleCICert(t, otherOrg), dsse.CodeIdentityMismatch},
		"CircleCI shared issuer": {
			withPin(circlePin(), func(p *Identity) { p.Issuer = "https://oidc.circleci.com" }),
			circleCICert(t, "https://oidc.circleci.com"), nameOnly,
		},
		"CircleCI wildcard issuer": {
			withPin(circlePin(), func(p *Identity) { p.Issuer = issuerCircleCIOrgs + "*" }),
			circleCICert(t, issuerCircleCIOrgs+"*"), nameOnly,
		},
		"CircleCI pin without 1.9": {
			withPin(circlePin(), func(p *Identity) { delete(p.Claims, oidBuildSignerURI) }),
			circleCICert(t, circleIssuer), nameOnly,
		},
		"CircleCI flag not set": {
			withPin(circlePin(), func(p *Identity) { p.SubjectPinsIDs = false }), circleCICert(t, circleIssuer), nameOnly,
		},
		"CircleCI other subject": {
			withPin(circlePin(), func(p *Identity) { p.SubjectURI += "x"; p.Claims[oidBuildSignerURI] += "x" }),
			circleCICert(t, circleIssuer), dsse.CodeIdentityMismatch,
		},
	}
}

func buildkiteCases(t *testing.T) map[string]matchCase {
	t.Helper()
	nameOnly, mismatch := dsse.CodeIdentityNameOnly, dsse.CodeIdentityMismatch
	return map[string]matchCase{
		"Buildkite exact":          {buildkitePin(), buildkiteCert(t, buildkiteSubject), ""},
		"Buildkite other pipeline": {buildkitePin(), buildkiteCert(t, "https://buildkite.com/acme/other"), mismatch},
		"Buildkite other org slug": {buildkitePin(), buildkiteCert(t, "https://buildkite.com/evil/refund-helper"), mismatch},
		"Buildkite wildcard SAN": {
			withPin(buildkitePin(), func(p *Identity) { p.SubjectURI = "https://buildkite.com/acme/*" }),
			buildkiteCert(t, "https://buildkite.com/acme/*"), nameOnly,
		},
		"Buildkite flag not set": {
			withPin(buildkitePin(), func(p *Identity) { p.SubjectPinsIDs = false }),
			buildkiteCert(t, buildkiteSubject), nameOnly,
		},
		"Buildkite subject prefix": {
			withPin(buildkitePin(), func(p *Identity) { p.SubjectURI = "https://buildkite.com/acme" }),
			buildkiteCert(t, buildkiteSubject), mismatch,
		},
		"Buildkite pin names a 1.15": {
			withPin(buildkitePin(), func(p *Identity) { p.Claims[SourceRepositoryIdentifier] = "1" }),
			buildkiteCert(t, buildkiteSubject), nameOnly,
		},
		"Buildkite issuer elsewhere": {
			withPin(buildkitePin(), func(p *Identity) { p.Issuer = "https://agent.buildkite.example" }),
			fulcioShaped(t, "https://agent.buildkite.example", buildkiteSubject, nil), nameOnly,
		},
	}
}
