package jobs

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBuildAssociateBatch(t *testing.T) {
	spec, err := buildAssociateBatch(map[string]any{
		"manifest":      "work/full-c18/dataset-manifest.json",
		"features_root": "work/full-c18/baseline/baseline-both-002",
		"out_dir":       "work/full-c18/engine-batch-api-001",
		"polarity":      "both",
		"workers":       float64(8),
		"parquet":       true,
	}, "imat-engine.exe")
	if err != nil {
		t.Fatal(err)
	}
	if spec.Exec.Name != "imat-engine.exe" {
		t.Fatalf("unexpected binary: %s", spec.Exec.Name)
	}
	joined := strings.Join(spec.Exec.Args, " ")
	for _, want := range []string{"associate-batch", "--manifest", "--out-dir", "--polarity both", "--workers 8"} {
		if !strings.Contains(joined, want) {
			t.Errorf("args missing %q: %s", want, joined)
		}
	}
	if strings.Contains(joined, "--no-parquet") {
		t.Errorf("did not expect --no-parquet: %s", joined)
	}
}

func TestBuildFeatureFinder(t *testing.T) {
	dir := t.TempDir()
	manifestPath := filepath.Join(dir, "dataset-manifest.json")
	manifest := `{"samples":[{"sample_id":"neg:QC_01","polarity":"neg","normalized_id":"QC_01","mzml_rel":"mzml/neg/QC_01.mzML"}]}`
	if err := os.WriteFile(manifestPath, []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	spec, err := buildFeatureFinder(map[string]any{
		"manifest":   manifestPath,
		"work_root":  dir,
		"output_rel": "baseline/api-test",
		"image":      "quay.io/biocontainers/openms:3.6.0--hc52dbad_0",
		"polarity":   "neg",
		"workers":    float64(2),
		"params": map[string]any{
			"noise_threshold_int": float64(30000),
			"mass_error_ppm":      float64(10),
			"chrom_fwhm":          float64(5),
			"chrom_peak_snr":      float64(3),
		},
	}, "docker", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(spec.Steps) != 1 {
		t.Fatalf("expected one step, got %d", len(spec.Steps))
	}
	step := spec.Steps[0]
	if step.SampleID != "neg:QC_01" {
		t.Fatalf("unexpected sample: %s", step.SampleID)
	}
	if !strings.HasSuffix(filepath.ToSlash(step.OutputPath), "baseline/api-test/neg/features/QC_01.featureXML") {
		t.Fatalf("unexpected output path: %s", step.OutputPath)
	}
	joined := strings.Join(step.Spec.Args, " ")
	for _, want := range []string{"--rm", "/work/mzml/neg/QC_01.mzML", "noise_threshold_int 30000"} {
		if !strings.Contains(joined, want) {
			t.Errorf("args missing %q: %s", want, joined)
		}
	}
}

func TestBuildFeatureFinderNative(t *testing.T) {
	dir := t.TempDir()
	manifestPath := filepath.Join(dir, "dataset-manifest.json")
	manifest := `{"samples":[{"sample_id":"neg:QC_01","polarity":"neg","normalized_id":"QC_01","mzml_rel":"mzml/neg/QC_01.mzML"}]}`
	if err := os.WriteFile(manifestPath, []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	openmsRoot := filepath.Join(dir, "openms")
	tool := filepath.Join(openmsRoot, "bin", "FeatureFinderMetabo")
	if err := os.MkdirAll(filepath.Dir(tool), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(tool, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	spec, err := buildFeatureFinder(map[string]any{
		"manifest":   manifestPath,
		"work_root":  dir,
		"output_rel": "native/run-001",
		"polarity":   "neg",
		"workers":    float64(1),
		"threads":    float64(2),
	}, "docker", openmsRoot)
	if err != nil {
		t.Fatal(err)
	}
	if !spec.Native {
		t.Fatal("expected native mode")
	}
	if spec.Image != "" {
		t.Fatalf("native mode should not carry an image: %q", spec.Image)
	}
	if len(spec.Steps) != 1 {
		t.Fatalf("expected one step, got %d", len(spec.Steps))
	}
	step := spec.Steps[0]
	if !strings.HasSuffix(filepath.ToSlash(step.Spec.Name), "/openms/bin/FeatureFinderMetabo") {
		t.Fatalf("unexpected native tool: %s", step.Spec.Name)
	}
	joined := strings.Join(step.Spec.Args, " ")
	for _, want := range []string{"-in ", "mzml/neg/QC_01.mzML", "-out ", step.OutputPath} {
		if !strings.Contains(joined, want) {
			t.Errorf("args missing %q: %s", want, joined)
		}
	}
	if strings.Contains(joined, "run --rm") || strings.Contains(joined, "/work/") {
		t.Errorf("native args should not contain docker mount syntax: %s", joined)
	}
	if len(step.Spec.Env) != 1 || !strings.HasPrefix(step.Spec.Env[0], "OPENMS_DATA_PATH=") {
		t.Fatalf("unexpected native env: %v", step.Spec.Env)
	}
}

func TestBuildFeatureFinderNativeRequiresBinary(t *testing.T) {
	dir := t.TempDir()
	manifestPath := filepath.Join(dir, "dataset-manifest.json")
	manifest := `{"samples":[{"sample_id":"neg:QC_01","polarity":"neg","normalized_id":"QC_01","mzml_rel":"mzml/neg/QC_01.mzML"}]}`
	if err := os.WriteFile(manifestPath, []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := buildFeatureFinder(map[string]any{
		"manifest":   manifestPath,
		"work_root":  dir,
		"output_rel": "native/run-001",
	}, "docker", filepath.Join(dir, "missing-openms")); err == nil {
		t.Fatal("expected missing native OpenMS binary error")
	}
}

func TestBuildFeatureFinderRejectsEscape(t *testing.T) {
	dir := t.TempDir()
	manifestPath := filepath.Join(dir, "dataset-manifest.json")
	manifest := `{"samples":[{"sample_id":"neg:QC_01","polarity":"neg","normalized_id":"QC_01","mzml_rel":"mzml/neg/QC_01.mzML"}]}`
	if err := os.WriteFile(manifestPath, []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, outputRel := range []string{"../outside", `..\outside`, `C:\outside`, "/outside"} {
		_, err := buildFeatureFinder(map[string]any{
			"manifest":   manifestPath,
			"work_root":  dir,
			"output_rel": outputRel,
			"image":      "openms",
		}, "docker", "")
		if err == nil {
			t.Errorf("expected path escape error for output_rel %q", outputRel)
		}
	}
}

func TestBuildFeatureFinderRejectsManifestFieldEscape(t *testing.T) {
	for name, manifest := range map[string]string{
		"polarity":           `{"samples":[{"sample_id":"neg:QC_01","polarity":"../neg","normalized_id":"QC_01","mzml_rel":"mzml/neg/QC_01.mzML"}]}`,
		"normalized_id":      `{"samples":[{"sample_id":"neg:QC_01","polarity":"neg","normalized_id":"../../QC_01","mzml_rel":"mzml/neg/QC_01.mzML"}]}`,
		"mzml_parent":        `{"samples":[{"sample_id":"neg:QC_01","polarity":"neg","normalized_id":"QC_01","mzml_rel":".."}]}`,
		"mzml_escape":        `{"samples":[{"sample_id":"neg:QC_01","polarity":"neg","normalized_id":"QC_01","mzml_rel":"../../QC_01.mzML"}]}`,
		"mzml_drive":         `{"samples":[{"sample_id":"neg:QC_01","polarity":"neg","normalized_id":"QC_01","mzml_rel":"C:\\data\\QC_01.mzML"}]}`,
		"duplicate_out":      `{"samples":[{"sample_id":"neg:A","polarity":"neg","normalized_id":"QC_01","mzml_rel":"a.mzML"},{"sample_id":"neg:B","polarity":"neg","normalized_id":"QC_01","mzml_rel":"b.mzML"}]}`,
		"duplicate_out_case": `{"samples":[{"sample_id":"neg:A","polarity":"neg","normalized_id":"QC_01","mzml_rel":"a.mzML"},{"sample_id":"neg:B","polarity":"neg","normalized_id":"qc_01","mzml_rel":"b.mzML"}]}`,
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			manifestPath := filepath.Join(dir, "dataset-manifest.json")
			if err := os.WriteFile(manifestPath, []byte(manifest), 0o644); err != nil {
				t.Fatal(err)
			}
			_, err := buildFeatureFinder(map[string]any{
				"manifest":   manifestPath,
				"work_root":  dir,
				"output_rel": "run-001",
				"image":      "openms",
				"polarity":   "both",
			}, "docker", "")
			if err == nil {
				t.Fatal("expected validation error")
			}
		})
	}
}
