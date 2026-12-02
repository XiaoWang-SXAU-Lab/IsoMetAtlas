package jobs

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

type Config struct {
	DataDir           string
	EngineBin         string
	DockerBin         string
	OpenMSRoot        string
	MaxConcurrentJobs int
}

type Manager struct {
	cfg     Config
	store   *Store
	runner  *Runner
	mu      sync.Mutex
	cancels map[string]context.CancelFunc
	sem     chan struct{}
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
	store, err := NewStore(filepath.Join(cfg.DataDir, "jobs.json"))
	if err != nil {
		return nil, err
	}
	return &Manager{
		cfg:     cfg,
		store:   store,
		runner:  &Runner{EngineBin: cfg.EngineBin, DockerBin: cfg.DockerBin},
		cancels: make(map[string]context.CancelFunc),
		sem:     make(chan struct{}, cfg.MaxConcurrentJobs),
	}, nil
}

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
	default:
		return nil, fmt.Errorf("unsupported job kind %q", kind)
	}

	job := &Job{
		ID:        newID(),
		Kind:      kind,
		Status:    StatusQueued,
		CreatedAt: now(),
		// The caller may keep and mutate the request map after Create returns;
		// the goroutine must read an independent copy.
		Request: cloneRequest(req),
	}
	if err := m.store.Save(job); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	m.mu.Lock()
	m.cancels[job.ID] = cancel
	m.mu.Unlock()
	// Take the snapshot before the goroutine starts mutating the internal job;
	// cloning after `go m.execute` would race with status/started-at writes.
	snapshot := cloneJob(job)
	go m.execute(ctx, job)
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

func (m *Manager) execute(ctx context.Context, job *Job) {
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
