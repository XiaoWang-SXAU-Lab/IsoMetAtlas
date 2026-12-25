package jobs

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type designLockSample struct {
	SampleID       string            `json:"sample_id"`
	Role           string            `json:"role"`
	Group          string            `json:"group,omitempty"`
	Polarity       string            `json:"polarity"`
	NormalizedID   string            `json:"normalized_id"`
	InjectionOrder int               `json:"injection_order,omitempty"`
	Batch          string            `json:"batch,omitempty"`
	Metadata       map[string]string `json:"metadata,omitempty"`
	MzMLPath       string            `json:"mzml_path"`
	MzMLRel        string            `json:"mzml_rel,omitempty"`
	Bytes          int64             `json:"bytes"`
	SHA256         string            `json:"sha256"`
}

type designLock struct {
	ProjectID       string             `json:"project_id"`
	ProjectName     string             `json:"project_name"`
	ReferenceSample string             `json:"reference_sample"`
	Polarity        string             `json:"polarity"`
	Samples         []designLockSample `json:"samples"`
}

func readPipelineManifest(path string) (pipelineManifest, error) {
	var manifest pipelineManifest
	data, err := os.ReadFile(path)
	if err != nil {
		return manifest, err
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		return manifest, err
	}
	return manifest, nil
}

func (m *Manager) writeDesignLock(run *Run) (string, string, error) {
	manifest, err := readPipelineManifest(run.ManifestPath)
	if err != nil {
		return "", "", fmt.Errorf("read manifest for design lock: %w", err)
	}
	lock := designLock{
		ProjectID: run.ProjectID, ReferenceSample: run.ReferenceSample,
		Polarity: run.Config.Polarity, Samples: make([]designLockSample, 0, len(manifest.Samples)),
	}
	if project, ok := m.store.GetProject(run.ProjectID); ok {
		lock.ProjectName = project.Name
	}
	for _, entry := range manifest.Samples {
		var metadata map[string]string
		if len(entry.Metadata) > 0 {
			metadata = make(map[string]string, len(entry.Metadata))
			for k, v := range entry.Metadata {
				metadata[k] = v
			}
		}
		item := designLockSample{
			SampleID: entry.SampleID, Role: entry.Role, Group: entry.Group,
			Polarity: entry.Polarity, NormalizedID: entry.NormalizedID,
			InjectionOrder: entry.InjectionOrder, Batch: entry.Batch, Metadata: metadata,
			MzMLPath: entry.MzMLPath, MzMLRel: entry.MzMLRel,
		}
		if sample, ok := m.store.GetSample(run.ProjectID, entry.SampleID); ok {
			item.Bytes = sample.Bytes
			item.SHA256 = sample.SHA256
		}
		lock.Samples = append(lock.Samples, item)
	}
	sort.SliceStable(lock.Samples, func(i, j int) bool {
		if lock.Samples[i].SampleID != lock.Samples[j].SampleID {
			return lock.Samples[i].SampleID < lock.Samples[j].SampleID
		}
		return lock.Samples[i].Polarity < lock.Samples[j].Polarity
	})
	path := filepath.Join(run.RunDir, "workflow", "design-lock.json")
	if err := writeJSON(path, lock); err != nil {
		return "", "", fmt.Errorf("write design lock: %w", err)
	}
	hash, err := sha256File(path)
	if err != nil {
		return "", "", err
	}
	return path, hash, nil
}

func defaultWorkflowParams(run *Run, stepKey string) map[string]any {
	cfg := run.Config
	switch stepKey {
	case WorkflowStepFeatures:
		return map[string]any{
			"workers":        cfg.Workers,
			"threads":        cfg.Threads,
			"image":          cfg.Image,
			"feature_finder": cloneRequest(cfg.FeatureFinder),
		}
	case WorkflowStepAssociation:
		return map[string]any{
			"workers":     cfg.Workers,
			"association": cloneRequest(cfg.Association),
		}
	case WorkflowStepIsotopeMirror:
		return map[string]any{
			"isotope": cloneRequest(cfg.Isotope),
			"mirror":  cloneRequest(cfg.Mirror),
		}
	case WorkflowStepNetwork:
		return map[string]any{"network": cloneRequest(cfg.Network)}
	default:
		return map[string]any{}
	}
}

