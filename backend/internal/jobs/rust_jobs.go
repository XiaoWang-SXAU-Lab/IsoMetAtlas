package jobs

import (
	"fmt"
	"math"
	"path/filepath"
	"strconv"
)

type rustJobSpec struct {
	Exec      ExecSpec
	RunDir    string
	Artifacts []string
}

func buildIsotopeJob(req map[string]any, engineBin string) (rustJobSpec, error) {
	if engineBin == "" {
		return rustJobSpec{}, fmt.Errorf("engine binary is not configured")
	}
	consensus, err := stringParam(req, "consensus", true, "")
	if err != nil {
		return rustJobSpec{}, err
	}
	outDir, err := stringParam(req, "out_dir", true, "")
	if err != nil {
		return rustJobSpec{}, err
	}
	mzTol, err := floatParam(req, "mz_tol_ppm", 10.0)
	if err != nil {
		return rustJobSpec{}, err
	}
	rtTol, err := floatParam(req, "rt_tol_seconds", 3.0)
	if err != nil {
		return rustJobSpec{}, err
	}
	maxIsotope, err := intParam(req, "max_isotope_shift", 3)
	if err != nil {
		return rustJobSpec{}, err
	}
	maxLabel, err := intParam(req, "max_label_shift", 20)
	if err != nil {
		return rustJobSpec{}, err
	}
	minGroupFraction, err := floatParam(req, "min_group_fraction", 0.2)
	if err != nil {
		return rustJobSpec{}, err
	}
	minEnrichment, err := floatParam(req, "min_enrichment", 1.5)
	if err != nil {
		return rustJobSpec{}, err
	}
	maxOtherFraction, err := floatParam(req, "max_other_group_fraction", 0.5)
	if err != nil {
		return rustJobSpec{}, err
	}
	maxCandidates, err := intParam(req, "max_candidates_per_light", 10)
	if err != nil {
		return rustJobSpec{}, err
	}
	if mzTol <= 0 || rtTol < 0 || maxIsotope < 1 || maxLabel < 1 ||
		minGroupFraction < 0 || minGroupFraction > 1 ||
		maxOtherFraction < 0 || maxOtherFraction > 1 ||
		minEnrichment <= 0 || maxCandidates < 1 {
		return rustJobSpec{}, fmt.Errorf("invalid isotope pairing parameters")
	}

	args := []string{
		"isotope",
		"--consensus", consensus,
		"--out-dir", outDir,
		"--mz-tol-ppm", strconv.FormatFloat(mzTol, 'f', -1, 64),
		"--rt-tol-seconds", strconv.FormatFloat(rtTol, 'f', -1, 64),
		"--max-isotope-shift", strconv.Itoa(maxIsotope),
		"--max-label-shift", strconv.Itoa(maxLabel),
		"--min-group-fraction", strconv.FormatFloat(minGroupFraction, 'f', -1, 64),
		"--min-enrichment", strconv.FormatFloat(minEnrichment, 'f', -1, 64),
		"--max-other-group-fraction", strconv.FormatFloat(maxOtherFraction, 'f', -1, 64),
		"--max-candidates-per-light", strconv.Itoa(maxCandidates),
	}
	cleanOut := filepath.Clean(outDir)
	return rustJobSpec{
		Exec:   ExecSpec{Name: engineBin, Args: args},
		RunDir: cleanOut,
		Artifacts: []string{
			filepath.Join(cleanOut, "isotopes.csv"),
			filepath.Join(cleanOut, "light-heavy-pairs.csv"),
			filepath.Join(cleanOut, "light-heavy-pairs-clean.csv"),
			filepath.Join(cleanOut, "isotope-summary.json"),
		},
	}, nil
}

