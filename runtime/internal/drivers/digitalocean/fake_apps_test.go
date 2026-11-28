package digitalocean_test

import (
	"cmp"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"
)

type fakeApp struct {
	id, project string
	spec        map[string]any
	deployments []map[string]any
}

func (a *fakeApp) json() map[string]any {
	out := map[string]any{"id": a.id, keySpec: a.spec, "project_id": a.project}
	for _, one := range slices.Backward(a.deployments) {
		if one["phase"] == phaseActive {
			out["active_deployment"] = one
			break
		}
		if one["phase"] == phaseBuilding {
			out["in_progress_deployment"] = one
		}
	}
	return out
}

func (f *fake) find(id string) *fakeApp {
	for _, one := range f.apps {
		if one.id == id {
			return one
		}
	}
	return nil
}

func (f *fake) encrypt(spec map[string]any, existing bool) {
	for _, one := range spec["services"].([]any) {
		for _, env := range one.(map[string]any)["envs"].([]any) {
			entry := env.(map[string]any)
			value, _ := entry["value"].(string)
			if entry["type"] != "SECRET" || strings.HasPrefix(value, "EV[") {
				continue
			}
			if existing {
				f.plain++
			}
			encrypted := fmt.Sprintf("EV[1:fake:%d]", len(f.secrets))
			f.secrets[encrypted], entry["value"] = value, encrypted
		}
	}
}

func (f *fake) deploy(a *fakeApp, spec map[string]any) map[string]any {
	phase := phaseActive
	switch {
	case f.failPhase != "":
		phase = f.failPhase
	case f.slow:
		phase = phaseBuilding
	}
	if phase == phaseActive {
		supersede(a)
	}
	made := map[string]any{
		"id": f.id("deployment"), "phase": phase, "spec": spec,
		"created_at": time.Unix(1_800_000_000+int64(len(a.deployments)), 0).UTC().Format(time.RFC3339),
	}
	a.deployments = append(a.deployments, made)
	a.spec = spec
	return made
}

func supersede(a *fakeApp) {
	for _, one := range a.deployments {
		if one["phase"] == phaseActive {
			one["phase"] = "SUPERSEDED"
		}
	}
}

func (f *fake) appRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /v2/apps", func(w http.ResponseWriter, r *http.Request) {
		items := []any{}
		for _, one := range f.apps {
			items = append(items, one.json())
		}
		f.page(w, r, "apps", items)
	})
	mux.HandleFunc("POST /v2/apps", f.createApp)
	mux.HandleFunc("GET /v2/apps/{id}", func(w http.ResponseWriter, r *http.Request) {
		if a := f.find(r.PathValue("id")); a != nil {
			reply(w, http.StatusOK, map[string]any{typeApp: a.json()})
			return
		}
		notFound(w)
	})
	mux.HandleFunc("PUT /v2/apps/{id}", func(w http.ResponseWriter, r *http.Request) {
		a := f.find(r.PathValue("id"))
		if a == nil {
			notFound(w)
			return
		}
		spec := decode(r)["spec"].(map[string]any)
		f.encrypt(spec, true)
		made := f.deploy(a, spec)
		out := a.json()
		out["pending_deployment"] = map[string]any{"id": made["id"]}
		reply(w, http.StatusOK, map[string]any{typeApp: out})
	})
	mux.HandleFunc("DELETE /v2/apps/{id}", func(w http.ResponseWriter, r *http.Request) {
		f.apps = slices.DeleteFunc(f.apps, func(one *fakeApp) bool { return one.id == r.PathValue("id") })
		f.removeResource("do:app:" + r.PathValue("id"))
		reply(w, http.StatusNoContent, nil)
	})
	f.deploymentRoutes(mux)
}

func (f *fake) createApp(w http.ResponseWriter, r *http.Request) {
	body := decode(r)
	spec := body["spec"].(map[string]any)
	f.encrypt(spec, false)
	made := &fakeApp{id: f.id("app"), project: body["project_id"].(string)}
	f.apps = append(f.apps, made)
	f.deploy(made, spec)
	f.resources[made.project] = append(f.resources[made.project], "do:app:"+made.id)
	reply(w, http.StatusOK, map[string]any{typeApp: made.json()})
}

func (f *fake) deploymentRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /v2/apps/{id}/deployments", func(w http.ResponseWriter, r *http.Request) {
		items := []any{}
		for _, one := range f.find(r.PathValue("id")).deployments {
			items = append(items, one)
		}
		f.page(w, r, "deployments", items)
	})
	mux.HandleFunc("GET /v2/apps/{id}/deployments/{dep}", func(w http.ResponseWriter, r *http.Request) {
		a := f.find(r.PathValue("id"))
		for _, one := range a.deployments {
			if one["id"] == r.PathValue("dep") {
				if one["phase"] == phaseBuilding && one["polled"] == true {
					supersede(a)
					one["phase"] = phaseActive
				}
				one["polled"] = true
				reply(w, http.StatusOK, map[string]any{"deployment": one})
				return
			}
		}
		notFound(w)
	})
	f.rollbackRoutes(mux)
}

func (f *fake) rollbackRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /v2/apps/{id}/rollback/validate", func(w http.ResponseWriter, r *http.Request) {
		if f.refuseRollback || f.rollbackTarget(r, decode(r)) == nil {
			reply(w, http.StatusOK, map[string]any{
				"valid": false, "error": map[string]any{"code": cmp.Or(f.invalidCode, "exceeded_revision_limit")},
			})
			return
		}
		reply(w, http.StatusOK, map[string]any{"valid": true})
	})
	mux.HandleFunc("POST /v2/apps/{id}/rollback", func(w http.ResponseWriter, r *http.Request) {
		body := decode(r)
		target := f.rollbackTarget(r, body)
		if target == nil || body["skip_pin"] != true {
			reply(w, http.StatusBadRequest, map[string]any{"id": "bad_request"})
			return
		}
		made := f.deploy(f.find(r.PathValue("id")), target["spec"].(map[string]any))
		reply(w, http.StatusOK, map[string]any{"deployment": made})
	})
}

func (f *fake) rollbackTarget(r *http.Request, body map[string]any) map[string]any {
	a := f.find(r.PathValue("id"))
	good := []map[string]any{}
	for _, one := range slices.Backward(a.deployments) {
		if one["phase"] == phaseActive || one["phase"] == "SUPERSEDED" {
			good = append(good, one)
		}
	}
	for _, one := range good[:min(len(good), 10)] {
		if one["id"] == body["deployment_id"] {
			return one
		}
	}
	return nil
}
