// Package apigw is an environment's front door and WebSocket API in Amazon API Gateway: an HTTP API whose default
// route proxies every call to the function's live alias, and a WebSocket API whose connect, disconnect and default
// routes do the same. An API is found by its name before one is created, so a retried attach makes one of each.
package apigw

import (
	"context"
	"net/http"
	"net/url"

	"github.com/baori-ai/baori/runtime/internal/drivers/aws/call"
)

// Service is the signing name and host of API Gateway.
const Service = "apigateway"

// The protocols of the two APIs.
const (
	HTTP      = "HTTP"
	WebSocket = "WEBSOCKET"
)

// Stage is the WebSocket API's one stage, deployed on every change.
const Stage = "live"

const (
	apis    = "/v2/apis"
	keyTags = "tags"
)

// API is a created API: its id, its address and its protocol.
type API struct {
	ID       string            `json:"apiId"`
	Name     string            `json:"name"`
	Endpoint string            `json:"apiEndpoint"`
	Protocol string            `json:"protocolType"`
	Tags     map[string]string `json:"tags"`
}

// Client is the API Gateway v2 API.
type Client struct {
	Call *call.Client
}

func (c Client) rest(ctx context.Context, method, path string, in, out any) error {
	return c.Call.REST(ctx, method, path, nil, in, out)
}

// Find gives the API with the name and protocol, and whether it is there, reading every page of the account's APIs.
func (c Client) Find(ctx context.Context, name, protocol string) (API, bool, error) {
	token := ""
	for {
		var listed struct {
			Items []API  `json:"items"`
			Next  string `json:"nextToken"`
		}
		var query url.Values
		if token != "" {
			query = url.Values{"nextToken": {token}}
		}
		if err := c.Call.REST(ctx, http.MethodGet, apis, query, nil, &listed); err != nil {
			return API{}, false, err
		}
		for _, api := range listed.Items {
			if api.Name == name && api.Protocol == protocol {
				return api, true, nil
			}
		}
		if token = listed.Next; token == "" {
			return API{}, false, nil
		}
	}
}

// FrontDoor gives the HTTP API that proxies every call to the function, creating it with its default route and
// auto-deployed default stage the first time.
func (c Client) FrontDoor(ctx context.Context, name, function string, tags map[string]string) (API, error) {
	if found, there, err := c.Find(ctx, name, HTTP); err != nil || there {
		return found, err
	}
	var created API
	err := c.rest(ctx, http.MethodPost, apis, map[string]any{
		"name": name, "protocolType": HTTP, "target": function, keyTags: tags,
	}, &created)
	return created, err
}

type integration struct {
	ID string `json:"integrationId"`
}

// Socket gives the WebSocket API whose routes all reach the function, creating it with its routes and live stage the
// first time.
func (c Client) Socket(ctx context.Context, name, function string, tags map[string]string) (API, error) {
	if found, there, err := c.Find(ctx, name, WebSocket); err != nil || there {
		return found, err
	}
	var created API
	if err := c.rest(ctx, http.MethodPost, apis, map[string]any{
		"name": name, "protocolType": WebSocket, "routeSelectionExpression": "$request.body.action", keyTags: tags,
	}, &created); err != nil {
		return API{}, err
	}
	var target integration
	if err := c.rest(ctx, http.MethodPost, apis+"/"+created.ID+"/integrations", map[string]string{
		"integrationType": "AWS_PROXY", "integrationUri": function, "integrationMethod": "POST",
	}, &target); err != nil {
		return API{}, err
	}
	for _, route := range []string{"$connect", "$disconnect", "$default"} {
		if err := c.rest(ctx, http.MethodPost, apis+"/"+created.ID+"/routes", map[string]string{
			"routeKey": route, "target": "integrations/" + target.ID,
		}, nil); err != nil {
			return API{}, err
		}
	}
	err := c.rest(ctx, http.MethodPost, apis+"/"+created.ID+"/stages", map[string]any{
		"stageName": Stage, "autoDeploy": true, keyTags: tags,
	}, nil)
	return created, err
}

// Delete removes an API; one already gone counts as removed.
func (c Client) Delete(ctx context.Context, id string) error {
	err := c.rest(ctx, http.MethodDelete, apis+"/"+id, nil, nil)
	if call.IsStatus(err, http.StatusNotFound) {
		return nil
	}
	return err
}
