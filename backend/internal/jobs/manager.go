package jobs

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

type Config struct {
	DataDir           string
	DatabaseURL       string
	EngineBin         string
	DockerBin         string
	OpenMSRoot        string
	LibraryDir        string
	ConfigsDir        string
	PathwayMapPath    string
	MaxConcurrentJobs int
	MaxUploadBytes    int64
}

type Manager struct {
	cfg             Config
	store           *Store
	runner          *Runner
	mu              sync.Mutex
	sampleMu        sync.Mutex
	releaseMu       sync.Mutex
	workflowMu      sync.Mutex
	featureMu       sync.Mutex
	featureCacheKey string
	featureCache    *featureExplorerIndex
	cancels         map[string]context.CancelFunc
	sem             chan struct{}
}

func NewManager(cfg Config) (*Manager, error) {
	if cfg.DataDir == "" {
		return nil, fmt.Errorf("data dir is required")
	}
	if cfg.DockerBin == "" {
		cfg.DockerBin = "docker"
	}
	if cfg.MaxConcurrentJobs < 1 {
		cfg.MaxConcurrentJobs = 2
	}
	if cfg.MaxUploadBytes <= 0 {
		cfg.MaxUploadBytes = 2 << 30
	}
	cfg.ConfigsDir = discoverConfigsDir(cfg.ConfigsDir)
	if strings.TrimSpace(cfg.PathwayMapPath) == "" {
		cfg.PathwayMapPath = discoverPathwayMap(cfg.LibraryDir)
	}
	var store *Store
	var err error
	if strings.TrimSpace(cfg.DatabaseURL) != "" {
		store, err = NewPostgresStore(cfg.DatabaseURL)
	} else {
		store, err = NewStore(filepath.Join(cfg.DataDir, "isometatlas.db"))
	}
	if err != nil {
		return nil, err
	}
	manager := &Manager{
		cfg:     cfg,
		store:   store,
		runner:  &Runner{EngineBin: cfg.EngineBin, DockerBin: cfg.DockerBin},
		cancels: make(map[string]context.CancelFunc),
		sem:     make(chan struct{}, cfg.MaxConcurrentJobs),
	}
	if err := manager.recoverInterrupted(); err != nil {
		_ = store.Close()
		return nil, err
	}
	return manager, nil
}

// recoverInterrupted marks jobs and runs that were in flight when the API
// stopped as failed. Both can be retried afterwards; no run directory is
// silently reused or overwritten.
func (m *Manager) recoverInterrupted() error {
	ts := now()
	for _, job := range m.store.List() {
		if job.Status == StatusQueued || job.Status == StatusRunning {
			code := -1
			job.Status = StatusFailed
			job.FinishedAt = ts
			job.ExitCode = &code
			job.Error = "interrupted by API restart; retry to run again"
			if err := m.store.Save(job); err != nil {
				return err
			}
		}
	}
	for _, run := range m.store.ListRuns("") {
		if run.Status != StatusQueued && run.Status != StatusRunning {
			continue
		}
		run.Status = StatusFailed
		run.FinishedAt = ts
		run.Error = "interrupted by API restart; retry the run"
		for i := range run.Steps {
			switch run.Steps[i].Status {
			case StepRunning:
				run.Steps[i].Status = StepFailed
				run.Steps[i].Error = "interrupted by API restart"
			case StepPending:
				run.Steps[i].Status = StepSkipped
			}
		}
		if err := m.store.SaveRun(run); err != nil {
			return err
		}
	}
	for _, step := range m.store.ListWorkflowSteps("") {
		if step.State != WorkflowRunning {
			continue
		}
		step.State = WorkflowFailed
		step.Error = "interrupted by API restart; retry this step"
		step.UpdatedAt = ts
		if err := m.store.SaveWorkflowStep(step); err != nil {
			return err
		}
		_ = m.store.AddWorkflowEvent(step.RunID, step.StepKey, "step_failed", "system", "interrupted by API restart", map[string]any{
			"attempt": step.Attempt,
			"error":   step.Error,
		})
		if run, ok := m.store.GetRun(step.RunID); ok && run.Status != StatusFailed {
			run.Status = StatusFailed
			run.Error = fmt.Sprintf("step %s interrupted by API restart; retry the step", step.StepKey)
			if err := m.store.SaveRun(run); err != nil {
				return err
			}
		}
	}
	return nil
}

