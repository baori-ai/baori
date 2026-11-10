package anthropic

import "net/http"

const endpoint = "https://api.anthropic.com/v1/messages"

func Ask() (*http.Response, error) {
	return http.Get(endpoint)
}
