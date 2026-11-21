package framewire

import (
	"errors"
	"net/http"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/drivers/aws"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/broadcast"
	"github.com/baori-ai/baori/runtime/internal/drivers/aws/call"
	"github.com/baori-ai/baori/runtime/internal/stream"
	"github.com/baori-ai/baori/runtime/internal/stream/pusher"
)

// The settings of the broadcasters. Pusher is chosen when its host is set; the WebSocket API when its id is set.
const (
	PusherHost      = "BAORI_PUSHER_HOST"
	PusherAppID     = "BAORI_PUSHER_APP_ID"
	PusherKey       = "BAORI_PUSHER_KEY"
	PusherSecret    = "BAORI_PUSHER_SECRET" //nolint:gosec // the name of a setting, not a credential
	WebSocketAPI    = "BAORI_WEBSOCKET_API"
	WebSocketStage  = "BAORI_WEBSOCKET_STAGE"
	WebSocketRegion = "BAORI_WEBSOCKET_REGION"
	WebSocketSecret = "BAORI_WEBSOCKET_TICKET_SECRET" //nolint:gosec // the name of a setting, not a credential
)

// errTwoBroadcasters refuses a guard told to use both broadcasters, as one hub numbering feeds exactly one.
var errTwoBroadcasters = errors.New("framewire: set the Pusher host or the WebSocket API, not both")

func broadcasterOf(in Inputs) (stream.Broadcaster, []route, error) {
	onPusher, onSocket := in.Env(PusherHost) != "", in.Env(WebSocketAPI) != ""
	switch {
	case onPusher && onSocket:
		return nil, nil, errTwoBroadcasters
	case onPusher:
		return pusherOf(in)
	case onSocket:
		return socketOf(in)
	}
	return nil, nil, nil
}

func pusherOf(in Inputs) (stream.Broadcaster, []route, error) {
	config := pusher.Config{
		Host: in.Env(PusherHost), AppID: in.Env(PusherAppID), Key: in.Env(PusherKey), Secret: in.Env(PusherSecret),
		Now: in.Now,
	}
	if config.AppID == "" || config.Key == "" || config.Secret == "" {
		return nil, nil, missing(PusherAppID, PusherKey, PusherSecret)
	}
	driver := pusher.New(config)
	return driver, []route{{pusher.AuthPattern, func(s Server) http.Handler { return driver.Auth(s.MayReadRun) }}}, nil
}

func socketOf(in Inputs) (stream.Broadcaster, []route, error) {
	stage, region, secret := in.Env(WebSocketStage), in.Env(WebSocketRegion), in.Env(WebSocketSecret)
	if stage == "" || region == "" || secret == "" {
		return nil, nil, missing(WebSocketStage, WebSocketRegion, WebSocketSecret)
	}
	client := &call.Client{
		Settings: aws.From(in.Env, region), Host: in.Env(WebSocketAPI) + ".execute-api", Service: "execute-api",
		Credentials: in.Env,
	}
	driver := broadcast.New(broadcast.Config{
		Client: client, Stage: stage, Events: in.Store, Refs: in.Hub.Refs(), Secret: []byte(secret), Now: in.Now,
	})
	return driver, []route{
		{broadcast.TicketPattern, func(s Server) http.Handler { return driver.Tickets(s.MayReadRun) }},
		{broadcast.MessagePattern, func(Server) http.Handler { return driver.Messages() }},
	}, nil
}

func missing(names ...string) error {
	return errors.New("framewire: each of these settings must be set: " + strings.Join(names, ", "))
}
