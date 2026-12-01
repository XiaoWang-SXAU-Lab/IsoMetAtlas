package jobs

import (
	"path/filepath"
	"testing"
)

func TestStoreRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "jobs.json")
	store, err := NewStore(path)
	if err != nil {
		t.Fatal(err)
	}
	job := &Job{ID: "job-1", Kind: "associate_batch", Status: StatusQueued, CreatedAt: now()}
	if err := store.Save(job); err != nil {
		t.Fatal(err)
	}
	got, ok := store.Get("job-1")
	if !ok || got.Kind != "associate_batch" {
		t.Fatalf("unexpected job: %+v", got)
	}
	reloaded, err := NewStore(path)
	if err != nil {
		t.Fatal(err)
	}
	got, ok = reloaded.Get("job-1")
	if !ok || got.Status != StatusQueued {
		t.Fatalf("unexpected reloaded job: %+v", got)
	}
}
