package disclosure_test

import (
	"encoding/json"
	"errors"
	"iter"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/baori-ai/baori/runtime/internal/connections"
	"github.com/baori-ai/baori/runtime/internal/disclosure"
	"github.com/baori-ai/baori/runtime/internal/plan"
	"github.com/baori-ai/baori/runtime/internal/store"
)

const (
	sentence = "This is an AI agent, not a person."
	path     = "send"
	words    = "text"
	hello    = "Hello."
	reworded = "Hi."
	thisRun  = "run_2"
	earlier  = "run_1"
)

var errDown = errors.New("the store is down")

// held is a store that proves a conversation by the one run it holds, or fails.
type held struct {
	run   store.Run
	steps []store.StepResult
	proof string
	down  bool
	lost  bool
}

func (h *held) Repeat(string, string, time.Time) (store.Repeat, bool, error) {
	if h.down {
		return store.Repeat{}, false, errDown
	}
	return store.Repeat{RunID: h.proof}, h.proof != "", nil
}

func (h *held) SaveRepeat(record store.Repeat) error {
	if h.down {
		return errDown
	}
	h.proof = record.RunID
	return nil
}

func (h *held) LoadRun(string) (store.Run, []store.StepResult, error) {
	if h.lost {
		return store.Run{}, nil, store.ErrNotFound
	}
	return h.run, h.steps, nil
}

func planText(manifest string) string {
	return `{"plan":1,"agent":"desk","version":"1.0.0","input":{},` + manifest +
		`"steps":[{"id":"send","kind":"tool","tool":"chat/send","access":"write"},{"id":"note","kind":"code","step":"note"}]}`
}

func decoded(t *testing.T, manifest string) *plan.Plan {
	t.Helper()
	top, err := plan.Decode(strings.NewReader(planText(manifest)))
	if err != nil {
		t.Fatal(err)
	}
	return top
}

const telling = `"manifest":{"job":"Answer.","disclosure":{"on":true,"sentence":"` + sentence + `"}},`

func teller(h *held, says *connections.Says, logged *strings.Builder) disclosure.Teller {
	return disclosure.Teller{
		Store: h, Now: func() time.Time { return time.Unix(0, 0) }, Logger: slog.New(slog.NewTextHandler(logged, nil)),
		Tools: &connections.Tools{Tools: map[string]connections.Tool{"chat/send": {
			Connection: "chat", Source: connections.SourcePackage, Access: plan.AccessWrite, Says: says,
			Addresses: map[string]string{"to.address": "to"},
		}}},
	}
}

func none(func(string, store.StepResult) bool) {}

func writing(top *plan.Plan, input any, saved iter.Seq2[string, store.StepResult]) disclosure.Writing {
	return disclosure.Writing{
		Run: store.Run{ID: thisRun, Agent: "desk", ThreadID: "th"}, Top: top, Path: path, Input: input, Saved: saved,
		Approved: func() []map[string]any { return nil },
	}
}

func message(text string) map[string]any {
	return map[string]any{words: text, "to": []any{map[string]any{"address": "a@example.com"}, map[string]any{}}}
}

func textOf(t *testing.T, input any) string {
	t.Helper()
	object, _ := input.(map[string]any)
	text, _ := object[words].(string)
	return text
}

func TestAC132AnEarlierRunProvesAFirstContactOnlyWhenItKeptAMessageThatHeldTheSentence(t *testing.T) {
	says := &connections.Says{Field: words}
	opened := sentence + "\n\n" + hello
	told := store.StepResult{Path: path, Status: "done", Input: message(opened)}
	erased := []store.StepResult{{Path: path, Status: "done"}}
	failed := []store.StepResult{{Path: path, Status: "failed", Input: told.Input}}
	run := store.Run{ID: earlier, Plan: []byte(planText(telling))}
	for name, c := range map[string]struct {
		held held
		want string
	}{
		"it told them":            {held{run: run, steps: []store.StepResult{told}, proof: earlier}, hello},
		"its content was erased":  {held{run: run, steps: erased, proof: earlier}, opened},
		"its message failed":      {held{run: run, steps: failed, proof: earlier}, opened},
		"its plan cannot be read": {held{steps: []store.StepResult{told}, proof: earlier}, opened},
		"it is gone":              {held{proof: earlier, lost: true}, opened},
		"the proof is this run":   {held{run: run, steps: []store.StepResult{told}, proof: thisRun}, opened},
		"nothing proves it":       {held{}, opened},
		"the store cannot say":    {held{down: true}, opened},
	} {
		var logged strings.Builder
		got := teller(&c.held, says, &logged).Told(writing(decoded(t, telling), message(hello), none))
		if textOf(t, got) != c.want {
			t.Errorf("%s: the message reads %q, want %q", name, textOf(t, got), c.want)
		}
	}
}

