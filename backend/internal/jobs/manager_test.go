package jobs

import (
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestManagerCreateCopiesRequestAndReturnsSnapshot(t *testing.T) {
	trueBin, err := exec.LookPath("true")
	if err != nil {
		t.Skip("no 'true' executable on this platform")
	}
	dataDir := t.TempDir()
	manager, err := NewManager(Config{DataDir: dataDir, EngineBin: trueBin, DockerBin: "docker"})
	if err != nil {
		t.Fatal(err)
	}
	outDir := filepath.Join(dataDir, "out")
	req := map[string]any{
		"manifest":      "manifest.json",
		"features_root": "features",
		"out_dir":       outDir,
		"polarity":      "both",
	}
	job, err := manager.Create("associate_batch", req)
	if err != nil {
		t.Fatal(err)
	}
	// Mutating either the caller's map or the returned snapshot must not
	// change what the worker and the store see.
	req["out_dir"] = "caller-mutated"
	job.Request["out_dir"] = "returned-mutated"

	got, ok := manager.Get(job.ID)
	if !ok {
		t.Fatal("job missing")
	}
	if got.Request["out_dir"] != outDir {
		t.Fatalf("request snapshot was mutated: %v", got.Request["out_dir"])
	}

	deadline := time.Now().Add(5 * time.Second)
	for {
		got, ok = manager.Get(job.ID)
		if !ok {
			t.Fatal("job disappeared")
		}
		switch got.Status {
		case StatusSucceeded, StatusFailed, StatusCancelled:
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("job did not finish, status=%s", got.Status)
		}
		time.Sleep(10 * time.Millisecond)
	}
}
