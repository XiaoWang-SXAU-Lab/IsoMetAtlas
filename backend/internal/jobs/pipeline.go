package jobs

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type pipelineManifest struct {
	DatasetID       string                   `json:"dataset_id"`
	ProjectID       string                   `json:"project_id"`
	RunID           string                   `json:"run_id"`
	ReferenceSample string                   `json:"reference_sample,omitempty"`
	WorkDir         string                   `json:"work_dir"`
	Samples         []pipelineManifestSample `json:"samples"`
}

type pipelineManifestSample struct {
	SampleID       string            `json:"sample_id"`
	Polarity       string            `json:"polarity"`
	Role           string            `json:"role"`
	Group          string            `json:"group"`
	NormalizedID   string            `json:"normalized_id"`
	InjectionOrder int               `json:"injection_order,omitempty"`
	Batch          string            `json:"batch,omitempty"`
	Metadata       map[string]string `json:"metadata,omitempty"`
	MzMLPath       string            `json:"mzml_path"`
	MzMLRel        string            `json:"mzml_rel"`
}

func normalizePipelineConfig(cfg PipelineConfig) (PipelineConfig, error) {
	out := clonePipelineConfig(cfg)
	out.Polarity = strings.ToLower(strings.TrimSpace(out.Polarity))
	if out.Polarity == "" {
		out.Polarity = "both"
	}
	if err := validatePolarity(out.Polarity); err != nil {
		return out, invalidf("%s", err.Error())
	}
	if out.Workers < 0 {
		return out, invalidf("workers must be >= 1")
	}
	if out.Workers == 0 {
		out.Workers = 4
	}
	if out.Threads < 0 {
		return out, invalidf("threads must be >= 1")
	}
	if out.Threads == 0 {
		out.Threads = 2
	}
	out.ReferenceSample = strings.TrimSpace(out.ReferenceSample)
	out.Image = strings.TrimSpace(out.Image)
	return out, nil
}

func (m *Manager) CreateRun(projectID string, cfg PipelineConfig) (*Run, error) {
	if strings.EqualFold(strings.TrimSpace(cfg.ExecutionMode), "gated") {
		return nil, invalidf("gated runs must be created through the workflow endpoint (execution_mode=gated)")
	}
	cfg.ExecutionMode = ""
	return m.createRun(projectID, cfg, "")
}

func (m *Manager) createRun(projectID string, rawCfg PipelineConfig, retryOf string) (*Run, error) {
	run, polarities, err := m.prepareRun(projectID, rawCfg)
	if err != nil {
		return nil, err
	}
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.RemoveAll(run.RunDir)
		}
	}()

	steps := make([]RunStep, 0, 3+3*len(polarities))
	steps = append(steps,
		RunStep{Key: "featurefinder", Kind: "openms_featurefinder", Status: StepPending},
		RunStep{Key: "consensus", Kind: "openms_consensus", Status: StepPending},
		RunStep{Key: "associate", Kind: "associate_batch", Status: StepPending},
	)
	for _, pol := range polarities {
		steps = append(steps,
			RunStep{Key: "isotope:" + pol, Kind: "isotope_pairing", Status: StepPending},
			RunStep{Key: "mirror:" + pol, Kind: "ms2_mirror", Status: StepPending},
			RunStep{Key: "network:" + pol, Kind: "feature_network", Status: StepPending},
		)
	}
	run.Status = StatusQueued
	run.RetryOf = retryOf
	run.Steps = steps

	// Validate every step that can be validated before execution. The
	// consensus step reads featureXML outputs that do not exist yet, so its
	// structural validation runs when the pipeline reaches it.
	for _, step := range steps {
		if step.Kind == "openms_consensus" {
			continue
		}
		kind, req, err := m.pipelineStepRequest(run, step.Key)
		if err != nil {
			return nil, invalidf("step %s: %v", step.Key, err)
		}
		if _, err := m.validateJobRequest(kind, req); err != nil {
			return nil, invalidf("step %s: %v", step.Key, err)
		}
	}

	if err := m.store.SaveRun(run); err != nil {
		return nil, err
	}
	cleanup = false
	snapshot := cloneRun(run)
	m.startRun(ctxBackground(), run)
	return snapshot, nil
}

