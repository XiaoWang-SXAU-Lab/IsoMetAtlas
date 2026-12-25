package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"isometatlas/backend/internal/jobs"
)

type Server struct {
	manager *jobs.Manager
	webDir  string
	auth    *authState
}

func New(manager *jobs.Manager, webDir string, options ...Options) http.Handler {
	var opts Options
	if len(options) > 0 {
		opts = options[0]
	}
	s := &Server{manager: manager, webDir: webDir, auth: newAuthState(opts.APIToken)}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", s.health)
	mux.HandleFunc("GET /api/auth/status", s.authStatus)
	mux.HandleFunc("POST /api/auth/login", s.authLogin)
	mux.HandleFunc("POST /api/auth/logout", s.authLogout)
	mux.HandleFunc("GET /api/jobs", s.listJobs)
	mux.HandleFunc("POST /api/jobs", s.createJob)
	mux.HandleFunc("GET /api/jobs/{id}", s.getJob)
	mux.HandleFunc("GET /api/jobs/{id}/log", s.getLog)
	mux.HandleFunc("POST /api/jobs/{id}/cancel", s.cancelJob)
	mux.HandleFunc("POST /api/jobs/{id}/retry", s.retryJob)
	mux.HandleFunc("GET /api/projects", s.listProjects)
	mux.HandleFunc("POST /api/projects", s.createProject)
	mux.HandleFunc("GET /api/projects/{id}", s.getProject)
	mux.HandleFunc("PATCH /api/projects/{id}", s.updateProject)
	mux.HandleFunc("DELETE /api/projects/{id}", s.deleteProject)
	mux.HandleFunc("GET /api/projects/{id}/samples", s.listSamples)
	mux.HandleFunc("POST /api/projects/{id}/samples", s.registerSample)
	mux.HandleFunc("PATCH /api/projects/{id}/samples", s.batchUpdateSamples)
	mux.HandleFunc("POST /api/projects/{id}/samples/upload", s.uploadSample)
	mux.HandleFunc("GET /api/projects/{id}/samples/{sampleId}", s.getSample)
	mux.HandleFunc("PATCH /api/projects/{id}/samples/{sampleId}", s.updateSample)
	mux.HandleFunc("DELETE /api/projects/{id}/samples/{sampleId}", s.deleteSample)
	mux.HandleFunc("GET /api/projects/{id}/runs", s.listProjectRuns)
	mux.HandleFunc("POST /api/projects/{id}/runs", s.createRun)
	mux.HandleFunc("GET /api/runs", s.listRuns)
	mux.HandleFunc("GET /api/runs/{id}", s.getRun)
	mux.HandleFunc("POST /api/runs/{id}/cancel", s.cancelRun)
	mux.HandleFunc("DELETE /api/runs/{id}", s.deleteRun)
	mux.HandleFunc("POST /api/runs/{id}/retry", s.retryRun)
	mux.HandleFunc("GET /api/runs/{id}/workflow", s.getWorkflow)
	mux.HandleFunc("GET /api/runs/{id}/audit", s.getWorkflowAudit)
	mux.HandleFunc("POST /api/runs/{id}/revise", s.reviseWorkflow)
	mux.HandleFunc("POST /api/runs/{id}/steps/{step}/run", s.runWorkflowStep)
	mux.HandleFunc("POST /api/runs/{id}/steps/{step}/retry", s.retryWorkflowStep)
	mux.HandleFunc("POST /api/runs/{id}/steps/{step}/approve", s.approveWorkflowStep)
	mux.HandleFunc("POST /api/runs/{id}/steps/{step}/request-revision", s.requestWorkflowRevision)
	mux.HandleFunc("GET /api/runs/{id}/jobs", s.runJobs)
	mux.HandleFunc("GET /api/runs/{id}/results", s.runResults)
	mux.HandleFunc("GET /api/runs/{id}/annotation", s.runAnnotation)
	mux.HandleFunc("GET /api/runs/{id}/annotation/candidate", s.runAnnotationCandidate)
	mux.HandleFunc("GET /api/runs/{id}/network", s.runNetwork)
	mux.HandleFunc("GET /api/runs/{id}/qc", s.runQC)
	mux.HandleFunc("GET /api/runs/{id}/qc/filter-preview", s.runQCFilterPreview)
	mux.HandleFunc("GET /api/runs/{id}/pairing", s.runPairing)
	mux.HandleFunc("GET /api/runs/{id}/pathway", s.runPathway)
	mux.HandleFunc("GET /api/runs/{id}/feature-overview", s.runFeatureOverview)
	mux.HandleFunc("GET /api/runs/{id}/review-pack", s.downloadReviewPack)
	mux.HandleFunc("GET /api/runs/{id}/features", s.runFeatures)
	mux.HandleFunc("GET /api/runs/{id}/features/{index}", s.runFeatureDetail)
	mux.HandleFunc("POST /api/runs/{id}/library-match", s.runLibraryMatch)
	mux.HandleFunc("GET /api/libraries", s.listLibraries)
	mux.HandleFunc("GET /api/runs/{id}/library-candidates", s.listLibraryCandidates)
	mux.HandleFunc("GET /api/runs/{id}/curation", s.listLibraryReviews)
	mux.HandleFunc("PUT /api/runs/{id}/curation", s.saveLibraryReview)
	mux.HandleFunc("POST /api/runs/{id}/curation/bulk", s.bulkSaveLibraryReview)
	mux.HandleFunc("POST /api/runs/{id}/library-export", s.exportLibrary)
	mux.HandleFunc("GET /api/runs/{id}/library-export/{exportId}/download", s.downloadLibraryExport)
	mux.HandleFunc("GET /api/library-releases", s.listLibraryReleases)
	mux.HandleFunc("GET /api/library-releases/sources", s.listLibraryReleaseSources)
	mux.HandleFunc("POST /api/library-releases", s.createLibraryRelease)
	mux.HandleFunc("GET /api/library-releases/{id}", s.getLibraryRelease)
	mux.HandleFunc("GET /api/library-releases/{id}/download", s.downloadLibraryReleaseFile("entries"))
	mux.HandleFunc("GET /api/library-releases/{id}/rt-model", s.downloadLibraryReleaseFile("rt-model"))
	mux.HandleFunc("GET /api/library-releases/{id}/manifest", s.downloadLibraryReleaseFile("manifest"))
	mux.HandleFunc("GET /api/jobs/{id}/artifacts", s.listArtifacts)
	mux.HandleFunc("GET /api/jobs/{id}/tables", s.listTables)
	mux.HandleFunc("GET /api/jobs/{id}/table", s.getTable)
	mux.Handle("/", s.staticHandler())
	return cors(s.auth.middleware(mux))
}

