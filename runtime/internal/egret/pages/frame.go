package pages

import (
	"log/slog"
	"net/http"
	"regexp"
)

// framedOrigin is the one shape of origin the names page may be framed by: https, a lowercase host name and an
// optional port, nothing more. A list, a wildcard, a path, another scheme or a value with a semicolon does not match.
var framedOrigin = regexp.MustCompile(
	`^https://[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?(\.[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)*(:[0-9]{1,5})?$`)

// FrameOrigin reads BAORI_EGRET_ORIGIN at start: the one https origin that may frame the names page, and false for
// any other value, which leaves every page refusing framing. It logs one start line for a value it refuses and for an
// empty one, so the operator sees why the names page cannot be framed.
func FrameOrigin(value string, log *slog.Logger) (string, bool) {
	if log == nil {
		log = slog.Default()
	}
	if framedOrigin.MatchString(value) {
		return value, true
	}
	if value == "" {
		log.Info("BAORI_EGRET_ORIGIN is not set, so no page of this server may be framed")
		return "", false
	}
	log.Warn("BAORI_EGRET_ORIGIN is not one https origin, so no page of this server may be framed",
		"want", "https://host or https://host:port")
	return "", false
}

// headers are every page's: never cached, never indexed, no referrer, and a policy that allows this server's own
// files and, by its hash, the one script the page names. A page is never framed, unless it names a frame origin of
// the one allowed shape: then that origin alone may frame it, X-Frame-Options is left out and the passkey prompt is
// allowed in that frame.
func headers(w http.ResponseWriter, scriptHash, frameOrigin string) {
	scripts := "script-src 'self'"
	if scriptHash != "" {
		scripts += " '" + scriptHash + "'"
	}
	ancestors := "'none'"
	framed := framedOrigin.MatchString(frameOrigin)
	if framed {
		ancestors = frameOrigin
	}
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Robots-Tag", "noindex, nofollow")
	if framed {
		h.Set("Permissions-Policy", `publickey-credentials-get=(self "`+frameOrigin+`")`)
	} else {
		h.Set("X-Frame-Options", "DENY")
	}
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "default-src 'self'; "+scripts+"; frame-ancestors "+ancestors+"; "+
		"base-uri 'none'; form-action 'self'")
}
