package awssm_test

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"sync"
)

type tag struct {
	Key   string `json:"Key"`
	Value string `json:"Value"`
}

type secret struct {
	value []byte
	tags  map[string]string
}

// fakeSecrets is Secrets Manager as far as the key store uses it. It records every operation called.
type fakeSecrets struct {
	mu      sync.Mutex
	held    map[string]*secret
	called  []string
	fail    string
	pageLen int
}

func (f *fakeSecrets) refuse(w http.ResponseWriter, status int, code string) {
	w.WriteHeader(status)
	_, _ = w.Write([]byte(`{"__type":"` + code + `"}`))
}

//nolint:funlen,gocyclo // one fake service, one case per operation
func (f *fakeSecrets) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var in struct {
		Name         string `json:"Name"`
		SecretID     string `json:"SecretId"`
		SecretBinary []byte `json:"SecretBinary"`
		Tags         []tag  `json:"Tags"`
		NextToken    string `json:"NextToken"`
	}
	_ = json.NewDecoder(r.Body).Decode(&in)
	operation := strings.TrimPrefix(r.Header.Get("X-Amz-Target"), "secretsmanager.")
	f.called = append(f.called, operation)
	if operation == f.fail {
		f.refuse(w, http.StatusForbidden, "AccessDeniedException")
		return
	}
	switch operation {
	case opCreate:
		if _, found := f.held[in.Name]; found {
			f.refuse(w, http.StatusBadRequest, "ResourceExistsException")
			return
		}
		s := &secret{value: in.SecretBinary, tags: map[string]string{}}
		for _, t := range in.Tags {
			s.tags[t.Key] = t.Value
		}
		f.held[in.Name] = s
		_, _ = w.Write([]byte(`{"ARN":"arn"}`))
	case opTag:
		s, found := f.held[in.SecretID]
		if !found {
			f.refuse(w, http.StatusBadRequest, "ResourceNotFoundException")
			return
		}
		for _, t := range in.Tags {
			s.tags[t.Key] = t.Value
		}
		_, _ = w.Write([]byte(`{}`))
	case opGet:
		s, found := f.held[in.SecretID]
		if !found {
			f.refuse(w, http.StatusBadRequest, "ResourceNotFoundException")
			return
		}
		body, _ := json.Marshal(map[string][]byte{"SecretBinary": s.value})
		_, _ = w.Write(body)
	case opList:
		f.list(w, r, in.NextToken)
	default:
		f.refuse(w, http.StatusBadRequest, "UnknownOperationException")
	}
}

func (f *fakeSecrets) list(w http.ResponseWriter, r *http.Request, next string) {
	names := slices.Sorted(func(yield func(string) bool) {
		for name := range f.held {
			if !yield(name) {
				return
			}
		}
	})
	start := 0
	if next != "" {
		start = slices.Index(names, next)
	}
	type entry struct {
		Name string `json:"Name"`
		Tags []tag  `json:"Tags"`
	}
	page := struct {
		SecretList []entry `json:"SecretList"`
		NextToken  string  `json:"NextToken,omitempty"`
	}{SecretList: []entry{}}
	for at := start; at < len(names); at++ {
		if len(page.SecretList) == f.pageLen {
			page.NextToken = names[at]
			break
		}
		e := entry{Name: names[at]}
		for k, v := range f.held[names[at]].tags {
			e.Tags = append(e.Tags, tag{Key: k, Value: v})
		}
		page.SecretList = append(page.SecretList, e)
	}
	_ = r
	body, _ := json.Marshal(page)
	_, _ = w.Write(body)
}
