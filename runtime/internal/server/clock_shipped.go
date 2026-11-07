//go:build !testclock

package server

import "net/http"

// testRoutes adds nothing: a shipped guard has no way to set its clock from outside.
func (*Server) testRoutes(*http.ServeMux) {}
