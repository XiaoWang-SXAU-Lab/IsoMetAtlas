package jobs

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func workflowFakeOpenMS(t *testing.T, root string) string {
	t.Helper()
	dir := filepath.Join(root, "openms")
	script := `#!/bin/sh
out=""
prev=""
for a in "$@"; do
  if [ "$prev" = "-out" ]; then out="$a"; fi
  prev="$a"
done
[ -n "$out" ] || exit 2
mkdir -p "$(dirname "$out")"
case "$0" in
  *TextExporter)
    printf '#CONSENSUS\trt_cf\tmz_cf\tintensity_cf\tcharge_cf\twidth_cf\tquality_cf\trt_0\tmz_0\tintensity_0\tcharge_0\twidth_0\nCONSENSUS\t10.0\t100.0\t1000.0\t1\t0.0\t0.001\t10.0\t100.0\t1000.0\t1\t0.0\n' > "$out"
    ;;
  *)
    printf 'dummy\n' > "$out"
    ;;
esac
exit 0
`
	for _, tool := range []string{"FeatureFinderMetabo", "FeatureLinkerUnlabeledKD", "TextExporter"} {
		writeExecutable(t, filepath.Join(dir, "bin", tool), script)
	}
	return dir
}

func newWorkflowTestManager(t *testing.T, failFlag string) (*Manager, *Project) {
	t.Helper()
	return newWorkflowTestManagerWithRoot(t, t.TempDir(), failFlag)
}

func gatedConfig() PipelineConfig {
	return PipelineConfig{
		ExecutionMode: "gated", Polarity: "neg", ReferenceSample: "QC_1",
		Workers: 2, Threads: 1,
	}
}

func findWorkflowStep(t *testing.T, view *WorkflowView, key string) WorkflowStepView {
	t.Helper()
	for _, step := range view.Steps {
		if step.StepKey == key {
			return step
		}
	}
	t.Fatalf("workflow step %q not found", key)
	return WorkflowStepView{}
}