func buildFeatureNetworkJob(req map[string]any, engineBin string) (rustJobSpec, error) {
	if engineBin == "" {
		return rustJobSpec{}, fmt.Errorf("engine binary is not configured")
	}
	consensus, err := stringParam(req, "consensus", true, "")
	if err != nil {
		return rustJobSpec{}, err
	}
	outDir, err := stringParam(req, "out_dir", true, "")
	if err != nil {
		return rustJobSpec{}, err
	}
	adducts, err := stringParam(req, "adducts", false, "configs/relations/adducts-negative.csv")
	if err != nil {
		return rustJobSpec{}, err
	}
	losses, err := stringParam(req, "losses", false, "configs/relations/neutral-losses.csv")
	if err != nil {
		return rustJobSpec{}, err
	}
	mzTol, err := floatParam(req, "mz_tol_ppm", 5.0)
	if err != nil {
		return rustJobSpec{}, err
	}
	rtTol, err := floatParam(req, "rt_tol_seconds", 3.0)
	if err != nil {
		return rustJobSpec{}, err
	}
	maxIsotope, err := intParam(req, "isotope_max_shift", 3)
	if err != nil {
		return rustJobSpec{}, err
	}
	minShared, err := intParam(req, "min_shared_samples", 3)
	if err != nil {
		return rustJobSpec{}, err
	}
	minCorrelation, err := floatParam(req, "min_correlation", 0.75)
	if err != nil {
		return rustJobSpec{}, err
	}
	strongCorrelation, err := floatParam(req, "strong_correlation", 0.90)
	if err != nil {
		return rustJobSpec{}, err
	}
	recurrentPPM, err := floatParam(req, "recurrent_mz_tol_ppm", 5.0)
	if err != nil {
		return rustJobSpec{}, err
	}
	recurrentGap, err := floatParam(req, "recurrent_rt_gap_seconds", 6.0)
	if err != nil {
		return rustJobSpec{}, err
	}
	if !finite(mzTol) || !finite(rtTol) || !finite(minCorrelation) ||
		!finite(strongCorrelation) || !finite(recurrentPPM) || !finite(recurrentGap) ||
		mzTol <= 0 || rtTol < 0 || maxIsotope < 1 || minShared < 1 ||
		minCorrelation < 0 || minCorrelation > 1 ||
		strongCorrelation < 0 || strongCorrelation > 1 ||
		strongCorrelation < minCorrelation ||
		recurrentPPM <= 0 || recurrentGap < 0 {
		return rustJobSpec{}, fmt.Errorf("invalid feature network parameters")
	}

	args := []string{
		"feature-network",
		"--consensus", consensus,
		"--adducts", adducts,
		"--losses", losses,
		"--out-dir", outDir,
		"--mz-tol-ppm", strconv.FormatFloat(mzTol, 'f', -1, 64),
		"--rt-tol-seconds", strconv.FormatFloat(rtTol, 'f', -1, 64),
		"--isotope-max-shift", strconv.Itoa(maxIsotope),
		"--min-shared-samples", strconv.Itoa(minShared),
		"--min-correlation", strconv.FormatFloat(minCorrelation, 'f', -1, 64),
		"--strong-correlation", strconv.FormatFloat(strongCorrelation, 'f', -1, 64),
		"--recurrent-mz-tol-ppm", strconv.FormatFloat(recurrentPPM, 'f', -1, 64),
		"--recurrent-rt-gap-seconds", strconv.FormatFloat(recurrentGap, 'f', -1, 64),
	}
	cleanOut := filepath.Clean(outDir)
	return rustJobSpec{
		Exec:   ExecSpec{Name: engineBin, Args: args},
		RunDir: cleanOut,
		Artifacts: []string{
			filepath.Join(cleanOut, "network-nodes.csv"),
			filepath.Join(cleanOut, "network-edges.csv"),
			filepath.Join(cleanOut, "network-components.csv"),
			filepath.Join(cleanOut, "recurrent-ion-clusters.csv"),
			filepath.Join(cleanOut, "network-summary.json"),
		},
	}, nil
}