// prepareRun validates the project/sample design, captures the dataset
// manifest and allocates a fresh immutable run directory. It is shared by the
// legacy auto-run pipeline and the gated workflow.
func (m *Manager) prepareRun(projectID string, rawCfg PipelineConfig) (*Run, []string, error) {
	project, ok := m.store.GetProject(projectID)
	if !ok {
		return nil, nil, notFoundf("project %q not found", projectID)
	}
	cfg, err := normalizePipelineConfig(rawCfg)
	if err != nil {
		return nil, nil, err
	}
	if cfg.Image == "" && m.cfg.OpenMSRoot == "" {
		cfg.Image = DefaultOpenMSImage
	}
	samples := m.store.ListSamples(projectID)
	if len(samples) == 0 {
		return nil, nil, invalidf("project %q has no samples", projectID)
	}

	selected := make([]*Sample, 0, len(samples))
	byPolarity := map[string][]*Sample{}
	for _, sample := range samples {
		if cfg.Polarity != "both" && sample.Polarity != cfg.Polarity {
			continue
		}
		selected = append(selected, sample)
		byPolarity[sample.Polarity] = append(byPolarity[sample.Polarity], sample)
	}
	if len(selected) == 0 {
		return nil, nil, invalidf("no samples match polarity %q", cfg.Polarity)
	}
	polarities := make([]string, 0, len(byPolarity))
	for pol := range byPolarity {
		polarities = append(polarities, pol)
	}
	sort.Strings(polarities)

	// A consensus requires at least two non-blank samples per active polarity.
	for _, pol := range polarities {
		nonBlank := 0
		for _, sample := range byPolarity[pol] {
			if sample.Role != "blank" {
				nonBlank++
			}
		}
		if nonBlank < 2 {
			return nil, nil, invalidf(
				"polarity %q needs at least two non-blank samples for consensus (got %d)", pol, nonBlank)
		}
	}

	reference := cfg.ReferenceSample
	if reference == "" {
		reference = strings.TrimSpace(project.ReferenceSample)
	}
	var referenceSample *Sample
	if reference != "" {
		for _, sample := range selected {
			if sample.SampleID == reference || sample.NormalizedID == reference {
				referenceSample = sample
				break
			}
		}
		if referenceSample == nil {
			return nil, nil, invalidf("reference_sample %q is not an active sample in this run", reference)
		}
	} else {
		for _, sample := range selected {
			if sample.Role == "qc" {
				referenceSample = sample
				break
			}
		}
		if referenceSample == nil {
			for _, sample := range selected {
				if sample.Role != "blank" {
					referenceSample = sample
					break
				}
			}
		}
	}
	if referenceSample == nil {
		return nil, nil, invalidf("no non-blank sample is available as reference sample")
	}
	if referenceSample.Role == "blank" {
		return nil, nil, invalidf("reference_sample must not be a blank")
	}
	cfg.ReferenceSample = referenceSample.SampleID

	runID := newRunID()
	projectDir, err := filepath.Abs(m.ProjectDir(projectID))
	if err != nil {
		return nil, nil, fmt.Errorf("resolve project directory: %w", err)
	}
	runDir := filepath.Join(projectDir, "runs", runID)
	if err := os.MkdirAll(runDir, 0o755); err != nil {
		return nil, nil, fmt.Errorf("create run directory: %w", err)
	}
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.RemoveAll(runDir)
		}
	}()

	manifestPath := filepath.Join(runDir, "dataset-manifest.json")
	manifest := pipelineManifest{
		DatasetID:       projectID,
		ProjectID:       projectID,
		RunID:           runID,
		ReferenceSample: cfg.ReferenceSample,
		WorkDir:         projectDir,
		Samples:         make([]pipelineManifestSample, 0, len(selected)),
	}
	for _, sample := range selected {
		var metadata map[string]string
		if len(sample.Metadata) > 0 {
			metadata = make(map[string]string, len(sample.Metadata))
			for k, v := range sample.Metadata {
				metadata[k] = v
			}
		}
		manifest.Samples = append(manifest.Samples, pipelineManifestSample{
			SampleID:       sample.SampleID,
			Polarity:       sample.Polarity,
			Role:           sample.Role,
			Group:          sample.Group,
			NormalizedID:   sample.NormalizedID,
			InjectionOrder: sample.InjectionOrder,
			Batch:          sample.Batch,
			Metadata:       metadata,
			MzMLPath:       sample.MzMLPath,
			MzMLRel:        sample.MzMLRel,
		})
	}
	if err := writeJSON(manifestPath, manifest); err != nil {
		return nil, nil, fmt.Errorf("write run manifest: %w", err)
	}
	run := &Run{
		ID:              runID,
		ProjectID:       projectID,
		CreatedAt:       now(),
		Config:          cfg,
		ReferenceSample: cfg.ReferenceSample,
		ManifestPath:    manifestPath,
		WorkRoot:        projectDir,
		RunDir:          runDir,
	}
	cleanup = false
	return run, polarities, nil
}