func (m *Manager) DataDir() string { return m.cfg.DataDir }

func (m *Manager) MaxUploadBytes() int64 { return m.cfg.MaxUploadBytes }

func (m *Manager) Create(kind string, req map[string]any) (*Job, error) {
	switch kind {
	case "associate_batch":
		if _, err := buildAssociateBatch(req, m.cfg.EngineBin); err != nil {
			return nil, err
		}
	case "openms_featurefinder":
		if _, err := buildFeatureFinder(req, m.cfg.DockerBin, m.cfg.OpenMSRoot); err != nil {
			return nil, err
		}
	case "isotope_pairing":
		if _, err := buildIsotopeJob(req, m.cfg.EngineBin); err != nil {
			return nil, err
		}
	case "ms2_mirror":
		if _, err := buildMs2MirrorJob(req, m.cfg.EngineBin); err != nil {
			return nil, err
		}
	case "feature_network":
		if _, err := buildFeatureNetworkJob(req, m.cfg.EngineBin); err != nil {
			return nil, err
		}
	case "openms_consensus":
		if _, err := buildOpenMSConsensus(req, m.cfg.DockerBin, m.cfg.OpenMSRoot); err != nil {
			return nil, err
		}
	case "library_match":
		if _, err := buildLibraryMatchJob(req, m.cfg.EngineBin); err != nil {
			return nil, err
		}
	default:
		return nil, fmt.Errorf("unsupported job kind %q", kind)
	}

	job := &Job{
		ID:        newID(),
		Kind:      kind,
		Status:    StatusQueued,
		CreatedAt: now(),
		Attempt:   1,
		// The caller may keep and mutate the request map after Create returns;
		// the goroutine must read an independent copy.
		Request: cloneRequest(req),
	}
	if err := m.store.Save(job); err != nil {
		return nil, err
	}
	snapshot := cloneJob(job)
	go m.runStandalone(job)
	return snapshot, nil
}

func (m *Manager) runStandalone(job *Job) {
	ctx, cancel := context.WithCancel(context.Background())
	m.mu.Lock()
	m.cancels[job.ID] = cancel
	m.mu.Unlock()
	defer func() {
		cancel()
		m.mu.Lock()
		delete(m.cancels, job.ID)
		m.mu.Unlock()
	}()
	m.executeJob(ctx, job)
}

// RetryJob creates a fresh attempt of a failed/cancelled standalone job with
// the same kind and request. Jobs that belong to a run must be retried via the
// run endpoint so the run step bookkeeping stays consistent.
func (m *Manager) RetryJob(id string) (*Job, error) {
	old, ok := m.store.Get(id)
	if !ok {
		return nil, notFoundf("job %q not found", id)
	}
	if old.RunID != "" && old.Step != "" {
		return nil, conflictf("job %q belongs to run %q step %q; retry the run instead", old.ID, old.RunID, old.Step)
	}
	if old.Status != StatusFailed && old.Status != StatusCancelled {
		return nil, conflictf("job %q is %s; only failed or cancelled jobs can be retried", old.ID, old.Status)
	}
	attempt := old.Attempt + 1
	if attempt < 2 {
		attempt = 2
	}
	request := cloneRequest(old.Request)
	if old.Kind == "library_match" {
		if outDir, _ := request["out_dir"].(string); outDir != "" {
			request["out_dir"] = outDir + "-retry-" + randomHex(3)
		}
	}
	job := &Job{
		ID:        newID(),
		Kind:      old.Kind,
		Status:    StatusQueued,
		CreatedAt: now(),
		Attempt:   attempt,
		RetryOf:   old.ID,
		Request:   request,
		ProjectID: old.ProjectID,
		RunID:     old.RunID,
	}
	if err := m.store.Save(job); err != nil {
		return nil, err
	}
	snapshot := cloneJob(job)
	go m.runStandalone(job)
	return snapshot, nil
}

func (m *Manager) Get(id string) (*Job, bool) {
	return m.store.Get(id)
}

func (m *Manager) List() []*Job {
	return m.store.List()
}