func buildMs2MirrorJob(req map[string]any, engineBin string) (rustJobSpec, error) {
	if engineBin == "" {
		return rustJobSpec{}, fmt.Errorf("engine binary is not configured")
	}
	pairs, err := stringParam(req, "pairs", true, "")
	if err != nil {
		return rustJobSpec{}, err
	}
	consensus, err := stringParam(req, "consensus", true, "")
	if err != nil {
		return rustJobSpec{}, err
	}
	assignmentsDir, err := stringParam(req, "assignments_dir", true, "")
	if err != nil {
		return rustJobSpec{}, err
	}
	workRoot, err := stringParam(req, "work_root", true, "")
	if err != nil {
		return rustJobSpec{}, err
	}
	outDir, err := stringParam(req, "out_dir", true, "")
	if err != nil {
		return rustJobSpec{}, err
	}
	mzTol, err := floatParam(req, "mz_tol_ppm", 10.0)
	if err != nil {
		return rustJobSpec{}, err
	}
	rtTol, err := floatParam(req, "rt_tol_seconds", 3.0)
	if err != nil {
		return rustJobSpec{}, err
	}
	peakTol, err := floatParam(req, "peak_tol_ppm", 20.0)
	if err != nil {
		return rustJobSpec{}, err
	}
	minCosine, err := floatParam(req, "min_cosine", 0.5)
	if err != nil {
		return rustJobSpec{}, err
	}
	minMatched, err := floatParam(req, "min_matched_fraction", 0.1)
	if err != nil {
		return rustJobSpec{}, err
	}
	maxScans, err := intParam(req, "max_scans_per_feature", 2)
	if err != nil {
		return rustJobSpec{}, err
	}
	maxLight, err := intParam(req, "max_light_samples", 3)
	if err != nil {
		return rustJobSpec{}, err
	}
	maxHeavy, err := intParam(req, "max_heavy_samples", 3)
	if err != nil {
		return rustJobSpec{}, err
	}
	topPeaks, err := intParam(req, "top_peaks", 100)
	if err != nil {
		return rustJobSpec{}, err
	}
	if mzTol <= 0 || rtTol < 0 || peakTol <= 0 ||
		minCosine < 0 || minCosine > 1 ||
		minMatched < 0 || minMatched > 1 ||
		maxScans < 1 || maxLight < 1 || maxHeavy < 1 || topPeaks < 3 {
		return rustJobSpec{}, fmt.Errorf("invalid MS2 mirror parameters")
	}

	args := []string{
		"ms2-mirror",
		"--pairs", pairs,
		"--consensus", consensus,
		"--assignments-dir", assignmentsDir,
		"--work-root", workRoot,
		"--out-dir", outDir,
		"--mz-tol-ppm", strconv.FormatFloat(mzTol, 'f', -1, 64),
		"--rt-tol-seconds", strconv.FormatFloat(rtTol, 'f', -1, 64),
		"--peak-tol-ppm", strconv.FormatFloat(peakTol, 'f', -1, 64),
		"--min-cosine", strconv.FormatFloat(minCosine, 'f', -1, 64),
		"--min-matched-fraction", strconv.FormatFloat(minMatched, 'f', -1, 64),
		"--max-scans-per-feature", strconv.Itoa(maxScans),
		"--max-light-samples", strconv.Itoa(maxLight),
		"--max-heavy-samples", strconv.Itoa(maxHeavy),
		"--top-peaks", strconv.Itoa(topPeaks),
	}
	cleanOut := filepath.Clean(outDir)
	return rustJobSpec{
		Exec:   ExecSpec{Name: engineBin, Args: args},
		RunDir: cleanOut,
		Artifacts: []string{
			filepath.Join(cleanOut, "light-heavy-pairs-with-ms2.csv"),
			filepath.Join(cleanOut, "light-heavy-pairs-ms2-supported.csv"),
			filepath.Join(cleanOut, "light-heavy-pairs-ms2-ambiguous.csv"),
			filepath.Join(cleanOut, "light-heavy-pairs-ms2-hypothesis-ambiguous.csv"),
			filepath.Join(cleanOut, "ms2-mirror-summary.json"),
		},
	}, nil
}

func finite(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0)
}
