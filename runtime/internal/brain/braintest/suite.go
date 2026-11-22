package braintest

import (
	"context"
	"errors"
	"strconv"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/brain"
)

// Harness makes the Picture under test, empty, over the settings the suite gives it.
type Harness struct {
	Fresh func(t *testing.T, settings brain.Settings) brain.Picture
}

const (
	tenant       = "acme"
	stateNew     = "new"
	kindInvoice  = "invoice"
	nameCustomer = "customer"
	customerOne  = "cus_1"
	nameContact  = "contact"
	contactNine  = "c_9"
	toolStripe   = "stripe"
	toolHubSpot  = "hubspot"
	onboarding   = "onboarding"
	kindSignup   = "signup"
)

// Settings is the brain.json the suite files against: signup under customers with the default stuck age, and
// invoice under money stuck after three days.
func Settings() brain.Settings {
	return brain.Settings{Format: brain.SettingsFormat, Kinds: map[string]brain.KindSettings{
		kindSignup:  {Group: brain.GroupCustomers, States: []string{stateNew, "active"}, Personal: []string{"email"}},
		kindInvoice: {Group: brain.GroupMoney, States: []string{"open", "paid"}, StuckDays: 3},
	}}
}

func noon() time.Time {
	return time.Date(2026, 11, 16, 12, 0, 0, 0, time.UTC)
}

func signup(tool, source string, at time.Time, keys ...brain.Key) brain.Happening {
	return brain.Happening{
		Tool: tool, SourceID: source, At: at, FromKind: brain.FromTool, FromName: tool, What: "signed-up",
		Handler: "intake", Touches: []brain.Touch{{Kind: kindSignup, Keys: keys}},
	}
}

func email(tool string) brain.Key {
	return brain.Key{Tool: tool, Name: "email", Value: "digest-of-the-email", Personal: true}
}

// Run runs every check of the picture.
func Run(t *testing.T, h Harness) {
	t.Helper()
	t.Helper()
	t.Run("a second tool's key attaches to the thing it finds", func(t *testing.T) { twoTools(t, h) })
	t.Run("two things one happening finds are linked and flagged, never joined", func(t *testing.T) { linked(t, h) })
	t.Run("a happening is filed once per tool and source id", func(t *testing.T) { once(t, h) })
	t.Run("since moves only with the holder", func(t *testing.T) { since(t, h) })
	t.Run("a held thing is stuck from its kind's stuck age", func(t *testing.T) { stuck(t, h) })
	t.Run("a happening no agent handles is counted once", func(t *testing.T) { unhandled(t, h) })
	t.Run("an unknown kind, state or holder is refused", func(t *testing.T) { refused(t, h) })
	t.Run("queued happenings are taken in pages, parked ones left out", func(t *testing.T) { queued(t, h) })
	t.Run("the sweep forgets old happenings and keeps the things", func(t *testing.T) { swept(t, h) })
	t.Run("things are listed by group, kind and state in pages, per tenant", func(t *testing.T) { listed(t, h) })
}

func file(t *testing.T, p brain.Picture, h brain.Happening) brain.Filed {
	t.Helper()
	filed, err := p.File(context.Background(), tenant, h)
	must(t, err)
	return filed
}

func twoTools(t *testing.T, h Harness) {
	t.Helper()
	p := h.Fresh(t, Settings())
	first := file(t, p, signup(toolStripe, "evt_1", noon(), email(toolStripe), brain.Key{
		Tool: toolStripe, Name: nameCustomer,
		Value: customerOne,
	}))
	second := file(t, p, signup(toolHubSpot, "hs_1", noon(), email(toolHubSpot), brain.Key{
		Tool: toolHubSpot, Name: nameContact,
		Value: contactNine,
	}))
	want(t, first.Created == 1 && second.Created == 0 && second.Things[0] == first.Things[0],
		"the second tool made another thing: %+v %+v", first, second)
	thing, found, err := p.Thing(context.Background(), tenant, first.Things[0])
	must(t, err)
	want(t, found && len(thing.Keys) == 3 && thing.Group == brain.GroupCustomers && thing.State == stateNew,
		"the one thing is %+v", thing)
}

