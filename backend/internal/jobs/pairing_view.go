package jobs

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// PairingFilter controls the pairing/mirror evidence table.
type PairingFilter struct {
	Polarity      string
	Q             string
	EvidenceClass string
	PairStatus    string
	MirrorStatus  string
	Offset        int
	Limit         int
}

type pairingRow struct {
	LightFeatureIndex        int     `json:"light_feature_index"`
	HeavyFeatureIndex        int     `json:"heavy_feature_index"`
	N13C                     int     `json:"n_13c"`
	ChargeUsed               int     `json:"charge_used,omitempty"`
	EvidenceClass            string  `json:"evidence_class"`
	PairStatus               string  `json:"pair_status"`
	Flags                    string  `json:"flags,omitempty"`
	LightMZ                  float64 `json:"light_mz"`
	HeavyMZ                  float64 `json:"heavy_mz"`
	LightRTSeconds           float64 `json:"light_rt_seconds"`
	HeavyRTSeconds           float64 `json:"heavy_rt_seconds"`
	MassErrorPPM             float64 `json:"mass_error_ppm,omitempty"`
	RTErrorSeconds           float64 `json:"rt_error_seconds,omitempty"`
	Score                    float64 `json:"score,omitempty"`
	MirrorStatus             string  `json:"mirror_status,omitempty"`
	MirrorCosine             float64 `json:"mirror_cosine,omitempty"`
	MirrorUnshiftedCosine    float64 `json:"mirror_unshifted_cosine,omitempty"`
	MirrorMatchedFraction    float64 `json:"mirror_matched_fraction,omitempty"`
	MirrorShiftCharge        int     `json:"mirror_shift_charge,omitempty"`
	MirrorShiftMode          string  `json:"mirror_shift_mode,omitempty"`
	MirrorLabeledFragments   int     `json:"mirror_labeled_fragments,omitempty"`
	MirrorSupportSamplePairs int     `json:"mirror_support_sample_pairs,omitempty"`
	MirrorSamplePairs        int     `json:"mirror_sample_pairs,omitempty"`
	MirrorLightSample        string  `json:"mirror_light_sample,omitempty"`
	MirrorHeavySample        string  `json:"mirror_heavy_sample,omitempty"`
	MirrorLightScan          string  `json:"mirror_light_scan,omitempty"`
	MirrorHeavyScan          string  `json:"mirror_heavy_scan,omitempty"`
	searchText               string
}