func mergeWorkflowParams(base, overrides map[string]any) map[string]any {
	out := map[string]any{}
	if base != nil {
		if cloned := cloneRequest(base); cloned != nil {
			out = cloned
		}
	}
	if overrides == nil {
		return out
	}
	for key, value := range overrides {
		baseMap, baseIsMap := out[key].(map[string]any)
		overrideMap, overrideIsMap := value.(map[string]any)
		if baseIsMap && overrideIsMap {
			out[key] = mergeWorkflowParams(baseMap, overrideMap)
			continue
		}
		out[key] = cloneJSONValue(value)
	}
	return out
}

func hashJSONValue(value any) string {
	data, err := json.Marshal(value)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func hashPathList(root string, paths []string) (string, error) {
	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	type fileDigest struct {
		rel    string
		size   int64
		digest string
	}
	files := make([]fileDigest, 0)
	for _, path := range paths {
		info, err := os.Stat(path)
		if err != nil {
			return "", fmt.Errorf("artifact %s: %w", path, err)
		}
		addFile := func(filePath string, info fs.FileInfo) error {
			digest, err := sha256File(filePath)
			if err != nil {
				return err
			}
			rel, err := filepath.Rel(rootAbs, filePath)
			if err != nil || strings.HasPrefix(rel, "..") {
				rel = filepath.Base(filePath)
			}
			files = append(files, fileDigest{rel: filepath.ToSlash(rel), size: info.Size(), digest: digest})
			return nil
		}
		if info.IsDir() {
			err := filepath.WalkDir(path, func(current string, entry fs.DirEntry, walkErr error) error {
				if walkErr != nil {
					return walkErr
				}
				if entry.IsDir() {
					return nil
				}
				info, err := entry.Info()
				if err != nil {
					return err
				}
				return addFile(current, info)
			})
			if err != nil {
				return "", err
			}
		} else {
			if err := addFile(path, info); err != nil {
				return "", err
			}
		}
	}
	sort.Slice(files, func(i, j int) bool { return files[i].rel < files[j].rel })
	h := sha256.New()
	for _, file := range files {
		fmt.Fprintf(h, "%s\t%d\t%s\n", file.rel, file.size, file.digest)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func workflowInputHash(steps []*WorkflowStep, position int) (string, error) {
	parts := make([]string, 0, position)
	for _, step := range steps {
		if step.Position >= position {
			continue
		}
		if step.OutputHash == "" {
			return "", conflictf("step %q has no output hash and cannot seed downstream input", step.StepKey)
		}
		parts = append(parts, step.StepKey+":"+step.OutputHash)
	}
	return hashJSONValue(parts), nil
}

func workflowActivePolarities(run *Run) ([]string, error) {
	manifest, err := readPipelineManifest(run.ManifestPath)
	if err != nil {
		return nil, fmt.Errorf("read manifest: %w", err)
	}
	set := map[string]bool{}
	for _, sample := range manifest.Samples {
		if sample.Polarity != "" {
			set[sample.Polarity] = true
		}
	}
	out := make([]string, 0, len(set))
	for pol := range set {
		out = append(out, pol)
	}
	sort.Strings(out)
	if len(out) == 0 {
		return nil, fmt.Errorf("manifest has no sample polarities")
	}
	return out, nil
}

func workflowLibraryPolarities(run *Run, params map[string]any) ([]string, error) {
	active, err := workflowActivePolarities(run)
	if err != nil {
		return nil, err
	}
	requested, err := stringParam(params, "polarity", false, "")
	if err != nil {
		return nil, err
	}
	requested = strings.ToLower(strings.TrimSpace(requested))
	if requested == "" || requested == "both" {
		return active, nil
	}
	if requested != "neg" && requested != "pos" {
		return nil, invalidf("polarity must be neg, pos, both or empty")
	}
	for _, pol := range active {
		if pol == requested {
			return []string{pol}, nil
		}
	}
	return nil, invalidf("polarity %q is not active in this run", requested)
}

func workflowStepArtifactPaths(run *Run, stepKey string, params map[string]any) ([]string, error) {
	switch stepKey {
	case WorkflowStepFeatures:
		return []string{filepath.Join(run.RunDir, "features"), filepath.Join(run.RunDir, "consensus")}, nil
	case WorkflowStepQC:
		paths := []string{filepath.Join(run.RunDir, "qc", "qc-summary.json")}
		filteredDir := filepath.Join(run.RunDir, "qc", "filtered")
		if info, err := os.Stat(filteredDir); err == nil && info.IsDir() {
			paths = append(paths, filteredDir)
		}
		return paths, nil
	case WorkflowStepAssociation:
		return []string{filepath.Join(run.RunDir, "associate")}, nil
	case WorkflowStepIsotopeMirror:
		return []string{filepath.Join(run.RunDir, "isotope"), filepath.Join(run.RunDir, "mirror")}, nil
	case WorkflowStepNetwork:
		return []string{filepath.Join(run.RunDir, "network")}, nil
	case WorkflowStepAnnotation:
		polarities, err := workflowLibraryPolarities(run, params)
		if err != nil {
			return nil, err
		}
		paths := make([]string, 0, len(polarities))
		for _, pol := range polarities {
			paths = append(paths, filepath.Join(run.RunDir, "library", pol))
		}
		return paths, nil
	default:
		return nil, nil
	}
}

func cleanupWorkflowStepOutputs(run *Run, stepKey string, params map[string]any) error {
	root, err := filepath.Abs(run.RunDir)
	if err != nil {
		return err
	}
	remove := func(path string) error {
		abs, err := filepath.Abs(path)
		if err != nil {
			return err
		}
		if abs == root || !withinRoot(root, abs) {
			return invalidf("refusing to clean path outside run directory: %s", path)
		}
		if err := os.RemoveAll(abs); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("clean %s: %w", path, err)
		}
		return nil
	}
	switch stepKey {
	case WorkflowStepFeatures:
		for _, name := range []string{"features", "consensus"} {
			if err := remove(filepath.Join(run.RunDir, name)); err != nil {
				return err
			}
		}
	case WorkflowStepQC:
		if err := remove(filepath.Join(run.RunDir, "qc")); err != nil {
			return err
		}
	case WorkflowStepAssociation:
		return remove(filepath.Join(run.RunDir, "associate"))
	case WorkflowStepIsotopeMirror:
		for _, name := range []string{"isotope", "mirror"} {
			if err := remove(filepath.Join(run.RunDir, name)); err != nil {
				return err
			}
		}
	case WorkflowStepNetwork:
		return remove(filepath.Join(run.RunDir, "network"))
	case WorkflowStepAnnotation:
		polarities, err := workflowLibraryPolarities(run, params)
		if err != nil {
			return err
		}
		for _, pol := range polarities {
			if err := remove(filepath.Join(run.RunDir, "library", pol)); err != nil {
				return err
			}
		}
	}
	return nil
}

func workflowFeatureFinderRequest(run *Run, params map[string]any) (map[string]any, error) {
	workers, err := intParam(params, "workers", run.Config.Workers)
	if err != nil || workers < 1 {
		return nil, invalidf("workers must be an integer >= 1")
	}
	threads, err := intParam(params, "threads", run.Config.Threads)
	if err != nil || threads < 1 {
		return nil, invalidf("threads must be an integer >= 1")
	}
	featureFinder, err := paramsMap(params, "feature_finder")
	if err != nil {
		return nil, err
	}
	req := map[string]any{
		"manifest": run.ManifestPath, "work_root": run.WorkRoot,
		"output_rel": relRunPath(run, "features"), "polarity": run.Config.Polarity,
		"workers": workers, "threads": threads,
	}
	if featureFinder != nil {
		req["params"] = cloneRequest(featureFinder)
	}
	image, err := stringParam(params, "image", false, run.Config.Image)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(image) != "" {
		req["image"] = image
	}
	return req, nil
}

func workflowConsensusRequest(run *Run, params map[string]any) (map[string]any, error) {
	threads, err := intParam(params, "threads", run.Config.Threads)
	if err != nil || threads < 1 {
		return nil, invalidf("threads must be an integer >= 1")
	}
	req := map[string]any{
		"manifest": run.ManifestPath, "work_root": run.WorkRoot,
		"features_root": relRunPath(run, "features"),
		"output_rel":    relRunPath(run, "consensus"),
		"polarity":      run.Config.Polarity, "threads": threads,
	}
	image, err := stringParam(params, "image", false, run.Config.Image)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(image) != "" {
		req["image"] = image
	}
	return req, nil
}

func workflowAssociateRequest(run *Run, params map[string]any) (map[string]any, error) {
	workers, err := intParam(params, "workers", run.Config.Workers)
	if err != nil || workers < 1 {
		return nil, invalidf("workers must be an integer >= 1")
	}
	association, err := paramsMap(params, "association")
	if err != nil {
		return nil, err
	}
	base := map[string]any{
		"manifest":      run.ManifestPath,
		"features_root": filepath.Join(run.RunDir, "features"),
		"out_dir":       filepath.Join(run.RunDir, "associate"),
		"polarity":      run.Config.Polarity,
		"workers":       workers,
	}
	if association != nil {
		base = mergeStepParams(base, association)
	}
	return base, nil
}

func workflowIsotopeRequest(run *Run, params map[string]any, pol string) (map[string]any, error) {
	isotope, err := paramsMap(params, "isotope")
	if err != nil {
		return nil, err
	}
	req := map[string]any{
		"consensus": activeConsensusPath(run, pol),
		"out_dir":   filepath.Join(run.RunDir, "isotope", pol),
	}
	if isotope != nil {
		req = mergeStepParams(req, isotope)
	}
	return req, nil
}

func workflowMirrorRequest(run *Run, params map[string]any, pol string) (map[string]any, error) {
	mirror, err := paramsMap(params, "mirror")
	if err != nil {
		return nil, err
	}
	req := map[string]any{
		"pairs":           filepath.Join(run.RunDir, "isotope", pol, "light-heavy-pairs.csv"),
		"consensus":       activeConsensusPath(run, pol),
		"assignments_dir": filepath.Join(run.RunDir, "associate", "assignments"),
		"work_root":       run.WorkRoot,
		"out_dir":         filepath.Join(run.RunDir, "mirror", pol),
	}
	if mirror != nil {
		req = mergeStepParams(req, mirror)
	}
	return req, nil
}

func (m *Manager) workflowNetworkRequest(run *Run, params map[string]any, pol string) (map[string]any, error) {
	network, err := paramsMap(params, "network")
	if err != nil {
		return nil, err
	}
	adductsRel := "relations/adducts-negative.csv"
	if pol == "pos" {
		adductsRel = "relations/adducts-positive.csv"
	}
	req := map[string]any{
		"consensus": activeConsensusPath(run, pol),
		"out_dir":   filepath.Join(run.RunDir, "network", pol),
		"adducts":   m.configPath(adductsRel),
		"losses":    m.configPath("relations/neutral-losses.csv"),
	}
	if network != nil {
		req = mergeStepParams(req, network)
	}
	return req, nil
}

func workflowLibraryRequest(run *Run, params map[string]any, pol string) (map[string]any, error) {
	spectra, err := stringParam(params, "spectra", true, "")
	if err != nil || strings.TrimSpace(spectra) == "" {
		return nil, invalidf("annotation_release step requires params.spectra (canonical library-spectra.tsv path)")
	}
	req := cloneRequest(params)
	if req == nil {
		req = map[string]any{}
	}
	delete(req, "polarity")
	req["spectra"] = spectra
	req["consensus"] = activeConsensusPath(run, pol)
	req["assignments_dir"] = filepath.Join(run.RunDir, "associate", "assignments")
	req["work_root"] = run.WorkRoot
	req["out_dir"] = filepath.Join(run.RunDir, "library", pol)
	req["polarity"] = pol
	for _, key := range []string{"compounds", "rt_model"} {
		if value, err := stringParam(req, key, false, ""); err == nil && strings.TrimSpace(value) == "" {
			delete(req, key)
		}
	}
	return req, nil
}

func (m *Manager) validateWorkflowStep(run *Run, stepKey string, params map[string]any) error {
	// Validate against a fresh logical run path so re-validating a revision
	// against an existing run does not trip "output directory exists" checks.
	target := *run
	target.ID = "validate-" + randomHex(4)
	target.RunDir = filepath.Join(filepath.Dir(run.RunDir), target.ID)
	switch stepKey {
	case WorkflowStepFeatures:
		req, err := workflowFeatureFinderRequest(&target, params)
		if err != nil {
			return invalidf("%s", err.Error())
		}
		if _, err := buildFeatureFinder(req, m.cfg.DockerBin, m.cfg.OpenMSRoot); err != nil {
			return invalidf("featurefinder parameters: %v", err)
		}
	case WorkflowStepQC:
		if _, _, err := parseConsensusFilterParams(params); err != nil {
			return err
		}
	case WorkflowStepAssociation:
		req, err := workflowAssociateRequest(&target, params)
		if err != nil {
			return invalidf("%s", err.Error())
		}
		if _, err := buildAssociateBatch(req, m.cfg.EngineBin); err != nil {
			return invalidf("association parameters: %v", err)
		}
	case WorkflowStepIsotopeMirror:
		polarities, err := workflowActivePolarities(&target)
		if err != nil {
			return err
		}
		for _, pol := range polarities {
			req, err := workflowIsotopeRequest(&target, params, pol)
			if err != nil {
				return invalidf("%s", err.Error())
			}
			if _, err := buildIsotopeJob(req, m.cfg.EngineBin); err != nil {
				return invalidf("isotope parameters: %v", err)
			}
			req, err = workflowMirrorRequest(&target, params, pol)
			if err != nil {
				return invalidf("%s", err.Error())
			}
			if _, err := buildMs2MirrorJob(req, m.cfg.EngineBin); err != nil {
				return invalidf("mirror parameters: %v", err)
			}
		}
	case WorkflowStepNetwork:
		polarities, err := workflowActivePolarities(&target)
		if err != nil {
			return err
		}
		for _, pol := range polarities {
			req, err := m.workflowNetworkRequest(&target, params, pol)
			if err != nil {
				return invalidf("%s", err.Error())
			}
			if _, err := buildFeatureNetworkJob(req, m.cfg.EngineBin); err != nil {
				return invalidf("network parameters: %v", err)
			}
		}
	case WorkflowStepAnnotation:
		polarities, err := workflowLibraryPolarities(&target, params)
		if err != nil {
			return err
		}
		for _, pol := range polarities {
			req, err := workflowLibraryRequest(&target, params, pol)
			if err != nil {
				return err
			}
			if _, err := buildLibraryMatchJob(req, m.cfg.EngineBin); err != nil {
				return invalidf("library match parameters: %v", err)
			}
		}
	default:
		return invalidf("step %q has no compute plan", stepKey)
	}
	return nil
}

func (m *Manager) executeWorkflowStepAsync(runID, stepKey string, attempt int, actor string) {
	run, ok := m.store.GetRun(runID)
	if !ok {
		return
	}
	step, ok := m.store.GetWorkflowStep(runID, stepKey)
	if !ok {
		return
	}
	params := cloneRequest(step.Params)
	if params == nil {
		params = map[string]any{}
	}
	ctx, cancel := context.WithCancel(context.Background())
	m.mu.Lock()
	m.cancels[runID] = cancel
	m.mu.Unlock()
	defer func() {
		cancel()
		m.mu.Lock()
		delete(m.cancels, runID)
		m.mu.Unlock()
	}()

	var runErr error
	jobIDs := make([]string, 0)
	runChild := func(kind string, req map[string]any) error {
		child := &Job{
			ID: newID(), Kind: kind, Status: StatusQueued, CreatedAt: now(),
			Request: cloneRequest(req), ProjectID: run.ProjectID, RunID: runID,
			Step: stepKey, Attempt: attempt,
		}
		if err := m.store.Save(child); err != nil {
			return err
		}
		jobIDs = append(jobIDs, child.ID)
		m.workflowMu.Lock()
		if current, ok := m.store.GetWorkflowStep(runID, stepKey); ok && current.Attempt == attempt && current.State == WorkflowRunning {
			current.JobIDs = append(current.JobIDs, child.ID)
			current.UpdatedAt = now()
			_ = m.store.SaveWorkflowStep(current)
		}
		m.workflowMu.Unlock()

		childCtx, childCancel := context.WithCancel(ctx)
		m.mu.Lock()
		m.cancels[child.ID] = childCancel
		m.mu.Unlock()
		m.executeJob(childCtx, child)
		childCancel()
		m.mu.Lock()
		delete(m.cancels, child.ID)
		m.mu.Unlock()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if child.Status != StatusSucceeded {
			message := child.Error
			if message == "" {
				message = fmt.Sprintf("%s ended with %s", kind, child.Status)
			}
			return fmt.Errorf("%s", message)
		}
		return nil
	}

	func() {
		defer func() {
			if recovered := recover(); recovered != nil {
				runErr = fmt.Errorf("workflow step panicked: %v", recovered)
			}
		}()
		switch stepKey {
		case WorkflowStepFeatures:
			req, err := workflowFeatureFinderRequest(run, params)
			if err == nil {
				err = runChild("openms_featurefinder", req)
			}
			if err != nil {
				runErr = err
				return
			}
			req, err = workflowConsensusRequest(run, params)
			if err == nil {
				err = runChild("openms_consensus", req)
			}
			runErr = err
		case WorkflowStepQC:
			_, _, runErr = computeQCAssessment(run)
			if runErr != nil {
				return
			}
			polarities, err := workflowActivePolarities(run)
			if err != nil {
				runErr = err
				return
			}
			for _, pol := range polarities {
				if err := m.applyQCFilter(run, pol, params); err != nil {
					runErr = fmt.Errorf("polarity %s: %w", pol, err)
					return
				}
			}
		case WorkflowStepAssociation:
			req, err := workflowAssociateRequest(run, params)
			if err == nil {
				err = runChild("associate_batch", req)
			}
			runErr = err
		case WorkflowStepIsotopeMirror:
			polarities, err := workflowActivePolarities(run)
			if err != nil {
				runErr = err
				return
			}
			for _, pol := range polarities {
				req, err := workflowIsotopeRequest(run, params, pol)
				if err == nil {
					err = runChild("isotope_pairing", req)
				}
				if err != nil {
					runErr = err
					return
				}
				req, err = workflowMirrorRequest(run, params, pol)
				if err == nil {
					err = runChild("ms2_mirror", req)
				}
				if err != nil {
					runErr = err
					return
				}
			}
		case WorkflowStepNetwork:
			polarities, err := workflowActivePolarities(run)
			if err != nil {
				runErr = err
				return
			}
			for _, pol := range polarities {
				req, err := m.workflowNetworkRequest(run, params, pol)
				if err == nil {
					err = runChild("feature_network", req)
				}
				if err != nil {
					runErr = err
					return
				}
			}
		case WorkflowStepAnnotation:
			polarities, err := workflowLibraryPolarities(run, params)
			if err != nil {
				runErr = err
				return
			}
			for _, pol := range polarities {
				req, err := workflowLibraryRequest(run, params, pol)
				if err == nil {
					err = runChild("library_match", req)
				}
				if err != nil {
					runErr = err
					return
				}
			}
		default:
			runErr = fmt.Errorf("unknown workflow step %q", stepKey)
		}
	}()
	if ctx.Err() != nil && runErr == nil {
		runErr = fmt.Errorf("step cancelled")
	}

	var artifacts []string
	outputHash := ""
	if runErr == nil {
		var err error
		artifacts, err = workflowStepArtifactPaths(run, stepKey, params)
		if err == nil {
			outputHash, err = hashPathList(run.RunDir, artifacts)
		}
		if err != nil {
			runErr = err
		}
	}

	m.workflowMu.Lock()
	defer m.workflowMu.Unlock()
	currentRun, ok := m.store.GetRun(runID)
	if !ok {
		return
	}
	currentStep, ok := m.store.GetWorkflowStep(runID, stepKey)
	if !ok || currentStep.Attempt != attempt || currentStep.State != WorkflowRunning {
		return
	}
	nowText := now()
	if runErr != nil {
		currentStep.State = WorkflowFailed
		currentStep.Error = runErr.Error()
		currentStep.JobIDs = jobIDs
		currentStep.UpdatedAt = nowText
		if err := m.store.SaveWorkflowStep(currentStep); err != nil {
			return
		}
		currentRun.Status = StatusFailed
		currentRun.Error = fmt.Sprintf("step %s failed: %v", stepKey, runErr)
		_ = m.store.SaveRun(currentRun)
		_ = m.store.AddWorkflowEvent(runID, stepKey, "step_failed", actor, "", map[string]any{
			"attempt": attempt,
			"error":   runErr.Error(),
			"job_ids": jobIDs,
		})
		return
	}
	currentStep.State = WorkflowReviewRequired
	currentStep.Error = ""
	currentStep.OutputHash = outputHash
	currentStep.Artifacts = artifacts
	currentStep.JobIDs = jobIDs
	currentStep.UpdatedAt = nowText
	if err := m.store.SaveWorkflowStep(currentStep); err != nil {
		return
	}
	currentRun.Status = StatusAwaitingReview
	currentRun.Error = ""
	_ = m.store.SaveRun(currentRun)
	_ = m.store.AddWorkflowEvent(runID, stepKey, "step_succeeded", actor, "", map[string]any{
		"attempt":     attempt,
		"output_hash": outputHash,
		"args_hash":   currentStep.ParamsHash,
		"job_ids":     jobIDs,
		"artifacts":   artifacts,
	})
}
