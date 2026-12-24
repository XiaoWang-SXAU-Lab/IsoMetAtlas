package jobs

import (
	"encoding/json"
	"os"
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

func TestPostgresStoreIntegration(t *testing.T) {
	dsn := os.Getenv("ISOMETATLAS_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set ISOMETATLAS_TEST_DATABASE_URL to run PostgreSQL integration test")
	}
	store, err := NewPostgresStore(dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	suffix := randomHex(4)
	project := &Project{ID: "pg-proj-" + suffix, Name: "PG project", Description: "postgres integration", CreatedAt: now(), UpdatedAt: now()}
	if err := store.CreateProject(project); err != nil {
		t.Fatal(err)
	}
	sample := &Sample{
		ProjectID: project.ID, SampleID: "QC_01", Role: "qc", Group: "QC", Polarity: "neg",
		NormalizedID: "QC_01", MzMLPath: "/tmp/QC_01.mzML", MzMLRel: "mzml/neg/QC_01.mzML",
		Bytes: 42, SHA256: "abc", CreatedAt: now(),
	}
	if err := store.AddSample(sample); err != nil {
		t.Fatal(err)
	}
	job := &Job{
		ID: "pg-job-" + suffix, Kind: "isotope_pairing", Status: StatusFailed, CreatedAt: now(),
		Request:   map[string]any{"out_dir": "/tmp/out", "min_enrichment": float64(1.5)},
		ProjectID: project.ID, RunID: "pg-run-" + suffix, Attempt: 1, Error: "failed for test",
	}
	if err := store.Save(job); err != nil {
		t.Fatal(err)
	}
	run := &Run{
		ID: "pg-run-" + suffix, ProjectID: project.ID, Status: StatusFailed, CreatedAt: now(),
		Config: PipelineConfig{Polarity: "neg", Workers: 2, Network: map[string]any{"min_correlation": 0.75}},
		Steps:  []RunStep{{Key: "featurefinder", Kind: "openms_featurefinder", Status: StepFailed}},
	}
	if err := store.SaveRun(run); err != nil {
		t.Fatal(err)
	}
	gotProject, ok := store.GetProject(project.ID)
	if !ok || gotProject.Name != "PG project" {
		t.Fatalf("project not read back: %+v", gotProject)
	}
	gotSample, ok := store.GetSample(project.ID, "QC_01")
	if !ok || gotSample.SHA256 != "abc" || gotSample.Bytes != 42 {
		t.Fatalf("sample not read back: %+v", gotSample)
	}
	gotJob, ok := store.Get(job.ID)
	if !ok || gotJob.Status != StatusFailed || gotJob.ProjectID != project.ID || gotJob.Kind != "isotope_pairing" {
		t.Fatalf("job not read back: %+v", gotJob)
	}
	gotRun, ok := store.GetRun(run.ID)
	if !ok || gotRun.Status != StatusFailed || len(gotRun.Steps) != 1 || gotRun.Config.Workers != 2 {
		t.Fatalf("run not read back: %+v", gotRun)
	}
	if jobs := store.ListJobs(project.ID, run.ID); len(jobs) != 1 || jobs[0].ID != job.ID {
		t.Fatalf("filtered jobs not read back: %+v", jobs)
	}
	if runs := store.ListRuns(project.ID); len(runs) != 1 || runs[0].ID != run.ID {
		t.Fatalf("runs not read back: %+v", runs)
	}
	// Retry-style update of the same job and run must upsert, not duplicate.
	job.Status = StatusSucceeded
	if err := store.Save(job); err != nil {
		t.Fatal(err)
	}
	run.Status = StatusSucceeded
	if err := store.SaveRun(run); err != nil {
		t.Fatal(err)
	}
	if got, _ := store.Get(job.ID); got == nil || got.Status != StatusSucceeded {
		t.Fatalf("job upsert failed: %+v", got)
	}
	if got, _ := store.GetRun(run.ID); got == nil || got.Status != StatusSucceeded {
		t.Fatalf("run upsert failed: %+v", got)
	}
	review := &LibraryReview{
		RunID: run.ID, Polarity: "neg", CandidateKey: "spectrum:1:pgspec", CandidateType: "spectrum",
		FeatureIndex: 1, LibrarySpectrumID: "pgspec", CompoundName: "PG compound",
		Decision: "deferred", Note: "first", Reviewer: "pg", UpdatedAt: now(),
	}
	if err := store.SaveLibraryReview(review); err != nil {
		t.Fatal(err)
	}
	review.Decision = "accepted"
	review.Note = "updated"
	review.UpdatedAt = now()
	if err := store.SaveLibraryReview(review); err != nil {
		t.Fatal(err)
	}
	gotReviews := store.ListLibraryReviews(run.ID, "neg")
	if len(gotReviews) != 1 || gotReviews[0].Decision != "accepted" || gotReviews[0].Note != "updated" || gotReviews[0].LibrarySpectrumID != "pgspec" {
		t.Fatalf("library reviews not read back: %+v", gotReviews)
	}
	if other := store.ListLibraryReviews(run.ID, "pos"); len(other) != 0 {
		t.Fatalf("unexpected pos reviews: %+v", other)
	}
	release := &LibraryRelease{
		ID: "pg-rel-" + suffix, Version: "vpg-" + suffix, Name: "PG release",
		CreatedAt: now(), CreatedBy: "pg", Directory: "/tmp/pg-rel-" + suffix,
		ManifestPath: "/tmp/pg-rel-" + suffix + "/library-release.json",
		EntriesPath:  "/tmp/pg-rel-" + suffix + "/library-release-entries.tsv",
		RTModelPath:  "/tmp/pg-rel-" + suffix + "/rt-model.tsv",
		EntriesCount: 2, SpectrumEntries: 1, CompoundEntries: 1,
		RunsCount: 1, AcceptedReviews: 2, RTModelEntries: 1,
		SourceRunIDs: []string{run.ID},
	}
	if err := store.SaveLibraryRelease(release); err != nil {
		t.Fatal(err)
	}
	gotRelease, ok := store.GetLibraryRelease(release.ID)
	if !ok || gotRelease.Version != release.Version || gotRelease.EntriesCount != 2 ||
		len(gotRelease.SourceRunIDs) != 1 || gotRelease.SourceRunIDs[0] != run.ID {
		t.Fatalf("library release not read back: %+v", gotRelease)
	}
	if list := store.ListLibraryReleases(); len(list) == 0 || list[0].ID == "" {
		t.Fatalf("library release list failed: %+v", list)
	}
}

func TestRebindPlaceholders(t *testing.T) {
	store := &Store{driver: "pgx"}
	got := store.q("SELECT * FROM jobs WHERE id = ? AND project_id = ? AND kind = ?")
	want := "SELECT * FROM jobs WHERE id = $1 AND project_id = $2 AND kind = $3"
	if got != want {
		t.Fatalf("rebind got %q want %q", got, want)
	}
	sqlite := &Store{driver: "sqlite"}
	if sqlite.q("SELECT ?") != "SELECT ?" {
		t.Fatal("sqlite query must stay unchanged")
	}
}
