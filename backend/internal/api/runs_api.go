package api

import (
	"errors"
	"net/http"
	"strings"

	"isometatlas/backend/internal/jobs"
)

func errorsAs(err error, target any) bool {
	return errors.As(err, target)
}

func (s *Server) listProjectRuns(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("id")
	if _, err := s.manager.GetProject(projectID); err != nil {
		writeMappedError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"runs": s.manager.ListRuns(projectID)})
}

func (s *Server) listRuns(w http.ResponseWriter, r *http.Request) {
	projectID := strings.TrimSpace(r.URL.Query().Get("project_id"))
	writeJSON(w, http.StatusOK, map[string]any{"runs": s.manager.ListRuns(projectID)})
}

func (s *Server) createRun(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("id")
	var cfg jobs.PipelineConfig
	if !decodeBody(w, r, &cfg) {
		return
	}
	if strings.EqualFold(strings.TrimSpace(cfg.ExecutionMode), "gated") {
		view, err := s.manager.CreateWorkflowRun(projectID, cfg)
		if err != nil {
			writeMappedError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, view)
		return
	}
	run, err := s.manager.CreateRun(projectID, cfg)
	if err != nil {
		writeMappedError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, run)
}

func (s *Server) getRun(w http.ResponseWriter, r *http.Request) {
	run, err := s.manager.GetRun(r.PathValue("id"))
	if err != nil {
		writeMappedError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, run)
}

func (s *Server) cancelRun(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if _, err := s.manager.GetRun(id); err != nil {
		writeMappedError(w, err)
		return
	}
	if err := s.manager.Cancel(id); err != nil {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"status": "cancellation requested"})
}

func (s *Server) deleteRun(w http.ResponseWriter, r *http.Request) {
	result, err := s.manager.DeleteRun(r.PathValue("id"))
	if err != nil {
		writeMappedError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) retryRun(w http.ResponseWriter, r *http.Request) {
	run, err := s.manager.RetryRun(r.PathValue("id"))
	if err != nil {
		writeMappedError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, run)
}

func (s *Server) runJobs(w http.ResponseWriter, r *http.Request) {
	runID := r.PathValue("id")
	if _, err := s.manager.GetRun(runID); err != nil {
		writeMappedError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"jobs": s.manager.ListJobsFiltered("", runID)})
}

func (s *Server) runResults(w http.ResponseWriter, r *http.Request) {
	results, err := s.manager.RunResults(r.PathValue("id"))
	if err != nil {
		writeMappedError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, results)
}

func (s *Server) runLibraryMatch(w http.ResponseWriter, r *http.Request) {
	var req map[string]any
	if !decodeBody(w, r, &req) {
		return
	}
	job, err := s.manager.CreateRunLibraryMatch(r.PathValue("id"), req)
	if err != nil {
		writeMappedError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, job)
}
