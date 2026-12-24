package jobs

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func readZipEntries(t *testing.T, data []byte) map[string][]byte {
	t.Helper()
	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("open zip: %v", err)
	}
	out := map[string][]byte{}
	for _, file := range reader.File {
		handle, err := file.Open()
		if err != nil {
			t.Fatalf("open zip entry %s: %v", file.Name, err)
		}
		content, err := io.ReadAll(handle)
		handle.Close()
		if err != nil {
			t.Fatalf("read zip entry %s: %v", file.Name, err)
		}
		out[file.Name] = content
		if file.Modified.Year() != 1980 {
			t.Errorf("zip entry %s should use fixed 1980 timestamp, got %v", file.Name, file.Modified)
		}
	}
	return out
}

func TestBuildReviewPackDeterministicAndAuditable(t *testing.T) {
	manager, runID := seedFeatureExplorerRun(t)
	filename, first, err := manager.BuildReviewPack(runID)
	if err != nil {
		t.Fatal(err)
	}
	if filename != "isometatlas-review-pack-run-fx.zip" {
		t.Fatalf("unexpected filename: %s", filename)
	}
	_, second, err := manager.BuildReviewPack(runID)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(first, second) {
		t.Fatal("review pack must be byte-identical across calls when state is unchanged")
	}
	entries := readZipEntries(t, first)
	for _, want := range []string{
		"README.txt", "manifest.json", "checksums.sha256", "summary.md", "run.json",
		"workflow.json", "jobs.json", "results.json", "qc.json", "features-summary.json",
		"pairing-summary.json", "curation-reviews.csv", "curation-summary.json", "library-releases.json",
	} {
		if _, ok := entries[want]; !ok {
			t.Errorf("review pack missing %s", want)
		}
	}
	var manifest reviewPackManifest
	if err := json.Unmarshal(entries["manifest.json"], &manifest); err != nil {
		t.Fatalf("parse manifest: %v", err)
	}
	if manifest.SchemaVersion != "1.0" || manifest.RunID != runID || manifest.ExecutionMode != "legacy" || manifest.ProjectID != "p1" {
		t.Fatalf("unexpected manifest: %+v", manifest)
	}
	if len(manifest.Files) != len(entries)-1 {
		t.Fatalf("manifest files=%d entries=%d", len(manifest.Files), len(entries))
	}
	for _, file := range manifest.Files {
		data, ok := entries[file.Name]
		if !ok {
			t.Errorf("manifest lists missing entry %s", file.Name)
			continue
		}
		sum := sha256.Sum256(data)
		if file.Bytes != len(data) || file.SHA256 != hex.EncodeToString(sum[:]) {
			t.Errorf("manifest checksum mismatch for %s", file.Name)
		}
	}
	checksumLines := strings.Split(strings.TrimSpace(string(entries["checksums.sha256"])), "\n")
	for _, line := range checksumLines {
		parts := strings.SplitN(line, "  ", 2)
		if len(parts) != 2 {
			t.Fatalf("bad checksum line %q", line)
		}
		if parts[1] == "checksums.sha256" || parts[1] == "manifest.json" {
			continue
		}
		sum := sha256.Sum256(entries[parts[1]])
		if parts[0] != hex.EncodeToString(sum[:]) {
			t.Errorf("checksums.sha256 mismatch for %s", parts[1])
		}
	}
	if !strings.Contains(string(entries["summary.md"]), "# IsoMetAtlas review pack — run run-fx") ||
		!strings.Contains(string(entries["summary.md"]), "candidate evidence") {
		t.Fatalf("unexpected summary.md:\n%s", entries["summary.md"])
	}
	if !strings.Contains(string(entries["curation-reviews.csv"]), "checked mirror") ||
		!strings.Contains(string(entries["curation-reviews.csv"]), "accepted") {
		t.Fatalf("curation reviews CSV missing saved review:\n%s", entries["curation-reviews.csv"])
	}
	var qc map[string]any
	if err := json.Unmarshal(entries["qc.json"], &qc); err != nil || qc["available"] != false {
		t.Fatalf("expected unavailable QC document in fixture: %v %v", err, qc)
	}
	// Legacy run workflow document carries the explicit marker rather than fake steps.
	var workflowDoc map[string]any
	if err := json.Unmarshal(entries["workflow.json"], &workflowDoc); err != nil || workflowDoc["execution_mode"] != "legacy" || workflowDoc["workflow"] != nil {
		t.Fatalf("unexpected workflow document: %v %v", err, workflowDoc)
	}
	// A saved QC summary/filter artifact is picked up by a later pack.
	run, _ := manager.store.GetRun(runID)
	writeExplorerFixture(t, filepath.Join(run.RunDir, "qc", "qc-summary.json"), `{"run_id":"run-fx","polarities":{"neg":{"features_total":4}}}`)
	writeExplorerFixture(t, filepath.Join(run.RunDir, "qc", "filtered", "neg", "filter-summary.json"), `{"preset":"labeled-no-blank","counts":{"features_in":4,"features_out":3}}`)
	_, withQC, err := manager.BuildReviewPack(runID)
	if err != nil {
		t.Fatal(err)
	}
	qcEntries := readZipEntries(t, withQC)
	if !strings.Contains(string(qcEntries["summary.md"]), "preset labeled-no-blank") {
		t.Fatalf("summary should mention applied filter preset:\n%s", qcEntries["summary.md"])
	}
	if _, _, err := manager.BuildReviewPack("run-missing"); err == nil {
		t.Fatal("expected not found for unknown run")
	}
}

