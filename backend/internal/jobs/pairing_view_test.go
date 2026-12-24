package jobs

import (
	"os"
	"path/filepath"
	"testing"
)

func seedPairingRun(t *testing.T, withMirror bool) (*Manager, string) {
	t.Helper()
	root := t.TempDir()
	manager, err := NewManager(Config{DataDir: filepath.Join(root, "data")})
	if err != nil {
		t.Fatal(err)
	}
	runDir := filepath.Join(root, "run-pairing")
	writeExplorerFixture(t, filepath.Join(runDir, "isotope", "neg", "light-heavy-pairs.csv"),
		"light_feature_index,heavy_feature_index,light_mz,heavy_mz,light_rt_seconds,heavy_rt_seconds,charge_used,n_13c,mass_error_ppm,rt_error_seconds,score,status,evidence_class,flags\n"+
			"0,1,100.0,101.0033,10.0,10.1,1,1,0.4,0.1,0.95,best,clean,\n"+
			"2,3,200.0,201.0033,20.0,20.1,1,1,0.8,0.2,0.70,ambiguous,candidate,incomplete_labeling\n"+
			"4,5,300.0,301.0033,30.0,30.1,2,1,1.1,0.3,0.55,candidate,candidate,low_group_enrichment\n")
	writeExplorerFixture(t, filepath.Join(runDir, "isotope", "neg", "isotope-summary.json"), `{"pairing":{"pair_candidates":3,"clean_pairs":1}}`)
	if withMirror {
		writeExplorerFixture(t, filepath.Join(runDir, "mirror", "neg", "light-heavy-pairs-with-ms2.csv"),
			"light_feature_index,heavy_feature_index,ms2_status,ms2_best_cosine,ms2_best_unshifted_cosine,ms2_best_matched_fraction,ms2_best_shift_charge,ms2_best_shift_mode,ms2_best_labeled_fragments,ms2_support_sample_pairs,ms2_sample_pairs,ms2_light_sample,ms2_heavy_sample,ms2_light_scan,ms2_heavy_scan\n"+
				"0,1,supported,0.91,0.42,0.75,1,precursor,2,1,1,C12_01,C13_01,7,8\n"+
				"2,3,weak,0.31,0.25,0.30,1,precursor,1,0,1,C12_01,C13_01,17,18\n"+
				"4,5,rejected,0.10,0.09,0.10,2,precursor,0,0,1,C12_01,C13_01,27,28\n")
		writeExplorerFixture(t, filepath.Join(runDir, "mirror", "neg", "ms2-mirror-summary.json"), `{"pairs_with_ms2":3}`)
	}
	run := &Run{ID: "run-pairing", ProjectID: "p1", Status: StatusSucceeded, CreatedAt: now(), Config: PipelineConfig{Polarity: "neg"}, RunDir: runDir}
	if err := manager.store.SaveRun(run); err != nil {
		t.Fatal(err)
	}
	return manager, run.ID
}

func TestRunPairingFiltersSortAndPagination(t *testing.T) {
	manager, runID := seedPairingRun(t, true)
	data, err := manager.RunPairing(runID, PairingFilter{Polarity: "neg"})
	if err != nil || data["available"] != true || data["mirror_available"] != true {
		t.Fatalf("pairing query failed: %v %v", err, data)
	}
	counts := data["counts"].(map[string]any)
	evidence := counts["evidence_class"].(map[string]int)
	status := counts["pair_status"].(map[string]int)
	mirror := counts["mirror_status"].(map[string]int)
	if counts["pairs_total"] != 3 || evidence["clean"] != 1 || evidence["candidate"] != 2 ||
		status["best"] != 1 || status["ambiguous"] != 1 || status["candidate"] != 1 ||
		mirror["supported"] != 1 || mirror["weak"] != 1 || mirror["rejected"] != 1 {
		t.Fatalf("unexpected counts: %+v", counts)
	}
	table := data["table"].(map[string]any)
	rows := table["rows"].([]pairingRow)
	if table["total"] != 3 || len(rows) != 3 || rows[0].LightFeatureIndex != 0 || rows[0].MirrorStatus != "supported" ||
		rows[1].LightFeatureIndex != 2 || rows[2].LightFeatureIndex != 4 {
		t.Fatalf("unexpected default sort: %+v", rows)
	}
	if rows[0].MirrorCosine != 0.91 || rows[0].MirrorShiftMode != "precursor" || rows[0].Flags != "" {
		t.Fatalf("unexpected first row fields: %+v", rows[0])
	}
	filtered, err := manager.RunPairing(runID, PairingFilter{Polarity: "neg", EvidenceClass: "clean"})
	if err != nil || filtered["table"].(map[string]any)["total"].(int) != 1 {
		t.Fatalf("evidence filter failed: %v %v", err, filtered)
	}
	filtered, _ = manager.RunPairing(runID, PairingFilter{Polarity: "neg", MirrorStatus: "weak"})
	rows = filtered["table"].(map[string]any)["rows"].([]pairingRow)
	if len(rows) != 1 || rows[0].LightFeatureIndex != 2 {
		t.Fatalf("mirror filter failed: %+v", rows)
	}
	filtered, _ = manager.RunPairing(runID, PairingFilter{Polarity: "neg", PairStatus: "ambiguous"})
	if filtered["table"].(map[string]any)["total"].(int) != 1 {
		t.Fatalf("pair status filter failed: %v", filtered["table"])
	}
	filtered, _ = manager.RunPairing(runID, PairingFilter{Polarity: "neg", Q: "clean"})
	if filtered["table"].(map[string]any)["total"].(int) != 1 {
		t.Fatalf("search failed: %v", filtered["table"])
	}
	filtered, _ = manager.RunPairing(runID, PairingFilter{Polarity: "neg", Offset: 1, Limit: 1})
	rows = filtered["table"].(map[string]any)["rows"].([]pairingRow)
	if len(rows) != 1 || rows[0].LightFeatureIndex != 2 {
		t.Fatalf("pagination failed: %+v", rows)
	}
	if _, err := manager.RunPairing("run-missing", PairingFilter{}); err == nil {
		t.Fatal("expected not found for unknown run")
	}
}

func TestRunPairingMissingMirrorAndPairs(t *testing.T) {
	manager, runID := seedPairingRun(t, false)
	data, err := manager.RunPairing(runID, PairingFilter{Polarity: "neg"})
	if err != nil || data["available"] != true || data["mirror_available"] != false {
		t.Fatalf("pairing without mirror should remain available: %v %v", err, data)
	}
	if warnings, ok := data["warnings"].([]string); !ok || len(warnings) == 0 {
		t.Fatalf("expected mirror warning: %v", data)
	}
	rows := data["table"].(map[string]any)["rows"].([]pairingRow)
	if len(rows) != 3 || rows[0].MirrorStatus != "" {
		t.Fatalf("unexpected rows without mirror: %+v", rows)
	}
	run, _ := manager.store.GetRun(runID)
	if err := os.Remove(filepath.Join(run.RunDir, "isotope", "neg", "light-heavy-pairs.csv")); err != nil {
		t.Fatal(err)
	}
	missing, err := manager.RunPairing(runID, PairingFilter{Polarity: "neg"})
	if err != nil || missing["available"] != false || missing["reason"] == nil {
		t.Fatalf("expected unavailable without pairs: %v %v", err, missing)
	}
}
