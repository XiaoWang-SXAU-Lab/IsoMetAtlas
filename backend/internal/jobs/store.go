package jobs

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	_ "modernc.org/sqlite"
)

// Store persists jobs, projects, samples and runs in SQLite. A single SQLite
// file keeps local desktop deployments simple while still recording every
// mutation through durable transactions (no whole-file rewrites).
type Store struct {
	db *sql.DB
	mu sync.Mutex
}

func NewStore(path string) (*Store, error) {
	if strings.TrimSpace(path) == "" {
		return nil, fmt.Errorf("store path is required")
	}
	if path != ":memory:" && !strings.HasPrefix(path, "file:") {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return nil, fmt.Errorf("create store directory: %w", err)
		}
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("open sqlite store: %w", err)
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(`PRAGMA busy_timeout = 5000; PRAGMA journal_mode = WAL;`); err != nil {
		db.Close()
		return nil, fmt.Errorf("configure sqlite store: %w", err)
	}
	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

func (s *Store) migrate() error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS jobs (
			id TEXT PRIMARY KEY,
			kind TEXT NOT NULL,
			status TEXT NOT NULL,
			created_at TEXT NOT NULL,
			started_at TEXT NOT NULL DEFAULT '',
			finished_at TEXT NOT NULL DEFAULT '',
			request_json TEXT NOT NULL DEFAULT '{}',
			command_json TEXT NOT NULL DEFAULT '[]',
			run_dir TEXT NOT NULL DEFAULT '',
			log_path TEXT NOT NULL DEFAULT '',
			exit_code INTEGER,
			error TEXT NOT NULL DEFAULT '',
			artifacts_json TEXT NOT NULL DEFAULT '[]',
			notes_json TEXT NOT NULL DEFAULT '[]',
			project_id TEXT NOT NULL DEFAULT '',
			run_id TEXT NOT NULL DEFAULT '',
			step TEXT NOT NULL DEFAULT '',
			attempt INTEGER NOT NULL DEFAULT 1,
			retry_of TEXT NOT NULL DEFAULT ''
		);`,
		`CREATE INDEX IF NOT EXISTS idx_jobs_run ON jobs(run_id);`,
		`CREATE INDEX IF NOT EXISTS idx_jobs_project ON jobs(project_id);`,
		`CREATE TABLE IF NOT EXISTS projects (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL,
			description TEXT NOT NULL DEFAULT '',
			reference_sample TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS samples (
			project_id TEXT NOT NULL,
			sample_id TEXT NOT NULL,
			role TEXT NOT NULL,
			group_name TEXT NOT NULL,
			polarity TEXT NOT NULL,
			normalized_id TEXT NOT NULL,
			mzml_path TEXT NOT NULL,
			mzml_rel TEXT NOT NULL DEFAULT '',
			bytes INTEGER NOT NULL DEFAULT 0,
			sha256 TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL,
			PRIMARY KEY (project_id, sample_id)
		);`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_samples_norm
			ON samples(project_id, polarity, normalized_id);`,
		`CREATE TABLE IF NOT EXISTS runs (
			id TEXT PRIMARY KEY,
			project_id TEXT NOT NULL,
			status TEXT NOT NULL,
			created_at TEXT NOT NULL,
			started_at TEXT NOT NULL DEFAULT '',
			finished_at TEXT NOT NULL DEFAULT '',
			config_json TEXT NOT NULL DEFAULT '{}',
			reference_sample TEXT NOT NULL DEFAULT '',
			manifest_path TEXT NOT NULL DEFAULT '',
			work_root TEXT NOT NULL DEFAULT '',
			run_dir TEXT NOT NULL DEFAULT '',
			retry_of TEXT NOT NULL DEFAULT '',
			error TEXT NOT NULL DEFAULT '',
			steps_json TEXT NOT NULL DEFAULT '[]'
		);`,
		`CREATE INDEX IF NOT EXISTS idx_runs_project ON runs(project_id);`,
	}
	for _, stmt := range stmts {
		if _, err := s.db.Exec(stmt); err != nil {
			return fmt.Errorf("migrate store: %w", err)
		}
	}
	return nil
}

