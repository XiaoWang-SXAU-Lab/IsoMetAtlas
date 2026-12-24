package jobs

import (
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

type LibraryReview struct {
	RunID             string `json:"run_id"`
	Polarity          string `json:"polarity"`
	CandidateKey      string `json:"candidate_key"`
	CandidateType     string `json:"candidate_type"`
	FeatureIndex      int    `json:"feature_index"`
	LibrarySpectrumID string `json:"library_spectrum_id,omitempty"`
	CompoundID        string `json:"compound_id,omitempty"`
	Adduct            string `json:"adduct,omitempty"`
	CompoundName      string `json:"compound_name,omitempty"`
	Decision          string `json:"decision"`
	Note              string `json:"note,omitempty"`
	Reviewer          string `json:"reviewer,omitempty"`
	UpdatedAt         string `json:"updated_at"`
}

type LibraryReviewInput struct {
	Polarity          string `json:"polarity"`
	CandidateType     string `json:"candidate_type"`
	FeatureIndex      int    `json:"feature_index"`
	LibrarySpectrumID string `json:"library_spectrum_id"`
	CompoundID        string `json:"compound_id"`
	Adduct            string `json:"adduct"`
	CompoundName      string `json:"compound_name"`
	Decision          string `json:"decision"`
	Note              string `json:"note"`
	Reviewer          string `json:"reviewer"`
}

type LibraryCatalogEntry struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Directory      string `json:"directory"`
	SpectraPath    string `json:"spectra_path,omitempty"`
	CompoundsPath  string `json:"compounds_path,omitempty"`
	HasSpectra     bool   `json:"has_spectra"`
	HasCompounds   bool   `json:"has_compounds"`
	SpectraCount   int    `json:"spectra_count"`
	CompoundsCount int    `json:"compounds_count"`
}

type LibraryCandidatesPage struct {
	RunID          string              `json:"run_id"`
	Polarity       string              `json:"polarity"`
	Type           string              `json:"type"`
	JobID          string              `json:"job_id"`
	Total          int                 `json:"total"`
	Offset         int                 `json:"offset"`
	Limit          int                 `json:"limit"`
	Rows           []map[string]string `json:"rows"`
	DecisionCounts map[string]int      `json:"decision_counts"`
	StatusCounts   map[string]int      `json:"status_counts"`
}

type LibraryBulkReviewItem struct {
	FeatureIndex      int    `json:"feature_index"`
	LibrarySpectrumID string `json:"library_spectrum_id"`
	CompoundID        string `json:"compound_id"`
	Adduct            string `json:"adduct"`
	CompoundName      string `json:"compound_name"`
}

type LibraryBulkReviewInput struct {
	Polarity      string                  `json:"polarity"`
	CandidateType string                  `json:"candidate_type"`
	Decision      string                  `json:"decision"`
	Note          string                  `json:"note"`
	Reviewer      string                  `json:"reviewer"`
	Items         []LibraryBulkReviewItem `json:"items"`
}

