package jobs

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// buildLibraryMatchJob builds the Rust library-match command over canonical
// spectral/compound tables. It is a standalone evidence job; it never claims
// identity confirmation or calibrated FDR.
func buildLibraryMatchJob(req map[string]any, engineBin string) (rustJobSpec, error) {
	if engineBin == "" {
		return rustJobSpec{}, fmt.Errorf("engine binary is not configured")
	}
	consensus, err := stringParam(req, "consensus", true, "")
	if err != nil {
		return rustJobSpec{}, err
	}
	spectra, err := stringParam(req, "spectra", true, "")
	if err != nil {
		return rustJobSpec{}, err
	}
	outDir, err := stringParam(req, "out_dir", true, "")
	if err != nil {
		return rustJobSpec{}, err
	}
	polarity, err := stringParam(req, "polarity", false, "neg")
	if err != nil {
		return rustJobSpec{}, err
	}
	if err := validatePolarity(polarity); err != nil {
		return rustJobSpec{}, err
	}
	precursorTol, err := floatParam(req, "precursor_tol_ppm", 10.0)
	if err != nil {
		return rustJobSpec{}, err
	}
	fragmentTol, err := floatParam(req, "fragment_tol_ppm", 20.0)
	if err != nil {
		return rustJobSpec{}, err
	}
	minCosine, err := floatParam(req, "min_cosine", 0.5)
	if err != nil {
		return rustJobSpec{}, err
	}
	minMatched, err := floatParam(req, "min_matched_fraction", 0.1)
	if err != nil {
		return rustJobSpec{}, err
	}
	assignmentMzTol, err := floatParam(req, "assignment_mz_tol_ppm", 10.0)
	if err != nil {
		return rustJobSpec{}, err
	}
	assignmentRtTol, err := floatParam(req, "assignment_rt_tol_seconds", 5.0)
	if err != nil {
		return rustJobSpec{}, err
	}
	topCandidates, err := intParam(req, "top_candidates", 5)
	if err != nil {
		return rustJobSpec{}, err
	}
	topCompounds, err := intParam(req, "top_compounds", 3)
	if err != nil {
		return rustJobSpec{}, err
	}
	maxScans, err := intParam(req, "max_scans_per_feature", 2)
	if err != nil {
		return rustJobSpec{}, err
	}
	topPeaks, err := intParam(req, "top_peaks", 100)
	if err != nil {
		return rustJobSpec{}, err
	}
	includePredicted, err := boolParam(req, "include_predicted", false)
	if err != nil {
		return rustJobSpec{}, err
	}
	includeNoMs2, err := boolParam(req, "include_no_ms2", false)
	if err != nil {
		return rustJobSpec{}, err
	}
	if !finite(precursorTol) || precursorTol <= 0 ||
		!finite(fragmentTol) || fragmentTol <= 0 ||
		!finite(assignmentMzTol) || assignmentMzTol <= 0 ||
		!finite(assignmentRtTol) || assignmentRtTol < 0 ||
		!finite(minCosine) || minCosine < 0 || minCosine > 1 ||
		!finite(minMatched) || minMatched < 0 || minMatched > 1 ||
		topCandidates < 1 || topCompounds < 1 || maxScans < 1 || topPeaks < 3 {
		return rustJobSpec{}, fmt.Errorf("invalid library match parameters")
	}

	args := []string{
		"library-match",
		"--consensus", consensus,
		"--spectra", spectra,
		"--out-dir", outDir,
		"--polarity", polarity,
		"--precursor-tol-ppm", strconv.FormatFloat(precursorTol, 'f', -1, 64),
		"--fragment-tol-ppm", strconv.FormatFloat(fragmentTol, 'f', -1, 64),
		"--min-cosine", strconv.FormatFloat(minCosine, 'f', -1, 64),
		"--min-matched-fraction", strconv.FormatFloat(minMatched, 'f', -1, 64),
		"--assignment-mz-tol-ppm", strconv.FormatFloat(assignmentMzTol, 'f', -1, 64),
		"--assignment-rt-tol-seconds", strconv.FormatFloat(assignmentRtTol, 'f', -1, 64),
		"--top-candidates", strconv.Itoa(topCandidates),
		"--top-compounds", strconv.Itoa(topCompounds),
		"--max-scans-per-feature", strconv.Itoa(maxScans),
		"--top-peaks", strconv.Itoa(topPeaks),
	}
	for _, optional := range []struct{ key, flag string }{
		{"compounds", "--compounds"},
		{"assignments_dir", "--assignments-dir"},
		{"work_root", "--work-root"},
		{"rt_model", "--rt-model"},
	} {
		value, err := stringParam(req, optional.key, false, "")
		if err != nil {
			return rustJobSpec{}, err
		}
		if strings.TrimSpace(value) != "" {
			args = append(args, optional.flag, value)
		}
	}
	if includePredicted {
		args = append(args, "--include-predicted")
	}
	if includeNoMs2 {
		args = append(args, "--include-no-ms2")
	}

	cleanOut := filepath.Clean(outDir)
	return rustJobSpec{
		Exec:   ExecSpec{Name: engineBin, Args: args},
		RunDir: cleanOut,
		Artifacts: []string{
			filepath.Join(cleanOut, "library-candidates.csv"),
			filepath.Join(cleanOut, "library-compounds-candidates.csv"),
			filepath.Join(cleanOut, "library-fdr-calibration.csv"),
			filepath.Join(cleanOut, "library-match-summary.json"),
		},
	}, nil
}

