package jobs

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

type deletionFixture struct {
	manager  *Manager
	project  *Project
	dataDir  string
	runID    string
	runDir   string
	logPath  string
	jobID    string
	releasID string
}

func seedDeletionFixture(t *testing.T) *deletionFixture {
	t.Helper()
	root := t.TempDir()
	dataDir := filepath.Join(root, "data")
	manager, err := NewManager(Config{DataDir: dataDir})
	if err != nil {
		t.Fatal(err)
	}
	project, err := manager.CreateProject("Deletion project", "delete test")
	if err != nil {
		t.Fatal(err)
	}
	fixture := &deletionFixture{manager: manager, project: project, dataDir: dataDir}
	fixture.seedRun(t, "run-del", StatusSucceeded)
	fixture.releasID = "release-del"
	if err := manager.store.SaveLibraryRelease(&LibraryRelease{
		ID: fixture.releasID, Version: "v1", Name: "Kept release", CreatedAt: now(),
		SourceRunIDs: []string{fixture.runID},
	}); err != nil {
		t.Fatal(err)
	}
	return fixture
}

func (f *deletionFixture) seedRun(t *testing.T, runID string, status Status) {
	t.Helper()
	runDir := filepath.Join(f.dataDir, "projects", f.project.ID, "runs", runID)
	writeExplorerFixture(t, filepath.Join(runDir, "consensus", "neg.tsv"), "#CONSENSUS\n")
	logPath := filepath.Join(f.dataDir, "jobs", "job-"+runID+".log")
	writeExplorerFixture(t, logPath, "job log\n")
	run := &Run{
		ID: runID, ProjectID: f.project.ID, Status: status, CreatedAt: now(),
		Config: PipelineConfig{Polarity: "neg"}, RunDir: runDir,
	}
	if err := f.manager.store.SaveRun(run); err != nil {
		t.Fatal(err)
	}
	job := &Job{
		ID: "job-" + runID, Kind: "openms_featurefinder", Status: StatusSucceeded,
		CreatedAt: now(), ProjectID: f.project.ID, RunID: runID, LogPath: logPath, RunDir: runDir,
	}
	if err := f.manager.store.Save(job); err != nil {
		t.Fatal(err)
	}
	if err := f.manager.store.SaveWorkflowRun(&WorkflowRun{
		RunID: runID, ExecutionMode: "gated", Revision: 1, CreatedAt: now(), UpdatedAt: now(),
	}); err != nil {
		t.Fatal(err)
	}
	if err := f.manager.store.SaveWorkflowStep(&WorkflowStep{
		RunID: runID, StepKey: WorkflowStepDesign, Position: 1, Title: "Design",
		State: WorkflowApproved, Attempt: 1, Revision: 1, UpdatedAt: now(),
	}); err != nil {
		t.Fatal(err)
	}
	if err := f.manager.store.AddWorkflowEvent(runID, WorkflowStepDesign, "step_approved", "qa", "ok", map[string]any{}); err != nil {
		t.Fatal(err)
	}
	if err := f.manager.store.SaveLibraryReview(&LibraryReview{
		RunID: runID, Polarity: "neg", CandidateKey: "spectrum:1:spec1", CandidateType: "spectrum",
		FeatureIndex: 1, LibrarySpectrumID: "spec1", Decision: "accepted", UpdatedAt: now(),
	}); err != nil {
		t.Fatal(err)
	}
	f.runID, f.runDir, f.logPath, f.jobID = runID, runDir, logPath, job.ID
}

func TestDeleteRunRemovesOwnedArtifactsAndKeepsReleases(t *testing.T) {
	fixture := seedDeletionFixture(t)
	result, err := fixture.manager.DeleteRun(fixture.runID)
	if err != nil {
		t.Fatal(err)
	}
	if result["deleted"] != fixture.runID || result["jobs_deleted"].(int) != 1 || result["referencing_releases"].(int) != 1 || result["run_dir_removed"] != true {
		t.Fatalf("unexpected delete result: %+v", result)
	}
	if _, ok := fixture.manager.store.GetRun(fixture.runID); ok {
		t.Fatal("run row should be deleted")
	}
	if _, ok := fixture.manager.store.Get(fixture.jobID); ok {
		t.Fatal("job row should be deleted")
	}
	if _, err := os.Stat(fixture.runDir); !os.IsNotExist(err) {
		t.Fatalf("run directory should be removed, stat err=%v", err)
	}
	if _, err := os.Stat(fixture.logPath); !os.IsNotExist(err) {
		t.Fatalf("job log should be removed, stat err=%v", err)
	}
	if steps := fixture.manager.store.ListWorkflowSteps(fixture.runID); len(steps) != 0 {
		t.Fatalf("workflow steps should be deleted: %+v", steps)
	}
	if events := fixture.manager.store.ListWorkflowEvents(fixture.runID); len(events) != 0 {
		t.Fatalf("workflow events should be deleted: %+v", events)
	}
	if reviews := fixture.manager.store.ListLibraryReviews(fixture.runID, ""); len(reviews) != 0 {
		t.Fatalf("reviews should be deleted: %+v", reviews)
	}
	if _, err := fixture.manager.GetProject(fixture.project.ID); err != nil {
		t.Fatalf("project should remain after deleting one run: %v", err)
	}
	if _, err := fixture.manager.GetLibraryRelease(fixture.releasID); err != nil {
		t.Fatalf("immutable release should remain: %v", err)
	}
}

