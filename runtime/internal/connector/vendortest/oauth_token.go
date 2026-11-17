package vendortest

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

func (o *OAuth) wait(ctx context.Context, delay time.Duration, hold chan struct{}) bool {
	if delay > 0 {
		timer := time.NewTimer(delay)
		defer timer.Stop()
		select {
		case <-timer.C:
		case <-ctx.Done():
			return false
		}
	}
	if hold != nil {
		select {
		case <-hold:
		case <-ctx.Done():
			return false
		}
	}
	return true
}

func (o *OAuth) token(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	o.mu.Lock()
	script := o.script
	refreshing := r.PostForm.Get("grant_type") == "refresh_token"
	_, scoped := r.PostForm["scope"]
	o.reached = append(o.reached, r.Method+" "+r.URL.Path+" "+r.Header.Get("Content-Type"))
	o.scopes = append(o.scopes, r.PostForm.Get("scope"))
	if refreshing {
		o.refreshes++
	} else {
		o.exchanges++
	}
	o.mu.Unlock()
	hold := script.Hold
	if !refreshing {
		hold = nil
	}
	if !o.wait(r.Context(), script.Delay, hold) {
		drop(w)
		return
	}
	switch {
	case script.Down:
		http.Error(w, `{"error":"temporarily_unavailable"}`, http.StatusServiceUnavailable)
	case r.PostForm.Get("client_secret") != o.Secret:
		refuse(w, "invalid_client", r.PostForm.Get("client_secret"))
	case script.RequireScope && !scoped:
		refuse(w, "invalid_request", "")
	case script.InvalidScope:
		refuse(w, "invalid_scope", r.PostForm.Get("scope"))
	case refreshing:
		o.renew(w, r.PostForm.Get("refresh_token"), script)
	default:
		o.exchange(w, r.PostForm, script)
	}
}

func refuse(w http.ResponseWriter, code, echoed string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusBadRequest)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": code, "error_description": "refused " + echoed})
}

func (o *OAuth) exchange(w http.ResponseWriter, form url.Values, script OAuthScript) {
	code := form.Get("code")
	o.mu.Lock()
	given, known := o.codes[code]
	replayed := o.used[code]
	o.used[code] = true
	o.mu.Unlock()
	sum := sha256.Sum256([]byte(form.Get("code_verifier")))
	proved := given.method == "S256" && base64.RawURLEncoding.EncodeToString(sum[:]) == given.challenge
	if !known || replayed || !proved || script.RejectCode {
		refuse(w, "invalid_grant", code)
		return
	}
	scopes := given.scopes
	if script.Granted != nil {
		scopes = script.Granted
	}
	o.answer(w, given.account, "", scopes, script)
}

func (o *OAuth) renew(w http.ResponseWriter, refresh string, script OAuthScript) {
	o.mu.Lock()
	account, known := o.refresh[refresh]
	o.mu.Unlock()
	if !known || script.RejectRefresh {
		refuse(w, "invalid_grant", refresh)
		return
	}
	keep := refresh
	if script.Rotate {
		keep = ""
		o.mu.Lock()
		delete(o.refresh, refresh)
		o.mu.Unlock()
	}
	o.answer(w, account, keep, nil, script)
}

func (o *OAuth) answer(w http.ResponseWriter, account, keep string, scopes []string, script OAuthScript) {
	o.mu.Lock()
	o.minted++
	access := fmt.Sprintf("%s-access-%d-%s", o.Canary, o.minted, account)
	refresh := keep
	if refresh == "" {
		refresh = fmt.Sprintf("%s-refresh-%d-%s", o.Canary, o.minted, account)
	}
	o.access[access], o.refresh[refresh] = account, account
	o.mu.Unlock()
	body := map[string]any{"access_token": access, "token_type": "Bearer", "refresh_token": refresh}
	if scopes != nil && script.CommaScope {
		body["scope"] = strings.Join(scopes, ",")
	} else if scopes != nil {
		body["scope"] = strings.Join(scopes, " ")
	}
	if script.ExpiresIn > 0 {
		body["expires_in"] = script.ExpiresIn
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(body)
}

func (o *OAuth) revoke(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	o.mu.Lock()
	down := o.script.Down
	o.revoked = append(o.revoked, r.PostForm.Get("token"))
	o.reached = append(o.reached, r.Method+" "+r.URL.Path+" "+r.Header.Get("Content-Type"))
	o.mu.Unlock()
	if down {
		http.Error(w, "down", http.StatusServiceUnavailable)
		return
	}
	w.WriteHeader(http.StatusOK)
}

// revokeCurrent revokes the access token the DELETE carries, as Zendesk's DELETE /api/v2/oauth/tokens/current does,
// and records it.
func (o *OAuth) revokeCurrent(w http.ResponseWriter, r *http.Request) {
	token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	o.mu.Lock()
	down := o.script.Down
	o.revoked = append(o.revoked, token)
	_, known := o.access[token]
	delete(o.access, token)
	o.mu.Unlock()
	switch {
	case down:
		http.Error(w, "down", http.StatusServiceUnavailable)
	case !known:
		http.Error(w, `{"error":"invalid_token"}`, http.StatusUnauthorized)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

// TokenScopes lists the scope field each token request carried, in order, empty for a request with none.
func (o *OAuth) TokenScopes() []string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return append([]string(nil), o.scopes...)
}

func (o *OAuth) api(w http.ResponseWriter, r *http.Request) {
	token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	if token == "" {
		token = r.URL.Query().Get("access_token")
	}
	o.mu.Lock()
	account, known := o.access[token]
	if !known {
		account = "unknown"
	}
	o.calls = append(o.calls, account)
	forced := o.script.Unauthorized > 0
	if forced {
		o.script.Unauthorized--
	}
	o.mu.Unlock()
	if !known || forced {
		http.Error(w, `{"error":"invalid_token"}`, http.StatusUnauthorized)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"account": account, "events": []string{account + "-event"}})
}
