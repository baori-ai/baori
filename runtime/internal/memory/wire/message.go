package wire

import "time"

// Request is one call as it travels to a driver that speaks the wire over JSON. Only the fields of its call are set.
type Request struct {
	Memory        int        `json:"memory"`
	Call          string     `json:"call"`
	Key           *Key       `json:"key,omitempty"`
	Expected      *int       `json:"expected,omitempty"`
	Expires       *time.Time `json:"expires,omitempty"`
	Body          *Body      `json:"body,omitempty"`
	Tenant        string     `json:"tenant,omitempty"`
	SubjectKind   string     `json:"subjectKind,omitempty"`
	SubjectDigest string     `json:"subjectDigest,omitempty"`
	Now           *time.Time `json:"now,omitempty"`
	Limit         int        `json:"limit,omitempty"`
	Of            string     `json:"of,omitempty"`
	After         string     `json:"after,omitempty"`
	Replaces      *Key       `json:"replaces,omitempty"`
}

// Failure is a call a driver could not do. The guard retries it and never takes it as an empty answer.
type Failure struct {
	Reason  string `json:"reason"`
	Message string `json:"message"`
}

// Answer is a driver's answer to one call over JSON. Only the fields of its call are set.
type Answer struct {
	Memory  int      `json:"memory"`
	Call    string   `json:"call"`
	Record  *Record  `json:"record,omitempty"`
	Outcome string   `json:"outcome,omitempty"`
	Version *int     `json:"version,omitempty"`
	Deleted *int     `json:"deleted,omitempty"`
	Records []Record `json:"records,omitzero"`
	Keys    []Key    `json:"keys,omitzero"`
	Count   *int     `json:"count,omitempty"`
	Next    string   `json:"next,omitempty"`
	Done    *bool    `json:"done,omitempty"`
	Error   *Failure `json:"error,omitempty"`
}

// Request gives the message of a put.
func (p Put) Request() Request {
	expected := p.Expected
	body := p.Body
	return Request{
		Memory: Version, Call: CallPutIfVersion, Key: &p.Key, Expected: &expected, Expires: p.Expires, Body: &body,
		Replaces: p.Replaces,
	}
}

// Request gives the message of a relock scan, its page size bounded.
func (s RelockScan) Request() Request {
	return Request{
		Memory: Version, Call: CallScanRelock, Tenant: s.Tenant, Of: s.Memory, SubjectKind: s.Kind, After: s.After,
		Limit: s.Bounded(),
	}
}

// Answer gives the message of a relock page. Its records are always present, an empty list when there are none.
func (p RelockPage) Answer() Answer {
	records := p.Records
	if records == nil {
		records = []Record{}
	}
	done := p.Done
	return Answer{Memory: Version, Call: CallScanRelock, Records: records, Next: p.Next, Done: &done}
}

// Request gives the message of a scan.
func (s Scan) Request() Request {
	now := s.Now
	return Request{Memory: Version, Call: CallScanExpired, Tenant: s.Tenant, Now: &now, Limit: s.Limit}
}

// Request gives the message of a count.
func (c CountOf) Request() Request {
	return Request{Memory: Version, Call: CallCount, Tenant: c.Tenant, Of: c.Memory}
}

// Request gives the message of a call on one subject, deleteSubject or listSubject.
func (s Subject) Request(call string) Request {
	return Request{
		Memory: Version, Call: call, Tenant: s.Tenant, SubjectKind: s.SubjectKind, SubjectDigest: s.SubjectDigest,
	}
}

// Request gives the message of a call on one key, get or delete.
func (k Key) Request(call string) Request {
	key := k
	return Request{Memory: Version, Call: call, Key: &key}
}
