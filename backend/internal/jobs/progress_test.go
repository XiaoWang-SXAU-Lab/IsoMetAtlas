package jobs

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWorkflowProgressFromArtifactsAndJobs(t *testing.T) {
	root := t.TempDir()
	manager := testManager(t, root, fakeEngine(t, root, ""), "")
	runDir := filepath.Join(root, "runs", "run-progress")
	manifestPath := filepath.Join(runDir, "dataset-manifest.json")
	manifest := `{"samples":[
		{"sample_id":"QC_01","polarity":"neg","role":"qc","normalized_id":"QC_01"},
		{"sample_id":"C12_01","polarity":"neg","role":"mock","normalized_id":"C12_01"},
		{"sample_id":"C13_01","polarity":"neg","role":"label","normalized_id":"C13_01"},
		{"sample_id":"BK_01","polarity":"neg","role":"blank","normalized_id":"BK_01"}
	]}`
	if err := os.MkdirAll(runDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(manifestPath, []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	run := &Run{ID: "run-progress", ProjectID: "proj", Status: StatusRunning, CreatedAt: now(), Config: PipelineConfig{Polarity: "neg"}, ManifestPath: manifestPath, RunDir: runDir}
	if err := manager.store.SaveRun(run); err != nil {
		t.Fatal(err)
	}
	step := &WorkflowStep{RunID: run.ID, StepKey: WorkflowStepFeatures, State: WorkflowRunning, Attempt: 1, UpdatedAt: now()}
	// No child job yet -> initial preparation.
	if p := manager.workflowStepProgress(run, step); p == nil || p.Stage != "feature_detection" || !p.Indeterminate {
		t.Fatalf("unexpected initial progress: %+v", p)
	}
	job0 := &Job{ID: "job-ff", Kind: "openms_featurefinder", Status: StatusRunning, CreatedAt: now(), Request: map[string]any{"polarity": "neg"}, ProjectID: "proj", RunID: run.ID, Step: WorkflowStepFeatures, Attempt: 1}
	if err := manager.store.Save(job0); err != nil {
		t.Fatal(err)
	}
	p1 := manager.workflowStepProgress(run, step)
	if p1 == nil || p1.Stage != "feature_detection" || p1.TotalUnits != 4 || p1.CompletedUnits != 0 || p1.ActiveJobID != "job-ff" {
		t.Fatalf("unexpected feature progress without files: %+v", p1)
	}
	if !strings.Contains(p1.Detail, "0 / 4 samples finished") {
		t.Fatalf("detail missing sample counts: %q", p1.Detail)
	}
	for _, name := range []string{"QC_01", "C12_01"} {
		path := filepath.Join(runDir, "features", "neg", "features", name+".featureXML")
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("<featureXML/>"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	p2 := manager.workflowStepProgress(run, step)
	if p2.CompletedUnits != 2 || p2.Percent <= p1.Percent || !strings.Contains(p2.Detail, "2 / 4 samples finished") {
		t.Fatalf("feature progress did not advance with outputs: before=%+v after=%+v", p1, p2)
	}
	job0.Status = StatusSucceeded
	if err := manager.store.Save(job0); err != nil {
		t.Fatal(err)
	}
	job1 := &Job{ID: "job-cons", Kind: "openms_consensus", Status: StatusRunning, CreatedAt: now(), Request: map[string]any{"polarity": "neg"}, ProjectID: "proj", RunID: run.ID, Step: WorkflowStepFeatures, Attempt: 1}
	if err := manager.store.Save(job1); err != nil {
		t.Fatal(err)
	}
	p3 := manager.workflowStepProgress(run, step)
	if p3.Stage != "consensus" || p3.Percent <= p2.Percent || !strings.Contains(p3.Label, "consensus") {
		t.Fatalf("unexpected consensus progress: %+v", p3)
	}
	job1.Status = StatusSucceeded
	if err := manager.store.Save(job1); err != nil {
		t.Fatal(err)
	}
	p4 := manager.workflowStepProgress(run, step)
	if p4.Stage != "finalizing" || p4.Percent < 98 {
		t.Fatalf("expected finalizing progress, got %+v", p4)
	}
}

func TestWorkflowProgressAssociationIsotopeAndQC(t *testing.T) {
	root := t.TempDir()
	manager := testManager(t, root, fakeEngine(t, root, ""), "")
	runDir := filepath.Join(root, "runs", "run-progress2")
	manifestPath := filepath.Join(runDir, "dataset-manifest.json")
	if err := os.MkdirAll(runDir, 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := `{"samples":[
		{"sample_id":"QC_01","polarity":"neg","role":"qc","normalized_id":"QC_01"},
		{"sample_id":"C12_01","polarity":"neg","role":"mock","normalized_id":"C12_01"}
	]}`
	if err := os.WriteFile(manifestPath, []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	run := &Run{ID: "run-progress2", ProjectID: "proj", Status: StatusRunning, CreatedAt: now(), Config: PipelineConfig{Polarity: "neg"}, ManifestPath: manifestPath, RunDir: runDir}
	if err := manager.store.SaveRun(run); err != nil {
		t.Fatal(err)
	}
	assocStep := &WorkflowStep{RunID: run.ID, StepKey: WorkflowStepAssociation, State: WorkflowRunning, Attempt: 1, UpdatedAt: now()}
	job := &Job{ID: "job-assoc", Kind: "associate_batch", Status: StatusRunning, CreatedAt: now(), Request: map[string]any{}, ProjectID: "proj", RunID: run.ID, Step: WorkflowStepAssociation, Attempt: 1}
	if err := manager.store.Save(job); err != nil {
		t.Fatal(err)
	}
	if p := manager.workflowStepProgress(run, assocStep); p.CompletedUnits != 0 || p.TotalUnits != 2 {
		t.Fatalf("unexpected association initial progress: %+v", p)
	}
	assignDir := filepath.Join(runDir, "associate", "assignments", "neg")
	if err := os.MkdirAll(assignDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(assignDir, "QC_01.assignments.csv"), []byte("a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	p := manager.workflowStepProgress(run, assocStep)
	if p.CompletedUnits != 1 || p.Percent <= 5 || !strings.Contains(p.Detail, "1 / 2 sample assignment tables") {
		t.Fatalf("association progress did not count files: %+v", p)
	}
	isoStep := &WorkflowStep{RunID: run.ID, StepKey: WorkflowStepIsotopeMirror, State: WorkflowRunning, Attempt: 1, UpdatedAt: now()}
	isoJob := &Job{ID: "job-iso", Kind: "isotope_pairing", Status: StatusRunning, CreatedAt: now(), Request: map[string]any{"out_dir": filepath.Join(runDir, "isotope", "neg")}, ProjectID: "proj", RunID: run.ID, Step: WorkflowStepIsotopeMirror, Attempt: 1}
	if err := manager.store.Save(isoJob); err != nil {
		t.Fatal(err)
	}
	ip := manager.workflowStepProgress(run, isoStep)
	if ip.Stage != "isotope_pairing" || ip.TotalUnits != 2 || !strings.Contains(ip.Detail, "Polarity neg") {
		t.Fatalf("unexpected isotope progress: %+v", ip)
	}
	isoJob.Status = StatusSucceeded
	if err := manager.store.Save(isoJob); err != nil {
		t.Fatal(err)
	}
	mirrorJob := &Job{ID: "job-mir", Kind: "ms2_mirror", Status: StatusRunning, CreatedAt: now(), Request: map[string]any{"out_dir": filepath.Join(runDir, "mirror", "neg")}, ProjectID: "proj", RunID: run.ID, Step: WorkflowStepIsotopeMirror, Attempt: 1}
	if err := manager.store.Save(mirrorJob); err != nil {
		t.Fatal(err)
	}
	mp := manager.workflowStepProgress(run, isoStep)
	if mp.Stage != "ms2_mirror" || mp.CompletedUnits != 1 || mp.Percent <= ip.Percent {
		t.Fatalf("unexpected mirror progress: %+v (previous %+v)", mp, ip)
	}
	qcStep := &WorkflowStep{RunID: run.ID, StepKey: WorkflowStepQC, State: WorkflowRunning, Attempt: 1, UpdatedAt: now()}
	qp := manager.workflowStepProgress(run, qcStep)
	if qp == nil || !qp.Indeterminate || qp.Stage != "qc_assessment" {
		t.Fatalf("unexpected QC progress: %+v", qp)
	}
}
