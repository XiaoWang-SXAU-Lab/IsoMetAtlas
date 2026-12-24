package jobs

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func seedLibraryCurationRun(t *testing.T) (*Manager, string, string) {
	t.Helper()
	root := t.TempDir()
	engineBin := fakeEngine(t, root, "")
	manager := testManager(t, filepath.Join(root, "data"), engineBin, filepath.Join(root, "openms"))
	runDir := filepath.Join(root, "runs", "run-lib")
	outDir := filepath.Join(runDir, "library", "neg")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatal(err)
	}
	spectra := "feature_index,query_mz,query_rt_seconds,query_sample,library_spectrum_id,library_source,library_compound_id,compound_name,formula,inchikey,library_adduct,library_precursor_mz,precursor_error_ppm,cosine,matched_fraction,matched_peaks,decoy_cosine,score_margin,status,flags,library_license\n" +
		"45,112.9845287,923.45,C12_03,mona:spec1,tidymass,hmdb:HMDB001,Acetylenedicarboxylic acid,C4H2O4,KEY-1,[M-H]-,112.9845,0.25,0.24,0.14,1,0.0,0.24,ms2_rejected,flag1,MoNA licence\n" +
		"82,163.0606,100.0,C13_01,mona:spec2,tidymass,hmdb:HMDB002,Deoxyglucose,C6H12O6,KEY-2,[M-H]-,163.0601,1.2,0.58,0.50,5,0.10,0.48,ms2_supported,flag2,MoNA licence\n" +
		"90,200.0,110.0,QC_01,mona:spec3,tidymass,hmdb:HMDB003,Weak compound,C2H4O2,KEY-3,[M-H]-,200.1,3.0,0.20,0.10,1,0.0,0.20,ms2_weak,,\n"
	if err := os.WriteFile(filepath.Join(outDir, "library-candidates.csv"), []byte(spectra), 0o644); err != nil {
		t.Fatal(err)
	}
	compounds := "feature_index,query_mz,query_rt_seconds,query_sample,compound_id,compound_name,formula,exact_mass,mass_type,inchikey,adduct,theoretical_mz,mz_error_ppm,status,flags,source,license\n" +
		"1,265.0845526,103.59,C12_03,hmdb:HMDB001,5-Hydroxy-L-tryptophan,C11H12N2O3,220.0848,monoisotopic,KEY-4,[M+FA-H]-,265.0830,5.85,ms1_exact_mass,s1,KEGG,KEGG licence\n" +
		"2,300.0,120.0,QC_01,hmdb:HMDB009,Unrelated compound,C10H12N2O,188.095,monoisotopic,KEY-5,[M-H]-,300.0,1.0,ms1_exact_mass,,KEGG,KEGG licence\n"
	if err := os.WriteFile(filepath.Join(outDir, "library-compounds-candidates.csv"), []byte(compounds), 0o644); err != nil {
		t.Fatal(err)
	}
	run := &Run{
		ID: "run-lib", ProjectID: "proj-lib", Status: StatusSucceeded, CreatedAt: now(),
		Config: PipelineConfig{Polarity: "neg"},
		RunDir: runDir,
	}
	if err := manager.store.SaveRun(run); err != nil {
		t.Fatal(err)
	}
	job := &Job{
		ID: "job-lib", Kind: "library_match", Status: StatusSucceeded, CreatedAt: now(),
		ProjectID: "proj-lib", RunID: "run-lib",
		Request: map[string]any{"polarity": "neg", "out_dir": outDir},
	}
	if err := manager.store.Save(job); err != nil {
		t.Fatal(err)
	}
	return manager, "run-lib", runDir
}

