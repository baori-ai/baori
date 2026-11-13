package wire

// Request is one call as it travels to a driver that speaks the wire over JSON. Only the fields of its call are set.
type Request struct {
	Knowledge     int       `json:"knowledge"`
	Call          string    `json:"call"`
	Tenant        string    `json:"tenant"`
	Document      any       `json:"document,omitempty"`
	Set           string    `json:"set,omitempty"`
	Source        string    `json:"source,omitempty"`
	SubjectKind   string    `json:"subjectKind,omitempty"`
	SubjectDigest string    `json:"subjectDigest,omitempty"`
	Words         string    `json:"words,omitempty"`
	Vector        []float64 `json:"vector,omitempty"`
	Model         string    `json:"model,omitempty"`
	Limit         int       `json:"limit,omitempty"`
}

// Failure is a call a driver could not do. A failed search is a failed step, never an empty result.
type Failure struct {
	Reason  string `json:"reason"`
	Message string `json:"message"`
}

// Answer is a driver's answer to one call over JSON. Only the fields of its call are set.
type Answer struct {
	Knowledge int      `json:"knowledge"`
	Call      string   `json:"call"`
	Stored    *int     `json:"stored,omitempty"`
	Replaced  *int     `json:"replaced,omitempty"`
	Deleted   *int     `json:"deleted,omitempty"`
	Passages  any      `json:"passages,omitempty"`
	Documents any      `json:"documents,omitempty"`
	Error     *Failure `json:"error,omitempty"`
}

// StoreRequest gives the message that stores one document in a tenant.
func StoreRequest(tenant string, document Document) Request {
	return Request{Knowledge: Version, Call: CallStoreDocument, Tenant: tenant, Document: document}
}

// DeleteRequest gives the message that removes one document of a set and source.
func (s Scope) DeleteRequest(document string) Request {
	return Request{
		Knowledge: Version, Call: CallDeleteDocument, Tenant: s.Tenant, Set: s.Set, Source: s.Source, Document: document,
	}
}

// Request gives the message of listDocuments or count on the scope.
func (s Scope) Request(call string) Request {
	return Request{Knowledge: Version, Call: call, Tenant: s.Tenant, Set: s.Set, Source: s.Source}
}

// Request gives the message of the search: searchMeaning when it holds a vector, searchWords otherwise.
func (s Search) Request() Request {
	request := Request{
		Knowledge: Version, Call: CallSearchWords, Tenant: s.Tenant, Set: s.Set, Words: s.Words, Limit: s.Limit,
		SubjectKind: s.SubjectKind, SubjectDigest: s.SubjectDigest,
	}
	if len(s.Vector) > 0 {
		request.Call, request.Vector, request.Model = CallSearchMeaning, s.Vector, s.Model
	}
	return request
}

// SubjectRequest gives the message that removes every document about one subject in a tenant.
func SubjectRequest(tenant, subjectKind, subjectDigest string) Request {
	return Request{
		Knowledge: Version, Call: CallDeleteSubject, Tenant: tenant, SubjectKind: subjectKind, SubjectDigest: subjectDigest,
	}
}
