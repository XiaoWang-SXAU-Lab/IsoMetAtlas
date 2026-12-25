package api

import (
	"net/http"
	"strconv"

	"isometatlas/backend/internal/jobs"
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

func (s *Server) runQCFilterPreview(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	data, err := s.manager.PreviewQCFilter(r.PathValue("id"), q.Get("polarity"), q.Get("preset"))
	if err != nil {
		writeMappedError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, data)
}

func (s *Server) runPairing(w http.ResponseWriter, r *http.Request) {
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
	data, err := s.manager.RunPairing(r.PathValue("id"), jobs.PairingFilter{
		Polarity: q.Get("polarity"), Q: q.Get("q"), EvidenceClass: q.Get("evidence_class"),
		PairStatus: q.Get("pair_status"), MirrorStatus: q.Get("mirror_status"),
		Offset: offset, Limit: limit,
	})
	if err != nil {
		writeMappedError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, data)
}

func (s *Server) runFeatures(w http.ResponseWriter, r *http.Request) {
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
	minDetected, err := queryInt(r, "min_detected", 0, 0, 1<<30)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	q := r.URL.Query()
	data, err := s.manager.RunFeatureExplorer(r.PathValue("id"), jobs.FeatureExplorerFilter{
		Polarity: q.Get("polarity"), Q: q.Get("q"), Preset: q.Get("preset"),
		Annotation: q.Get("annotation"), Mirror: q.Get("mirror"), Network: q.Get("network"),
		Review: q.Get("review"), Sort: q.Get("sort"), MinDetected: minDetected,
		Offset: offset, Limit: limit,
	})
	if err != nil {
		writeMappedError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, data)
}

func (s *Server) runFeatureDetail(w http.ResponseWriter, r *http.Request) {
	index, err := strconv.Atoi(r.PathValue("index"))
	if err != nil || index < 0 {
		writeError(w, http.StatusBadRequest, "feature index must be a non-negative integer")
		return
	}
	data, err := s.manager.RunFeatureExplorerDetail(r.PathValue("id"), index, r.URL.Query().Get("polarity"))
	if err != nil {
		writeMappedError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, data)
}

func (s *Server) runPathway(w http.ResponseWriter, r *http.Request) {
	data, err := s.manager.GetRunPathway(r.PathValue("id"), r.URL.Query().Get("polarity"))
	if err != nil {
		writeMappedError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, data)
}

func (s *Server) runFeatureOverview(w http.ResponseWriter, r *http.Request) {
	data, err := s.manager.RunFeatureOverview(r.PathValue("id"), r.URL.Query().Get("polarity"))
	if err != nil {
		writeMappedError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, data)
}