func waitWorkflowState(t *testing.T, manager *Manager, runID, stepKey, state string, timeout time.Duration) *WorkflowView {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		view, err := manager.GetWorkflow(runID)
		if err != nil {
			t.Fatal(err)
		}
		step := findWorkflowStep(t, view, stepKey)
		if step.State == state {
			return view
		}
		if step.State == WorkflowFailed && state != WorkflowFailed {
			t.Fatalf("step %s failed while waiting for %s: %s", stepKey, state, step.Error)
		}
		if time.Now().After(deadline) {
			t.Fatalf("step %s did not reach %s in time (state=%s error=%s)", stepKey, state, step.State, step.Error)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func approveAndRun(t *testing.T, manager *Manager, runID, stepKey string, params map[string]any) *WorkflowView {
	t.Helper()
	if _, err := manager.RunWorkflowStep(runID, stepKey, params, "tester"); err != nil {
		t.Fatalf("run %s: %v", stepKey, err)
	}
	waitWorkflowState(t, manager, runID, stepKey, WorkflowReviewRequired, 15*time.Second)
	view, err := manager.ApproveWorkflowStep(runID, stepKey, "tester", "ok")
	if err != nil {
		t.Fatalf("approve %s: %v", stepKey, err)
	}
	return view
}

func TestWorkflowHappyPathAndGates(t *testing.T) {
	manager, project := newWorkflowTestManager(t, "")
	view, err := manager.CreateWorkflowRun(project.ID, gatedConfig())
	if err != nil {
		t.Fatal(err)
	}
	if view.Status != StatusAwaitingReview || view.Revision != 1 || len(view.Steps) != 7 || view.CurrentStep != WorkflowStepDesign {
		t.Fatalf("unexpected initial workflow: %+v", view)
	}
	design := findWorkflowStep(t, view, WorkflowStepDesign)
	if design.State != WorkflowReviewRequired || len(design.Artifacts) != 1 || design.OutputHash == "" || len(design.AllowedActions) != 2 {
		t.Fatalf("unexpected design step: %+v", design)
	}
	firstCompute := findWorkflowStep(t, view, WorkflowStepFeatures)
	if firstCompute.State != WorkflowNotStarted || !firstCompute.Locked || len(firstCompute.AllowedActions) != 0 {
		t.Fatalf("downstream step must be locked initially: %+v", firstCompute)
	}
	if jobs := manager.ListJobsFiltered("", view.RunID); len(jobs) != 0 {
		t.Fatalf("creating a gated workflow must not start jobs: %+v", jobs)
	}
	// Backend gate: cannot run any compute step before design approval.
	if _, err := manager.RunWorkflowStep(view.RunID, WorkflowStepFeatures, nil, "tester"); err == nil {
		t.Fatal("expected gate rejection before design approval")
	}
	if _, err := manager.RunWorkflowStep(view.RunID, WorkflowStepDesign, nil, "tester"); err == nil {
		t.Fatal("expected design step to reject compute run")
	}
	view, err = manager.ApproveWorkflowStep(view.RunID, WorkflowStepDesign, "alice", "design reviewed")
	if err != nil {
		t.Fatal(err)
	}
	if view.Status != StatusReady || findWorkflowStep(t, view, WorkflowStepDesign).State != WorkflowApproved {
		t.Fatalf("unexpected view after design approval: %+v", view)
	}
	features := findWorkflowStep(t, view, WorkflowStepFeatures)
	if features.Locked || len(features.AllowedActions) == 0 || features.AllowedActions[0] != "run" {
		t.Fatalf("feature step should be runnable after design approval: %+v", features)
	}
	// Gate: step 3 stays locked while step 2 is not approved.
	if _, err := manager.RunWorkflowStep(view.RunID, WorkflowStepQC, nil, "tester"); err == nil {
		t.Fatal("expected QC gate rejection before features_consensus approval")
	}

	view, err = manager.RunWorkflowStep(view.RunID, WorkflowStepFeatures, map[string]any{
		"feature_finder": map[string]any{"noise_threshold_int": 750},
	}, "alice")
	if err != nil {
		t.Fatal(err)
	}
	if features := findWorkflowStep(t, view, WorkflowStepFeatures); features.State != WorkflowRunning {
		t.Fatalf("expected running feature step, got %+v", features)
	}
	view = waitWorkflowState(t, manager, view.RunID, WorkflowStepFeatures, WorkflowReviewRequired, 15*time.Second)
	features = findWorkflowStep(t, view, WorkflowStepFeatures)
	if features.OutputHash == "" || features.InputHash == "" || len(features.JobIDs) != 2 || len(features.Artifacts) < 2 {
		t.Fatalf("feature step missing hashes/jobs/artifacts: %+v", features)
	}
	if features.InputHash == features.OutputHash {
		t.Fatalf("input and output hashes should be distinct: %+v", features)
	}
	if params := features.Params["feature_finder"].(map[string]any); params["noise_threshold_int"] == nil {
		t.Fatalf("step params not stored: %+v", features.Params)
	}
	if _, err := manager.ApproveWorkflowStep(view.RunID, WorkflowStepQC, "alice", ""); err == nil {
		t.Fatal("expected cannot approve a not_started step")
	}
	view, err = manager.ApproveWorkflowStep(view.RunID, WorkflowStepFeatures, "alice", "features look reasonable")
	if err != nil {
		t.Fatal(err)
	}

	view = approveAndRun(t, manager, view.RunID, WorkflowStepQC, nil)
	qc := findWorkflowStep(t, view, WorkflowStepQC)
	if qc.OutputHash == "" || len(qc.Artifacts) != 1 {
		t.Fatalf("QC step missing artifact hash: %+v", qc)
	}
	run, _ := manager.store.GetRun(view.RunID)
	qcBytes, err := os.ReadFile(filepath.Join(run.RunDir, "qc", "qc-summary.json"))
	if err != nil {
		t.Fatal(err)
	}
	var qcSummary map[string]any
	if err := json.Unmarshal(qcBytes, &qcSummary); err != nil {
		t.Fatal(err)
	}
	if qcSummary["schema_version"] != "1.0" || qcSummary["polarities"] == nil {
		t.Fatalf("unexpected QC summary: %s", qcBytes)
	}

	view = approveAndRun(t, manager, view.RunID, WorkflowStepAssociation, nil)
	view = approveAndRun(t, manager, view.RunID, WorkflowStepIsotopeMirror, nil)
	view = approveAndRun(t, manager, view.RunID, WorkflowStepNetwork, nil)
	if findWorkflowStep(t, view, WorkflowStepNetwork).OutputHash == "" {
		t.Fatal("network step missing output hash")
	}
	if _, err := manager.RunWorkflowStep(view.RunID, WorkflowStepAnnotation, nil, "tester"); err == nil {
		t.Fatal("annotation step without spectra must fail validation")
	}
	view, err = manager.RunWorkflowStep(view.RunID, WorkflowStepAnnotation, map[string]any{
		"spectra":   "libraries/mona/library-spectra.tsv",
		"compounds": "libraries/kegg/library-compounds.tsv",
		"polarity":  "neg",
	}, "alice")
	if err != nil {
		t.Fatal(err)
	}
	view = waitWorkflowState(t, manager, view.RunID, WorkflowStepAnnotation, WorkflowReviewRequired, 15*time.Second)
	annotation := findWorkflowStep(t, view, WorkflowStepAnnotation)
	if annotation.OutputHash == "" || len(annotation.JobIDs) != 1 {
		t.Fatalf("annotation step missing outputs: %+v", annotation)
	}
	// Ensure the library job was attached to the workflow run/step.
	job, ok := manager.store.Get(annotation.JobIDs[0])
	if !ok || job.Kind != "library_match" || job.RunID != view.RunID || job.Step != WorkflowStepAnnotation {
		t.Fatalf("unexpected annotation job: %+v", job)
	}
	view, err = manager.ApproveWorkflowStep(view.RunID, WorkflowStepAnnotation, "alice", "all reviewed")
	if err != nil {
		t.Fatal(err)
	}
	if view.Status != StatusSucceeded || view.CurrentStep != "" {
		t.Fatalf("workflow should complete after final approval: %+v", view)
	}
	if _, err := manager.RunWorkflowStep(view.RunID, WorkflowStepFeatures, nil, "alice"); err == nil {
		t.Fatal("approved step must not be runnable again")
	}
	audit, err := manager.GetWorkflowAudit(view.RunID)
	if err != nil {
		t.Fatal(err)
	}
	events := audit["events"].([]*WorkflowEvent)
	eventsText, _ := json.Marshal(events)
	for _, want := range []string{`"event":"run_created"`, `"event":"step_started"`, `"event":"step_succeeded"`, `"event":"step_approved"`, `"event":"workflow_completed"`, `"output_hash"`, `"actor":"alice"`} {
		if !strings.Contains(string(eventsText), want) {
			t.Errorf("audit events missing %s: %s", want, eventsText)
		}
	}
	// Non-gated (auto) run must still be rejected by GetWorkflow.
	autoRun, err := manager.CreateRun(project.ID, PipelineConfig{Polarity: "neg", ReferenceSample: "QC_1", Workers: 2, Threads: 1})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := manager.GetWorkflow(autoRun.ID); err == nil {
		t.Fatal("expected auto run to be rejected by workflow view")
	}
}

func TestWorkflowRevisionRequestFailureRetryAndStale(t *testing.T) {
	root := t.TempDir()
	failFlag := filepath.Join(root, "fail-engine")
	manager, project := newWorkflowTestManagerWithRoot(t, root, failFlag)
	view, err := manager.CreateWorkflowRun(project.ID, gatedConfig())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := manager.ApproveWorkflowStep(view.RunID, WorkflowStepDesign, "alice", "ok"); err != nil {
		t.Fatal(err)
	}
	waitWorkflowState(t, manager, view.RunID, WorkflowStepFeatures, WorkflowNotStarted, time.Second)
	if _, err := manager.RunWorkflowStep(view.RunID, WorkflowStepFeatures, nil, "alice"); err != nil {
		t.Fatal(err)
	}
	waitWorkflowState(t, manager, view.RunID, WorkflowStepFeatures, WorkflowReviewRequired, 15*time.Second)
	// Request revision -> next gate stays locked.
	view, err = manager.RequestWorkflowStepRevision(view.RunID, WorkflowStepFeatures, "alice", "need a different noise threshold")
	if err != nil {
		t.Fatal(err)
	}
	features := findWorkflowStep(t, view, WorkflowStepFeatures)
	if features.State != WorkflowRevisionRequired || features.ReviewNote != "need a different noise threshold" || view.Status != StatusRevisionRequired {
		t.Fatalf("unexpected revision requested view: %+v", view)
	}
	if !findWorkflowStep(t, view, WorkflowStepQC).Locked {
		t.Fatal("QC must stay locked after revision request")
	}
	if _, err := manager.ApproveWorkflowStep(view.RunID, WorkflowStepFeatures, "alice", "ok"); err == nil {
		t.Fatal("revision_required step must not be approvable")
	}
	// Re-run with updated params; same run, attempt 2.
	oldOutputHash := features.OutputHash
	view, err = manager.RunWorkflowStep(view.RunID, WorkflowStepFeatures, map[string]any{
		"feature_finder": map[string]any{"noise_threshold_int": 900},
	}, "alice")
	if err != nil {
		t.Fatal(err)
	}
	view = waitWorkflowState(t, manager, view.RunID, WorkflowStepFeatures, WorkflowReviewRequired, 15*time.Second)
	features = findWorkflowStep(t, view, WorkflowStepFeatures)
	if features.Attempt != 2 || features.Params["feature_finder"].(map[string]any)["noise_threshold_int"] == nil || features.OutputHash == "" {
		t.Fatalf("unexpected rerun feature step: %+v", features)
	}
	if oldOutputHash == "" {
		t.Fatal("first attempt should have recorded an output hash")
	}
	// Make the association job fail at runtime, then retry the failed step.
	if err := os.WriteFile(failFlag, []byte("fail"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := manager.ApproveWorkflowStep(view.RunID, WorkflowStepFeatures, "alice", "ok"); err != nil {
		t.Fatal(err)
	}
	if _, err := manager.RunWorkflowStep(view.RunID, WorkflowStepQC, nil, "alice"); err != nil {
		t.Fatal(err)
	}
	waitWorkflowState(t, manager, view.RunID, WorkflowStepQC, WorkflowReviewRequired, 15*time.Second)
	if _, err := manager.ApproveWorkflowStep(view.RunID, WorkflowStepQC, "alice", "qc accepted"); err != nil {
		t.Fatal(err)
	}
	if _, err := manager.RunWorkflowStep(view.RunID, WorkflowStepAssociation, nil, "alice"); err != nil {
		t.Fatal(err)
	}
	view = waitWorkflowState(t, manager, view.RunID, WorkflowStepAssociation, WorkflowFailed, 15*time.Second)
	failed := findWorkflowStep(t, view, WorkflowStepAssociation)
	if failed.Error == "" || failed.Attempt != 1 || view.Status != StatusFailed {
		t.Fatalf("unexpected failed step state: %+v", view)
	}
	if err := os.Remove(failFlag); err != nil {
		t.Fatal(err)
	}
	if _, err := manager.RetryWorkflowStep(view.RunID, WorkflowStepAssociation, "alice"); err != nil {
		t.Fatal(err)
	}
	view = waitWorkflowState(t, manager, view.RunID, WorkflowStepAssociation, WorkflowReviewRequired, 15*time.Second)
	if findWorkflowStep(t, view, WorkflowStepAssociation).Attempt != 2 {
		t.Fatal("retry must increment attempt")
	}
	if _, err := manager.RetryWorkflowStep(view.RunID, WorkflowStepAssociation, "alice"); err == nil {
		t.Fatal("retry should reject non-failed step")
	}

	// Revise an approved upstream step: new child revision, old run + downstream stale.
	view, err = manager.ApproveWorkflowStep(view.RunID, WorkflowStepAssociation, "alice", "good")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := manager.RunWorkflowStep(view.RunID, WorkflowStepIsotopeMirror, nil, "alice"); err != nil {
		t.Fatal(err)
	}
	view = waitWorkflowState(t, manager, view.RunID, WorkflowStepIsotopeMirror, WorkflowReviewRequired, 15*time.Second)
	oldRunID := view.RunID
	child, err := manager.ReviseWorkflowStep(oldRunID, WorkflowStepFeatures, map[string]any{
		"feature_finder": map[string]any{"noise_threshold_int": 1200},
	}, "bob", "parameter change after review")
	if err != nil {
		t.Fatal(err)
	}
	if child.RunID == oldRunID || child.ParentRunID != oldRunID || child.Revision != 2 || child.ChangedStep != WorkflowStepFeatures {
		t.Fatalf("unexpected child revision view: %+v", child)
	}
	if child.Status != StatusReady {
		t.Fatalf("child design should be inherited approved and run ready: %+v", child)
	}
	childDesign := findWorkflowStep(t, child, WorkflowStepDesign)
	if childDesign.State != WorkflowApproved || childDesign.Reviewer != "alice" {
		t.Fatalf("child design inheritance failed: %+v", childDesign)
	}
	childFeatures := findWorkflowStep(t, child, WorkflowStepFeatures)
	if childFeatures.State != WorkflowNotStarted || childFeatures.Params["feature_finder"].(map[string]any)["noise_threshold_int"] == nil {
		t.Fatalf("child changed step not initialized: %+v", childFeatures)
	}
	oldView, err := manager.GetWorkflow(oldRunID)
	if err != nil {
		t.Fatal(err)
	}
	if oldView.Status != StatusStale || oldView.SupersededBy != child.RunID {
		t.Fatalf("old workflow not marked stale: %+v", oldView)
	}
	for _, key := range []string{WorkflowStepFeatures, WorkflowStepQC, WorkflowStepAssociation, WorkflowStepIsotopeMirror, WorkflowStepNetwork, WorkflowStepAnnotation} {
		step := findWorkflowStep(t, oldView, key)
		if step.State != WorkflowStale || step.StaleReason == "" {
			t.Errorf("old step %s should be stale: %+v", key, step)
		}
	}
	if oldDesign := findWorkflowStep(t, oldView, WorkflowStepDesign); oldDesign.State != WorkflowApproved {
		t.Fatalf("old upstream design should keep its approved record: %+v", oldDesign)
	}
	if _, err := manager.RunWorkflowStep(oldRunID, WorkflowStepQC, nil, "bob"); err == nil {
		t.Fatal("superseded run must reject new step runs")
	}
	if _, err := manager.ReviseWorkflowStep(oldRunID, WorkflowStepNetwork, nil, "bob", "again"); err == nil {
		t.Fatal("superseded run must reject further revisions")
	}
	childAudit, err := manager.GetWorkflowAudit(child.RunID)
	if err != nil {
		t.Fatal(err)
	}
	childEvents, _ := json.Marshal(childAudit["events"])
	if !strings.Contains(string(childEvents), `"event":"revision_created"`) || !strings.Contains(string(childEvents), `"event":"design_inherited"`) {
		t.Fatalf("child audit missing revision events: %s", childEvents)
	}
}

func newWorkflowTestManagerWithRoot(t *testing.T, root, failFlag string) (*Manager, *Project) {
	t.Helper()
	openmsRoot := workflowFakeOpenMS(t, root)
	engineBin := fakeEngine(t, root, failFlag)
	manager := testManager(t, filepath.Join(root, "data"), engineBin, openmsRoot)
	project := &Project{ID: "proj-workflow", Name: "Workflow project", CreatedAt: now(), UpdatedAt: now()}
	if err := manager.store.CreateProject(project); err != nil {
		t.Fatal(err)
	}
	projectDir, err := filepath.Abs(manager.ProjectDir(project.ID))
	if err != nil {
		t.Fatal(err)
	}
	for _, sample := range []struct{ id, role string }{{"QC_1", "qc"}, {"QC_2", "qc"}, {"C12_1", "mock"}, {"C13_1", "label"}} {
		rel := filepath.ToSlash(filepath.Join("mzml", "neg", sample.id+".mzML"))
		path := filepath.Join(projectDir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("dummy mzml"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := manager.store.AddSample(&Sample{
			ProjectID: project.ID, SampleID: sample.id, Role: sample.role,
			Polarity: "neg", NormalizedID: sample.id, MzMLPath: path, MzMLRel: rel,
			Bytes: 10, SHA256: "sha-" + sample.id, CreatedAt: now(),
		}); err != nil {
			t.Fatal(err)
		}
	}
	return manager, project
}

func TestQCComputationMetrics(t *testing.T) {
	root := t.TempDir()
	runDir := filepath.Join(root, "run")
	if err := os.MkdirAll(filepath.Join(runDir, "consensus"), 0o755); err != nil {
		t.Fatal(err)
	}
	manifestPath := filepath.Join(runDir, "dataset-manifest.json")
	manifest := pipelineManifest{
		DatasetID: "p1", ProjectID: "p1", RunID: "r1", ReferenceSample: "QC1", WorkDir: root,
		Samples: []pipelineManifestSample{
			{SampleID: "QC1", Role: "qc", Polarity: "neg", NormalizedID: "QC1", MzMLPath: "/work/mzml/neg/QC1.mzML"},
			{SampleID: "QC2", Role: "qc", Polarity: "neg", NormalizedID: "QC2", MzMLPath: "/work/mzml/neg/QC2.mzML"},
			{SampleID: "Blank1", Role: "blank", Polarity: "neg", NormalizedID: "Blank1", MzMLPath: "/work/mzml/neg/Blank1.mzML"},
			{SampleID: "C12", Role: "mock", Polarity: "neg", NormalizedID: "C12", MzMLPath: "/work/mzml/neg/C12.mzML"},
		},
	}
	if err := writeJSON(manifestPath, manifest); err != nil {
		t.Fatal(err)
	}
	consensus := "#CONSENSUS\trt_cf\tmz_cf\tintensity_cf\tcharge_cf\twidth_cf\tquality_cf\trt_0\tmz_0\tintensity_0\tcharge_0\twidth_0\trt_1\tmz_1\tintensity_1\tcharge_1\twidth_1\trt_2\tmz_2\tintensity_2\tcharge_2\twidth_2\trt_3\tmz_3\tintensity_3\tcharge_3\twidth_3\n" +
		"MAP\t0\t/work/mzml/neg/QC1.mzML\t\t1\nMAP\t1\t/work/mzml/neg/QC2.mzML\t\t1\nMAP\t2\t/work/mzml/neg/Blank1.mzML\t\t1\nMAP\t3\t/work/mzml/neg/C12.mzML\t\t1\n" +
		"CONSENSUS\t10\t100\t500\t1\t0\t0.001\t10\t100\t100\t1\t0\t10\t100\t110\t1\t0\t10\t100\t0\t1\t0\t10\t100\t200\t1\t0\n" +
		"CONSENSUS\t20\t200\t300\t1\t0\t0.001\t20\t200\t50\t1\t0\t20\t200\t50\t1\t0\t20\t200\t10\t1\t0\t20\t200\t100\t1\t0\n" +
		"CONSENSUS\t30\t300\t100\t1\t0\t0.001\t30\t300\t0\t1\t0\t30\t300\t0\t1\t0\t30\t300\t0\t1\t0\t30\t300\t50\t1\t0\n"
	if err := os.WriteFile(filepath.Join(runDir, "consensus", "neg.tsv"), []byte(consensus), 0o644); err != nil {
		t.Fatal(err)
	}
	run := &Run{ID: "r1", ProjectID: "p1", RunDir: runDir, ManifestPath: manifestPath, Config: PipelineConfig{Polarity: "neg"}}
	summary, path, err := computeQCAssessment(run)
	if err != nil {
		t.Fatal(err)
	}
	if path == "" || summary.RunID != "r1" {
		t.Fatalf("unexpected QC result: %+v", summary)
	}
	neg := summary.Polarities["neg"]
	if neg.FeaturesTotal != 3 || len(neg.Samples) != 4 || neg.RoleCounts["qc"] != 2 || neg.RoleCounts["blank"] != 1 {
		t.Fatalf("unexpected QC polarity summary: %+v", neg)
	}
	if neg.QCReplicates.Status != "computable" || neg.QCReplicates.NQC != 2 || neg.QCReplicates.FeaturesEvaluated != 2 {
		t.Fatalf("unexpected QC replicate metrics: %+v", neg.QCReplicates)
	}
	if neg.QCReplicates.FractionCVLe30 != 1 {
		t.Fatalf("expected both QC features <=30%% CV: %+v", neg.QCReplicates)
	}
	// QC1 vs QC2 raw arrays: CVs are ~4.76% and 0%, median ~2.38%.
	if neg.QCReplicates.CVMedianPercent < 2 || neg.QCReplicates.CVMedianPercent > 3 {
		t.Fatalf("unexpected QC CV median: %v", neg.QCReplicates.CVMedianPercent)
	}
	if neg.QCReplicates.CorrelationPairs != 1 {
		t.Fatalf("expected one QC pair correlation: %+v", neg.QCReplicates)
	}
	if neg.Blank.Status != "computable" || neg.Blank.NBlank != 1 || neg.Blank.NNonBlank != 3 {
		t.Fatalf("unexpected blank stats: %+v", neg.Blank)
	}
	if neg.Blank.BlankSignalFraction < 0.32 || neg.Blank.BlankSignalFraction > 0.34 {
		t.Fatalf("expected 1/3 blank signal fraction, got %v", neg.Blank.BlankSignalFraction)
	}
	for _, sample := range neg.Samples {
		if sample.SampleID == "C12" && sample.DetectedFeatures != 3 {
			t.Fatalf("unexpected C12 sample stats: %+v", sample)
		}
		if sample.SampleID == "QC1" && sample.DetectedFeatures != 2 {
			t.Fatalf("unexpected QC1 sample stats: %+v", sample)
		}
	}
}

func TestWorkflowRecoveryMarksRunningStepFailed(t *testing.T) {
	manager, project := newWorkflowTestManager(t, "")
	view, err := manager.CreateWorkflowRun(project.ID, gatedConfig())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := manager.ApproveWorkflowStep(view.RunID, WorkflowStepDesign, "alice", "ok"); err != nil {
		t.Fatal(err)
	}
	step, ok := manager.store.GetWorkflowStep(view.RunID, WorkflowStepFeatures)
	if !ok {
		t.Fatal("missing features step")
	}
	step.State = WorkflowRunning
	step.Attempt = 1
	step.UpdatedAt = now()
	if err := manager.store.SaveWorkflowStep(step); err != nil {
		t.Fatal(err)
	}
	run, _ := manager.store.GetRun(view.RunID)
	run.Status = StatusRunning
	if err := manager.store.SaveRun(run); err != nil {
		t.Fatal(err)
	}
	if err := manager.recoverInterrupted(); err != nil {
		t.Fatal(err)
	}
	recovered, err := manager.GetWorkflow(view.RunID)
	if err != nil {
		t.Fatal(err)
	}
	failed := findWorkflowStep(t, recovered, WorkflowStepFeatures)
	if failed.State != WorkflowFailed || !strings.Contains(failed.Error, "interrupted by API restart") {
		t.Fatalf("running step not recovered to failed: %+v", failed)
	}
	if recovered.Status != StatusFailed {
		t.Fatalf("interrupted workflow run should be failed: %+v", recovered.Status)
	}
	audit, err := manager.GetWorkflowAudit(view.RunID)
	if err != nil {
		t.Fatal(err)
	}
	events, _ := json.Marshal(audit["events"])
	if !strings.Contains(string(events), "interrupted by API restart") {
		t.Fatalf("recovery event missing: %s", events)
	}
}
