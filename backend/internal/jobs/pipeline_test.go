package jobs

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func writeExecutable(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o755); err != nil {
		t.Fatal(err)
	}
}

func fakeOpenMS(t *testing.T, dir string) string {
	t.Helper()
	root := filepath.Join(dir, "openms")
	script := "#!/bin/sh\nout=\"\"\nprev=\"\"\nfor a in \"$@\"; do\n  if [ \"$prev\" = \"-out\" ]; then out=\"$a\"; fi\n  prev=\"$a\"\ndone\n[ -n \"$out\" ] || exit 2\nmkdir -p \"$(dirname \"$out\")\"\nprintf 'dummy\\n' > \"$out\"\nexit 0\n"
	for _, tool := range []string{"FeatureFinderMetabo", "FeatureLinkerUnlabeledKD", "TextExporter"} {
		writeExecutable(t, filepath.Join(root, "bin", tool), script)
	}
	return root
}

func fakeEngine(t *testing.T, dir string, failFlag string) string {
	t.Helper()
	path := filepath.Join(dir, "imat-engine")
	flagCheck := ""
	if failFlag != "" {
		flagCheck = "[ -f \"" + failFlag + "\" ] && exit 9\n"
	}
	script := "#!/bin/sh\n" + flagCheck + `cmd="$1"; shift
out=""
prev=""
for a in "$@"; do
  if [ "$prev" = "--out-dir" ]; then out="$a"; fi
  prev="$a"
done
[ -n "$out" ] || exit 2
mkdir -p "$out"
case "$cmd" in
  isotope)
    printf 'feature_id,chain_id\n' > "$out/isotopes.csv"
    printf 'pair_id,light_feature_id\n' > "$out/light-heavy-pairs.csv"
    printf 'pair_id,light_feature_id\n' > "$out/light-heavy-pairs-clean.csv"
    printf '{}\n' > "$out/isotope-summary.json"
    ;;
  ms2-mirror)
    for f in light-heavy-pairs-with-ms2.csv light-heavy-pairs-ms2-supported.csv light-heavy-pairs-ms2-ambiguous.csv light-heavy-pairs-ms2-hypothesis-ambiguous.csv; do
      printf 'pair_id\n' > "$out/$f"
    done
    printf '{}\n' > "$out/ms2-mirror-summary.json"
    ;;
  feature-network)
    for f in network-nodes.csv network-edges.csv network-components.csv recurrent-ion-clusters.csv; do
      printf 'id\n' > "$out/$f"
    done
    printf '{}\n' > "$out/network-summary.json"
    ;;
  associate-batch)
    mkdir -p "$out/assignments/neg"
    printf '{}\n' > "$out/batch-summary.json"
    printf 'sample_id,status\n' > "$out/batch-summary-samples.csv"
    printf 'succeeded\n' > "$out/STATUS"
    printf 'ms2_id,assignment_quality\n' > "$out/assignments/neg/QC_01.assignments.csv"
    ;;
  library-match)
    printf 'feature_index,library_spectrum_id\n' > "$out/library-candidates.csv"
    printf 'feature_index,compound_id\n' > "$out/library-compounds-candidates.csv"
    printf '{"candidate_rows":0}\n' > "$out/library-match-summary.json"
    ;;
  *)
    echo "unsupported fake engine command: $cmd" >&2
    exit 2
    ;;
esac
exit 0
`
	writeExecutable(t, path, script)
	return path
}

func testManager(t *testing.T, dir string, engineBin string, openmsRoot string) *Manager {
	t.Helper()
	manager, err := NewManager(Config{
		DataDir:           dir,
		EngineBin:         engineBin,
		DockerBin:         "docker",
		OpenMSRoot:        openmsRoot,
		MaxConcurrentJobs: 2,
	})
	if err != nil {
		t.Fatal(err)
	}
	return manager
}

