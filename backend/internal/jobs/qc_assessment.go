package jobs

import (
	"bufio"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

type qcSampleStat struct {
	SampleID         string  `json:"sample_id"`
	Role             string  `json:"role"`
	Group            string  `json:"group,omitempty"`
	DetectedFeatures int     `json:"detected_features"`
	MissingFraction  float64 `json:"missing_fraction"`
	MedianIntensity  float64 `json:"median_intensity,omitempty"`
}

type qcReplicateStats struct {
	Status            string  `json:"status"`
	NQC               int     `json:"n_qc"`
	Reason            string  `json:"reason,omitempty"`
	FeaturesEvaluated int     `json:"features_evaluated,omitempty"`
	CVMedianPercent   float64 `json:"cv_median_percent,omitempty"`
	FractionCVLe30    float64 `json:"fraction_cv_le_30,omitempty"`
	CorrelationMedian float64 `json:"correlation_median,omitempty"`
	CorrelationPairs  int     `json:"correlation_pairs,omitempty"`
}

type qcBlankStats struct {
	Status                       string  `json:"status"`
	NBlank                       int     `json:"n_blank"`
	NNonBlank                    int     `json:"n_nonblank"`
	Reason                       string  `json:"reason,omitempty"`
	BlankSignalFraction          float64 `json:"blank_signal_fraction,omitempty"`
	BlankOverNonBlankMedianRatio float64 `json:"blank_over_nonblank_median_ratio,omitempty"`
}

type qcCorrelationSample struct {
	SampleID string `json:"sample_id"`
	Role     string `json:"role"`
	Group    string `json:"group,omitempty"`
}

type qcCorrelationMatrix struct {
	Samples           []qcCorrelationSample `json:"samples"`
	Values            [][]float64           `json:"values"`
	FeaturesEvaluated int                   `json:"features_evaluated"`
	Note              string                `json:"note"`
}

type qcCompletenessBin struct {
	DetectedSamples int `json:"detected_samples"`
	Features        int `json:"features"`
}

type qcRatioBin struct {
	Label string `json:"label"`
	Count int    `json:"count"`
	High  bool   `json:"high_blank,omitempty"`
}

type qcPolaritySummary struct {
	FeaturesTotal         int                  `json:"features_total"`
	Samples               []qcSampleStat       `json:"samples"`
	RoleCounts            map[string]int       `json:"role_counts"`
	QCReplicates          qcReplicateStats     `json:"qc_replicates"`
	Blank                 qcBlankStats         `json:"blank"`
	CorrelationMatrix     *qcCorrelationMatrix `json:"correlation_matrix,omitempty"`
	DetectionCompleteness []qcCompletenessBin  `json:"detection_completeness,omitempty"`
	BlankRatioHistogram   []qcRatioBin         `json:"blank_ratio_histogram,omitempty"`
}

type qcSummary struct {
	SchemaVersion string                       `json:"schema_version"`
	RunID         string                       `json:"run_id"`
	GeneratedAt   string                       `json:"generated_at"`
	Note          string                       `json:"note"`
	Polarities    map[string]qcPolaritySummary `json:"polarities"`
	Limits        []string                     `json:"limits"`
}

func medianFloat(values []float64) (float64, bool) {
	if len(values) == 0 {
		return 0, false
	}
	ordered := append([]float64(nil), values...)
	sort.Float64s(ordered)
	mid := len(ordered) / 2
	if len(ordered)%2 == 1 {
		return ordered[mid], true
	}
	return (ordered[mid-1] + ordered[mid]) / 2, true
}

func pearson(xs, ys []float64) (float64, bool) {
	if len(xs) == 0 || len(xs) != len(ys) {
		return 0, false
	}
	var sx, sy float64
	for i := range xs {
		sx += xs[i]
		sy += ys[i]
	}
	n := float64(len(xs))
	mx, my := sx/n, sy/n
	var num, dx, dy float64
	for i := range xs {
		ax, ay := xs[i]-mx, ys[i]-my
		num += ax * ay
		dx += ax * ax
		dy += ay * ay
	}
	if dx <= 0 || dy <= 0 {
		return 0, false
	}
	return num / math.Sqrt(dx*dy), true
}

func manifestPolarities(manifest pipelineManifest) []string {
	set := map[string]bool{}
	for _, sample := range manifest.Samples {
		if sample.Polarity != "" {
			set[sample.Polarity] = true
		}
	}
	out := make([]string, 0, len(set))
	for pol := range set {
		out = append(out, pol)
	}
	sort.Strings(out)
	return out
}

func sampleStem(path string) string {
	base := filepath.Base(strings.ReplaceAll(path, "\\", "/"))
	ext := filepath.Ext(base)
	return strings.ToLower(strings.TrimSpace(strings.TrimSuffix(base, ext)))
}

func parseConsensusIntensities(path string) (map[string]string, map[string]map[int]float64, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()
	mapIndexToSample := map[string]string{}
	intensityColumns := map[int]int{} // sample index -> token index
	rows := make(map[int][]float64)
	featureCount := 0
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, "#CONSENSUS\t") {
			header := strings.Split(line, "\t")
			for i, name := range header {
				if strings.HasPrefix(name, "intensity_") {
					if idx, err := strconv.Atoi(strings.TrimPrefix(name, "intensity_")); err == nil {
						intensityColumns[idx] = i
					}
				}
			}
			continue
		}
		if strings.HasPrefix(line, "MAP\t") {
			parts := strings.Split(line, "\t")
			if len(parts) >= 3 {
				if idx, err := strconv.Atoi(strings.TrimSpace(parts[1])); err == nil {
					mapIndexToSample[strings.TrimSpace(parts[1])] = strings.TrimSpace(parts[2])
					_ = idx
				}
			}
			continue
		}
		if !strings.HasPrefix(line, "CONSENSUS\t") {
			continue
		}
		parts := strings.Split(line, "\t")
		featureCount++
		for sampleIdx, col := range intensityColumns {
			if col >= len(parts) {
				continue
			}
			value, err := strconv.ParseFloat(strings.TrimSpace(parts[col]), 64)
			if err != nil || math.IsNaN(value) || math.IsInf(value, 0) || value < 0 {
				value = 0
			}
			if rows[sampleIdx] == nil {
				rows[sampleIdx] = make([]float64, 0)
			}
			rows[sampleIdx] = append(rows[sampleIdx], value)
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, nil, err
	}
	if featureCount == 0 {
		return nil, nil, fmt.Errorf("consensus %s contains no CONSENSUS rows", path)
	}
	if len(intensityColumns) == 0 {
		return nil, nil, fmt.Errorf("consensus %s has no intensity_<n> columns under #CONSENSUS", path)
	}
	out := make(map[string]map[int]float64, len(rows))
	for idx, values := range rows {
		out[strconv.Itoa(idx)] = map[int]float64{}
		for i, value := range values {
			out[strconv.Itoa(idx)][i] = value
		}
	}
	return mapIndexToSample, out, nil
}