// CreateRunLibraryMatch starts a library-match job for one polarity of a
// completed run, filling the run's consensus TSV, assignment directory and
// work root automatically. The caller supplies the canonical library tables
// (`spectra`, optional `compounds`) and optional scoring overrides.
func (m *Manager) CreateRunLibraryMatch(runID string, input map[string]any) (*Job, error) {
	run, ok := m.store.GetRun(runID)
	if !ok {
		return nil, notFoundf("run %q not found", runID)
	}
	if run.Status != StatusSucceeded {
		return nil, conflictf("run %q is %s; library matching requires a succeeded run", runID, run.Status)
	}
	spectra, err := stringParam(input, "spectra", true, "")
	if err != nil {
		return nil, invalidf("%s", err.Error())
	}
	polarity, err := stringParam(input, "polarity", false, "")
	if err != nil {
		return nil, invalidf("%s", err.Error())
	}
	polarity = strings.ToLower(strings.TrimSpace(polarity))
	if polarity == "" {
		if run.Config.Polarity == "both" {
			return nil, invalidf("polarity is required for a both-polarity run (neg or pos)")
		}
		polarity = run.Config.Polarity
	}
	if polarity != "neg" && polarity != "pos" {
		return nil, invalidf("polarity must be neg or pos")
	}
	consensus := filepath.Join(run.RunDir, "consensus", polarity+".tsv")
	if _, err := os.Stat(consensus); err != nil {
		return nil, invalidf("consensus TSV for %s is not available: %s", polarity, consensus)
	}
	assignmentsDir := filepath.Join(run.RunDir, "associate", "assignments")
	if info, err := os.Stat(assignmentsDir); err != nil || !info.IsDir() {
		return nil, invalidf("assignment directory is not available for run %s", runID)
	}
	outDir := filepath.Join(run.RunDir, "library", polarity)
	if entries, err := os.ReadDir(outDir); err == nil && len(entries) > 0 {
		return nil, conflictf("library output directory already exists and is not empty: %s", outDir)
	}
	req := cloneRequest(input)
	req["consensus"] = consensus
	req["spectra"] = spectra
	req["assignments_dir"] = assignmentsDir
	req["work_root"] = run.WorkRoot
	req["out_dir"] = outDir
	req["polarity"] = polarity
	if _, ok := req["compounds"]; ok {
		compounds, err := stringParam(req, "compounds", false, "")
		if err != nil {
			return nil, invalidf("%s", err.Error())
		}
		if strings.TrimSpace(compounds) == "" {
			delete(req, "compounds")
		}
	}
	if _, err := buildLibraryMatchJob(req, m.cfg.EngineBin); err != nil {
		return nil, invalidf("%s", err.Error())
	}
	job := &Job{
		ID:        newID(),
		Kind:      "library_match",
		Status:    StatusQueued,
		CreatedAt: now(),
		Attempt:   1,
		Request:   cloneRequest(req),
		ProjectID: run.ProjectID,
		RunID:     run.ID,
	}
	if err := m.store.Save(job); err != nil {
		return nil, err
	}
	snapshot := cloneJob(job)
	go m.runStandalone(job)
	return snapshot, nil
}