func (m *Manager) BulkSaveLibraryReviews(runID string, input LibraryBulkReviewInput) (map[string]any, error) {
	run, ok := m.store.GetRun(runID)
	if !ok {
		return nil, notFoundf("run %q not found", runID)
	}
	pol, err := resolveRunPolarity(run, input.Polarity, false)
	if err != nil {
		return nil, err
	}
	ctype := strings.ToLower(strings.TrimSpace(input.CandidateType))
	if ctype == "" {
		ctype = "spectrum"
	}
	if ctype != "spectrum" && ctype != "compound" {
		return nil, invalidf("candidate_type must be spectrum or compound")
	}
	decision := strings.ToLower(strings.TrimSpace(input.Decision))
	if decision != "accepted" && decision != "rejected" && decision != "deferred" {
		return nil, invalidf("decision must be accepted, rejected or deferred")
	}
	note := strings.TrimSpace(input.Note)
	if utf8.RuneCountInString(note) > 2000 {
		return nil, invalidf("note is too long (max 2000 characters)")
	}
	reviewer := strings.TrimSpace(input.Reviewer)
	if reviewer == "" {
		reviewer = "local"
	}
	if utf8.RuneCountInString(reviewer) > 100 {
		return nil, invalidf("reviewer is too long")
	}
	if len(input.Items) == 0 {
		return nil, invalidf("items must contain at least one candidate")
	}
	if len(input.Items) > 500 {
		return nil, invalidf("bulk review supports at most 500 items")
	}
	seen := map[string]bool{}
	updatedAt := now()
	reviews := make([]*LibraryReview, 0, len(input.Items))
	for index, item := range input.Items {
		if item.FeatureIndex < 0 {
			return nil, invalidf("items[%d]: feature_index must be >= 0", index)
		}
		spectrumID := strings.TrimSpace(item.LibrarySpectrumID)
		compoundID := strings.TrimSpace(item.CompoundID)
		adduct := strings.TrimSpace(item.Adduct)
		if ctype == "spectrum" && spectrumID == "" {
			return nil, invalidf("items[%d]: library_spectrum_id is required for a spectrum candidate", index)
		}
		if ctype == "compound" && (compoundID == "" || adduct == "") {
			return nil, invalidf("items[%d]: compound_id and adduct are required for a compound candidate", index)
		}
		key := candidateKey(ctype, item.FeatureIndex, spectrumID, compoundID, adduct)
		if seen[key] {
			return nil, invalidf("items[%d]: duplicate candidate %q in bulk request", index, key)
		}
		seen[key] = true
		reviews = append(reviews, &LibraryReview{
			RunID: runID, Polarity: pol, CandidateKey: key, CandidateType: ctype,
			FeatureIndex: item.FeatureIndex, LibrarySpectrumID: spectrumID,
			CompoundID: compoundID, Adduct: adduct, CompoundName: strings.TrimSpace(item.CompoundName),
			Decision: decision, Note: note, Reviewer: reviewer, UpdatedAt: updatedAt,
		})
	}
	if err := m.store.SaveLibraryReviews(reviews); err != nil {
		return nil, err
	}
	return map[string]any{
		"run_id": runID, "polarity": pol, "candidate_type": ctype,
		"decision": decision, "updated": len(reviews), "reviews": reviews,
	}, nil
}

type LibraryExportSummary struct {
	ExportID     string         `json:"export_id"`
	RunID        string         `json:"run_id"`
	ProjectID    string         `json:"project_id"`
	Polarity     string         `json:"polarity"`
	Directory    string         `json:"directory"`
	EntriesPath  string         `json:"entries_path"`
	ManifestPath string         `json:"manifest_path"`
	DownloadPath string         `json:"download_path"`
	GeneratedAt  string         `json:"generated_at"`
	Accepted     int            `json:"accepted"`
	RowsWritten  int            `json:"rows_written"`
	Counts       map[string]int `json:"counts"`
	SourceJobID  string         `json:"source_job_id"`
}

func candidateKey(candidateType string, featureIndex int, spectrumID, compoundID, adduct string) string {
	if candidateType == "compound" {
		return fmt.Sprintf("compound:%d:%s:%s", featureIndex, compoundID, adduct)
	}
	return fmt.Sprintf("spectrum:%d:%s", featureIndex, spectrumID)
}

func (m *Manager) LibraryCatalog() []LibraryCatalogEntry {
	out := make([]LibraryCatalogEntry, 0)
	root := strings.TrimSpace(m.cfg.LibraryDir)
	if root == "" {
		return out
	}
	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return out
	}
	add := func(id, dir string) {
		entry := LibraryCatalogEntry{ID: id, Name: id, Directory: dir}
		spectra := filepath.Join(dir, "library-spectra.tsv")
		if info, err := os.Stat(spectra); err == nil && info.Mode().IsRegular() {
			entry.SpectraPath = spectra
			entry.HasSpectra = true
			entry.SpectraCount = countTSVDataRows(spectra)
		}
		compounds := filepath.Join(dir, "library-compounds.tsv")
		if info, err := os.Stat(compounds); err == nil && info.Mode().IsRegular() {
			entry.CompoundsPath = compounds
			entry.HasCompounds = true
			entry.CompoundsCount = countTSVDataRows(compounds)
		}
		if entry.HasSpectra || entry.HasCompounds {
			out = append(out, entry)
		}
	}
	if info, err := os.Stat(filepath.Join(rootAbs, "library-spectra.tsv")); err == nil && info.Mode().IsRegular() {
		add(filepath.Base(rootAbs), rootAbs)
	}
	entries, err := os.ReadDir(rootAbs)
	if err != nil {
		return out
	}
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		add(entry.Name(), filepath.Join(rootAbs, entry.Name()))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func resolveRunPolarity(run *Run, requested string, allowEmpty bool) (string, error) {
	pol := strings.ToLower(strings.TrimSpace(requested))
	if pol == "" {
		if run.Config.Polarity == "neg" || run.Config.Polarity == "pos" {
			pol = run.Config.Polarity
		} else if allowEmpty && run.Config.Polarity == "both" {
			return "", nil
		} else if allowEmpty {
			return "", nil
		} else {
			return "", invalidf("polarity is required for a both-polarity run")
		}
	}
	if pol != "neg" && pol != "pos" {
		return "", invalidf("polarity must be neg or pos")
	}
	return pol, nil
}

