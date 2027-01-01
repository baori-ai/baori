package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"time"

	"github.com/baori-ai/baori/runtime/internal/channels"

	"github.com/baori-ai/baori/runtime/internal/door"
	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/entries"
	"github.com/baori-ai/baori/runtime/internal/keys"
	"github.com/baori-ai/baori/runtime/internal/store"
)

func (s *Server) approvals(w http.ResponseWriter, r *http.Request) {
	all, err := s.options.Store.PendingApprovals()
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	pending := slices.DeleteFunc(all, func(a store.Approval) bool { return !s.mayRun(callerOf(r), a.RunID) })
	listed := make([]approvalListed, 0, len(pending))
	for _, a := range pending {
		listed = append(listed, s.listApproval(a))
	}
	writeJSON(w, http.StatusOK, map[string]any{"approvals": listed})
}

// approvalListed is a pending approval as GET /api/approvals lists it: every field the approval has, and beside them
// the run's agent, the risk its plan states and when the approval is due. Status is the approval's own.
type approvalListed struct {
	store.Approval
	Agent string    `json:"agent"`
	Risk  string    `json:"risk,omitempty"`
	DueAt time.Time `json:"due_at,omitzero"`
}

// listApproval adds the run's agent and its plan's risk to an approval; a run that cannot be read leaves them empty.
func (s *Server) listApproval(a store.Approval) approvalListed {
	listed := approvalListed{Approval: a, DueAt: a.ExpiresAt}
	run, _, err := s.options.Store.LoadRun(a.RunID)
	if err != nil {
		return listed
	}
	listed.Agent = run.Agent
	var plan struct {
		Risk string `json:"risk"`
	}
	if json.Unmarshal(run.Plan, &plan) == nil {
		listed.Risk = plan.Risk
	}
	return listed
}

type answerRequest struct {
	Decision string         `json:"decision"`
	By       string         `json:"by"`
	Slot     string         `json:"slot"`
	Change   map[string]any `json:"change"`
	Comment  string         `json:"comment"`
	Revision int            `json:"revision"`
	Via      string         `json:"via"`
}

// AnswerHereOnly refuses an approval answer from another machine: until approvers sign in, an answer is taken only on
// the guard's own machine, whatever key it carries.
const AnswerHereOnly = "An approval is answered on the guard's own machine until approvers can sign in."

func (s *Server) answerApproval(w http.ResponseWriter, r *http.Request) {
	if person := callerOf(r).verdict.Person; person != nil {
		s.answerSignedIn(w, r, *person)
		return
	}
	if !fromLoopback(r) {
		writeSentence(w, http.StatusForbidden, AnswerHereOnly)
		return
	}
	req, read := decodeAnswer(w, r)
	if !read {
		return
	}
	if req.By == "" {
		writeSentence(w, http.StatusBadRequest, "an answer needs the name of the person giving it")
		return
	}
	if !s.mayAnswer(w, r) {
		return
	}
	if req.Revision == 0 {
		writeSentence(w, http.StatusBadRequest, "an answer needs the revision of the values from GET /api/approvals")
		return
	}
	approval, err := s.options.Engine.Answer(r.PathValue("id"), store.Answer{
		Decision: req.Decision, By: req.By, Slot: req.Slot, Change: req.Change, Comment: req.Comment, Via: req.Via,
		Revision: req.Revision,
	})
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, approval)
}

func (s *Server) parked(w http.ResponseWriter, r *http.Request) {
	all, err := s.options.Engine.Parked()
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	parked := slices.DeleteFunc(all, func(p engine.ParkedWrite) bool { return !s.mayRun(callerOf(r), p.RunID) })
	writeJSON(w, http.StatusOK, map[string]any{"parked": parked})
}

type settleRequest struct {
	OperationID string         `json:"operationId"`
	Happened    *bool          `json:"happened"`
	By          string         `json:"by"`
	Output      map[string]any `json:"output"`
}

func (s *Server) settleParked(w http.ResponseWriter, r *http.Request) {
	var req settleRequest
	if !decodeBody(w, r, &req) {
		return
	}
	if req.OperationID == "" || req.Happened == nil || req.By == "" {
		writeSentence(w, http.StatusBadRequest,
			"a settlement names the operationId, says whether the write happened and who says so")
		return
	}
	if !s.guardRun(w, r, r.PathValue("id")) || !s.liveAnswerAllowed(w, r) {
		return
	}
	op, err := s.options.Engine.Settle(r.PathValue("id"), engine.Settlement{
		OperationID: req.OperationID, Happened: *req.Happened, By: req.By, Output: req.Output,
	})
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"operationId": op.ID, "status": settledStatus(*req.Happened)})
}

// budgetRequest is a person's word on a run parked at its budget: raise with a new limit, finish the parked step and
// end, or stop.
type budgetRequest struct {
	Raise  *float64 `json:"raise"`
	Finish bool     `json:"finish"`
	Stop   bool     `json:"stop"`
	By     string   `json:"by"`
}

// one says that the request gives exactly one of the three answers, and who answers.
func (b budgetRequest) one() bool {
	given := 0
	for _, answer := range []bool{b.Raise != nil, b.Finish, b.Stop} {
		if answer {
			given++
		}
	}
	return given == 1 && b.By != ""
}

// budgetAnswered is what a budget answer gives back: the status the run has now, and stopped only when it did stop. A
// stop leaves a run parked while one of its writes was sent with no answer.
type budgetAnswered struct {
	RunID     string `json:"runId"`
	Status    string `json:"status"`
	Stopped   bool   `json:"stopped"`
	Finishing bool   `json:"finishing"`
}