func (m *Manager) Cancel(id string) error {
	m.mu.Lock()
	cancel, ok := m.cancels[id]
	m.mu.Unlock()
	if !ok {
		return fmt.Errorf("job %s is not running", id)
	}
	cancel()
	return nil
}

func (m *Manager) executeJob(ctx context.Context, job *Job) {
	select {
	case m.sem <- struct{}{}:
	case <-ctx.Done():
		m.finish(job, StatusCancelled, -1, "cancelled before start")
		return
	}
	defer func() { <-m.sem }()

	job.Status = StatusRunning
	job.StartedAt = now()
	_ = m.store.Save(job)
	logPath := filepath.Join(m.cfg.DataDir, "jobs", job.ID+".log")
	_ = os.MkdirAll(filepath.Dir(logPath), 0o755)
	logFile, err := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		m.finish(job, StatusFailed, -1, "open log: "+err.Error())
		return
	}
	defer logFile.Close()
	job.LogPath = logPath

	var result execResult
	switch job.Kind {
	case "associate_batch":
		result = m.runAssociate(ctx, job, logFile)
	case "openms_featurefinder":
		result = m.runFeatureFinder(ctx, job, logFile)
	case "isotope_pairing":
		result = m.runRustJob(ctx, job, logFile, buildIsotopeJob)
	case "ms2_mirror":
		result = m.runRustJob(ctx, job, logFile, buildMs2MirrorJob)
	case "feature_network":
		result = m.runRustJob(ctx, job, logFile, buildFeatureNetworkJob)
	case "openms_consensus":
		result = m.runConsensus(ctx, job, logFile)
	case "library_match":
		result = m.runRustJob(ctx, job, logFile, buildLibraryMatchJob)
	default:
		result = execResult{ExitCode: -1, Err: fmt.Errorf("unsupported job kind %s", job.Kind)}
	}

	status := StatusSucceeded
	if result.Err != nil {
		status = StatusFailed
	}
	if ctx.Err() != nil {
		status = StatusCancelled
	}
	errText := ""
	if result.Err != nil {
		errText = result.Err.Error()
	}
	m.finish(job, status, result.ExitCode, errText)
}

func (m *Manager) runAssociate(ctx context.Context, job *Job, logFile *os.File) execResult {
	spec, err := buildAssociateBatch(job.Request, m.cfg.EngineBin)
	if err != nil {
		return execResult{ExitCode: -1, Err: err}
	}
	job.RunDir = spec.RunDir
	job.Command = append([]string{spec.Exec.Name}, spec.Exec.Args...)
	job.Artifacts = existingArtifacts(spec.Artifacts)
	_ = m.store.Save(job)
	res := m.runner.Run(ctx, spec.Exec, logFile)
	job.Artifacts = existingArtifacts(spec.Artifacts)
	_ = m.store.Save(job)
	return res
}

func (m *Manager) runRustJob(
	ctx context.Context,
	job *Job,
	logFile *os.File,
	build func(map[string]any, string) (rustJobSpec, error),
) execResult {
	spec, err := build(job.Request, m.cfg.EngineBin)
	if err != nil {
		return execResult{ExitCode: -1, Err: err}
	}
	job.RunDir = spec.RunDir
	job.Command = append([]string{spec.Exec.Name}, spec.Exec.Args...)
	job.Artifacts = existingArtifacts(spec.Artifacts)
	_ = m.store.Save(job)
	res := m.runner.Run(ctx, spec.Exec, logFile)
	job.Artifacts = existingArtifacts(spec.Artifacts)
	_ = m.store.Save(job)
	return res
}

