package jobs

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

var (
	ErrNotFound = errors.New("not found")
	ErrConflict = errors.New("conflict")
	ErrInvalid  = errors.New("invalid")
)

func invalidf(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalid, fmt.Sprintf(format, args...))
}

func notFoundf(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrNotFound, fmt.Sprintf(format, args...))
}

func conflictf(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrConflict, fmt.Sprintf(format, args...))
}

const DefaultOpenMSImage = "quay.io/biocontainers/openms:3.6.0--hc52dbad_0"

type Project struct {
	ID              string `json:"id"`
	Name            string `json:"name"`
	Description     string `json:"description,omitempty"`
	ReferenceSample string `json:"reference_sample,omitempty"`
	CreatedAt       string `json:"created_at"`
	UpdatedAt       string `json:"updated_at"`
}

type Sample struct {
	ProjectID      string            `json:"project_id"`
	SampleID       string            `json:"sample_id"`
	Role           string            `json:"role"`
	Group          string            `json:"group"`
	Polarity       string            `json:"polarity"`
	NormalizedID   string            `json:"normalized_id"`
	MzMLPath       string            `json:"mzml_path,omitempty"`
	MzMLRel        string            `json:"mzml_rel,omitempty"`
	Bytes          int64             `json:"bytes"`
	SHA256         string            `json:"sha256,omitempty"`
	InjectionOrder int               `json:"injection_order,omitempty"`
	Batch          string            `json:"batch,omitempty"`
	Metadata       map[string]string `json:"metadata,omitempty"`
	CreatedAt      string            `json:"created_at"`
}

type RunStep struct {
	Key    string `json:"key"`
	Kind   string `json:"kind"`
	JobID  string `json:"job_id,omitempty"`
	Status string `json:"status"`
	Error  string `json:"error,omitempty"`
}

const (
	StepPending   = "pending"
	StepRunning   = "running"
	StepSucceeded = "succeeded"
	StepFailed    = "failed"
	StepCancelled = "cancelled"
	StepSkipped   = "skipped"
)

type Run struct {
	ID              string         `json:"id"`
	ProjectID       string         `json:"project_id"`
	Status          Status         `json:"status"`
	CreatedAt       string         `json:"created_at"`
	StartedAt       string         `json:"started_at,omitempty"`
	FinishedAt      string         `json:"finished_at,omitempty"`
	Config          PipelineConfig `json:"config"`
	ReferenceSample string         `json:"reference_sample,omitempty"`
	ManifestPath    string         `json:"manifest_path,omitempty"`
	WorkRoot        string         `json:"work_root,omitempty"`
	RunDir          string         `json:"run_dir,omitempty"`
	RetryOf         string         `json:"retry_of,omitempty"`
	Error           string         `json:"error,omitempty"`
	Steps           []RunStep      `json:"steps,omitempty"`
}

// PipelineConfig is the user-facing configuration of a full run. Parameter
// maps are forwarded to the individual job builders, which apply their own
// defaults and validation.
type PipelineConfig struct {
	ExecutionMode   string         `json:"execution_mode,omitempty"`
	Polarity        string         `json:"polarity,omitempty"`
	ReferenceSample string         `json:"reference_sample,omitempty"`
	Image           string         `json:"image,omitempty"`
	Workers         int            `json:"workers,omitempty"`
	Threads         int            `json:"threads,omitempty"`
	FeatureFinder   map[string]any `json:"feature_finder,omitempty"`
	Association     map[string]any `json:"association,omitempty"`
	Isotope         map[string]any `json:"isotope,omitempty"`
	Mirror          map[string]any `json:"mirror,omitempty"`
	Network         map[string]any `json:"network,omitempty"`
}

func clonePipelineConfig(cfg PipelineConfig) PipelineConfig {
	out := cfg
	out.FeatureFinder = cloneRequest(cfg.FeatureFinder)
	out.Association = cloneRequest(cfg.Association)
	out.Isotope = cloneRequest(cfg.Isotope)
	out.Mirror = cloneRequest(cfg.Mirror)
	out.Network = cloneRequest(cfg.Network)
	return out
}

func cloneRun(r *Run) *Run {
	if r == nil {
		return nil
	}
	cp := *r
	cp.Config = clonePipelineConfig(r.Config)
	cp.Steps = append([]RunStep(nil), r.Steps...)
	return &cp
}

func newProjectID() string {
	return "proj-" + time.Now().UTC().Format("20060102-150405") + "-" + randomHex(3)
}

func newRunID() string {
	return "run-" + time.Now().UTC().Format("20060102-150405") + "-" + randomHex(3)
}

var validRoles = map[string]bool{
	"blank": true, "qc": true, "mock": true, "label": true,
	"standard": true, "unknown": true,
}

func normalizeRole(role string) (string, error) {
	value := strings.ToLower(strings.TrimSpace(role))
	if value == "" {
		return "unknown", nil
	}
	if !validRoles[value] {
		return "", invalidf("role must be one of blank, qc, mock, label, standard, unknown")
	}
	return value, nil
}

func defaultGroupForRole(role string) string {
	switch role {
	case "blank":
		return "Blank"
	case "qc":
		return "QC"
	case "mock":
		return "Mock"
	case "label":
		return "Label"
	case "standard":
		return "Standard"
	default:
		return "Unknown"
	}
}

func cloneSample(s *Sample) *Sample {
	if s == nil {
		return nil
	}
	cp := *s
	if s.Metadata != nil {
		cp.Metadata = make(map[string]string, len(s.Metadata))
		for k, v := range s.Metadata {
			cp.Metadata[k] = v
		}
	}
	return &cp
}

func cloneProject(p *Project) *Project {
	if p == nil {
		return nil
	}
	cp := *p
	return &cp
}
