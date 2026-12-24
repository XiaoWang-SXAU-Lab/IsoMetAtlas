package jobs

import (
	"bufio"
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

type ms2Peak struct {
	MZ        float64 `json:"mz"`
	Intensity float64 `json:"intensity"`
}

type matchedPeak struct {
	ObservedMZ        float64 `json:"observed_mz"`
	ObservedIntensity float64 `json:"observed_intensity"`
	LibraryMZ         float64 `json:"library_mz"`
	LibraryIntensity  float64 `json:"library_intensity"`
	PPM               float64 `json:"ppm"`
}

type mirrorEvidence struct {
	Sample          string        `json:"sample,omitempty"`
	ScanIndex       int           `json:"scan_index"`
	MzML            string        `json:"mzml,omitempty"`
	ObservedPeaks   []ms2Peak     `json:"observed_peaks"`
	LibraryPeaks    []ms2Peak     `json:"library_peaks"`
	MatchedPairs    []matchedPeak `json:"matched_pairs"`
	Cosine          float64       `json:"cosine"`
	MatchedFraction float64       `json:"matched_fraction"`
	MatchedPeaks    int           `json:"matched_peaks"`
}

type observedScanInfo struct {
	Sample         string  `json:"sample"`
	ScanIndex      int     `json:"scan_index"`
	Ms2RTSeconds   float64 `json:"ms2_rt_seconds"`
	FeatureRT      float64 `json:"feature_rt_seconds"`
	FeatureMZ      float64 `json:"feature_mz"`
	MzErrorPPM     float64 `json:"mz_error_ppm"`
	RTErrorSeconds float64 `json:"rt_error_seconds"`
	MzML           string  `json:"mzml,omitempty"`
	Usable         bool    `json:"usable"`
	Note           string  `json:"note,omitempty"`
	Cosine         float64 `json:"cosine,omitempty"`
	MatchedPeaks   int     `json:"matched_peaks,omitempty"`
	Selected       bool    `json:"selected,omitempty"`
}

func runStepPolarity(run *Run, requested string) (string, error) {
	pol := strings.ToLower(strings.TrimSpace(requested))
	if pol == "" {
		config := strings.ToLower(strings.TrimSpace(run.Config.Polarity))
		if config == "neg" || config == "pos" {
			pol = config
		} else if pols := runPolarities(run); len(pols) > 0 {
			pol = pols[0]
		} else {
			pol = "neg"
		}
	}
	if pol != "neg" && pol != "pos" {
		return "", invalidf("polarity must be neg or pos")
	}
	return pol, nil
}

func jobFloatValue(job *Job, key string, def float64) float64 {
	if job == nil {
		return def
	}
	value, err := floatParam(job.Request, key, def)
	if err != nil || math.IsNaN(value) || math.IsInf(value, 0) {
		return def
	}
	return value
}

func jobIntValue(job *Job, key string, def int) int {
	if job == nil {
		return def
	}
	value, err := intParam(job.Request, key, def)
	if err != nil || value <= 0 {
		return def
	}
	return value
}

func jobStringValue(job *Job, key string, def string) string {
	if job == nil {
		return def
	}
	value, err := stringParam(job.Request, key, false, def)
	if err != nil {
		return def
	}
	if strings.TrimSpace(value) == "" {
		return def
	}
	return value
}

func readJSONSummary(path string) (map[string]any, error) {
	summary, ok, err := readJSONObject(path)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, nil
	}
	return summary, nil
}

func parseOptionalFloat(value string) (float64, bool) {
	parsed, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
	if err != nil || math.IsNaN(parsed) || math.IsInf(parsed, 0) {
		return 0, false
	}
	return parsed, true
}

