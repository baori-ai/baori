package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
)

// ErrNoImage is an image build that ended without naming the image it made.
var ErrNoImage = errors.New("engine: the image build named no image")

// PutArchive unpacks a tar stream into dir of a container, which may be a created container that has not started.
func (c *Client) PutArchive(ctx context.Context, id, dir string, tar io.Reader) error {
	answer, err := c.send(ctx, request{
		method: http.MethodPut, path: "/containers/" + url.PathEscape(id) + "/archive?path=" + url.QueryEscape(dir),
		body: tar, kind: "application/x-tar",
	})
	if err != nil {
		return err
	}
	return answer.Body.Close()
}

// Archive reads path of a container as a tar stream. The caller closes it.
func (c *Client) Archive(ctx context.Context, id, path string) (io.ReadCloser, error) {
	answer, err := c.send(ctx, request{
		method: http.MethodGet, path: "/containers/" + url.PathEscape(id) + "/archive?path=" + url.QueryEscape(path),
	})
	if err != nil {
		return nil, err
	}
	return answer.Body, nil
}

// ImageBuild is one image build: the tag it gets and the tar context holding its Dockerfile. The engine builds it
// with no network and pulls nothing.
type ImageBuild struct {
	Tag     string
	Context io.Reader
}

// BuildImage builds an image from a tar context and gives the image id the engine names.
func (c *Client) BuildImage(ctx context.Context, build ImageBuild) (string, error) {
	query := url.Values{"t": {build.Tag}, "networkmode": {"none"}, "pull": {"0"}, "rm": {"1"}, "forcerm": {"1"}}
	answer, err := c.send(ctx, request{
		method: http.MethodPost, path: "/build?" + query.Encode(), body: build.Context, kind: "application/x-tar",
	})
	if err != nil {
		return "", err
	}
	defer func() { _ = answer.Body.Close() }()
	return imageOf(answer.Body)
}

// buildMessage is one line of the engine's build stream: an error, or the id of the image made.
type buildMessage struct {
	Error string `json:"error"`
	Aux   struct {
		ID string `json:"ID"`
	} `json:"aux"`
}

func imageOf(stream io.Reader) (string, error) {
	decoder := json.NewDecoder(stream)
	id := ""
	for {
		var message buildMessage
		err := decoder.Decode(&message)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return "", fmt.Errorf("engine: the image build stream does not read: %w", err)
		}
		if message.Error != "" {
			return "", fmt.Errorf("engine: the image build failed: %s", message.Error)
		}
		if message.Aux.ID != "" {
			id = message.Aux.ID
		}
	}
	if id == "" {
		return "", ErrNoImage
	}
	return id, nil
}

// RemoveImage removes an image by id or tag. An image that is gone is not an error.
func (c *Client) RemoveImage(ctx context.Context, ref string) error {
	return gone(c.exchange(ctx, http.MethodDelete, "/images/"+url.PathEscape(ref)+"?force=true", nil, nil))
}
