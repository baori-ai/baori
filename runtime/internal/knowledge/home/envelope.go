package home

import (
	"encoding/json"
	"fmt"

	"github.com/baori-ai/baori/runtime/internal/hooks"
)

// envelope is a home document as the guard writes it. The subject kind and digest name the person it is about; an
// erased document keeps no data and no subject, only the mark that subject:erase emptied it.
type envelope struct {
	Origin        string   `json:"origin"`
	State         string   `json:"state"`
	Lesson        string   `json:"lesson,omitempty"`
	Reason        []string `json:"reason,omitempty"`
	ApprovedBy    string   `json:"approvedBy,omitempty"`
	Run           string   `json:"run,omitempty"`
	Agent         string   `json:"agent,omitempty"`
	SubjectKind   string   `json:"subjectKind,omitempty"`
	SubjectDigest string   `json:"subjectDigest,omitempty"`
	Erased        bool     `json:"erased,omitempty"`
	Data          string   `json:"data"`
}

// encode writes the document as the envelope's JSON; an envelope of strings and a list of strings always marshals.
func encode(d hooks.HomeDocument) string {
	p := d.Provenance
	written, _ := json.Marshal(envelope{
		Origin: string(p.Origin), State: p.State, Lesson: p.Lesson, Reason: p.Evidence,
		ApprovedBy: p.ApprovedBy, Run: p.Run, Agent: p.Agent, SubjectKind: d.SubjectKind,
		SubjectDigest: d.SubjectDigest, Data: d.Body,
	})
	return string(written)
}

// erasedText is what an erased document is overwritten with: no data, no subject, waiting, so no read shows it.
func erasedText() string {
	written, _ := json.Marshal(envelope{Origin: "learned", State: "waiting", Erased: true})
	return string(written)
}

// decode reads a document the guard wrote, and says whether subject:erase emptied it.
func decode(set string, entry Entry, text string) (hooks.HomeDocument, bool, error) {
	var in envelope
	if err := json.Unmarshal([]byte(text), &in); err != nil {
		return hooks.HomeDocument{}, false, fmt.Errorf("the document %s is not one the guard wrote: %w", entry.Name, err)
	}
	return hooks.HomeDocument{
		Set: set, Name: entry.Name, Body: in.Data, ETag: entry.ETag, SubjectKind: in.SubjectKind,
		SubjectDigest: in.SubjectDigest,
		Provenance: hooks.Provenance{
			Origin: hooks.Origin(in.Origin), State: in.State, Run: in.Run, Agent: in.Agent,
			Lesson: in.Lesson, ApprovedBy: in.ApprovedBy, Evidence: in.Reason,
		},
	}, in.Erased, nil
}
