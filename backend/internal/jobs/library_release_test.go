package jobs

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type releaseSeed struct {
	manager *Manager
	root    string
}

func newReleaseSeed(t *testing.T) *releaseSeed {
	t.Helper()
	root := t.TempDir()
	engineBin := fakeEngine(t, root, "")
	manager := testManager(t, filepath.Join(root, "data"), engineBin, fakeOpenMS(t, root))
	for _, project := range []*Project{
		{ID: "proj-a", Name: "Project A", CreatedAt: now(), UpdatedAt: now()},
		{ID: "proj-b", Name: "Project B", CreatedAt: now(), UpdatedAt: now()},
	} {
		if err := manager.store.CreateProject(project); err != nil {
			t.Fatal(err)
		}
	}
	return &releaseSeed{manager: manager, root: root}
}

func (s *releaseSeed) addRun(t *testing.T, runID, projectID string, status Status, spectraCSV, compoundsCSV string) string {
	t.Helper()
	runDir := filepath.Join(s.root, "runs", runID)
	outDir := filepath.Join(runDir, "library", "neg")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatal(err)
	}
	run := &Run{
		ID: runID, ProjectID: projectID, Status: status, CreatedAt: now(),
		Config: PipelineConfig{Polarity: "neg"}, RunDir: runDir,
	}
	if err := s.manager.store.SaveRun(run); err != nil {
		t.Fatal(err)
	}
	if status == StatusSucceeded {
		job := &Job{
			ID: "job-" + runID, Kind: "library_match", Status: StatusSucceeded,
			CreatedAt: now(), ProjectID: projectID, RunID: runID,
			Request: map[string]any{"polarity": "neg", "out_dir": outDir},
		}
		if err := s.manager.store.Save(job); err != nil {
			t.Fatal(err)
		}
		if spectraCSV != "" {
			if err := os.WriteFile(filepath.Join(outDir, "library-candidates.csv"), []byte(spectraCSV), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		if compoundsCSV != "" {
			if err := os.WriteFile(filepath.Join(outDir, "library-compounds-candidates.csv"), []byte(compoundsCSV), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	return outDir
}

func (s *releaseSeed) review(t *testing.T, runID string, input LibraryReviewInput) {
	t.Helper()
	if input.Reviewer == "" {
		input.Reviewer = "curator"
	}
	if _, err := s.manager.SaveLibraryReview(runID, input); err != nil {
		t.Fatal(err)
	}
}

const releaseSpectraHeader = "feature_index,query_mz,query_rt_seconds,query_sample,library_spectrum_id,library_compound_id,compound_name,formula,inchikey,library_adduct,library_source,precursor_error_ppm,cosine,matched_fraction,status,flags,tdc_outcome,fdr_qvalue,rt_reference_seconds,rt_error_seconds,rt_tolerance_seconds,rt_status,library_license\n"
const releaseCompoundsHeader = "feature_index,query_mz,query_rt_seconds,query_sample,compound_id,compound_name,formula,adduct,theoretical_mz,mz_error_ppm,status,flags,source,license,rt_status\n"

func seedReleaseRuns(t *testing.T, seed *releaseSeed) {
	t.Helper()
	spectraA := releaseSpectraHeader +
		"82,163.06,100.0,C13_01,spec:deoxy,cmp:deoxy,Deoxyglucose,C6H12O5,KEY-A,[M-H]-,mona,1.2,0.6,0.5,ms2_supported,flagA,target,0.04,105,5,30,rt_consistent,MoNA licence\n" +
		"91,163.06,101.0,C13_01,spec:deoxy,cmp:deoxy,Deoxyglucose,C6H12O5,KEY-A,[M-H]-,mona,1.2,0.5,0.4,ms2_supported,,target,0.04,105,4,30,rt_consistent,MoNA licence\n" +
		"45,112.98,920.0,C12_03,spec:other,cmp:other,Other,C4H2O4,KEY-B,[M-H]-,mona,0.2,0.2,0.1,ms2_rejected,,target,0.4,,,30,no_rt_model,MoNA licence\n"
	spectraB := releaseSpectraHeader +
		"90,163.06,110.0,C13_02,spec:deoxy,cmp:deoxy,Deoxyglucose,C6H12O5,KEY-A,[M-H]-,mona,1.0,0.7,0.6,ms2_supported,flagA,target,0.02,105,5,30,rt_consistent,MoNA licence\n" +
		"92,163.06,114.0,C13_02,spec:deoxy,cmp:deoxy,Deoxyglucose,C6H12O5,KEY-A,[M-H]-,mona,1.0,0.65,0.55,ms2_supported,,target,0.02,105,9,30,rt_consistent,MoNA licence\n"
	compoundA := releaseCompoundsHeader +
		"1,265.08,200.0,C12_03,cmp:trp,Tryptophan,C11H12N2O2,[M+FA-H]-,265.08,5.8,ms1_exact_mass,s1,tidymass,KEGG licence,no_rt_model\n"
	seed.addRun(t, "run-a", "proj-a", StatusSucceeded, spectraA, compoundA)
	seed.addRun(t, "run-b", "proj-b", StatusSucceeded, spectraB, "")

	// run-a: accept Deoxyglucose spectrum, Tryptophan compound, reject Other.
	seed.review(t, "run-a", LibraryReviewInput{
		Polarity: "neg", CandidateType: "spectrum", FeatureIndex: 82, LibrarySpectrumID: "spec:deoxy",
		CompoundName: "Deoxyglucose", Decision: "accepted", Note: "mirror match", Reviewer: "alice",
	})
	seed.review(t, "run-a", LibraryReviewInput{
		Polarity: "neg", CandidateType: "compound", FeatureIndex: 1, CompoundID: "cmp:trp", Adduct: "[M+FA-H]-",
		CompoundName: "Tryptophan", Decision: "accepted", Note: "MS1 only", Reviewer: "alice",
	})
	seed.review(t, "run-a", LibraryReviewInput{
		Polarity: "neg", CandidateType: "spectrum", FeatureIndex: 45, LibrarySpectrumID: "spec:other",
		CompoundName: "Other", Decision: "rejected", Reviewer: "alice",
	})
	// run-b: accept the same spectrum on two features (n_runs=2, n_acceptances=3).
	seed.review(t, "run-b", LibraryReviewInput{
		Polarity: "neg", CandidateType: "spectrum", FeatureIndex: 90, LibrarySpectrumID: "spec:deoxy",
		CompoundName: "Deoxyglucose", Decision: "accepted", Note: "second run", Reviewer: "bob",
	})
	seed.review(t, "run-b", LibraryReviewInput{
		Polarity: "neg", CandidateType: "spectrum", FeatureIndex: 92, LibrarySpectrumID: "spec:deoxy",
		CompoundName: "Deoxyglucose", Decision: "accepted", Note: "second feature", Reviewer: "bob",
	})
}

func TestLibraryReleaseSourcesAndMergedExport(t *testing.T) {
	seed := newReleaseSeed(t)
	seedReleaseRuns(t, seed)
	manager := seed.manager

	sources := manager.ListLibraryReleaseSources()
	if len(sources) != 2 {
		t.Fatalf("expected 2 release sources, got %+v", sources)
	}
	byRun := map[string]LibraryReleaseSource{}
	for _, source := range sources {
		byRun[source.RunID] = source
	}
	if byRun["run-a"].AcceptedReviews != 2 || byRun["run-a"].RejectedReviews != 1 || byRun["run-a"].ProjectName != "Project A" {
		t.Fatalf("unexpected run-a source: %+v", byRun["run-a"])
	}
	if byRun["run-a"].AcceptedByPolarity["neg"] != 2 {
		t.Fatalf("unexpected polarity counts: %+v", byRun["run-a"].AcceptedByPolarity)
	}
	if byRun["run-b"].AcceptedReviews != 2 {
		t.Fatalf("unexpected run-b source: %+v", byRun["run-b"])
	}

	release, err := manager.CreateLibraryRelease(LibraryReleaseInput{
		Name: "Plant 13C library", CreatedBy: "alice",
	})
	if err != nil {
		t.Fatal(err)
	}
	if release.Version != "v1" || release.Name != "Plant 13C library" || release.CreatedBy != "alice" {
		t.Fatalf("unexpected release metadata: %+v", release)
	}
	if release.EntriesCount != 2 || release.SpectrumEntries != 1 || release.CompoundEntries != 1 ||
		release.AcceptedReviews != 4 || release.RunsCount != 2 || release.RTModelEntries != 1 {
		t.Fatalf("unexpected release counts: %+v", release)
	}
	if strings.Join(release.SourceRunIDs, ",") != "run-a,run-b" {
		t.Fatalf("unexpected source run ids: %v", release.SourceRunIDs)
	}

	header, rows, err := readCSVMap(release.EntriesPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(header) != 33 || len(rows) != 2 {
		t.Fatalf("unexpected release entries shape: %d cols, %d rows", len(header), len(rows))
	}
	var spectrumRow, compoundRow map[string]string
	for _, row := range rows {
		if row["entry_type"] == "spectrum" {
			spectrumRow = row
		} else if row["entry_type"] == "compound" {
			compoundRow = row
		}
	}
	if spectrumRow == nil || compoundRow == nil {
		t.Fatalf("missing merged entries: %+v", rows)
	}
	if spectrumRow["entry_key"] != "spectrum:neg:spec:deoxy" || spectrumRow["n_runs"] != "2" || spectrumRow["n_acceptances"] != "3" {
		t.Fatalf("unexpected spectrum merge row: %+v", spectrumRow)
	}
	if spectrumRow["run_ids"] != "run-a; run-b" || spectrumRow["reviewers"] != "alice; bob" || spectrumRow["statuses"] != "ms2_supported" {
		t.Fatalf("unexpected spectrum provenance: %+v", spectrumRow)
	}
	if spectrumRow["query_rt_seconds_median"] != "110" || spectrumRow["cosine_median"] != "0.65" || spectrumRow["cosine_max"] != "0.7" || spectrumRow["fdr_qvalue_min"] != "0.02" {
		t.Fatalf("unexpected spectrum aggregates: %+v", spectrumRow)
	}
	if spectrumRow["tdc_outcomes"] != "target" || spectrumRow["rt_statuses"] != "rt_consistent" {
		t.Fatalf("unexpected calibration columns: %+v", spectrumRow)
	}
	if spectrumRow["rt_model_seconds"] != "106" || spectrumRow["rt_model_tolerance_seconds"] != "30" || spectrumRow["rt_model_n"] != "2" {
		t.Fatalf("unexpected spectrum RT model fields: %+v", spectrumRow)
	}
	if !strings.Contains(spectrumRow["notes"], "run-a/alice: mirror match") || !strings.Contains(spectrumRow["notes"], "run-b/bob: second run") {
		t.Fatalf("notes not preserved: %q", spectrumRow["notes"])
	}
	if spectrumRow["license"] != "MoNA licence" || spectrumRow["compound_id"] != "cmp:deoxy" || spectrumRow["adduct"] != "[M-H]-" {
		t.Fatalf("provenance not preserved: %+v", spectrumRow)
	}
	if compoundRow["entry_key"] != "compound:neg:cmp:trp:[M+FA-H]-" || compoundRow["n_runs"] != "1" || compoundRow["rt_model_n"] != "" || compoundRow["rt_model_seconds"] != "" {
		t.Fatalf("unexpected compound merge row: %+v", compoundRow)
	}
	if compoundRow["license"] != "KEGG licence" || compoundRow["statuses"] != "ms1_exact_mass" {
		t.Fatalf("unexpected compound provenance: %+v", compoundRow)
	}

	modelHeader, modelRows, err := readCSVMap(release.RTModelPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(modelHeader) != 8 || len(modelRows) != 1 {
		t.Fatalf("unexpected RT model shape: %v %+v", modelHeader, modelRows)
	}
	modelRow := modelRows[0]
	if modelRow["key_type"] != "library_spectrum_id" || modelRow["key"] != "spec:deoxy" || modelRow["adduct"] != "[M-H]-" ||
		modelRow["polarity"] != "neg" || modelRow["rt_model_seconds"] != "106" ||
		modelRow["rt_tolerance_seconds"] != "30" || modelRow["rt_model_n"] != "2" || modelRow["rt_model_mad_seconds"] != "6" {
		t.Fatalf("unexpected RT model row: %+v", modelRow)
	}

	var manifest map[string]any
	data, err := os.ReadFile(release.ManifestPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		t.Fatal(err)
	}
	if manifest["schema_version"] != "1.0" || manifest["version"] != "v1" || manifest["release_id"] != release.ID {
		t.Fatalf("unexpected manifest header: %v", manifest)
	}
	counts := manifest["counts"].(map[string]any)
	if counts["merged_entries"].(float64) != 2 || counts["rt_model_entries"].(float64) != 1 || counts["runs_used"].(float64) != 2 {
		t.Fatalf("unexpected manifest counts: %v", counts)
	}
	segments := manifest["selection"].(map[string]any)
	if segments["min_rt_model_observations"].(float64) != 2 {
		t.Fatalf("unexpected manifest selection: %v", segments)
	}
	if release.EntriesSHA256 == "" || release.RTModelSHA256 == "" || release.ManifestSHA256 == "" {
		t.Fatalf("missing file hashes: %+v", release)
	}
	if release.DownloadPath != "/api/library-releases/"+release.ID+"/download" ||
		release.RTModelDownloadPath != "/api/library-releases/"+release.ID+"/rt-model" ||
		release.ManifestDownloadPath != "/api/library-releases/"+release.ID+"/manifest" {
		t.Fatalf("unexpected download paths: %+v", release)
	}
	for kind, want := range map[string]string{
		"entries":  "isometatlas-release-v1-entries.tsv",
		"rt-model": "isometatlas-release-v1-rt-model.tsv",
		"manifest": "isometatlas-release-v1-manifest.json",
	} {
		path, name, _, err := manager.LibraryReleaseFile(release.ID, kind)
		if err != nil || path == "" || name != want {
			t.Fatalf("release file %s failed: %v %q", kind, err, name)
		}
	}
	if _, _, _, err := manager.LibraryReleaseFile(release.ID, "bogus"); err == nil {
		t.Fatal("expected error for unknown release file kind")
	}
	if _, _, _, err := manager.LibraryReleaseFile("rel-missing", "entries"); err == nil {
		t.Fatal("expected not found for unknown release")
	}
}

func TestLibraryReleaseVersioningAndValidation(t *testing.T) {
	seed := newReleaseSeed(t)
	seedReleaseRuns(t, seed)
	manager := seed.manager
	first, err := manager.CreateLibraryRelease(LibraryReleaseInput{})
	if err != nil {
		t.Fatal(err)
	}
	firstDir := first.Directory
	firstEntriesHash := first.EntriesSHA256
	firstEntriesData, _ := os.ReadFile(first.EntriesPath)

	// Explicit version; old immutable release stays unchanged.
	second, err := manager.CreateLibraryRelease(LibraryReleaseInput{
		RunIDs: []string{"run-a"}, Version: "2026.12-rc1", MinRTModelObservations: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if second.Version != "2026.12-rc1" || second.AcceptedReviews != 2 || second.RTModelEntries != 2 {
		t.Fatalf("unexpected second release: %+v", second)
	}
	if second.Directory == firstDir {
		t.Fatal("releases must use distinct directories")
	}
	if got, _ := os.ReadFile(first.EntriesPath); string(got) != string(firstEntriesData) {
		t.Fatal("first release entries changed after creating another release")
	}
	if still, _ := manager.store.GetLibraryRelease(first.ID); still.EntriesSHA256 != firstEntriesHash {
		t.Fatal("first release record changed")
	}

	// Auto version skips existing v1 and uses v2 despite the custom version.
	auto, err := manager.CreateLibraryRelease(LibraryReleaseInput{RunIDs: []string{"run-at"}})
	if err == nil {
		t.Fatalf("expected missing run error, got %+v", auto)
	}
	auto, err = manager.CreateLibraryRelease(LibraryReleaseInput{RunIDs: []string{"run-a"}})
	if err != nil {
		t.Fatal(err)
	}
	if auto.Version != "v2" || auto.Name == "" {
		t.Fatalf("expected auto version v2, got %+v", auto)
	}
	releases := manager.ListLibraryReleases()
	versions := map[string]bool{}
	for _, release := range releases {
		versions[release.Version] = true
	}
	if len(releases) != 3 || !versions["v1"] || !versions["v2"] || !versions["2026.12-rc1"] {
		t.Fatalf("unexpected release list: %+v", releases)
	}
	if got, err := manager.GetLibraryRelease(first.ID); err != nil || got.Version != "v1" {
		t.Fatalf("get release failed: %v %+v", err, got)
	}
	if _, err := manager.GetLibraryRelease("rel-missing"); err == nil {
		t.Fatal("expected not found for unknown release id")
	}

	// Duplicate explicit version, bad version/name/limits, empty/failed runs.
	if _, err := manager.CreateLibraryRelease(LibraryReleaseInput{Version: "v1"}); err == nil {
		t.Fatal("expected conflict for duplicate version")
	}
	for _, bad := range []LibraryReleaseInput{
		{Version: "bad version"},
		{Version: "-starts-with-dash"},
		{MinRTModelObservations: 101},
		{MinRTModelObservations: -1},
		{Name: strings.Repeat("x", 121)},
		{CreatedBy: strings.Repeat("x", 101)},
		{RunIDs: []string{"run-missing"}},
	} {
		if _, err := manager.CreateLibraryRelease(bad); err == nil {
			t.Errorf("expected validation error for %+v", bad)
		}
	}
	seed.addRun(t, "run-empty", "proj-a", StatusSucceeded, releaseSpectraHeader, "")
	if _, err := manager.CreateLibraryRelease(LibraryReleaseInput{RunIDs: []string{"run-empty"}}); err == nil {
		t.Fatal("expected error releasing a run with no accepted candidates")
	}
	seed.addRun(t, "run-failed", "proj-a", StatusFailed, "", "")
	if _, err := manager.CreateLibraryRelease(LibraryReleaseInput{RunIDs: []string{"run-a", "run-failed"}}); err == nil {
		t.Fatal("expected conflict for failed run")
	}
}