func TestBuildReviewPackGatedWorkflowFixture(t *testing.T) {
	// Directly seed a gated workflow run with one approved step and one event.
	root := t.TempDir()
	manager, err := NewManager(Config{DataDir: filepath.Join(root, "data")})
	if err != nil {
		t.Fatal(err)
	}
	runDir := filepath.Join(root, "run-gated")
	if err := os.MkdirAll(filepath.Join(runDir, "consensus"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeExplorerFixture(t, filepath.Join(runDir, "dataset-manifest.json"), `{"samples":[{"sample_id":"QC_01","polarity":"neg","role":"qc","normalized_id":"QC_01","mzml_path":"/work/neg/QC_01.mzML"}]}`)
	writeExplorerFixture(t, filepath.Join(runDir, "consensus", "neg.tsv"), "#CONSENSUS\trt_cf\tmz_cf\tintensity_cf\tcharge_cf\twidth_cf\tquality_cf\trt_0\tmz_0\tintensity_0\tcharge_0\twidth_0\nMAP\t0\t/work/neg/QC_01.mzML\t\t10\nCONSENSUS\t10\t100\t1000\t1\t1\t1\t10\t100\t1000\t1\t1\n")
	run := &Run{ID: "run-gated", ProjectID: "p1", Status: StatusSucceeded, CreatedAt: now(), Config: PipelineConfig{Polarity: "neg", ExecutionMode: "gated"}, ManifestPath: filepath.Join(runDir, "dataset-manifest.json"), RunDir: runDir}
	if err := manager.store.SaveRun(run); err != nil {
		t.Fatal(err)
	}
	if err := manager.store.SaveWorkflowRun(&WorkflowRun{RunID: run.ID, ExecutionMode: "gated", Revision: 1, CreatedAt: now(), UpdatedAt: now()}); err != nil {
		t.Fatal(err)
	}
	if err := manager.store.SaveWorkflowStep(&WorkflowStep{RunID: run.ID, StepKey: WorkflowStepDesign, Position: 1, Title: "Data Import & Experimental Design", State: WorkflowApproved, Attempt: 1, Revision: 1, Reviewer: "alice", ReviewNote: "design ok", ReviewedAt: now(), UpdatedAt: now()}); err != nil {
		t.Fatal(err)
	}
	if err := manager.store.AddWorkflowEvent(run.ID, WorkflowStepDesign, "step_approved", "alice", "design ok", map[string]any{"attempt": 1}); err != nil {
		t.Fatal(err)
	}
	filename, data, err := manager.BuildReviewPack(run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(filename, run.ID) {
		t.Fatalf("unexpected filename %s", filename)
	}
	entries := readZipEntries(t, data)
	var workflowDoc struct {
		ExecutionMode string `json:"execution_mode"`
		Events        []any  `json:"events"`
		Workflow      struct {
			Status string `json:"status"`
			Steps  []struct {
				Reviewer   string `json:"reviewer"`
				ReviewNote string `json:"review_note"`
			} `json:"steps"`
		} `json:"workflow"`
	}
	if err := json.Unmarshal(entries["workflow.json"], &workflowDoc); err != nil {
		t.Fatal(err)
	}
	if workflowDoc.ExecutionMode != "gated" || len(workflowDoc.Workflow.Steps) != 1 || workflowDoc.Workflow.Steps[0].Reviewer != "alice" {
		t.Fatalf("unexpected gated workflow doc: %+v", workflowDoc)
	}
	if !strings.Contains(string(entries["summary.md"]), "Revision: 1") || !strings.Contains(string(entries["summary.md"]), "alice") {
		t.Fatalf("gated summary missing workflow details:\n%s", entries["summary.md"])
	}
}
