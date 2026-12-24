package api

import (
	"encoding/json"
	"net/http"
	"strings"
)

type workflowActionRequest struct {
	Params   map[string]any `json:"params"`
	StepKey  string         `json:"step_key"`
	Actor    string         `json:"actor"`
	Reviewer string         `json:"reviewer"`
	Note     string         `json:"note"`
}

func decodeOptionalJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	if r.Body == nil || r.ContentLength == 0 {
		return true
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	dec := json.NewDecoder(r.Body)
	dec.UseNumber()
	if err := dec.Decode(dst); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return false
	}
	return true
}

func (req workflowActionRequest) actor() string {
	if strings.TrimSpace(req.Actor) != "" {
		return req.Actor
	}
	return req.Reviewer
}

func (req workflowActionRequest) reviewer() string {
	if strings.TrimSpace(req.Reviewer) != "" {
		return req.Reviewer
	}
	return req.Actor
}

func (s *Server) getWorkflow(w http.ResponseWriter, r *http.Request) {
	view, err := s.manager.GetWorkflow(r.PathValue("id"))
	if err != nil {
		writeMappedError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (s *Server) getWorkflowAudit(w http.ResponseWriter, r *http.Request) {
	audit, err := s.manager.GetWorkflowAudit(r.PathValue("id"))
	if err != nil {
		writeMappedError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, audit)
}

func (s *Server) runWorkflowStep(w http.ResponseWriter, r *http.Request) {
	var req workflowActionRequest
	if !decodeOptionalJSON(w, r, &req) {
		return
	}
	view, err := s.manager.RunWorkflowStep(r.PathValue("id"), r.PathValue("step"), req.Params, req.actor())
	if err != nil {
		writeMappedError(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, view)
}

func (s *Server) retryWorkflowStep(w http.ResponseWriter, r *http.Request) {
	var req workflowActionRequest
	if !decodeOptionalJSON(w, r, &req) {
		return
	}
	view, err := s.manager.RetryWorkflowStep(r.PathValue("id"), r.PathValue("step"), req.actor())
	if err != nil {
		writeMappedError(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, view)
}

func (s *Server) approveWorkflowStep(w http.ResponseWriter, r *http.Request) {
	var req workflowActionRequest
	if !decodeOptionalJSON(w, r, &req) {
		return
	}
	view, err := s.manager.ApproveWorkflowStep(r.PathValue("id"), r.PathValue("step"), req.reviewer(), req.Note)
	if err != nil {
		writeMappedError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (s *Server) requestWorkflowRevision(w http.ResponseWriter, r *http.Request) {
	var req workflowActionRequest
	if !decodeOptionalJSON(w, r, &req) {
		return
	}
	view, err := s.manager.RequestWorkflowStepRevision(r.PathValue("id"), r.PathValue("step"), req.reviewer(), req.Note)
	if err != nil {
		writeMappedError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (s *Server) reviseWorkflow(w http.ResponseWriter, r *http.Request) {
	var req workflowActionRequest
	if !decodeOptionalJSON(w, r, &req) {
		return
	}
	step := strings.TrimSpace(req.StepKey)
	if step == "" {
		step = strings.TrimSpace(r.URL.Query().Get("step_key"))
	}
	if step == "" {
		step = strings.TrimSpace(r.URL.Query().Get("step"))
	}
	view, err := s.manager.ReviseWorkflowStep(r.PathValue("id"), step, req.Params, req.actor(), req.Note)
	if err != nil {
		writeMappedError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, view)
}
