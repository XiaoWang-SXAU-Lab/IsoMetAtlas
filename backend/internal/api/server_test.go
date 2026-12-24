package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"isometatlas/backend/internal/jobs"
)

func testServer(t *testing.T) *httptest.Server {
	t.Helper()
	manager, err := jobs.NewManager(jobs.Config{
		DataDir:   t.TempDir(),
		EngineBin: "imat-engine.exe",
		DockerBin: "docker",
	})
	if err != nil {
		t.Fatal(err)
	}
	return httptest.NewServer(New(manager, ""))
}

func TestHealth(t *testing.T) {
	ts := testServer(t)
	defer ts.Close()
	resp, err := http.Get(ts.URL + "/api/health")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", resp.StatusCode)
	}
}

func TestCreateRejectsUnknownKind(t *testing.T) {
	ts := testServer(t)
	defer ts.Close()
	resp, err := http.Post(ts.URL+"/api/jobs", "application/json", strings.NewReader(`{"kind":"nope"}`))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status = %d", resp.StatusCode)
	}
}

func TestCreateRejectsMissingParams(t *testing.T) {
	ts := testServer(t)
	defer ts.Close()
	resp, err := http.Post(ts.URL+"/api/jobs", "application/json", strings.NewReader(`{"kind":"associate_batch"}`))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status = %d", resp.StatusCode)
	}
}

func TestListJobs(t *testing.T) {
	ts := testServer(t)
	defer ts.Close()
	resp, err := http.Get(ts.URL + "/api/jobs")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", resp.StatusCode)
	}
}

func TestPathwayUnknownRun(t *testing.T) {
	ts := testServer(t)
	defer ts.Close()
	resp, err := http.Get(ts.URL + "/api/runs/nope/pathway?polarity=neg")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", resp.StatusCode)
	}
}
