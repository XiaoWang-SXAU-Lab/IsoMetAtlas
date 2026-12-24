package api

import (
	"fmt"
	"net/http"

	"isometatlas/backend/internal/jobs"
)

func (s *Server) listLibraryReleases(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"releases": s.manager.ListLibraryReleases()})
}

func (s *Server) listLibraryReleaseSources(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"sources": s.manager.ListLibraryReleaseSources()})
}

func (s *Server) createLibraryRelease(w http.ResponseWriter, r *http.Request) {
	var input jobs.LibraryReleaseInput
	if !decodeBody(w, r, &input) {
		return
	}
	release, err := s.manager.CreateLibraryRelease(input)
	if err != nil {
		writeMappedError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, release)
}

func (s *Server) getLibraryRelease(w http.ResponseWriter, r *http.Request) {
	release, err := s.manager.GetLibraryRelease(r.PathValue("id"))
	if err != nil {
		writeMappedError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, release)
}

func (s *Server) downloadLibraryReleaseFile(kind string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		path, filename, contentType, err := s.manager.LibraryReleaseFile(r.PathValue("id"), kind)
		if err != nil {
			writeMappedError(w, err)
			return
		}
		w.Header().Set("Content-Type", contentType)
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
		http.ServeFile(w, r, path)
	}
}
