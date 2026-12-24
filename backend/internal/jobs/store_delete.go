package jobs

import (
	"fmt"
)

type deleteStatement struct {
	query string
	args  []any
}

func (s *Store) runDeleteTx(statements []deleteStatement) error {
	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("begin delete transaction: %w", err)
	}
	for _, statement := range statements {
		if _, err := tx.Exec(s.q(statement.query), statement.args...); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("delete statement failed: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit delete transaction: %w", err)
	}
	return nil
}

func runDeleteStatements(runID string) []deleteStatement {
	return []deleteStatement{
		{`DELETE FROM workflow_events WHERE run_id = ?`, []any{runID}},
		{`DELETE FROM workflow_steps WHERE run_id = ?`, []any{runID}},
		{`DELETE FROM workflow_runs WHERE run_id = ?`, []any{runID}},
		{`DELETE FROM library_reviews WHERE run_id = ?`, []any{runID}},
		{`DELETE FROM jobs WHERE run_id = ?`, []any{runID}},
		{`DELETE FROM runs WHERE id = ?`, []any{runID}},
	}
}

// DeleteRunRecords removes all persisted rows owned by one run.
func (s *Store) DeleteRunRecords(runID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.runDeleteTx(runDeleteStatements(runID))
}

// DeleteProjectRecords removes a project, its runs, their child rows, jobs and
// samples in one transaction.
func (s *Store) DeleteProjectRecords(projectID string, runIDs []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	statements := make([]deleteStatement, 0, len(runIDs)*6+3)
	for _, runID := range runIDs {
		statements = append(statements, runDeleteStatements(runID)...)
	}
	statements = append(statements,
		deleteStatement{`DELETE FROM runs WHERE project_id = ?`, []any{projectID}},
		deleteStatement{`DELETE FROM jobs WHERE project_id = ?`, []any{projectID}},
		deleteStatement{`DELETE FROM samples WHERE project_id = ?`, []any{projectID}},
		deleteStatement{`DELETE FROM projects WHERE id = ?`, []any{projectID}},
	)
	return s.runDeleteTx(statements)
}
