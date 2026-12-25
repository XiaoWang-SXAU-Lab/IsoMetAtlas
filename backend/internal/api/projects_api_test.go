package api

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"isometatlas/backend/internal/jobs"
)

func writeTestExecutable(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o755); err != nil {
		t.Fatal(err)
	}
}

func newAPITestServer(t *testing.T) (*httptest.Server, string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("shell fake binaries are used only on Unix-like systems")
	}
	dir := t.TempDir()
	openmsRoot := filepath.Join(dir, "openms")
	toolScript := "#!/bin/sh\nout=\"\"\nprev=\"\"\nfor a in \"$@\"; do\n  if [ \"$prev\" = \"-out\" ]; then out=\"$a\"; fi\n  prev=\"$a\"\ndone\n[ -n \"$out\" ] || exit 2\nmkdir -p \"$(dirname \"$out\")\"\ncase \"$0\" in\n  *TextExporter)\n    printf '#CONSENSUS\\trt_cf\\tmz_cf\\tintensity_cf\\tcharge_cf\\twidth_cf\\tquality_cf\\trt_0\\tmz_0\\tintensity_0\\tcharge_0\\twidth_0\\nCONSENSUS\\t10.0\\t100.0\\t1000.0\\t1\\t0.0\\t0.001\\t10.0\\t100.0\\t1000.0\\t1\\t0.0\\n' > \"$out\"\n    ;;\n  *)\n    printf 'dummy\\n' > \"$out\"\n    ;;\nesac\nexit 0\n"
	for _, tool := range []string{"FeatureFinderMetabo", "FeatureLinkerUnlabeledKD", "TextExporter"} {
		writeTestExecutable(t, filepath.Join(openmsRoot, "bin", tool), toolScript)
	}
	libraryDir := filepath.Join(dir, "libraries")
	for _, lib := range []struct{ name, file string }{{"mona", "library-spectra.tsv"}, {"kegg", "library-compounds.tsv"}} {
		if err := os.MkdirAll(filepath.Join(libraryDir, lib.name), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(libraryDir, lib.name, lib.file), []byte("id\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	engineBin := filepath.Join(dir, "imat-engine")
	engineScript := `#!/bin/sh
cmd="$1"; shift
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
    printf 'a\n' > "$out/isotopes.csv"
    printf 'a\n' > "$out/light-heavy-pairs.csv"
    printf 'a\n' > "$out/light-heavy-pairs-clean.csv"
    printf '{}\n' > "$out/isotope-summary.json"
    ;;
  ms2-mirror)
    for f in light-heavy-pairs-with-ms2.csv light-heavy-pairs-ms2-supported.csv light-heavy-pairs-ms2-ambiguous.csv light-heavy-pairs-ms2-hypothesis-ambiguous.csv; do printf 'a\n' > "$out/$f"; done
    printf '{}\n' > "$out/ms2-mirror-summary.json"
    ;;
  feature-network)
    for f in network-nodes.csv network-edges.csv network-components.csv recurrent-ion-clusters.csv; do printf 'a\n' > "$out/$f"; done
    printf '{}\n' > "$out/network-summary.json"
    ;;
  associate-batch)
    mkdir -p "$out/assignments/neg"
    printf '{}\n' > "$out/batch-summary.json"
    printf 'a\n' > "$out/batch-summary-samples.csv"
    printf 'succeeded\n' > "$out/STATUS"
    printf 'a\n' > "$out/assignments/neg/QC_01.assignments.csv"
    ;;
  library-match)
    printf 'feature_index,query_mz,query_rt_seconds,query_sample,library_spectrum_id,library_compound_id,compound_name,formula,inchikey,library_adduct,library_source,cosine,matched_fraction,matched_peaks,status,flags,tdc_outcome,fdr_qvalue,rt_status,library_license\n45,112.98,920.0,C12_03,spec:1,cmp:other,Acetylenedicarboxylic acid,C4H2O4,K1,[M-H]-,tidymass,0.24,0.14,1,ms2_rejected,flag1,target,0.4,no_rt_model,MoNA licence\n82,163.06,100.0,C12_03,spec:2,cmp:deoxy,Deoxyglucose,C6H12O5,K2,[M-H]-,tidymass,0.58,0.5,5,ms2_supported,flag2,target,0.04,no_rt_model,MoNA licence\n' > "$out/library-candidates.csv"
    printf 'feature_index,query_mz,query_rt_seconds,query_sample,compound_id,compound_name,formula,adduct,theoretical_mz,mz_error_ppm,status,flags,source,license,rt_status\n1,265.08,200.0,C12_03,c:1,5-Hydroxy-L-tryptophan,C11H12N2O3,[M+FA-H]-,265.08,5.85,ms1_exact_mass,s1,tidymass,KEGG licence,no_rt_model\n' > "$out/library-compounds-candidates.csv"
    printf 'score_threshold,targets,decoys,total_features,estimated_fdr,qvalue_running_min\n0.58,2,0,2,0.5,0.5\n' > "$out/library-fdr-calibration.csv"
    printf '{"candidate_rows":2}\n' > "$out/library-match-summary.json"
    ;;
  *) exit 2 ;;
esac
exit 0
`
	writeTestExecutable(t, engineBin, engineScript)
	manager, err := jobs.NewManager(jobs.Config{
		DataDir:           filepath.Join(dir, "data"),
		EngineBin:         engineBin,
		DockerBin:         "docker",
		OpenMSRoot:        openmsRoot,
		LibraryDir:        libraryDir,
		MaxConcurrentJobs: 2,
	})
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(New(manager, ""))
	t.Cleanup(ts.Close)
	return ts, dir
}

func doJSONRequest(t *testing.T, method, url string, body any) (int, map[string]any) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(data)
	}
	req, err := http.NewRequest(method, url, reader)
	if err != nil {
		t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	out := map[string]any{}
	if len(data) > 0 {
		_ = json.Unmarshal(data, &out)
	}
	return resp.StatusCode, out
}

func uploadMultipart(t *testing.T, url, filename, content string, fields map[string]string) (int, map[string]any) {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for key, value := range fields {
		if err := mw.WriteField(key, value); err != nil {
			t.Fatal(err)
		}
	}
	part, err := mw.CreateFormFile("file", filename)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write([]byte(content)); err != nil {
		t.Fatal(err)
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequest(http.MethodPost, url, &buf)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	out := map[string]any{}
	if len(data) > 0 {
		_ = json.Unmarshal(data, &out)
	}
	return resp.StatusCode, out
}

func TestProjectSampleUploadRegisterAndRunAPI(t *testing.T) {
	ts, dir := newAPITestServer(t)

	// Project CRUD.
	status, project := doJSONRequest(t, "POST", ts.URL+"/api/projects", map[string]any{
		"name": "API test", "description": "upload + register",
	})
	if status != 201 {
		t.Fatalf("create project status=%d body=%v", status, project)
	}
	projectID := project["id"].(string)
	if status, _ := doJSONRequest(t, "POST", ts.URL+"/api/projects", map[string]any{"name": " "}); status != 400 {
		t.Fatalf("empty project name should be 400, got %d", status)
	}
	status, list := doJSONRequest(t, "GET", ts.URL+"/api/projects", nil)
	if status != 200 || len(list["projects"].([]any)) != 1 {
		t.Fatalf("list projects failed: %d %v", status, list)
	}
	status, gotProject := doJSONRequest(t, "GET", ts.URL+"/api/projects/"+projectID, nil)
	if status != 200 || gotProject["name"] != "API test" {
		t.Fatalf("get project failed: %d %v", status, gotProject)
	}

	// Multipart upload with metadata fields after the file part (order independent).
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	filePart, err := mw.CreateFormFile("file", "QC_01.mzML")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = filePart.Write([]byte("qc-mzml-bytes"))
	_ = mw.WriteField("sample_id", "QC_01")
	_ = mw.WriteField("role", "qc")
	_ = mw.WriteField("polarity", "neg")
	_ = mw.WriteField("normalized_id", "QC_01")
	_ = mw.Close()
	req, _ := http.NewRequest("POST", ts.URL+"/api/projects/"+projectID+"/samples/upload", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var uploaded map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&uploaded)
	if resp.StatusCode != 201 {
		t.Fatalf("upload status=%d body=%v", resp.StatusCode, uploaded)
	}
	if uploaded["sample_id"] != "QC_01" || uploaded["group"] != "QC" ||
		uploaded["mzml_rel"] != "mzml/neg/QC_01.mzML" ||
		int(uploaded["bytes"].(float64)) != len("qc-mzml-bytes") {
		t.Fatalf("unexpected uploaded sample: %v", uploaded)
	}
	managedPath := uploaded["mzml_path"].(string)
	if data, err := os.ReadFile(managedPath); err != nil || string(data) != "qc-mzml-bytes" {
		t.Fatalf("managed upload missing or corrupt: %v %q", err, string(data))
	}
	// Duplicate sample returns 409.
	status, _ = uploadMultipart(t, ts.URL+"/api/projects/"+projectID+"/samples/upload", "dup.mzML", "dup", map[string]string{
		"sample_id": "QC_01", "role": "qc", "polarity": "neg",
	})
	if status != 409 {
		t.Fatalf("expected 409 duplicate upload, got %d", status)
	}
	// Missing polarity returns 400.
	status, _ = uploadMultipart(t, ts.URL+"/api/projects/"+projectID+"/samples/upload", "bad.mzML", "bad", map[string]string{
		"role": "qc",
	})
	if status != 400 {
		t.Fatalf("expected 400 missing polarity, got %d", status)
	}
	// Non-mzML upload returns 400.
	status, _ = uploadMultipart(t, ts.URL+"/api/projects/"+projectID+"/samples/upload", "bad.txt", "bad", map[string]string{
		"role": "qc", "polarity": "neg",
	})
	if status != 400 {
		t.Fatalf("expected 400 bad extension, got %d", status)
	}

	// Register local path (copied into managed project storage).
	sourceDir := filepath.Join(dir, "sources")
	if err := os.MkdirAll(sourceDir, 0o755); err != nil {
		t.Fatal(err)
	}
	c12Path := filepath.Join(sourceDir, "c12.mzML")
	if err := os.WriteFile(c12Path, []byte("c12-bytes"), 0o644); err != nil {
		t.Fatal(err)
	}
	status, c12 := doJSONRequest(t, "POST", ts.URL+"/api/projects/"+projectID+"/samples", map[string]any{
		"sample_id": "C12_01", "role": "mock", "polarity": "neg", "normalized_id": "C12_01", "mzml_path": c12Path,
	})
	if status != 201 || c12["sample_id"] != "C12_01" || c12["group"] != "Mock" {
		t.Fatalf("register sample failed: %d %v", status, c12)
	}
	c13Path := filepath.Join(sourceDir, "c13.mzML")
	if err := os.WriteFile(c13Path, []byte("c13-bytes"), 0o644); err != nil {
		t.Fatal(err)
	}
	status, _ = doJSONRequest(t, "POST", ts.URL+"/api/projects/"+projectID+"/samples", map[string]any{
		"sample_id": "C13_01", "role": "label", "polarity": "neg", "normalized_id": "C13_01", "mzml_path": c13Path,
	})
	if status != 201 {
		t.Fatalf("register c13 failed: %d", status)
	}
	blankPath := filepath.Join(sourceDir, "blank.mzML")
	if err := os.WriteFile(blankPath, []byte("blank-bytes"), 0o644); err != nil {
		t.Fatal(err)
	}
	status, _ = doJSONRequest(t, "POST", ts.URL+"/api/projects/"+projectID+"/samples", map[string]any{
		"sample_id": "BK_01", "role": "blank", "polarity": "neg", "normalized_id": "BK_01", "mzml_path": blankPath,
	})
	if status != 201 {
		t.Fatalf("register blank failed: %d", status)
	}

	// Samples listing / reference validation.
	status, samples := doJSONRequest(t, "GET", ts.URL+"/api/projects/"+projectID+"/samples", nil)
	if status != 200 || len(samples["samples"].([]any)) != 4 {
		t.Fatalf("list samples failed: %d %v", status, samples)
	}
	status, _ = doJSONRequest(t, "PATCH", ts.URL+"/api/projects/"+projectID, map[string]any{"reference_sample": "BK_01"})
	if status != 400 {
		t.Fatalf("blank reference should be 400, got %d", status)
	}
	status, patched := doJSONRequest(t, "PATCH", ts.URL+"/api/projects/"+projectID, map[string]any{
		"name": "API test renamed", "reference_sample": "QC_01",
	})
	if status != 200 || patched["name"] != "API test renamed" || patched["reference_sample"] != "QC_01" {
		t.Fatalf("patch project failed: %d %v", status, patched)
	}

	// Create and execute a full run.
	status, run := doJSONRequest(t, "POST", ts.URL+"/api/projects/"+projectID+"/runs", map[string]any{
		"polarity": "neg", "workers": 1, "threads": 1,
	})
	if status != 201 {
		t.Fatalf("create run failed: %d %v", status, run)
	}
	runID := run["id"].(string)
	deadline := time.Now().Add(10 * time.Second)
	var final map[string]any
	for {
		status, final = doJSONRequest(t, "GET", ts.URL+"/api/runs/"+runID, nil)
		if status != 200 {
			t.Fatalf("get run failed: %d %v", status, final)
		}
		if st := final["status"].(string); st == "succeeded" || st == "failed" || st == "cancelled" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("run did not finish: %v", final)
		}
		time.Sleep(20 * time.Millisecond)
	}
	if final["status"] != "succeeded" {
		t.Fatalf("run failed: %v", final)
	}
	steps := final["steps"].([]any)
	if len(steps) != 6 {
		t.Fatalf("expected 6 steps, got %d", len(steps))
	}
	status, runJobs := doJSONRequest(t, "GET", ts.URL+"/api/runs/"+runID+"/jobs", nil)
	if status != 200 || len(runJobs["jobs"].([]any)) != 6 {
		t.Fatalf("run jobs failed: %d %v", status, runJobs)
	}
	status, filtered := doJSONRequest(t, "GET", ts.URL+"/api/jobs?run_id="+runID, nil)
	if status != 200 || len(filtered["jobs"].([]any)) != 6 {
		t.Fatalf("jobs filter failed: %d %v", status, filtered)
	}
	status, libJob := doJSONRequest(t, "POST", ts.URL+"/api/runs/"+runID+"/library-match", map[string]any{
		"spectra": "libraries/mona/library-spectra.tsv", "polarity": "neg", "top_candidates": 3,
	})
	if status != 201 || libJob["kind"] != "library_match" || libJob["run_id"] != runID {
		t.Fatalf("run library-match failed: %d %v", status, libJob)
	}
	libJobID := libJob["id"].(string)
	libDeadline := time.Now().Add(10 * time.Second)
	for {
		status, finished := doJSONRequest(t, "GET", ts.URL+"/api/jobs/"+libJobID, nil)
		if status == 200 && finished["status"] == "succeeded" {
			break
		}
		if status == 200 && finished["status"] == "failed" {
			t.Fatalf("library job failed: %v", finished)
		}
		if time.Now().After(libDeadline) {
			t.Fatalf("library job did not finish: %d %v", status, finished)
		}
		time.Sleep(20 * time.Millisecond)
	}
	// Library catalog, candidate review and auditable export.
	status, libraries := doJSONRequest(t, "GET", ts.URL+"/api/libraries", nil)
	if status != 200 || len(libraries["libraries"].([]any)) != 2 {
		t.Fatalf("library catalog failed: %d %v", status, libraries)
	}
	status, cands := doJSONRequest(t, "GET", ts.URL+"/api/runs/"+runID+"/library-candidates?polarity=neg&type=spectrum", nil)
	if status != 200 || cands["total"].(float64) != 2 || len(cands["rows"].([]any)) != 2 {
		t.Fatalf("library candidates failed: %d %v", status, cands)
	}
	firstRow := cands["rows"].([]any)[0].(map[string]any)
	if firstRow["candidate_key"] != "spectrum:45:spec:1" || firstRow["decision"] != "pending" {
		t.Fatalf("unexpected candidate row: %v", firstRow)
	}
	if status, _ := doJSONRequest(t, "POST", ts.URL+"/api/runs/"+runID+"/library-export", map[string]any{"polarity": "neg"}); status != 400 {
		t.Fatalf("export without accepted candidates should be 400, got %d", status)
	}
	status, bulkResp := doJSONRequest(t, "POST", ts.URL+"/api/runs/"+runID+"/curation/bulk", map[string]any{
		"polarity": "neg", "candidate_type": "spectrum", "decision": "accepted",
		"note": "bulk accepted", "reviewer": "bulk-qa",
		"items": []map[string]any{
			{"feature_index": 45, "library_spectrum_id": "spec:1", "compound_name": "Acetylenedicarboxylic acid"},
			{"feature_index": 82, "library_spectrum_id": "spec:2", "compound_name": "Deoxyglucose"},
		},
	})
	if status != 200 || bulkResp["updated"].(float64) != 2 || bulkResp["decision"] != "accepted" {
		t.Fatalf("bulk curation failed: %d %v", status, bulkResp)
	}
	if status, _ := doJSONRequest(t, "POST", ts.URL+"/api/runs/"+runID+"/curation/bulk", map[string]any{
		"polarity": "neg", "candidate_type": "spectrum", "decision": "accepted", "items": []map[string]any{},
	}); status != 400 {
		t.Fatalf("empty bulk request should be 400, got %d", status)
	}
	if status, _ := doJSONRequest(t, "PUT", ts.URL+"/api/runs/"+runID+"/curation", map[string]any{
		"polarity": "neg", "candidate_type": "spectrum", "feature_index": 82, "decision": "accepted",
	}); status != 400 {
		t.Fatalf("review missing spectrum id should be 400, got %d", status)
	}
	status, review := doJSONRequest(t, "PUT", ts.URL+"/api/runs/"+runID+"/curation", map[string]any{
		"polarity": "neg", "candidate_type": "spectrum", "feature_index": 82, "library_spectrum_id": "spec:2",
		"compound_name": "Deoxyglucose", "decision": "accepted", "note": "mirror supports", "reviewer": "qa",
	})
	if status != 200 || review["candidate_key"] != "spectrum:82:spec:2" || review["decision"] != "accepted" {
		t.Fatalf("accept spectrum candidate failed: %d %v", status, review)
	}
	status, compoundReview := doJSONRequest(t, "PUT", ts.URL+"/api/runs/"+runID+"/curation", map[string]any{
		"polarity": "neg", "candidate_type": "compound", "feature_index": 1, "compound_id": "c:1",
		"adduct": "[M+FA-H]-", "compound_name": "5-Hydroxy-L-tryptophan", "decision": "accepted",
	})
	if status != 200 || compoundReview["candidate_key"] != "compound:1:c:1:[M+FA-H]-" {
		t.Fatalf("accept compound candidate failed: %d %v", status, compoundReview)
	}
	status, tolerated := doJSONRequest(t, "PUT", ts.URL+"/api/runs/"+runID+"/curation", map[string]any{
		"polarity": "neg", "candidate_type": "spectrum", "feature_index": 45, "library_spectrum_id": "spec:1",
		"decision": "rejected",
	})
	if status != 200 || tolerated["decision"] != "rejected" {
		t.Fatalf("reject candidate failed: %d %v", status, tolerated)
	}
	status, reviews := doJSONRequest(t, "GET", ts.URL+"/api/runs/"+runID+"/curation?polarity=neg", nil)
	if status != 200 || len(reviews["reviews"].([]any)) != 3 {
		t.Fatalf("curation list failed: %d %v", status, reviews)
	}
	status, acceptedCands := doJSONRequest(t, "GET", ts.URL+"/api/runs/"+runID+"/library-candidates?polarity=neg&decision=accepted", nil)
	if status != 200 || acceptedCands["total"].(float64) != 1 || acceptedCands["rows"].([]any)[0].(map[string]any)["decision"] != "accepted" {
		t.Fatalf("decision filter failed: %d %v", status, acceptedCands)
	}
	status, export := doJSONRequest(t, "POST", ts.URL+"/api/runs/"+runID+"/library-export", map[string]any{"polarity": "neg"})
	if status != 201 || export["accepted"].(float64) != 2 || export["rows_written"].(float64) != 2 {
		t.Fatalf("library export failed: %d %v", status, export)
	}
	downloadPath := export["download_path"].(string)
	exportResp, err := http.Get(ts.URL + downloadPath)
	if err != nil {
		t.Fatal(err)
	}
	exportBody, _ := io.ReadAll(exportResp.Body)
	exportResp.Body.Close()
	if exportResp.StatusCode != 200 || !strings.Contains(string(exportBody), "Deoxyglucose") || !strings.Contains(string(exportBody), "5-Hydroxy-L-tryptophan") {
		t.Fatalf("library export download failed: %d %s", exportResp.StatusCode, exportBody)
	}
	if cd := exportResp.Header.Get("Content-Disposition"); !strings.Contains(cd, "attachment") {
		t.Fatalf("expected attachment header, got %q", cd)
	}

	// Versioned, multi-run library release API.
	status, sources := doJSONRequest(t, "GET", ts.URL+"/api/library-releases/sources", nil)
	if status != 200 || len(sources["sources"].([]any)) != 1 || sources["sources"].([]any)[0].(map[string]any)["accepted_reviews"].(float64) != 2 {
		t.Fatalf("release sources failed: %d %v", status, sources)
	}
	status, release := doJSONRequest(t, "POST", ts.URL+"/api/library-releases", map[string]any{
		"run_ids": []string{runID}, "version": "api-v1", "name": "API release",
		"created_by": "qa", "min_rt_model_observations": 1,
	})
	if status != 201 || release["version"] != "api-v1" || release["entries_count"].(float64) != 2 ||
		release["spectrum_entries"].(float64) != 1 || release["compound_entries"].(float64) != 1 ||
		release["rt_model_entries"].(float64) != 2 || release["accepted_reviews"].(float64) != 2 {
		t.Fatalf("create release failed: %d %v", status, release)
	}
	releaseID := release["id"].(string)
	releaseDownload := release["download_path"].(string)
	releaseEntriesResp, err := http.Get(ts.URL + releaseDownload)
	if err != nil {
		t.Fatal(err)
	}
	releaseEntriesBody, _ := io.ReadAll(releaseEntriesResp.Body)
	releaseEntriesResp.Body.Close()
	if releaseEntriesResp.StatusCode != 200 || !strings.Contains(string(releaseEntriesBody), "Deoxyglucose") ||
		!strings.Contains(string(releaseEntriesBody), "5-Hydroxy-L-tryptophan") ||
		!strings.Contains(string(releaseEntriesBody), "rt_model_seconds") {
		t.Fatalf("release entries download failed: %d %s", releaseEntriesResp.StatusCode, releaseEntriesBody)
	}
	rtResp, err := http.Get(ts.URL + release["rt_model_download_path"].(string))
	if err != nil {
		t.Fatal(err)
	}
	rtBody, _ := io.ReadAll(rtResp.Body)
	rtResp.Body.Close()
	if rtResp.StatusCode != 200 || !strings.Contains(string(rtBody), "library_spectrum_id\tspec:2") ||
		!strings.Contains(string(rtBody), "compound_id\tc:1") || !strings.Contains(string(rtBody), "\t100\t30\t1\t0\n") {
		t.Fatalf("release rt model download failed: %d %s", rtResp.StatusCode, rtBody)
	}
	manifestResp, err := http.Get(ts.URL + release["manifest_download_path"].(string))
	if err != nil {
		t.Fatal(err)
	}
	manifestBody, _ := io.ReadAll(manifestResp.Body)
	manifestResp.Body.Close()
	if manifestResp.StatusCode != 200 || !strings.Contains(string(manifestBody), `"schema_version": "1.0"`) ||
		!strings.Contains(string(manifestBody), `"accepted_reviews": 2`) || !strings.Contains(string(manifestBody), `"sha256"`) {
		t.Fatalf("release manifest download failed: %d %s", manifestResp.StatusCode, manifestBody)
	}
	status, releases := doJSONRequest(t, "GET", ts.URL+"/api/library-releases", nil)
	if status != 200 || len(releases["releases"].([]any)) != 1 {
		t.Fatalf("release list failed: %d %v", status, releases)
	}
	status, gotRelease := doJSONRequest(t, "GET", ts.URL+"/api/library-releases/"+releaseID, nil)
	if status != 200 || gotRelease["id"] != releaseID || gotRelease["manifest_sha256"] == "" {
		t.Fatalf("release get failed: %d %v", status, gotRelease)
	}
	if status, _ := doJSONRequest(t, "POST", ts.URL+"/api/library-releases", map[string]any{"run_ids": []string{runID}, "version": "api-v1"}); status != 409 {
		t.Fatalf("expected 409 duplicate release version, got %d", status)
	}
	if status, _ := doJSONRequest(t, "POST", ts.URL+"/api/library-releases", map[string]any{"version": "bad version"}); status != 400 {
		t.Fatalf("expected 400 invalid release version, got %d", status)
	}
	if status, _ := doJSONRequest(t, "GET", ts.URL+"/api/library-releases/rel-missing", nil); status != 404 {
		t.Fatalf("expected 404 unknown release, got %d", status)
	}

	// Live annotation/network step-view APIs.
	status, ann := doJSONRequest(t, "GET", ts.URL+"/api/runs/"+runID+"/annotation?polarity=neg", nil)
	if status != 200 || ann["available"] != true || ann["job_id"] != libJobID ||
		len(ann["calibration"].([]any)) != 1 || len(ann["top_candidates"].([]any)) == 0 {
		t.Fatalf("annotation summary failed: %d %v", status, ann)
	}
	totals := ann["candidate_totals"].(map[string]any)
	if totals["spectrum"].(float64) != 2 || totals["compound"].(float64) != 1 {
		t.Fatalf("unexpected annotation candidate totals: %v", totals)
	}
	status, annDetail := doJSONRequest(t, "GET", ts.URL+"/api/runs/"+runID+"/annotation/candidate?polarity=neg&type=spectrum&feature_index=82&library_spectrum_id=spec:2", nil)
	if status != 200 || annDetail["candidate"].(map[string]any)["compound_name"] != "Deoxyglucose" ||
		annDetail["candidate_type"] != "spectrum" {
		t.Fatalf("annotation candidate detail failed: %d %v", status, annDetail)
	}
	if status, _ := doJSONRequest(t, "GET", ts.URL+"/api/runs/"+runID+"/annotation/candidate?polarity=neg&type=spectrum&feature_index=82&library_spectrum_id=missing", nil); status != 404 {
		t.Fatalf("expected 404 for missing annotation candidate, got %d", status)
	}
	if status, _ := doJSONRequest(t, "GET", ts.URL+"/api/runs/"+runID+"/annotation?polarity=sideways", nil); status != 400 {
		t.Fatalf("expected 400 for bad annotation polarity, got %d", status)
	}
	status, net := doJSONRequest(t, "GET", ts.URL+"/api/runs/"+runID+"/network?polarity=neg&edge_kind=adduct&limit=10", nil)
	if status != 200 || net["available"] != true || net["polarity"] != "neg" {
		t.Fatalf("network view failed: %d %v", status, net)
	}
	edgeTable := net["edge_table"].(map[string]any)
	if edgeTable["kind"] != "adduct" || edgeTable["limit"].(float64) != 10 {
		t.Fatalf("unexpected network edge table: %v", edgeTable)
	}
	if status, _ := doJSONRequest(t, "GET", ts.URL+"/api/runs/"+runID+"/network?polarity=neg&offset=-1", nil); status != 400 {
		t.Fatalf("expected 400 for negative network offset, got %d", status)
	}
	if status, _ := doJSONRequest(t, "GET", ts.URL+"/api/runs/"+runID+"/network?polarity=neg&component_id=C-missing", nil); status != 404 {
		t.Fatalf("expected 404 for missing network component, got %d", status)
	}

	status, results := doJSONRequest(t, "GET", ts.URL+"/api/runs/"+runID+"/results", nil)
	if status != 200 {
		t.Fatalf("run results failed: %d %v", status, results)
	}
	for _, key := range []string{"featurefinder", "consensus", "associate", "isotope", "mirror", "network"} {
		if results[key] == nil {
			t.Errorf("run results missing %q: %v", key, results)
		}
	}
	status, runs := doJSONRequest(t, "GET", ts.URL+"/api/projects/"+projectID+"/runs", nil)
	if status != 200 || len(runs["runs"].([]any)) != 1 {
		t.Fatalf("project runs failed: %d %v", status, runs)
	}
	if status, _ := doJSONRequest(t, "POST", ts.URL+"/api/runs/"+runID+"/retry", nil); status != 409 {
		t.Fatalf("expected 409 retry succeeded run, got %d", status)
	}
	firstJobID := steps[0].(map[string]any)["job_id"].(string)
	if status, _ := doJSONRequest(t, "POST", ts.URL+"/api/jobs/"+firstJobID+"/retry", nil); status != 409 {
		t.Fatalf("expected 409 retrying child job, got %d", status)
	}
	if status, _ := doJSONRequest(t, "POST", ts.URL+"/api/runs/"+runID+"/cancel", nil); status != 409 {
		t.Fatalf("expected 409 cancel finished run, got %d", status)
	}
	if status, _ := doJSONRequest(t, "GET", ts.URL+"/api/runs/run-missing", nil); status != 404 {
		t.Fatalf("expected 404 unknown run, got %d", status)
	}
	if status, _ := doJSONRequest(t, "GET", ts.URL+"/api/projects/proj-missing", nil); status != 404 {
		t.Fatalf("expected 404 unknown project, got %d", status)
	}

	// Delete uploaded sample (removes managed file and clears reference).
	status, deleted := doJSONRequest(t, "DELETE", ts.URL+"/api/projects/"+projectID+"/samples/QC_01", nil)
	if status != 200 || deleted["deleted"] != "QC_01" {
		t.Fatalf("delete sample failed: %d %v", status, deleted)
	}
	if _, err := os.Stat(managedPath); !os.IsNotExist(err) {
		t.Fatalf("managed upload should be removed: %v", err)
	}
	status, afterDelete := doJSONRequest(t, "GET", ts.URL+"/api/projects/"+projectID, nil)
	if ref, _ := afterDelete["reference_sample"].(string); status != 200 || ref != "" {
		t.Fatalf("reference sample should be cleared: %d %v", status, afterDelete)
	}
	// Verify the uploaded sample is gone from listing.
	status, samples = doJSONRequest(t, "GET", ts.URL+"/api/projects/"+projectID+"/samples", nil)
	if status != 200 || len(samples["samples"].([]any)) != 3 {
		t.Fatalf("list samples after delete failed: %d %v", status, samples)
	}
}

func TestOpenMSContainmentFromServerPackage(t *testing.T) {
	// Guard against accidental behavior changes in routes: all new endpoints
	// remain under /api/ and unknown /api paths return JSON 404 (not SPA HTML).
	ts, _ := newAPITestServer(t)
	resp, err := http.Get(ts.URL + "/api/does-not-exist")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 404 {
		t.Fatalf("expected 404 for unknown api path, got %d", resp.StatusCode)
	}
}

func TestBatchUpdateSamplesAPI(t *testing.T) {
	ts := testServer(t)
	status, project := doJSONRequest(t, "POST", ts.URL+"/api/projects", map[string]any{"name": "sample info api"})
	if status != 201 {
		t.Fatalf("create project: %d", status)
	}
	projectID := project["id"].(string)
	sourceDir := t.TempDir()
	for _, name := range []string{"QC_01.mzML", "C12_01.mzML"} {
		path := filepath.Join(sourceDir, name)
		if err := os.WriteFile(path, []byte("bytes-"+name), 0o644); err != nil {
			t.Fatal(err)
		}
		status, sample := doJSONRequest(t, "POST", ts.URL+"/api/projects/"+projectID+"/samples", map[string]any{
			"sample_id": strings.TrimSuffix(name, ".mzML"), "role": "unknown", "polarity": "neg", "mzml_path": path,
		})
		if status != 201 {
			t.Fatalf("register %s: %d %v", name, status, sample)
		}
	}
	updates := []map[string]any{
		{"sample_id": "QC_01", "role": "qc", "polarity": "neg", "normalized_id": "QC_01", "group": "QC", "injection_order": 1, "batch": "Batch A", "metadata": map[string]string{"treated": "no", "plate": "P1"}},
		{"sample_id": "C12_01", "role": "mock", "polarity": "pos", "normalized_id": "C12_01", "group": "Mock", "injection_order": 2, "batch": "Batch A", "metadata": map[string]string{"treated": "yes"}},
	}
	status, result := doJSONRequest(t, "PATCH", ts.URL+"/api/projects/"+projectID+"/samples", map[string]any{"updates": updates})
	if status != 200 || int(result["updated"].(float64)) != 2 {
		t.Fatalf("batch update failed: %d %v", status, result)
	}
	samples := result["samples"].([]any)
	first := samples[0].(map[string]any)
	if first["injection_order"].(float64) != 1 || first["batch"] != "Batch A" || first["metadata"].(map[string]any)["treated"] != "no" {
		t.Fatalf("unexpected sample info: %v", first)
	}
	// Reference blank rejection through API.
	doJSONRequest(t, "PATCH", ts.URL+"/api/projects/"+projectID, map[string]any{"reference_sample": "QC_01"})
	status, _ = doJSONRequest(t, "PATCH", ts.URL+"/api/projects/"+projectID+"/samples/QC_01", map[string]any{
		"role": "blank", "polarity": "neg", "normalized_id": "QC_01",
	})
	if status != 400 {
		t.Fatalf("expected 400 reference blank rejection, got %d", status)
	}
	status, _ = doJSONRequest(t, "PATCH", ts.URL+"/api/projects/"+projectID+"/samples/QC_01", map[string]any{
		"role": "qc", "polarity": "pos", "normalized_id": "C12_01",
	})
	if status != 409 {
		t.Fatalf("expected 409 duplicate normalized id, got %d", status)
	}
	status, _ = doJSONRequest(t, "PATCH", ts.URL+"/api/projects/"+projectID+"/samples", map[string]any{"updates": []any{}})
	if status != 400 {
		t.Fatalf("expected 400 empty updates, got %d", status)
	}
}
