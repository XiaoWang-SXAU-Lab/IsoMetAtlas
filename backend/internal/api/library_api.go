package api

import (
	"fmt"
	"net/http"
	"strings"

	"isometatlas/backend/internal/jobs"
)

func (s *Server) listLibraries(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"libraries": s.manager.LibraryCatalog()})
}

func (s *Server) listLibraryReviews(w http.ResponseWriter, r *http.Request) {
	reviews, err := s.manager.ListLibraryReviews(r.PathValue("id"), r.URL.Query().Get("polarity"))
	if err != nil {
		writeMappedError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"run_id": r.PathValue("id"), "reviews": reviews})
}

func (s *Server) saveLibraryReview(w http.ResponseWriter, r *http.Request) {
	var input jobs.LibraryReviewInput
	if !decodeBody(w, r, &input) {
		return
	}
	review, err := s.manager.SaveLibraryReview(r.PathValue("id"), input)
	if err != nil {
		writeMappedError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, review)
}

func (s *Server) bulkSaveLibraryReview(w http.ResponseWriter, r *http.Request) {
	var input jobs.LibraryBulkReviewInput
	if !decodeBody(w, r, &input) {
		return
	}
	result, err := s.manager.BulkSaveLibraryReviews(r.PathValue("id"), input)
	if err != nil {
		writeMappedError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) listLibraryCandidates(w http.ResponseWriter, r *http.Request) {
	offset, err := queryInt(r, "offset", 0, 0, 1<<30)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	limit, err := queryInt(r, "limit", 50, 1, 200)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	q := r.URL.Query()
	page, err := s.manager.ListLibraryCandidates(
		r.PathValue("id"),
		q.Get("polarity"),
		q.Get("type"),
		q.Get("status"),
		q.Get("decision"),
		q.Get("q"),
		offset,
		limit,
	)
	if err != nil {
		writeMappedError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, page)
}

func (s *Server) exportLibrary(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Polarity string `json:"polarity"`
	}
	if !decodeBody(w, r, &req) {
		return
	}
	summary, err := s.manager.ExportRunLibrary(r.PathValue("id"), strings.TrimSpace(req.Polarity))
	if err != nil {
		writeMappedError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, summary)
}

func (s *Server) downloadLibraryExport(w http.ResponseWriter, r *http.Request) {
	path, err := s.manager.LibraryExportFilePath(r.PathValue("id"), r.PathValue("exportId"))
	if err != nil {
		writeMappedError(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/tab-separated-values; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="isometatlas-library-export-%s.tsv"`, r.PathValue("exportId")))
	http.ServeFile(w, r, path)
}
