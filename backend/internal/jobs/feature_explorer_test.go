package jobs

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeExplorerFixture(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func seedFeatureExplorerRun(t *testing.T) (*Manager, string) {
	t.Helper()
	root := t.TempDir()
	manager, err := NewManager(Config{DataDir: filepath.Join(root, "data")})
	if err != nil {
		t.Fatal(err)
	}
	runDir := filepath.Join(root, "run-feature-explorer")
	manifestPath := filepath.Join(runDir, "dataset-manifest.json")
	writeExplorerFixture(t, manifestPath, `{"project_id":"p1","run_id":"run-fx","samples":[
		{"sample_id":"C12_01","polarity":"neg","role":"mock","group":"C12","normalized_id":"C12_01","mzml_path":"/work/mzml/neg/C12_01.mzML"},
		{"sample_id":"C13_01","polarity":"neg","role":"label","group":"C13","normalized_id":"C13_01","mzml_path":"/work/mzml/neg/C13_01.mzML"},
		{"sample_id":"QC_01","polarity":"neg","role":"qc","group":"QC","normalized_id":"QC_01","mzml_path":"/work/mzml/neg/QC_01.mzML"}
	]}`)
	consensus := "#CONSENSUS\trt_cf\tmz_cf\tintensity_cf\tcharge_cf\twidth_cf\tquality_cf\trt_0\tmz_0\tintensity_0\tcharge_0\twidth_0\trt_1\tmz_1\tintensity_1\tcharge_1\twidth_1\trt_2\tmz_2\tintensity_2\tcharge_2\twidth_2\n" +
		"MAP\t0\t/work/mzml/neg/C12_01.mzML\t\t10\n" +
		"MAP\t1\t/work/mzml/neg/C13_01.mzML\t\t10\n" +
		"MAP\t2\t/work/mzml/neg/QC_01.mzML\t\t10\n" +
		"CONSENSUS\t10.0\t100.0\t1000.0\t1\t0.05\t0.001\t10.0\t100.0\t1000.0\t1\t0.05\t10.1\t101.0067\t0\t1\t0.05\t10.1\t100.0005\t500.0\t1\t0.05\n" +
		"CONSENSUS\t10.1\t101.0067\t800.0\t1\t0.05\t0.002\t10.1\t101.0067\t0\t1\t0.05\t10.1\t101.0067\t800.0\t1\t0.05\t10.1\t101.0069\t400.0\t1\t0.05\n" +
		"CONSENSUS\t20.0\t200.0\t700.0\t1\t0.05\t0.003\t20.0\t200.0\t700.0\t1\t0.05\t20.0\t200.0\t0\t1\t0.05\t20.0\t200.0004\t300.0\t1\t0.05\n" +
		"CONSENSUS\t30.0\t300.0\t100.0\t1\t0.05\t0.004\t30.0\t300.0\t100.0\t1\t0.05\t30.0\t300.0\t0\t1\t0.05\t30.0\t300.0\t0\t1\t0.05\n"
	writeExplorerFixture(t, filepath.Join(runDir, "consensus", "neg.tsv"), consensus)

	assignmentHeader := "sample_id,ms2_id,ms2_scan_index,ms2_rt_seconds,precursor_mz,precursor_charge,precursor_source,isolation_lower,isolation_upper,isolation_target,feature_id,feature_mz,feature_rt_seconds,feature_intensity,feature_charge,mz_error_ppm,rt_error_seconds,assignment_score,candidate_rank,candidate_count,best_owner,assignment_quality,charge_match,mz_tol_ppm,rt_tol_seconds,engine_version\n"
	writeExplorerFixture(t, filepath.Join(runDir, "associate", "assignments", "neg", "C12_01.assignments.csv"), assignmentHeader+
		"C12_01,C12_01|scan=21,21,10.0,100.0,1,selected_ion,99,101,100,41,100.0,10.0,1000,1,0.1,0.05,0.01,1,1,true,unique,true,10.0,30.0,0.1.0\n"+
		"C12_01,C12_01|scan=7,7,20.1,200.0,1,selected_ion,199,201,200,42,200.0,20.0,700,1,0.2,0.1,0.01,1,1,true,unique,true,10.0,30.0,0.1.0\n"+
		"C12_01,C12_01|scan=8,8,20.2,200.0,1,selected_ion,199,201,200,42,200.0,20.0,700,1,0.4,0.2,0.02,1,1,true,unique,true,10.0,30.0,0.1.0\n"+
		"C12_01,C12_01|scan=9,9,20.3,200.0,1,selected_ion,199,201,200,42,200.0,20.0,700,1,0.0,0.0,0.0,1,1,false,shared_non_owner,true,10.0,30.0,0.1.0\n")

	writeExplorerFixture(t, filepath.Join(runDir, "isotope", "neg", "light-heavy-pairs.csv"),
		"light_feature_index,heavy_feature_index,light_mz,heavy_mz,light_rt_seconds,heavy_rt_seconds,charge_used,n_13c,mass_error_ppm,rt_error_seconds,score,status,evidence_class,flags\n"+
			"0,1,100.0,101.0067,10.0,10.1,1,1,0.6,0.1,0.9,candidate,clean,\n"+
			"3,1,300.0,301.0067,30.0,30.1,1,1,1.2,0.2,0.4,ambiguous,candidate,incomplete_labeling\n")
	writeExplorerFixture(t, filepath.Join(runDir, "mirror", "neg", "light-heavy-pairs-with-ms2.csv"),
		"light_feature_index,heavy_feature_index,ms2_status,ms2_best_cosine,ms2_best_unshifted_cosine,ms2_best_matched_fraction,ms2_best_shift_charge,ms2_best_shift_mode,ms2_best_labeled_fragments,ms2_support_sample_pairs,ms2_sample_pairs,ms2_light_sample,ms2_heavy_sample,ms2_light_scan,ms2_heavy_scan\n"+
			"0,1,supported,0.91,0.42,0.75,1,precursor,2,1,1,C12_01,C13_01,7,8\n"+
			"3,1,no_ms2,0,0,0,0,,0,0,0,,,,\n")
	writeExplorerFixture(t, filepath.Join(runDir, "isotope", "neg", "isotopes.csv"),
		"feature_index,mz,rt_seconds,charge,chain_id,chain_start_index,isotope_index,parent_index,shift_n,charge_used,mass_error_ppm,rt_error_seconds,intensity_ratio,score,cooccurrence_samples,relationship_evidence,is_chain_start\n"+
			"0,100.0,10.0,1,7,0,1,0,1,1,0.6,0.1,0.8,0.9,1,chain_start,true\n")
	writeExplorerFixture(t, filepath.Join(runDir, "isotope", "neg", "monoisotopic-features.csv"),
		"feature_index,monoisotopic_status,relationship_evidence,chain_id,chain_length,isotope_children,c12_fraction,c13_fraction\n"+
			"0,monoisotopic,chain_start,7,2,1,1.0,0.2\n")

	networkHeader := "feature_index,mz,rt_seconds,charge,c12_fraction,c13_fraction,median_intensity,isotope_chain_start,isotope_relationship_evidence,isotope_parent_index,component_id,component_size,representative,representative_reason,recurrent_cluster_id,recurrent_member_count,recurrent_rt_span\n"
	writeExplorerFixture(t, filepath.Join(runDir, "network", "neg", "network-nodes.csv"), networkHeader+
		"0,100.0,10.0,1,1.0,0.2,900,true,chain_start,,C0001,2,true,largest_intensity,,,\n"+
		"1,101.0067,10.1,1,0.0,1.0,800,false,member,0,C0001,2,false,member,,,\n"+
		"2,200.0,20.0,1,1.0,0.0,700,true,chain_start,,C0002,1,true,singleton,R0001,2,15.5\n"+
		"3,300.0,30.0,1,0.5,0.5,100,true,chain_start,,,,,,,,,\n")
	writeExplorerFixture(t, filepath.Join(runDir, "network", "neg", "network-edges.csv"),
		"from,to,kind,annotation,charge,mz_error_ppm,mass_error_da,rt_diff_seconds,correlation,shared_samples,cooccurrence_fraction,intensity_ratio,status,core_edge,component_id\n"+
			"0,1,adduct,[M+H]+,1,0.5,0.001,0.1,0.95,3,1.0,0.8,strong,true,C0001\n"+
			"2,0,isf,neutral loss,1,0.2,0.0005,10.0,0.4,2,0.5,0.1,candidate,false,\n")
	writeExplorerFixture(t, filepath.Join(runDir, "network", "neg", "network-components.csv"),
		"component_id,member_count,member_indices,representative_index,representative_mz,representative_rt_seconds,representative_reason,rt_min,rt_max,mz_min,mz_max,edge_types\n"+
			"C0001,2,0;1,0,100.0,10.0,largest_intensity,10.0,10.1,100.0,101.0067,adduct\n")

	libDir := filepath.Join(runDir, "library", "neg")
	writeExplorerFixture(t, filepath.Join(libDir, "library-candidates.csv"),
		"feature_index,query_mz,query_rt_seconds,query_sample,observed_scans,observed_peaks,library_spectrum_id,library_source,library_compound_id,compound_name,formula,inchikey,library_adduct,cosine,matched_fraction,matched_peaks,decoy_cosine,score_margin,status,flags,tdc_outcome,fdr_qvalue,rt_status\n"+
			"0,100.0,10.0,C12_01,1,12,mona:spec1,MoNA,hmdb:1,Daidzin,C21H20O9,KEY1,[M-H]-,0.77,0.67,8,0.12,0.65,ms2_supported,flag1,target,0.02,no_rt_model\n"+
			"0,100.0,10.0,C12_01,1,12,mona:spec2,MoNA,hmdb:2,Weak isomer,C21H20O9,KEY2,[M-H]-,0.22,0.20,2,0.0,0.22,ms2_weak,flag2,decoy,0.4,no_rt_model\n")
	writeExplorerFixture(t, filepath.Join(libDir, "library-compounds-candidates.csv"),
		"feature_index,query_mz,query_rt_seconds,query_sample,compound_id,compound_name,formula,exact_mass,mass_type,inchikey,adduct,theoretical_mz,mz_error_ppm,status,flags,source,license,rt_status\n"+
			"2,200.0,20.0,C12_01,hmdb:9,Test compound,C10H12N2O,176.095,monoisotopic,KEY9,[M+FA-H]-,200.0,2.5,ms1_exact_mass,s1,KEGG,KEGG licence,rt_consistent\n")
	run := &Run{ID: "run-fx", ProjectID: "p1", Status: StatusSucceeded, CreatedAt: now(), Config: PipelineConfig{Polarity: "neg"}, ManifestPath: manifestPath, RunDir: runDir}
	if err := manager.store.SaveRun(run); err != nil {
		t.Fatal(err)
	}
	job := &Job{ID: "job-lib", Kind: "library_match", Status: StatusSucceeded, CreatedAt: now(), ProjectID: "p1", RunID: "run-fx", Request: map[string]any{"polarity": "neg", "out_dir": libDir}}
	if err := manager.store.Save(job); err != nil {
		t.Fatal(err)
	}
	if _, err := manager.SaveLibraryReview("run-fx", LibraryReviewInput{
		Polarity: "neg", CandidateType: "spectrum", FeatureIndex: 0,
		LibrarySpectrumID: "mona:spec1", CompoundName: "Daidzin", Decision: "accepted", Reviewer: "qa", Note: "checked mirror",
	}); err != nil {
		t.Fatal(err)
	}
	return manager, "run-fx"
}

func TestFeatureExplorerListFiltersSearchAndPagination(t *testing.T) {
	manager, runID := seedFeatureExplorerRun(t)
	response, err := manager.RunFeatureExplorer(runID, FeatureExplorerFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if response["available"] != true {
		t.Fatalf("feature explorer should be available: %v", response)
	}
	summary := response["summary"].(FeatureExplorerSummary)
	if summary.TotalFeatures != 4 || summary.WithSpectrumCandidates != 1 || summary.WithCompoundCandidates != 1 ||
		summary.WithPair != 3 || summary.CleanPair != 2 || summary.WithMirrorSupported != 2 ||
		summary.WithNetworkEdge != 3 || summary.InComponent != 3 || summary.WithCuration != 1 || summary.CuratedAccepted != 1 {
		t.Fatalf("unexpected summary: %+v", summary)
	}
	table := response["table"].(map[string]any)
	if table["total"].(int) != 4 {
		t.Fatalf("unexpected table total: %v", table)
	}
	rows := table["rows"].([]featureExplorerRow)
	if len(rows) != 4 {
		t.Fatalf("unexpected table rows: %d", len(rows))
	}
	if rows[0].FeatureIndex != 0 || rows[0].BestAnnotationStatus != "ms2_supported" || rows[0].BestCompoundName != "Daidzin" ||
		rows[0].MS2ScanCount != 1 || rows[0].BestMirrorStatus != "supported" || rows[0].NetworkComponentID != "C0001" ||
		rows[0].ReviewAccepted != 1 {
		t.Fatalf("unexpected feature 0 row: %+v", rows[0])
	}
	// Feature 2 has assignment scans but no library match candidate; feature 1 is a heavy partner.
	if rows[1].PairRole != "heavy" || rows[1].PairCount != 2 || !rows[1].MirrorSupported {
		t.Fatalf("unexpected feature 1 row: %+v", rows[1])
	}
	if rows[2].MS2ScanCount != 2 || rows[2].MS2SampleCount != 1 || rows[2].CompoundCandidateCount != 1 ||
		rows[2].NetworkComponentID != "C0002" || rows[2].NetworkEdgeCount != 1 {
		t.Fatalf("unexpected feature 2 row: %+v", rows[2])
	}
	if rows[3].PairRole != "light" || rows[3].MS2ScanCount != 0 || rows[3].BestAnnotationStatus != "" {
		t.Fatalf("unexpected feature 3 row: %+v", rows[3])
	}

	// Search by compound name and by partner feature index.
	byName, err := manager.RunFeatureExplorer(runID, FeatureExplorerFilter{Q: "daidzin"})
	if err != nil || byName["table"].(map[string]any)["total"].(int) != 1 {
		t.Fatalf("compound search failed: %v %v", err, byName)
	}
	byPartner, err := manager.RunFeatureExplorer(runID, FeatureExplorerFilter{Q: "300"})
	if err != nil || byPartner["table"].(map[string]any)["total"].(int) != 1 {
		t.Fatalf("partner search failed: %v %v", err, byPartner)
	}
	if rows := byPartner["table"].(map[string]any)["rows"].([]featureExplorerRow); len(rows) != 1 || rows[0].FeatureIndex != 3 {
		t.Fatalf("partner search should match feature 3: %+v", rows)
	}

	// Presets and explicit evidence filters.
	for preset, want := range map[string]int{
		"ms2": 2, "spectrum": 1, "compound": 1, "unannotated": 2, "pair": 3,
		"clean_pair": 2, "mirror_supported": 2, "network_component": 3,
		"network_edge": 3, "curated": 1, "accepted": 1, "rejected": 0, "unpaired": 1,
	} {
		got, err := manager.RunFeatureExplorer(runID, FeatureExplorerFilter{Preset: preset})
		if err != nil {
			t.Fatalf("preset %s: %v", preset, err)
		}
		if total := got["table"].(map[string]any)["total"].(int); total != want {
			t.Errorf("preset %s total=%d want %d", preset, total, want)
		}
	}
	if got, _ := manager.RunFeatureExplorer(runID, FeatureExplorerFilter{Preset: "ms2", Sort: "ms2"}); got["table"].(map[string]any)["rows"].([]featureExplorerRow)[0].FeatureIndex != 2 {
		t.Fatalf("sort ms2 should put feature 2 first: %v", got["table"])
	}
	if got, _ := manager.RunFeatureExplorer(runID, FeatureExplorerFilter{MinDetected: 2}); got["table"].(map[string]any)["total"].(int) != 3 {
		t.Fatalf("min_detected filter failed: %v", got["table"])
	}
	if got, _ := manager.RunFeatureExplorer(runID, FeatureExplorerFilter{Annotation: "none", Network: "none"}); got["table"].(map[string]any)["total"].(int) != 1 {
		t.Fatalf("annotation/network none intersection failed: %v", got["table"])
	}
	if got, _ := manager.RunFeatureExplorer(runID, FeatureExplorerFilter{Mirror: "supported"}); got["table"].(map[string]any)["total"].(int) != 2 {
		t.Fatalf("mirror filter failed: %v", got["table"])
	}
	if _, err := manager.RunFeatureExplorer(runID, FeatureExplorerFilter{Preset: "bogus"}); err == nil {
		t.Fatal("expected invalid preset error")
	}

	// Pagination + sorting.
	page, err := manager.RunFeatureExplorer(runID, FeatureExplorerFilter{Sort: "mz", Offset: 1, Limit: 2})
	if err != nil {
		t.Fatal(err)
	}
	table = page["table"].(map[string]any)
	rows = table["rows"].([]featureExplorerRow)
	if table["total"].(int) != 4 || len(rows) != 2 || rows[0].FeatureIndex != 1 || rows[1].FeatureIndex != 2 {
		t.Fatalf("pagination/sort failed: %+v", table)
	}
	if _, err := manager.RunFeatureExplorer("run-missing", FeatureExplorerFilter{}); err == nil {
		t.Fatal("expected not found for unknown run")
	}
}

func TestFeatureExplorerDetailJoinsEvidence(t *testing.T) {
	manager, runID := seedFeatureExplorerRun(t)
	response, err := manager.RunFeatureExplorerDetail(runID, 0, "neg")
	if err != nil || response["available"] != true {
		t.Fatalf("detail failed: %v %v", err, response)
	}
	feature := response["feature"].(map[string]any)
	samples := feature["samples"].([]explorerSample)
	if len(samples) != 3 || samples[0].Sample != "C12_01" || samples[0].Role != "mock" || samples[2].Sample != "QC_01" {
		t.Fatalf("unexpected samples: %+v", samples)
	}
	pairs := feature["pairs"].(map[string]any)
	asLight := pairs["as_light"].([]featurePairDetail)
	if len(asLight) != 1 || asLight[0].PartnerFeatureIndex != 1 || asLight[0].Pair.MirrorStatus != "supported" || pairs["clean_pair_count"].(int) != 1 {
		t.Fatalf("unexpected light pairs: %+v", pairs)
	}
	isotope := feature["isotope"].(map[string]any)
	if isotope["monoisotopic_status"] != "monoisotopic" || isotope["record"].(*explorerIsotope).ChainID != 7 {
		t.Fatalf("unexpected isotope evidence: %+v", isotope)
	}
	ms2 := feature["ms2"].(map[string]any)
	if ms2["scan_count"].(int) != 1 || len(ms2["scans"].([]explorerScan)) != 1 {
		t.Fatalf("unexpected ms2 evidence: %+v", ms2)
	}
	network := feature["network"].(map[string]any)
	if network["present"] != true || network["edge_count"].(int) != 2 || network["core_edge_count"].(int) != 1 ||
		len(network["edges"].([]featureEdgeDetail)) != 2 || network["component"] == nil {
		t.Fatalf("unexpected network evidence: %+v", network)
	}
	annotation := feature["annotation"].(map[string]any)
	spec := annotation["spectrum_candidates"].([]explorerSpectrumCandidate)
	if len(spec) != 2 || spec[0].Status != "ms2_supported" || spec[0].FDRQValue == nil || *spec[0].FDRQValue != 0.02 {
		t.Fatalf("unexpected spectrum candidates: %+v", spec)
	}
	reviews := annotation["reviews"].([]*LibraryReview)
	if len(reviews) != 1 || reviews[0].Decision != "accepted" || reviews[0].Note != "checked mirror" {
		t.Fatalf("unexpected reviews: %+v", reviews)
	}

	heavy, err := manager.RunFeatureExplorerDetail(runID, 1, "")
	if err != nil {
		t.Fatal(err)
	}
	heavyPairs := heavy["feature"].(map[string]any)["pairs"].(map[string]any)["as_heavy"].([]featurePairDetail)
	if len(heavyPairs) != 2 || heavyPairs[0].PartnerFeatureIndex != 0 {
		t.Fatalf("unexpected heavy pairs: %+v", heavyPairs)
	}
	// Feature 2 has only assignment-derived MS2 scans and no library spectrum row.
	two, err := manager.RunFeatureExplorerDetail(runID, 2, "neg")
	if err != nil {
		t.Fatal(err)
	}
	twoFeature := two["feature"].(map[string]any)
	if twoFeature["ms2"].(map[string]any)["scan_count"].(int) != 2 {
		t.Fatalf("feature 2 scans missing: %+v", twoFeature["ms2"])
	}
	if len(twoFeature["annotation"].(map[string]any)["compound_candidates"].([]explorerCompoundCandidate)) != 1 {
		t.Fatalf("feature 2 compound candidate missing: %+v", twoFeature["annotation"])
	}
	if _, err := manager.RunFeatureExplorerDetail(runID, 99, "neg"); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("expected not found for missing feature, got %v", err)
	}
}

func TestFeatureExplorerUnavailableWithoutConsensus(t *testing.T) {
	root := t.TempDir()
	manager, err := NewManager(Config{DataDir: filepath.Join(root, "data")})
	if err != nil {
		t.Fatal(err)
	}
	run := &Run{ID: "run-empty", ProjectID: "p1", Status: StatusSucceeded, CreatedAt: now(), Config: PipelineConfig{Polarity: "neg"}, RunDir: filepath.Join(root, "run-empty")}
	if err := manager.store.SaveRun(run); err != nil {
		t.Fatal(err)
	}
	response, err := manager.RunFeatureExplorer("run-empty", FeatureExplorerFilter{})
	if err != nil || response["available"] != false || response["reason"] == nil {
		t.Fatalf("expected unavailable response without consensus: %v %v", err, response)
	}
	detail, err := manager.RunFeatureExplorerDetail("run-empty", 0, "neg")
	if err != nil || detail["available"] != false {
		t.Fatalf("expected unavailable detail without consensus: %v %v", err, detail)
	}
}
