package jobs

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBuildOpenMSConsensusDockerAndBlankExclusion(t *testing.T) {
	dir := t.TempDir()
	workRoot := filepath.Join(dir, "project")
	mzmlDir := filepath.Join(workRoot, "mzml", "neg")
	featuresDir := filepath.Join(workRoot, "runs", "run-1", "features", "neg", "features")
	for _, d := range []string{mzmlDir, featuresDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	manifest := map[string]any{
		"work_dir": workRoot,
		"samples": []map[string]any{
			{"sample_id": "neg:QC_01", "polarity": "neg", "role": "qc", "normalized_id": "QC_01", "mzml_rel": "mzml/neg/QC_01.mzML"},
			{"sample_id": "neg:C12_01", "polarity": "neg", "role": "mock", "normalized_id": "C12_01", "mzml_rel": "mzml/neg/C12_01.mzML"},
			{"sample_id": "neg:BK_01", "polarity": "neg", "role": "blank", "normalized_id": "BK_01", "mzml_rel": "mzml/neg/BK_01.mzML"},
			{"sample_id": "pos:QC_02", "polarity": "pos", "role": "qc", "normalized_id": "QC_02", "mzml_rel": "mzml/pos/QC_02.mzML"},
		},
	}
	manifestPath := filepath.Join(dir, "manifest.json")
	writeJSONFile(t, manifestPath, manifest)
	for _, name := range []string{"QC_01.featureXML", "C12_01.featureXML", "BK_01.featureXML"} {
		if err := os.WriteFile(filepath.Join(featuresDir, name), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	spec, err := buildOpenMSConsensus(map[string]any{
		"manifest":      manifestPath,
		"work_root":     workRoot,
		"features_root": "runs/run-1/features",
		"output_rel":    "runs/run-1/consensus",
		"polarity":      "neg",
		"threads":       float64(3),
		"image":         "openms:test",
	}, "docker", "")
	if err != nil {
		t.Fatal(err)
	}
	if spec.Native || len(spec.Plans) != 1 {
		t.Fatalf("unexpected spec: %+v", spec)
	}
	plan := spec.Plans[0]
	if plan.Polarity != "neg" || len(plan.Inputs) != 2 {
		t.Fatalf("blank must be excluded and only neg samples selected: %+v", plan)
	}
	for _, in := range plan.Inputs {
		if strings.Contains(in, "BK_01") {
			t.Fatalf("blank featureXML leaked into consensus: %s", in)
		}
	}
	linkArgs := strings.Join(plan.Link.Args, " ")
	for _, want := range []string{"FeatureLinkerUnlabeledKD", "-in /work/runs/run-1/features/neg/features/QC_01.featureXML", "/work/runs/run-1/features/neg/features/C12_01.featureXML", "-out /work/runs/run-1/consensus/neg.consensusXML", "-threads 3"} {
		if !strings.Contains(linkArgs, want) {
			t.Errorf("link args missing %q: %s", want, linkArgs)
		}
	}
	exportArgs := strings.Join(plan.Export.Args, " ")
	for _, want := range []string{"TextExporter", "-in /work/runs/run-1/consensus/neg.consensusXML", "-out /work/runs/run-1/consensus/neg.tsv"} {
		if !strings.Contains(exportArgs, want) {
			t.Errorf("export args missing %q: %s", want, exportArgs)
		}
	}
}

func TestBuildOpenMSConsensusNative(t *testing.T) {
	dir := t.TempDir()
	openmsRoot := fakeOpenMS(t, dir)
	workRoot := filepath.Join(dir, "project")
	featuresDir := filepath.Join(workRoot, "runs", "run-1", "features", "neg", "features")
	if err := os.MkdirAll(featuresDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"QC_01.featureXML", "C12_01.featureXML"} {
		if err := os.WriteFile(filepath.Join(featuresDir, name), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	manifestPath := filepath.Join(dir, "manifest.json")
	writeJSONFile(t, manifestPath, map[string]any{
		"samples": []map[string]any{
			{"sample_id": "neg:QC_01", "polarity": "neg", "role": "qc", "normalized_id": "QC_01"},
			{"sample_id": "neg:C12_01", "polarity": "neg", "role": "mock", "normalized_id": "C12_01"},
		},
	})
	spec, err := buildOpenMSConsensus(map[string]any{
		"manifest":      manifestPath,
		"work_root":     workRoot,
		"features_root": "runs/run-1/features",
		"output_rel":    "runs/run-1/consensus",
		"polarity":      "neg",
		"threads":       float64(2),
	}, "docker", openmsRoot)
	if err != nil {
		t.Fatal(err)
	}
	if !spec.Native || spec.Image != "" {
		t.Fatalf("expected native spec without image: %+v", spec)
	}
	if !strings.HasSuffix(spec.Plans[0].Link.Name, filepath.Join("bin", "FeatureLinkerUnlabeledKD")) {
		t.Fatalf("unexpected native link tool: %s", spec.Plans[0].Link.Name)
	}
	args := strings.Join(spec.Plans[0].Link.Args, " ")
	if strings.Contains(args, "/work/") || strings.Contains(args, "docker") {
		t.Fatalf("native args should use host paths: %s", args)
	}
	if len(spec.Plans[0].Link.Env) != 1 || !strings.HasPrefix(spec.Plans[0].Link.Env[0], "OPENMS_DATA_PATH=") {
		t.Fatalf("missing OpenMS data env: %v", spec.Plans[0].Link.Env)
	}
}

func TestBuildOpenMSConsensusRejectsMissingFeatureXML(t *testing.T) {
	dir := t.TempDir()
	workRoot := filepath.Join(dir, "project")
	if err := os.MkdirAll(workRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	manifestPath := filepath.Join(dir, "manifest.json")
	writeJSONFile(t, manifestPath, map[string]any{
		"samples": []map[string]any{
			{"sample_id": "neg:QC_01", "polarity": "neg", "role": "qc", "normalized_id": "QC_01"},
		},
	})
	_, err := buildOpenMSConsensus(map[string]any{
		"manifest":      manifestPath,
		"work_root":     workRoot,
		"features_root": "runs/run-1/features",
		"output_rel":    "runs/run-1/consensus",
		"polarity":      "neg",
		"image":         "openms:test",
	}, "docker", "")
	if err == nil || !strings.Contains(err.Error(), "featureXML") {
		t.Fatalf("expected missing featureXML error, got %v", err)
	}
}

func writeJSONFile(t *testing.T, path string, value any) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}
