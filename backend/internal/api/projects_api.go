package api

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"isometatlas/backend/internal/jobs"
)

type projectRequest struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

type projectPatchRequest struct {
	Name            *string `json:"name"`
	Description     *string `json:"description"`
	ReferenceSample *string `json:"reference_sample"`
}

type sampleRegisterRequest struct {
	SampleID     string `json:"sample_id"`
	Role         string `json:"role"`
	Polarity     string `json:"polarity"`
	NormalizedID string `json:"normalized_id"`
	Group        string `json:"group"`
	MzMLPath     string `json:"mzml_path"`
}

func (s *Server) listProjects(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"projects": s.manager.ListProjects()})
}

func (s *Server) createProject(w http.ResponseWriter, r *http.Request) {
	var req projectRequest
	if !decodeBody(w, r, &req) {
		return
	}
	project, err := s.manager.CreateProject(req.Name, req.Description)
	if err != nil {
		writeMappedError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, project)
}

func (s *Server) getProject(w http.ResponseWriter, r *http.Request) {
	project, err := s.manager.GetProject(r.PathValue("id"))
	if err != nil {
		writeMappedError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, project)
}

func (s *Server) updateProject(w http.ResponseWriter, r *http.Request) {
	var req projectPatchRequest
	if !decodeBody(w, r, &req) {
		return
	}
	project, err := s.manager.UpdateProject(r.PathValue("id"), jobs.ProjectPatch{
		Name:            req.Name,
		Description:     req.Description,
		ReferenceSample: req.ReferenceSample,
	})
	if err != nil {
		writeMappedError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, project)
}

func (s *Server) deleteProject(w http.ResponseWriter, r *http.Request) {
	result, err := s.manager.DeleteProject(r.PathValue("id"))
	if err != nil {
		writeMappedError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) listSamples(w http.ResponseWriter, r *http.Request) {
	samples, err := s.manager.ListSamples(r.PathValue("id"))
	if err != nil {
		writeMappedError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"samples": samples})
}

func (s *Server) getSample(w http.ResponseWriter, r *http.Request) {
	sample, err := s.manager.GetSample(r.PathValue("id"), r.PathValue("sampleId"))
	if err != nil {
		writeMappedError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, sample)
}

type sampleBatchUpdateRequest struct {
	Updates []jobs.SampleUpdate `json:"updates"`
}

func (s *Server) batchUpdateSamples(w http.ResponseWriter, r *http.Request) {
	var req sampleBatchUpdateRequest
	if !decodeBody(w, r, &req) {
		return
	}
	updated, err := s.manager.UpdateSamples(r.PathValue("id"), req.Updates)
	if err != nil {
		writeMappedError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"samples": updated, "updated": len(updated)})
}

func (s *Server) updateSample(w http.ResponseWriter, r *http.Request) {
	var req jobs.SampleUpdate
	if !decodeBody(w, r, &req) {
		return
	}
	req.SampleID = r.PathValue("sampleId")
	updated, err := s.manager.UpdateSamples(r.PathValue("id"), []jobs.SampleUpdate{req})
	if err != nil {
		writeMappedError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, updated[0])
}