func mustJSON(value any) string {
	data, err := json.Marshal(value)
	if err != nil {
		return "null"
	}
	return string(data)
}

func decodeJSON(raw string, target any) {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "null" {
		return
	}
	_ = json.Unmarshal([]byte(raw), target)
}

// ---------------------------------------------------------------- jobs ----

func (s *Store) Save(j *Job) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if j == nil || j.ID == "" {
		return fmt.Errorf("job id is required")
	}
	attempt := j.Attempt
	if attempt < 1 {
		attempt = 1
	}
	var exitCode any
	if j.ExitCode != nil {
		exitCode = *j.ExitCode
	}
	_, err := s.db.Exec(`
		INSERT INTO jobs (
			id, kind, status, created_at, started_at, finished_at,
			request_json, command_json, run_dir, log_path, exit_code, error,
			artifacts_json, notes_json, project_id, run_id, step, attempt, retry_of
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			kind = excluded.kind, status = excluded.status, created_at = excluded.created_at,
			started_at = excluded.started_at, finished_at = excluded.finished_at,
			request_json = excluded.request_json, command_json = excluded.command_json,
			run_dir = excluded.run_dir, log_path = excluded.log_path,
			exit_code = excluded.exit_code, error = excluded.error,
			artifacts_json = excluded.artifacts_json, notes_json = excluded.notes_json,
			project_id = excluded.project_id, run_id = excluded.run_id,
			step = excluded.step, attempt = excluded.attempt, retry_of = excluded.retry_of`,
		j.ID, j.Kind, string(j.Status), j.CreatedAt, j.StartedAt, j.FinishedAt,
		mustJSON(j.Request), mustJSON(j.Command), j.RunDir, j.LogPath, exitCode, j.Error,
		mustJSON(j.Artifacts), mustJSON(j.Notes), j.ProjectID, j.RunID, j.Step, attempt, j.RetryOf,
	)
	if err != nil {
		return fmt.Errorf("save job: %w", err)
	}
	return nil
}

func scanJob(scanner interface{ Scan(...any) error }) (*Job, error) {
	var j Job
	var status, requestJSON, commandJSON, artifactsJSON, notesJSON string
	var exitCode sql.NullInt64
	if err := scanner.Scan(
		&j.ID, &j.Kind, &status, &j.CreatedAt, &j.StartedAt, &j.FinishedAt,
		&requestJSON, &commandJSON, &j.RunDir, &j.LogPath, &exitCode, &j.Error,
		&artifactsJSON, &notesJSON, &j.ProjectID, &j.RunID, &j.Step, &j.Attempt, &j.RetryOf,
	); err != nil {
		return nil, err
	}
	j.Status = Status(status)
	if exitCode.Valid {
		value := int(exitCode.Int64)
		j.ExitCode = &value
	}
	j.Request = map[string]any{}
	decodeJSON(requestJSON, &j.Request)
	decodeJSON(commandJSON, &j.Command)
	decodeJSON(artifactsJSON, &j.Artifacts)
	decodeJSON(notesJSON, &j.Notes)
	return &j, nil
}

const jobColumns = `id, kind, status, created_at, started_at, finished_at,
	request_json, command_json, run_dir, log_path, exit_code, error,
	artifacts_json, notes_json, project_id, run_id, step, attempt, retry_of`

func (s *Store) Get(id string) (*Job, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	row := s.db.QueryRow(`SELECT `+jobColumns+` FROM jobs WHERE id = ?`, id)
	j, err := scanJob(row)
	if err != nil {
		return nil, false
	}
	return j, true
}

func (s *Store) List() []*Job {
	return s.ListJobs("", "")
}

func (s *Store) ListJobs(projectID, runID string) []*Job {
	s.mu.Lock()
	defer s.mu.Unlock()
	query := `SELECT ` + jobColumns + ` FROM jobs`
	args := make([]any, 0, 2)
	where := make([]string, 0, 2)
	if projectID != "" {
		where = append(where, "project_id = ?")
		args = append(args, projectID)
	}
	if runID != "" {
		where = append(where, "run_id = ?")
		args = append(args, runID)
	}
	if len(where) > 0 {
		query += " WHERE " + strings.Join(where, " AND ")
	}
	query += " ORDER BY created_at DESC, id DESC"
	rows, err := s.db.Query(query, args...)
	if err != nil {
		return []*Job{}
	}
	defer rows.Close()
	out := make([]*Job, 0)
	for rows.Next() {
		j, err := scanJob(rows)
		if err != nil {
			continue
		}
		out = append(out, j)
	}
	return out
}