func (s *Server) authStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]bool{
		"auth_required": s.auth.required(),
		"authenticated": s.auth.validRequest(r),
	})
}

func (s *Server) authLogin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Token string `json:"token"`
	}
	if !decodeBody(w, r, &req) {
		return
	}
	if !s.auth.required() {
		writeJSON(w, http.StatusOK, map[string]bool{
			"auth_required": false,
			"authenticated": true,
		})
		return
	}
	if !s.auth.tokenMatches(req.Token) {
		writeError(w, http.StatusUnauthorized, "invalid API token")
		return
	}
	session, err := s.auth.createSession()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not create session")
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     authSessionCookie,
		Value:    session,
		Path:     "/",
		MaxAge:   int(authSessionTTL / time.Second),
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
		Secure:   r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https"),
	})
	writeJSON(w, http.StatusOK, map[string]bool{
		"auth_required": true,
		"authenticated": true,
	})
}

func (s *Server) authLogout(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(authSessionCookie); err == nil {
		s.auth.deleteSession(cookie.Value)
	}
	http.SetCookie(w, &http.Cookie{
		Name:     authSessionCookie,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
		Secure:   r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https"),
	})
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status":  "ok",
		"service": "isometatlas-api",
		"version": "0.1.0",
	})
}

func (s *Server) listJobs(w http.ResponseWriter, r *http.Request) {
	projectID := strings.TrimSpace(r.URL.Query().Get("project_id"))
	runID := strings.TrimSpace(r.URL.Query().Get("run_id"))
	writeJSON(w, http.StatusOK, map[string]any{"jobs": s.manager.ListJobsFiltered(projectID, runID)})
}