// RunPairing returns the pair/mirror evidence table for one run polarity with
// filters and pagination. Missing pair artifacts return available:false.
func (m *Manager) RunPairing(runID string, filter PairingFilter) (map[string]any, error) {
	run, ok := m.store.GetRun(runID)
	if !ok {
		return nil, notFoundf("run %q not found", runID)
	}
	pol, err := runStepPolarity(run, filter.Polarity)
	if err != nil {
		return nil, err
	}
	if filter.Offset < 0 {
		filter.Offset = 0
	}
	if filter.Limit <= 0 {
		filter.Limit = 50
	}
	if filter.Limit > 200 {
		filter.Limit = 200
	}
	baseDir := filepath.Join(run.RunDir, "isotope", pol)
	out := map[string]any{"run_id": runID, "polarity": pol, "available": false}
	pairsPath := filepath.Join(baseDir, "light-heavy-pairs.csv")
	if _, err := os.Stat(pairsPath); err != nil {
		out["reason"] = "Isotope pairing artifacts are not available for this run and polarity yet."
		return out, nil
	}
	_, pairRows, err := readCSVMap(pairsPath)
	if err != nil {
		return nil, fmt.Errorf("read isotope pairs: %w", err)
	}
	mirrorPath := filepath.Join(run.RunDir, "mirror", pol, "light-heavy-pairs-with-ms2.csv")
	mirrorByKey := map[string]map[string]string{}
	mirrorAvailable := false
	warnings := make([]string, 0)
	if _, statErr := os.Stat(mirrorPath); statErr == nil {
		_, mirrorRows, err := readCSVMap(mirrorPath)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("MS2 mirror table: %v", err))
		} else {
			mirrorAvailable = true
			for _, row := range mirrorRows {
				key := strings.TrimSpace(row["light_feature_index"]) + "|" + strings.TrimSpace(row["heavy_feature_index"])
				mirrorByKey[key] = row
			}
		}
	} else {
		warnings = append(warnings, "MS2 mirror artifacts are not available for this polarity yet; mirror fields are empty.")
	}
	if summary, summaryErr := readJSONSummary(filepath.Join(baseDir, "isotope-summary.json")); summaryErr == nil && summary != nil {
		out["isotope_summary"] = summary
	}
	if mirrorAvailable {
		if summary, summaryErr := readJSONSummary(filepath.Join(run.RunDir, "mirror", pol, "ms2-mirror-summary.json")); summaryErr == nil && summary != nil {
			out["mirror_summary"] = summary
		}
	}
	evidenceCounts := map[string]int{}
	statusCounts := map[string]int{}
	mirrorCounts := map[string]int{}
	rows := make([]pairingRow, 0, len(pairRows))
	for _, raw := range pairRows {
		lightIndex, ok1 := intFromIndex(raw["light_feature_index"])
		heavyIndex, ok2 := intFromIndex(raw["heavy_feature_index"])
		if !ok1 || !ok2 {
			continue
		}
		row := pairingRow{
			LightFeatureIndex: lightIndex, HeavyFeatureIndex: heavyIndex,
			N13C: intValue(raw["n_13c"]), ChargeUsed: intValue(raw["charge_used"]),
			EvidenceClass: strings.ToLower(strings.TrimSpace(raw["evidence_class"])),
			PairStatus:    strings.ToLower(strings.TrimSpace(raw["status"])),
			Flags:         strings.TrimSpace(raw["flags"]),
		}
		row.LightMZ, _ = parseOptionalFloat(raw["light_mz"])
		row.HeavyMZ, _ = parseOptionalFloat(raw["heavy_mz"])
		row.LightRTSeconds, _ = parseOptionalFloat(raw["light_rt_seconds"])
		row.HeavyRTSeconds, _ = parseOptionalFloat(raw["heavy_rt_seconds"])
		row.MassErrorPPM, _ = parseOptionalFloat(raw["mass_error_ppm"])
		row.RTErrorSeconds, _ = parseOptionalFloat(raw["rt_error_seconds"])
		row.Score, _ = parseOptionalFloat(raw["score"])
		key := fmt.Sprintf("%d|%d", lightIndex, heavyIndex)
		if mirror, found := mirrorByKey[key]; found {
			row.MirrorStatus = strings.ToLower(strings.TrimSpace(mirror["ms2_status"]))
			row.MirrorCosine, _ = parseOptionalFloat(mirror["ms2_best_cosine"])
			row.MirrorUnshiftedCosine, _ = parseOptionalFloat(mirror["ms2_best_unshifted_cosine"])
			row.MirrorMatchedFraction, _ = parseOptionalFloat(mirror["ms2_best_matched_fraction"])
			row.MirrorShiftCharge = intValue(mirror["ms2_best_shift_charge"])
			row.MirrorShiftMode = strings.TrimSpace(mirror["ms2_best_shift_mode"])
			row.MirrorLabeledFragments = intValue(mirror["ms2_best_labeled_fragments"])
			row.MirrorSupportSamplePairs = intValue(mirror["ms2_support_sample_pairs"])
			row.MirrorSamplePairs = intValue(mirror["ms2_sample_pairs"])
			row.MirrorLightSample = strings.TrimSpace(mirror["ms2_light_sample"])
			row.MirrorHeavySample = strings.TrimSpace(mirror["ms2_heavy_sample"])
			row.MirrorLightScan = strings.TrimSpace(mirror["ms2_light_scan"])
			row.MirrorHeavyScan = strings.TrimSpace(mirror["ms2_heavy_scan"])
		}
		row.searchText = strings.ToLower(strings.Join([]string{
			fmt.Sprint(lightIndex), fmt.Sprint(heavyIndex), raw["light_mz"], raw["heavy_mz"],
			raw["light_rt_seconds"], raw["heavy_rt_seconds"], row.EvidenceClass, row.PairStatus,
			row.Flags, row.MirrorStatus, row.MirrorShiftMode, row.MirrorLightSample, row.MirrorHeavySample,
		}, " "))
		if row.EvidenceClass != "" {
			evidenceCounts[row.EvidenceClass]++
		}
		if row.PairStatus != "" {
			statusCounts[row.PairStatus]++
		}
		if row.MirrorStatus != "" {
			mirrorCounts[row.MirrorStatus]++
		}
		rows = append(rows, row)
	}
	query := strings.ToLower(strings.TrimSpace(filter.Q))
	evidence := strings.ToLower(strings.TrimSpace(filter.EvidenceClass))
	pairStatus := strings.ToLower(strings.TrimSpace(filter.PairStatus))
	mirrorStatus := strings.ToLower(strings.TrimSpace(filter.MirrorStatus))
	if mirrorStatus == "any" || mirrorStatus == "all" {
		mirrorStatus = ""
	}
	matches := make([]pairingRow, 0, len(rows))
	for _, row := range rows {
		if evidence != "" && evidence != "all" && row.EvidenceClass != evidence {
			continue
		}
		if pairStatus != "" && pairStatus != "all" && row.PairStatus != pairStatus {
			continue
		}
		if mirrorStatus != "" && row.MirrorStatus != mirrorStatus {
			continue
		}
		if query != "" && !strings.Contains(row.searchText, query) {
			continue
		}
		matches = append(matches, row)
	}
	// Supported mirror rows first, then clean pairs, then feature index.
	sort.SliceStable(matches, func(i, j int) bool {
		left, right := matches[i], matches[j]
		lr, lok := mirrorStatusOrder[left.MirrorStatus]
		if !lok {
			lr = 99
		}
		rr, rok := mirrorStatusOrder[right.MirrorStatus]
		if !rok {
			rr = 99
		}
		if lr != rr {
			return lr < rr
		}
		leftClean := left.EvidenceClass == "clean"
		rightClean := right.EvidenceClass == "clean"
		if leftClean != rightClean {
			return leftClean
		}
		if left.LightFeatureIndex != right.LightFeatureIndex {
			return left.LightFeatureIndex < right.LightFeatureIndex
		}
		return left.HeavyFeatureIndex < right.HeavyFeatureIndex
	})
	total := len(matches)
	page := make([]pairingRow, 0)
	if filter.Offset < total {
		end := filter.Offset + filter.Limit
		if end > total {
			end = total
		}
		for _, row := range matches[filter.Offset:end] {
			rowCopy := row
			rowCopy.searchText = ""
			page = append(page, rowCopy)
		}
	}
	out["available"] = true
	out["mirror_available"] = mirrorAvailable
	out["counts"] = map[string]any{
		"pairs_total": len(rows), "evidence_class": evidenceCounts,
		"pair_status": statusCounts, "mirror_status": mirrorCounts,
	}
	if len(warnings) > 0 {
		out["warnings"] = warnings
	}
	out["table"] = map[string]any{
		"total": total, "all_total": len(rows), "offset": filter.Offset, "limit": filter.Limit,
		"q": query, "evidence_class": evidence, "pair_status": pairStatus, "mirror_status": mirrorStatus,
		"rows": page,
	}
	return out, nil
}