func TestAC132OnlyAMessageOfAnAgentThatTellsPeopleIsTouched(t *testing.T) {
	says := &connections.Says{Field: words}
	for name, c := range map[string]struct {
		manifest string
		says     *connections.Says
		input    any
	}{
		"an older plan":               {"", says, message(hello)},
		"an agent that is off":        {`"manifest":{"job":"A.","disclosure":{"on":false}},`, says, message(hello)},
		"a tool with no message":      {telling, nil, message(hello)},
		"an input that is no object":  {telling, says, hello},
		"a message that is not words": {telling, says, map[string]any{words: 7}},
	} {
		var logged strings.Builder
		by := teller(&held{}, c.says, &logged)
		w := writing(decoded(t, c.manifest), c.input, none)
		before, _ := json.Marshal(c.input)
		after, _ := json.Marshal(by.Told(w))
		if string(before) != string(after) {
			t.Errorf("%s: the input became %s", name, after)
		}
		w.Path = "note"
		if by.Sent(w); by.Told(w) == nil {
			t.Errorf("%s: a step that is no tool lost its input", name)
		}
	}
	if disclosure.Sentence(nil) != "" {
		t.Error("no plan has a sentence")
	}
}

func TestAC132AStoreThatCannotKeepAFirstContactIsLoggedAndTheAgentSaysItAgain(t *testing.T) {
	var logged strings.Builder
	h := &held{down: true}
	by := teller(h, &connections.Says{Field: words}, &logged)
	by.Answered(store.Run{ID: earlier, Disclosure: sentence})
	by.Answered(store.Run{ID: earlier})
	if strings.Count(logged.String(), "says again that it is an AI") != 1 {
		t.Errorf("logged %q, want one line", logged.String())
	}
	if got := by.Opening(decoded(t, telling), store.Run{ID: thisRun}); got != sentence {
		t.Errorf("the next run carries %q, want the sentence", got)
	}
}

func TestAC135TheRowIsAddedToShownValuesOnlyForAMessageThatOpensWithTheSentence(t *testing.T) {
	var logged strings.Builder
	by := teller(&held{}, &connections.Says{Field: words}, &logged)
	top := decoded(t, telling)
	if got := by.Shown(top, path, nil, message(hello)); got != nil {
		t.Errorf("a later message shows %v, want nothing added", got)
	}
	got := by.Shown(top, path, nil, message(sentence+"\n\n"+hello))
	if rows, _ := got[connections.AddresseesKey].([]any); len(rows) != 1 {
		t.Errorf("a first message shows %v, want its one row", got)
	}
	held := append(make([]any, 0, 2), "to ana")
	got = by.Shown(top, path, map[string]any{connections.AddresseesKey: held}, message(sentence+"\n\n"+hello))
	if rows, _ := got[connections.AddresseesKey].([]any); len(rows) != 2 || rows[0] != "to ana" {
		t.Errorf("a first message to ana shows %v, want her row and then its own", got)
	}
	if held[:2][1] != nil {
		t.Errorf("the caller's array now holds %v too", held[:2][1])
	}
	approval := store.Approval{Binds: path, Proposed: message(sentence + "\n\n" + hello)}
	if err := by.Dropped(top, approval, map[string]any{"subject": "x"}); err != nil {
		t.Errorf("a change beside the message gave %v", err)
	}
	if err := by.Dropped(top, approval, map[string]any{words: 7}); !errors.Is(err, store.ErrNotChangeable) {
		t.Errorf("a message that is no text gave %v", err)
	}
	approval.Proposed = message(hello)
	if err := by.Dropped(top, approval, map[string]any{words: reworded}); err != nil {
		t.Errorf("a later message gave %v", err)
	}
}

