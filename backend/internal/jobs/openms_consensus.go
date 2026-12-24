package jobs

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"sync"
	"time"
)

type consensusPolarityPlan struct {
	Polarity     string
	Link         ExecSpec
	Export       ExecSpec
	ConsensusXML string
	TSV          string
	Inputs       []string // host paths
}

type consensusSpec struct {
	Native     bool
	Image      string
	WorkRoot   string
	OutputRoot string
	OutputRel  string
	Threads    int
	Plans      []consensusPolarityPlan
	Artifacts  []string
	StatusPath string
}

func buildOpenMSConsensus(req map[string]any, dockerBin, openmsRoot string) (consensusSpec, error) {
	manifestPath, err := stringParam(req, "manifest", true, "")
	if err != nil {
		return consensusSpec{}, err
	}
	workRoot, err := stringParam(req, "work_root", true, "")
	if err != nil {
		return consensusSpec{}, err
	}
	featuresRel, err := stringParam(req, "features_root", true, "")
	if err != nil {
		return consensusSpec{}, err
	}
	outputRel, err := stringParam(req, "output_rel", true, "")
	if err != nil {
		return consensusSpec{}, err
	}
	native := openmsRoot != ""
	var image string
	if !native {
		image, err = stringParam(req, "image", true, "")
		if err != nil {
			return consensusSpec{}, err
		}
	}
	polarity, err := stringParam(req, "polarity", false, "both")
	if err != nil {
		return consensusSpec{}, err
	}
	if err := validatePolarity(polarity); err != nil {
		return consensusSpec{}, err
	}
	threads, err := intParam(req, "threads", 2)
	if err != nil {
		return consensusSpec{}, err
	}
	if threads < 1 {
		return consensusSpec{}, fmt.Errorf("threads must be >= 1")
	}

	data, err := os.ReadFile(manifestPath)
	if err != nil {
		return consensusSpec{}, fmt.Errorf("read manifest: %w", err)
	}
	var manifest datasetManifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		return consensusSpec{}, fmt.Errorf("parse manifest: %w", err)
	}

	workRootAbs, err := filepath.Abs(workRoot)
	if err != nil {
		return consensusSpec{}, fmt.Errorf("resolve work root: %w", err)
	}
	workRootReal, err := filepath.EvalSymlinks(workRootAbs)
	if err != nil {
		return consensusSpec{}, fmt.Errorf("resolve work root symlinks: %w", err)
	}
	nativeRootReal := ""
	if native {
		openmsAbs, err := filepath.Abs(openmsRoot)
		if err != nil {
			return consensusSpec{}, fmt.Errorf("resolve OpenMS root: %w", err)
		}
		nativeRootReal, err = filepath.EvalSymlinks(openmsAbs)
		if err != nil {
			return consensusSpec{}, fmt.Errorf("resolve OpenMS root symlinks: %w", err)
		}
		for _, tool := range []string{"FeatureLinkerUnlabeledKD", "TextExporter"} {
			path := nativeToolPathFor(nativeRootReal, tool)
			info, err := os.Stat(path)
			if err != nil {
				return consensusSpec{}, fmt.Errorf("native OpenMS binary %s: %w", tool, err)
			}
			if !nativeToolExecutable(info) {
				return consensusSpec{}, fmt.Errorf("native OpenMS binary is not executable: %s", path)
			}
		}
	}
	outputRel, err = cleanRelPath("output_rel", outputRel)
	if err != nil {
		return consensusSpec{}, err
	}
	outputRoot, err := resolveWithin(workRootReal, outputRel)
	if err != nil {
		return consensusSpec{}, fmt.Errorf("resolve output root: %w", err)
	}
	if entries, err := os.ReadDir(outputRoot); err == nil && len(entries) > 0 {
		return consensusSpec{}, fmt.Errorf("output directory exists and is not empty: %s", outputRoot)
	}
	featuresRel, err = cleanRelPath("features_root", featuresRel)
	if err != nil {
		return consensusSpec{}, err
	}
	featuresRoot, err := resolveWithin(workRootReal, featuresRel)
	if err != nil {
		return consensusSpec{}, fmt.Errorf("resolve features_root: %w", err)
	}

	byPolarity := map[string][]struct {
		sampleID     string
		normalizedID string
	}{}
	for _, sample := range manifest.Samples {
		if sample.Role == "blank" {
			continue
		}
		if polarity != "both" && sample.Polarity != polarity {
			continue
		}
		if err := validateRelComponent("polarity", sample.Polarity); err != nil {
			return consensusSpec{}, fmt.Errorf("sample %s: %w", sample.SampleID, err)
		}
		if err := validateRelComponent("normalized_id", sample.NormalizedID); err != nil {
			return consensusSpec{}, fmt.Errorf("sample %s: %w", sample.SampleID, err)
		}
		byPolarity[sample.Polarity] = append(byPolarity[sample.Polarity], struct {
			sampleID     string
			normalizedID string
		}{sample.SampleID, sample.NormalizedID})
	}
	polarities := make([]string, 0, len(byPolarity))
	for pol := range byPolarity {
		polarities = append(polarities, pol)
	}
	sort.Strings(polarities)
	if len(polarities) == 0 {
		return consensusSpec{}, fmt.Errorf("no non-blank samples selected for consensus")
	}

	plans := make([]consensusPolarityPlan, 0, len(polarities))
	for _, pol := range polarities {
		entries := byPolarity[pol]
		inputs := make([]string, 0, len(entries))
		inputRels := make([]string, 0, len(entries))
		for _, entry := range entries {
			rel := featuresRel + "/" + pol + "/features/" + entry.normalizedID + ".featureXML"
			rel, err := cleanRelPath("featurexml path", rel)
			if err != nil {
				return consensusSpec{}, fmt.Errorf("sample %s: %w", entry.sampleID, err)
			}
			inputPath, err := resolveWithin(workRootReal, rel)
			if err != nil {
				return consensusSpec{}, fmt.Errorf("sample %s featureXML: %w", entry.sampleID, err)
			}
			if !withinRoot(featuresRoot, inputPath) {
				return consensusSpec{}, fmt.Errorf("sample %s featureXML escapes features_root", entry.sampleID)
			}
			info, err := os.Stat(inputPath)
			if err != nil || info.IsDir() {
				return consensusSpec{}, fmt.Errorf("featureXML for sample %s not found: %s", entry.sampleID, inputPath)
			}
			inputs = append(inputs, inputPath)
			inputRels = append(inputRels, rel)
		}
		xmlRel := outputRel + "/" + pol + ".consensusXML"
		tsvRel := outputRel + "/" + pol + ".tsv"
		xmlPath, err := resolveWithin(workRootReal, xmlRel)
		if err != nil {
			return consensusSpec{}, err
		}
		tsvPath, err := resolveWithin(workRootReal, tsvRel)
		if err != nil {
			return consensusSpec{}, err
		}
		for _, out := range []string{xmlPath, tsvPath} {
			if _, err := os.Stat(out); err == nil {
				return consensusSpec{}, fmt.Errorf("consensus output already exists: %s", out)
			}
		}

		var linkSpec, exportSpec ExecSpec
		if native {
			linkArgs := []string{"-in"}
			linkArgs = append(linkArgs, inputs...)
			linkArgs = append(linkArgs, "-out", xmlPath, "-threads", strconv.Itoa(threads))
			linkSpec = ExecSpec{
				Name: nativeToolPathFor(nativeRootReal, "FeatureLinkerUnlabeledKD"),
				Args: linkArgs,
				Env:  nativeToolEnv(nativeRootReal),
			}
			exportSpec = ExecSpec{
				Name: nativeToolPathFor(nativeRootReal, "TextExporter"),
				Args: []string{"-in", xmlPath, "-out", tsvPath},
				Env:  nativeToolEnv(nativeRootReal),
			}
		} else {
			base := []string{"run", "--rm", "-v", filepath.ToSlash(workRootReal) + ":/work", image}
			linkArgs := append(append([]string{}, base...), "FeatureLinkerUnlabeledKD", "-in")
			for _, rel := range inputRels {
				linkArgs = append(linkArgs, "/work/"+rel)
			}
			linkArgs = append(linkArgs, "-out", "/work/"+xmlRel, "-threads", strconv.Itoa(threads))
			linkSpec = ExecSpec{Name: dockerBin, Args: linkArgs}
			exportSpec = ExecSpec{
				Name: dockerBin,
				Args: append(append([]string{}, base...), "TextExporter", "-in", "/work/"+xmlRel, "-out", "/work/"+tsvRel),
			}
		}
		plans = append(plans, consensusPolarityPlan{
			Polarity:     pol,
			Link:         linkSpec,
			Export:       exportSpec,
			ConsensusXML: xmlPath,
			TSV:          tsvPath,
			Inputs:       inputs,
		})
	}

	statusPath := filepath.Join(outputRoot, "consensus-status.json")
	return consensusSpec{
		Native:     native,
		Image:      image,
		WorkRoot:   workRootReal,
		OutputRoot: outputRoot,
		OutputRel:  outputRel,
		Threads:    threads,
		Plans:      plans,
		Artifacts: []string{
			outputRoot,
			statusPath,
		},
		StatusPath: statusPath,
	}, nil
}

