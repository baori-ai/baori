// Package serverid is how a server names itself to Egret and in a viewing link: its public origin from
// BAORI_CONNECTOR_ORIGIN and its name from BAORI_SERVER_NAME, else the host of that origin, port included. Enrolment
// and observed state report both, so Egret signs a viewing link for the name this server checks. The origin is read
// the way the passkey check reads it: https and a host, or http for localhost alone, with no path, query, userinfo or
// fragment. One trailing slash is dropped. A hostile origin is never reported, and a name never goes without its
// origin.
//
// The connector command reads the viewing link's audience from Name, so the name Egret is told and the name the link
// is checked against can never differ.
package serverid

import (
	"net/url"
	"regexp"
	"strings"
)

// The settings the identity is read from.
const (
	OriginSetting = "BAORI_CONNECTOR_ORIGIN"
	NameSetting   = "BAORI_SERVER_NAME"
)

// maxOriginLength is the longest origin the contract takes.
const maxOriginLength = 255

var (
	// originPattern and namePattern are the shapes observed-state.json and enrol-request.json take.
	originPattern = regexp.MustCompile(`^(https://[A-Za-z0-9][A-Za-z0-9.-]{0,252}|http://localhost)(:[0-9]{1,5})?$`)
	namePattern   = regexp.MustCompile(`^[A-Za-z0-9._:-]{1,128}$`)
)

// Identity is what a server reports of itself. Both fields are empty when the server has no usable origin.
type Identity struct {
	Origin string
	Name   string
}

// Of reads the identity from the settings. With no usable origin it is empty, whatever BAORI_SERVER_NAME says,
// because a name is never reported without its origin. The name is the one Name gives, so the name Egret is told and
// the name a viewing link or a statement is checked against are one value.
func Of(env func(string) string) Identity {
	origin := Origin(env(OriginSetting))
	if origin == "" {
		return Identity{}
	}
	return Identity{Origin: origin, Name: Name(env)}
}

// Origin is the origin as it is reported: the text with one trailing slash dropped, or "" when it is not a plain
// https origin (http for localhost), has a path, query, userinfo or fragment, or is longer than the contract takes.
func Origin(raw string) string {
	text := strings.TrimSuffix(raw, "/")
	if text == "" || len(text) > maxOriginLength || !originPattern.MatchString(text) {
		return ""
	}
	parsed, err := url.Parse(text)
	if err != nil || parsed.Host == "" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" ||
		text != parsed.Scheme+"://"+parsed.Host {
		return ""
	}
	return text
}

// Name is this server's name in a viewing link's and a statement's audience: BAORI_SERVER_NAME when it has the
// contract's shape, else the host of its origin with the port when there is one. It is "" when there is no usable
// origin, whatever BAORI_SERVER_NAME says, because a name is never used without the origin it is reported with.
func Name(env func(string) string) string {
	origin := Origin(env(OriginSetting))
	if origin == "" {
		return ""
	}
	if name := env(NameSetting); namePattern.MatchString(name) {
		return name
	}
	parsed, err := url.Parse(origin)
	if err != nil {
		return ""
	}
	return parsed.Host
}

// Missing is the sentence the server prints when it has no usable origin: what is wrong and how to set it. It is ""
// when the origin is usable.
func Missing(env func(string) string) string {
	raw := env(OriginSetting)
	switch {
	case Origin(raw) != "":
		return ""
	case raw == "":
		return "connector: " + OriginSetting + " is not set, so this server enrols without its name. Set " +
			OriginSetting + " to this server's https origin, such as https://runtime.example.com, and Egret shows it " +
			"by that name. Set " + NameSetting + " to give it another name."
	default:
		return "connector: " + OriginSetting + " is not a plain https origin, so it is not sent to Egret. Set it " +
			"to this server's https origin, such as https://runtime.example.com, with no path, query or login."
	}
}