// RunAnnotation aggregates a live run's latest succeeded library-match job
// into chart-ready summaries: FDR calibration curve, score histogram, status
// counts and top spectrum candidates. Candidate pages continue to use
// ListLibraryCandidates so curation stays in one store.
func (m *Manager) RunAnnotation(runID, polarity string) (map[string]any, error) {
	run, ok := m.store.GetRun(runID)
	if !ok {
		return nil, notFoundf("run %q not found", runID)
	}
	pol, err := runStepPolarity(run, polarity)
	if err != nil {
		return nil, err
	}
	out := map[string]any{"run_id": runID, "polarity": pol, "available": false}
	job, found := m.latestLibraryJob(runID, pol)
	if !found {
		out["reason"] = "No succeeded library_match job exists for this run and polarity yet. Start one from the library curation section."
		return out, nil
	}
	outDir, _ := stringParam(job.Request, "out_dir", false, "")
	out["job_id"] = job.ID
	out["out_dir"] = outDir
	warnings := make([]string, 0)
	summary, err := readJSONSummary(filepath.Join(outDir, "library-match-summary.json"))
	if err != nil {
		warnings = append(warnings, fmt.Sprintf("library-match-summary.json: %v", err))
	}
	if summary != nil {
		out["summary"] = summary
	}
	calibration := make([]map[string]any, 0)
	if _, rows, err := readCSVMap(filepath.Join(outDir, "library-fdr-calibration.csv")); err == nil {
		for _, row := range rows {
			threshold, ok1 := parseOptionalFloat(row["score_threshold"])
			targets, ok2 := parseOptionalFloat(row["targets"])
			decoys, ok3 := parseOptionalFloat(row["decoys"])
			fdr, ok4 := parseOptionalFloat(row["estimated_fdr"])
			qval, ok5 := parseOptionalFloat(row["qvalue_running_min"])
			if !ok1 || !ok2 || !ok3 || !ok4 || !ok5 {
				continue
			}
			calibration = append(calibration, map[string]any{
				"score_threshold":    threshold,
				"targets":            int(targets),
				"decoys":             int(decoys),
				"total_features":     int(targets + decoys),
				"estimated_fdr":      fdr,
				"qvalue_running_min": qval,
			})
		}
	} else if summary != nil && strings.Contains(err.Error(), "no such file") {
		// Older library jobs predate the calibration artifact.
		warnings = append(warnings, "library-fdr-calibration.csv is not available for this job (re-run library match for TDC calibration).")
	} else if summary != nil {
		warnings = append(warnings, fmt.Sprintf("library-fdr-calibration.csv: %v", err))
	}
	out["calibration"] = calibration

	type scoredRow struct {
		FeatureIndex      string  `json:"feature_index"`
		CompoundName      string  `json:"compound_name"`
		LibrarySpectrumID string  `json:"library_spectrum_id"`
		QuerySample       string  `json:"query_sample"`
		QueryMZ           float64 `json:"query_mz"`
		Cosine            float64 `json:"cosine"`
		MatchedFraction   float64 `json:"matched_fraction"`
		MatchedPeaks      int     `json:"matched_peaks"`
		Status            string  `json:"status"`
		TDCOutcome        string  `json:"tdc_outcome"`
		FDRQValue         float64 `json:"fdr_qvalue,omitempty"`
		HasFDRQValue      bool    `json:"has_fdr_qvalue"`
		RTStatus          string  `json:"rt_status"`
		Adduct            string  `json:"adduct"`
	}
	scoreRows := make([]scoredRow, 0)
	bins := make([]int, 10)
	if _, rows, err := readCSVMap(filepath.Join(outDir, "library-candidates.csv")); err == nil {
		for _, row := range rows {
			cosine, ok := parseOptionalFloat(row["cosine"])
			if !ok {
				continue
			}
			bin := int(cosine * 10)
			if bin < 0 {
				bin = 0
			}
			if bin > 9 {
				bin = 9
			}
			bins[bin]++
			matchedFraction, _ := parseOptionalFloat(row["matched_fraction"])
			matchedPeaks, _ := strconv.Atoi(strings.TrimSpace(row["matched_peaks"]))
			mz, _ := parseOptionalFloat(row["query_mz"])
			qval, hasQ := parseOptionalFloat(row["fdr_qvalue"])
			scoreRows = append(scoreRows, scoredRow{
				FeatureIndex:      row["feature_index"],
				CompoundName:      row["compound_name"],
				LibrarySpectrumID: row["library_spectrum_id"],
				QuerySample:       row["query_sample"],
				QueryMZ:           mz,
				Cosine:            cosine,
				MatchedFraction:   matchedFraction,
				MatchedPeaks:      matchedPeaks,
				Status:            row["status"],
				TDCOutcome:        row["tdc_outcome"],
				FDRQValue:         qval,
				HasFDRQValue:      hasQ,
				RTStatus:          row["rt_status"],
				Adduct:            row["library_adduct"],
			})
		}
	} else {
		warnings = append(warnings, fmt.Sprintf("library-candidates.csv: %v", err))
	}
	sort.SliceStable(scoreRows, func(i, j int) bool {
		if scoreRows[i].Cosine != scoreRows[j].Cosine {
			return scoreRows[i].Cosine > scoreRows[j].Cosine
		}
		return scoreRows[i].FeatureIndex < scoreRows[j].FeatureIndex
	})
	top := scoreRows
	if len(top) > 10 {
		top = top[:10]
	}
	out["top_candidates"] = top
	out["score_histogram"] = map[string]any{
		"labels": []string{"0.0–0.1", "0.1–0.2", "0.2–0.3", "0.3–0.4", "0.4–0.5", "0.5–0.6", "0.6–0.7", "0.7–0.8", "0.8–0.9", "0.9–1.0"},
		"counts": bins,
	}
	compoundCount := 0
	if _, rows, err := readCSVMap(filepath.Join(outDir, "library-compounds-candidates.csv")); err == nil {
		compoundCount = len(rows)
	}
	out["candidate_totals"] = map[string]int{
		"spectrum": len(scoreRows),
		"compound": compoundCount,
	}
	out["available"] = true
	if len(warnings) > 0 {
		out["warnings"] = warnings
	}
	return out, nil
}