// ctxBackground is a small seam so tests can see run creation uses a fresh
// background context. It keeps cancellation tied to Manager.Cancel(runID).
func ctxBackground() context.Context {
	return context.Background()
}

func (m *Manager) validateJobRequest(kind string, req map[string]any) (any, error) {
	switch kind {
	case "associate_batch":
		return buildAssociateBatch(req, m.cfg.EngineBin)
	case "openms_featurefinder":
		return buildFeatureFinder(req, m.cfg.DockerBin, m.cfg.OpenMSRoot)
	case "openms_consensus":
		return buildOpenMSConsensus(req, m.cfg.DockerBin, m.cfg.OpenMSRoot)
	case "isotope_pairing":
		return buildIsotopeJob(req, m.cfg.EngineBin)
	case "ms2_mirror":
		return buildMs2MirrorJob(req, m.cfg.EngineBin)
	case "feature_network":
		return buildFeatureNetworkJob(req, m.cfg.EngineBin)
	default:
		return nil, fmt.Errorf("unsupported job kind %q", kind)
	}
}

func (m *Manager) startRun(ctx context.Context, run *Run) {
	runCtx, cancel := context.WithCancel(ctx)
	m.mu.Lock()
	m.cancels[run.ID] = cancel
	m.mu.Unlock()
	go func() {
		defer func() {
			cancel()
			m.mu.Lock()
			delete(m.cancels, run.ID)
			m.mu.Unlock()
		}()
		m.executeRun(runCtx, run)
	}()
}

func mergeStepParams(base map[string]any, extra map[string]any) map[string]any {
	out := cloneRequest(base)
	if out == nil {
		out = map[string]any{}
	}
	for key, value := range extra {
		out[key] = cloneJSONValue(value)
	}
	return out
}

func relRunPath(run *Run, parts ...string) string {
	all := append([]string{"runs", run.ID}, parts...)
	return filepath.ToSlash(filepath.Join(all...))
}

func (m *Manager) pipelineStepRequest(run *Run, stepKey string) (string, map[string]any, error) {
	cfg := run.Config
	switch stepKey {
	case "featurefinder":
		req := mergeStepParams(map[string]any{
			"manifest":   run.ManifestPath,
			"work_root":  run.WorkRoot,
			"output_rel": relRunPath(run, "features"),
			"polarity":   cfg.Polarity,
			"workers":    cfg.Workers,
			"threads":    cfg.Threads,
		}, cfg.FeatureFinder)
		if cfg.Image != "" {
			req["image"] = cfg.Image
		}
		return "openms_featurefinder", req, nil
	case "consensus":
		req := mergeStepParams(map[string]any{
			"manifest":      run.ManifestPath,
			"work_root":     run.WorkRoot,
			"features_root": relRunPath(run, "features"),
			"output_rel":    relRunPath(run, "consensus"),
			"polarity":      cfg.Polarity,
			"threads":       cfg.Threads,
		}, nil)
		if cfg.Image != "" {
			req["image"] = cfg.Image
		}
		return "openms_consensus", req, nil
	case "associate":
		req := mergeStepParams(map[string]any{
			"manifest":      run.ManifestPath,
			"features_root": filepath.Join(run.RunDir, "features"),
			"out_dir":       filepath.Join(run.RunDir, "associate"),
			"polarity":      cfg.Polarity,
			"workers":       cfg.Workers,
		}, cfg.Association)
		return "associate_batch", req, nil
	case "isotope:neg", "isotope:pos":
		pol := strings.TrimPrefix(stepKey, "isotope:")
		req := mergeStepParams(map[string]any{
			"consensus": filepath.Join(run.RunDir, "consensus", pol+".tsv"),
			"out_dir":   filepath.Join(run.RunDir, "isotope", pol),
		}, cfg.Isotope)
		return "isotope_pairing", req, nil
	case "mirror:neg", "mirror:pos":
		pol := strings.TrimPrefix(stepKey, "mirror:")
		req := mergeStepParams(map[string]any{
			"pairs":           filepath.Join(run.RunDir, "isotope", pol, "light-heavy-pairs.csv"),
			"consensus":       filepath.Join(run.RunDir, "consensus", pol+".tsv"),
			"assignments_dir": filepath.Join(run.RunDir, "associate", "assignments"),
			"work_root":       run.WorkRoot,
			"out_dir":         filepath.Join(run.RunDir, "mirror", pol),
		}, cfg.Mirror)
		return "ms2_mirror", req, nil
	case "network:neg", "network:pos":
		pol := strings.TrimPrefix(stepKey, "network:")
		adductsRel := "relations/adducts-negative.csv"
		if pol == "pos" {
			adductsRel = "relations/adducts-positive.csv"
		}
		req := mergeStepParams(map[string]any{
			"consensus": filepath.Join(run.RunDir, "consensus", pol+".tsv"),
			"out_dir":   filepath.Join(run.RunDir, "network", pol),
			"adducts":   m.configPath(adductsRel),
			"losses":    m.configPath("relations/neutral-losses.csv"),
		}, cfg.Network)
		return "feature_network", req, nil
	default:
		return "", nil, fmt.Errorf("unknown pipeline step %q", stepKey)
	}
}

