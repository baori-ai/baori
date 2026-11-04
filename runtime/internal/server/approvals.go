package server

import (
	"net/http"

	"github.com/baori-ai/baori/runtime/internal/engine"
	"github.com/baori-ai/baori/runtime/internal/store"
)

func (s *Server) approvals(w http.ResponseWriter, r *http.Request) {
	pending, err := s.options.Store.PendingApprovals()
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"approvals": pending})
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

func (s *Server) answerApproval(w http.ResponseWriter, r *http.Request) {
	var req answerRequest
	if !decodeBody(w, r, &req) {
		return
	}
	if req.Decision != store.ApprovalApproved && req.Decision != store.ApprovalDeclined {
		writeSentence(w, http.StatusBadRequest, "an answer's decision is approved or declined")
		return
	}
	if req.By == "" {
		writeSentence(w, http.StatusBadRequest, "an answer needs the name of the person giving it")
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
	parked, err := s.options.Engine.Parked()
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"parked": parked})
}

type settleRequest struct {
	OperationID string `json:"operationId"`
	Happened    *bool  `json:"happened"`
	By          string `json:"by"`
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
	op, err := s.options.Engine.Settle(r.PathValue("id"), engine.Settlement{
		OperationID: req.OperationID, Happened: *req.Happened, By: req.By,
	})
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"operationId": op.ID, "status": settledStatus(*req.Happened)})
}

func settledStatus(happened bool) string {
	if happened {
		return store.OpDone
	}
	return store.OpFailed
}
