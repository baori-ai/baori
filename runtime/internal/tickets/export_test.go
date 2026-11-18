package tickets

import "encoding/base64"

// SignedOver signs any body as a token, so a test can reach the checks after the signature.
func SignedOver(key []byte, body string) string {
	return body + "." + base64.RawURLEncoding.EncodeToString(sign(key, body))
}
