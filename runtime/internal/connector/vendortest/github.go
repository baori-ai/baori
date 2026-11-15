package vendortest

import (
	"encoding/json"
	"net/http"
)

// revokeGrant revokes a whole grant as GitHub's DELETE /applications/{client_id}/grant does: the client's basic auth,
// the client id in the path and the access token in a JSON body. It records the token, and the client id beside the
// method and path.
func (o *OAuth) revokeGrant(w http.ResponseWriter, r *http.Request) {
	id, secret, basic := r.BasicAuth()
	var body struct {
		AccessToken string `json:"access_token"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	o.mu.Lock()
	down := o.script.Down
	o.revoked = append(o.revoked, body.AccessToken)
	o.reached = append(o.reached, r.Method+" "+r.URL.Path+" "+r.Header.Get("Content-Type")+" "+id)
	_, known := o.access[body.AccessToken]
	delete(o.access, body.AccessToken)
	o.mu.Unlock()
	switch {
	case down:
		http.Error(w, "down", http.StatusServiceUnavailable)
	case !basic || id != r.PathValue("client") || secret != o.Secret:
		http.Error(w, `{"message":"Requires authentication"}`, http.StatusUnauthorized)
	case !known:
		http.Error(w, `{"message":"Not Found"}`, http.StatusNotFound)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}