func parsePeakPairs(text string) []ms2Peak {
	peaks := make([]ms2Peak, 0)
	for _, field := range strings.Fields(text) {
		parts := strings.SplitN(field, ":", 2)
		if len(parts) != 2 {
			continue
		}
		mz, err1 := strconv.ParseFloat(parts[0], 64)
		intensity, err2 := strconv.ParseFloat(parts[1], 64)
		if err1 != nil || err2 != nil || mz <= 0 || intensity <= 0 || math.IsNaN(mz) || math.IsNaN(intensity) {
			continue
		}
		peaks = append(peaks, ms2Peak{MZ: mz, Intensity: intensity})
	}
	sort.Slice(peaks, func(i, j int) bool { return peaks[i].MZ < peaks[j].MZ })
	return peaks
}

func librarySpectrumRecord(path, spectrumID string) (map[string]any, []ms2Peak, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()
	reader := csv.NewReader(f)
	reader.Comma = '\t'
	reader.FieldsPerRecord = -1
	reader.LazyQuotes = true
	header, err := reader.Read()
	if err != nil {
		return nil, nil, err
	}
	if len(header) > 0 {
		header[0] = strings.TrimPrefix(header[0], "\ufeff")
	}
	col := func(name string) int {
		for i, value := range header {
			if value == name {
				return i
			}
		}
		return -1
	}
	idCol := col("spectrum_id")
	peaksCol := col("peaks")
	if idCol < 0 || peaksCol < 0 {
		return nil, nil, fmt.Errorf("library spectra is missing spectrum_id or peaks columns")
	}
	for {
		record, err := reader.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, nil, err
		}
		if idCol >= len(record) || strings.TrimSpace(record[idCol]) != spectrumID {
			continue
		}
		get := func(name string) string {
			index := col(name)
			if index < 0 || index >= len(record) {
				return ""
			}
			return strings.TrimSpace(record[index])
		}
		peaks := parsePeakPairs(record[peaksCol])
		info := map[string]any{
			"spectrum_id":           get("spectrum_id"),
			"source":                get("source"),
			"source_record_id":      get("source_record_id"),
			"compound_id":           get("compound_id"),
			"compound_name":         get("compound_name"),
			"formula":               get("formula"),
			"exact_mass":            get("exact_mass"),
			"inchikey":              get("inchikey"),
			"adduct":                get("adduct"),
			"polarity":              get("polarity"),
			"precursor_mz":          get("precursor_mz"),
			"precursor_mz_type":     get("precursor_mz_type"),
			"collision_energy":      get("collision_energy"),
			"collision_energy_unit": get("collision_energy_unit"),
			"instrument":            get("instrument"),
			"spectrum_type":         get("spectrum_type"),
			"license":               get("license"),
			"flags":                 get("flags"),
			"num_peaks":             len(peaks),
		}
		return info, peaks, nil
	}
	return nil, nil, notFoundf("library spectrum %q not found in %s", spectrumID, path)
}

