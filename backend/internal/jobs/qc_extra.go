package jobs

import (
	"math"
	"os"
	"path/filepath"
	"strings"
)

// attachQCChartExtras adds correlation matrix, detection completeness and
// blank/ratio histogram to older stored QC summaries at read time without
// modifying immutable run artifacts or output hashes.
func (m *Manager) attachQCChartExtras(run *Run, summary map[string]any) {
	if run == nil || summary == nil {
		return
	}
	polarities, ok := summary["polarities"].(map[string]any)
	if !ok {
		return
	}
	manifest, err := readPipelineManifest(run.ManifestPath)
	if err != nil {
		return
	}
	for pol, raw := range polarities {
		polMap, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		_, hasCorr := polMap["correlation_matrix"]
		_, hasComp := polMap["detection_completeness"]
		_, hasBlank := polMap["blank_ratio_histogram"]
		if hasCorr && hasComp && hasBlank {
			continue
		}
		tsv := filepath.Join(run.RunDir, "consensus", pol+".tsv")
		if _, err := os.Stat(tsv); err != nil {
			continue
		}
		indexToPath, intensities, err := parseConsensusIntensities(tsv)
		if err != nil {
			continue
		}
		byStem := map[string]string{}
		for idx, path := range indexToPath {
			byStem[sampleStem(path)] = idx
		}
		var selected []pipelineManifestSample
		for _, sample := range manifest.Samples {
			if sample.Polarity == pol {
				selected = append(selected, sample)
			}
		}
		if len(selected) == 0 {
			continue
		}
		featureCount := 0
		for _, rows := range intensities {
			if len(rows) > featureCount {
				featureCount = len(rows)
			}
		}
		if featureCount == 0 {
			continue
		}
		sampleValues := map[string][]float64{}
		for _, sample := range selected {
			idx := byStem[strings.ToLower(strings.TrimSpace(sample.NormalizedID))]
			if idx == "" {
				idx = byStem[strings.ToLower(strings.TrimSpace(sample.SampleID))]
			}
			values := make([]float64, featureCount)
			if rows, ok := intensities[idx]; ok {
				for i := 0; i < featureCount; i++ {
					values[i] = rows[i]
				}
			}
			sampleValues[strings.ToLower(sample.SampleID)] = values
		}
		if !hasCorr && len(selected) >= 2 {
			n := len(selected)
			matrixSamples := make([]qcCorrelationSample, n)
			logs := make([][]float64, n)
			values := make([][]float64, n)
			for i, sample := range selected {
				matrixSamples[i] = qcCorrelationSample{SampleID: sample.SampleID, Role: sample.Role, Group: sample.Group}
				rawVals := sampleValues[strings.ToLower(sample.SampleID)]
				logs[i] = make([]float64, featureCount)
				for f := 0; f < featureCount; f++ {
					logs[i][f] = math.Log1p(rawVals[f])
				}
				values[i] = make([]float64, n)
			}
			for i := 0; i < n; i++ {
				values[i][i] = 1
				for j := i + 1; j < n; j++ {
					corr, ok := pearson(logs[i], logs[j])
					if !ok {
						corr = 0
					}
					corr = math.Round(corr*10000) / 10000
					values[i][j] = corr
					values[j][i] = corr
				}
			}
			polMap["correlation_matrix"] = qcCorrelationMatrix{
				Samples: matrixSamples, Values: values, FeaturesEvaluated: featureCount,
				Note: "Pearson r on log1p consensus intensity across all features; diagonal = 1.",
			}
		}
		if !hasComp {
			counts := make([]int, len(selected)+1)
			for f := 0; f < featureCount; f++ {
				detected := 0
				for _, sample := range selected {
					if sampleValues[strings.ToLower(sample.SampleID)][f] > 0 {
						detected++
					}
				}
				counts[detected]++
			}
			bins := make([]qcCompletenessBin, 0, len(counts))
			for detected, count := range counts {
				if count > 0 || detected == 0 || detected == len(selected) {
					bins = append(bins, qcCompletenessBin{DetectedSamples: detected, Features: count})
				}
			}
			polMap["detection_completeness"] = bins
		}
		if !hasBlank {
			var blanks, nonblanks [][]float64
			for _, sample := range selected {
				if sample.Role == "blank" {
					blanks = append(blanks, sampleValues[strings.ToLower(sample.SampleID)])
				} else {
					nonblanks = append(nonblanks, sampleValues[strings.ToLower(sample.SampleID)])
				}
			}
			if len(blanks) > 0 && len(nonblanks) > 0 {
				ratios := make([]float64, 0)
				for f := 0; f < featureCount; f++ {
					var bs, ns float64
					for _, values := range blanks {
						bs += values[f]
					}
					for _, values := range nonblanks {
						ns += values[f]
					}
					bm := bs / float64(len(blanks))
					nm := ns / float64(len(nonblanks))
					if nm > 0 {
						ratios = append(ratios, bm/nm)
					}
				}
				labels := []string{"0 (blank zero)", "0–0.01", "0.01–0.05", "0.05–0.1", "0.1–0.25", "0.25–0.5", "0.5–1", "≥1 (blank ≥ non-blank)"}
				uppers := []float64{0, 0.01, 0.05, 0.1, 0.25, 0.5, 1.0, math.Inf(1)}
				counts := make([]int, len(labels))
				for _, value := range ratios {
					if value <= 0 {
						counts[0]++
						continue
					}
					placed := false
					for i := 1; i < len(uppers); i++ {
						if value < uppers[i] {
							counts[i]++
							placed = true
							break
						}
					}
					if !placed {
						counts[len(counts)-1]++
					}
				}
				bins := make([]qcRatioBin, len(labels))
				for i, label := range labels {
					bins[i] = qcRatioBin{Label: label, Count: counts[i], High: i == len(labels)-1}
				}
				polMap["blank_ratio_histogram"] = bins
			}
		}
	}
}
