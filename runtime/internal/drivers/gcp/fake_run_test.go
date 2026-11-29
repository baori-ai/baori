package gcp_test

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
)

func (f *fakeGoogle) runAPI(w http.ResponseWriter, r *http.Request, body []byte, m []string) {
	parent := "projects/" + m[1] + "/locations/" + m[2]
	if m[3] == "jobs" {
		f.jobAPI(w, r, body, parent, m)
		return
	}
	name := parent + "/services/" + m[4]
	switch {
	case m[5] == "revisions":
		f.listed(w, "revisions", f.revisionList(name), r.URL.RawQuery)
	case r.Method == http.MethodPost:
		f.createService(w, r, body, parent)
	case r.Method == http.MethodGet && m[4] == "":
		f.listed(w, "services", sortedValues(f.services), r.URL.RawQuery)
	case f.services[name] == nil:
		refuse(w, http.StatusNotFound, "NOT_FOUND")
	case r.Method == http.MethodGet:
		reply(w, http.StatusOK, f.services[name])
	default:
		f.patchService(w, body, parent, name)
	}
}

func (f *fakeGoogle) revisionList(name string) []any {
	out := []any{}
	for _, one := range f.revisions[name] {
		out = append(out, one)
	}
	return out
}

func (f *fakeGoogle) createService(w http.ResponseWriter, r *http.Request, body []byte, parent string) {
	name := parent + "/services/" + r.URL.Query().Get("serviceId")
	if f.services[name] != nil {
		refuse(w, http.StatusConflict, "ALREADY_EXISTS")
		return
	}
	made := decode(body)
	made[fieldName], made["etag"] = name, "etag-1"
	f.services[name] = made
	f.settle(name)
	reply(w, http.StatusOK, doc{fieldName: f.newOp(parent)})
}

func (f *fakeGoogle) patchService(w http.ResponseWriter, body []byte, parent, name string) {
	sent := decode(body)
	held := f.services[name]
	if sent["etag"] != held["etag"] {
		refuse(w, http.StatusConflict, "ABORTED")
		return
	}
	for _, key := range []string{fieldLabels, "ingress", "invokerIamDisabled", "template", "traffic", "scaling"} {
		if value, found := sent[key]; found {
			held[key] = value
		}
	}
	held["etag"] = "etag-" + strconv.Itoa(len(f.revisions[name])+f.opSeq+2)
	if !f.settle(name) {
		refuse(w, http.StatusBadRequest, "INVALID_ARGUMENT")
		return
	}
	reply(w, http.StatusOK, doc{fieldName: f.newOp(parent)})
}

func (f *fakeGoogle) settle(name string) bool {
	held := f.services[name]
	template, _ := json.Marshal(held["template"])
	revs := f.revisions[name]
	if len(revs) == 0 || revs[len(revs)-1]["template"] != string(template) {
		made := doc{
			fieldName: name + "/revisions/" + last(name) + "-" + strconv.Itoa(len(revs)+1), "createTime": stamp(len(revs)),
			"template": string(template), "containers": held["template"].(doc)["containers"],
		}
		revs = append(revs, made)
		f.revisions[name] = revs
	}
	return f.route2(name)
}

func last(name string) string { return name[strings.LastIndex(name, "/")+1:] }

func (f *fakeGoogle) route2(name string) bool {
	held := f.services[name]
	revs := f.revisions[name]
	latest := last(revs[len(revs)-1][fieldName].(string))
	statuses := []any{}
	for _, raw := range held["traffic"].([]any) {
		target := raw.(doc)
		picked := latest
		if target["type"] == "TRAFFIC_TARGET_ALLOCATION_TYPE_REVISION" {
			picked, _ = target["revision"].(string)
			if !f.hasRevision(name, picked) {
				return false
			}
		}
		statuses = append(statuses, doc{"type": target["type"], "revision": picked, "percent": target["percent"]})
	}
	held["trafficStatuses"] = statuses
	held["latestReadyRevision"] = name + "/revisions/" + latest
	held["terminalCondition"] = doc{"state": "CONDITION_SUCCEEDED"}
	return true
}

func (f *fakeGoogle) hasRevision(name, short string) bool {
	for _, one := range f.revisions[name] {
		if last(one[fieldName].(string)) == short {
			return true
		}
	}
	return false
}

func (f *fakeGoogle) jobAPI(w http.ResponseWriter, r *http.Request, body []byte, parent string, m []string) {
	name := parent + "/jobs/" + m[4]
	switch {
	case m[6] == "run" && f.jobs[name] != nil:
		f.runs = append(f.runs, doc{"job": name, "body": decode(body)})
		reply(w, http.StatusOK, doc{fieldName: f.newOp(parent)})
	case r.Method == http.MethodPost && m[4] == "":
		id := parent + "/jobs/" + r.URL.Query().Get("jobId")
		made := decode(body)
		made[fieldName], made["etag"] = id, "job-etag-1"
		f.jobs[id] = made
		reply(w, http.StatusOK, doc{fieldName: f.newOp(parent)})
	case r.Method == http.MethodGet && m[4] == "":
		f.listed(w, "jobs", sortedValues(f.jobs), r.URL.RawQuery)
	case f.jobs[name] == nil:
		refuse(w, http.StatusNotFound, "NOT_FOUND")
	case r.Method == http.MethodGet:
		reply(w, http.StatusOK, f.jobs[name])
	default:
		sent := decode(body)
		if sent["etag"] != f.jobs[name]["etag"] {
			refuse(w, http.StatusConflict, "ABORTED")
			return
		}
		sent[fieldName], sent["etag"] = name, "job-etag-2"
		f.jobs[name] = sent
		reply(w, http.StatusOK, doc{fieldName: f.newOp(parent)})
	}
}
