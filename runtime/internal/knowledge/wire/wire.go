// Package wire is the knowledge: 1 wire between the guard and a knowledge driver, in Go: the passage format, the
// seven calls and their answers. A driver is a simple store of passages; every knowledge rule lives in the guard.
package wire

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"time"
)

// Byte copies of packages/contract/schema/knowledge-driver.json and passage.json, because go:embed cannot reach
// outside this module. A test holds them equal, and these lines refresh the copies.
//
//go:generate cp ../../../../packages/contract/schema/knowledge-driver.json knowledge-driver.schema.json
//go:generate cp ../../../../packages/contract/schema/passage.json passage.schema.json
//go:embed knowledge-driver.schema.json
var contractSchema []byte

//go:embed passage.schema.json
var passageSchema []byte

// Schema is the embedded copy of the knowledge wire schema. Its $ref reach into the plan and passage schemas.
func Schema() []byte {
	return contractSchema
}

// PassageSchema is the embedded copy of the passage format.
func PassageSchema() []byte {
	return passageSchema
}

// Version is the only knowledge wire version this guard speaks.
const Version = 1

// The seven calls of the wire. CallSearchMeaning goes only to a driver that declares it.
const (
	CallStoreDocument  = "storeDocument"
	CallDeleteDocument = "deleteDocument"
	CallDeleteSubject  = "deleteSubject"
	CallSearchWords    = "searchWords"
	CallSearchMeaning  = "searchMeaning"
	CallListDocuments  = "listDocuments"
	CallCount          = "count"
)

// Calls lists the seven calls in the order the contract lists them.
func Calls() []string {
	return []string{
		CallStoreDocument, CallDeleteDocument, CallDeleteSubject, CallSearchWords, CallSearchMeaning,
		CallListDocuments, CallCount,
	}
}

// The reasons a call can fail.
const (
	ReasonUnavailable = "unavailable"
	ReasonInvalid     = "invalid"
	ReasonUnsupported = "unsupported"
)

// Abilities says what a driver can search by. Words is always true.
type Abilities struct {
	Words   bool `json:"words"`
	Meaning bool `json:"meaning"`
}

// Embedding is the model the stored vectors were made with, pinned per set.
type Embedding struct {
	Model      string `json:"model"`
	Dimensions int    `json:"dimensions"`
}

// Declaration is what a driver says about itself when the guard starts it.
type Declaration struct {
	Knowledge int        `json:"knowledge"`
	Driver    string     `json:"driver"`
	Durable   bool       `json:"durable"`
	Abilities Abilities  `json:"abilities"`
	Embedding *Embedding `json:"embedding,omitempty"`
}

// ErrVersion marks a driver that speaks a wire version this guard does not.
var ErrVersion = errors.New("the knowledge driver speaks a wire version this guard does not")

// CheckDeclaration refuses a driver whose wire version this guard does not know, or that does not search by words.
func CheckDeclaration(d Declaration) error {
	if d.Knowledge != Version {
		return fmt.Errorf("%w: the driver %q speaks knowledge: %d, and this guard speaks knowledge: %d",
			ErrVersion, d.Driver, d.Knowledge, Version)
	}
	if !d.Abilities.Words {
		return fmt.Errorf("%w: the driver %q does not search by words, which every knowledge driver must",
			ErrVersion, d.Driver)
	}
	return nil
}

// PassageSource is where a passage's document came from. A source with no link is shown as plain text.
type PassageSource struct {
	Name string `json:"name"`
	Link string `json:"link,omitempty"`
}

// Learning holds the hooks of the learning loop on a knowledge document or passage, the same fields as the memory
// wire's: its state, its origin, and for a learned entry its lesson, evidence, approver and entry version. A document
// with no block reads as origin run, state approved.
type Learning struct {
	State        string   `json:"state"`
	Origin       string   `json:"origin"`
	Lesson       string   `json:"lesson,omitempty"`
	Evidence     []string `json:"evidence,omitempty"`
	ApprovedBy   string   `json:"approvedBy,omitempty"`
	EntryVersion int      `json:"entryVersion,omitempty"`
}

// Passage is one passage of a knowledge set, identified by its address and its document's version. Untrusted is
// always true.
type Passage struct {
	Text      string        `json:"text"`
	Address   string        `json:"address"`
	Document  string        `json:"document"`
	Source    PassageSource `json:"source"`
	DataClass string        `json:"dataClass"`
	Date      time.Time     `json:"date"`
	Version   string        `json:"version"`
	Score     *float64      `json:"score,omitempty"`
	Untrusted bool          `json:"untrusted"`
	Learning  *Learning     `json:"learning,omitempty"`
}

// Document is one document's passages as the guard cut them. Set, source, document and version are the replace key.
type Document struct {
	Set           string      `json:"set"`
	Source        string      `json:"source"`
	Document      string      `json:"document"`
	Version       string      `json:"version"`
	SubjectKind   string      `json:"subjectKind,omitempty"`
	SubjectDigest string      `json:"subjectDigest,omitempty"`
	Passages      []Passage   `json:"passages"`
	Vectors       [][]float64 `json:"vectors,omitempty"`
	Model         string      `json:"model,omitempty"`
	Learning      *Learning   `json:"learning,omitempty"`
}

// DocumentRef is one stored document as listDocuments gives it.
type DocumentRef struct {
	Set      string `json:"set"`
	Source   string `json:"source"`
	Document string `json:"document"`
	Version  string `json:"version"`
	Passages int    `json:"passages"`
}

// Search asks for the passages of a set that fit, by words or by a vector, within one subject when it is named.
type Search struct {
	Tenant        string
	Set           string
	Words         string
	Vector        []float64
	Model         string
	Limit         int
	SubjectKind   string
	SubjectDigest string
}

// Scope narrows listDocuments and count to a tenant, and to one set or one source when given.
type Scope struct {
	Tenant string
	Set    string
	Source string
}

// Counted is how many documents and passages a scope holds.
type Counted struct {
	Documents int `json:"documents"`
	Passages  int `json:"passages"`
}

// Driver is the seam a knowledge store sits behind: the seven calls and nothing more.
type Driver interface {
	Declare() Declaration
	StoreDocument(ctx context.Context, tenant string, document Document) (stored, replaced int, err error)
	DeleteDocument(ctx context.Context, scope Scope, document string) (int, error)
	DeleteSubject(ctx context.Context, tenant, subjectKind, subjectDigest string) (int, error)
	SearchWords(ctx context.Context, search Search) ([]Passage, error)
	SearchMeaning(ctx context.Context, search Search) ([]Passage, error)
	ListDocuments(ctx context.Context, scope Scope) ([]DocumentRef, error)
	Count(ctx context.Context, scope Scope) (Counted, error)
}
