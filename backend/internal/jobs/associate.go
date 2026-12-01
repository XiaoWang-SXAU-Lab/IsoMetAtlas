package jobs

import (
	"fmt"
	"path/filepath"
	"strconv"
)

type associateSpec struct {
	Exec      ExecSpec
	RunDir    string
	Artifacts []string
}

func buildAssociateBatch(req map[string]any, engineBin string) (associateSpec, error) {
	if engineBin == "" {
		return associateSpec{}, fmt.Errorf("engine binary is not configured")
	}
	manifest, err := stringParam(req, "manifest", true, "")
	if err != nil {
		return associateSpec{}, err
	}
	featuresRoot, err := stringParam(req, "features_root", true, "")
	if err != nil {
		return associateSpec{}, err
	}
	outDir, err := stringParam(req, "out_dir", true, "")
	if err != nil {
		return associateSpec{}, err
	}
	polarity, err := stringParam(req, "polarity", false, "both")
	if err != nil {
		return associateSpec{}, err
	}
	if err := validatePolarity(polarity); err != nil {
		return associateSpec{}, err
	}
	featuresTemplate, err := stringParam(
		req,
		"features_template",
		false,
		"{polarity}/features/{normalized_id}.featureXML",
	)
	if err != nil {
		return associateSpec{}, err
	}
	mzTol, err := floatParam(req, "mz_tol_ppm", 10.0)
	if err != nil {
		return associateSpec{}, err
	}
	rtTol, err := floatParam(req, "rt_tol_seconds", 30.0)
	if err != nil {
		return associateSpec{}, err
	}
	workers, err := intParam(req, "workers", 0)
	if err != nil {
		return associateSpec{}, err
	}
	onlyBest, err := boolParam(req, "only_best", false)
	if err != nil {
		return associateSpec{}, err
	}
	ignoreCharge, err := boolParam(req, "ignore_charge", false)
	if err != nil {
		return associateSpec{}, err
	}
	parquet, err := boolParam(req, "parquet", true)
	if err != nil {
		return associateSpec{}, err
	}

	args := []string{
		"associate-batch",
		"--manifest", manifest,
		"--features-root", featuresRoot,
		"--out-dir", outDir,
		"--features-template", featuresTemplate,
		"--mz-tol-ppm", strconv.FormatFloat(mzTol, 'f', -1, 64),
		"--rt-tol-seconds", strconv.FormatFloat(rtTol, 'f', -1, 64),
		"--polarity", polarity,
		"--workers", strconv.Itoa(workers),
	}
	if onlyBest {
		args = append(args, "--only-best")
	}
	if ignoreCharge {
		args = append(args, "--ignore-charge")
	}
	if !parquet {
		args = append(args, "--no-parquet")
	}
	if v, ok := req["max_samples"]; ok && v != nil {
		maxSamples, err := intParam(req, "max_samples", 0)
		if err != nil {
			return associateSpec{}, err
		}
		args = append(args, "--max-samples", strconv.Itoa(maxSamples))
	}
	if v, ok := req["samples"]; ok && v != nil {
		list, ok := v.([]any)
		if !ok {
			return associateSpec{}, fmt.Errorf(`parameter "samples" must be an array of strings`)
		}
		var joined string
		for i, item := range list {
			s, ok := item.(string)
			if !ok || s == "" {
				return associateSpec{}, fmt.Errorf(`parameter "samples" must be an array of strings`)
			}
			if i > 0 {
				joined += ","
			}
			joined += s
		}
		if joined != "" {
			args = append(args, "--sample", joined)
		}
	}

	cleanOut := filepath.Clean(outDir)
	return associateSpec{
		Exec: ExecSpec{
			Name: engineBin,
			Args: args,
			Dir:  "",
		},
		RunDir: cleanOut,
		Artifacts: []string{
			filepath.Join(cleanOut, "batch-summary.json"),
			filepath.Join(cleanOut, "batch-summary-samples.csv"),
			filepath.Join(cleanOut, "STATUS"),
			filepath.Join(cleanOut, "assignments"),
		},
	}, nil
}
