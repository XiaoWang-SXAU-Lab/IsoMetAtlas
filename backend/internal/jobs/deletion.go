package jobs

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func (m *Manager) managedPath(path string) (string, bool) {
	path = strings.TrimSpace(path)
	if path == "" {
		return "", false
	}
	dataRoot, err := filepath.Abs(m.cfg.DataDir)
	if err != nil {
		return "", false
	}
	if resolved, err := filepath.EvalSymlinks(dataRoot); err == nil {
		dataRoot = resolved
	}
	target, err := filepath.Abs(path)
	if err != nil {
		return "", false
	}
	if resolved, err := filepath.EvalSymlinks(target); err == nil {
		target = resolved
	}
	if target == dataRoot || !withinRoot(dataRoot, target) {
		return "", false
	}
	return target, true
}

func (m *Manager) runDeletionBlockers(run *Run) ([]*Job, error) {
	if run.Status == StatusRunning || run.Status == StatusQueued {
		return nil, conflictf("run %q is %s; cancel and wait before deleting", run.ID, run.Status)
	}
	m.mu.Lock()
	_, cancelling := m.cancels[run.ID]
	m.mu.Unlock()
	if cancelling {
		return nil, conflictf("run %q is still executing or cancelling; wait before deleting", run.ID)
	}
	jobs := m.store.ListJobs("", run.ID)
	for _, job := range jobs {
		if job.Status == StatusQueued || job.Status == StatusRunning {
			return nil, conflictf("run %q has active job %s (%s); cancel and wait before deleting", run.ID, job.ID, job.Status)
		}
	}
	for _, step := range m.store.ListWorkflowSteps(run.ID) {
		if step.State == WorkflowRunning {
			return nil, conflictf("run %q has workflow step %s running; cancel and wait before deleting", run.ID, step.StepKey)
		}
	}
	return jobs, nil
}

func (m *Manager) referencingLibraryReleases(runIDs map[string]bool) int {
	count := 0
	for _, release := range m.store.ListLibraryReleases() {
		for _, sourceID := range release.SourceRunIDs {
			if runIDs[sourceID] {
				count++
				break
			}
		}
	}
	return count
}

func removeOptionalManagedFile(m *Manager, path string) {
	if resolved, ok := m.managedPath(path); ok {
		_ = os.Remove(resolved)
	}
}

// DeleteRun removes one run's database records, run directory and job logs.
// Active runs/jobs/steps block deletion. Library releases referencing the run
// are immutable snapshots and are kept.
func (m *Manager) DeleteRun(runID string) (map[string]any, error) {
	run, ok := m.store.GetRun(runID)
	if !ok {
		return nil, notFoundf("run %q not found", runID)
	}
	jobs, err := m.runDeletionBlockers(run)
	if err != nil {
		return nil, err
	}
	runDirRemoved := false
	if strings.TrimSpace(run.RunDir) != "" {
		resolved, managed := m.managedPath(run.RunDir)
		if !managed {
			return nil, conflictf("refusing to delete run directory outside the managed data directory: %s", run.RunDir)
		}
		if err := os.RemoveAll(resolved); err != nil && !os.IsNotExist(err) {
			return nil, fmt.Errorf("remove run directory: %w", err)
		}
		runDirRemoved = true
	}
	if err := m.store.DeleteRunRecords(runID); err != nil {
		return nil, err
	}
	for _, job := range jobs {
		removeOptionalManagedFile(m, job.LogPath)
	}
	releases := m.referencingLibraryReleases(map[string]bool{runID: true})
	return map[string]any{
		"deleted": runID, "run_id": runID, "run_dir_removed": runDirRemoved,
		"jobs_deleted": len(jobs), "referencing_releases": releases,
	}, nil
}

// DeleteProject removes a project, all its runs (including legacy runs), their
// rows/directories/logs, samples and the managed project directory. Deletion is
// blocked if any job/step of any run is still active. Library releases are
// immutable snapshots and remain.
func (m *Manager) DeleteProject(projectID string) (map[string]any, error) {
	project, ok := m.store.GetProject(projectID)
	if !ok {
		return nil, notFoundf("project %q not found", projectID)
	}
	runs := m.store.ListRuns(projectID)
	runIDs := make([]string, 0, len(runs))
	runIDSet := map[string]bool{}
	runDirs := make([]string, 0, len(runs))
	jobLogs := make([]string, 0)
	jobCount := 0
	for _, run := range runs {
		jobs, err := m.runDeletionBlockers(run)
		if err != nil {
			return nil, err
		}
		runIDs = append(runIDs, run.ID)
		runIDSet[run.ID] = true
		jobCount += len(jobs)
		for _, job := range jobs {
			jobLogs = append(jobLogs, job.LogPath)
		}
		if strings.TrimSpace(run.RunDir) != "" {
			resolved, managed := m.managedPath(run.RunDir)
			if !managed {
				return nil, conflictf("refusing to delete run directory outside the managed data directory: %s", run.RunDir)
			}
			runDirs = append(runDirs, resolved)
		}
	}
	projectDir := filepath.Join(m.cfg.DataDir, "projects", projectID)
	projectDirResolved, managed := m.managedPath(projectDir)
	if !managed {
		return nil, conflictf("refusing to delete project directory outside the managed data directory: %s", projectDir)
	}
	for _, dir := range runDirs {
		if err := os.RemoveAll(dir); err != nil && !os.IsNotExist(err) {
			return nil, fmt.Errorf("remove run directory: %w", err)
		}
	}
	if err := os.RemoveAll(projectDirResolved); err != nil && !os.IsNotExist(err) {
		return nil, fmt.Errorf("remove project directory: %w", err)
	}
	if err := m.store.DeleteProjectRecords(projectID, runIDs); err != nil {
		return nil, err
	}
	for _, logPath := range jobLogs {
		removeOptionalManagedFile(m, logPath)
	}
	releases := m.referencingLibraryReleases(runIDSet)
	return map[string]any{
		"deleted": projectID, "project_id": projectID, "project_name": project.Name,
		"runs_deleted": len(runs), "jobs_deleted": jobCount, "referencing_releases": releases,
	}, nil
}