func TestLibraryCatalog(t *testing.T) {
	root := t.TempDir()
	mona := filepath.Join(root, "mona")
	kegg := filepath.Join(root, "kegg")
	if err := os.MkdirAll(mona, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(kegg, 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(mona, "library-spectra.tsv"), []byte("a\n"), 0o644)
	_ = os.WriteFile(filepath.Join(kegg, "library-compounds.tsv"), []byte("a\n"), 0o644)
	_ = os.MkdirAll(filepath.Join(root, "empty"), 0o755)
	_ = os.MkdirAll(filepath.Join(root, ".hidden"), 0o755)
	_ = os.WriteFile(filepath.Join(root, ".hidden", "library-spectra.tsv"), []byte("a\n"), 0o644)

	manager, err := NewManager(Config{DataDir: filepath.Join(t.TempDir(), "data"), LibraryDir: root})
	if err != nil {
		t.Fatal(err)
	}
	got := manager.LibraryCatalog()
	if len(got) != 2 || got[0].ID != "kegg" || got[1].ID != "mona" {
		t.Fatalf("unexpected catalog: %+v", got)
	}
	if got[0].HasSpectra || !got[0].HasCompounds || !got[1].HasSpectra || got[1].HasCompounds {
		t.Fatalf("unexpected catalog flags: %+v", got)
	}
	empty, err := NewManager(Config{DataDir: filepath.Join(t.TempDir(), "data2")})
	if err != nil {
		t.Fatal(err)
	}
	if len(empty.LibraryCatalog()) != 0 {
		t.Fatal("empty library dir should yield an empty catalog")
	}
}

func TestListLibraryCandidatesAndReviews(t *testing.T) {
	manager, runID, _ := seedLibraryCurationRun(t)

	page, err := manager.ListLibraryCandidates(runID, "neg", "spectrum", "", "", "", 0, 50)
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 3 || len(page.Rows) != 3 || page.JobID != "job-lib" {
		t.Fatalf("unexpected spectrum page: %+v", page)
	}
	if page.Rows[0]["candidate_key"] != "spectrum:45:mona:spec1" || page.Rows[0]["decision"] != "pending" {
		t.Fatalf("unexpected candidate row: %+v", page.Rows[0])
	}
	if page.DecisionCounts["pending"] != 3 || page.StatusCounts["ms2_supported"] != 1 {
		t.Fatalf("unexpected counts: %+v %+v", page.DecisionCounts, page.StatusCounts)
	}

	// Filters + pagination.
	if got, _ := manager.ListLibraryCandidates(runID, "neg", "spectrum", "ms2_supported", "", "", 0, 50); got.Total != 1 || got.Rows[0]["library_spectrum_id"] != "mona:spec2" {
		t.Fatalf("status filter failed: %+v", got)
	}
	if got, _ := manager.ListLibraryCandidates(runID, "neg", "spectrum", "", "", "deoxy", 0, 50); got.Total != 1 || got.Rows[0]["feature_index"] != "82" {
		t.Fatalf("query filter failed: %+v", got)
	}
	if got, _ := manager.ListLibraryCandidates(runID, "neg", "spectrum", "", "", "", 1, 1); got.Total != 3 || len(got.Rows) != 1 || got.Rows[0]["feature_index"] != "82" {
		t.Fatalf("pagination failed: %+v", got)
	}
	compounds, err := manager.ListLibraryCandidates(runID, "neg", "compound", "", "", "", 0, 50)
	if err != nil || compounds.Total != 2 || compounds.Rows[0]["candidate_key"] != "compound:1:hmdb:HMDB001:[M+FA-H]-" {
		t.Fatalf("compound listing failed: %v %+v", err, compounds)
	}

	// Save + update a review; decisions must upsert, not duplicate.
	spectrumReview, err := manager.SaveLibraryReview(runID, LibraryReviewInput{
		Polarity: "neg", CandidateType: "spectrum", FeatureIndex: 82, LibrarySpectrumID: "mona:spec2",
		CompoundName: "Deoxyglucose", Decision: "accepted", Note: "mirror supports", Reviewer: "shawn",
	})
	if err != nil {
		t.Fatal(err)
	}
	if spectrumReview.CandidateKey != "spectrum:82:mona:spec2" || spectrumReview.Decision != "accepted" {
		t.Fatalf("unexpected review: %+v", spectrumReview)
	}
	updated, err := manager.SaveLibraryReview(runID, LibraryReviewInput{
		Polarity: "neg", CandidateType: "spectrum", FeatureIndex: 82, LibrarySpectrumID: "mona:spec2",
		Decision: "deferred", Note: "needs standard",
	})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Reviewer != "local" || updated.Decision != "deferred" {
		t.Fatalf("unexpected updated review: %+v", updated)
	}
	reviews, err := manager.ListLibraryReviews(runID, "neg")
	if err != nil || len(reviews) != 1 || reviews[0].Note != "needs standard" {
		t.Fatalf("unexpected reviews: %v %+v", err, reviews)
	}
	// A rejected compound review, plus a second accepted spectrum review.
	if _, err := manager.SaveLibraryReview(runID, LibraryReviewInput{
		Polarity: "neg", CandidateType: "spectrum", FeatureIndex: 45, LibrarySpectrumID: "mona:spec1",
		Decision: "rejected",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := manager.SaveLibraryReview(runID, LibraryReviewInput{
		Polarity: "neg", CandidateType: "compound", FeatureIndex: 1, CompoundID: "hmdb:HMDB001", Adduct: "[M+FA-H]-",
		CompoundName: "5-Hydroxy-L-tryptophan", Decision: "accepted", Reviewer: "shawn",
	}); err != nil {
		t.Fatal(err)
	}
	page, _ = manager.ListLibraryCandidates(runID, "neg", "spectrum", "", "", "", 0, 50)
	if page.DecisionCounts["accepted"] != 0 || page.DecisionCounts["deferred"] != 1 || page.DecisionCounts["rejected"] != 1 || page.DecisionCounts["pending"] != 1 {
		t.Fatalf("decision counts wrong: %+v", page.DecisionCounts)
	}
	if got, _ := manager.ListLibraryCandidates(runID, "neg", "spectrum", "", "rejected", "", 0, 50); got.Total != 1 || got.Rows[0]["decision_note"] != "" {
		t.Fatalf("decision filter failed: %+v", got)
	}
}

func TestSaveLibraryReviewValidation(t *testing.T) {
	manager, runID, _ := seedLibraryCurationRun(t)
	cases := []LibraryReviewInput{
		{Polarity: "neg", CandidateType: "spectrum", FeatureIndex: 1, Decision: "accepted"},
		{Polarity: "both", CandidateType: "spectrum", FeatureIndex: 1, LibrarySpectrumID: "s", Decision: "accepted"},
		{Polarity: "neg", CandidateType: "spectrum", FeatureIndex: -1, LibrarySpectrumID: "s", Decision: "accepted"},
		{Polarity: "neg", CandidateType: "spectrum", FeatureIndex: 1, LibrarySpectrumID: "s", Decision: "maybe"},
		{Polarity: "neg", CandidateType: "compound", FeatureIndex: 1, CompoundID: "c", Decision: "accepted"},
		{Polarity: "neg", CandidateType: "other", FeatureIndex: 1, LibrarySpectrumID: "s", Decision: "accepted"},
		{Polarity: "neg", CandidateType: "spectrum", FeatureIndex: 1, LibrarySpectrumID: "s", Decision: "accepted", Note: strings.Repeat("x", 2001)},
	}
	for i, in := range cases {
		if _, err := manager.SaveLibraryReview(runID, in); err == nil {
			t.Errorf("case %d: expected validation error", i)
		}
	}
	if _, err := manager.SaveLibraryReview("missing-run", LibraryReviewInput{Polarity: "neg", CandidateType: "spectrum", FeatureIndex: 1, LibrarySpectrumID: "s", Decision: "accepted"}); err == nil {
		t.Error("expected not found for unknown run")
	}
	if _, err := manager.ListLibraryCandidates("missing-run", "neg", "spectrum", "", "", "", 0, 50); err == nil {
		t.Error("expected not found for unknown run")
	}
}

func TestBulkSaveLibraryReviews(t *testing.T) {
	manager, runID, _ := seedLibraryCurationRun(t)
	result, err := manager.BulkSaveLibraryReviews(runID, LibraryBulkReviewInput{
		Polarity: "neg", CandidateType: "spectrum", Decision: "rejected",
		Note: "bulk rejected", Reviewer: "bulk-qa",
		Items: []LibraryBulkReviewItem{
			{FeatureIndex: 45, LibrarySpectrumID: "mona:spec1", CompoundName: "Acetylenedicarboxylic acid"},
			{FeatureIndex: 82, LibrarySpectrumID: "mona:spec2", CompoundName: "Deoxyglucose"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if result["updated"] != 2 || result["polarity"] != "neg" || result["candidate_type"] != "spectrum" || result["decision"] != "rejected" {
		t.Fatalf("unexpected bulk result: %+v", result)
	}
	reviews := manager.store.ListLibraryReviews(runID, "neg")
	if len(reviews) != 2 {
		t.Fatalf("expected 2 stored reviews, got %d", len(reviews))
	}
	for _, review := range reviews {
		if review.Decision != "rejected" || review.Note != "bulk rejected" || review.Reviewer != "bulk-qa" {
			t.Fatalf("unexpected bulk review: %+v", review)
		}
	}
	// Upsert the same keys with a new decision, then add a compound row.
	result, err = manager.BulkSaveLibraryReviews(runID, LibraryBulkReviewInput{
		Polarity: "neg", CandidateType: "spectrum", Decision: "accepted", Reviewer: "bulk-qa",
		Items: []LibraryBulkReviewItem{
			{FeatureIndex: 45, LibrarySpectrumID: "mona:spec1"},
			{FeatureIndex: 82, LibrarySpectrumID: "mona:spec2"},
		},
	})
	if err != nil || result["updated"] != 2 {
		t.Fatalf("bulk upsert failed: %v %+v", err, result)
	}
	for _, review := range manager.store.ListLibraryReviews(runID, "neg") {
		if review.Decision != "accepted" {
			t.Fatalf("expected accepted after upsert: %+v", review)
		}
	}
	compoundResult, err := manager.BulkSaveLibraryReviews(runID, LibraryBulkReviewInput{
		Polarity: "neg", CandidateType: "compound", Decision: "deferred", Note: "check adduct", Reviewer: "bulk-qa",
		Items: []LibraryBulkReviewItem{
			{FeatureIndex: 1, CompoundID: "hmdb:HMDB001", Adduct: "[M+FA-H]-", CompoundName: "5-Hydroxy-L-tryptophan"},
		},
	})
	if err != nil || compoundResult["updated"] != 1 {
		t.Fatalf("compound bulk failed: %v %+v", err, compoundResult)
	}
	if reviews := manager.store.ListLibraryReviews(runID, "neg"); len(reviews) != 3 {
		t.Fatalf("expected 3 reviews after compound bulk, got %d", len(reviews))
	}
	// Validation errors must not persist any row.
	if _, err := manager.BulkSaveLibraryReviews(runID, LibraryBulkReviewInput{
		Polarity: "neg", CandidateType: "spectrum", Decision: "accepted",
	}); err == nil {
		t.Fatal("expected empty items error")
	}
	if _, err := manager.BulkSaveLibraryReviews(runID, LibraryBulkReviewInput{
		Polarity: "neg", CandidateType: "spectrum", Decision: "maybe",
		Items: []LibraryBulkReviewItem{{FeatureIndex: 90, LibrarySpectrumID: "mona:spec3"}},
	}); err == nil {
		t.Fatal("expected invalid decision error")
	}
	if _, err := manager.BulkSaveLibraryReviews(runID, LibraryBulkReviewInput{
		Polarity: "neg", CandidateType: "spectrum", Decision: "accepted",
		Items: []LibraryBulkReviewItem{
			{FeatureIndex: 90, LibrarySpectrumID: "mona:spec3"},
			{FeatureIndex: 90, LibrarySpectrumID: "mona:spec3"},
		},
	}); err == nil {
		t.Fatal("expected duplicate candidate error")
	}
	if _, err := manager.BulkSaveLibraryReviews(runID, LibraryBulkReviewInput{
		Polarity: "neg", CandidateType: "spectrum", Decision: "accepted",
		Items: []LibraryBulkReviewItem{{FeatureIndex: 90}, {FeatureIndex: 45, LibrarySpectrumID: "mona:spec1"}},
	}); err == nil {
		t.Fatal("expected missing spectrum id error")
	}
	if reviews := manager.store.ListLibraryReviews(runID, "neg"); len(reviews) != 3 {
		t.Fatalf("invalid bulk calls must not persist rows, got %d", len(reviews))
	}
	if _, err := manager.BulkSaveLibraryReviews("run-missing", LibraryBulkReviewInput{
		Polarity: "neg", Decision: "accepted", Items: []LibraryBulkReviewItem{{FeatureIndex: 1, LibrarySpectrumID: "x"}},
	}); err == nil {
		t.Fatal("expected not found run error")
	}
}

func TestExportRunLibrary(t *testing.T) {
	manager, runID, _ := seedLibraryCurationRun(t)
	if _, err := manager.ExportRunLibrary(runID, "neg"); err == nil {
		t.Fatal("export without accepted reviews should fail")
	}
	// Accept one real spectrum row, one compound row and one arbitrary candidate
	// not present in the CSV (must be exported with candidate_row_missing).
	if _, err := manager.SaveLibraryReview(runID, LibraryReviewInput{
		Polarity: "neg", CandidateType: "spectrum", FeatureIndex: 82, LibrarySpectrumID: "mona:spec2",
		Decision: "accepted", Note: "manual accept", Reviewer: "shawn",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := manager.SaveLibraryReview(runID, LibraryReviewInput{
		Polarity: "neg", CandidateType: "compound", FeatureIndex: 1, CompoundID: "hmdb:HMDB001", Adduct: "[M+FA-H]-",
		CompoundName: "5-Hydroxy-L-tryptophan", Decision: "accepted",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := manager.SaveLibraryReview(runID, LibraryReviewInput{
		Polarity: "neg", CandidateType: "spectrum", FeatureIndex: 45, LibrarySpectrumID: "mona:spec1",
		Decision: "rejected",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := manager.SaveLibraryReview(runID, LibraryReviewInput{
		Polarity: "neg", CandidateType: "spectrum", FeatureIndex: 999, LibrarySpectrumID: "ghost",
		Decision: "accepted",
	}); err != nil {
		t.Fatal(err)
	}

	sum, err := manager.ExportRunLibrary(runID, "")
	if err != nil {
		t.Fatal(err)
	}
	if sum.Polarity != "neg" || sum.Accepted != 3 || sum.RowsWritten != 3 || sum.Counts["rejected"] != 1 || sum.SourceJobID != "job-lib" {
		t.Fatalf("unexpected export summary: %+v", sum)
	}
	if sum.DownloadPath != "/api/runs/run-lib/library-export/"+sum.ExportID+"/download" {
		t.Fatalf("unexpected download path: %s", sum.DownloadPath)
	}
	data, err := os.ReadFile(sum.EntriesPath)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	lines := strings.Split(strings.TrimSpace(text), "\n")
	if len(lines) != 4 {
		t.Fatalf("expected header + 3 rows, got %d lines:\n%s", len(lines), text)
	}
	header := strings.Split(lines[0], "\t")
	col := func(name string) int {
		for i, h := range header {
			if h == name {
				return i
			}
		}
		t.Fatalf("column %q missing from export header: %v", name, header)
		return -1
	}
	idxFeature, idxName, idxCosine, idxStatus, idxFlags, idxAdduct := col("feature_index"), col("compound_name"), col("cosine"), col("status"), col("flags"), col("adduct")
	idxLicense, idxType, idxDecision, idxNote := col("license"), col("candidate_type"), col("decision"), col("note")
	rows := map[string][]string{}
	for _, line := range lines[1:] {
		parts := strings.Split(line, "\t")
		rows[parts[idxType]+":"+parts[idxFeature]] = parts
	}
	sp := rows["spectrum:82"]
	if sp == nil || sp[idxName] != "Deoxyglucose" || sp[idxCosine] != "0.58" || sp[idxStatus] != "ms2_supported" || sp[idxAdduct] != "[M-H]-" || sp[idxLicense] != "MoNA licence" || sp[idxDecision] != "accepted" || sp[idxNote] != "manual accept" || sp[idxFlags] != "flag2" {
		t.Fatalf("unexpected spectrum export row: %v", sp)
	}
	cp := rows["compound:1"]
	if cp == nil || cp[idxName] != "5-Hydroxy-L-tryptophan" || cp[idxAdduct] != "[M+FA-H]-" || cp[idxStatus] != "ms1_exact_mass" || cp[idxFlags] != "s1" || cp[idxLicense] != "KEGG licence" {
		t.Fatalf("unexpected compound export row: %v", cp)
	}
	ghost := rows["spectrum:999"]
	if ghost == nil || ghost[idxFlags] != "candidate_row_missing" || ghost[idxName] != "" {
		t.Fatalf("unexpected missing-row export: %v", ghost)
	}

	manifest, err := os.ReadFile(sum.ManifestPath)
	if err != nil {
		t.Fatal(err)
	}
	manifestText := string(manifest)
	for _, want := range []string{`"schema_version": "1.0"`, `"run_id": "run-lib"`, `"rows_written": 3`, `"total_reviews": 4`, `"sha256"`, `not identity confirmations`} {
		if !strings.Contains(manifestText, want) {
			t.Errorf("manifest missing %q:\n%s", want, manifestText)
		}
	}
	path, err := manager.LibraryExportFilePath(runID, sum.ExportID)
	if err != nil || path != sum.EntriesPath {
		t.Fatalf("export file lookup failed: %v %q", err, path)
	}
	if _, err := manager.LibraryExportFilePath(runID, "../x"); err == nil {
		t.Error("expected invalid export id rejection")
	}
	if _, err := manager.LibraryExportFilePath(runID, "20260101-000000-ffffff"); err == nil {
		t.Error("expected missing export rejection")
	}
}
