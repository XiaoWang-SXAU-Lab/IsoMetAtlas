package jobs

import (
	"fmt"
	"time"
)

type WorkflowRun struct {
	RunID         string `json:"run_id"`
	ExecutionMode string `json:"execution_mode"`
	Revision      int    `json:"revision"`
	ParentRunID   string `json:"parent_run_id,omitempty"`
	SupersededBy  string `json:"superseded_by,omitempty"`
	ChangedStep   string `json:"changed_step,omitempty"`
	CreatedAt     string `json:"created_at"`
	UpdatedAt     string `json:"updated_at"`
}

type WorkflowStep struct {
	RunID       string         `json:"run_id"`
	StepKey     string         `json:"step_key"`
	Position    int            `json:"position"`
	Title       string         `json:"title"`
	State       string         `json:"state"`
	Attempt     int            `json:"attempt"`
	Revision    int            `json:"revision"`
	Params      map[string]any `json:"params,omitempty"`
	ParamsHash  string         `json:"params_hash,omitempty"`
	InputHash   string         `json:"input_hash,omitempty"`
	OutputHash  string         `json:"output_hash,omitempty"`
	JobIDs      []string       `json:"job_ids,omitempty"`
	Artifacts   []string       `json:"artifacts,omitempty"`
	Reviewer    string         `json:"reviewer,omitempty"`
	ReviewNote  string         `json:"review_note,omitempty"`
	ReviewedAt  string         `json:"reviewed_at,omitempty"`
	StaleReason string         `json:"stale_reason,omitempty"`
	Error       string         `json:"error,omitempty"`
	UpdatedAt   string         `json:"updated_at"`
}

type WorkflowEvent struct {
	ID        string         `json:"id"`
	RunID     string         `json:"run_id"`
	StepKey   string         `json:"step_key,omitempty"`
	Event     string         `json:"event"`
	Actor     string         `json:"actor,omitempty"`
	Note      string         `json:"note,omitempty"`
	Payload   map[string]any `json:"payload,omitempty"`
	CreatedAt string         `json:"created_at"`
}