func (m *Manager) ListLibraryReviews(runID, polarity string) ([]*LibraryReview, error) {
	run, ok := m.store.GetRun(runID)
	if !ok {
		return nil, notFoundf("run %q not found", runID)
	}
	pol, err := resolveRunPolarity(run, polarity, true)
	if err != nil {
		return nil, err
	}
	return m.store.ListLibraryReviews(runID, pol), nil
}

func (m *Manager) SaveLibraryReview(runID string, input LibraryReviewInput) (*LibraryReview, error) {
	if _, ok := m.store.GetRun(runID); !ok {
		return nil, notFoundf("run %q not found", runID)
	}
	pol := strings.ToLower(strings.TrimSpace(input.Polarity))
	if pol != "neg" && pol != "pos" {
		return nil, invalidf("polarity must be neg or pos")
	}
	ctype := strings.ToLower(strings.TrimSpace(input.CandidateType))
	if ctype == "" {
		ctype = "spectrum"
	}
	if ctype != "spectrum" && ctype != "compound" {
		return nil, invalidf("candidate_type must be spectrum or compound")
	}
	if input.FeatureIndex < 0 {
		return nil, invalidf("feature_index must be >= 0")
	}
	decision := strings.ToLower(strings.TrimSpace(input.Decision))
	if decision != "accepted" && decision != "rejected" && decision != "deferred" {
		return nil, invalidf("decision must be accepted, rejected or deferred")
	}
	note := strings.TrimSpace(input.Note)
	if utf8.RuneCountInString(note) > 2000 {
		return nil, invalidf("note is too long (max 2000 characters)")
	}
	reviewer := strings.TrimSpace(input.Reviewer)
	if reviewer == "" {
		reviewer = "local"
	}
	if utf8.RuneCountInString(reviewer) > 100 {
		return nil, invalidf("reviewer is too long")
	}
	spectrumID := strings.TrimSpace(input.LibrarySpectrumID)
	compoundID := strings.TrimSpace(input.CompoundID)
	adduct := strings.TrimSpace(input.Adduct)
	if ctype == "spectrum" && spectrumID == "" {
		return nil, invalidf("library_spectrum_id is required for a spectrum candidate")
	}
	if ctype == "compound" && (compoundID == "" || adduct == "") {
		return nil, invalidf("compound_id and adduct are required for a compound candidate")
	}
	review := &LibraryReview{
		RunID:             runID,
		Polarity:          pol,
		CandidateKey:      candidateKey(ctype, input.FeatureIndex, spectrumID, compoundID, adduct),
		CandidateType:     ctype,
		FeatureIndex:      input.FeatureIndex,
		LibrarySpectrumID: spectrumID,
		CompoundID:        compoundID,
		Adduct:            adduct,
		CompoundName:      strings.TrimSpace(input.CompoundName),
		Decision:          decision,
		Note:              note,
		Reviewer:          reviewer,
		UpdatedAt:         now(),
	}
	if err := m.store.SaveLibraryReview(review); err != nil {
		return nil, err
	}
	return review, nil
}

func (m *Manager) latestLibraryJob(runID, polarity string) (*Job, bool) {
	for _, job := range m.store.ListJobs("", runID) {
		if job.Kind != "library_match" || job.Status != StatusSucceeded {
			continue
		}
		pol, _ := stringParam(job.Request, "polarity", false, "neg")
		if strings.EqualFold(pol, polarity) {
			return job, true
		}
	}
	return nil, false
}

func readCSVMap(path string) ([]string, []map[string]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()
	reader := csv.NewReader(f)
	reader.FieldsPerRecord = -1
	if strings.EqualFold(filepath.Ext(path), ".tsv") {
		reader.Comma = '\t'
	}
	header, err := reader.Read()
	if err != nil {
		return nil, nil, fmt.Errorf("read header: %w", err)
	}
	if len(header) > 0 {
		header[0] = strings.TrimPrefix(header[0], "\ufeff")
	}
	rows := make([]map[string]string, 0)
	for {
		record, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, nil, fmt.Errorf("read row: %w", err)
		}
		row := make(map[string]string, len(header))
		for i, col := range header {
			if i < len(record) {
				row[col] = record[i]
			} else {
				row[col] = ""
			}
		}
		rows = append(rows, row)
	}
	return header, rows, nil
}

