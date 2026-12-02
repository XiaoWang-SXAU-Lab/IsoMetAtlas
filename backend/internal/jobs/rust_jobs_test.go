package jobs

import (
	"strings"
	"testing"
)

func TestBuildIsotopeJob(t *testing.T) {
	spec, err := buildIsotopeJob(map[string]any{
		"consensus":                "work/full-c18/consensus/consensus-neg-002/neg.tsv",
		"out_dir":                  "work/full-c18/isotope-pairing/api-neg-001",
		"mz_tol_ppm":               float64(10),
		"rt_tol_seconds":           float64(3),
		"max_isotope_shift":        float64(3),
		"max_label_shift":          float64(20),
		"min_group_fraction":       float64(0.2),
		"min_enrichment":           float64(1.5),
		"max_other_group_fraction": float64(0.5),
		"max_candidates_per_light": float64(10),
	}, "imat-engine")
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(spec.Exec.Args, " ")
	for _, want := range []string{
		"isotope",
		"--consensus work/full-c18/consensus/consensus-neg-002/neg.tsv",
		"--out-dir work/full-c18/isotope-pairing/api-neg-001",
		"--max-label-shift 20",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("args missing %q: %s", want, joined)
		}
	}
	if len(spec.Artifacts) != 4 {
		t.Fatalf("unexpected artifacts: %v", spec.Artifacts)
	}
}

func TestBuildFeatureNetworkJob(t *testing.T) {
	spec, err := buildFeatureNetworkJob(map[string]any{
		"consensus":                "work/full-c18/consensus/consensus-neg-002/neg.tsv",
		"adducts":                  "configs/relations/adducts-negative.csv",
		"losses":                   "configs/relations/neutral-losses.csv",
		"out_dir":                  "work/full-c18/feature-network/api-neg-001",
		"mz_tol_ppm":               float64(5),
		"rt_tol_seconds":           float64(3),
		"isotope_max_shift":        float64(3),
		"min_shared_samples":       float64(3),
		"min_correlation":          float64(0.75),
		"strong_correlation":       float64(0.90),
		"recurrent_mz_tol_ppm":     float64(5),
		"recurrent_rt_gap_seconds": float64(6),
	}, "imat-engine")
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(spec.Exec.Args, " ")
	for _, want := range []string{
		"feature-network",
		"--consensus work/full-c18/consensus/consensus-neg-002/neg.tsv",
		"--adducts configs/relations/adducts-negative.csv",
		"--out-dir work/full-c18/feature-network/api-neg-001",
		"--strong-correlation 0.9",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("args missing %q: %s", want, joined)
		}
	}
	if len(spec.Artifacts) != 5 {
		t.Fatalf("unexpected artifacts: %v", spec.Artifacts)
	}
}

func TestBuildFeatureNetworkRejectsBadThresholds(t *testing.T) {
	_, err := buildFeatureNetworkJob(map[string]any{
		"consensus":          "consensus.tsv",
		"out_dir":            "out",
		"min_correlation":    float64(0.95),
		"strong_correlation": float64(0.90),
	}, "imat-engine")
	if err == nil {
		t.Fatal("expected invalid correlation error")
	}
}

func TestBuildMs2MirrorJob(t *testing.T) {
	spec, err := buildMs2MirrorJob(map[string]any{
		"pairs":           "work/full-c18/isotope-pairing/neg-002/light-heavy-pairs.csv",
		"consensus":       "work/full-c18/consensus/consensus-neg-002/neg.tsv",
		"assignments_dir": "work/full-c18/engine-batch-baseline-001/assignments",
		"work_root":       "work/full-c18",
		"out_dir":         "work/full-c18/ms2-mirror/api-neg-001",
		"min_cosine":      float64(0.5),
	}, "imat-engine")
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(spec.Exec.Args, " ")
	for _, want := range []string{
		"ms2-mirror",
		"--assignments-dir work/full-c18/engine-batch-baseline-001/assignments",
		"--work-root work/full-c18",
		"--min-cosine 0.5",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("args missing %q: %s", want, joined)
		}
	}
	if len(spec.Artifacts) != 5 {
		t.Fatalf("unexpected artifacts: %v", spec.Artifacts)
	}
}

func TestBuildMs2MirrorRejectsBadThresholds(t *testing.T) {
	_, err := buildMs2MirrorJob(map[string]any{
		"pairs":           "pairs.csv",
		"consensus":       "consensus.tsv",
		"assignments_dir": "assignments",
		"work_root":       "work",
		"out_dir":         "out",
		"min_cosine":      float64(1.5),
	}, "imat-engine")
	if err == nil {
		t.Fatal("expected invalid threshold error")
	}
}
