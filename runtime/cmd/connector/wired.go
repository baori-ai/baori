package main

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
)

// errNotWired is a public address about to serve with a seam left nil or a stand-in fake: the connector stops.
var errNotWired = errors.New("the connector is not wired")

// fakesPackage is the package whose Fake* types stand in for the seams in tests, never at serve time.
const fakesPackage = "/internal/egret/seams"

// optionalSeam names the fields that may be nil at serve time, each with why: the server passkey with no origin set
// (production releases and widenings then wait), the statement log, whose nil records into the connector state, and
// the pipeline's trusted root, whose nil reads the root this build ships, and the run log with its nonces, nil with no
// run log folder set (the run log read is then not served).
func optionalSeam(name string) bool {
	switch name {
	case "passkeys", "Statements", "Root", "runLogs", "nonces":
		return true
	}
	return false
}

// checkWired refuses to serve the public address when any part of the chain, the runtime road or the apply pipeline
// is nil or a test fake: every route then runs on the real stores, verifiers and runner. The server passkey may be
// nil only when no origin is set.
func checkWired(on public) error {
	var problems []string
	problems = append(problems, nilOrFake("chain", reflect.ValueOf(on.chain))...)
	if on.road == nil || on.pipe == nil {
		return fmt.Errorf("%w: the runtime road or the apply pipeline is missing", errNotWired)
	}
	problems = append(problems, nilOrFake("road", reflect.ValueOf(on.road).Elem())...)
	problems = append(problems, nilOrFake("pipeline", reflect.ValueOf(on.pipe).Elem())...)
	if on.road.passkeys == nil && on.road.origin != "" {
		problems = append(problems, "road.passkeys")
	}
	if len(problems) > 0 {
		return fmt.Errorf("%w: %s", errNotWired, strings.Join(problems, ", "))
	}
	return nil
}

// nilOrFake names every pointer, interface, map or func field of a struct that is nil or holds a seams fake. The
// pipeline's unexported fields are its own state, made as it runs, so they are left out.
func nilOrFake(owner string, value reflect.Value) []string {
	var problems []string
	for i := range value.NumField() {
		field := value.Type().Field(i)
		if !field.IsExported() && owner == "pipeline" {
			continue
		}
		if problem := problemOf(value.Field(i), field.Name); problem != "" {
			problems = append(problems, owner+"."+problem)
		}
	}
	return problems
}

// problemOf names a field that is nil and not optional, or holds a fake; empty when it is wired.
func problemOf(field reflect.Value, name string) string {
	switch field.Kind() { //nolint:exhaustive // only the kinds that can be nil or hold a fake
	case reflect.Pointer, reflect.Interface, reflect.Map, reflect.Func:
	default:
		return ""
	}
	switch {
	case field.IsNil() && optionalSeam(name), !field.IsNil() && !isFake(field):
		return ""
	case field.IsNil():
		return name
	default:
		return name + " is a fake"
	}
}

// isFake says whether a field holds one of the seams package's Fake* types.
func isFake(field reflect.Value) bool {
	held := field.Type()
	if field.Kind() == reflect.Interface {
		held = field.Elem().Type()
	}
	for held.Kind() == reflect.Pointer {
		held = held.Elem()
	}
	return strings.HasSuffix(held.PkgPath(), fakesPackage) && strings.HasPrefix(held.Name(), "Fake")
}