func (m *Manager) runConsensus(ctx context.Context, job *Job, logFile *os.File) execResult {
	spec, err := buildOpenMSConsensus(job.Request, m.cfg.DockerBin, m.cfg.OpenMSRoot)
	if err != nil {
		return execResult{ExitCode: -1, Err: err}
	}
	job.RunDir = spec.OutputRoot
	job.Artifacts = spec.Artifacts
	_ = m.store.Save(job)
	if err := os.MkdirAll(spec.OutputRoot, 0o755); err != nil {
		return execResult{ExitCode: -1, Err: fmt.Errorf("create consensus output root: %w", err)}
	}
	locked := &lockedWriter{mu: &sync.Mutex{}, w: logFile}
	type stepResult struct {
		ExitCode int     `json:"exit_code"`
		Error    string  `json:"error,omitempty"`
		Elapsed  float64 `json:"elapsed_seconds"`
	}
	type polarityResult struct {
		Polarity     string     `json:"polarity"`
		Inputs       []string   `json:"inputs"`
		ConsensusXML string     `json:"consensus_xml"`
		TSV          string     `json:"tsv"`
		Link         stepResult `json:"link"`
		Export       stepResult `json:"export"`
	}
	results := make([]polarityResult, 0, len(spec.Plans))
	failed := false
	usedContainers := make([]string, 0, len(spec.Plans)*2)
	for pi, plan := range spec.Plans {
		item := polarityResult{
			Polarity:     plan.Polarity,
			Inputs:       plan.Inputs,
			ConsensusXML: plan.ConsensusXML,
			TSV:          plan.TSV,
		}
		if err := os.MkdirAll(filepath.Dir(plan.ConsensusXML), 0o755); err != nil {
			item.Link = stepResult{ExitCode: -1, Error: err.Error()}
			results = append(results, item)
			failed = true
			break
		}
		linkSpec := plan.Link
		exportSpec := plan.Export
		if !spec.Native {
			linkName := containerName(job.ID, pi*2)
			exportName := containerName(job.ID, pi*2+1)
			linkSpec.Args = withContainerName(linkSpec.Args, linkName)
			exportSpec.Args = withContainerName(exportSpec.Args, exportName)
			usedContainers = append(usedContainers, linkName, exportName)
		}
		started := time.Now()
		res := m.runner.Run(ctx, linkSpec, locked)
		item.Link = stepResult{ExitCode: res.ExitCode, Elapsed: time.Since(started).Seconds()}
		if res.Err != nil {
			item.Link.Error = res.Err.Error()
		}
		if res.Err != nil || res.ExitCode != 0 {
			failed = true
			results = append(results, item)
			break
		}
		started = time.Now()
		res = m.runner.Run(ctx, exportSpec, locked)
		item.Export = stepResult{ExitCode: res.ExitCode, Elapsed: time.Since(started).Seconds()}
		if res.Err != nil {
			item.Export.Error = res.Err.Error()
		}
		if res.Err != nil || res.ExitCode != 0 {
			failed = true
			results = append(results, item)
			break
		}
		results = append(results, item)
	}
	if ctx.Err() != nil && !spec.Native {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		for _, name := range usedContainers {
			m.runner.Run(cleanupCtx, ExecSpec{
				Name: m.cfg.DockerBin,
				Args: []string{"rm", "-f", name},
			}, locked)
		}
		cancel()
	}
	mode := "docker"
	if spec.Native {
		mode = "native"
	}
	summary := map[string]any{
		"job_id":     job.ID,
		"kind":       job.Kind,
		"mode":       mode,
		"image":      spec.Image,
		"threads":    spec.Threads,
		"status":     "failed",
		"polarities": results,
	}
	if !failed && ctx.Err() == nil {
		summary["status"] = "succeeded"
	}
	if err := writeJSON(spec.StatusPath, summary); err != nil {
		return execResult{ExitCode: -1, Err: fmt.Errorf("write consensus status: %w", err)}
	}
	job.Artifacts = existingArtifacts(spec.Artifacts)
	_ = m.store.Save(job)
	if failed {
		return execResult{ExitCode: 1, Err: fmt.Errorf("consensus step failed")}
	}
	return execResult{ExitCode: 0}
}
