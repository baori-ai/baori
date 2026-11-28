package server

import "net/http"

// Owner names the caller of a mounted owner's route and says whether it has full access, the same check the owner's
// sign-in and subject routes make, with no step-up, as the delivery resend route takes it.
func (s *Server) Owner(r *http.Request) (string, bool) {
	return ownerOf(r)
}