func (s *Store) SaveWorkflowRun(r *WorkflowRun) error {
	if r == nil || r.RunID == "" {
		return fmt.Errorf("workflow run_id is required")
	}
	if r.ExecutionMode == "" {
		r.ExecutionMode = "gated"
	}
	if r.Revision < 1 {
		r.Revision = 1
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.exec(`
		INSERT INTO workflow_runs (
			run_id, execution_mode, revision, parent_run_id, superseded_by,
			changed_step, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(run_id) DO UPDATE SET
			execution_mode = excluded.execution_mode,
			revision = excluded.revision,
			parent_run_id = excluded.parent_run_id,
			superseded_by = excluded.superseded_by,
			changed_step = excluded.changed_step,
			updated_at = excluded.updated_at`,
		r.RunID, r.ExecutionMode, r.Revision, r.ParentRunID, r.SupersededBy,
		r.ChangedStep, r.CreatedAt, r.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("save workflow run: %w", err)
	}
	return nil
}

func (s *Store) GetWorkflowRun(runID string) (*WorkflowRun, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	row := s.queryRow(`SELECT run_id, execution_mode, revision, parent_run_id, superseded_by, changed_step, created_at, updated_at
		FROM workflow_runs WHERE run_id = ?`, runID)
	r := &WorkflowRun{}
	if err := row.Scan(&r.RunID, &r.ExecutionMode, &r.Revision, &r.ParentRunID, &r.SupersededBy, &r.ChangedStep, &r.CreatedAt, &r.UpdatedAt); err != nil {
		return nil, false
	}
	return r, true
}

func (s *Store) SaveWorkflowStep(step *WorkflowStep) error {
	if step == nil || step.RunID == "" || step.StepKey == "" {
		return fmt.Errorf("workflow step run_id and step_key are required")
	}
	paramsJSON := mustJSON(step.Params)
	if step.Params == nil {
		paramsJSON = "{}"
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.exec(`
		INSERT INTO workflow_steps (
			run_id, step_key, position, title, state, attempt, revision,
			params_json, params_hash, input_hash, output_hash, job_ids_json,
			artifacts_json, reviewer, review_note, reviewed_at, stale_reason,
			error, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(run_id, step_key) DO UPDATE SET
			position = excluded.position,
			title = excluded.title,
			state = excluded.state,
			attempt = excluded.attempt,
			revision = excluded.revision,
			params_json = excluded.params_json,
			params_hash = excluded.params_hash,
			input_hash = excluded.input_hash,
			output_hash = excluded.output_hash,
			job_ids_json = excluded.job_ids_json,
			artifacts_json = excluded.artifacts_json,
			reviewer = excluded.reviewer,
			review_note = excluded.review_note,
			reviewed_at = excluded.reviewed_at,
			stale_reason = excluded.stale_reason,
			error = excluded.error,
			updated_at = excluded.updated_at`,
		step.RunID, step.StepKey, step.Position, step.Title, step.State,
		step.Attempt, step.Revision, paramsJSON, step.ParamsHash, step.InputHash,
		step.OutputHash, mustJSON(step.JobIDs), mustJSON(step.Artifacts),
		step.Reviewer, step.ReviewNote, step.ReviewedAt, step.StaleReason,
		step.Error, step.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("save workflow step: %w", err)
	}
	return nil
}

const workflowStepColumns = `run_id, step_key, position, title, state, attempt,
	revision, params_json, params_hash, input_hash, output_hash, job_ids_json,
	artifacts_json, reviewer, review_note, reviewed_at, stale_reason, error, updated_at`

func scanWorkflowStep(scanner interface{ Scan(...any) error }) (*WorkflowStep, error) {
	step := &WorkflowStep{}
	var paramsJSON, jobsJSON, artifactsJSON string
	if err := scanner.Scan(
		&step.RunID, &step.StepKey, &step.Position, &step.Title, &step.State,
		&step.Attempt, &step.Revision, &paramsJSON, &step.ParamsHash,
		&step.InputHash, &step.OutputHash, &jobsJSON, &artifactsJSON,
		&step.Reviewer, &step.ReviewNote, &step.ReviewedAt, &step.StaleReason,
		&step.Error, &step.UpdatedAt,
	); err != nil {
		return nil, err
	}
	step.Params = map[string]any{}
	decodeJSON(paramsJSON, &step.Params)
	if step.Params == nil {
		step.Params = map[string]any{}
	}
	step.JobIDs = []string{}
	decodeJSON(jobsJSON, &step.JobIDs)
	if step.JobIDs == nil {
		step.JobIDs = []string{}
	}
	step.Artifacts = []string{}
	decodeJSON(artifactsJSON, &step.Artifacts)
	if step.Artifacts == nil {
		step.Artifacts = []string{}
	}
	return step, nil
}

func (s *Store) GetWorkflowStep(runID, stepKey string) (*WorkflowStep, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	row := s.queryRow(`SELECT `+workflowStepColumns+` FROM workflow_steps WHERE run_id = ? AND step_key = ?`, runID, stepKey)
	step, err := scanWorkflowStep(row)
	if err != nil {
		return nil, false
	}
	return step, true
}

// ListWorkflowSteps returns steps for one run ordered by position, or all
// steps across runs when runID is empty (used for restart recovery).
func (s *Store) ListWorkflowSteps(runID string) []*WorkflowStep {
	s.mu.Lock()
	defer s.mu.Unlock()
	query := `SELECT ` + workflowStepColumns + ` FROM workflow_steps`
	args := []any{}
	if runID != "" {
		query += ` WHERE run_id = ?`
		args = append(args, runID)
	}
	query += ` ORDER BY run_id, position ASC`
	rows, err := s.query(query, args...)
	if err != nil {
		return []*WorkflowStep{}
	}
	defer rows.Close()
	out := make([]*WorkflowStep, 0)
	for rows.Next() {
		step, err := scanWorkflowStep(rows)
		if err != nil {
			continue
		}
		out = append(out, step)
	}
	return out
}

func (s *Store) AddWorkflowEvent(runID, stepKey, event, actor, note string, payload map[string]any) error {
	if runID == "" || event == "" {
		return fmt.Errorf("workflow event run_id and event are required")
	}
	createdAt := time.Now().UTC().Format(time.RFC3339Nano)
	id := "evt-" + time.Now().UTC().Format("20060102-150405.000000000") + "-" + randomHex(3)
	if payload == nil {
		payload = map[string]any{}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.exec(`
		INSERT INTO workflow_events (id, run_id, step_key, event, actor, note, payload_json, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		id, runID, stepKey, event, actor, note, mustJSON(payload), createdAt,
	)
	if err != nil {
		return fmt.Errorf("save workflow event: %w", err)
	}
	return nil
}

func (s *Store) ListWorkflowEvents(runID string) []*WorkflowEvent {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, err := s.query(`SELECT id, run_id, step_key, event, actor, note, payload_json, created_at
		FROM workflow_events WHERE run_id = ? ORDER BY created_at ASC, id ASC`, runID)
	if err != nil {
		return []*WorkflowEvent{}
	}
	defer rows.Close()
	out := make([]*WorkflowEvent, 0)
	for rows.Next() {
		event := &WorkflowEvent{}
		var payloadJSON string
		if err := rows.Scan(&event.ID, &event.RunID, &event.StepKey, &event.Event, &event.Actor, &event.Note, &payloadJSON, &event.CreatedAt); err != nil {
			continue
		}
		event.Payload = map[string]any{}
		decodeJSON(payloadJSON, &event.Payload)
		out = append(out, event)
	}
	return out
}