func linked(t *testing.T, h Harness) {
	t.Helper()
	p := h.Fresh(t, Settings())
	stripeKey := brain.Key{Tool: toolStripe, Name: nameCustomer, Value: customerOne}
	hubSpotKey := brain.Key{Tool: toolHubSpot, Name: nameContact, Value: contactNine}
	a := file(t, p, signup(toolStripe, "evt_1", noon(), stripeKey))
	b := file(t, p, signup(toolHubSpot, "hs_1", noon(), hubSpotKey))
	both := file(t, p, signup("crm", "crm_1", noon(), brain.Key{Tool: toolStripe, Name: nameCustomer, Value: customerOne},
		brain.Key{Tool: toolHubSpot, Name: nameContact, Value: contactNine}))
	want(t, both.Linked == 1 && both.Created == 0 && len(both.JoinFlags) == 1, "filing over two things gave %+v", both)
	first, _, err := p.Thing(context.Background(), tenant, a.Things[0])
	must(t, err)
	second, found, err := p.Thing(context.Background(), tenant, b.Things[0])
	must(t, err)
	want(t, found && len(first.Links) == 1 && first.Links[0] == second.ID, "the two things are not linked: %+v", first)
	m, err := p.Measures(context.Background(), tenant, noon())
	must(t, err)
	want(t, m.ByGroup[brain.GroupCustomers] == 2 && m.JoinFlags > 0, "the two things were joined: %+v", m)
}

func once(t *testing.T, h Harness) {
	t.Helper()
	p := h.Fresh(t, Settings())
	first := file(t, p, signup(toolStripe, "evt_1", noon(), email(toolStripe)))
	again := file(t, p, signup(toolStripe, "evt_1", noon().Add(time.Hour), email(toolStripe)))
	want(t, again.Duplicate && again.Happening == first.Happening && !first.Duplicate, "filed twice: %+v", again)
	queued, err := p.Queue(context.Background(), tenant, []brain.Happening{signup(toolStripe, "evt_1", noon())})
	must(t, err)
	want(t, queued == 0, "a filed happening was queued again")
}

func since(t *testing.T, h Harness) {
	t.Helper()
	p := h.Fresh(t, Settings())
	held := func(kind, name, state string, at time.Time) brain.Happening {
		happening := signup(toolStripe, "evt_"+at.Format(time.RFC3339), at, email(toolStripe))
		happening.Touches[0].State, happening.Touches[0].Holder = state, &brain.Holder{Kind: kind, Name: name}
		return happening
	}
	id := file(t, p, held(brain.HolderAgent, onboarding, stateNew, noon())).Things[0]
	file(t, p, held(brain.HolderAgent, onboarding, "active", noon().Add(time.Hour)))
	thing, _, err := p.Thing(context.Background(), tenant, id)
	must(t, err)
	want(t, thing.State == "active" && thing.Since.Equal(noon()), "a state change moved since: %+v", thing)
	file(t, p, held(brain.HolderPerson, "finance", "active", noon().Add(2*time.Hour)))
	thing, _, err = p.Thing(context.Background(), tenant, id)
	must(t, err)
	want(t, thing.Since.Equal(noon().Add(2*time.Hour)) && thing.Holder.Name == "finance",
		"a holder change did not move since: %+v", thing)
}

func stuck(t *testing.T, h Harness) {
	t.Helper()
	p := h.Fresh(t, Settings())
	happening := signup(toolStripe, "evt_1", noon(), email(toolStripe))
	happening.Touches[0].Holder = &brain.Holder{Kind: brain.HolderAgent, Name: onboarding}
	file(t, p, happening)
	file(t, p, signup(toolStripe, "evt_2", noon(), brain.Key{Tool: toolStripe, Name: nameCustomer, Value: "cus_2"}))
	early, err := p.Stuck(context.Background(), tenant, noon().Add(7*24*time.Hour-time.Hour))
	must(t, err)
	want(t, len(early) == 0, "a thing was stuck an hour before seven days: %+v", early)
	late, err := p.Stuck(context.Background(), tenant, noon().Add(7*24*time.Hour))
	must(t, err)
	want(t, len(late) == 1 && late[0].Days == 7 && late[0].Thing.Kind == kindSignup, "at seven days: %+v", late)
	m, err := p.Measures(context.Background(), tenant, noon().Add(7*24*time.Hour))
	must(t, err)
	want(t, m.Stuck == 1, "the measures count %d stuck", m.Stuck)
}

