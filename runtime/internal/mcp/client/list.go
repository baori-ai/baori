package client

import (
	"context"
	"encoding/json"
	"fmt"
)

// Tool is one tool as the server lists it. The name is the server's own and is not judged here.
type Tool struct {
	Name         string          `json:"name"`
	Description  string          `json:"description"`
	InputSchema  json.RawMessage `json:"inputSchema"`
	OutputSchema json.RawMessage `json:"outputSchema,omitempty"`
}

// Listing is a server's whole tool list and the protocol version it agreed to.
type Listing struct {
	Protocol string `json:"protocol"`
	Tools    []Tool `json:"tools"`
}

type page struct {
	Tools      *[]Tool `json:"tools"`
	NextCursor string  `json:"nextCursor"`
}

func isObject(raw json.RawMessage) bool {
	var object map[string]any
	return json.Unmarshal(raw, &object) == nil && object != nil
}

func checkTools(tools []Tool) error {
	for _, tool := range tools {
		if tool.Name == "" || !isObject(tool.InputSchema) {
			return fmt.Errorf("%w: its tool list holds a tool with no name or no input schema", ErrProtocol)
		}
		if tool.OutputSchema != nil && !isObject(tool.OutputSchema) {
			return fmt.Errorf("%w: its tool list holds an output schema that is not an object", ErrProtocol)
		}
	}
	return nil
}

func (s *session) page(ctx context.Context, cursor string) (page, error) {
	params := map[string]any{}
	if cursor != "" {
		params["cursor"] = cursor
	}
	raw, err := s.request(ctx, methodList, params)
	if err != nil {
		return page{}, err
	}
	var got page
	if err := json.Unmarshal(raw, &got); err != nil || got.Tools == nil {
		return page{}, fmt.Errorf("%w: its tool list cannot be read", ErrProtocol)
	}
	return got, checkTools(*got.Tools)
}

// List fetches the server's whole tool list, following every page to the end. A page that fails gives no list.
func (c *Client) List(ctx context.Context) (Listing, error) {
	ctx, cancel := c.bounded(ctx)
	defer cancel()
	s, err := c.open(ctx)
	if err != nil {
		return Listing{}, c.named(ctx, err)
	}
	listing := Listing{Protocol: mcpVersion(), Tools: []Tool{}}
	cursor := ""
	for range maxPages {
		got, err := s.page(ctx, cursor)
		if err != nil {
			return Listing{}, c.named(ctx, err)
		}
		listing.Tools = append(listing.Tools, *got.Tools...)
		if got.NextCursor == "" {
			return listing, nil
		}
		cursor = got.NextCursor
	}
	return Listing{}, c.named(ctx, fmt.Errorf("%w: its tool list has more than %d pages", ErrProtocol, maxPages))
}