func (m *Manager) runFeatureFinder(ctx context.Context, job *Job, logFile *os.File) execResult {
	spec, err := buildFeatureFinder(job.Request, m.cfg.DockerBin, m.cfg.OpenMSRoot)
	if err != nil {
		return execResult{ExitCode: -1, Err: err}
	}
	job.RunDir = spec.OutputRoot
	job.Artifacts = spec.Artifacts
	_ = m.store.Save(job)
	if err := os.MkdirAll(spec.OutputRoot, 0o755); err != nil {
		return execResult{ExitCode: -1, Err: fmt.Errorf("create output root: %w", err)}
	}

	locked := &lockedWriter{mu: &sync.Mutex{}, w: logFile}
	type outcome struct {
		SampleID string  `json:"sample_id"`
		Output   string  `json:"output"`
		ExitCode int     `json:"exit_code"`
		Error    string  `json:"error,omitempty"`
		Elapsed  float64 `json:"elapsed_seconds"`
	}
	outcomes := make([]outcome, len(spec.Steps))
	var wg sync.WaitGroup
	sem := make(chan struct{}, spec.Workers)
	for i, step := range spec.Steps {
		wg.Add(1)
		go func(i int, step openmsStep) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
			case <-ctx.Done():
				outcomes[i] = outcome{SampleID: step.SampleID, Output: step.OutputPath, ExitCode: -1, Error: "cancelled"}
				return
			}
			defer func() { <-sem }()
			if err := os.MkdirAll(filepath.Dir(step.OutputPath), 0o755); err != nil {
				outcomes[i] = outcome{SampleID: step.SampleID, Output: step.OutputPath, ExitCode: -1, Error: err.Error()}
				return
			}
			started := time.Now()
			execSpec := step.Spec
			if !spec.Native {
				execSpec.Args = withContainerName(execSpec.Args, containerName(job.ID, i))
			}
			res := m.runner.Run(ctx, execSpec, locked)
			o := outcome{
				SampleID: step.SampleID,
				Output:   step.OutputPath,
				ExitCode: res.ExitCode,
				Elapsed:  time.Since(started).Seconds(),
			}
			if res.Err != nil {
				o.Error = res.Err.Error()
			}
			outcomes[i] = o
		}(i, step)
	}
	wg.Wait()

	if ctx.Err() != nil && !spec.Native {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		for i := range spec.Steps {
			m.runner.Run(cleanupCtx, ExecSpec{
				Name: m.cfg.DockerBin,
				Args: []string{"rm", "-f", containerName(job.ID, i)},
			}, locked)
		}
		cancel()
	}

	sort.Slice(outcomes, func(i, j int) bool { return outcomes[i].SampleID < outcomes[j].SampleID })
	succeeded := 0
	for _, o := range outcomes {
		if o.ExitCode == 0 && o.Error == "" {
			succeeded++
		}
	}
	mode := "docker"
	if spec.Native {
		mode = "native"
	}
	summary := map[string]any{
		"job_id":    job.ID,
		"kind":      job.Kind,
		"mode":      mode,
		"image":     spec.Image,
		"params":    spec.Params,
		"workers":   spec.Workers,
		"threads":   spec.Threads,
		"total":     len(outcomes),
		"succeeded": succeeded,
		"failed":    len(outcomes) - succeeded,
		"samples":   outcomes,
	}
	if err := writeJSON(spec.Summary, summary); err != nil {
		return execResult{ExitCode: -1, Err: fmt.Errorf("write summary: %w", err)}
	}
	job.Artifacts = existingArtifacts(spec.Artifacts)
	_ = m.store.Save(job)
	if succeeded != len(outcomes) {
		return execResult{ExitCode: 1, Err: fmt.Errorf("%d of %d samples failed", len(outcomes)-succeeded, len(outcomes))}
	}
	return execResult{ExitCode: 0}
}

func (m *Manager) finish(job *Job, status Status, exitCode int, errText string) {
	job.Status = status
	job.FinishedAt = now()
	job.Error = errText
	job.ExitCode = &exitCode
	_ = m.store.Save(job)
	m.mu.Lock()
	delete(m.cancels, job.ID)
	m.mu.Unlock()
}

func existingArtifacts(paths []string) []string {
	out := make([]string, 0, len(paths))
	for _, p := range paths {
		if _, err := os.Stat(p); err == nil {
			out = append(out, p)
		}
	}
	return out
}

func writeJSON(path string, value any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func containerName(jobID string, index int) string {
	return fmt.Sprintf("isometatlas-%s-%d", jobID, index)
}

func withContainerName(args []string, name string) []string {
	if len(args) < 2 || args[0] != "run" {
		return args
	}
	out := make([]string, 0, len(args)+2)
	out = append(out, args[0], args[1], "--name", name)
	out = append(out, args[2:]...)
	return out
}

type lockedWriter struct {
	mu *sync.Mutex
	w  io.Writer
}

func (l *lockedWriter) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.w.Write(p)
}
