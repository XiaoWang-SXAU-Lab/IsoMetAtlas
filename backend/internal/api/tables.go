package api

import (
	"encoding/csv"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"isometatlas/backend/internal/jobs"
)

type tableInfo struct {
	Path  string `json:"path"`
	Bytes int64  `json:"bytes"`
}

type tableResponse struct {
	Path        string     `json:"path"`
	Columns     []string   `json:"columns"`
	Rows        [][]string `json:"rows"`
	Offset      int        `json:"offset"`
	Limit       int        `json:"limit"`
	Total       int        `json:"total"`
	FilterCol   string     `json:"filter_col,omitempty"`
	FilterValue string     `json:"filter_value,omitempty"`
}

func (s *Server) listTables(w http.ResponseWriter, r *http.Request) {
	job, ok := s.manager.Get(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "job not found")
		return
	}
	root, err := jobRunRoot(job)
	if err != nil {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	tables, err := collectTables(root)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"job_id": job.ID, "tables": tables})
}

func (s *Server) getTable(w http.ResponseWriter, r *http.Request) {
	job, ok := s.manager.Get(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "job not found")
		return
	}
	root, err := jobRunRoot(job)
	if err != nil {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	path, err := resolveTablePath(root, r.URL.Query().Get("path"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	offset, err := queryInt(r, "offset", 0, 0, 1<<30)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	limit, err := queryInt(r, "limit", 100, 1, 1000)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	var t *tableResponse
	if isParquetFile(path) {
		t, err = readParquetTable(path, offset, limit, r.URL.Query().Get("filter_col"), r.URL.Query().Get("filter_value"))
	} else {
		t, err = readTable(path, offset, limit, r.URL.Query().Get("filter_col"), r.URL.Query().Get("filter_value"))
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, t)
}

func jobRunRoot(job *jobs.Job) (string, error) {
	if job == nil || strings.TrimSpace(job.RunDir) == "" {
		return "", fmt.Errorf("job has no run directory yet")
	}
	root, err := filepath.Abs(job.RunDir)
	if err != nil {
		return "", fmt.Errorf("resolve run directory: %w", err)
	}
	real, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", fmt.Errorf("resolve run directory symlinks: %w", err)
	}
	return real, nil
}

func collectTables(root string) ([]tableInfo, error) {
	var out []tableInfo
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		if !isTableFile(path) {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return nil
		}
		out = append(out, tableInfo{Path: filepath.ToSlash(rel), Bytes: info.Size()})
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out, nil
}

func isTableFile(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	return ext == ".csv" || ext == ".tsv" || ext == ".parquet"
}

func resolveTablePath(root, requested string) (string, error) {
	requested = strings.TrimSpace(requested)
	if requested == "" {
		return "", fmt.Errorf("table path is required")
	}
	if strings.ContainsRune(requested, 0) {
		return "", fmt.Errorf("table path contains NUL")
	}
	root, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", fmt.Errorf("resolve run directory symlinks: %w", err)
	}
	var path string
	if filepath.IsAbs(requested) {
		path = requested
	} else {
		path = filepath.Join(root, filepath.FromSlash(requested))
	}
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", fmt.Errorf("table not found: %s", requested)
	}
	rel, err := filepath.Rel(root, real)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", fmt.Errorf("table path escapes the job run directory")
	}
	if !isTableFile(real) {
		return "", fmt.Errorf("only CSV/TSV/Parquet tables can be read")
	}
	info, err := os.Stat(real)
	if err != nil || info.IsDir() {
		return "", fmt.Errorf("table is not a file")
	}
	return real, nil
}

func readTable(path string, offset, limit int, filterCol, filterValue string) (*tableResponse, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	reader := csv.NewReader(f)
	reader.FieldsPerRecord = -1
	if strings.EqualFold(filepath.Ext(path), ".tsv") {
		reader.Comma = '\t'
	}
	header, err := reader.Read()
	if err != nil {
		return nil, fmt.Errorf("read header: %w", err)
	}
	header[0] = strings.TrimPrefix(header[0], "\ufeff")
	columns := make([]string, len(header))
	copy(columns, header)
	filterIndex := -1
	if filterCol != "" {
		for i, col := range columns {
			if col == filterCol {
				filterIndex = i
				break
			}
		}
		if filterIndex < 0 {
			return nil, fmt.Errorf("unknown filter column %q", filterCol)
		}
	}

	rows := make([][]string, 0, limit)
	total := 0
	for {
		record, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("read table row: %w", err)
		}
		if filterIndex >= 0 {
			value := ""
			if filterIndex < len(record) {
				value = record[filterIndex]
			}
			if value != filterValue {
				continue
			}
		}
		if total >= offset && len(rows) < limit {
			row := make([]string, len(columns))
			copy(row, record)
			rows = append(rows, row)
		}
		total++
	}
	return &tableResponse{
		Path:        filepath.ToSlash(path),
		Columns:     columns,
		Rows:        rows,
		Offset:      offset,
		Limit:       limit,
		Total:       total,
		FilterCol:   filterCol,
		FilterValue: filterValue,
	}, nil
}

func queryInt(r *http.Request, key string, def, min, max int) (int, error) {
	raw := r.URL.Query().Get(key)
	if raw == "" {
		return def, nil
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value < min || value > max {
		return 0, fmt.Errorf("%s must be an integer between %d and %d", key, min, max)
	}
	return value, nil
}
