package jobs

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

type Status string

const (
	StatusQueued           Status = "queued"
	StatusRunning          Status = "running"
	StatusSucceeded        Status = "succeeded"
	StatusFailed           Status = "failed"
	StatusCancelled        Status = "cancelled"
	StatusAwaitingReview   Status = "awaiting_review"
	StatusReady            Status = "ready"
	StatusRevisionRequired Status = "revision_required"
	StatusStale            Status = "stale"
)

type Job struct {
	ID         string         `json:"id"`
	Kind       string         `json:"kind"`
	Status     Status         `json:"status"`
	CreatedAt  string         `json:"created_at"`
	StartedAt  string         `json:"started_at,omitempty"`
	FinishedAt string         `json:"finished_at,omitempty"`
	Request    map[string]any `json:"request,omitempty"`
	Command    []string       `json:"command,omitempty"`
	RunDir     string         `json:"run_dir,omitempty"`
	LogPath    string         `json:"log_path,omitempty"`
	ExitCode   *int           `json:"exit_code,omitempty"`
	Error      string         `json:"error,omitempty"`
	Artifacts  []string       `json:"artifacts,omitempty"`
	Notes      []string       `json:"notes,omitempty"`
	ProjectID  string         `json:"project_id,omitempty"`
	RunID      string         `json:"run_id,omitempty"`
	Step       string         `json:"step,omitempty"`
	Attempt    int            `json:"attempt,omitempty"`
	RetryOf    string         `json:"retry_of,omitempty"`
}

type execResult struct {
	ExitCode int
	Output   string
	Err      error
}

func now() string {
	return time.Now().UTC().Format(time.RFC3339)
}

func newID() string {
	return "job-" + time.Now().UTC().Format("20060102-150405") + "-" + randomHex(3)
}

func randomHex(n int) string {
	b := make([]byte, (n+1)/2)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%x", time.Now().UnixNano())
	}
	return hex.EncodeToString(b)[:n]
}

func stringParam(req map[string]any, key string, required bool, def string) (string, error) {
	v, ok := req[key]
	if !ok || v == nil {
		if required {
			return "", fmt.Errorf("missing required parameter %q", key)
		}
		return def, nil
	}
	switch x := v.(type) {
	case string:
		if required && strings.TrimSpace(x) == "" {
			return "", fmt.Errorf("parameter %q must not be empty", key)
		}
		return x, nil
	default:
		return "", fmt.Errorf("parameter %q must be a string", key)
	}
}

func floatParam(req map[string]any, key string, def float64) (float64, error) {
	v, ok := req[key]
	if !ok || v == nil {
		return def, nil
	}
	switch x := v.(type) {
	case float64:
		return x, nil
	case float32:
		return float64(x), nil
	case int:
		return float64(x), nil
	case json.Number:
		f, err := x.Float64()
		if err != nil {
			return 0, fmt.Errorf("parameter %q must be a number", key)
		}
		return f, nil
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(x), 64)
		if err != nil {
			return 0, fmt.Errorf("parameter %q must be a number", key)
		}
		return f, nil
	default:
		return 0, fmt.Errorf("parameter %q must be a number", key)
	}
}

func intParam(req map[string]any, key string, def int) (int, error) {
	f, err := floatParam(req, key, float64(def))
	if err != nil {
		return 0, err
	}
	if f != float64(int(f)) {
		return 0, fmt.Errorf("parameter %q must be an integer", key)
	}
	return int(f), nil
}

func boolParam(req map[string]any, key string, def bool) (bool, error) {
	v, ok := req[key]
	if !ok || v == nil {
		return def, nil
	}
	switch x := v.(type) {
	case bool:
		return x, nil
	case string:
		b, err := strconv.ParseBool(strings.TrimSpace(x))
		if err != nil {
			return false, fmt.Errorf("parameter %q must be a boolean", key)
		}
		return b, nil
	default:
		return false, fmt.Errorf("parameter %q must be a boolean", key)
	}
}

func paramsMap(req map[string]any, key string) (map[string]any, error) {
	v, ok := req[key]
	if !ok || v == nil {
		return map[string]any{}, nil
	}
	m, ok := v.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("parameter %q must be an object", key)
	}
	return m, nil
}

func validatePolarity(p string) error {
	switch p {
	case "pos", "neg", "both":
		return nil
	default:
		return errors.New(`polarity must be "pos", "neg", or "both"`)
	}
}
