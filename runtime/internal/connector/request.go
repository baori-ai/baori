package connector

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strconv"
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

// withDefaults fills each field a package tool's schema gives a default and the input leaves out, inside every object
// the input gives, so an add-comment with no public flag is sent as an internal note.
func withDefaults(input json.RawMessage, given map[string]any) map[string]any {
	var described map[string]any
	_ = json.Unmarshal(input, &described)
	return defaulted(described, given)
}

func defaulted(schema, given map[string]any) map[string]any {
	properties, _ := schema["properties"].(map[string]any)
	filled := maps.Clone(given)
	for name, raw := range properties {
		property, _ := raw.(map[string]any)
		value, present := filled[name]
		if fallback, ok := property["default"]; ok && !present {
			filled[name] = fallback
		}
		if inner, ok := value.(map[string]any); ok && present {
			filled[name] = defaulted(property, inner)
		}
	}
	return filled
}

// composed assembles a query parameter from plain fields: the fixed first term, then each given field after its
// prefix, in the order of the field names. The fields leave the plain query.
func composed(compose *connections.Compose, query map[string]any) map[string]any {
	if compose == nil {
		return query
	}
	terms, rest := []string{compose.First}, map[string]any{}
	for name, value := range query {
		if _, ok := compose.Terms[name]; !ok {
			rest[name] = value
		}
	}
	for _, name := range slices.Sorted(maps.Keys(compose.Terms)) {
		if value, ok := query[name]; ok {
			terms = append(terms, compose.Terms[name]+fmt.Sprint(value))
		}
	}
	rest[compose.Param] = strings.Join(terms, " ")
	return rest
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

// errPathValue marks a path field whose value could leave its own segment.
var errPathValue = errors.New("a path field holds a value the guard will not put in the address")

// outbound is one request a tool call sends: the same on every attempt, so a retried write sends byte-identical
// bodies.
type outbound struct {
	method  string
	address string
	body    []byte
	media   string
	headers map[string]string
}

// segment percent-encodes one path value so it stays one segment: a dot segment or an empty one is refused.
func segment(value any) (string, error) {
	text := fmt.Sprint(value)
	if text == "" || text == "." || text == ".." {
		return "", errPathValue
	}
	return url.PathEscape(text), nil
}

func fillPath(path string, fields map[string]any) (string, error) {
	filled := path
	for name, value := range fields {
		escaped, err := segment(value)
		if err != nil {
			return "", fmt.Errorf("%w: %s", err, name)
		}
		filled = strings.ReplaceAll(filled, "{"+name+"}", escaped)
	}
	if strings.Contains(filled, "{") {
		return "", errors.New("the path of the tool needs a field the input does not give")
	}
	return filled, nil
}

// addressOf fills the path's fields and the query into the server's address, and checks the host did not move.
func addressOf(server, path string, fields, query map[string]any) (string, error) {
	base, err := url.Parse(strings.TrimSuffix(server, "/"))
	if err != nil || base.Scheme != "https" || base.Host == "" {
		return "", errors.New("the connection has no https server to call. Run baori build again")
	}
	filled, err := fillPath(path, fields)
	if err != nil {
		return "", err
	}
	values := url.Values{}
	for name, value := range query {
		values.Set(name, fmt.Sprint(value))
	}
	address, err := url.Parse(base.String() + filled)
	if err != nil || address.Host != base.Host || address.Scheme != base.Scheme {
		return "", fmt.Errorf("%w: the address would leave its host", errPathValue)
	}
	address.RawQuery = values.Encode()
	return address.String(), nil
}

// formOf writes a body as a form, nested objects and lists as name[key] and name[0], keys in order.
func formOf(prefix string, value any, into url.Values) {
	switch held := value.(type) {
	case map[string]any:
		names := make([]string, 0, len(held))
		for name := range held {
			names = append(names, name)
		}
		slices.Sort(names)
		for _, name := range names {
			formOf(nested(prefix, name), held[name], into)
		}
	case []any:
		for at, one := range held {
			formOf(nested(prefix, strconv.Itoa(at)), one, into)
		}
	case nil:
	default:
		into.Add(prefix, fmt.Sprint(held))
	}
}

func nested(prefix, name string) string {
	if prefix == "" {
		return name
	}
	return prefix + "[" + name + "]"
}

func bodyOf(request *connections.Request, fields map[string]any) any {
	switch request.Body {
	case connections.BodyWhole:
		return fields["body"]
	case connections.BodyNone:
		return nil
	}
	if len(fields) == 0 {
		return nil
	}
	return fields
}

// encode writes a body as the request block says, JSON unless it names a form.
func encode(request *connections.Request, body any) ([]byte, string, error) {
	if body == nil {
		return nil, "", nil
	}
	if request.Encoding == connections.EncodingForm {
		values := url.Values{}
		formOf("", body, values)
		return []byte(values.Encode()), "application/x-www-form-urlencoded", nil
	}
	written, err := json.Marshal(body)
	return written, mediaJSON, err
}

// split sorts the input fields into the path, the query and the rest, which is the body.
func split(request *connections.Request, input map[string]any) (map[string]any, map[string]any, map[string]any) {
	path, query, rest := map[string]any{}, map[string]any{}, map[string]any{}
	for name, value := range input {
		switch request.In[name] {
		case connections.InPath:
			path[name] = value
		case connections.InQuery:
			query[name] = value
		default:
			rest[name] = value
		}
	}
	return path, query, rest
}

// outboundOf builds the request of one tool call from its request block, with the operation id as the idempotency
// key where the tool or the connection names one.
func outboundOf(server string, tool connections.Tool, key string, input map[string]any, operation string) (
	outbound, error,
) {
	request := tool.Request
	path, query, rest := split(request, input)
	query = composed(request.Compose, query)
	made := outbound{method: tool.Method, headers: map[string]string{}}
	if operation != "" && request.Idempotency != nil && request.Idempotency.Field != "" &&
		request.Body != connections.BodyNone {
		rest[request.Idempotency.Field] = operation
	}
	address, err := addressOf(server, tool.Path, path, query)
	if err != nil {
		return made, err
	}
	made.address = address
	if operation != "" && key != "" {
		made.headers[key] = operation
	}
	made.body, made.media, err = encode(request, bodyOf(request, rest))
	return made, err
}
