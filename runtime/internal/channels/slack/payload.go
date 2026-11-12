package slack

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/channels"
)

// payload is the part of Slack's interactivity payload a press reads: a button's block_actions, the change view's
// view_submission or view_closed. The response_url it also carries is never read.
type payload struct {
	Type    string `json:"type"`
	Trigger string `json:"trigger_id"`
	User    struct {
		ID string `json:"id"`
	} `json:"user"`
	Container struct {
		Channel string `json:"channel_id"`
		TS      string `json:"message_ts"`
	} `json:"container"`
	Actions []struct {
		ID    string `json:"action_id"`
		Value string `json:"value"`
	} `json:"actions"`
	View struct {
		Callback string `json:"callback_id"`
		Metadata string `json:"private_metadata"`
		State    struct {
			Values map[string]map[string]struct {
				Value string `json:"value"`
			} `json:"values"`
		} `json:"state"`
	} `json:"view"`
}

// Pressed reads a verified form body, payload=<JSON>, into a press. The approval and revision come from the button's
// value or the view's metadata only; the user is the payload's own.
func Pressed(body []byte) (channels.Press, error) {
	form, err := url.ParseQuery(string(body))
	if err != nil {
		return channels.Press{}, fmt.Errorf("%w: %w", channels.ErrNotAPress, err)
	}
	var p payload
	if err := json.Unmarshal([]byte(form.Get("payload")), &p); err != nil {
		return channels.Press{}, fmt.Errorf("%w: %w", channels.ErrNotAPress, err)
	}
	switch p.Type {
	case "block_actions":
		return buttonPress(p)
	case "view_submission", "view_closed":
		return viewPress(p)
	default:
		return channels.Press{}, channels.ErrNotAPress
	}
}

func buttonPress(p payload) (channels.Press, error) {
	if len(p.Actions) != 1 {
		return channels.Press{}, channels.ErrNotAPress
	}
	action := p.Actions[0]
	if action.ID != channels.PressApprove && action.ID != channels.PressRefuse && action.ID != channels.PressChange {
		return channels.Press{}, channels.ErrNotAPress
	}
	approval, revision, ok := splitValue(action.Value)
	if !ok {
		return channels.Press{}, channels.ErrNotAPress
	}
	return channels.Press{
		Kind: action.ID, User: p.User.ID, Approval: approval, Revision: revision, Trigger: p.Trigger,
		Ref: p.Container.Channel + ":" + p.Container.TS,
	}, nil
}

func viewPress(p payload) (channels.Press, error) {
	approval, revision, ok := splitValue(p.View.Metadata)
	if p.View.Callback != changeCallback || !ok {
		return channels.Press{}, channels.ErrNotAPress
	}
	if p.Type == "view_closed" {
		return channels.Press{Kind: channels.PressClosed, User: p.User.ID, Approval: approval, Revision: revision}, nil
	}
	change := map[string]string{}
	for field, inputs := range p.View.State.Values {
		for _, input := range inputs {
			change[field] = strings.TrimSpace(input.Value)
		}
	}
	return channels.Press{
		Kind: channels.PressSubmit, User: p.User.ID, Approval: approval, Revision: revision, Change: change,
	}, nil
}

func splitValue(value string) (string, int, bool) {
	approval, rev, found := strings.Cut(value, ":")
	revision, err := strconv.Atoi(rev)
	return approval, revision, found && err == nil && approval != ""
}

// encoded writes a body as Slack reads it, with no HTML escaping of the markup a card uses.
func encoded(value any) []byte {
	var buffer bytes.Buffer
	encoder := json.NewEncoder(&buffer)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(value); err != nil {
		return []byte("{}")
	}
	return bytes.TrimSuffix(buffer.Bytes(), []byte("\n"))
}