func matchCosinePeaks(observed, library []ms2Peak, tolPPM float64) (float64, float64, int, []matchedPeak) {
	if len(observed) < 3 || len(library) < 3 {
		return 0, 0, 0, nil
	}
	lib := append([]ms2Peak(nil), library...)
	sort.Slice(lib, func(i, j int) bool { return lib[i].MZ < lib[j].MZ })
	obs := append([]ms2Peak(nil), observed...)
	sort.Slice(obs, func(i, j int) bool { return obs[i].MZ < obs[j].MZ })
	obsNorm := 0.0
	for _, peak := range obs {
		obsNorm += peak.Intensity
	}
	libNorm := 0.0
	for _, peak := range lib {
		libNorm += peak.Intensity
	}
	if obsNorm <= 0 || libNorm <= 0 {
		return 0, 0, 0, nil
	}
	used := make([]bool, len(lib))
	dot := 0.0
	matched := 0
	pairs := make([]matchedPeak, 0)
	for _, peak := range obs {
		tol := peak.MZ * tolPPM * 1e-6
		lo := sort.Search(len(lib), func(i int) bool { return lib[i].MZ >= peak.MZ-tol })
		best := -1
		bestIntensity := 0.0
		for index := lo; index < len(lib) && lib[index].MZ <= peak.MZ+tol; index++ {
			if used[index] {
				continue
			}
			if lib[index].Intensity > bestIntensity {
				bestIntensity = lib[index].Intensity
				best = index
			}
		}
		if best < 0 {
			continue
		}
		used[best] = true
		matched++
		dot += math.Sqrt(peak.Intensity) * math.Sqrt(lib[best].Intensity)
		ppm := 0.0
		if peak.MZ > 0 {
			ppm = math.Abs(lib[best].MZ-peak.MZ) / peak.MZ * 1e6
		}
		pairs = append(pairs, matchedPeak{
			ObservedMZ: peak.MZ, ObservedIntensity: peak.Intensity,
			LibraryMZ: lib[best].MZ, LibraryIntensity: lib[best].Intensity,
			PPM: ppm,
		})
	}
	cosine := dot / (math.Sqrt(obsNorm) * math.Sqrt(libNorm))
	fraction := float64(matched) / float64(min(len(obs), len(lib)))
	return cosine, fraction, matched, pairs
}

func readConsensusMap(tsvPath string) map[string]string {
	out := map[string]string{}
	f, err := os.Open(tsvPath)
	if err != nil {
		return out
	}
	defer f.Close()
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "MAP\t") && !strings.HasPrefix(line, "#MAP\t") {
			continue
		}
		fields := strings.Split(line, "\t")
		if len(fields) < 3 {
			continue
		}
		rawPath := strings.TrimSpace(fields[2])
		if rawPath == "" {
			continue
		}
		base := filepath.Base(rawPath)
		stem := strings.TrimSuffix(base, filepath.Ext(base))
		out[strings.ToLower(stem)] = rawPath
	}
	return out
}

