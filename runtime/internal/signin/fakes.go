package signin

import "net/url"

// fakesCode stands for the code a vendor would have sent back, on fakes where there is none.
const fakesCode = "fakes"

// codeField is the query field the code comes back in.
const codeField = "code"

// next is where the person's browser goes once a link is taken: the vendor's authorize address, or on fakes straight
// back to the redirect page with a code no vendor made, since on fakes there is no vendor, client id or token.
func (s *Service) next(connection, state, verifier string) string {
	if !s.cfg.Fakes {
		return s.authorizeAddress(connection, state, verifier)
	}
	return s.RedirectAddress() + "?" + url.Values{"state": {state}, codeField: {fakesCode}}.Encode()
}