// answerBudget takes a raise, a finish or a stop for a run parked at its budget, from anyone who may answer approvals
// here.
func (s *Server) answerBudget(w http.ResponseWriter, r *http.Request) {
	var req budgetRequest
	if !decodeBody(w, r, &req) {
		return
	}
	if !req.one() {
		writeSentence(w, http.StatusBadRequest,
			"a budget answer gives one of raise with the new limit, finish or stop, and who answers as by")
		return
	}
	if !s.guardRun(w, r, r.PathValue("id")) || !s.liveAnswerAllowed(w, r) {
		return
	}
	answer := engine.BudgetAnswer{Stop: req.Stop, Finish: req.Finish, By: req.By}
	if req.Raise != nil {
		answer.Raise = *req.Raise
	}
	if err := s.options.Engine.AnswerBudget(r.PathValue("id"), answer); err != nil {
		s.writeError(w, r, err)
		return
	}
	run, _, err := s.options.Store.LoadRun(r.PathValue("id"))
	if err != nil {
		s.writeError(w, r, fmt.Errorf("the answer was taken, but its run cannot be read now: %w", err))
		return
	}
	writeJSON(w, http.StatusOK, budgetAnswered{
		RunID: run.ID, Status: run.Status, Stopped: run.Status == store.RunStopped && req.Stop, Finishing: req.Finish,
	})
}

func settledStatus(happened bool) string {
	if happened {
		return store.OpDone
	}
	return store.OpFailed
}

// mayAnswer checks an answer: the caller may run the run's agent, whether the approval is still pending or not, so a
// 409 for an answered approval reaches only a key that may see its run; a live answer from another machine needs
// operator.
func (s *Server) mayAnswer(w http.ResponseWriter, r *http.Request) bool {
	runID, err := s.runOfApproval(r.PathValue("id"))
	if err != nil {
		s.writeError(w, r, err)
		return false
	}
	return (runID == "" || s.guardRun(w, r, runID)) && s.liveAnswerAllowed(w, r)
}

// liveAnswerAllowed refuses, in live mode, an answer from a connection that is not loopback unless the key holds
// operator, until a user auth kind exists.
func (s *Server) liveAnswerAllowed(w http.ResponseWriter, r *http.Request) bool {
	if !s.options.Door.Live || fromLoopback(r) || callerOf(r).verdict.Key.Holds(keys.Operator) {
		return true
	}
	writeSentence(w, http.StatusForbidden, door.NotForKey)
	return false
}

// answers takes a signed answer of an approval channel. The signature and timestamp are checked over the raw body
// before anything reads it; a refused one is answered with no engine call, no event and no reply.
func (s *Server) answers(w http.ResponseWriter, r *http.Request) {
	connection := r.PathValue("connection")
	if s.options.Answers == nil {
		s.noRoute(w, r)
		return
	}
	signed, secret, known := s.options.Answers.Verification(connection)
	if !known {
		s.noRoute(w, r)
		return
	}
	body, read := readBody(w, r)
	if !read {
		return
	}
	route := entries.Route{Source: connection + "/answers", Signing: &entries.Signing{
		Scheme: signed.Scheme, Connection: connection, Secret: signed.Secret,
	}}
	got := s.options.Door.Verify(door.Delivery{
		Route: route, Header: r.Header, Body: body, Now: s.now(), Env: func(string) string { return secret },
		Keys: signed.Keys,
	})
	if !got.Passed() {
		s.refuseDelivery(w, route, got)
		return
	}
	s.options.Answers.Answer(w, connection, body)
}

// pressRequest is a press of a card the fakes play, as a person would make it in the channel.
type pressRequest struct {
	Approval string            `json:"approvalId"`
	Revision int               `json:"revision"`
	User     string            `json:"user"`
	Action   string            `json:"action"`
	Change   map[string]string `json:"change"`
}

// press plays a press of a card on fakes: the channel's fake signs it with the fake secret, and it goes through the
// same answers entry as one from the channel. Only the dev key or a key holding operator may play one, since it presses
// as any person the approvers file maps. A live guard has no such route.
func (s *Server) press(w http.ResponseWriter, r *http.Request) {
	var req pressRequest
	if !decodeBody(w, r, &req) {
		return
	}
	connection := r.PathValue("connection")
	if s.options.Answers == nil || s.options.Mode == engine.ModeLive {
		s.noRoute(w, r)
		return
	}
	if who := callerOf(r); !who.full() {
		s.refuse(w, r, door.Verdict{Status: http.StatusForbidden, Sentence: door.NotForKey, Key: who.verdict.Key})
		return
	}
	header, body, played := s.options.Answers.Fixture(connection, channels.Press{
		Kind: req.Action, User: req.User, Approval: req.Approval, Revision: req.Revision, Change: req.Change,
		Trigger: "fake-trigger",
	})
	if !played {
		s.noRoute(w, r)
		return
	}
	inner := r.Clone(r.Context())
	inner.Header, inner.Body = header, io.NopCloser(bytes.NewReader(body))
	inner.SetPathValue("connection", connection)
	s.answers(w, inner)
}

// decodeAnswer reads an answer's body and refuses a decision that is neither approved nor declined.
func decodeAnswer(w http.ResponseWriter, r *http.Request) (answerRequest, bool) {
	var req answerRequest
	if !decodeBody(w, r, &req) {
		return req, false
	}
	if req.Decision != store.ApprovalApproved && req.Decision != store.ApprovalDeclined {
		writeSentence(w, http.StatusBadRequest, "an answer's decision is approved or declined")
		return req, false
	}
	return req, true
}
