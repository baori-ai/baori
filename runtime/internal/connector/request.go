package connector

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/connections"
)

// withFixed adds each input field whose schema holds one const value, such as alt=media on a download, so a package
// can name a fixed query the source ability does not give.
func withFixed(input json.RawMessage, given map[string]any) map[string]any {
	var described struct {
		Properties map[string]map[string]any `json:"properties"`
	}
	_ = json.Unmarshal(input, &described)
	filled := map[string]any{}
	for name, property := range described.Properties {
		if fixed, ok := property["const"]; ok {
			filled[name] = fixed
		}
	}
	for name, value := range given {
		filled[name] = value
	}
	return filled
}

// requestOf fills the path's {fields} from the input and sends the rest as the query of a GET or the JSON body of a
// POST that only queries.
func requestOf(server string, tool connections.Tool, input map[string]any) (string, []byte, error) {
	path, rest := tool.Path, map[string]any{}
	for name, value := range input {
		placeholder := "{" + name + "}"
		if strings.Contains(path, placeholder) {
			path = strings.ReplaceAll(path, placeholder, url.PathEscape(fmt.Sprint(value)))
			continue
		}
		rest[name] = value
	}
	if strings.Contains(path, "{") {
		return "", nil, errors.New("the path of the tool needs a field the input does not give")
	}
	address := strings.TrimSuffix(server, "/") + path
	if tool.Method != http.MethodGet {
		body, err := json.Marshal(rest)
		return address, body, err
	}
	query := url.Values{}
	for name, value := range rest {
		query.Set(name, fmt.Sprint(value))
	}
	if len(query) > 0 {
		address += "?" + query.Encode()
	}
	return address, nil, nil
}