func TestAC132TheSentenceIsEscapedForTheMarkupOfItsMessageAndWhatAPersonApprovedSettlesIt(t *testing.T) {
	const special = `"manifest":{"job":"A.","disclosure":{"on":true,"sentence":"An AI & no person."}},`
	var logged strings.Builder
	h := &held{}
	by := teller(h, &connections.Says{Field: words, Markup: "markup", Within: []string{"ticket"}}, &logged)
	for markup, opens := range map[string]string{
		"HTML": "An AI &amp; no person.", "MarkdownV2": `An AI & no person\.`, "": "An AI & no person.",
	} {
		input := message(hello)
		input["markup"], input["ticket"] = markup, nil
		w := writing(decoded(t, special), input, none)
		opened := by.Told(w)
		if got := textOf(t, opened); got != opens+"\n\n"+hello {
			t.Errorf("in %q the message reads %q", markup, got)
		}
		w.Approved = func() []map[string]any { return []map[string]any{{}, input} }
		if got := textOf(t, by.Told(w)); got != hello {
			t.Errorf("a message approved without the sentence reads %q", got)
		}
		approved, _ := opened.(map[string]any)
		w.Input, w.Approved = opened, func() []map[string]any { return []map[string]any{approved} }
		if got := textOf(t, by.Told(w)); got != opens+"\n\n"+hello {
			t.Errorf("a message approved with the sentence reads %q", got)
		}
		by.Sent(w)
	}
	if got := by.Opening(decoded(t, special), store.Run{ID: thisRun}); h.proof != thisRun || got != "" {
		t.Errorf("the proof is %q and the next run carries %q", h.proof, got)
	}
}

func TestAC135AChangeThatSendsANoteToTheCustomerMustSayTheSentenceAndOneThatKeepsItPrivateNeedNot(t *testing.T) {
	const shown = "public"
	var logged strings.Builder
	says := &connections.Says{Field: words, When: &connections.SaysWhen{Field: shown, Equals: true}}
	by := teller(&held{}, says, &logged)
	top := decoded(t, telling)
	note, reply := message(hello), message(sentence+"\n\n"+hello)
	note[shown], reply[shown] = false, true
	if got := by.Shown(top, path, nil, note); got != nil {
		t.Errorf("a private note shows %v, want nothing added", got)
	}
	for name, c := range map[string]struct {
		proposed, change map[string]any
		refused          bool
	}{
		"a note made public":                  {note, map[string]any{shown: true}, true},
		"a note made public with the words":   {note, map[string]any{shown: true, words: reply[words]}, false},
		"a note reworded":                     {note, map[string]any{words: reworded}, false},
		"a reply made a note":                 {reply, map[string]any{shown: false}, false},
		"a reply that loses the sentence":     {reply, map[string]any{words: reworded}, true},
		"a reply whose words are taken away":  {reply, map[string]any{words: 7}, true},
		"a reply that is no longer on or off": {reply, map[string]any{shown: "yes"}, false},
	} {
		err := by.Dropped(top, store.Approval{Binds: path, Proposed: c.proposed}, c.change)
		if errors.Is(err, store.ErrNotChangeable) != c.refused {
			t.Errorf("%s gave %v", name, err)
		}
	}
}

func TestAC132AMessageThatIsTooLongOnlyWithTheSentenceNamesTheSentenceAsTheCause(t *testing.T) {
	var logged strings.Builder
	by := teller(&held{}, &connections.Says{Field: "text.body"}, &logged)
	tool := by.Tools.Tools["chat/send"]
	tool.Input = json.RawMessage(`{"properties":{"text":{"properties":{"body":{"type":"string","maxLength":50}}}}}`)
	by.Tools.Tools["chat/send"] = tool
	for name, c := range map[string]struct {
		text    string
		tooLong bool
	}{
		"one that fits":                 {strings.Repeat("é", 14), false},
		"one too long with the words":   {strings.Repeat("é", 15), true},
		"one too long without them too": {strings.Repeat("é", 51), false},
	} {
		w := writing(decoded(t, telling), map[string]any{"text": map[string]any{"body": c.text}}, none)
		err := by.TooLong(w, by.Told(w))
		if errors.Is(err, disclosure.ErrTooLong) != c.tooLong {
			t.Errorf("%s gave %v", name, err)
		}
		if c.tooLong && err.Error() != `the message text.body of send is 51 characters with "`+sentence+
			`" before it, and chat/send takes 50: shorten the message, or reword disclosure in baori.config.ts` {
			t.Errorf("it says %q", err)
		}
	}
	tool.Input = json.RawMessage(`{"properties":{"text":{"$ref":"#/$defs/text"}}}`)
	by.Tools.Tools["chat/send"] = tool
	w := writing(decoded(t, telling), map[string]any{"text": map[string]any{"body": strings.Repeat("a", 90)}}, none)
	if err := by.TooLong(w, by.Told(w)); err != nil {
		t.Errorf("a schema with no limit it can read gave %v", err)
	}
}