func (s *Server) deleteSample(w http.ResponseWriter, r *http.Request) {
	if err := s.manager.DeleteSample(r.PathValue("id"), r.PathValue("sampleId")); err != nil {
		writeMappedError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": r.PathValue("sampleId")})
}

func (s *Server) registerSample(w http.ResponseWriter, r *http.Request) {
	var req sampleRegisterRequest
	if !decodeBody(w, r, &req) {
		return
	}
	sample, err := s.manager.AddSample(r.PathValue("id"), jobs.SampleInput{
		SampleID:     req.SampleID,
		Role:         req.Role,
		Polarity:     req.Polarity,
		NormalizedID: req.NormalizedID,
		Group:        req.Group,
		SourceName:   filepath.Base(req.MzMLPath),
	}, req.MzMLPath)
	if err != nil {
		writeMappedError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, sample)
}

// uploadSample streams a multipart/form-data upload into a temporary file and
// then hands it to the same managed project ingest path as registerSample.
// Metadata fields (sample_id, role, polarity, normalized_id, group) may appear
// in any order before or after the file part; query parameters are accepted as
// fallbacks.
func (s *Server) uploadSample(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("id")
	if _, err := s.manager.GetProject(projectID); err != nil {
		writeMappedError(w, err)
		return
	}
	maxBytes := s.manager.MaxUploadBytes()
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes+(8<<20))
	reader, err := r.MultipartReader()
	if err != nil {
		writeError(w, http.StatusBadRequest, "multipart/form-data is required: "+err.Error())
		return
	}
	fields := map[string]string{}
	var tmpPath, originalName string
	var fileSize int64
	fileSeen := false
	cleanup := func() {
		if tmpPath != "" {
			_ = os.Remove(tmpPath)
		}
	}
	defer cleanup()

	tmpDir := filepath.Join(s.manager.DataDir(), "tmp")
	if err := os.MkdirAll(tmpDir, 0o755); err != nil {
		writeError(w, http.StatusInternalServerError, "create upload temp directory: "+err.Error())
		return
	}
	for {
		part, err := reader.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			var maxErr *http.MaxBytesError
			if errorsAs(err, &maxErr) {
				writeError(w, http.StatusRequestEntityTooLarge, fmt.Sprintf("upload exceeds the maximum size of %d bytes", maxBytes))
				return
			}
			writeError(w, http.StatusBadRequest, "read multipart upload: "+err.Error())
			return
		}
		name := part.FormName()
		if name == "file" || part.FileName() != "" {
			if fileSeen {
				part.Close()
				writeError(w, http.StatusBadRequest, "only one mzML file part is allowed")
				return
			}
			fileSeen = true
			originalName = part.FileName()
			tmp, err := os.CreateTemp(tmpDir, "upload-*")
			if err != nil {
				part.Close()
				writeError(w, http.StatusInternalServerError, "create upload temp file: "+err.Error())
				return
			}
			tmpPath = tmp.Name()
			written, copyErr := io.Copy(tmp, io.LimitReader(part, maxBytes+1))
			closeErr := tmp.Close()
			part.Close()
			if copyErr != nil {
				writeError(w, http.StatusBadRequest, "read uploaded file: "+copyErr.Error())
				return
			}
			if closeErr != nil {
				writeError(w, http.StatusInternalServerError, "close upload temp file: "+closeErr.Error())
				return
			}
			if written > maxBytes {
				writeError(w, http.StatusRequestEntityTooLarge, fmt.Sprintf("upload exceeds the maximum size of %d bytes", maxBytes))
				return
			}
			if written == 0 {
				writeError(w, http.StatusBadRequest, "uploaded file is empty")
				return
			}
			fileSize = written
			continue
		}
		value, _ := io.ReadAll(io.LimitReader(part, 4096))
		part.Close()
		if len(value) >= 4096 {
			writeError(w, http.StatusBadRequest, fmt.Sprintf("metadata field %q is too long", name))
			return
		}
		fields[name] = strings.TrimSpace(string(value))
	}
	if !fileSeen {
		writeError(w, http.StatusBadRequest, `missing multipart file field "file"`)
		return
	}
	if originalName == "" {
		writeError(w, http.StatusBadRequest, "uploaded file is missing a filename")
		return
	}
	_ = fileSize
	field := func(key string) string {
		if v := strings.TrimSpace(fields[key]); v != "" {
			return v
		}
		return strings.TrimSpace(r.URL.Query().Get(key))
	}
	sample, err := s.manager.AddSample(projectID, jobs.SampleInput{
		SampleID:     field("sample_id"),
		Role:         field("role"),
		Polarity:     field("polarity"),
		NormalizedID: field("normalized_id"),
		Group:        field("group"),
		SourceName:   filepath.Base(originalName),
	}, tmpPath)
	if err != nil {
		writeMappedError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, sample)
}
