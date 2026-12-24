package jobs

import (
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestHypergeomUpperTailAndBH(t *testing.T) {
	if got := hypergeomUpperTail(10, 4, 3, 2); math.Abs(got-1.0/3.0) > 1e-12 {
		t.Fatalf("hypergeom(10,4,3,2) = %v, want 1/3", got)
	}
	if got := hypergeomUpperTail(10, 4, 3, 0); got != 1 {
		t.Fatalf("hypergeom k=0 = %v, want 1", got)
	}
	if got := hypergeomUpperTail(10, 4, 3, 4); got != 0 {
		t.Fatalf("hypergeom k>min = %v, want 0", got)
	}
	if got := hypergeomUpperTail(10, 3, 3, 3); math.Abs(got-1.0/120.0) > 1e-12 {
		t.Fatalf("hypergeom all-success = %v, want 1/120", got)
	}
	q := benjaminiHochberg([]float64{0.01, 0.03, 0.02})
	want := []float64{0.03, 0.03, 0.03}
	for i := range want {
		if math.Abs(q[i]-want[i]) > 1e-12 {
			t.Fatalf("BH q = %v, want %v", q, want)
		}
	}
	q2 := benjaminiHochberg([]float64{0.001, 0.008, 0.039, 0.041, 0.042})
	want2 := []float64{0.005, 0.02, 0.042, 0.042, 0.042}
	for i := range want2 {
		if math.Abs(q2[i]-want2[i]) > 1e-12 {
			t.Fatalf("BH q2 = %v, want %v", q2, want2)
		}
	}
}

func TestPathwayEnrichmentFromAcceptedReviews(t *testing.T) {
	root := t.TempDir()
	libDir := filepath.Join(root, "libraries")
	mona := filepath.Join(libDir, "mona")
	if err := os.MkdirAll(mona, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(mona, "library-spectra.tsv"), []byte("schema_version\tspectrum_id\n1.0\tspec:1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	compoundsTSV := "schema_version\tcompound_id\tcompound_name\tkegg_id\n" +
		"1.0\tcpd:1\tCompound Two\tC00002\n"
	if err := os.WriteFile(filepath.Join(mona, "library-compounds.tsv"), []byte(compoundsTSV), 0o644); err != nil {
		t.Fatal(err)
	}
	mapPath := filepath.Join(root, "pathway-map.tsv")
	mapTSV := "pathway_id\tpathway_name\tcompound_id\tcompound_name\n" +
		"gmx00001\tPathway One\tC00001\tCompound A\n" +
		"gmx00001\tPathway One\tC00002\tCompound B\n" +
		"gmx00001\tPathway One\tC00003\tCompound C\n" +
		"gmx00002\tPathway Two\tC00004\tCompound D\n" +
		"gmx00002\tPathway Two\tC00005\tCompound E\n" +
		"gmx00002\tPathway Two\tC00006\tCompound F\n" +
		"gmx00002\tPathway Two\tC00007\tCompound G\n" +
		"gmx00003\tPathway Three\tC00008\tCompound H\n" +
		"gmx00003\tPathway Three\tC00009\tCompound I\n" +
		"gmx00003\tPathway Three\tC00010\tCompound J\n"
	if err := os.WriteFile(mapPath, []byte(mapTSV), 0o644); err != nil {
		t.Fatal(err)
	}
	runDir := filepath.Join(root, "runs", "run-path")
	outDir := filepath.Join(runDir, "library", "neg")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatal(err)
	}
	spectraCSV := "feature_index,query_mz,query_rt_seconds,query_sample,library_spectrum_id,library_source,library_compound_id,compound_name,formula,inchikey,library_adduct,library_precursor_mz,precursor_error_ppm,cosine,matched_fraction,matched_peaks,decoy_cosine,score_margin,status,flags,library_license\n" +
		"1,100.0,10.0,QC_1,spec:1,tidymass,cpd:1,Compound B,C2H4,K1,[M-H]-,100.0,0.0,0.8,0.5,5,0.0,0.8,ms2_supported,,MoNA\n"
	if err := os.WriteFile(filepath.Join(outDir, "library-candidates.csv"), []byte(spectraCSV), 0o644); err != nil {
		t.Fatal(err)
	}
	compoundCSV := "feature_index,query_mz,query_rt_seconds,query_sample,compound_id,compound_name,formula,exact_mass,kegg_id,adduct,theoretical_mz,mz_error_ppm,status,flags,source,license\n" +
		"2,200.0,20.0,QC_1,C3,Compound C,C2H4,99.0,C00003,[M-H]-,200.0,1.0,ms1_exact_mass,,tidymass,KEGG\n" +
		"3,300.0,30.0,QC_1,C1,Compound A,C2H4,99.0,C00001,[M-H]-,300.0,1.0,ms1_exact_mass,,tidymass,KEGG\n" +
		"4,400.0,40.0,QC_1,CX,Unknown compound,C2H4,99.0,C09999,[M-H]-,400.0,1.0,ms1_exact_mass,,tidymass,KEGG\n"
	if err := os.WriteFile(filepath.Join(outDir, "library-compounds-candidates.csv"), []byte(compoundCSV), 0o644); err != nil {
		t.Fatal(err)
	}
	manager, err := NewManager(Config{DataDir: filepath.Join(root, "data"), LibraryDir: libDir, PathwayMapPath: mapPath})
	if err != nil {
		t.Fatal(err)
	}
	run := &Run{ID: "run-path", ProjectID: "proj-path", Status: StatusSucceeded, CreatedAt: now(), Config: PipelineConfig{Polarity: "neg"}, RunDir: runDir}
	if err := manager.store.SaveRun(run); err != nil {
		t.Fatal(err)
	}
	job := &Job{ID: "job-lib", Kind: "library_match", Status: StatusSucceeded, CreatedAt: now(), ProjectID: "proj-path", RunID: "run-path", Request: map[string]any{
		"polarity": "neg", "out_dir": outDir, "spectra": filepath.Join(mona, "library-spectra.tsv"),
	}}
	if err := manager.store.Save(job); err != nil {
		t.Fatal(err)
	}
	reviews := []LibraryReviewInput{
		{Polarity: "neg", CandidateType: "spectrum", FeatureIndex: 1, LibrarySpectrumID: "spec:1", Decision: "accepted"},
		{Polarity: "neg", CandidateType: "compound", FeatureIndex: 2, CompoundID: "C3", Adduct: "[M-H]-", Decision: "accepted"},
		{Polarity: "neg", CandidateType: "compound", FeatureIndex: 3, CompoundID: "C1", Adduct: "[M-H]-", Decision: "accepted"},
		{Polarity: "neg", CandidateType: "compound", FeatureIndex: 4, CompoundID: "CX", Adduct: "[M-H]-", Decision: "accepted"},
		{Polarity: "neg", CandidateType: "compound", FeatureIndex: 2, CompoundID: "C3", Adduct: "[M-H]-", Decision: "rejected"},
	}
	for _, input := range reviews {
		// rejecting the same key overwrites the earlier acceptance; re-accept feature 2 last
		if _, err := manager.SaveLibraryReview("run-path", input); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := manager.SaveLibraryReview("run-path", LibraryReviewInput{Polarity: "neg", CandidateType: "compound", FeatureIndex: 2, CompoundID: "C3", Adduct: "[M-H]-", Decision: "accepted"}); err != nil {
		t.Fatal(err)
	}
	got, err := manager.GetRunPathway("run-path", "neg")
	if err != nil {
		t.Fatal(err)
	}
	if got["available"] != true {
		t.Fatalf("available = %v, reason = %v", got["available"], got["reason"])
	}
	summary := got["summary"].(map[string]any)
	if summary["accepted_entries"] != 4 || summary["mapped_entries"] != 3 || summary["unique_kegg_ids"] != 3 {
		t.Fatalf("unexpected summary: %v", summary)
	}
	if summary["background_compounds"] != 10 || summary["pathway_catalog_count"] != 3 || summary["pathways_tested"] != 3 {
		t.Fatalf("unexpected map summary: %v", summary)
	}
	if summary["significant_fdr_0_05"] != 1 {
		t.Fatalf("expected 1 significant pathway, got %v", summary)
	}
	enrichment := got["enrichment"].([]map[string]any)
	if len(enrichment) != 3 {
		t.Fatalf("enrichment length = %d", len(enrichment))
	}
	top := enrichment[0]
	if top["pathway_id"] != "gmx00001" || top["hits"] != 3 || top["pathway_size"] != 3 {
		t.Fatalf("unexpected top pathway: %v", top)
	}
	if math.Abs(top["p_value"].(float64)-1.0/120.0) > 1e-12 {
		t.Fatalf("top p_value = %v", top["p_value"])
	}
	if math.Abs(top["fdr"].(float64)-0.025) > 1e-12 {
		t.Fatalf("top fdr = %v", top["fdr"])
	}
	foreground := got["foreground"].([]map[string]any)
	if len(foreground) != 3 || foreground[0]["kegg_id"] != "C00001" {
		t.Fatalf("unexpected foreground: %v", foreground)
	}
	if got["top_pathway"].(map[string]any)["pathway_id"] != "gmx00001" {
		t.Fatalf("unexpected top_pathway: %v", got["top_pathway"])
	}
	if _, err := manager.GetRunPathway("missing", "neg"); err == nil {
		t.Fatal("expected not found error for unknown run")
	}
}

func TestPathwayUnavailableStates(t *testing.T) {
	manager, err := NewManager(Config{DataDir: filepath.Join(t.TempDir(), "data")})
	if err != nil {
		t.Fatal(err)
	}
	run := &Run{ID: "run-p", ProjectID: "proj", Status: StatusSucceeded, CreatedAt: now(), Config: PipelineConfig{Polarity: "neg"}, RunDir: filepath.Join(t.TempDir(), "run")}
	if err := manager.store.SaveRun(run); err != nil {
		t.Fatal(err)
	}
	got, err := manager.GetRunPathway("run-p", "neg")
	if err != nil {
		t.Fatal(err)
	}
	if got["available"] != false || got["reason"] == nil {
		t.Fatalf("expected unavailable without library job: %v", got)
	}
	job := &Job{ID: "job-l", Kind: "library_match", Status: StatusSucceeded, CreatedAt: now(), ProjectID: "proj", RunID: "run-p", Request: map[string]any{"polarity": "neg"}}
	if err := manager.store.Save(job); err != nil {
		t.Fatal(err)
	}
	got, err = manager.GetRunPathway("run-p", "neg")
	if err != nil {
		t.Fatal(err)
	}
	if got["available"] != false || got["reason"] == nil {
		t.Fatalf("expected unavailable without pathway map: %v", got)
	}
}
