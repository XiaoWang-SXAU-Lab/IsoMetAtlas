package jobs

import (
	"strings"
	"testing"
)

func TestBuildLibraryMatchJob(t *testing.T) {
	spec, err := buildLibraryMatchJob(map[string]any{
		"consensus":                 "run/consensus/neg.tsv",
		"spectra":                   "libraries/mona/library-spectra.tsv",
		"compounds":                 "libraries/kegg/library-compounds.tsv",
		"assignments_dir":           "run/associate/assignments",
		"work_root":                 "project",
		"out_dir":                   "run/library/neg",
		"polarity":                  "neg",
		"precursor_tol_ppm":         float64(8),
		"min_cosine":                float64(0.6),
		"top_candidates":            float64(7),
		"include_predicted":         true,
		"include_no_ms2":            true,
		"assignment_rt_tol_seconds": float64(2.5),
		"rt_model":                  "releases/rel-1/rt-model.tsv",
	}, "imat-engine")
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(spec.Exec.Args, " ")
	for _, want := range []string{
		"library-match",
		"--consensus run/consensus/neg.tsv",
		"--spectra libraries/mona/library-spectra.tsv",
		"--compounds libraries/kegg/library-compounds.tsv",
		"--assignments-dir run/associate/assignments",
		"--work-root project",
		"--out-dir run/library/neg",
		"--polarity neg",
		"--precursor-tol-ppm 8",
		"--min-cosine 0.6",
		"--top-candidates 7",
		"--include-predicted",
		"--include-no-ms2",
		"--assignment-rt-tol-seconds 2.5",
		"--rt-model releases/rel-1/rt-model.tsv",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("args missing %q: %s", want, joined)
		}
	}
	if len(spec.Artifacts) != 4 || spec.RunDir != "run/library/neg" {
		t.Fatalf("unexpected artifacts/run dir: %+v", spec)
	}
}

func TestBuildLibraryMatchRejectsBadThresholds(t *testing.T) {
	cases := []map[string]any{
		{"consensus": "c.tsv", "spectra": "l.tsv", "out_dir": "out", "min_cosine": float64(1.5)},
		{"consensus": "c.tsv", "spectra": "l.tsv", "out_dir": "out", "precursor_tol_ppm": float64(0)},
		{"consensus": "c.tsv", "spectra": "l.tsv", "out_dir": "out", "top_peaks": float64(2)},
		{"consensus": "c.tsv", "spectra": "l.tsv", "out_dir": "out", "polarity": "sideways"},
	}
	for i, req := range cases {
		if _, err := buildLibraryMatchJob(req, "imat-engine"); err == nil {
			t.Errorf("case %d: expected validation error", i)
		}
	}
}
