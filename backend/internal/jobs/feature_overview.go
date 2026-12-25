package jobs

import (
	"bufio"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// RunFeatureOverview returns chart-ready descriptive aggregates from the
// active consensus table for one run polarity: RT × m/z feature landscape,
// per-sample detection/intensity summary and detection completeness by the
// number of samples with non-zero intensity. It never modifies features.
func (m *Manager) RunFeatureOverview(runID, requestedPolarity string) (map[string]any, error) {
	run, ok := m.store.GetRun(runID)
	if !ok {
		return nil, notFoundf("run %q not found", runID)
	}
	pol, err := resolveRunPolarity(run, requestedPolarity, false)
	if err != nil {
		return nil, err
	}
	out := map[string]any{
		"run_id":    runID,
		"polarity":  pol,
		"available": false,
	}
	consensus := activeConsensusPath(run, pol)
	original := consensus == filepathCleanJoin(run.RunDir, "consensus", pol+".tsv")
	if consensus == "" {
		out["reason"] = "No consensus TSV exists for this run and polarity yet. Run Feature Detection & Consensus (Step 2) first."
		return out, nil
	}
	if _, err := os.Stat(consensus); err != nil {
		out["reason"] = "No consensus TSV exists for this run and polarity yet. Run Feature Detection & Consensus (Step 2) first."
		return out, nil
	}
	manifest, _ := readPipelineManifest(run.ManifestPath)
	type sampleInfo struct {
		SampleID     string
		Role         string
		Group        string
		Polarity     string
		NormalizedID string
	}
	samplesByStem := map[string]sampleInfo{}
	samplesByID := map[string]sampleInfo{}
	for _, sample := range manifest.Samples {
		info := sampleInfo{SampleID: sample.SampleID, Role: sample.Role, Group: sample.Group, Polarity: sample.Polarity, NormalizedID: sample.NormalizedID}
		samplesByStem[strings.ToLower(strings.TrimSpace(sample.NormalizedID))] = info
		samplesByID[strings.ToLower(strings.TrimSpace(sample.SampleID))] = info
	}

	f, err := os.Open(consensus)
	if err != nil {
		return nil, fmt.Errorf("open consensus: %w", err)
	}
	defer f.Close()
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	rtCol, mzCol := -1, -1
	intensityCols := map[int]int{} // map/sample index -> token index
	mapOrder := make([]int, 0)
	mapIndexToInfo := map[int]sampleInfo{}
	features := make([]struct {
		rt, mz   float64
		positive int
	}, 0, 4096)
	sampleDetected := map[int]int{}
	sampleSum := map[int]float64{}
	sampleNonzero := map[int][]float64{}
	detectionDist := map[int]int{}
	readHeader := func(line string) {
		parts := strings.Split(line, "\t")
		for i, name := range parts {
			switch name {
			case "rt_cf":
				rtCol = i
			case "mz_cf":
				mzCol = i
			default:
				if strings.HasPrefix(name, "intensity_") {
					if idx, err := strconv.Atoi(strings.TrimPrefix(name, "intensity_")); err == nil {
						intensityCols[idx] = i
					}
				}
			}
		}
	}
	for scanner.Scan() {
		line := scanner.Text()
		switch {
		case strings.HasPrefix(line, "#CONSENSUS\t"):
			readHeader(line)
		case strings.HasPrefix(line, "MAP\t"):
			parts := strings.Split(line, "\t")
			if len(parts) >= 3 {
				idx, err := strconv.Atoi(strings.TrimSpace(parts[1]))
				if err != nil {
					continue
				}
				stem := sampleStem(parts[2])
				info, ok := samplesByStem[stem]
				if !ok {
					info, ok = samplesByID[stem]
				}
				if !ok {
					info = sampleInfo{SampleID: stem, NormalizedID: stem, Role: "unknown"}
				}
				mapIndexToInfo[idx] = info
				mapOrder = append(mapOrder, idx)
			}
		case strings.HasPrefix(line, "CONSENSUS\t"):
			parts := strings.Split(line, "\t")
			if rtCol < 0 || mzCol < 0 || rtCol >= len(parts) || mzCol >= len(parts) {
				continue
			}
			rt, _ := strconv.ParseFloat(strings.TrimSpace(parts[rtCol]), 64)
			mz, _ := strconv.ParseFloat(strings.TrimSpace(parts[mzCol]), 64)
			if math.IsNaN(rt) || math.IsNaN(mz) || math.IsInf(rt, 0) || math.IsInf(mz, 0) {
				continue
			}
			positive := 0
			for idx, col := range intensityCols {
				value := 0.0
				if col < len(parts) {
					if parsed, err := strconv.ParseFloat(strings.TrimSpace(parts[col]), 64); err == nil && parsed > 0 && !math.IsNaN(parsed) && !math.IsInf(parsed, 0) {
						value = parsed
					}
				}
				if value > 0 {
					positive++
					sampleDetected[idx]++
					sampleSum[idx] += value
					sampleNonzero[idx] = append(sampleNonzero[idx], value)
				}
			}
			features = append(features, struct {
				rt, mz   float64
				positive int
			}{rt: rt, mz: mz, positive: positive})
			detectionDist[positive]++
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read consensus: %w", err)
	}
	total := len(features)
	if total == 0 {
		out["reason"] = "The consensus TSV contains no CONSENSUS feature rows."
		return out, nil
	}
	// RT × m/z landscape (2D histogram).
	rtMin, rtMax := math.Inf(1), math.Inf(-1)
	mzMin, mzMax := math.Inf(1), math.Inf(-1)
	for _, feature := range features {
		if feature.rt < rtMin {
			rtMin = feature.rt
		}
		if feature.rt > rtMax {
			rtMax = feature.rt
		}
		if feature.mz < mzMin {
			mzMin = feature.mz
		}
		if feature.mz > mzMax {
			mzMax = feature.mz
		}
	}
	if rtMax <= rtMin {
		rtMax = rtMin + 1
	}
	if mzMax <= mzMin {
		mzMax = mzMin + 1
	}
	const rtBins, mzBins = 24, 18
	grid := make([][]int, rtBins)
	for i := range grid {
		grid[i] = make([]int, mzBins)
	}
	maxCount := 0
	for _, feature := range features {
		xi := int((feature.rt - rtMin) / (rtMax - rtMin) * float64(rtBins-1))
		yi := int((feature.mz - mzMin) / (mzMax - mzMin) * float64(mzBins-1))
		if xi < 0 {
			xi = 0
		} else if xi >= rtBins {
			xi = rtBins - 1
		}
		if yi < 0 {
			yi = 0
		} else if yi >= mzBins {
			yi = mzBins - 1
		}
		grid[xi][yi]++
		if grid[xi][yi] > maxCount {
			maxCount = grid[xi][yi]
		}
	}
	rtLabels := make([]string, rtBins)
	mzLabels := make([]string, mzBins)
	for i := range rtLabels {
		value := rtMin + (rtMax-rtMin)*(float64(i)+0.5)/float64(rtBins)
		rtLabels[i] = strconv.FormatFloat(value, 'f', 0, 64)
	}
	for i := range mzLabels {
		value := mzMin + (mzMax-mzMin)*(float64(i)+0.5)/float64(mzBins)
		mzLabels[i] = strconv.FormatFloat(value, 'f', 0, 64)
	}
	heat := make([][]int, 0, rtBins*mzBins)
	for x := 0; x < rtBins; x++ {
		for y := 0; y < mzBins; y++ {
			heat = append(heat, []int{x, y, grid[x][y]})
		}
	}
	// Per-sample detection & intensity summary (MAP order, untouched polarities only).
	orderedIdx := append([]int(nil), mapOrder...)
	seenIdx := map[int]bool{}
	uniqueIdx := make([]int, 0, len(intensityCols))
	for _, idx := range orderedIdx {
		if !seenIdx[idx] {
			seenIdx[idx] = true
			uniqueIdx = append(uniqueIdx, idx)
		}
	}
	for idx := range intensityCols {
		if !seenIdx[idx] {
			uniqueIdx = append(uniqueIdx, idx)
			seenIdx[idx] = true
		}
	}
	// Sort by manifest order when possible: known MAP order first is stable;
	// channels missing from MAP are appended by index.
	samples := make([]map[string]any, 0, len(uniqueIdx))
	for _, idx := range uniqueIdx {
		info, ok := mapIndexToInfo[idx]
		if !ok {
			info = sampleInfo{SampleID: "sample_" + strconv.Itoa(idx), NormalizedID: "sample_" + strconv.Itoa(idx), Role: "unknown"}
		}
		median := 0.0
		if values := sampleNonzero[idx]; len(values) > 0 {
			sorted := append([]float64(nil), values...)
			sort.Float64s(sorted)
			if len(sorted)%2 == 1 {
				median = sorted[len(sorted)/2]
			} else {
				median = (sorted[len(sorted)/2-1] + sorted[len(sorted)/2]) / 2
			}
		}
		detected := sampleDetected[idx]
		fraction := 0.0
		if total > 0 {
			fraction = float64(detected) / float64(total)
		}
		samples = append(samples, map[string]any{
			"sample_id":          info.SampleID,
			"role":               info.Role,
			"group":              info.Group,
			"polarity":           info.Polarity,
			"detected_features":  detected,
			"total_features":     total,
			"detection_fraction": fraction,
			"summed_intensity":   sampleSum[idx],
			"median_intensity":   median,
		})
	}
	distribution := make([]map[string]any, 0, len(uniqueIdx)+1)
	for k := 0; k <= len(uniqueIdx); k++ {
		if count, ok := detectionDist[k]; ok {
			distribution = append(distribution, map[string]any{"detected_samples": k, "features": count})
		}
	}
	out["available"] = true
	out["consensus"] = consensus
	out["consensus_filtered"] = !original
	out["total_features"] = total
	out["landscape"] = map[string]any{
		"rt_bins": rtBins, "mz_bins": mzBins,
		"rt_min": rtMin, "rt_max": rtMax, "mz_min": mzMin, "mz_max": mzMax,
		"rt_labels": rtLabels, "mz_labels": mzLabels,
		"counts": heat, "max_count": maxCount,
		"x_label": "RT (s)", "y_label": "m/z",
	}
	out["samples"] = samples
	out["detection_distribution"] = distribution
	out["limitations"] = []string{
		"Descriptive counts from the active consensus TSV only; no feature filtering, identity or FDR claim.",
		"Landscape is a 24 × 18 RT × m/z histogram of consensus features.",
	}
	return out, nil
}

func filepathCleanJoin(parts ...string) string {
	cleaned := make([]string, len(parts))
	for i, part := range parts {
		cleaned[i] = filepath.Clean(part)
	}
	return filepath.Join(cleaned...)
}
