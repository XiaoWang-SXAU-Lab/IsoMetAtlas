package jobs

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// RunResults aggregates the stored summary artifacts of a run for result
// browsers. It only reads known paths inside the immutable run directory and
// returns the raw JSON objects plus a few derived counts; missing artifacts
// (for example after a failed step) are listed as warnings rather than faked.
func (m *Manager) RunResults(id string) (map[string]any, error) {
	run, ok := m.store.GetRun(id)
	if !ok {
		return nil, notFoundf("run %q not found", id)
	}
	out := map[string]any{
		"run_id":     run.ID,
		"project_id": run.ProjectID,
		"status":     run.Status,
		"polarities": []string{},
	}
	warnings := make([]string, 0)

	read := func(label, path string) map[string]any {
		data, ok, err := readJSONObject(path)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("%s: %v", label, err))
			return nil
		}
		if !ok {
			return nil
		}
		return data
	}

	if run.RunDir != "" {
		if ff := read("featurefinder summary", filepath.Join(run.RunDir, "features", "job-summary.json")); ff != nil {
			out["featurefinder"] = ff
		}
		if consensus := read("consensus status", filepath.Join(run.RunDir, "consensus", "consensus-status.json")); consensus != nil {
			enrichConsensusCounts(consensus, run.RunDir)
			out["consensus"] = consensus
		}
		if associate := read("associate summary", filepath.Join(run.RunDir, "associate", "batch-summary.json")); associate != nil {
			out["associate"] = associate
		}

		polarities := runPolarities(run)
		out["polarities"] = polarities
		isotope := map[string]any{}
		mirror := map[string]any{}
		network := map[string]any{}
		for _, pol := range polarities {
			if summary := read("isotope summary "+pol, filepath.Join(run.RunDir, "isotope", pol, "isotope-summary.json")); summary != nil {
				isotope[pol] = summary
			}
			if summary := read("mirror summary "+pol, filepath.Join(run.RunDir, "mirror", pol, "ms2-mirror-summary.json")); summary != nil {
				mirror[pol] = summary
			}
			if summary := read("network summary "+pol, filepath.Join(run.RunDir, "network", pol, "network-summary.json")); summary != nil {
				network[pol] = summary
			}
		}
		if len(isotope) > 0 {
			out["isotope"] = isotope
		}
		if len(mirror) > 0 {
			out["mirror"] = mirror
		}
		if len(network) > 0 {
			out["network"] = network
		}
	}
	if len(warnings) > 0 {
		out["warnings"] = warnings
	}
	return out, nil
}

func runPolarities(run *Run) []string {
	set := map[string]bool{}
	for _, step := range run.Steps {
		if idx := strings.IndexByte(step.Key, ':'); idx >= 0 && idx+1 < len(step.Key) {
			set[step.Key[idx+1:]] = true
		}
	}
	if len(set) == 0 && run.Config.Polarity != "" && run.Config.Polarity != "both" {
		set[run.Config.Polarity] = true
	}
	if len(set) == 0 && run.ManifestPath != "" {
		if manifest, err := readPipelineManifest(run.ManifestPath); err == nil {
			for _, sample := range manifest.Samples {
				if sample.Polarity != "" {
					set[sample.Polarity] = true
				}
			}
		}
	}
	out := make([]string, 0, len(set))
	for pol := range set {
		out = append(out, pol)
	}
	sort.Strings(out)
	return out
}

func readJSONObject(path string) (map[string]any, bool, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, false, nil
		}
		return nil, false, err
	}
	var out map[string]any
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, false, fmt.Errorf("parse %s: %w", filepath.Base(path), err)
	}
	return out, true, nil
}

// enrichConsensusCounts adds feature_counts[polarity] by counting CONSENSUS
// rows in each exported consensus TSV. OpenMS TextExporter uses one
// `CONSENSUS\t...` line per consensus feature.
func enrichConsensusCounts(consensus map[string]any, runDir string) {
	polarities, ok := consensus["polarities"].([]any)
	if !ok {
		return
	}
	counts := map[string]any{}
	for _, entry := range polarities {
		item, ok := entry.(map[string]any)
		if !ok {
			continue
		}
		pol, _ := item["polarity"].(string)
		tsv, _ := item["tsv"].(string)
		if pol == "" || tsv == "" {
			continue
		}
		rootReal, err := filepath.EvalSymlinks(runDir)
		if err != nil {
			continue
		}
		tsvReal, err := filepath.EvalSymlinks(tsv)
		if err != nil || !withinRoot(rootReal, tsvReal) {
			continue
		}
		count, err := countConsensusFeatures(tsvReal)
		if err == nil {
			counts[pol] = count
		}
	}
	if len(counts) > 0 {
		consensus["feature_counts"] = counts
	}
}

func countConsensusFeatures(path string) (int, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	scanner := bufio.NewScanner(f)
	buf := make([]byte, 0, 64*1024)
	scanner.Buffer(buf, 1024*1024)
	count := 0
	for scanner.Scan() {
		if strings.HasPrefix(scanner.Text(), "CONSENSUS\t") {
			count++
		}
	}
	return count, scanner.Err()
}