func TestDeleteRunBlockedByActiveJobOrRunningStep(t *testing.T) {
	fixture := seedDeletionFixture(t)
	fixture.manager.store.Save(&Job{
		ID: "job-running", Kind: "feature_network", Status: StatusRunning, CreatedAt: now(),
		ProjectID: fixture.project.ID, RunID: fixture.runID,
	})
	if _, err := fixture.manager.DeleteRun(fixture.runID); err == nil || !errors.Is(err, ErrConflict) {
		t.Fatalf("expected conflict for active job, got %v", err)
	}
	if _, ok := fixture.manager.store.GetRun(fixture.runID); !ok {
		t.Fatal("blocked delete must keep run row")
	}
	if _, err := os.Stat(fixture.runDir); err != nil {
		t.Fatalf("blocked delete must keep run directory: %v", err)
	}
	// Mark job succeeded but step running: still blocked.
	fixture.manager.store.Save(&Job{
		ID: "job-running", Kind: "feature_network", Status: StatusSucceeded, CreatedAt: now(),
		ProjectID: fixture.project.ID, RunID: fixture.runID,
	})
	step, _ := fixture.manager.store.GetWorkflowStep(fixture.runID, WorkflowStepDesign)
	step.State = WorkflowRunning
	if err := fixture.manager.store.SaveWorkflowStep(step); err != nil {
		t.Fatal(err)
	}
	if _, err := fixture.manager.DeleteRun(fixture.runID); err == nil || !errors.Is(err, ErrConflict) {
		t.Fatalf("expected conflict for running workflow step, got %v", err)
	}
}

func TestDeleteRunRefusesUnmanagedDirectory(t *testing.T) {
	root := t.TempDir()
	dataDir := filepath.Join(root, "data")
	manager, err := NewManager(Config{DataDir: dataDir})
	if err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(root, "outside")
	writeExplorerFixture(t, filepath.Join(outside, "keep.txt"), "keep\n")
	run := &Run{
		ID: "run-outside", ProjectID: "p1", Status: StatusSucceeded, CreatedAt: now(),
		Config: PipelineConfig{Polarity: "neg"}, RunDir: outside,
	}
	if err := manager.store.SaveRun(run); err != nil {
		t.Fatal(err)
	}
	if _, err := manager.DeleteRun(run.ID); err == nil || !errors.Is(err, ErrConflict) {
		t.Fatalf("expected conflict for unmanaged run dir, got %v", err)
	}
	if _, err := os.Stat(filepath.Join(outside, "keep.txt")); err != nil {
		t.Fatalf("outside directory must not be deleted: %v", err)
	}
	if _, ok := manager.store.GetRun(run.ID); !ok {
		t.Fatal("run row must be kept when delete is refused")
	}
}

func TestDeleteProjectRemovesRunsSamplesAndDirectory(t *testing.T) {
	fixture := seedDeletionFixture(t)
	// Add a second (legacy-style) run and a managed sample.
	fixture.seedRun(t, "run-del-2", StatusSucceeded)
	source := filepath.Join(t.TempDir(), "QC_01.mzML")
	writeExplorerFixture(t, source, "<mzML/>")
	if _, err := fixture.manager.AddSample(fixture.project.ID, SampleInput{
		SampleID: "QC_01", Role: "qc", Polarity: "neg", NormalizedID: "QC_01", Group: "QC",
	}, source); err != nil {
		t.Fatal(err)
	}
	projectDir := filepath.Join(fixture.dataDir, "projects", fixture.project.ID)
	result, err := fixture.manager.DeleteProject(fixture.project.ID)
	if err != nil {
		t.Fatal(err)
	}
	if result["runs_deleted"].(int) != 2 || result["jobs_deleted"].(int) != 2 || result["referencing_releases"].(int) != 1 {
		t.Fatalf("unexpected project delete result: %+v", result)
	}
	if _, err := fixture.manager.GetProject(fixture.project.ID); err == nil {
		t.Fatal("project should be deleted")
	}
	if _, err := os.Stat(projectDir); !os.IsNotExist(err) {
		t.Fatalf("project directory should be removed, stat err=%v", err)
	}
	if runs := fixture.manager.store.ListRuns(fixture.project.ID); len(runs) != 0 {
		t.Fatalf("runs should be deleted: %+v", runs)
	}
	if jobs := fixture.manager.store.ListJobs(fixture.project.ID, ""); len(jobs) != 0 {
		t.Fatalf("jobs should be deleted: %+v", jobs)
	}
	if samples := fixture.manager.store.ListSamples(fixture.project.ID); len(samples) != 0 {
		t.Fatalf("samples should be deleted: %+v", samples)
	}
	if _, err := fixture.manager.GetLibraryRelease(fixture.releasID); err != nil {
		t.Fatalf("immutable release should remain: %v", err)
	}
	// Unknown ids return not found.
	if _, err := fixture.manager.DeleteProject("proj-missing"); err == nil || !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected not found project, got %v", err)
	}
	if _, err := fixture.manager.DeleteRun("run-missing"); err == nil || !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected not found run, got %v", err)
	}
}
