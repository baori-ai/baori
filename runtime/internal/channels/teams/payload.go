package teams

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/baori-ai/baori/runtime/internal/channels"
)

// The invokes a press arrives as: a card button, the change form asked for, and the change form sent.
const (
	invokeAction = "adaptiveCard/action"
	invokeFetch  = "task/fetch"
	invokeSubmit = "task/submit"
)

// activity is the part of a Bot Framework invoke a press reads. The person is their directory object id and the
// organisation is the conversation's tenant.
type activity struct {
	Type       string `json:"type"`
	Name       string `json:"name"`
	ServiceURL string `json:"serviceUrl"`
	From       struct {
		ID  string `json:"id"`
		AAD string `json:"aadObjectId"`
	} `json:"from"`
	Conversation struct {
		ID     string `json:"id"`
		Tenant string `json:"tenantId"`
	} `json:"conversation"`
	Value struct {
		Action struct {
			Verb string         `json:"verb"`
			Data map[string]any `json:"data"`
		} `json:"action"`
		Data map[string]any `json:"data"`
	} `json:"value"`
}

// reader reads the presses of one connection: its tenant, and the check of a reply address through its fence.
type reader struct {
	tenant string
	reach  func(host string) error
}

// pressed reads a verified invoke into a press. The approval and revision come from the button's or the form's data
// only; the user is the activity's own directory id. A reply address outside the connection's hosts is ErrOutside,
// and a press from another tenant is marked foreign.
func (r reader) pressed(body []byte) (channels.Press, error) {
	var a activity
	if err := json.Unmarshal(body, &a); err != nil || a.Type != "invoke" {
		return channels.Press{}, channels.ErrNotAPress
	}
	address, err := url.Parse(a.ServiceURL)
	if err != nil || address.Scheme != "https" || r.reach == nil || r.reach(address.Hostname()) != nil {
		return channels.Press{}, channels.ErrOutside
	}
	press, err := pressOf(a)
	if err != nil {
		return channels.Press{}, err
	}
	press.User, press.Foreign = a.From.AAD, r.tenant == "" || a.Conversation.Tenant != r.tenant
	return press, nil
}

func pressOf(a activity) (channels.Press, error) {
	switch {
	case a.Name == invokeAction && (a.Value.Action.Verb == channels.PressApprove ||
		a.Value.Action.Verb == channels.PressRefuse):
		return button(a, a.Value.Action.Verb, a.Value.Action.Data)
	case a.Name == invokeFetch && a.Value.Data[keyVerb] == channels.PressChange:
		return button(a, channels.PressChange, a.Value.Data)
	case a.Name == invokeSubmit:
		return submitted(a.Value.Data)
	default:
		return channels.Press{}, channels.ErrNotAPress
	}
}

func button(a activity, kind string, data map[string]any) (channels.Press, error) {
	approval, revision, ok := splitMeta(data[keyMeta])
	if !ok {
		return channels.Press{}, channels.ErrNotAPress
	}
	return channels.Press{
		Kind: kind, Approval: approval, Revision: revision, Trigger: a.From.ID, Ref: a.Conversation.ID,
	}, nil
}

// submitted reads the change form sent: every field but the form's own data is a change, checked in the guard. A
// form sent with no field at all changes nothing, as when it was closed.
func submitted(data map[string]any) (channels.Press, error) {
	approval, revision, ok := splitMeta(data[keyMeta])
	if !ok {
		return channels.Press{}, channels.ErrNotAPress
	}
	change := map[string]string{}
	for name, given := range data {
		if name != keyMeta && name != keyTeams {
			change[name] = strings.TrimSpace(fmt.Sprint(given))
		}
	}
	if len(change) == 0 {
		return channels.Press{Kind: channels.PressClosed, Approval: approval, Revision: revision}, nil
	}
	return channels.Press{Kind: channels.PressSubmit, Approval: approval, Revision: revision, Change: change}, nil
}

func splitMeta(value any) (string, int, bool) {
	text, _ := value.(string)
	approval, rev, found := strings.Cut(text, ":")
	revision, err := strconv.Atoi(rev)
	return approval, revision, found && err == nil && approval != ""
}

// Activity is a press as Teams sends it to the bot: an invoke from the person's directory id in the tenant given,
// with the reply address given.
func Activity(press channels.Press, tenant, serviceURL string) []byte {
	meta := press.Approval + ":" + strconv.Itoa(press.Revision)
	a := block{
		keyType: "invoke", "serviceUrl": serviceURL, "from": block{"id": press.Trigger, "aadObjectId": press.User},
		"conversation": block{"id": press.Ref, "tenantId": tenant}, "channelId": keyTeams,
	}
	switch press.Kind {
	case channels.PressSubmit, channels.PressClosed:
		data := block{keyMeta: meta}
		for name, given := range press.Change {
			data[name] = given
		}
		a["name"], a[keyValue] = invokeSubmit, block{keyType: invokeSubmit, keyData: data}
	case channels.PressChange:
		a["name"], a[keyValue] = invokeFetch, block{keyType: invokeFetch, keyData: block{
			keyTeams: block{keyType: invokeFetch}, keyVerb: press.Kind, keyMeta: meta,
		}}
	default:
		a["name"], a[keyValue] = invokeAction, block{"action": block{
			keyType: executeKind, keyVerb: press.Kind, keyData: block{keyMeta: meta},
		}}
	}
	return encoded(a)
}