func (m *Manager) executeRun(ctx context.Context, run *Run) {
	run.Status = StatusRunning
	run.StartedAt = now()
	_ = m.store.SaveRun(run)

	failRun := func(index int, status Status, message string) {
		if index >= 0 && index < len(run.Steps) {
			run.Steps[index].Status = string(status)
			run.Steps[index].Error = message
		}
		for j := index + 1; j < len(run.Steps); j++ {
			run.Steps[j].Status = StepSkipped
		}
		run.Status = status
		run.FinishedAt = now()
		run.Error = message
		_ = m.store.SaveRun(run)
	}

	for i := range run.Steps {
		if ctx.Err() != nil {
			failRun(i, StatusCancelled, "run cancelled")
			return
		}
		step := &run.Steps[i]
		step.Status = StepRunning
		step.Error = ""
		_ = m.store.SaveRun(run)

		kind, req, err := m.pipelineStepRequest(run, step.Key)
		if err != nil {
			failRun(i, StatusFailed, err.Error())
			return
		}
		child := &Job{
			ID:        newID(),
			Kind:      kind,
			Status:    StatusQueued,
			CreatedAt: now(),
			Request:   cloneRequest(req),
			ProjectID: run.ProjectID,
			RunID:     run.ID,
			Step:      step.Key,
			Attempt:   1,
		}
		if err := m.store.Save(child); err != nil {
			failRun(i, StatusFailed, fmt.Sprintf("save step job: %v", err))
			return
		}
		step.JobID = child.ID
		_ = m.store.SaveRun(run)

		childCtx, childCancel := context.WithCancel(ctx)
		m.mu.Lock()
		m.cancels[child.ID] = childCancel
		m.mu.Unlock()
		m.executeJob(childCtx, child)
		childCancel()
		m.mu.Lock()
		delete(m.cancels, child.ID)
		m.mu.Unlock()

		finished, ok := m.store.Get(child.ID)
		if !ok {
			failRun(i, StatusFailed, "step job disappeared")
			return
		}
		step.Status = string(finished.Status)
		step.Error = finished.Error
		if finished.Status != StatusSucceeded {
			if finished.Status == StatusCancelled || ctx.Err() != nil {
				failRun(i, StatusCancelled, finished.Error)
			} else {
				msg := finished.Error
				if msg == "" {
					msg = fmt.Sprintf("step %s ended with status %s", step.Key, finished.Status)
				}
				failRun(i, StatusFailed, msg)
			}
			return
		}
		_ = m.store.SaveRun(run)
	}

	run.Status = StatusSucceeded
	run.FinishedAt = now()
	run.Error = ""
	_ = m.store.SaveRun(run)
}

func (m *Manager) GetRun(id string) (*Run, error) {
	run, ok := m.store.GetRun(id)
	if !ok {
		return nil, notFoundf("run %q not found", id)
	}
	return cloneRun(run), nil
}

func (m *Manager) ListRuns(projectID string) []*Run {
	list := m.store.ListRuns(projectID)
	out := make([]*Run, 0, len(list))
	for _, run := range list {
		out = append(out, cloneRun(run))
	}
	return out
}

func (m *Manager) ListJobsFiltered(projectID, runID string) []*Job {
	if runID != "" {
		return m.store.ListJobs(projectID, runID)
	}
	return m.store.ListJobs(projectID, "")
}

func (m *Manager) RetryRun(id string) (*Run, error) {
	old, ok := m.store.GetRun(id)
	if !ok {
		return nil, notFoundf("run %q not found", id)
	}
	if _, gated := m.store.GetWorkflowRun(id); gated {
		return nil, conflictf("run %q is a gated workflow; retry or revise its steps instead", id)
	}
	if old.Status != StatusFailed && old.Status != StatusCancelled {
		return nil, conflictf("run %q is %s; only failed or cancelled runs can be retried", old.ID, old.Status)
	}
	return m.createRun(old.ProjectID, clonePipelineConfig(old.Config), old.ID)
}
