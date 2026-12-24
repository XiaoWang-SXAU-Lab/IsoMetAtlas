package jobs

import (
	"encoding/json"
	"path/filepath"
	"reflect"
	"testing"
)

func TestStorePersistsProjectsSamplesRunsAndJobs(t *testing.T) {
	path := filepath.Join(t.TempDir(), "isometatlas.db")
	store, err := NewStore(path)
	if err != nil {
		t.Fatal(err)
	}
	p := &Project{ID: "p1", Name: "Project", Description: "desc", CreatedAt: now(), UpdatedAt: now()}
	if err := store.CreateProject(p); err != nil {
		t.Fatal(err)
	}
	s := &Sample{
		ProjectID: "p1", SampleID: "QC_01", Role: "qc", Group: "QC", Polarity: "neg",
		NormalizedID: "QC_01", MzMLPath: "/tmp/QC_01.mzML", MzMLRel: "mzml/neg/QC_01.mzML",
		Bytes: 42, SHA256: "abc", CreatedAt: now(),
	}
	if err := store.AddSample(s); err != nil {
		t.Fatal(err)
	}
	if err := store.AddSample(s); err == nil {
		t.Fatal("expected duplicate sample constraint error")
	}
	run := &Run{
		ID: "r1", ProjectID: "p1", Status: StatusQueued, CreatedAt: now(),
		Config: PipelineConfig{Polarity: "neg", Workers: 2, Network: map[string]any{"min_correlation": 0.75}},
		Steps:  []RunStep{{Key: "featurefinder", Kind: "openms_featurefinder", Status: StepPending}},
	}
	if err := store.SaveRun(run); err != nil {
		t.Fatal(err)
	}
	run.Status = StatusRunning
	run.Steps[0].Status = StepRunning
	run.Steps[0].JobID = "j1"
	if err := store.SaveRun(run); err != nil {
		t.Fatal(err)
	}
	job := &Job{
		ID: "j1", Kind: "openms_featurefinder", Status: StatusRunning, CreatedAt: now(),
		Request: map[string]any{"workers": float64(2)}, ProjectID: "p1", RunID: "r1",
		Step: "featurefinder", Attempt: 1, Command: []string{"tool", "--flag"},
	}
	if err := store.Save(job); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}

	reopened, err := NewStore(path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	gotProject, ok := reopened.GetProject("p1")
	if !ok || gotProject.Name != "Project" || gotProject.Description != "desc" {
		t.Fatalf("project not persisted: %+v", gotProject)
	}
	gotSample, ok := reopened.GetSample("p1", "QC_01")
	if !ok || gotSample.Bytes != 42 || gotSample.SHA256 != "abc" || gotSample.MzMLRel != "mzml/neg/QC_01.mzML" {
		t.Fatalf("sample not persisted: %+v", gotSample)
	}
	gotRun, ok := reopened.GetRun("r1")
	if !ok {
		t.Fatal("run not persisted")
	}
	if gotRun.Status != StatusRunning || gotRun.Steps[0].JobID != "j1" ||
		gotRun.Config.Workers != 2 || gotRun.Config.Network["min_correlation"] != 0.75 {
		t.Fatalf("run not persisted correctly: %+v", gotRun)
	}
	gotJob, ok := reopened.Get("j1")
	if !ok || gotJob.RunID != "r1" || gotJob.Step != "featurefinder" || gotJob.Attempt != 1 ||
		gotJob.ProjectID != "p1" || !reflect.DeepEqual(gotJob.Command, []string{"tool", "--flag"}) {
		t.Fatalf("job not persisted correctly: %+v", gotJob)
	}
	if len(reopened.ListJobs("p1", "r1")) != 1 || len(reopened.ListJobs("p1", "other")) != 0 {
		t.Fatal("job filtering failed")
	}
	if len(reopened.ListRuns("p1")) != 1 || len(reopened.ListRuns("other")) != 0 {
		t.Fatal("run filtering failed")
	}
	// Verify JSON shape is stable for API consumers.
	data, err := json.Marshal(gotRun)
	if err != nil {
		t.Fatal(err)
	}
	if len(data) == 0 {
		t.Fatal("empty run JSON")
	}
}
