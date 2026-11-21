package pusher

import (
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
)

// AuthPattern is where Auth is mounted: the address a Pusher protocol client posts its private channel auth to.
const AuthPattern = "POST /api/streams/pusher/auth"

var socketID = regexp.MustCompile(`^\d+\.\d+$`)

// Allow says whether the caller of a request may read a run, the check the event stream makes.
type Allow func(r *http.Request, runID string) bool

// Auth signs a private channel subscription, socket_id and channel_name, with the app secret, only for a run's own
// channel and only for a caller with permission on that run.
func (d *Driver) Auth(allow Allow) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		socket, channel := r.PostFormValue("socket_id"), r.PostFormValue("channel_name")
		runID, own := strings.CutPrefix(channel, channelPrefix)
		if !socketID.MatchString(socket) || !own || runID == "" {
			refuse(w, http.StatusBadRequest, "a private channel auth names a socket_id and a run's channel")
			return
		}
		if allow == nil || !allow(r, runID) {
			refuse(w, http.StatusForbidden, "this caller may not read this run")
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"auth": d.config.Key + ":" + Signature(d.config.Secret,
			socket, channel)})
	})
}

// Signature is the hex HMAC-SHA256 of socket_id:channel_name with the app secret, as a private channel auth carries
// it after the app key.
func Signature(secret, socket, channel string) string {
	return mac(secret, socket+":"+channel)
}

func refuse(w http.ResponseWriter, status int, sentence string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": sentence})
}