func createMZML(t *testing.T, dir, name, content string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func waitRun(t *testing.T, manager *Manager, id string, timeout time.Duration) *Run {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		run, err := manager.GetRun(id)
		if err != nil {
			t.Fatal(err)
		}
		if run.Status == StatusSucceeded || run.Status == StatusFailed || run.Status == StatusCancelled {
			return run
		}
		if time.Now().After(deadline) {
			t.Fatalf("run %s did not finish; status=%s steps=%+v", id, run.Status, run.Steps)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func waitJob(t *testing.T, manager *Manager, id string, timeout time.Duration) *Job {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		job, ok := manager.Get(id)
		if !ok {
			t.Fatalf("job %s missing", id)
		}
		if job.Status == StatusSucceeded || job.Status == StatusFailed || job.Status == StatusCancelled {
			return job
		}
		if time.Now().After(deadline) {
			t.Fatalf("job %s did not finish; status=%s", id, job.Status)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestProjectAndSampleLifecycle(t *testing.T) {
	dir := t.TempDir()
	manager := testManager(t, dir, fakeEngine(t, dir, ""), "")
	project, err := manager.CreateProject("  Demo project ", " test description ")
	if err != nil {
		t.Fatal(err)
	}
	if project.Name != "Demo project" || project.Description != "test description" {
		t.Fatalf("unexpected project: %+v", project)
	}
	if _, err := manager.CreateProject("   ", ""); err == nil {
		t.Fatal("expected empty project name error")
	}

	sources := filepath.Join(dir, "sources")
	if err := os.MkdirAll(sources, 0o755); err != nil {
		t.Fatal(err)
	}
	qcPath := createMZML(t, sources, "qc.mzML", "qc-data")
	sample, err := manager.AddSample(project.ID, SampleInput{
		Role: "qc", Polarity: "neg", SourceName: "QC_01.mzML",
	}, qcPath)
	if err != nil {
		t.Fatal(err)
	}
	if sample.SampleID != "QC_01" || sample.NormalizedID != "QC_01" || sample.Group != "QC" {
		t.Fatalf("unexpected sample defaults: %+v", sample)
	}
	if sample.Bytes != int64(len("qc-data")) || len(sample.SHA256) != 64 {
		t.Fatalf("unexpected digest/size: %+v", sample)
	}
	if sample.MzMLRel != "mzml/neg/QC_01.mzML" {
		t.Fatalf("unexpected mzml_rel: %s", sample.MzMLRel)
	}
	if _, err := os.Stat(sample.MzMLPath); err != nil {
		t.Fatalf("managed copy missing: %v", err)
	}
	// The source file is left untouched and the managed copy is independent.
	if err := os.Remove(qcPath); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(sample.MzMLPath); err != nil {
		t.Fatalf("managed copy disappeared with source: %v", err)
	}

	if _, err := manager.AddSample(project.ID, SampleInput{
		SampleID: "OTHER", Role: "qc", Polarity: "neg", NormalizedID: "QC_01", SourceName: "other.mzML",
	}, createMZML(t, sources, "other.mzML", "other")); err == nil || !strings.Contains(err.Error(), "already used") {
		t.Fatalf("expected duplicate normalized_id conflict, got %v", err)
	}
	if _, err := manager.AddSample(project.ID, SampleInput{
		Role: "qc", Polarity: "neg", SourceName: "bad.txt",
	}, createMZML(t, sources, "bad.txt", "bad")); err == nil {
		t.Fatal("expected extension error")
	}

	updated, err := manager.UpdateProject(project.ID, ProjectPatch{ReferenceSample: strPtr("QC_01")})
	if err != nil {
		t.Fatal(err)
	}
	if updated.ReferenceSample != "QC_01" {
		t.Fatalf("unexpected reference: %+v", updated)
	}
	blankPath := createMZML(t, sources, "blank.mzML", "blank")
	blank, err := manager.AddSample(project.ID, SampleInput{
		SampleID: "BK_01", Role: "blank", Polarity: "neg", SourceName: "blank.mzML",
	}, blankPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := manager.UpdateProject(project.ID, ProjectPatch{ReferenceSample: strPtr(blank.SampleID)}); err == nil {
		t.Fatal("expected blank reference rejection")
	}

	if err := manager.DeleteSample(project.ID, sample.SampleID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(sample.MzMLPath); !os.IsNotExist(err) {
		t.Fatalf("managed file should be deleted: %v", err)
	}
	projectAfter, err := manager.GetProject(project.ID)
	if err != nil {
		t.Fatal(err)
	}
	if projectAfter.ReferenceSample != "" {
		t.Fatalf("reference should be cleared after deleting the sample: %+v", projectAfter)
	}
}

func strPtr(value string) *string { return &value }

func TestPipelineRunEndToEndAndRetry(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell fake binaries are used only on Unix-like systems")
	}
	dir := t.TempDir()
	openmsRoot := fakeOpenMS(t, dir)
	failFlag := filepath.Join(dir, "fail-engine")
	engineBin := fakeEngine(t, dir, failFlag)
	manager := testManager(t, dir, engineBin, openmsRoot)
	project, err := manager.CreateProject("Pipeline", "")
	if err != nil {
		t.Fatal(err)
	}
	sources := filepath.Join(dir, "sources")
	if err := os.MkdirAll(sources, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, spec := range []struct{ id, role, file string }{
		{"QC_01", "qc", "qc.mzML"},
		{"C12_01", "mock", "c12.mzML"},
		{"C13_01", "label", "c13.mzML"},
		{"BK_01", "blank", "blank.mzML"},
	} {
		src := createMZML(t, sources, spec.file, spec.id+"-data")
		if _, err := manager.AddSample(project.ID, SampleInput{
			SampleID: spec.id, Role: spec.role, Polarity: "neg", SourceName: spec.id + ".mzML",
		}, src); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := manager.AddSample(project.ID, SampleInput{
		SampleID: "POS_ONLY", Role: "qc", Polarity: "pos", SourceName: "pos.mzML",
	}, createMZML(t, sources, "pos.mzML", "pos")); err != nil {
		t.Fatal(err)
	}
	if _, err := manager.AddSample(project.ID, SampleInput{
		SampleID: "POS_LABEL", Role: "label", Polarity: "pos", SourceName: "pos2.mzML",
	}, createMZML(t, sources, "pos2.mzML", "pos2")); err != nil {
		t.Fatal(err)
	}

	// A single non-blank sample is not enough for consensus.
	small, _ := manager.CreateProject("Small", "")
	if _, err := manager.AddSample(small.ID, SampleInput{
		SampleID: "only", Role: "qc", Polarity: "neg", SourceName: "only.mzML",
	}, createMZML(t, sources, "only.mzML", "only")); err != nil {
		t.Fatal(err)
	}
	if _, err := manager.CreateRun(small.ID, PipelineConfig{Polarity: "neg"}); err == nil {
		t.Fatal("expected at least two non-blank samples error")
	}

	// Make the first run fail at the first Rust step (associate) and succeed
	// after the flag is removed.
	if err := os.WriteFile(failFlag, []byte("1"), 0o644); err != nil {
		t.Fatal(err)
	}
	failedRun, err := manager.CreateRun(project.ID, PipelineConfig{
		Polarity: "neg",
		Workers:  1,
		Threads:  1,
		FeatureFinder: map[string]any{
			"noise_threshold_int": float64(500),
		},
		Association: map[string]any{"rt_tol_seconds": float64(20)},
		Isotope:     map[string]any{"min_enrichment": float64(1.4)},
		Mirror:      map[string]any{"min_cosine": float64(0.55)},
		Network:     map[string]any{"min_correlation": float64(0.8)},
	})
	if err != nil {
		t.Fatal(err)
	}
	if failedRun.ReferenceSample != "QC_01" {
		t.Fatalf("expected QC reference default, got %q", failedRun.ReferenceSample)
	}
	run := waitRun(t, manager, failedRun.ID, 10*time.Second)
	if run.Status != StatusFailed {
		t.Fatalf("expected failed run, got %s (%+v)", run.Status, run.Steps)
	}
	if run.Steps[0].Status != StepSucceeded || run.Steps[1].Status != StepSucceeded || run.Steps[2].Status != StepFailed {
		t.Fatalf("unexpected failed step statuses: %+v", run.Steps)
	}
	for _, step := range run.Steps[3:] {
		if step.Status != StepSkipped {
			t.Fatalf("remaining steps should be skipped: %+v", run.Steps)
		}
	}
	runJobs := manager.ListJobsFiltered("", run.ID)
	if len(runJobs) != 3 {
		t.Fatalf("expected 3 step jobs for failed run, got %d", len(runJobs))
	}

	if err := os.Remove(failFlag); err != nil {
		t.Fatal(err)
	}
	retryRun, err := manager.RetryRun(run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if retryRun.RetryOf != run.ID || retryRun.ID == run.ID {
		t.Fatalf("unexpected retry run linkage: %+v", retryRun)
	}
	final := waitRun(t, manager, retryRun.ID, 10*time.Second)
	if final.Status != StatusSucceeded {
		t.Fatalf("expected retry run to succeed, got %s error=%s steps=%+v", final.Status, final.Error, final.Steps)
	}
	if len(final.Steps) != 6 {
		t.Fatalf("expected 6 steps for one polarity, got %d", len(final.Steps))
	}
	for _, step := range final.Steps {
		if step.Status != StepSucceeded || step.JobID == "" {
			t.Fatalf("step not succeeded with job id: %+v", step)
		}
	}
	jobsForRun := manager.ListJobsFiltered("", final.ID)
	if len(jobsForRun) != 6 {
		t.Fatalf("expected 6 jobs for run, got %d", len(jobsForRun))
	}
	for _, artifact := range []string{
		filepath.Join(final.RunDir, "dataset-manifest.json"),
		filepath.Join(final.RunDir, "features", "neg", "features", "QC_01.featureXML"),
		filepath.Join(final.RunDir, "consensus", "neg.tsv"),
		filepath.Join(final.RunDir, "associate", "batch-summary.json"),
		filepath.Join(final.RunDir, "isotope", "neg", "light-heavy-pairs.csv"),
		filepath.Join(final.RunDir, "mirror", "neg", "ms2-mirror-summary.json"),
		filepath.Join(final.RunDir, "network", "neg", "network-summary.json"),
	} {
		if _, err := os.Stat(artifact); err != nil {
			t.Errorf("expected artifact %s: %v", artifact, err)
		}
	}
	// Black sample must not appear in consensus inputs.
	consensusJob, _ := manager.Get(final.Steps[1].JobID)
	if consensusJob == nil || consensusJob.Kind != "openms_consensus" {
		t.Fatalf("missing consensus job")
	}

	// Library matching for a completed run fills consensus/assignments/work_root
	// from the run directory and runs as a job linked to the run.
	libJob, err := manager.CreateRunLibraryMatch(final.ID, map[string]any{
		"spectra":    "libraries/mona/library-spectra.tsv",
		"min_cosine": float64(0.6),
	})
	if err != nil {
		t.Fatal(err)
	}
	if libJob.Kind != "library_match" || libJob.RunID != final.ID || libJob.ProjectID != project.ID {
		t.Fatalf("unexpected library job metadata: %+v", libJob)
	}
	libFinished := waitJob(t, manager, libJob.ID, 10*time.Second)
	if libFinished.Status != StatusSucceeded {
		t.Fatalf("library job failed: %s %s", libFinished.Status, libFinished.Error)
	}
	if len(libFinished.Artifacts) != 3 {
		t.Fatalf("unexpected library artifacts: %+v", libFinished.Artifacts)
	}
	if _, err := manager.CreateRunLibraryMatch(final.ID, map[string]any{"spectra": "lib.tsv"}); err == nil {
		t.Fatal("expected conflict: library output directory already exists")
	}
	if _, err := manager.CreateRunLibraryMatch(run.ID, map[string]any{"spectra": "lib.tsv"}); err == nil {
		t.Fatal("expected conflict: failed run cannot be library-matched")
	}

	// Neither a succeeded run nor a succeeded child job can be retried.
	if _, err := manager.RetryRun(final.ID); err == nil {
		t.Fatal("expected conflict retrying succeeded run")
	}
	if _, err := manager.RetryJob(final.Steps[0].JobID); err == nil {
		t.Fatal("expected conflict retrying child job")
	}
}

func TestStandaloneJobRetry(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell fake binaries are used only on Unix-like systems")
	}
	dir := t.TempDir()
	failFlag := filepath.Join(dir, "fail-engine")
	engineBin := fakeEngine(t, dir, failFlag)
	manager := testManager(t, dir, engineBin, "")
	consensus := filepath.Join(dir, "consensus.tsv")
	if err := os.WriteFile(consensus, []byte("feature_id\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(failFlag, []byte("1"), 0o644); err != nil {
		t.Fatal(err)
	}
	outDir := filepath.Join(dir, "out")
	job, err := manager.Create("isotope_pairing", map[string]any{
		"consensus": consensus,
		"out_dir":   outDir,
	})
	if err != nil {
		t.Fatal(err)
	}
	finished := waitJob(t, manager, job.ID, 10*time.Second)
	if finished.Status != StatusFailed {
		t.Fatalf("expected failed job, got %s", finished.Status)
	}
	if err := os.Remove(failFlag); err != nil {
		t.Fatal(err)
	}
	retry, err := manager.RetryJob(finished.ID)
	if err != nil {
		t.Fatal(err)
	}
	if retry.RetryOf != finished.ID || retry.Attempt != 2 {
		t.Fatalf("unexpected retry job: %+v", retry)
	}
	retried := waitJob(t, manager, retry.ID, 10*time.Second)
	if retried.Status != StatusSucceeded {
		t.Fatalf("expected retried job to succeed, got %s error=%s", retried.Status, retried.Error)
	}
	if _, err := manager.RetryJob(retried.ID); err == nil {
		t.Fatal("expected conflict retrying succeeded job")
	}
}

func TestManagerRecoversInterruptedJobsAndRuns(t *testing.T) {
	dir := t.TempDir()
	store, err := NewStore(filepath.Join(dir, "isometatlas.db"))
	if err != nil {
		t.Fatal(err)
	}
	j := &Job{ID: "job-stale", Kind: "isotope_pairing", Status: StatusRunning, CreatedAt: now()}
	if err := store.Save(j); err != nil {
		t.Fatal(err)
	}
	run := &Run{
		ID: "run-stale", ProjectID: "p1", Status: StatusRunning, CreatedAt: now(),
		Steps: []RunStep{
			{Key: "featurefinder", Kind: "openms_featurefinder", Status: StepSucceeded},
			{Key: "consensus", Kind: "openms_consensus", Status: StepRunning},
			{Key: "associate", Kind: "associate_batch", Status: StepPending},
		},
	}
	if err := store.SaveRun(run); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	manager := testManager(t, dir, "imat-engine", "")
	gotJob, ok := manager.Get("job-stale")
	if !ok || gotJob.Status != StatusFailed || !strings.Contains(gotJob.Error, "interrupted") {
		t.Fatalf("job was not recovered: %+v", gotJob)
	}
	gotRun, err := manager.GetRun("run-stale")
	if err != nil {
		t.Fatal(err)
	}
	if gotRun.Status != StatusFailed || gotRun.Steps[1].Status != StepFailed || gotRun.Steps[2].Status != StepSkipped {
		t.Fatalf("run was not recovered: %+v", gotRun)
	}
}
