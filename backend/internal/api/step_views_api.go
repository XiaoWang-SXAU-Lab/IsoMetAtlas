package api

import (
	"net/http"
)

func (s *Server) runAnnotation(w http.ResponseWriter, r *http.Request) {
	data, err := s.manager.RunAnnotation(r.PathValue("id"), r.URL.Query().Get("polarity"))
	if err != nil {
		writeMappedError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, data)
}

func (s *Server) runAnnotationCandidate(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	data, err := s.manager.RunAnnotationCandidate(
		r.PathValue("id"),
		q.Get("polarity"),
		q.Get("type"),
		q.Get("feature_index"),
		q.Get("library_spectrum_id"),
		q.Get("compound_id"),
		q.Get("adduct"),
	)
	if err != nil {
		writeMappedError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, data)
}

func (s *Server) runNetwork(w http.ResponseWriter, r *http.Request) {
	offset, err := queryInt(r, "offset", 0, 0, 1<<30)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	limit, err := queryInt(r, "limit", 50, 1, 500)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	q := r.URL.Query()
	data, err := s.manager.RunNetwork(
		r.PathValue("id"),
		q.Get("polarity"),
		q.Get("component_id"),
		q.Get("edge_kind"),
		q.Get("edge_status"),
		offset,
		limit,
	)
	if err != nil {
		writeMappedError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, data)
}

func (s *Server) runQC(w http.ResponseWriter, r *http.Request) {
	data, err := s.manager.GetQCAssessment(r.PathValue("id"))
	if err != nil {
		writeMappedError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, data)
}