func candidateKeyFromRow(row map[string]string, ctype string) string {
	featureIndex, _ := strconv.Atoi(strings.TrimSpace(row["feature_index"]))
	if ctype == "compound" {
		return candidateKey(ctype, featureIndex, "", row["compound_id"], row["adduct"])
	}
	return candidateKey(ctype, featureIndex, row["library_spectrum_id"], "", "")
}

func (m *Manager) ListLibraryCandidates(runID, polarity, candidateType, status, decision, query string, offset, limit int) (*LibraryCandidatesPage, error) {
	run, ok := m.store.GetRun(runID)
	if !ok {
		return nil, notFoundf("run %q not found", runID)
	}
	pol, err := resolveRunPolarity(run, polarity, false)
	if err != nil {
		return nil, err
	}
	ctype := strings.ToLower(strings.TrimSpace(candidateType))
	if ctype == "" {
		ctype = "spectrum"
	}
	if ctype != "spectrum" && ctype != "compound" {
		return nil, invalidf("type must be spectrum or compound")
	}
	if offset < 0 {
		offset = 0
	}
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	job, found := m.latestLibraryJob(runID, pol)
	if !found {
		return nil, notFoundf("no succeeded library_match job for run %s polarity %s", runID, pol)
	}
	outDir, _ := stringParam(job.Request, "out_dir", false, "")
	fileName := "library-candidates.csv"
	if ctype == "compound" {
		fileName = "library-compounds-candidates.csv"
	}
	_, rows, err := readCSVMap(filepath.Join(outDir, fileName))
	if err != nil {
		return nil, fmt.Errorf("read library candidates: %w", err)
	}
	reviews := map[string]*LibraryReview{}
	for _, review := range m.store.ListLibraryReviews(runID, pol) {
		if review.CandidateType == ctype {
			reviews[review.CandidateKey] = review
		}
	}
	decisionFilter := strings.ToLower(strings.TrimSpace(decision))
	statusFilter := strings.TrimSpace(status)
	q := strings.ToLower(strings.TrimSpace(query))

	page := &LibraryCandidatesPage{
		RunID:          runID,
		Polarity:       pol,
		Type:           ctype,
		JobID:          job.ID,
		Offset:         offset,
		Limit:          limit,
		Rows:           make([]map[string]string, 0, limit),
		DecisionCounts: map[string]int{"pending": 0, "accepted": 0, "rejected": 0, "deferred": 0},
		StatusCounts:   map[string]int{},
	}
	matched := 0
	for _, raw := range rows {
		row := make(map[string]string, len(raw)+6)
		for k, v := range raw {
			row[k] = v
		}
		key := candidateKeyFromRow(raw, ctype)
		row["candidate_key"] = key
		row["candidate_type"] = ctype
		decisionValue := "pending"
		note := ""
		reviewer := ""
		updatedAt := ""
		if review, ok := reviews[key]; ok {
			decisionValue = review.Decision
			note = review.Note
			reviewer = review.Reviewer
			updatedAt = review.UpdatedAt
		}
		row["decision"] = decisionValue
		row["decision_note"] = note
		row["reviewer"] = reviewer
		row["review_updated_at"] = updatedAt
		page.DecisionCounts[decisionValue]++
		if ctype == "spectrum" {
			page.StatusCounts[raw["status"]]++
		}
		if statusFilter != "" && !strings.EqualFold(strings.TrimSpace(raw["status"]), statusFilter) {
			continue
		}
		if decisionFilter != "" && decisionValue != decisionFilter {
			continue
		}
		if q != "" {
			haystack := strings.ToLower(strings.Join([]string{
				raw["compound_name"], raw["library_compound_id"], raw["library_spectrum_id"],
				raw["query_sample"], raw["feature_index"],
			}, " "))
			if !strings.Contains(haystack, q) {
				continue
			}
		}
		if matched >= offset && len(page.Rows) < limit {
			page.Rows = append(page.Rows, row)
		}
		matched++
	}
	page.Total = matched
	return page, nil
}

