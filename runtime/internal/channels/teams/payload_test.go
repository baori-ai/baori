package teams

import (
	"errors"
	"strings"
	"testing"

	"github.com/baori-ai/baori/runtime/internal/channels"
)

func approve() channels.Press {
	return channels.Press{
		Kind: channels.PressApprove, User: saraAAD, Approval: approvalOne, Revision: 1, Trigger: teamsGuest,
		Ref: fakeThread + threadMark + "1",
	}
}

func TestAC37APressFromAnotherTenantIsMarkedForeign(t *testing.T) {
	r := reader{tenant: tenant, reach: reach}
	got, err := r.pressed(Activity(approve(), otherOrg, FakeService))
	if err != nil || !got.Foreign || got.User != saraAAD {
		t.Fatalf("got %+v %v, want a foreign press", got, err)
	}
	unset := reader{reach: reach}
	if got, _ := unset.pressed(Activity(approve(), "", FakeService)); !got.Foreign {
		t.Error("got a press taken by a connection with no tenant, want every press foreign")
	}
	if got, _ := r.pressed(Activity(approve(), tenant, FakeService)); got.Foreign {
		t.Error("got a press from the connection's tenant marked foreign")
	}
}

func TestAC42AReplyAddressOutsideTheDeclaredHostsIsOutside(t *testing.T) {
	r := reader{tenant: tenant, reach: reach}
	for _, address := range []string{
		"https://evil.example/teams/", "http://smba.trafficmanager.net/teams/", "%zz", "",
	} {
		if _, err := r.pressed(Activity(approve(), tenant, address)); !errors.Is(err, channels.ErrOutside) {
			t.Errorf("%q: got %v, want outside", address, err)
		}
	}
	unchecked := reader{tenant: tenant}
	if _, err := unchecked.pressed(Activity(approve(), tenant, FakeService)); !errors.Is(err, channels.ErrOutside) {
		t.Errorf("got %v, want a reader with no fence to refuse every address", err)
	}
}

func TestAnInvokeThatIsNoPressOfACardIsNotAPress(t *testing.T) {
	r := reader{tenant: tenant, reach: reach}
	bodies := []string{
		`{"type":"message","serviceUrl":"` + FakeService + `"}`,
		`{"type":"invoke","name":"composeExtension/query","serviceUrl":"` + FakeService + `"}`,
		`{"type":"invoke","name":"adaptiveCard/action","serviceUrl":"` + FakeService +
			`","value":{"action":{"verb":"delete","data":{"baori":"apr_1:1"}}}}`,
		`{"type":"invoke","name":"adaptiveCard/action","serviceUrl":"` + FakeService +
			`","value":{"action":{"verb":"approve","data":{"baori":approvalOne}}}}`,
		`{"type":"invoke","name":"task/fetch","serviceUrl":"` + FakeService + `","value":{"data":{"verb":"approve"}}}`,
		`{"type":"invoke","name":"task/submit","serviceUrl":"` + FakeService + `","value":{"data":{"baori":":1"}}}`,
	}
	for _, body := range bodies {
		if _, err := r.pressed([]byte(body)); !errors.Is(err, channels.ErrNotAPress) {
			t.Errorf("%s: got %v, want not a press", body, err)
		}
	}
}

func TestAC41EveryFieldSentWithTheFormIsAChangeTheGuardChecks(t *testing.T) {
	r := reader{tenant: tenant, reach: reach}
	body := `{"type":"invoke","name":"task/submit","serviceUrl":"` + FakeService + `","from":{"aadObjectId":"` +
		saraAAD + `"},"conversation":{"tenantId":"` + tenant + `"},"value":{"data":{"baori":"apr_1:2",` +
		`"msteams":{"type":"task/submit"},"amount":" 120 ","amountRenamed":7}}}`
	got, err := r.pressed([]byte(body))
	if err != nil || got.Kind != channels.PressSubmit || got.Change["amount"] != "120" ||
		got.Change["amountRenamed"] != "7" || len(got.Change) != 2 {
		t.Fatalf("got %+v %v, want both fields passed on to be checked", got, err)
	}
}

func TestAC40AFormSentWithNoFieldReadsAsClosed(t *testing.T) {
	r := reader{tenant: tenant, reach: reach}
	closed := channels.Press{Kind: channels.PressClosed, User: saraAAD, Approval: approvalOne, Revision: 2}
	got, err := r.pressed(Activity(closed, tenant, FakeService))
	if err != nil || got.Kind != channels.PressClosed || got.Change != nil {
		t.Fatalf("got %+v %v, want closed with nothing sent", got, err)
	}
}

func TestAC39TheAnswerOfAPressShowsItsPresserAloneInTheRightShape(t *testing.T) {
	button := string(Said(approve(), "Not you."))
	form := string(Said(channels.Press{Kind: channels.PressSubmit}, "Late."))
	fetch := string(Said(channels.Press{Kind: channels.PressChange}, "Answered."))
	if !strings.Contains(button, `"type":"application/vnd.microsoft.activity.message","value":"Not you."`) ||
		!strings.Contains(form, `"task":{"type":"message","value":"Late."}`) ||
		!strings.Contains(fetch, `"task":{"type":"message"`) {
		t.Errorf("got %s %s %s", button, form, fetch)
	}
	errs := string(FieldErrors(map[string]string{"note": "Give a word.", "amount": "Give a number."}))
	if !strings.Contains(errs, `"value":"Amount: Give a number. Note: Give a word."`) {
		t.Errorf("got %s, want a sentence per field in order", errs)
	}
	if string(encoded(make(chan int))) != "{}" {
		t.Error("got a body for a value JSON cannot hold")
	}
}
