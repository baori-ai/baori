package digitalocean

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"

	"github.com/baori-ai/baori/runtime/internal/drivers/rest"
)

const pageSize = "200"

const fieldName = "name"

// each reads every page of a listing at path and hands each item under key to take. DigitalOcean names the next page
// in links.pages.next.
func (d *Driver) each(ctx context.Context, path, key string, take func(json.RawMessage) error) error {
	first := rest.Request{Method: http.MethodGet, Path: path, Query: url.Values{"per_page": {pageSize}}}
	return d.api().Pages(ctx, first, func(answer rest.Answer) (*rest.Request, error) {
		next, err := pageOf(answer, key, take)
		if err != nil || next == "" {
			return nil, err
		}
		return &rest.Request{Method: http.MethodGet, Path: next}, nil
	})
}

func pageOf(answer rest.Answer, key string, take func(json.RawMessage) error) (string, error) {
	var page struct {
		Links struct {
			Pages struct {
				Next string `json:"next"`
			} `json:"pages"`
		} `json:"links"`
	}
	if err := answer.Decode(&page); err != nil {
		return "", err
	}
	var body map[string]json.RawMessage
	if err := answer.Decode(&body); err != nil {
		return "", err
	}
	var items []json.RawMessage
	if raw := body[key]; len(raw) > 0 {
		if err := json.Unmarshal(raw, &items); err != nil {
			return "", err
		}
	}
	for _, item := range items {
		if err := take(item); err != nil {
			return "", err
		}
	}
	return page.Links.Pages.Next, nil
}

func (d *Driver) get(ctx context.Context, path string, out any) error {
	_, err := d.api().Call(ctx, rest.Request{Method: http.MethodGet, Path: path}, out)
	return err
}

func (d *Driver) send(ctx context.Context, method, path string, body, out any) error {
	_, err := d.api().Call(ctx, rest.Request{Method: method, Path: path, JSON: body}, out)
	return err
}

func (d *Driver) getWith(ctx context.Context, path string, query url.Values, out any) error {
	_, err := d.api().Call(ctx, rest.Request{Method: http.MethodGet, Path: path, Query: query}, out)
	return err
}
