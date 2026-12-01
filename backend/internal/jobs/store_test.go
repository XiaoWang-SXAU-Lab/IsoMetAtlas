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

func TestStoreReturnsIndependentSnapshots(t *testing.T) {
	path := filepath.Join(t.TempDir(), "jobs.json")
	store, err := NewStore(path)
	if err != nil {
		t.Fatal(err)
	}
	exit := 7
	job := &Job{
		ID:        "job-1",
		Kind:      "associate_batch",
		Status:    StatusQueued,
		CreatedAt: now(),
		Request: map[string]any{
			"out_dir": "original",
			"params":  map[string]any{"noise": 500.0},
			"samples": []any{"A", "B"},
		},
		Command:   []string{"run"},
		Artifacts: []string{"a"},
		Notes:     []string{"n"},
		ExitCode:  &exit,
	}
	if err := store.Save(job); err != nil {
		t.Fatal(err)
	}

	got, ok := store.Get("job-1")
	if !ok {
		t.Fatal("job missing")
	}
	got.Request["out_dir"] = "mutated"
	got.Request["params"].(map[string]any)["noise"] = 1.0
	got.Request["samples"].([]any)[0] = "Z"
	got.Command[0] = "changed"
	got.Artifacts[0] = "changed"
	got.Notes[0] = "changed"
	*got.ExitCode = 9

	again, _ := store.Get("job-1")
	if again.Request["out_dir"] != "original" {
		t.Fatalf("store request was mutated: %v", again.Request["out_dir"])
	}
	if again.Request["params"].(map[string]any)["noise"] != 500.0 {
		t.Fatalf("nested request map was mutated: %v", again.Request["params"])
	}
	if again.Request["samples"].([]any)[0] != "A" {
		t.Fatalf("request slice was mutated: %v", again.Request["samples"])
	}
	if again.Command[0] != "run" || again.Artifacts[0] != "a" || again.Notes[0] != "n" {
		t.Fatalf("slice fields were mutated: %+v", again)
	}
	if again.ExitCode == nil || *again.ExitCode != 7 {
		t.Fatalf("exit code pointer was mutated: %v", again.ExitCode)
	}

	// Mutating the caller's job after Save must not affect the store either.
	job.Request["out_dir"] = "caller"
	job.Artifacts[0] = "caller"
	third, _ := store.Get("job-1")
	if third.Request["out_dir"] != "original" || third.Artifacts[0] != "a" {
		t.Fatalf("store shares caller data: %+v", third)
	}

	// List must return independent snapshots as well.
	list := store.List()
	list[0].Request["out_dir"] = "list-mutated"
	fourth, _ := store.Get("job-1")
	if fourth.Request["out_dir"] != "original" {
		t.Fatalf("List snapshots share store data: %v", fourth.Request["out_dir"])
	}
}
