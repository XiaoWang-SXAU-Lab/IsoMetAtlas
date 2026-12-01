package jobs

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type datasetManifest struct {
	WorkDir string `json:"work_dir"`
	Samples []struct {
		SampleID     string `json:"sample_id"`
		Polarity     string `json:"polarity"`
		NormalizedID string `json:"normalized_id"`
		MzMLPath     string `json:"mzml_path"`
		MzMLRel      string `json:"mzml_rel"`
	} `json:"samples"`
}

type openmsStep struct {
	SampleID   string
	OutputPath string
	Spec       ExecSpec
}

type openmsSpec struct {
	WorkRoot   string
	OutputRel  string
	OutputRoot string
	Summary    string
	Image      string
	Params     map[string]float64
	Workers    int
	Threads    int
	Steps      []openmsStep
	Artifacts  []string
}

func buildFeatureFinder(req map[string]any, dockerBin string) (openmsSpec, error) {
	manifestPath, err := stringParam(req, "manifest", true, "")
	if err != nil {
		return openmsSpec{}, err
	}
	workRoot, err := stringParam(req, "work_root", true, "")
	if err != nil {
		return openmsSpec{}, err
	}
	outputRel, err := stringParam(req, "output_rel", true, "")
	if err != nil {
		return openmsSpec{}, err
	}
	image, err := stringParam(req, "image", true, "")
	if err != nil {
		return openmsSpec{}, err
	}
	polarity, err := stringParam(req, "polarity", false, "both")
	if err != nil {
		return openmsSpec{}, err
	}
	if err := validatePolarity(polarity); err != nil {
		return openmsSpec{}, err
	}
	workers, err := intParam(req, "workers", 4)
	if err != nil {
		return openmsSpec{}, err
	}
	threads, err := intParam(req, "threads", 2)
	if err != nil {
		return openmsSpec{}, err
	}
	if workers < 1 {
		return openmsSpec{}, fmt.Errorf("workers must be >= 1")
	}
	if threads < 1 {
		return openmsSpec{}, fmt.Errorf("threads must be >= 1")
	}

	paramsReq, err := paramsMap(req, "params")
	if err != nil {
		return openmsSpec{}, err
	}
	noise, err := floatParam(paramsReq, "noise_threshold_int", 500.0)
	if err != nil {
		return openmsSpec{}, err
	}
	ppm, err := floatParam(paramsReq, "mass_error_ppm", 10.0)
	if err != nil {
		return openmsSpec{}, err
	}
	fwhm, err := floatParam(paramsReq, "chrom_fwhm", 5.0)
	if err != nil {
		return openmsSpec{}, err
	}
	snr, err := floatParam(paramsReq, "chrom_peak_snr", 3.0)
	if err != nil {
		return openmsSpec{}, err
	}

	data, err := os.ReadFile(manifestPath)
	if err != nil {
		return openmsSpec{}, fmt.Errorf("read manifest: %w", err)
	}
	var manifest datasetManifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		return openmsSpec{}, fmt.Errorf("parse manifest: %w", err)
	}

	workRootAbs, err := filepath.Abs(workRoot)
	if err != nil {
		return openmsSpec{}, fmt.Errorf("resolve work root: %w", err)
	}
	outputRel = filepath.Clean(outputRel)
	if filepath.IsAbs(outputRel) || outputRel == ".." || strings.HasPrefix(outputRel, ".."+string(filepath.Separator)) {
		return openmsSpec{}, fmt.Errorf("output_rel must be a relative path inside work_root")
	}
	outputRoot := filepath.Join(workRootAbs, outputRel)
	if entries, err := os.ReadDir(outputRoot); err == nil && len(entries) > 0 {
		return openmsSpec{}, fmt.Errorf("output directory exists and is not empty: %s", outputRoot)
	}

	var steps []openmsStep
	for _, sample := range manifest.Samples {
		if polarity != "both" && sample.Polarity != polarity {
			continue
		}
		if sample.NormalizedID == "" || sample.SampleID == "" {
			return openmsSpec{}, fmt.Errorf("manifest sample is missing sample_id or normalized_id")
		}
		mzmlRel := sample.MzMLRel
		if mzmlRel == "" {
			if sample.MzMLPath == "" {
				return openmsSpec{}, fmt.Errorf("sample %s has neither mzml_rel nor mzml_path", sample.SampleID)
			}
			rel, err := filepath.Rel(workRootAbs, sample.MzMLPath)
			if err != nil {
				return openmsSpec{}, fmt.Errorf("resolve mzML path for %s: %w", sample.SampleID, err)
			}
			mzmlRel = rel
		}
		mzmlRel = filepath.ToSlash(filepath.Clean(mzmlRel))
		if strings.HasPrefix(mzmlRel, "../") || filepath.IsAbs(mzmlRel) {
			return openmsSpec{}, fmt.Errorf("mzml_rel for %s escapes work_root", sample.SampleID)
		}
		outRel := filepath.ToSlash(filepath.Join(outputRel, sample.Polarity, "features", sample.NormalizedID+".featureXML"))
		outAbs := filepath.Join(workRootAbs, filepath.FromSlash(outRel))

		args := []string{
			"run", "--rm",
			"-v", filepath.ToSlash(workRootAbs) + ":/work",
			image,
			"FeatureFinderMetabo",
			"-in", "/work/" + mzmlRel,
			"-out", "/work/" + outRel,
			"-threads", strconv.Itoa(threads),
			"-algorithm:common:noise_threshold_int", strconv.FormatFloat(noise, 'f', -1, 64),
			"-algorithm:mtd:mass_error_ppm", strconv.FormatFloat(ppm, 'f', -1, 64),
			"-algorithm:common:chrom_fwhm", strconv.FormatFloat(fwhm, 'f', -1, 64),
			"-algorithm:common:chrom_peak_snr", strconv.FormatFloat(snr, 'f', -1, 64),
		}
		steps = append(steps, openmsStep{
			SampleID:   sample.SampleID,
			OutputPath: outAbs,
			Spec: ExecSpec{
				Name: dockerBin,
				Args: args,
			},
		})
	}
	if len(steps) == 0 {
		return openmsSpec{}, fmt.Errorf("no samples selected from manifest")
	}

	return openmsSpec{
		WorkRoot:   workRootAbs,
		OutputRel:  outputRel,
		OutputRoot: outputRoot,
		Summary:    filepath.Join(outputRoot, "job-summary.json"),
		Image:      image,
		Params: map[string]float64{
			"noise_threshold_int": noise,
			"mass_error_ppm":      ppm,
			"chrom_fwhm":          fwhm,
			"chrom_peak_snr":      snr,
		},
		Workers: workers,
		Threads: threads,
		Steps:   steps,
		Artifacts: []string{
			outputRoot,
			filepath.Join(outputRoot, "job-summary.json"),
		},
	}, nil
}