func computeQCAssessment(run *Run) (*qcSummary, string, error) {
	manifestData, err := os.ReadFile(run.ManifestPath)
	if err != nil {
		return nil, "", fmt.Errorf("read manifest: %w", err)
	}
	var manifest pipelineManifest
	if err := json.Unmarshal(manifestData, &manifest); err != nil {
		return nil, "", fmt.Errorf("parse manifest: %w", err)
	}
	polarities := manifestPolarities(manifest)
	if len(polarities) == 0 {
		return nil, "", fmt.Errorf("manifest contains no polarities")
	}
	summary := &qcSummary{
		SchemaVersion: "1.0",
		RunID:         run.ID,
		GeneratedAt:   time.Now().UTC().Format(time.RFC3339),
		Note:          "QC assessment is informational; the metrics below describe the unfiltered consensus table. An optional filter preset writes a separate filtered-consensus view used by downstream steps.",
		Polarities:    map[string]qcPolaritySummary{},
		Limits: []string{
			"QC replicate CV and correlation require at least two QC samples per polarity; otherwise the metric is explicitly not_computable.",
			"CV is computed over raw intensities of features detected (>0) in at least two QC samples; it is not a filtering threshold.",
			"Blank metrics are descriptive (blank signal fraction and blank/non-blank median ratio); the unfiltered consensus table is preserved and an optional filter preset writes a separate auditable filtered view.",
		},
	}
	for _, pol := range polarities {
		consensusPath := filepath.Join(run.RunDir, "consensus", pol+".tsv")
		mapSamples, intensities, err := parseConsensusIntensities(consensusPath)
		if err != nil {
			return nil, "", fmt.Errorf("polarity %s: %w", pol, err)
		}
		// Map sample index -> manifest sample through the file's MAP filename.
		manifestByIdentity := map[string]pipelineManifestSample{}
		manifestByPolarity := make([]pipelineManifestSample, 0)
		for _, sample := range manifest.Samples {
			if sample.Polarity != pol {
				continue
			}
			manifestByPolarity = append(manifestByPolarity, sample)
			manifestByIdentity[strings.ToLower(strings.TrimSpace(sample.SampleID))] = sample
			manifestByIdentity[strings.ToLower(strings.TrimSpace(sample.NormalizedID))] = sample
		}
		indicesBySample := map[string]int{}
		for mapIdx, filePath := range mapSamples {
			stem := sampleStem(filePath)
			if sample, ok := manifestByIdentity[stem]; ok {
				if idx, err := strconv.Atoi(mapIdx); err == nil {
					indicesBySample[strings.ToLower(sample.SampleID)] = idx
				}
			}
		}
		featureCount := 0
		for _, values := range intensities {
			if len(values) > featureCount {
				featureCount = len(values)
			}
		}
		polSummary := qcPolaritySummary{
			FeaturesTotal: featureCount,
			Samples:       make([]qcSampleStat, 0, len(manifestByPolarity)),
			RoleCounts:    map[string]int{},
		}
		sampleValues := map[string][]float64{}
		for _, sample := range manifestByPolarity {
			polSummary.RoleCounts[sample.Role]++
			values := make([]float64, featureCount)
			if idx, ok := indicesBySample[strings.ToLower(sample.SampleID)]; ok {
				for i, v := range intensities[strconv.Itoa(idx)] {
					if i < featureCount {
						values[i] = v
					}
				}
			} else if idx, ok := indicesBySample[strings.ToLower(sample.NormalizedID)]; ok {
				for i, v := range intensities[strconv.Itoa(idx)] {
					if i < featureCount {
						values[i] = v
					}
				}
			}
			sampleValues[strings.ToLower(sample.SampleID)] = values
			detected := 0
			nonzero := make([]float64, 0)
			for _, value := range values {
				if value > 0 {
					detected++
					nonzero = append(nonzero, value)
				}
			}
			medianIntensity, _ := medianFloat(nonzero)
			missing := 0.0
			if featureCount > 0 {
				missing = float64(featureCount-detected) / float64(featureCount)
			}
			polSummary.Samples = append(polSummary.Samples, qcSampleStat{
				SampleID: sample.SampleID, Role: sample.Role, Group: sample.Group,
				DetectedFeatures: detected, MissingFraction: missing, MedianIntensity: medianIntensity,
			})
		}

		// Sample-level correlation matrix (log1p Pearson across all consensus features).
		if len(manifestByPolarity) >= 2 && featureCount > 0 {
			n := len(manifestByPolarity)
			matrixSamples := make([]qcCorrelationSample, n)
			logValues := make([][]float64, n)
			values := make([][]float64, n)
			for i, sample := range manifestByPolarity {
				matrixSamples[i] = qcCorrelationSample{SampleID: sample.SampleID, Role: sample.Role, Group: sample.Group}
				raw := sampleValues[strings.ToLower(sample.SampleID)]
				logs := make([]float64, featureCount)
				for feature := 0; feature < featureCount; feature++ {
					value := 0.0
					if feature < len(raw) {
						value = raw[feature]
					}
					logs[feature] = math.Log1p(value)
				}
				logValues[i] = logs
				row := make([]float64, n)
				values[i] = row
			}
			for i := 0; i < n; i++ {
				values[i][i] = 1
				for j := i + 1; j < n; j++ {
					corr, ok := pearson(logValues[i], logValues[j])
					if !ok {
						corr = 0
					}
					corr = math.Round(corr*10000) / 10000
					values[i][j] = corr
					values[j][i] = corr
				}
			}
			polSummary.CorrelationMatrix = &qcCorrelationMatrix{
				Samples: matrixSamples, Values: values, FeaturesEvaluated: featureCount,
				Note: "Pearson r on log1p consensus intensity across all features; diagonal = 1.",
			}
		}
		// Feature detection completeness: features by number of samples with non-zero intensity.
		completenessCounts := make([]int, len(manifestByPolarity)+1)
		for feature := 0; feature < featureCount; feature++ {
			detected := 0
			for _, sample := range manifestByPolarity {
				values := sampleValues[strings.ToLower(sample.SampleID)]
				if feature < len(values) && values[feature] > 0 {
					detected++
				}
			}
			completenessCounts[detected]++
		}
		polSummary.DetectionCompleteness = make([]qcCompletenessBin, 0, len(completenessCounts))
		for detected, count := range completenessCounts {
			if count > 0 || detected == 0 || detected == len(manifestByPolarity) {
				polSummary.DetectionCompleteness = append(polSummary.DetectionCompleteness, qcCompletenessBin{DetectedSamples: detected, Features: count})
			}
		}

		// QC replicate metrics.
		qcSamples := make([]pipelineManifestSample, 0)
		for _, sample := range manifestByPolarity {
			if sample.Role == "qc" {
				qcSamples = append(qcSamples, sample)
			}
		}
		polSummary.QCReplicates = qcReplicateStats{Status: "not_computable", NQC: len(qcSamples)}
		if len(qcSamples) < 2 {
			polSummary.QCReplicates.Reason = "at least 2 QC samples are required for replicate CV/correlation"
		} else {
			valuesMatrix := make([][]float64, 0, len(qcSamples))
			for _, sample := range qcSamples {
				valuesMatrix = append(valuesMatrix, sampleValues[strings.ToLower(sample.SampleID)])
			}
			cvs := make([]float64, 0)
			for feature := 0; feature < featureCount; feature++ {
				nonzero := make([]float64, 0, len(qcSamples))
				for _, values := range valuesMatrix {
					if feature < len(values) && values[feature] > 0 {
						nonzero = append(nonzero, values[feature])
					}
				}
				if len(nonzero) < 2 {
					continue
				}
				var sum float64
				for _, value := range nonzero {
					sum += value
				}
				mean := sum / float64(len(nonzero))
				if mean <= 0 {
					continue
				}
				var variance float64
				for _, value := range nonzero {
					diff := value - mean
					variance += diff * diff
				}
				std := math.Sqrt(variance / float64(len(nonzero)))
				cvs = append(cvs, std/mean*100)
			}
			if len(cvs) == 0 {
				polSummary.QCReplicates.Status = "not_computable"
				polSummary.QCReplicates.Reason = "no feature was quantified in at least two QC samples"
			} else {
				medianCV, _ := medianFloat(cvs)
				le30 := 0
				for _, cv := range cvs {
					if cv <= 30 {
						le30++
					}
				}
				correlations := make([]float64, 0)
				for i := 0; i < len(valuesMatrix); i++ {
					for j := i + 1; j < len(valuesMatrix); j++ {
						logA := make([]float64, featureCount)
						logB := make([]float64, featureCount)
						for k := 0; k < featureCount; k++ {
							logA[k] = math.Log1p(valuesMatrix[i][k])
							logB[k] = math.Log1p(valuesMatrix[j][k])
						}
						if corr, ok := pearson(logA, logB); ok {
							correlations = append(correlations, corr)
						}
					}
				}
				medianCorr, _ := medianFloat(correlations)
				polSummary.QCReplicates = qcReplicateStats{
					Status: "computable", NQC: len(qcSamples),
					FeaturesEvaluated: len(cvs), CVMedianPercent: medianCV,
					FractionCVLe30:    float64(le30) / float64(len(cvs)),
					CorrelationMedian: medianCorr, CorrelationPairs: len(correlations),
				}
			}
		}

		// Blank background metrics.
		blankValues := make([][]float64, 0)
		nonBlankValues := make([][]float64, 0)
		for _, sample := range manifestByPolarity {
			values := sampleValues[strings.ToLower(sample.SampleID)]
			if sample.Role == "blank" {
				blankValues = append(blankValues, values)
			} else {
				nonBlankValues = append(nonBlankValues, values)
			}
		}
		polSummary.Blank = qcBlankStats{Status: "not_computable", NBlank: len(blankValues), NNonBlank: len(nonBlankValues)}
		if len(blankValues) == 0 || len(nonBlankValues) == 0 {
			polSummary.Blank.Reason = "at least one blank and one non-blank sample are required"
		} else {
			detectedNonblank := 0
			blankSignal := 0
			ratios := make([]float64, 0)
			for feature := 0; feature < featureCount; feature++ {
				var blankSum, nonblankSum float64
				for _, values := range blankValues {
					if feature < len(values) {
						blankSum += values[feature]
					}
				}
				for _, values := range nonBlankValues {
					if feature < len(values) {
						nonblankSum += values[feature]
					}
				}
				blankMean := blankSum / float64(len(blankValues))
				nonblankMean := nonblankSum / float64(len(nonBlankValues))
				if nonblankMean > 0 {
					detectedNonblank++
					if blankMean > 0 {
						blankSignal++
					}
					ratios = append(ratios, blankMean/nonblankMean)
				}
			}
			if detectedNonblank == 0 {
				polSummary.Blank.Reason = "no feature was detected in non-blank samples"
			} else {
				ratio, _ := medianFloat(ratios)
				polSummary.Blank = qcBlankStats{
					Status: "computable", NBlank: len(blankValues), NNonBlank: len(nonBlankValues),
					BlankSignalFraction:          float64(blankSignal) / float64(detectedNonblank),
					BlankOverNonBlankMedianRatio: ratio,
				}
				type binDef struct {
					label     string
					upper     float64
					highBlank bool
				}
				bins := []binDef{
					{"0 (blank zero)", 0, false},
					{"0–0.01", 0.01, false},
					{"0.01–0.05", 0.05, false},
					{"0.05–0.1", 0.1, false},
					{"0.1–0.25", 0.25, false},
					{"0.25–0.5", 0.5, false},
					{"0.5–1", 1.0, false},
					{"≥1 (blank ≥ non-blank)", math.Inf(1), true},
				}
				counts := make([]int, len(bins))
				for _, value := range ratios {
					switch {
					case value <= 0:
						counts[0]++
					default:
						placed := false
						for i := 1; i < len(bins); i++ {
							if value < bins[i].upper {
								counts[i]++
								placed = true
								break
							}
						}
						if !placed {
							counts[len(counts)-1]++
						}
					}
				}
				polSummary.BlankRatioHistogram = make([]qcRatioBin, len(bins))
				for i, bin := range bins {
					polSummary.BlankRatioHistogram[i] = qcRatioBin{Label: bin.label, Count: counts[i], High: bin.highBlank}
				}
			}
		}
		summary.Polarities[pol] = polSummary
	}
	outDir := filepath.Join(run.RunDir, "qc")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return nil, "", err
	}
	path := filepath.Join(outDir, "qc-summary.json")
	if err := writeJSON(path, summary); err != nil {
		return nil, "", err
	}
	return summary, path, nil
}

