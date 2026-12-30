package digitalocean_test

import (
	"net/http"
	"slices"
)

func (f *fake) projectRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /v2/projects", func(w http.ResponseWriter, r *http.Request) {
		items := []any{}
		for _, one := range f.projects {
			items = append(items, one)
		}
		f.page(w, r, "projects", items)
	})
	mux.HandleFunc("POST /v2/projects", func(w http.ResponseWriter, r *http.Request) {
		made := decode(r)
		made["id"] = f.id("project")
		f.projects = append(f.projects, made)
		reply(w, http.StatusCreated, map[string]any{"project": made})
	})
	mux.HandleFunc("GET /v2/projects/{id}", func(w http.ResponseWriter, r *http.Request) {
		for _, one := range f.projects {
			if one["id"] == r.PathValue("id") {
				reply(w, http.StatusOK, map[string]any{"project": one})
				return
			}
		}
		notFound(w)
	})
	mux.HandleFunc("GET /v2/projects/{id}/resources", func(w http.ResponseWriter, r *http.Request) {
		items := []any{}
		for _, urn := range f.resources[r.PathValue("id")] {
			items = append(items, map[string]any{"urn": urn, keyStatus: "ok"})
		}
		f.page(w, r, "resources", items)
	})
}

func (f *fake) tagRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /v2/tags", func(w http.ResponseWriter, r *http.Request) {
		reply(w, http.StatusCreated, map[string]any{"tag": decode(r)})
	})
	mux.HandleFunc("POST /v2/tags/{tag}/resources", func(w http.ResponseWriter, r *http.Request) {
		named, _ := decode(r)["resources"].([]any)[0].(map[string]any)
		for _, one := range f.databases {
			if one["id"] == named["resource_id"] {
				one["tags"] = append(one["tags"].([]any), r.PathValue("tag"))
			}
		}
		reply(w, http.StatusNoContent, nil)
	})
}

func (f *fake) databaseRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /v2/databases", func(w http.ResponseWriter, r *http.Request) {
		items := []any{}
		for _, one := range f.databases {
			items = append(items, one)
		}
		f.page(w, r, "databases", items)
	})
	mux.HandleFunc("POST /v2/databases", func(w http.ResponseWriter, r *http.Request) {
		made := decode(r)
		made["id"], made["status"] = f.id("database"), "online"
		f.databases = append(f.databases, made)
		if project, ok := made["project_id"].(string); ok {
			f.resources[project] = append(f.resources[project], "do:dbaas:"+made["id"].(string))
		}
		reply(w, http.StatusCreated, map[string]any{"database": made})
	})
	f.tagRoutes(mux)
	mux.HandleFunc("GET /v2/databases/{id}", func(w http.ResponseWriter, r *http.Request) {
		for _, one := range f.databases {
			if one["id"] == r.PathValue("id") {
				reply(w, http.StatusOK, map[string]any{"database": one})
				return
			}
		}
		notFound(w)
	})
	mux.HandleFunc("GET /v2/databases/{id}/firewall", func(w http.ResponseWriter, r *http.Request) {
		reply(w, http.StatusOK, map[string]any{"rules": f.rules[r.PathValue("id")]})
	})
	mux.HandleFunc("PUT /v2/databases/{id}/firewall", func(w http.ResponseWriter, r *http.Request) {
		set := []map[string]any{}
		for _, rule := range decode(r)["rules"].([]any) {
			set = append(set, rule.(map[string]any))
		}
		f.rules[r.PathValue("id")] = set
		reply(w, http.StatusNoContent, nil)
	})
}

func (f *fake) removeResource(urn string) {
	for project, list := range f.resources {
		f.resources[project] = slices.DeleteFunc(list, func(one string) bool { return one == urn })
	}
}
