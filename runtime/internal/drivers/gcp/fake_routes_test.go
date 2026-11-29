package gcp_test

import (
	"encoding/json"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

var (
	runPath = regexp.MustCompile(
		`^/v2/projects/([^/]+)/locations/([^/]+)/(services|jobs)(?:/([^/:]+))?(?:/(revisions)|:(run))?$`)
	opPath     = regexp.MustCompile(`^/v[12]/(projects/[^/]+(?:/locations/[^/]+)?/operations/[^/]+)$`)
	sqlPath    = regexp.MustCompile(`^/v1/projects/([^/]+)/instances(?:/([^/]+))?(?:/(users))?$`)
	sqlOpPath  = regexp.MustCompile(`^/v1/projects/([^/]+)/operations/([^/]+)$`)
	repoPath   = regexp.MustCompile(`^/v1/projects/([^/]+)/locations/([^/]+)/repositories(?:/([^/]+))?$`)
	tickPath   = regexp.MustCompile(`^/v1/projects/([^/]+)/locations/([^/]+)/jobs(?:/([^/:]+))?(?::(pause|resume))?$`)
	iamPath    = regexp.MustCompile(`^/v3/projects/([^/]+):testIamPermissions$`)
	seriesPath = regexp.MustCompile(`^/v3/projects/([^/]+)/timeSeries$`)
)

func (f *fakeGoogle) route(w http.ResponseWriter, r *http.Request, body []byte) {
	path := r.URL.Path
	switch {
	case iamPath.MatchString(path):
		f.testPermissions(w, body)
	case seriesPath.MatchString(path):
		reply(w, http.StatusOK, doc{"timeSeries": f.series})
	case sqlOpPath.MatchString(path):
		f.sqlOp(w, sqlOpPath.FindStringSubmatch(path)[2])
	case opPath.MatchString(path):
		f.opState(w, opPath.FindStringSubmatch(path)[1])
	case runPath.MatchString(path):
		f.runAPI(w, r, body, runPath.FindStringSubmatch(path))
	case sqlPath.MatchString(path):
		f.sqlAPI(w, r, body, sqlPath.FindStringSubmatch(path))
	case repoPath.MatchString(path):
		f.repoAPI(w, r, body, repoPath.FindStringSubmatch(path))
	case tickPath.MatchString(path):
		f.tickAPI(w, r, body, tickPath.FindStringSubmatch(path))
	default:
		refuse(w, http.StatusNotFound, "NOT_FOUND")
	}
}

func (f *fakeGoogle) testPermissions(w http.ResponseWriter, body []byte) {
	var asked struct {
		Permissions []string `json:"permissions"`
	}
	_ = json.Unmarshal(body, &asked)
	f.asked = asked.Permissions
	given := []string{}
	for _, one := range asked.Permissions {
		if f.granted[one] {
			given = append(given, one)
		}
	}
	reply(w, http.StatusOK, doc{"permissions": given})
}

func (f *fakeGoogle) sqlOp(w http.ResponseWriter, name string) {
	f.ops[name]++
	state := "RUNNING"
	if f.ops[name] > 1 || f.instant {
		state = "DONE"
	}
	done := doc{fieldName: name, fieldStatus: state}
	if f.sqlFails && state == "DONE" {
		done[fieldError] = doc{"errors": []any{doc{"code": "ERR", fieldMessage: "secret-looking message"}}}
	}
	reply(w, http.StatusOK, done)
}

func decode(body []byte) doc {
	out := doc{}
	_ = json.Unmarshal(body, &out)
	return out
}

func pageOf[T any](f *fakeGoogle, all []T, query string) ([]T, string) {
	start := 0
	for _, pair := range strings.Split(query, "&") {
		if token, found := strings.CutPrefix(pair, "pageToken="); found {
			start, _ = strconv.Atoi(token)
		}
	}
	end := min(start+f.pageSize, len(all))
	token := ""
	if end < len(all) {
		token = strconv.Itoa(end)
	}
	return all[start:end], token
}

func sortedValues(m map[string]doc) []any {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	out := make([]any, 0, len(keys))
	for _, key := range keys {
		out = append(out, m[key])
	}
	return out
}

func (f *fakeGoogle) listed(w http.ResponseWriter, key string, all []any, query string) {
	page, token := pageOf(f, all, query)
	reply(w, http.StatusOK, doc{key: page, "nextPageToken": token})
}

func (f *fakeGoogle) repoAPI(w http.ResponseWriter, r *http.Request, body []byte, m []string) {
	name := "projects/" + m[1] + "/locations/" + m[2] + "/repositories/"
	switch {
	case r.Method == http.MethodPost:
		id := r.URL.Query().Get("repositoryId")
		if f.repos[name+id] != nil {
			refuse(w, http.StatusConflict, "ALREADY_EXISTS")
			return
		}
		made := decode(body)
		made[fieldName] = name + id
		f.repos[name+id] = made
		reply(w, http.StatusOK, doc{fieldName: f.newOp("projects/" + m[1] + "/locations/" + m[2])})
	case m[3] != "" && f.repos[name+m[3]] != nil:
		reply(w, http.StatusOK, f.repos[name+m[3]])
	case m[3] != "":
		refuse(w, http.StatusNotFound, "NOT_FOUND")
	default:
		f.listed(w, "repositories", sortedValues(f.repos), r.URL.RawQuery)
	}
}

func (f *fakeGoogle) tickAPI(w http.ResponseWriter, r *http.Request, body []byte, m []string) {
	name := "projects/" + m[1] + "/locations/" + m[2] + "/jobs/"
	switch {
	case r.Method == http.MethodPost && m[4] != "":
		if f.ticks[name+m[3]] == nil {
			refuse(w, http.StatusNotFound, "NOT_FOUND")
			return
		}
		f.ticks[name+m[3]]["state"] = map[string]string{"pause": "PAUSED", "resume": stateEnabled}[m[4]]
		reply(w, http.StatusOK, f.ticks[name+m[3]])
	case r.Method == http.MethodPost:
		made := decode(body)
		if f.ticks[made[fieldName].(string)] != nil {
			refuse(w, http.StatusConflict, "ALREADY_EXISTS")
			return
		}
		made["state"] = stateEnabled
		f.ticks[made[fieldName].(string)] = made
		reply(w, http.StatusOK, made)
	default:
		f.listed(w, "jobs", sortedValues(f.ticks), r.URL.RawQuery)
	}
}

func (f *fakeGoogle) sqlAPI(w http.ResponseWriter, r *http.Request, body []byte, m []string) {
	switch {
	case m[3] == "users":
		f.sqlUser(w, body, m[2])
	case r.Method == http.MethodPost:
		made := decode(body)
		if f.instances[made[fieldName].(string)] != nil {
			refuse(w, http.StatusConflict, "ALREADY_EXISTS")
			return
		}
		f.instances[made[fieldName].(string)] = made
		reply(w, http.StatusOK, doc{fieldName: f.sqlOpName()})
	case r.Method == http.MethodPatch:
		held := f.instances[m[2]]
		held["settings"].(doc)["activationPolicy"] = decode(body)["settings"].(doc)["activationPolicy"]
		reply(w, http.StatusOK, doc{fieldName: f.sqlOpName()})
	default:
		f.listed(w, "items", sortedValues(f.instances), r.URL.RawQuery)
	}
}

func (f *fakeGoogle) sqlUser(w http.ResponseWriter, body []byte, instance string) {
	held := f.instances[instance]
	users, _ := held["users"].([]any)
	made := decode(body)
	for _, one := range users {
		if one.(doc)[fieldName] == made[fieldName] {
			refuse(w, http.StatusConflict, "ALREADY_EXISTS")
			return
		}
	}
	held["users"] = append(users, made)
	reply(w, http.StatusOK, doc{fieldName: f.sqlOpName()})
}