// GetQCAssessment reads the stored QC assessment artifact for a run. Missing
// artifacts return available=false (not an error); audit callers can still show
// that QC has not been generated yet.
func (m *Manager) GetQCAssessment(runID string) (map[string]any, error) {
	run, ok := m.store.GetRun(runID)
	if !ok {
		return nil, notFoundf("run %q not found", runID)
	}
	out := map[string]any{"run_id": runID, "available": false}
	path := filepath.Join(run.RunDir, "qc", "qc-summary.json")
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			out["reason"] = "QC assessment has not been generated for this run yet"
			return out, nil
		}
		return nil, fmt.Errorf("read QC summary: %w", err)
	}
	summary := map[string]any{}
	if err := json.Unmarshal(data, &summary); err != nil {
		return nil, fmt.Errorf("parse QC summary: %w", err)
	}
	m.attachQCChartExtras(run, summary)
	out["available"] = true
	out["summary"] = summary
	out["path"] = path
	filtered := map[string]any{}
	if polarities, ok := summary["polarities"].(map[string]any); ok {
		for pol := range polarities {
			if filterSummary, ok, err := readConsensusFilterSummary(filepath.Join(run.RunDir, "qc", "filtered", pol, "filter-summary.json")); err == nil && ok {
				filtered[pol] = filterSummary
			}
		}
	}
	if len(filtered) > 0 {
		out["filtered"] = filtered
	}
	return out, nil
}