func decodeBody(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	dec := json.NewDecoder(r.Body)
	dec.UseNumber()
	if err := dec.Decode(dst); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return false
	}
	return true
}

func writeMappedError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, jobs.ErrNotFound):
		writeError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, jobs.ErrConflict):
		writeError(w, http.StatusConflict, err.Error())
	case errors.Is(err, jobs.ErrInvalid):
		writeError(w, http.StatusBadRequest, err.Error())
	default:
		writeError(w, http.StatusInternalServerError, err.Error())
	}
}

func (s *Server) createJob(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	dec := json.NewDecoder(r.Body)
	dec.UseNumber()
	var req map[string]any
	if err := dec.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return
	}
	kind, _ := req["kind"].(string)
	if kind == "" {
		writeError(w, http.StatusBadRequest, `missing "kind"`)
		return
	}
	delete(req, "kind")
	job, err := s.manager.Create(kind, req)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	// Return a snapshot; the job may already be running.
	job, _ = s.manager.Get(job.ID)
	writeJSON(w, http.StatusCreated, job)
}

func (s *Server) downloadReviewPack(w http.ResponseWriter, r *http.Request) {
	filename, data, err := s.manager.BuildReviewPack(r.PathValue("id"))
	if err != nil {
		writeMappedError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	w.Header().Set("Content-Length", fmt.Sprintf("%d", len(data)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (s *Server) getJob(w http.ResponseWriter, r *http.Request) {
	job, ok := s.manager.Get(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "job not found")
		return
	}
	writeJSON(w, http.StatusOK, job)
}

func (s *Server) getLog(w http.ResponseWriter, r *http.Request) {
	job, ok := s.manager.Get(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "job not found")
		return
	}
	if job.LogPath == "" {
		writeError(w, http.StatusNotFound, "log not available yet")
		return
	}
	if _, err := os.Stat(job.LogPath); err != nil {
		writeError(w, http.StatusNotFound, "log not available yet")
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	http.ServeFile(w, r, job.LogPath)
}

func (s *Server) cancelJob(w http.ResponseWriter, r *http.Request) {
	if err := s.manager.Cancel(r.PathValue("id")); err != nil {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"status": "cancellation requested"})
}

func (s *Server) retryJob(w http.ResponseWriter, r *http.Request) {
	job, err := s.manager.RetryJob(r.PathValue("id"))
	if err != nil {
		writeMappedError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, job)
}

func (s *Server) listArtifacts(w http.ResponseWriter, r *http.Request) {
	job, ok := s.manager.Get(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "job not found")
		return
	}
	type artifact struct {
		Path   string `json:"path"`
		Exists bool   `json:"exists"`
		IsDir  bool   `json:"is_dir"`
		Size   int64  `json:"size"`
	}
	out := make([]artifact, 0, len(job.Artifacts))
	for _, path := range job.Artifacts {
		a := artifact{Path: path}
		if info, err := os.Stat(path); err == nil {
			a.Exists = true
			a.IsDir = info.IsDir()
			if !a.IsDir {
				a.Size = info.Size()
			}
		}
		out = append(out, a)
	}
	writeJSON(w, http.StatusOK, map[string]any{"job_id": job.ID, "artifacts": out})
}

func (s *Server) staticHandler() http.Handler {
	if s.webDir == "" {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			writeError(w, http.StatusNotFound, "web UI not built; run npm run build in web/")
		})
	}
	index := filepath.Join(s.webDir, "index.html")
	fs := http.FileServer(http.Dir(s.webDir))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			writeError(w, http.StatusNotFound, "not found")
			return
		}
		clean := filepath.Clean(strings.TrimPrefix(r.URL.Path, "/"))
		if clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) || filepath.IsAbs(clean) {
			writeError(w, http.StatusNotFound, "not found")
			return
		}
		p := filepath.Join(s.webDir, clean)
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			fs.ServeHTTP(w, r)
			return
		}
		if _, err := os.Stat(index); err == nil {
			http.ServeFile(w, r, index)
			return
		}
		writeError(w, http.StatusNotFound, "web UI not built; run npm run build in web/")
	})
}

func cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin == "http://localhost:5173" || origin == "http://127.0.0.1:5173" {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Credentials", "true")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(value)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": fmt.Sprintf("%s", msg)})
}
