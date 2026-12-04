package door_test

import (
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/door"
	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/keys"
)

const refundsPath = "/refunds"

func TestINV6ACallsRepeatKeyIsTheCallerTheRouteAndTheKey(t *testing.T) {
	route := entries.Route{Kind: entries.KindHTTP, Address: refundsPath, RepeatWindow: 60}
	call := door.Repeatable{Key: "order-1042", Body: []byte(`{}`), Now: moment()}
	cases := []struct {
		name    string
		verdict door.Verdict
		want    string
	}{
		{"the dev key", door.Verdict{Dev: true}, "dev\x00http /refunds"},
		{"a named key", door.Verdict{Key: keys.Key{Name: deskName}}, "key:desk\x00http /refunds"},
		{"no key on a public route", door.Verdict{}, "none\x00http /refunds"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := door.CallRepeat(tc.verdict, route, call)
			if got.Scope != tc.want || got.Key != call.Key || got.Digest != door.Digest(call.Body) {
				t.Errorf("got %+v, want scope %q", got, tc.want)
			}
			if got.Window.Seconds() != 60 || !got.Now.Equal(moment()) {
				t.Errorf("got window %s at %s, want 60s at %s", got.Window, got.Now, moment())
			}
		})
	}
}

func TestAC9ADeliverysRepeatKeyIsTheSourceTheConnectionAndTheDeliveryID(t *testing.T) {
	signed := entries.Route{Source: stripeSource, Signing: &entries.Signing{Connection: "pay"}}
	cases := []struct {
		name  string
		route entries.Route
		want  string
	}{
		{"a signed route", signed, "webhook:stripe\x00pay"},
		{"a route with no signing", entries.Route{Source: stripeSource}, "webhook:stripe\x00"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := door.DeliveryRepeat(tc.route, door.Repeatable{Key: "evt_1", Now: moment()})
			if got.Scope != tc.want || got.Key != "evt_1" {
				t.Errorf("got %+v, want scope %q", got, tc.want)
			}
		})
	}
}

func TestAC12TheOtherBodySentenceNamesADeliveryOnAWebhookAndAKeyElsewhere(t *testing.T) {
	cases := []struct{ path, want string }{
		{"/webhooks/stripe", door.OtherDelivery},
		{refundsPath, door.OtherRequest},
	}
	for _, tc := range cases {
		t.Run(tc.path, func(t *testing.T) {
			if got := door.OtherBody(tc.path); got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestAC13TheInputRefusalNamesTheFieldPath(t *testing.T) {
	got := door.InputRefused("/ticket is required")
	if !strings.Contains(got, "/ticket is required") || !strings.HasPrefix(got, "This delivery") {
		t.Errorf("got %q, want the delivery sentence naming /ticket", got)
	}
}

func TestTheBearerIsReadFromTheAuthorizationHeaderOnly(t *testing.T) {
	cases := []struct{ name, header, want string }{
		{"a bearer", "Bearer abc", "abc"},
		{"any case", "bearer  abc ", "abc"},
		{"another scheme", "Basic abc", ""},
		{"no value", "Bearer", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := door.Bearer(tc.header); got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestOnlyReloadAndWorkersAreOperatorOnly(t *testing.T) {
	cases := []struct {
		path string
		want bool
	}{{"/api/reload", true}, {"/api/workers", true}, {"/api/runs", false}}
	for _, tc := range cases {
		t.Run(tc.path, func(t *testing.T) {
			if got := door.OperatorOnly(tc.path); got != tc.want {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestACallerSeesARouteListedByWhatItMayRun(t *testing.T) {
	public := entries.Route{Agent: "order-status", Public: true}
	cases := []struct {
		name    string
		verdict door.Verdict
		want    bool
	}{
		{"the dev key", door.Verdict{Dev: true}, true},
		{"a key for another agent", door.Verdict{Key: keys.Key{Name: deskName}}, false},
		{"no key", door.Verdict{}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.verdict.MayList(public); got != tc.want {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}
}

// @obligation AC-1003
func TestAC1003ACallsRepeatDigestCoversTheDeliveryAddressItPicked(t *testing.T) {
	route := entries.Route{Kind: entries.KindHTTP, Address: refundsPath}
	verdict := door.Verdict{Key: keys.Key{Name: deskName}}
	digest := func(deliver string) string {
		return door.CallRepeat(verdict, route, door.Repeatable{Key: "k", Body: []byte(`{}`), Deliver: deliver}).Digest
	}
	crm, again := digest("crm-hook"), digest("crm-hook")
	if crm == digest("erp-hook") || crm == digest("") {
		t.Error("the same body to another address, or to none, has the same digest")
	}
	if crm != again || digest("") != door.Digest([]byte(`{}`)) {
		t.Error("the same body and address must keep one digest, and a call with no address digests its body alone")
	}
}
