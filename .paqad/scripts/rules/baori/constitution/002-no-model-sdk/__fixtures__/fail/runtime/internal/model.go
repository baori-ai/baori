package internal

import (
	"net/http"
)

const endpoint = "https://api.openai.com/v1/chat/completions"

func Ask() (*http.Response, error) {
	return http.Get(endpoint)
}