// ------------------------------------------------------------ projects ----

func (s *Store) CreateProject(p *Project) error {
	if p == nil || p.ID == "" {
		return fmt.Errorf("project id is required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(
		`INSERT INTO projects (id, name, description, reference_sample, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?)`,
		p.ID, p.Name, p.Description, p.ReferenceSample, p.CreatedAt, p.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("create project: %w", err)
	}
	return nil
}

func scanProject(scanner interface{ Scan(...any) error }) (*Project, error) {
	var p Project
	if err := scanner.Scan(&p.ID, &p.Name, &p.Description, &p.ReferenceSample, &p.CreatedAt, &p.UpdatedAt); err != nil {
		return nil, err
	}
	return &p, nil
}

func (s *Store) GetProject(id string) (*Project, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	row := s.db.QueryRow(
		`SELECT id, name, description, reference_sample, created_at, updated_at FROM projects WHERE id = ?`, id)
	p, err := scanProject(row)
	if err != nil {
		return nil, false
	}
	return p, true
}

func (s *Store) ListProjects() []*Project {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, err := s.db.Query(
		`SELECT id, name, description, reference_sample, created_at, updated_at FROM projects ORDER BY created_at DESC, id DESC`)
	if err != nil {
		return []*Project{}
	}
	defer rows.Close()
	out := make([]*Project, 0)
	for rows.Next() {
		p, err := scanProject(rows)
		if err != nil {
			continue
		}
		out = append(out, p)
	}
	return out
}

func (s *Store) UpdateProject(p *Project) error {
	if p == nil || p.ID == "" {
		return fmt.Errorf("project id is required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	res, err := s.db.Exec(
		`UPDATE projects SET name = ?, description = ?, reference_sample = ?, updated_at = ? WHERE id = ?`,
		p.Name, p.Description, p.ReferenceSample, p.UpdatedAt, p.ID,
	)
	if err != nil {
		return fmt.Errorf("update project: %w", err)
	}
	if affected, _ := res.RowsAffected(); affected == 0 {
		return ErrNotFound
	}
	return nil
}

// ------------------------------------------------------------- samples ----

func (s *Store) AddSample(sample *Sample) error {
	if sample == nil || sample.ProjectID == "" || sample.SampleID == "" {
		return fmt.Errorf("project_id and sample_id are required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(`
		INSERT INTO samples (
			project_id, sample_id, role, group_name, polarity, normalized_id,
			mzml_path, mzml_rel, bytes, sha256, created_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		sample.ProjectID, sample.SampleID, sample.Role, sample.Group, sample.Polarity,
		sample.NormalizedID, sample.MzMLPath, sample.MzMLRel, sample.Bytes, sample.SHA256, sample.CreatedAt,
	)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") ||
			strings.Contains(strings.ToLower(err.Error()), "constraint") {
			return conflictf("sample %q or normalized_id %q already exists in project", sample.SampleID, sample.NormalizedID)
		}
		return fmt.Errorf("add sample: %w", err)
	}
	return nil
}

const sampleColumns = `project_id, sample_id, role, group_name, polarity, normalized_id,
	mzml_path, mzml_rel, bytes, sha256, created_at`

func scanSample(scanner interface{ Scan(...any) error }) (*Sample, error) {
	var sample Sample
	if err := scanner.Scan(
		&sample.ProjectID, &sample.SampleID, &sample.Role, &sample.Group, &sample.Polarity,
		&sample.NormalizedID, &sample.MzMLPath, &sample.MzMLRel, &sample.Bytes, &sample.SHA256, &sample.CreatedAt,
	); err != nil {
		return nil, err
	}
	return &sample, nil
}

func (s *Store) GetSample(projectID, sampleID string) (*Sample, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	row := s.db.QueryRow(
		`SELECT `+sampleColumns+` FROM samples WHERE project_id = ? AND (sample_id = ? OR normalized_id = ?) LIMIT 1`,
		projectID, sampleID, sampleID,
	)
	sample, err := scanSample(row)
	if err != nil {
		return nil, false
	}
	return sample, true
}

func (s *Store) ListSamples(projectID string) []*Sample {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, err := s.db.Query(
		`SELECT `+sampleColumns+` FROM samples WHERE project_id = ? ORDER BY polarity, sample_id`, projectID)
	if err != nil {
		return []*Sample{}
	}
	defer rows.Close()
	out := make([]*Sample, 0)
	for rows.Next() {
		sample, err := scanSample(rows)
		if err != nil {
			continue
		}
		out = append(out, sample)
	}
	return out
}

func (s *Store) DeleteSample(projectID, sampleID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	res, err := s.db.Exec(`DELETE FROM samples WHERE project_id = ? AND sample_id = ?`, projectID, sampleID)
	if err != nil {
		return fmt.Errorf("delete sample: %w", err)
	}
	if affected, _ := res.RowsAffected(); affected == 0 {
		return notFoundf("sample %q not found", sampleID)
	}
	return nil
}

// ---------------------------------------------------------------- runs ----

func (s *Store) SaveRun(run *Run) error {
	if run == nil || run.ID == "" {
		return fmt.Errorf("run id is required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(`
		INSERT INTO runs (
			id, project_id, status, created_at, started_at, finished_at,
			config_json, reference_sample, manifest_path, work_root, run_dir,
			retry_of, error, steps_json
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			project_id = excluded.project_id, status = excluded.status,
			created_at = excluded.created_at, started_at = excluded.started_at,
			finished_at = excluded.finished_at, config_json = excluded.config_json,
			reference_sample = excluded.reference_sample,
			manifest_path = excluded.manifest_path, work_root = excluded.work_root,
			run_dir = excluded.run_dir, retry_of = excluded.retry_of,
			error = excluded.error, steps_json = excluded.steps_json`,
		run.ID, run.ProjectID, string(run.Status), run.CreatedAt, run.StartedAt, run.FinishedAt,
		mustJSON(run.Config), run.ReferenceSample, run.ManifestPath, run.WorkRoot, run.RunDir,
		run.RetryOf, run.Error, mustJSON(run.Steps),
	)
	if err != nil {
		return fmt.Errorf("save run: %w", err)
	}
	return nil
}

func scanRun(scanner interface{ Scan(...any) error }) (*Run, error) {
	var run Run
	var status, configJSON, stepsJSON string
	if err := scanner.Scan(
		&run.ID, &run.ProjectID, &status, &run.CreatedAt, &run.StartedAt, &run.FinishedAt,
		&configJSON, &run.ReferenceSample, &run.ManifestPath, &run.WorkRoot, &run.RunDir,
		&run.RetryOf, &run.Error, &stepsJSON,
	); err != nil {
		return nil, err
	}
	run.Status = Status(status)
	decodeJSON(configJSON, &run.Config)
	run.Steps = []RunStep{}
	decodeJSON(stepsJSON, &run.Steps)
	return &run, nil
}

const runColumns = `id, project_id, status, created_at, started_at, finished_at,
	config_json, reference_sample, manifest_path, work_root, run_dir,
	retry_of, error, steps_json`

func (s *Store) GetRun(id string) (*Run, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	row := s.db.QueryRow(`SELECT `+runColumns+` FROM runs WHERE id = ?`, id)
	run, err := scanRun(row)
	if err != nil {
		return nil, false
	}
	return run, true
}

func (s *Store) ListRuns(projectID string) []*Run {
	s.mu.Lock()
	defer s.mu.Unlock()
	query := `SELECT ` + runColumns + ` FROM runs`
	args := []any{}
	if projectID != "" {
		query += ` WHERE project_id = ?`
		args = append(args, projectID)
	}
	query += ` ORDER BY created_at DESC, id DESC`
	rows, err := s.db.Query(query, args...)
	if err != nil {
		return []*Run{}
	}
	defer rows.Close()
	out := make([]*Run, 0)
	for rows.Next() {
		run, err := scanRun(rows)
		if err != nil {
			continue
		}
		out = append(out, run)
	}
	return out
}