func resolveMzMLPath(workRoot, rawPath string) string {
	if rawPath == "" {
		return ""
	}
	normalized := strings.ReplaceAll(rawPath, "\\", "/")
	if filepath.IsAbs(normalized) {
		if info, err := os.Stat(normalized); err == nil && !info.IsDir() {
			return normalized
		}
	}
	if workRoot == "" {
		return ""
	}
	relative := normalized
	relative = strings.TrimPrefix(relative, "/work/")
	relative = strings.TrimPrefix(relative, "work/")
	for _, candidate := range []string{
		filepath.Join(workRoot, filepath.FromSlash(relative)),
		filepath.Join(workRoot, "mzml", filepath.FromSlash(relative)),
		filepath.Join(workRoot, filepath.Base(relative)),
	} {
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate
		}
	}
	return ""
}

func assignmentScanCandidates(assignmentsDir, polarity, sample string, queryMZ, queryRT, mzTolPPM, rtTolSeconds float64, maxScans int) []observedScanInfo {
	if sample == "" || sample == "." || sample == ".." || strings.ContainsAny(sample, `/\`) {
		return nil
	}
	path := filepath.Join(assignmentsDir, polarity, sample+".assignments.csv")
	_, rows, err := readCSVMap(path)
	if err != nil {
		return nil
	}
	mzTol := queryMZ * mzTolPPM * 1e-6
	type scanCandidate struct {
		info   observedScanInfo
		rtDiff float64
	}
	candidates := make([]scanCandidate, 0)
	for _, row := range rows {
		best := strings.ToLower(strings.TrimSpace(row["best_owner"]))
		if best != "1" && best != "true" && best != "yes" {
			continue
		}
		featureMZ, ok1 := parseOptionalFloat(row["feature_mz"])
		featureRT, ok2 := parseOptionalFloat(row["feature_rt_seconds"])
		if !ok1 || !ok2 {
			continue
		}
		if math.Abs(featureMZ-queryMZ) > mzTol {
			continue
		}
		rtDiff := math.Abs(featureRT - queryRT)
		if rtDiff > rtTolSeconds {
			continue
		}
		scan, err := strconv.Atoi(strings.TrimSpace(row["ms2_scan_index"]))
		if err != nil || scan < 0 {
			continue
		}
		ms2RT, _ := parseOptionalFloat(row["ms2_rt_seconds"])
		mzErr, _ := parseOptionalFloat(row["mz_error_ppm"])
		rtErr, _ := parseOptionalFloat(row["rt_error_seconds"])
		candidates = append(candidates, scanCandidate{
			rtDiff: rtDiff,
			info: observedScanInfo{
				Sample: sample, ScanIndex: scan, Ms2RTSeconds: ms2RT, FeatureRT: featureRT,
				FeatureMZ: featureMZ, MzErrorPPM: mzErr, RTErrorSeconds: rtErr,
			},
		})
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].rtDiff != candidates[j].rtDiff {
			return candidates[i].rtDiff < candidates[j].rtDiff
		}
		return candidates[i].info.ScanIndex < candidates[j].info.ScanIndex
	})
	seen := map[int]bool{}
	out := make([]observedScanInfo, 0, maxScans)
	for _, candidate := range candidates {
		if seen[candidate.info.ScanIndex] {
			continue
		}
		seen[candidate.info.ScanIndex] = true
		out = append(out, candidate.info)
		if len(out) >= maxScans {
			break
		}
	}
	return out
}

func (m *Manager) extractMS2Spectrum(mzml string, scan, top int) ([]ms2Peak, error) {
	if strings.TrimSpace(m.cfg.EngineBin) == "" {
		return nil, fmt.Errorf("engine binary is not configured")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, m.cfg.EngineBin, "ms2-spectrum", "--mzml", mzml, "--scan", strconv.Itoa(scan), "--top", strconv.Itoa(top))
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	output, err := cmd.Output()
	if err != nil {
		message := strings.TrimSpace(stderr.String())
		if message == "" {
			message = err.Error()
		}
		return nil, fmt.Errorf("ms2-spectrum scan %d: %s", scan, message)
	}
	peaks := make([]ms2Peak, 0)
	for _, line := range strings.Split(string(output), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		mz, err1 := strconv.ParseFloat(fields[0], 64)
		intensity, err2 := strconv.ParseFloat(fields[1], 64)
		if err1 != nil || err2 != nil || mz <= 0 || intensity <= 0 {
			continue
		}
		peaks = append(peaks, ms2Peak{MZ: mz, Intensity: intensity})
	}
	if len(peaks) < 3 {
		return nil, fmt.Errorf("ms2-spectrum scan %d returned fewer than 3 usable peaks", scan)
	}
	return peaks, nil
}

// RunAnnotationCandidate returns full evidence for one candidate row:
// original candidate fields, stored review, library spectrum record/peaks and
// (for spectrum candidates) the best observed MS2 scan mirror against the
// library spectrum. Extraction failures become warnings; they never become
// fabricated spectra.
func (m *Manager) RunAnnotationCandidate(runID, polarity, requestType, featureIndexText, spectrumID, compoundID, adduct string) (map[string]any, error) {
	run, ok := m.store.GetRun(runID)
	if !ok {
		return nil, notFoundf("run %q not found", runID)
	}
	pol, err := runStepPolarity(run, polarity)
	if err != nil {
		return nil, err
	}
	ctype := strings.ToLower(strings.TrimSpace(requestType))
	if ctype == "" {
		ctype = "spectrum"
	}
	if ctype != "spectrum" && ctype != "compound" {
		return nil, invalidf("type must be spectrum or compound")
	}
	featureIndex, err := strconv.Atoi(strings.TrimSpace(featureIndexText))
	if err != nil || featureIndex < 0 {
		return nil, invalidf("feature_index must be a non-negative integer")
	}
	spectrumID = strings.TrimSpace(spectrumID)
	compoundID = strings.TrimSpace(compoundID)
	adduct = strings.TrimSpace(adduct)
	if ctype == "spectrum" && spectrumID == "" {
		return nil, invalidf("library_spectrum_id is required for a spectrum candidate")
	}
	if ctype == "compound" && (compoundID == "" || adduct == "") {
		return nil, invalidf("compound_id and adduct are required for a compound candidate")
	}
	key := candidateKey(ctype, featureIndex, spectrumID, compoundID, adduct)
	job, found := m.latestLibraryJob(runID, pol)
	if !found {
		return nil, notFoundf("no succeeded library_match job for run %s polarity %s", runID, pol)
	}
	outDir, _ := stringParam(job.Request, "out_dir", false, "")
	fileName := "library-candidates.csv"
	expectedType := "spectrum"
	if ctype == "compound" {
		fileName = "library-compounds-candidates.csv"
		expectedType = "compound"
	}
	_, rows, err := readCSVMap(filepath.Join(outDir, fileName))
	if err != nil {
		return nil, fmt.Errorf("read library candidates: %w", err)
	}
	var candidate map[string]string
	for _, row := range rows {
		if candidateKeyFromRow(row, expectedType) == key {
			candidate = row
			break
		}
	}
	if candidate == nil {
		return nil, notFoundf("candidate %q not found in latest library_match job %s", key, job.ID)
	}
	var review *LibraryReview
	for _, item := range m.store.ListLibraryReviews(runID, pol) {
		if item.CandidateKey == key && item.CandidateType == ctype {
			review = item
			break
		}
	}
	out := map[string]any{
		"run_id": runID, "polarity": pol, "job_id": job.ID,
		"candidate_type": ctype, "candidate_key": key,
		"candidate": candidate, "review": review,
		"library_spectrum": nil, "mirror": nil, "observed_scans": []observedScanInfo{},
	}
	warnings := make([]string, 0)
	if review == nil {
		out["review"] = nil
	}
	if ctype == "compound" {
		if len(warnings) > 0 {
			out["warnings"] = warnings
		}
		return out, nil
	}

	spectraPath := jobStringValue(job, "spectra", "")
	libInfo, libPeaks, libErr := librarySpectrumRecord(spectraPath, spectrumID)
	if libErr != nil {
		warnings = append(warnings, fmt.Sprintf("library spectrum: %v", libErr))
	} else {
		out["library_spectrum"] = map[string]any{
			"record": libInfo,
			"peaks":  libPeaks,
		}
	}

	queryMZ, _ := parseOptionalFloat(candidate["query_mz"])
	queryRT, _ := parseOptionalFloat(candidate["query_rt_seconds"])
	sample := strings.TrimSpace(candidate["query_sample"])
	assignmentsDir := jobStringValue(job, "assignments_dir", "")
	workRoot := jobStringValue(job, "work_root", "")
	assignmentMzTol := jobFloatValue(job, "assignment_mz_tol_ppm", 10.0)
	assignmentRTTol := jobFloatValue(job, "assignment_rt_tol_seconds", 5.0)
	maxScans := jobIntValue(job, "max_scans_per_feature", 2)
	topPeaks := jobIntValue(job, "top_peaks", 100)
	fragmentTol := jobFloatValue(job, "fragment_tol_ppm", 20.0)
	scans := assignmentScanCandidates(assignmentsDir, pol, sample, queryMZ, queryRT, assignmentMzTol, assignmentRTTol, maxScans)
	if len(scans) == 0 {
		warnings = append(warnings, fmt.Sprintf("no best-owner assignments found for sample %s at feature m/z %.4f / RT %.1f s", sample, queryMZ, queryRT))
	}
	consensusPath := jobStringValue(job, "consensus", filepath.Join(run.RunDir, "consensus", pol+".tsv"))
	mapPaths := readConsensusMap(consensusPath)
	rawMzML, hasMap := mapPaths[strings.ToLower(sample)]
	if !hasMap {
		for key, value := range mapPaths {
			if strings.EqualFold(key, sample) {
				rawMzML = value
				hasMap = true
				break
			}
		}
	}
	mzmlPath := resolveMzMLPath(workRoot, rawMzML)
	if len(scans) > 0 && mzmlPath == "" {
		warnings = append(warnings, fmt.Sprintf("mzML for sample %s was not found under work root", sample))
	}

	var bestMirror *mirrorEvidence
	bestScanIndex := -1
	for i := range scans {
		scans[i].MzML = mzmlPath
		if mzmlPath == "" || len(libPeaks) == 0 {
			scans[i].Note = "skipped: mzML or library peaks unavailable"
			continue
		}
		peaks, extractErr := m.extractMS2Spectrum(mzmlPath, scans[i].ScanIndex, topPeaks)
		if extractErr != nil {
			scans[i].Note = extractErr.Error()
			warnings = append(warnings, fmt.Sprintf("scan %d: %v", scans[i].ScanIndex, extractErr))
			continue
		}
		cosine, fraction, matched, pairs := matchCosinePeaks(peaks, libPeaks, fragmentTol)
		scans[i].Usable = true
		scans[i].Cosine = cosine
		scans[i].MatchedPeaks = matched
		if bestMirror == nil || cosine > bestMirror.Cosine {
			bestMirror = &mirrorEvidence{
				Sample: sample, ScanIndex: scans[i].ScanIndex, MzML: mzmlPath,
				ObservedPeaks: peaks, LibraryPeaks: libPeaks, MatchedPairs: pairs,
				Cosine: cosine, MatchedFraction: fraction, MatchedPeaks: matched,
			}
			bestScanIndex = i
		}
	}
	if bestScanIndex >= 0 {
		scans[bestScanIndex].Selected = true
	}
	if bestMirror != nil {
		out["mirror"] = bestMirror
	}
	out["observed_scans"] = scans
	if len(warnings) > 0 {
		out["warnings"] = warnings
	}
	return out, nil
}
