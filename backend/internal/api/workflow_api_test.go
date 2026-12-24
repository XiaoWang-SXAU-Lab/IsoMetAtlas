package api

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func jsonMarshal(v any) (string, error) {
	data, err := json.Marshal(v)
	return string(data), err
}

func workflowStepFromResponse(t *testing.T, body map[string]any, key string) map[string]any {
	t.Helper()
	for _, raw := range body["steps"].([]any) {
		step := raw.(map[string]any)
		if step["step_key"] == key {
			return step
		}
	}
	t.Fatalf("step %q not found in workflow response: %v", key, body)
	return nil
}

func waitAPIWorkflowState(t *testing.T, tsURL, runID, stepKey, state string) map[string]any {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for {
		status, view := doJSONRequest(t, "GET", tsURL+"/api/runs/"+runID+"/workflow", nil)
		if status != 200 {
			t.Fatalf("get workflow failed: %d %v", status, view)
		}
		step := workflowStepFromResponse(t, view, stepKey)
		if step["state"] == state {
			return view
		}
		if step["state"] == "failed" && state != "failed" {
			t.Fatalf("step %s failed while waiting for %s: %v", stepKey, state, step["error"])
		}
		if time.Now().After(deadline) {
			t.Fatalf("step %s did not reach %s: %v", stepKey, state, step)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func runAndApproveWorkflowStep(t *testing.T, tsURL, runID, stepKey string, params map[string]any) map[string]any {
	t.Helper()
	payload := map[string]any{"actor": "qa"}
	if params != nil {
		payload["params"] = params
	}
	status, view := doJSONRequest(t, "POST", tsURL+"/api/runs/"+runID+"/steps/"+stepKey+"/run", payload)
	if status != 202 {
		t.Fatalf("run step %s failed: %d %v", stepKey, status, view)
	}
	waitAPIWorkflowState(t, tsURL, runID, stepKey, "review_required")
	status, view = doJSONRequest(t, "POST", tsURL+"/api/runs/"+runID+"/steps/"+stepKey+"/approve", map[string]any{
		"reviewer": "qa", "note": "approved " + stepKey,
	})
	if status != 200 {
		t.Fatalf("approve step %s failed: %d %v", stepKey, status, view)
	}
	return view
}

func TestWorkflowGatedRunAPI(t *testing.T) {
	ts, dir := newAPITestServer(t)
	status, project := doJSONRequest(t, "POST", ts.URL+"/api/projects", map[string]any{"name": "Workflow API project"})
	if status != 201 {
		t.Fatalf("create project failed: %d %v", status, project)
	}
	projectID := project["id"].(string)
	for _, sample := range []struct{ id, role string }{{"QC_01", "qc"}, {"C12_01", "mock"}, {"C13_01", "label"}} {
		path := filepath.Join(dir, sample.id+".mzML")
		if err := os.WriteFile(path, []byte("dummy mzml"), 0o644); err != nil {
			t.Fatal(err)
		}
		status, registered := doJSONRequest(t, "POST", ts.URL+"/api/projects/"+projectID+"/samples", map[string]any{
			"sample_id": sample.id, "role": sample.role, "polarity": "neg",
			"normalized_id": sample.id, "mzml_path": path,
		})
		if status != 201 {
			t.Fatalf("register sample failed: %d %v", status, registered)
		}
	}
	status, created := doJSONRequest(t, "POST", ts.URL+"/api/projects/"+projectID+"/runs", map[string]any{
		"execution_mode": "gated", "polarity": "neg", "reference_sample": "QC_01",
		"workers": 2, "threads": 1,
	})
	if status != 201 {
		t.Fatalf("create gated run failed: %d %v", status, created)
	}
	runID := created["run_id"].(string)
	if created["status"] != "awaiting_review" || created["revision"].(float64) != 1 || len(created["steps"].([]any)) != 7 {
		t.Fatalf("unexpected gated creation response: %v", created)
	}
	design := workflowStepFromResponse(t, created, "design")
	if design["state"] != "review_required" || design["locked"] != false || len(design["allowed_actions"].([]any)) != 2 {
		t.Fatalf("unexpected design step: %v", design)
	}
	if step := workflowStepFromResponse(t, created, "features_consensus"); step["locked"] != true {
		t.Fatalf("features step must be locked initially: %v", step)
	}
	if status, _ := doJSONRequest(t, "POST", ts.URL+"/api/runs/"+runID+"/steps/features_consensus/run", map[string]any{}); status != 409 {
		t.Fatalf("expected 409 running a locked step, got %d", status)
	}
	if status, review := doJSONRequest(t, "POST", ts.URL+"/api/runs/"+runID+"/steps/design/approve", map[string]any{
		"reviewer": "dr-wang", "note": "experiment design reviewed",
	}); status != 200 || review["status"] != "ready" || workflowStepFromResponse(t, review, "design")["state"] != "approved" {
		t.Fatalf("approve design failed: %d %v", status, review)
	}
	if status, _ := doJSONRequest(t, "POST", ts.URL+"/api/runs/"+runID+"/steps/design/approve", map[string]any{"reviewer": "dr-wang"}); status != 409 {
		t.Fatalf("expected 409 approving design twice, got %d", status)
	}
	if status, _ := doJSONRequest(t, "POST", ts.URL+"/api/runs/"+runID+"/steps/qc_assessment/run", map[string]any{}); status != 409 {
		t.Fatalf("expected 409 running QC before features approved, got %d", status)
	}

	// Step 2: run + review + approve.
	status, running := doJSONRequest(t, "POST", ts.URL+"/api/runs/"+runID+"/steps/features_consensus/run", map[string]any{
		"actor": "qa", "params": map[string]any{"feature_finder": map[string]any{"noise_threshold_int": 750}},
	})
	if status != 202 || workflowStepFromResponse(t, running, "features_consensus")["state"] != "running" {
		t.Fatalf("run features step failed: %d %v", status, running)
	}
	reviewed := waitAPIWorkflowState(t, ts.URL, runID, "features_consensus", "review_required")
	features := workflowStepFromResponse(t, reviewed, "features_consensus")
	if features["output_hash"] == "" || features["input_hash"] == "" || len(features["job_ids"].([]any)) != 2 {
		t.Fatalf("features step missing hash/job records: %v", features)
	}
	// Request revision and re-run attempt 2 through the API.
	if status, rev := doJSONRequest(t, "POST", ts.URL+"/api/runs/"+runID+"/steps/features_consensus/request-revision", map[string]any{
		"reviewer": "qa", "note": "noise too low",
	}); status != 200 || workflowStepFromResponse(t, rev, "features_consensus")["state"] != "revision_required" {
		t.Fatalf("request revision failed: %d %v", status, rev)
	}
	status, rerun := doJSONRequest(t, "POST", ts.URL+"/api/runs/"+runID+"/steps/features_consensus/run", map[string]any{
		"actor": "qa", "params": map[string]any{"feature_finder": map[string]any{"noise_threshold_int": 900}},
	})
	if status != 202 {
		t.Fatalf("re-run features failed: %d %v", status, rerun)
	}
	reviewed = waitAPIWorkflowState(t, ts.URL, runID, "features_consensus", "review_required")
	if workflowStepFromResponse(t, reviewed, "features_consensus")["attempt"].(float64) != 2 {
		t.Fatalf("expected attempt 2: %v", reviewed)
	}
	status, reviewed = doJSONRequest(t, "POST", ts.URL+"/api/runs/"+runID+"/steps/features_consensus/approve", map[string]any{
		"reviewer": "qa", "note": "features approved",
	})
	if status != 200 {
		t.Fatalf("approve features failed: %d %v", status, reviewed)
	}

	// Step 3-7 sequential gate path.
	runAndApproveWorkflowStep(t, ts.URL, runID, "qc_assessment", nil)
	if status, qcResp := doJSONRequest(t, "GET", ts.URL+"/api/runs/"+runID+"/qc", nil); status != 200 || qcResp["available"] != true || qcResp["summary"] == nil {
		t.Fatalf("QC summary endpoint failed: %d %v", status, qcResp)
	}
	runAndApproveWorkflowStep(t, ts.URL, runID, "ms2_association", nil)
	runAndApproveWorkflowStep(t, ts.URL, runID, "isotope_mirror", nil)
	runAndApproveWorkflowStep(t, ts.URL, runID, "feature_network", nil)
	if status, _ := doJSONRequest(t, "POST", ts.URL+"/api/runs/"+runID+"/steps/annotation_release/run", map[string]any{}); status != 400 {
		t.Fatalf("expected 400 annotation_release without spectra, got %d", status)
	}
	final := runAndApproveWorkflowStep(t, ts.URL, runID, "annotation_release", map[string]any{
		"spectra": "libraries/mona/library-spectra.tsv", "polarity": "neg",
	})
	if final["status"] != "succeeded" || final["current_step"] != "" {
		t.Fatalf("workflow should complete after final approval: %v", final)
	}
	status, audit := doJSONRequest(t, "GET", ts.URL+"/api/runs/"+runID+"/audit", nil)
	if status != 200 {
		t.Fatalf("audit endpoint failed: %d %v", status, audit)
	}
	events, _ := jsonMarshal(audit["events"])
	for _, want := range []string{"run_created", "revision_requested", "step_approved", "workflow_completed", "output_hash"} {
		if !strings.Contains(events, want) {
			t.Errorf("audit events missing %q: %s", want, events)
		}
	}
	// Feature Explorer endpoint: list, filter, detail and validation.
	status, featuresResp := doJSONRequest(t, "GET", ts.URL+"/api/runs/"+runID+"/features?polarity=neg", nil)
	if status != 200 || featuresResp["available"] != true {
		t.Fatalf("features endpoint failed: %d %v", status, featuresResp)
	}
	summary := featuresResp["summary"].(map[string]any)
	if summary["total_features"].(float64) != 1 {
		t.Fatalf("unexpected feature summary: %v", summary)
	}
	table := featuresResp["table"].(map[string]any)
	if table["total"].(float64) != 1 || len(table["rows"].([]any)) != 1 {
		t.Fatalf("unexpected feature table: %v", table)
	}
	if status, filtered := doJSONRequest(t, "GET", ts.URL+"/api/runs/"+runID+"/features?preset=unpaired&sort=mz", nil); status != 200 || filtered["table"].(map[string]any)["total"].(float64) != 1 {
		t.Fatalf("feature preset filter failed: %d %v", status, filtered)
	}
	if status, detail := doJSONRequest(t, "GET", ts.URL+"/api/runs/"+runID+"/features/0?polarity=neg", nil); status != 200 || detail["available"] != true {
		t.Fatalf("feature detail endpoint failed: %d %v", status, detail)
	}
	if status, _ := doJSONRequest(t, "GET", ts.URL+"/api/runs/"+runID+"/features/99", nil); status != 404 {
		t.Fatalf("expected 404 unknown feature detail, got %d", status)
	}
	if status, _ := doJSONRequest(t, "GET", ts.URL+"/api/runs/"+runID+"/features?preset=bogus", nil); status != 400 {
		t.Fatalf("expected 400 invalid feature preset, got %d", status)
	}
	if status, _ := doJSONRequest(t, "GET", ts.URL+"/api/runs/run-missing/features", nil); status != 404 {
		t.Fatalf("expected 404 features for unknown run, got %d", status)
	}
	// Pairing/mirror evidence table endpoint.
	if status, pairing := doJSONRequest(t, "GET", ts.URL+"/api/runs/"+runID+"/pairing?polarity=neg", nil); status != 200 || pairing["available"] != true {
		t.Fatalf("pairing endpoint failed: %d %v", status, pairing)
	}
	if status, _ := doJSONRequest(t, "GET", ts.URL+"/api/runs/"+runID+"/pairing?limit=999", nil); status != 400 {
		t.Fatalf("expected 400 invalid pairing limit, got %d", status)
	}
	if status, _ := doJSONRequest(t, "GET", ts.URL+"/api/runs/run-missing/pairing", nil); status != 404 {
		t.Fatalf("expected 404 pairing for unknown run, got %d", status)
	}
	// Deterministic review pack ZIP.
	packResp, err := http.Get(ts.URL + "/api/runs/" + runID + "/review-pack")
	if err != nil {
		t.Fatalf("review pack request failed: %v", err)
	}
	firstPack, err := io.ReadAll(packResp.Body)
	packResp.Body.Close()
	if err != nil || packResp.StatusCode != 200 || !strings.Contains(packResp.Header.Get("Content-Type"), "application/zip") ||
		!strings.Contains(packResp.Header.Get("Content-Disposition"), "isometatlas-review-pack-"+runID+".zip") {
		t.Fatalf("review pack response failed: err=%v status=%d headers=%v", err, packResp.StatusCode, packResp.Header)
	}
	if reader, err := zip.NewReader(bytes.NewReader(firstPack), int64(len(firstPack))); err != nil {
		t.Fatalf("review pack is not a valid zip: %v", err)
	} else {
		foundManifest, foundSummary, foundWorkflow := false, false, false
		for _, file := range reader.File {
			switch file.Name {
			case "manifest.json":
				foundManifest = true
			case "summary.md":
				foundSummary = true
			case "workflow.json":
				foundWorkflow = true
			}
		}
		if !foundManifest || !foundSummary || !foundWorkflow {
			t.Fatalf("review pack missing expected entries: manifest=%v summary=%v workflow=%v", foundManifest, foundSummary, foundWorkflow)
		}
	}
	packResp2, err := http.Get(ts.URL + "/api/runs/" + runID + "/review-pack")
	if err != nil {
		t.Fatalf("second review pack request failed: %v", err)
	}
	secondPack, _ := io.ReadAll(packResp2.Body)
	packResp2.Body.Close()
	if !bytes.Equal(firstPack, secondPack) {
		t.Fatal("review pack must be deterministic across repeated requests")
	}
	if status, _ := doJSONRequest(t, "GET", ts.URL+"/api/runs/run-missing/review-pack", nil); status != 404 {
		t.Fatalf("expected 404 review pack for unknown run, got %d", status)
	}
	// QC filter preset preview endpoint.
	status, previewResp := doJSONRequest(t, "GET", ts.URL+"/api/runs/"+runID+"/qc/filter-preview?polarity=neg&preset=full", nil)
	if status != 200 || previewResp["available"] != true {
		t.Fatalf("QC filter preview failed: %d %v", status, previewResp)
	}
	previewSummary := previewResp["summary"].(map[string]any)
	if previewSummary["counts"].(map[string]any)["features_in"].(float64) != 1 {
		t.Fatalf("unexpected QC filter preview summary: %v", previewSummary)
	}
	if status, blankPreview := doJSONRequest(t, "GET", ts.URL+"/api/runs/"+runID+"/qc/filter-preview?polarity=neg&preset=labeled-no-blank", nil); status != 200 || blankPreview["available"] != false || blankPreview["reason"] == nil {
		t.Fatalf("blank-requiring preset should report unavailable without blanks: %d %v", status, blankPreview)
	}
	if status, _ := doJSONRequest(t, "GET", ts.URL+"/api/runs/"+runID+"/qc/filter-preview?preset=bogus", nil); status != 400 {
		t.Fatalf("expected 400 invalid QC filter preset, got %d", status)
	}
	if status, _ := doJSONRequest(t, "GET", ts.URL+"/api/runs/run-missing/qc/filter-preview", nil); status != 404 {
		t.Fatalf("expected 404 QC filter preview for unknown run, got %d", status)
	}
	// Revise step 2 -> child revision with inherited design, old run stale.
	status, child := doJSONRequest(t, "POST", ts.URL+"/api/runs/"+runID+"/revise", map[string]any{
		"step_key": "features_consensus", "reviewer": "qa", "note": "revise threshold",
		"params": map[string]any{"feature_finder": map[string]any{"noise_threshold_int": 1100}},
	})
	if status != 201 || child["parent_run_id"] != runID || child["revision"].(float64) != 2 || child["run_id"] == runID {
		t.Fatalf("revise workflow failed: %d %v", status, child)
	}
	if design := workflowStepFromResponse(t, child, "design"); design["state"] != "approved" {
		t.Fatalf("child design approval not inherited: %v", design)
	}
	status, oldView := doJSONRequest(t, "GET", ts.URL+"/api/runs/"+runID+"/workflow", nil)
	if status != 200 || oldView["status"] != "stale" || workflowStepFromResponse(t, oldView, "feature_network")["state"] != "stale" {
		t.Fatalf("old workflow should be stale: %d %v", status, oldView)
	}
	if status, _ := doJSONRequest(t, "GET", ts.URL+"/api/runs/run-missing/workflow", nil); status != 404 {
		t.Fatalf("expected 404 unknown workflow, got %d", status)
	}
	if status, _ := doJSONRequest(t, "POST", ts.URL+"/api/runs/"+runID+"/retry", nil); status != 409 {
		t.Fatalf("expected 409 for legacy retry on gated run, got %d", status)
	}
	// Delete endpoints: old run, child run, then the project itself.
	status, deletedRun := doJSONRequest(t, "DELETE", ts.URL+"/api/runs/"+runID, nil)
	if status != 200 || deletedRun["deleted"] != runID {
		t.Fatalf("delete run failed: %d %v", status, deletedRun)
	}
	if status, _ := doJSONRequest(t, "GET", ts.URL+"/api/runs/"+runID, nil); status != 404 {
		t.Fatalf("deleted run should be 404, got %d", status)
	}
	if status, _ := doJSONRequest(t, "DELETE", ts.URL+"/api/runs/run-missing", nil); status != 404 {
		t.Fatalf("expected 404 deleting unknown run, got %d", status)
	}
	childID := child["run_id"].(string)
	if status, deletedChild := doJSONRequest(t, "DELETE", ts.URL+"/api/runs/"+childID, nil); status != 200 || deletedChild["deleted"] != childID {
		t.Fatalf("delete child run failed: %d %v", status, deletedChild)
	}
	status, deletedProject := doJSONRequest(t, "DELETE", ts.URL+"/api/projects/"+projectID, nil)
	if status != 200 || deletedProject["deleted"] != projectID || deletedProject["runs_deleted"].(float64) != 0 {
		t.Fatalf("delete project failed: %d %v", status, deletedProject)
	}
	if status, _ := doJSONRequest(t, "GET", ts.URL+"/api/projects/"+projectID, nil); status != 404 {
		t.Fatalf("deleted project should be 404, got %d", status)
	}
	if status, _ := doJSONRequest(t, "DELETE", ts.URL+"/api/projects/"+projectID, nil); status != 404 {
		t.Fatalf("expected 404 deleting unknown project, got %d", status)
	}
}
