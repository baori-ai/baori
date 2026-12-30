// Package contract checks the AI First contracts (common, release, trust-policy, state, case, receipt, source-upload
// and the Egret chain contracts: approval-statement, policy-upload, case-test, attack-library, signer-helper, project,
// people-map and erase-request, the runtime road: people-document, desired-upload, rollback-request, view-link,
// pull-request, run-log-read and run-log, Phase I: environments, licence, erase-receipt and draft, the settings:
// code-settings, config-version and its road config-upload, enrolment: enrol-request, and the location gate:
// location-request and its road location-upload, the slice-policy of the image and the gate operations: gate-request,
// its road gate-upload and the pinned-runs answer) against their JSON Schemas. The writer schema is the strict one
// Baori writes by; the reader schema is the generated one a reader holds a later minor version to. Both are byte copies
// of packages/contract, because the embed directive cannot reach outside this module; a test fails when a copy drifts.
package contract

import (
	"bytes"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

// The copies are made by go generate and checked by TestEmbeddedCopiesMatchPackagesContract.
//
//go:generate sh -c "for n in common release trust-policy state case receipt source-upload approval-statement policy-upload case-test attack-library signer-helper project people-map erase-request people-document desired-upload rollback-request view-link pull-request run-log-read run-log environments licence erase-receipt draft code-settings config-version enrol-request config-upload location-request location-upload slice-policy gate-request gate-upload pinned-runs; do cp ../../../packages/contract/schema/${DOLLAR}n.json schemas/writer/${DOLLAR}n.json; cp ../../../packages/contract/reader/${DOLLAR}n.json schemas/reader/${DOLLAR}n.json; done"
//go:generate go run ./gen -dir .
//go:embed schemas
var schemaFiles embed.FS

// Kind says which schema of a contract is used.
type Kind string

const (
	// Writer is the strict schema a document is written by.
	Writer Kind = "writer"
	// Reader is the tolerant schema a document is read by, so a later minor version still reads.
	Reader Kind = "reader"
)

// Names lists the contracts, common first because the others refer to it.
func Names() []string {
	return []string{
		"common", "release", "trust-policy", "state", "case", "receipt", sourceUpload,
		"approval-statement", policyUpload, "case-test", "attack-library", "signer-helper", "project", "people-map",
		"erase-request", "people-document", desiredUpload, "rollback-request", "view-link", "pull-request",
		"run-log-read", "run-log", "environments", "licence", "erase-receipt", "draft", "code-settings",
		"config-version", "enrol-request", configUpload, "location-request", locationUpload,
		"slice-policy", gateRequest, gateUpload, "pinned-runs",
	}
}

const (
	sourceUpload   = "source-upload"
	policyUpload   = "policy-upload"
	desiredUpload  = "desired-upload"
	configUpload   = "config-upload"
	locationUpload = "location-upload"
	gateRequest    = "gate-request"
	gateUpload     = "gate-upload"
)

// isRoute says whether a contract is an OpenAPI route document, checked through its UploadRequest.
func isRoute(name string) bool {
	switch name {
	case sourceUpload, policyUpload, desiredUpload, configUpload, locationUpload, gateUpload:
		return true
	}
	return false
}

// ErrUnknown marks a contract name or kind this package does not hold.
var ErrUnknown = errors.New(
	"the contract name or kind is not known; use a name from Names and Writer or Reader")

// Checker holds every compiled contract of one kind.
type Checker struct {
	kind  Kind
	ids   map[string]string
	built *jsonschema.Compiler
}

// New compiles every schema of one kind.
func New(kind Kind) (*Checker, error) {
	return newFrom(schemaFiles, kind)
}

func newFrom(files fs.ReadFileFS, kind Kind) (*Checker, error) {
	if kind != Writer && kind != Reader {
		return nil, ErrUnknown
	}
	c := &Checker{kind: kind, ids: map[string]string{}, built: jsonschema.NewCompiler()}
	c.built.DefaultDraft(jsonschema.Draft2020)
	for _, name := range Names() {
		doc, id, err := c.load(files, name)
		if err != nil {
			return nil, err
		}
		if err := c.built.AddResource(id, doc); err != nil {
			return nil, fmt.Errorf("the %s %s schema cannot be added: %w", kind, name, err)
		}
		c.ids[name] = id
	}
	return c, nil
}

func (c *Checker) load(files fs.ReadFileFS, name string) (any, string, error) {
	raw, err := files.ReadFile("schemas/" + string(c.kind) + "/" + name + ".json")
	if err != nil {
		return nil, "", fmt.Errorf("the %s %s schema is missing; run go generate in runtime/internal/contract: %w",
			c.kind, name, err)
	}
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		return nil, "", fmt.Errorf("the %s %s schema is not JSON: %w", c.kind, name, err)
	}
	tree, ok := doc.(map[string]any)
	if !ok {
		return nil, "", fmt.Errorf("the %s %s schema must be an object", c.kind, name)
	}
	id, _ := tree["$id"].(string)
	if id == "" {
		return nil, "", fmt.Errorf("the %s %s schema has no $id; add one", c.kind, name)
	}
	if isRoute(name) {
		return asSchemas(tree), id, nil
	}
	return doc, id, nil
}

// asSchemas turns the OpenAPI document into a plain schema whose $defs are its components.
func asSchemas(tree map[string]any) map[string]any {
	components, _ := tree["components"].(map[string]any)
	schemas, _ := components["schemas"].(map[string]any)
	out := map[string]any{
		"$schema": "https://json-schema.org/draft/2020-12/schema",
		"$id":     tree["$id"],
		"$defs":   rewriteRefs(schemas),
	}
	return out
}

func rewriteRefs(node any) any {
	switch v := node.(type) {
	case map[string]any:
		out := make(map[string]any, len(v))
		for k, child := range v {
			if s, ok := child.(string); ok && k == "$ref" {
				out[k] = strings.Replace(s, "#/components/schemas/", "#/$defs/", 1)
				continue
			}
			out[k] = rewriteRefs(child)
		}
		return out
	case []any:
		out := make([]any, len(v))
		for i, child := range v {
			out[i] = rewriteRefs(child)
		}
		return out
	default:
		return node
	}
}

// Check validates value, a decoded JSON document, against the contract name. For common, def names the definition in
// its $defs; for a route (source-upload, policy-upload, desired-upload, config-upload, location-upload,
// gate-upload) an empty def is the UploadRequest and a non-empty one a component, such as DesiredUpload; for any other
// contract a non-empty def names a definition in its $defs, such as the reply of signer-helper, and an empty def the
// whole document.
func (c *Checker) Check(name, def string, value any) error {
	id, ok := c.ids[name]
	if !ok {
		return ErrUnknown
	}
	at := id
	switch {
	case isRoute(name) && def == "":
		at += "#/$defs/UploadRequest"
	case name == "common" || def != "":
		at += "#/$defs/" + def
	}
	schema, err := c.built.Compile(at)
	if err != nil {
		return fmt.Errorf("the %s %s schema cannot be compiled: %w", c.kind, name, err)
	}
	return schema.Validate(value)
}

// CheckBytes decodes raw JSON, then checks it as Check does.
func (c *Checker) CheckBytes(name, def string, raw []byte) error {
	value, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		return fmt.Errorf("the document is not JSON: %w", err)
	}
	return c.Check(name, def, value)
}
