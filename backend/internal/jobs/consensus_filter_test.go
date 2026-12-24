package jobs

import (
	"encoding/csv"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func writeFilterConsensus(t *testing.T, path string, samples []struct {
	Index    int
	Filename string
}, rows []map[string]any) {
	t.Helper()
	header := []string{"#CONSENSUS", "rt_cf", "mz_cf", "intensity_cf", "charge_cf", "width_cf", "quality_cf"}
	for _, sample := range samples {
		header = append(header,
			"rt_"+itoa(sample.Index), "mz_"+itoa(sample.Index), "intensity_"+itoa(sample.Index),
			"charge_"+itoa(sample.Index), "width_"+itoa(sample.Index))
	}
	lines := []string{
		"#Consensus features extracted from synthetic.consensusXML\n",
		"#MAP\tid\tfilename\tlabel\tsize\n",
		strings.Join(header, "\t") + "\n",
	}
	for _, sample := range samples {
		lines = append(lines, "MAP\t"+itoa(sample.Index)+"\t"+sample.Filename+"\t\t10\n")
	}
	for _, row := range rows {
		fields := []string{
			"CONSENSUS", formatTestValue(row["rt_cf"]), formatTestValue(row["mz_cf"]),
			formatTestValueOr(row["intensity_cf"], "1000"), formatTestValueOr(row["charge_cf"], "1"), "1.0", "1.0",
		}
		intensities, _ := row["intensities"].(map[int]float64)
		for _, sample := range samples {
			fields = append(fields,
				formatTestValue(row["rt_cf"]), formatTestValue(row["mz_cf"]),
				formatTestFloat(intensities[sample.Index]), "1", "1.0")
		}
		lines = append(lines, strings.Join(fields, "\t")+"\n")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(strings.Join(lines, "")), 0o644); err != nil {
		t.Fatal(err)
	}
}

func itoa(n int) string { return strconv.Itoa(n) }

func formatTestFloat(value float64) string {
	return strconv.FormatFloat(value, 'f', -1, 64)
}

func formatTestValue(value any) string {
	switch v := value.(type) {
	case float64:
		return formatTestFloat(v)
	case int:
		return strconv.Itoa(v)
	case string:
		return v
	default:
		return ""
	}
}

func formatTestValueOr(value any, def string) string {
	if value == nil {
		return def
	}
	return formatTestValue(value)
}

func writeFilterBlankXML(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestConsensusFilterQCFractionAndOutput(t *testing.T) {
	root := t.TempDir()
	consensusPath := filepath.Join(root, "neg.tsv")
	samples := []struct {
		Index    int
		Filename string
	}{
		{0, "/work/mzml/neg/soybean-C12-leaf-1.mzML"},
		{1, "/work/mzml/neg/soybean-C13-leaf-1.mzML"},
		{2, "/work/mzml/neg/QC_01.mzML"},
		{3, "/work/mzml/neg/QC_02.mzML"},
		{4, "/work/mzml/neg/ISNEG.mzML"},
	}
	writeFilterConsensus(t, consensusPath, samples, []map[string]any{
		{"rt_cf": 100.0, "mz_cf": 300.0, "intensities": map[int]float64{0: 1000, 1: 800, 2: 500, 3: 400}},
		{"rt_cf": 110.0, "mz_cf": 310.0, "intensities": map[int]float64{0: 1000}},
	})
	options := defaultConsensusFilterOptions()
	options.MinQCFraction = 0.5
	result, err := computeConsensusFilter(consensusPath, nil, options, "custom")
	if err != nil {
		t.Fatal(err)
	}
	if result.Summary.Counts.FeaturesIn != 2 || result.Summary.Counts.FeaturesOut != 1 || result.Summary.Counts.DroppedByFilter["qc_fraction"] != 1 {
		t.Fatalf("unexpected counts: %+v", result.Summary.Counts)
	}
	outDir := filepath.Join(root, "filtered")
	if err := writeConsensusFilter(outDir, result); err != nil {
		t.Fatal(err)
	}
	filtered, err := os.ReadFile(filepath.Join(outDir, "filtered-consensus.tsv"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(filtered)
	if !strings.Contains(text, "#Consensus features extracted from synthetic") || !strings.Contains(text, "#MAP\tid\tfilename") ||
		!strings.Contains(text, "#CONSENSUS\trt_cf") || strings.Count(text, "\nMAP\t") != 5 {
		t.Fatalf("header/MAP lines not preserved: %s", text)
	}
	dataRows := []string{}
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(line, "CONSENSUS\t") {
			dataRows = append(dataRows, line)
		}
	}
	if len(dataRows) != 1 || !strings.Contains(dataRows[0], "\t300\t") {
		t.Fatalf("unexpected filtered rows: %v", dataRows)
	}
	auditFile, err := os.Open(filepath.Join(outDir, "filter-audit.csv"))
	if err != nil {
		t.Fatal(err)
	}
	audit, err := csv.NewReader(auditFile).ReadAll()
	auditFile.Close()
	if err != nil {
		t.Fatal(err)
	}
	if len(audit) != 3 || audit[1][0] != "0" || audit[1][1] != "0" || audit[1][25] != "true" ||
		audit[2][1] != "" || audit[2][25] != "false" {
		t.Fatalf("unexpected audit rows: %+v", audit)
	}
	summaryBytes, err := os.ReadFile(filepath.Join(outDir, "filter-summary.json"))
	if err != nil {
		t.Fatal(err)
	}
	var summary map[string]any
	if err := json.Unmarshal(summaryBytes, &summary); err != nil {
		t.Fatal(err)
	}
	if summary["preset"] != "custom" || summary["counts"].(map[string]any)["features_out"].(float64) != 1 {
		t.Fatalf("unexpected summary: %v", summary)
	}
}

func TestConsensusFilterBlankRatioAndSubordinateIgnored(t *testing.T) {
	root := t.TempDir()
	consensusPath := filepath.Join(root, "neg.tsv")
	samples := []struct {
		Index    int
		Filename string
	}{
		{0, "/work/mzml/neg/soybean-C12-leaf-1.mzML"},
		{1, "/work/mzml/neg/soybean-C13-leaf-1.mzML"},
	}
	writeFilterConsensus(t, consensusPath, samples, []map[string]any{
		{"rt_cf": 100.0, "mz_cf": 300.0, "intensities": map[int]float64{0: 1000, 1: 1000}},
		{"rt_cf": 200.0, "mz_cf": 400.0005, "intensities": map[int]float64{0: 1000, 1: 1000}},
	})
	blankPath := filepath.Join(root, "BK_05.featureXML")
	writeFilterBlankXML(t, blankPath,
		`<?xml version="1.0" encoding="ISO-8859-1"?>
<featureMap><featureList>
<feature id="a"><position dim="0">100</position><position dim="1">300.0</position><intensity>50</intensity></feature>
<feature id="parent"><position dim="0">200</position><position dim="1">400.0</position><intensity>10</intensity>
<subordinate><feature id="child"><position dim="0">200</position><position dim="1">400.0005</position><intensity>999</intensity></feature></subordinate>
</feature></featureList></featureMap>`)
	options := defaultConsensusFilterOptions()
	options.MaxBlankFraction = 1.0
	options.MaxBlankRatio = ratioPtr(0.02)
	result, err := computeConsensusFilter(consensusPath, []string{blankPath}, options, "custom")
	if err != nil {
		t.Fatal(err)
	}
	if result.Summary.Counts.FeaturesOut != 1 || result.Summary.Counts.DroppedByFilter["blank_ratio"] != 1 {
		t.Fatalf("unexpected blank filter counts: %+v", result.Summary.Counts)
	}
	if len(result.AuditRows) != 2 {
		t.Fatalf("expected 2 audit rows, got %d", len(result.AuditRows))
	}
	// Row 0: blank max 50 / median 1000 = 0.05 -> dropped; row 1: top-level 10 / 1000 = 0.01 -> kept (child 999 ignored).
	if result.AuditRows[0][25] != "false" || result.AuditRows[0][15] != "50" {
		t.Fatalf("row 0 blank evidence wrong: %+v", result.AuditRows[0])
	}
	if result.AuditRows[1][25] != "true" || result.AuditRows[1][15] != "10" || result.AuditRows[1][13] != "1" {
		t.Fatalf("row 1 blank/subordinate evidence wrong: %+v", result.AuditRows[1])
	}
}

func TestConsensusFilterPresetParsingAndValidation(t *testing.T) {
	options, preset, err := parseConsensusFilterParams(map[string]any{
		"filter": map[string]any{"preset": "labeled-no-blank"},
	})
	if err != nil || preset != "labeled-no-blank" || options.MinLabeledGroupFraction != 0.5 || options.MaxBlankFraction != 0 || !consensusFilterOptionsNeedBlanks(options) {
		t.Fatalf("unexpected preset options: %v %s %+v", err, preset, options)
	}
	if consensusFilterIsNoop(options) {
		t.Fatal("labeled-no-blank must not be a noop")
	}
	fullOptions, fullPreset, err := parseConsensusFilterParams(map[string]any{"filter": map[string]any{"preset": "full"}})
	if err != nil || fullPreset != "full" || !consensusFilterIsNoop(fullOptions) {
		t.Fatalf("full preset should be a noop: %v %s %+v", err, fullPreset, fullOptions)
	}
	if _, _, err := parseConsensusFilterParams(map[string]any{"filter": map[string]any{"preset": "bogus"}}); err == nil {
		t.Fatal("expected unknown preset error")
	}
	if _, _, err := parseConsensusFilterParams(map[string]any{"filter": map[string]any{"preset": "labeled", "min_qc_fraction": 1.5}}); err == nil {
		t.Fatal("expected out-of-range threshold error")
	}
	override, _, err := parseConsensusFilterParams(map[string]any{
		"filter": map[string]any{"preset": "labeled", "min_qc_fraction": 0.5, "max_blank_ratio": 0.1},
	})
	if err != nil || override.MinQCFraction != 0.5 || override.MinLabeledGroupFraction != 0.5 || override.MaxBlankRatio == nil || *override.MaxBlankRatio != 0.1 {
		t.Fatalf("explicit overrides failed: %v %+v", err, override)
	}
}

func TestQCFilterPreviewApplyAndActiveConsensus(t *testing.T) {
	root := t.TempDir()
	runDir := filepath.Join(root, "run-filter")
	manifestPath := filepath.Join(runDir, "dataset-manifest.json")
	writeExplorerFixture(t, manifestPath, `{"samples":[
		{"sample_id":"C12_01","polarity":"neg","role":"mock","group":"C12","normalized_id":"C12_01","mzml_path":"/work/neg/C12_01.mzML"},
		{"sample_id":"C13_01","polarity":"neg","role":"label","group":"C13","normalized_id":"C13_01","mzml_path":"/work/neg/C13_01.mzML"},
		{"sample_id":"QC_01","polarity":"neg","role":"qc","group":"QC","normalized_id":"QC_01","mzml_path":"/work/neg/QC_01.mzML"},
		{"sample_id":"BK_01","polarity":"neg","role":"blank","group":"Blank","normalized_id":"BK_01","mzml_path":"/work/neg/BK_01.mzML"}
	]}`)
	samples := []struct {
		Index    int
		Filename string
	}{
		{0, "/work/neg/C12_01.mzML"},
		{1, "/work/neg/C13_01.mzML"},
		{2, "/work/neg/QC_01.mzML"},
	}
	writeFilterConsensus(t, filepath.Join(runDir, "consensus", "neg.tsv"), samples, []map[string]any{
		// passes labeled + no blank (no blank hit) and QC 0.5
		{"rt_cf": 10.0, "mz_cf": 100.0, "intensities": map[int]float64{0: 1000, 2: 500}},
		// heavy-partner-like: present in C13 not C12 -> labeled fraction 1, QC 1; still no blank hit
		{"rt_cf": 10.1, "mz_cf": 101.0, "intensities": map[int]float64{1: 800, 2: 400}},
		// fails labeled fraction (only 1 of C12/QC? QC 0.5, labeled 0) and has blank hit
		{"rt_cf": 20.0, "mz_cf": 200.0, "intensities": map[int]float64{2: 100}},
	})
	writeFilterBlankXML(t, filepath.Join(runDir, "features", "neg", "features", "BK_01.featureXML"),
		`<featureMap><featureList><feature id="b"><position dim="0">20.0</position><position dim="1">200.0</position><intensity>10</intensity></feature></featureList></featureMap>`)
	manager, err := NewManager(Config{DataDir: filepath.Join(root, "data")})
	if err != nil {
		t.Fatal(err)
	}
	run := &Run{ID: "run-filter", ProjectID: "p1", Status: StatusAwaitingReview, CreatedAt: now(), Config: PipelineConfig{Polarity: "neg"}, ManifestPath: manifestPath, RunDir: runDir}
	if err := manager.store.SaveRun(run); err != nil {
		t.Fatal(err)
	}
	if _, _, err := computeQCAssessment(run); err != nil {
		t.Fatal(err)
	}
	preview, err := manager.PreviewQCFilter(run.ID, "neg", "labeled-no-blank")
	if err != nil || preview["available"] != true {
		t.Fatalf("preview failed: %v %v", err, preview)
	}
	previewSummary := preview["summary"].(consensusFilterSummary)
	if previewSummary.Counts.FeaturesIn != 3 || previewSummary.Counts.FeaturesOut != 2 || previewSummary.Counts.DroppedByFilter["labeled_group_fraction"] == 0 {
		t.Fatalf("unexpected preview summary: %+v", previewSummary.Counts)
	}
	if activeConsensusPath(run, "neg") != filepath.Join(runDir, "consensus", "neg.tsv") {
		t.Fatal("raw consensus should be active before applying filter")
	}
	if err := manager.applyQCFilter(run, "neg", map[string]any{"filter": map[string]any{"preset": "labeled-no-blank"}}); err != nil {
		t.Fatal(err)
	}
	filteredPath := filepath.Join(runDir, "qc", "filtered", "neg", "filtered-consensus.tsv")
	if activeConsensusPath(run, "neg") != filteredPath {
		t.Fatalf("filtered consensus should be active: %q", activeConsensusPath(run, "neg"))
	}
	for _, name := range []string{"filtered-consensus.tsv", "filter-audit.csv", "filter-summary.json"} {
		if _, err := os.Stat(filepath.Join(runDir, "qc", "filtered", "neg", name)); err != nil {
			t.Fatalf("missing filter artifact %s: %v", name, err)
		}
	}
	qcView, err := manager.GetQCAssessment(run.ID)
	if err != nil || qcView["filtered"] == nil {
		t.Fatalf("QC view should expose applied filter summary: %v %v", err, qcView)
	}
	filteredMap := qcView["filtered"].(map[string]any)
	if filteredMap["neg"].(map[string]any)["preset"] != "labeled-no-blank" {
		t.Fatalf("unexpected filtered summary in QC view: %v", filteredMap)
	}
	req, err := workflowIsotopeRequest(run, nil, "neg")
	if err != nil || req["consensus"] != filteredPath {
		t.Fatalf("isotope request should use filtered consensus: %v %v", err, req)
	}
	req, err = workflowMirrorRequest(run, nil, "neg")
	if err != nil || req["consensus"] != filteredPath {
		t.Fatalf("mirror request should use filtered consensus: %v %v", err, req)
	}
	req, err = manager.workflowNetworkRequest(run, nil, "neg")
	if err != nil || req["consensus"] != filteredPath {
		t.Fatalf("network request should use filtered consensus: %v %v", err, req)
	}
	req, err = workflowLibraryRequest(run, map[string]any{"spectra": "/tmp/spec.tsv"}, "neg")
	if err != nil || req["consensus"] != filteredPath {
		t.Fatalf("library request should use filtered consensus: %v %v", err, req)
	}
	// Feature Explorer now reads the active filtered consensus.
	explorer, err := manager.RunFeatureExplorer(run.ID, FeatureExplorerFilter{Polarity: "neg"})
	if err != nil || explorer["available"] != true {
		t.Fatalf("feature explorer on filtered run failed: %v %v", err, explorer)
	}
	if total := explorer["summary"].(FeatureExplorerSummary).TotalFeatures; total != 2 {
		t.Fatalf("feature explorer should show 2 filtered features, got %d", total)
	}
	// full/no-op must not create artifacts.
	runNoFilterDir := filepath.Join(root, "run-no-filter")
	writeFilterConsensus(t, filepath.Join(runNoFilterDir, "consensus", "neg.tsv"), samples, []map[string]any{
		{"rt_cf": 10.0, "mz_cf": 100.0, "intensities": map[int]float64{0: 1000, 2: 500}},
	})
	runNoFilter := &Run{ID: "run-no-filter", ProjectID: "p1", Status: StatusAwaitingReview, CreatedAt: now(), Config: PipelineConfig{Polarity: "neg"}, ManifestPath: manifestPath, RunDir: runNoFilterDir}
	if err := manager.store.SaveRun(runNoFilter); err != nil {
		t.Fatal(err)
	}
	if err := manager.applyQCFilter(runNoFilter, "neg", map[string]any{"filter": map[string]any{"preset": "full"}}); err != nil {
		t.Fatal(err)
	}
	if activeConsensusPath(runNoFilter, "neg") != filepath.Join(runNoFilterDir, "consensus", "neg.tsv") {
		t.Fatal("full preset must not activate a filtered consensus")
	}
}