func unhandled(t *testing.T, h Harness) {
	t.Helper()
	p := h.Fresh(t, Settings())
	orphan := signup(toolStripe, "evt_1", noon(), email(toolStripe))
	orphan.Handler = ""
	file(t, p, orphan)
	file(t, p, orphan)
	counted, err := p.Unhandled(context.Background(), tenant)
	must(t, err)
	want(t, len(counted) == 1 && counted[0].Count == 1 && counted[0].Kind == kindSignup &&
		counted[0].What == "signed-up", "the unhandled happening counted %+v", counted)
}

func refused(t *testing.T, h Harness) {
	t.Helper()
	p := h.Fresh(t, Settings())
	for refusal, touch := range map[error]brain.Touch{
		brain.ErrUnknownKind:  {Kind: "lead"},
		brain.ErrUnknownState: {Kind: kindSignup, State: "gone"},
		brain.ErrBadHolder:    {Kind: kindSignup, Holder: &brain.Holder{Kind: "robot"}},
	} {
		happening := signup(toolStripe, "evt_bad", noon())
		happening.Touches = []brain.Touch{touch}
		_, err := p.File(context.Background(), tenant, happening)
		want(t, errors.Is(err, refusal), "filing %+v gave %v, want %v", touch, err, refusal)
	}
}

func queued(t *testing.T, h Harness) {
	t.Helper()
	ctx, p := context.Background(), h.Fresh(t, Settings())
	batch := []brain.Happening{}
	for n := range 5 {
		batch = append(batch, signup(toolStripe, "evt_"+strconv.Itoa(n), noon(), email(toolStripe)))
	}
	count, err := p.Queue(ctx, tenant, append(batch, batch[0]))
	must(t, err)
	want(t, count == 5, "queueing gave %d new, want 5", count)
	must(t, p.Park(ctx, tenant, batch[1], errors.New("the tool answered nothing")))
	file(t, p, batch[2])
	seen, cursor := 0, ""
	for range 5 {
		page, next, err := p.Take(ctx, tenant, cursor, 2)
		must(t, err)
		seen += len(page)
		if cursor = next; cursor == "" {
			break
		}
	}
	m, err := p.Measures(ctx, tenant, noon())
	must(t, err)
	want(t, seen == 3 && m.Queued == 3, "took %d and measured %d queued, want 3 and 3", seen, m.Queued)
}

func swept(t *testing.T, h Harness) {
	t.Helper()
	p := h.Fresh(t, Settings())
	old := file(t, p, signup(toolStripe, "evt_1", noon(), email(toolStripe)))
	file(t, p, signup(toolStripe, "evt_2", noon().Add(48*time.Hour), email(toolStripe)))
	gone, err := p.Sweep(context.Background(), tenant, noon().Add(24*time.Hour))
	must(t, err)
	_, found, err := p.Thing(context.Background(), tenant, old.Things[0])
	must(t, err)
	want(t, gone == 1 && found, "the sweep forgot %d happenings and kept the thing: %v", gone, found)
}

func listed(t *testing.T, h Harness) {
	t.Helper()
	ctx, p := context.Background(), h.Fresh(t, Settings())
	for n := range 3 {
		file(t, p, signup(toolStripe, "evt_"+strconv.Itoa(n), noon(), brain.Key{
			Tool: toolStripe, Name: nameCustomer,
			Value: "cus_" + strconv.Itoa(n),
		}))
	}
	invoice := brain.Happening{
		Tool: toolStripe, SourceID: "inv_1", At: noon(), FromKind: brain.FromTool, What: "issued",
		Handler: "intake", Touches: []brain.Touch{{Kind: kindInvoice, Keys: []brain.Key{{
			Tool: toolStripe, Name: kindInvoice,
			Value: "in_1",
		}}}},
	}
	file(t, p, invoice)
	seen, cursor := 0, ""
	for range 5 {
		page, next, err := p.Things(ctx, tenant, brain.Query{
			Group: brain.GroupCustomers, State: stateNew, Cursor: cursor,
			Limit: 2,
		})
		must(t, err)
		seen += len(page)
		if cursor = next; cursor == "" {
			break
		}
	}
	money, _, err := p.Things(ctx, tenant, brain.Query{Kind: kindInvoice})
	must(t, err)
	elsewhere, _, err := p.Things(ctx, "other", brain.Query{})
	must(t, err)
	want(t, seen == 3 && len(money) == 1 && money[0].Group == brain.GroupMoney && len(elsewhere) == 0,
		"listing gave %d customers, %d invoices and %d in another tenant", seen, len(money), len(elsewhere))
}
