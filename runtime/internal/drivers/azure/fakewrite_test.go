package azure_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

func baseTime() time.Time { return time.Date(2026, 11, 28, 9, 0, 0, 0, time.UTC) }

func isApp(path string) bool {
	_, tail, found := strings.Cut(path, "/containerapps/")
	return found && !strings.Contains(tail, "/")
}

func merge(into, patch map[string]any) map[string]any {
	out := copyMap(into)
	for key, value := range patch {
		next, isMap := value.(map[string]any)
		held, heldMap := out[key].(map[string]any)
		if isMap && heldMap {
			out[key] = merge(held, next)
			continue
		}
		out[key] = value
	}
	return out
}

func templateOf(body map[string]any) string {
	props, _ := body["properties"].(map[string]any)
	raw, _ := json.Marshal(props["template"])
	return string(raw)
}

func imageOf(body map[string]any) string {
	props, _ := body["properties"].(map[string]any)
	template, _ := props["template"].(map[string]any)
	containers, _ := template["containers"].([]any)
	if len(containers) == 0 {
		return ""
	}
	container, _ := containers[0].(map[string]any)
	image, _ := container["image"].(string)
	return image
}

// write stores a PUT or merges a PATCH. A PATCH of an app must carry the If-Match entity tag of the version it read,
// or it is refused 412 as Azure Resource Manager refuses a stale tag, and a changed template makes a new revision. A
// second PUT of a role assignment is refused 409, as Azure refuses a duplicate.
func (f *fakeARM) write(w http.ResponseWriter, method, path string, body map[string]any, ifMatch string) {
	held, found := f.stored[path]
	if refused := f.refuse(method, path, found, ifMatch); refused != nil {
		write(w, refused.status, apiError(refused.code))
		return
	}
	next := body
	if method == http.MethodPatch {
		next = merge(held, body)
	}
	f.stored[path] = next
	f.etags[path]++
	if isApp(path) && (!found || templateOf(held) != templateOf(next)) {
		f.addRevision(path, next)
	}
	f.operation(w)
	write(w, 200, next)
}

type refusal struct {
	status int
	code   string
}

func (f *fakeARM) refuse(method, path string, found bool, ifMatch string) *refusal {
	switch {
	case method == http.MethodPatch && !found:
		return &refusal{404, notFound}
	case found && method == http.MethodPut && strings.Contains(path, "/roleassignments/"):
		return &refusal{409, "RoleAssignmentExists"}
	case isApp(path) && method == http.MethodPatch:
		if f.staleOn == path {
			f.etags[path]++
			f.staleOn = ""
		}
		if ifMatch != fmt.Sprintf(`"%d"`, f.etags[path]) {
			return &refusal{412, "PreconditionFailed"}
		}
	}
	return nil
}

func (f *fakeARM) addRevision(path string, app map[string]any) {
	revisions := f.revs[path]
	f.revs[path] = append(revisions, &fakeRevision{
		name:  fmt.Sprintf("%s--r%d", path[strings.LastIndex(path, "/")+1:], len(revisions)+1),
		image: imageOf(app), active: true, created: baseTime().Add(time.Duration(len(revisions)) * time.Minute),
	})
}

func write(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