var exportColumns = []string{
	"run_id", "project_id", "polarity", "export_id", "exported_at", "decision",
	"reviewer", "note", "candidate_type", "candidate_key", "feature_index",
	"query_mz", "query_rt_seconds", "query_sample", "library_spectrum_id",
	"library_source", "compound_id", "compound_name", "formula", "inchikey",
	"adduct", "library_precursor_mz", "precursor_error_ppm", "cosine",
	"matched_fraction", "matched_peaks", "decoy_cosine", "score_margin",
	"status", "flags", "tdc_outcome", "fdr_qvalue", "rt_reference_seconds",
	"rt_error_seconds", "rt_tolerance_seconds", "rt_status", "theoretical_mz",
	"mz_error_ppm", "license",
}

func sha256File(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func (m *Manager) ExportRunLibrary(runID, polarity string) (*LibraryExportSummary, error) {
	run, ok := m.store.GetRun(runID)
	if !ok {
		return nil, notFoundf("run %q not found", runID)
	}
	pol, err := resolveRunPolarity(run, polarity, false)
	if err != nil {
		return nil, err
	}
	job, found := m.latestLibraryJob(runID, pol)
	if !found {
		return nil, conflictf("no succeeded library_match job for run %s polarity %s", runID, pol)
	}
	outDir, _ := stringParam(job.Request, "out_dir", false, "")
	if outDir == "" {
		return nil, conflictf("library job %s has no output directory", job.ID)
	}
	_, spectrumRows, _ := readCSVMap(filepath.Join(outDir, "library-candidates.csv"))
	_, compoundRows, _ := readCSVMap(filepath.Join(outDir, "library-compounds-candidates.csv"))
	candidateMap := map[string]map[string]string{}
	for _, row := range spectrumRows {
		candidateMap[candidateKeyFromRow(row, "spectrum")] = row
	}
	for _, row := range compoundRows {
		candidateMap[candidateKeyFromRow(row, "compound")] = row
	}

	reviews := m.store.ListLibraryReviews(runID, pol)
	counts := map[string]int{"pending": 0, "accepted": 0, "rejected": 0, "deferred": 0}
	accepted := make([]*LibraryReview, 0)
	for _, review := range reviews {
		counts[review.Decision]++
		if review.Decision == "accepted" {
			accepted = append(accepted, review)
		}
	}
	if len(accepted) == 0 {
		return nil, invalidf("no accepted candidates to export for run %s polarity %s", runID, pol)
	}
	sort.Slice(accepted, func(i, j int) bool {
		if accepted[i].FeatureIndex != accepted[j].FeatureIndex {
			return accepted[i].FeatureIndex < accepted[j].FeatureIndex
		}
		return accepted[i].CandidateKey < accepted[j].CandidateKey
	})

	exportID := time.Now().UTC().Format("20060102-150405") + "-" + randomHex(3)
	generatedAt := now()
	exportDir := filepath.Join(run.RunDir, "exports", "library-export-"+exportID)
	if err := os.MkdirAll(exportDir, 0o755); err != nil {
		return nil, fmt.Errorf("create export directory: %w", err)
	}
	entriesPath := filepath.Join(exportDir, "library-entries.tsv")
	f, err := os.Create(entriesPath)
	if err != nil {
		return nil, fmt.Errorf("create export entries: %w", err)
	}
	writer := csv.NewWriter(f)
	writer.Comma = '\t'
	_ = writer.Write(exportColumns)
	rowsWritten := 0
	for _, review := range accepted {
		raw := candidateMap[review.CandidateKey]
		missing := raw == nil
		if raw == nil {
			raw = map[string]string{}
		}
		value := func(key string) string {
			if v, ok := raw[key]; ok && v != "" {
				return v
			}
			switch key {
			case "feature_index":
				return strconv.Itoa(review.FeatureIndex)
			case "library_spectrum_id":
				return review.LibrarySpectrumID
			case "compound_id":
				if review.CompoundID != "" {
					return review.CompoundID
				}
				return raw["library_compound_id"]
			case "compound_name":
				return review.CompoundName
			case "adduct":
				if raw["library_adduct"] != "" {
					return raw["library_adduct"]
				}
				return review.Adduct
			case "library_precursor_mz":
				if raw["theoretical_mz"] != "" {
					return raw["theoretical_mz"]
				}
				return raw["library_precursor_mz"]
			case "precursor_error_ppm":
				if raw["mz_error_ppm"] != "" {
					return raw["mz_error_ppm"]
				}
				return raw["precursor_error_ppm"]
			case "license":
				if raw["library_license"] != "" {
					return raw["library_license"]
				}
				return raw["license"]
			}
			return raw[key]
		}
		record := make([]string, len(exportColumns))
		for i, col := range exportColumns {
			switch col {
			case "run_id":
				record[i] = run.ID
			case "project_id":
				record[i] = run.ProjectID
			case "polarity":
				record[i] = pol
			case "export_id":
				record[i] = exportID
			case "exported_at":
				record[i] = generatedAt
			case "decision":
				record[i] = review.Decision
			case "reviewer":
				record[i] = review.Reviewer
			case "note":
				record[i] = review.Note
			case "candidate_type":
				record[i] = review.CandidateType
			case "candidate_key":
				record[i] = review.CandidateKey
			case "flags":
				flags := value("flags")
				if missing {
					if flags != "" {
						flags += ";"
					}
					flags += "candidate_row_missing"
				}
				record[i] = flags
			default:
				record[i] = value(col)
			}
		}
		if err := writer.Write(record); err != nil {
			f.Close()
			return nil, fmt.Errorf("write export row: %w", err)
		}
		rowsWritten++
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		f.Close()
		return nil, fmt.Errorf("flush export entries: %w", err)
	}
	if err := f.Close(); err != nil {
		return nil, fmt.Errorf("close export entries: %w", err)
	}

	entriesInfo, err := os.Stat(entriesPath)
	if err != nil {
		return nil, err
	}
	entriesHash, err := sha256File(entriesPath)
	if err != nil {
		return nil, err
	}
	manifest := map[string]any{
		"schema_version": "1.0",
		"export_id":      exportID,
		"run_id":         run.ID,
		"project_id":     run.ProjectID,
		"polarity":       pol,
		"generated_at":   generatedAt,
		"source_library_job": map[string]any{
			"job_id":  job.ID,
			"out_dir": outDir,
		},
		"counts": map[string]any{
			"accepted":      len(accepted),
			"rejected":      counts["rejected"],
			"deferred":      counts["deferred"],
			"total_reviews": len(reviews),
		},
		"rows_written": rowsWritten,
		"files": map[string]any{
			"library-entries.tsv": map[string]any{
				"path":   entriesPath,
				"bytes":  entriesInfo.Size(),
				"sha256": entriesHash,
			},
		},
		"columns": exportColumns,
		"notes": []string{
			"Entries are curated candidate evidence accepted in this run; they are not identity confirmations or calibrated-FDR findings.",
			"Library provenance/licence fields travel with each row; redistribution rights are not granted by this export.",
			"Rejected/deferred candidates remain in the review store and are not included in library-entries.tsv.",
		},
	}
	manifestPath := filepath.Join(exportDir, "library-export.json")
	if err := writeJSON(manifestPath, manifest); err != nil {
		return nil, fmt.Errorf("write export manifest: %w", err)
	}

	return &LibraryExportSummary{
		ExportID:     exportID,
		RunID:        run.ID,
		ProjectID:    run.ProjectID,
		Polarity:     pol,
		Directory:    exportDir,
		EntriesPath:  entriesPath,
		ManifestPath: manifestPath,
		DownloadPath: fmt.Sprintf("/api/runs/%s/library-export/%s/download", run.ID, exportID),
		GeneratedAt:  generatedAt,
		Accepted:     len(accepted),
		RowsWritten:  rowsWritten,
		Counts:       counts,
		SourceJobID:  job.ID,
	}, nil
}

func (m *Manager) LibraryExportFilePath(runID, exportID string) (string, error) {
	if exportID == "" {
		return "", invalidf("export_id is required")
	}
	for _, r := range exportID {
		if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_') {
			return "", invalidf("invalid export_id")
		}
	}
	run, ok := m.store.GetRun(runID)
	if !ok {
		return "", notFoundf("run %q not found", runID)
	}
	path := filepath.Join(run.RunDir, "exports", "library-export-"+exportID, "library-entries.tsv")
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return "", notFoundf("library export %q not found", exportID)
	}
	return path, nil
}

// countTSVDataRows returns the number of data rows in a TSV file, excluding
// the header line and trailing blank lines. Unreadable files count as 0.
func countTSVDataRows(path string) int {
	data, err := os.ReadFile(path)
	if err != nil || len(data) == 0 {
		return 0
	}
	lines := strings.Split(strings.TrimRight(string(data), "\r\n"), "\n")
	if len(lines) <= 1 {
		return 0
	}
	return len(lines) - 1
}
