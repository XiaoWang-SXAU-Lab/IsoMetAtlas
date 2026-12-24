package jobs

import (
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

type datasetManifest struct {
	WorkDir string `json:"work_dir"`
	Samples []struct {
		SampleID     string `json:"sample_id"`
		Polarity     string `json:"polarity"`
		Role         string `json:"role"`
		Group        string `json:"group"`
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
	Native     bool
	OpenMSRoot string
}

func buildFeatureFinder(req map[string]any, dockerBin, openmsRoot string) (openmsSpec, error) {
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
	native := openmsRoot != ""
	var image string
	if !native {
		image, err = stringParam(req, "image", true, "")
		if err != nil {
			return openmsSpec{}, err
		}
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
	workRootReal, err := filepath.EvalSymlinks(workRootAbs)
	if err != nil {
		return openmsSpec{}, fmt.Errorf("resolve work root symlinks: %w", err)
	}
	nativeRootReal := ""
	if native {
		openmsAbs, err := filepath.Abs(openmsRoot)
		if err != nil {
			return openmsSpec{}, fmt.Errorf("resolve OpenMS root: %w", err)
		}
		nativeRootReal, err = filepath.EvalSymlinks(openmsAbs)
		if err != nil {
			return openmsSpec{}, fmt.Errorf("resolve OpenMS root symlinks: %w", err)
		}
		tool := nativeToolPath(nativeRootReal)
		info, err := os.Stat(tool)
		if err != nil {
			return openmsSpec{}, fmt.Errorf("native OpenMS binary: %w", err)
		}
		if !nativeToolExecutable(info) {
			return openmsSpec{}, fmt.Errorf("native OpenMS binary is not executable: %s", tool)
		}
	}
	outputRel, err = cleanRelPath("output_rel", outputRel)
	if err != nil {
		return openmsSpec{}, err
	}
	outputRoot, err := resolveWithin(workRootReal, outputRel)
	if err != nil {
		return openmsSpec{}, fmt.Errorf("resolve output root: %w", err)
	}
	if entries, err := os.ReadDir(outputRoot); err == nil && len(entries) > 0 {
		return openmsSpec{}, fmt.Errorf("output directory exists and is not empty: %s", outputRoot)
	}

	outputs := make(map[string]string)
	var steps []openmsStep
	for _, sample := range manifest.Samples {
		if polarity != "both" && sample.Polarity != polarity {
			continue
		}
		if sample.SampleID == "" {
			return openmsSpec{}, fmt.Errorf("manifest sample is missing sample_id")
		}
		if err := validateRelComponent("normalized_id", sample.NormalizedID); err != nil {
			return openmsSpec{}, fmt.Errorf("sample %s: %w", sample.SampleID, err)
		}
		if err := validateRelComponent("polarity", sample.Polarity); err != nil {
			return openmsSpec{}, fmt.Errorf("sample %s: %w", sample.SampleID, err)
		}
		mzmlRel := sample.MzMLRel
		if mzmlRel == "" {
			if sample.MzMLPath == "" {
				return openmsSpec{}, fmt.Errorf("sample %s has neither mzml_rel nor mzml_path", sample.SampleID)
			}
			base := workRootAbs
			if real, err := filepath.EvalSymlinks(workRootAbs); err == nil {
				base = real
			}
			mzmlPath := sample.MzMLPath
			if real, err := filepath.EvalSymlinks(mzmlPath); err == nil {
				mzmlPath = real
			}
			rel, err := filepath.Rel(base, mzmlPath)
			if err != nil {
				return openmsSpec{}, fmt.Errorf("resolve mzML path for %s: %w", sample.SampleID, err)
			}
			mzmlRel = rel
		}
		mzmlRel, err = cleanRelPath("mzml_rel", mzmlRel)
		if err != nil {
			return openmsSpec{}, fmt.Errorf("sample %s: %w", sample.SampleID, err)
		}
		mzmlHost, err := resolveWithin(workRootReal, mzmlRel)
		if err != nil {
			return openmsSpec{}, fmt.Errorf("sample %s: mzml_rel: %w", sample.SampleID, err)
		}
		outRel := path.Join(outputRel, sample.Polarity, "features", sample.NormalizedID+".featureXML")
		outAbs, err := resolveWithin(workRootReal, outRel)
		if err != nil {
			return openmsSpec{}, fmt.Errorf("sample %s: output path: %w", sample.SampleID, err)
		}
		if !withinRoot(outputRoot, outAbs) {
			return openmsSpec{}, fmt.Errorf("sample %s: output path escapes output root: %s", sample.SampleID, outAbs)
		}
		// Compare resolved host paths case-insensitively: Windows would treat
		// QC_01 and qc_01 (or symlink aliases) as the same output file.
		outKey := strings.ToLower(outAbs)
		if previous, ok := outputs[outKey]; ok {
			return openmsSpec{}, fmt.Errorf(
				"samples %s and %s map to the same output path %s",
				previous, sample.SampleID, outAbs,
			)
		}
		outputs[outKey] = sample.SampleID

		var stepSpec ExecSpec
		if native {
			stepSpec = ExecSpec{
				Name: nativeToolPath(nativeRootReal),
				Args: []string{
					"-in", mzmlHost,
					"-out", outAbs,
					"-threads", strconv.Itoa(threads),
					"-algorithm:common:noise_threshold_int", strconv.FormatFloat(noise, 'f', -1, 64),
					"-algorithm:mtd:mass_error_ppm", strconv.FormatFloat(ppm, 'f', -1, 64),
					"-algorithm:common:chrom_fwhm", strconv.FormatFloat(fwhm, 'f', -1, 64),
					"-algorithm:common:chrom_peak_snr", strconv.FormatFloat(snr, 'f', -1, 64),
				},
				Env: nativeToolEnv(nativeRootReal),
			}
		} else {
			stepSpec = ExecSpec{
				Name: dockerBin,
				Args: []string{
					"run", "--rm",
					"-v", filepath.ToSlash(workRootReal) + ":/work",
					image,
					"FeatureFinderMetabo",
					"-in", "/work/" + mzmlRel,
					"-out", "/work/" + outRel,
					"-threads", strconv.Itoa(threads),
					"-algorithm:common:noise_threshold_int", strconv.FormatFloat(noise, 'f', -1, 64),
					"-algorithm:mtd:mass_error_ppm", strconv.FormatFloat(ppm, 'f', -1, 64),
					"-algorithm:common:chrom_fwhm", strconv.FormatFloat(fwhm, 'f', -1, 64),
					"-algorithm:common:chrom_peak_snr", strconv.FormatFloat(snr, 'f', -1, 64),
				},
			}
		}
		steps = append(steps, openmsStep{
			SampleID:   sample.SampleID,
			OutputPath: outAbs,
			Spec:       stepSpec,
		})
	}
	if len(steps) == 0 {
		return openmsSpec{}, fmt.Errorf("no samples selected from manifest")
	}

	return openmsSpec{
		WorkRoot:   workRootReal,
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
		Native:     native,
		OpenMSRoot: nativeRootReal,
	}, nil
}

func nativeToolName() string {
	return nativeToolNameFor("FeatureFinderMetabo")
}

func nativeToolNameFor(tool string) string {
	if runtime.GOOS == "windows" {
		return tool + ".exe"
	}
	return tool
}

func nativeToolPath(openmsRoot string) string {
	return nativeToolPathFor(openmsRoot, "FeatureFinderMetabo")
}

func nativeToolPathFor(openmsRoot, tool string) string {
	return filepath.Join(openmsRoot, "bin", nativeToolNameFor(tool))
}

func nativeToolEnv(openmsRoot string) []string {
	return []string{"OPENMS_DATA_PATH=" + filepath.Join(openmsRoot, "share", "OpenMS")}
}

func nativeToolExecutable(info os.FileInfo) bool {
	if info.IsDir() {
		return false
	}
	if runtime.GOOS == "windows" {
		// Windows does not expose Unix execute bits; the binary extension and
		// the OS loader decide whether it can run.
		return true
	}
	return info.Mode().Perm()&0o111 != 0
}
