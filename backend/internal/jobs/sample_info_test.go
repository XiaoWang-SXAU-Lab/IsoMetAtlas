package jobs

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestUpdateSamplesValidationAndPersistence(t *testing.T) {
	dir := t.TempDir()
	manager := testManager(t, dir, fakeEngine(t, dir, ""), "")
	project, err := manager.CreateProject("Sample info", "")
	if err != nil {
		t.Fatal(err)
	}
	sources := filepath.Join(dir, "sources")
	if err := os.MkdirAll(sources, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, spec := range []struct{ id, role string }{{"QC_01", "qc"}, {"C12_01", "mock"}, {"BK_01", "blank"}} {
		if _, err := manager.AddSample(project.ID, SampleInput{
			SampleID: spec.id, Role: spec.role, Polarity: "neg", NormalizedID: spec.id, SourceName: spec.id + ".mzML",
		}, createMZML(t, sources, spec.id+".mzML", "bytes-"+spec.id)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := manager.UpdateProject(project.ID, ProjectPatch{ReferenceSample: strPtr("QC_01")}); err != nil {
		t.Fatal(err)
	}
	updated, err := manager.UpdateSamples(project.ID, []SampleUpdate{
		{SampleID: "QC_01", Role: "qc", Polarity: "neg", NormalizedID: "QC_01", Group: "QC", InjectionOrder: 1, Batch: "B1", Metadata: map[string]string{"treated": "no", "plate": "P1"}},
		{SampleID: "C12_01", Role: "mock", Polarity: "neg", NormalizedID: "C12_01", Group: "", InjectionOrder: 2, Batch: "B1", Metadata: map[string]string{"treated": "yes"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(updated) != 2 || updated[0].InjectionOrder != 1 || updated[0].Batch != "B1" || updated[0].Metadata["treated"] != "no" {
		t.Fatalf("unexpected updated samples: %+v", updated)
	}
	if updated[1].Group != "Mock" {
		t.Fatalf("empty group should default from role, got %q", updated[1].Group)
	}
	reloaded, err := manager.ListSamples(project.ID)
	if err != nil {
		t.Fatal(err)
	}
	byID := map[string]*Sample{}
	for _, sample := range reloaded {
		byID[sample.SampleID] = sample
	}
	if byID["QC_01"].InjectionOrder != 1 || byID["QC_01"].Batch != "B1" ||
		byID["QC_01"].Metadata["plate"] != "P1" || byID["C12_01"].Metadata["treated"] != "yes" {
		t.Fatalf("sample info not persisted: %+v %+v", byID["QC_01"], byID["C12_01"])
	}

	// A failed batch must not partially update anything.
	_, err = manager.UpdateSamples(project.ID, []SampleUpdate{
		{SampleID: "C12_01", Role: "mock", Polarity: "neg", NormalizedID: "C12_01", InjectionOrder: 99},
		{SampleID: "BK_01", Role: "not-a-role", Polarity: "neg", NormalizedID: "BK_01"},
	})
	if !errors.Is(err, ErrInvalid) {
		t.Fatalf("expected invalid error, got %v", err)
	}
	if got, _ := manager.GetSample(project.ID, "C12_01"); got.InjectionOrder != 2 {
		t.Fatalf("failed batch partially updated sample: %+v", got)
	}
	// Duplicate normalized_id on final state is rejected before writing.
	_, err = manager.UpdateSamples(project.ID, []SampleUpdate{
		{SampleID: "C12_01", Role: "mock", Polarity: "neg", NormalizedID: "QC_01"},
	})
	if !errors.Is(err, ErrConflict) {
		t.Fatalf("expected conflict error, got %v", err)
	}
	// Reference cannot become blank.
	_, err = manager.UpdateSamples(project.ID, []SampleUpdate{
		{SampleID: "QC_01", Role: "blank", Polarity: "neg", NormalizedID: "QC_01"},
	})
	if !errors.Is(err, ErrInvalid) || !strings.Contains(err.Error(), "reference sample") {
		t.Fatalf("expected reference blank rejection, got %v", err)
	}
	// Reserved/custom metadata checks.
	_, err = manager.UpdateSamples(project.ID, []SampleUpdate{
		{SampleID: "BK_01", Role: "blank", Polarity: "neg", NormalizedID: "BK_01", Metadata: map[string]string{"role": "x"}},
	})
	if !errors.Is(err, ErrInvalid) {
		t.Fatalf("expected reserved field error, got %v", err)
	}
	_, err = manager.UpdateSamples(project.ID, []SampleUpdate{
		{SampleID: "BK_01", Role: "blank", Polarity: "neg", NormalizedID: "BK_01", InjectionOrder: -1},
	})
	if !errors.Is(err, ErrInvalid) {
		t.Fatalf("expected negative injection order error, got %v", err)
	}
	_, err = manager.UpdateSamples(project.ID, []SampleUpdate{
		{SampleID: "missing", Role: "qc", Polarity: "neg", NormalizedID: "missing"},
	})
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected not found, got %v", err)
	}

	// Manifest and design lock snapshot must carry the extended sample info.
	run, _, err := manager.prepareRun(project.ID, PipelineConfig{Polarity: "neg", ReferenceSample: "QC_01"})
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(run.ManifestPath)
	if err != nil {
		t.Fatal(err)
	}
	var manifest pipelineManifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, sample := range manifest.Samples {
		if sample.SampleID == "QC_01" {
			found = true
			if sample.InjectionOrder != 1 || sample.Batch != "B1" || sample.Metadata["treated"] != "no" {
				t.Fatalf("manifest missing sample info: %+v", sample)
			}
		}
	}
	if !found {
		t.Fatal("QC_01 missing from manifest")
	}
	lockPath, _, err := manager.writeDesignLock(run)
	if err != nil {
		t.Fatal(err)
	}
	lockData, err := os.ReadFile(lockPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(lockData), `"treated": "no"`) || !strings.Contains(string(lockData), `"batch": "B1"`) {
		t.Fatalf("design lock missing metadata: %s", string(lockData))
	}
}
