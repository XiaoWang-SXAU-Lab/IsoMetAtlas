package api

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func writeTable(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestReadTablePaginationAndFilter(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pairs.csv")
	writeTable(t, path, "\ufeffsample_id,ms2_status,score\nA,supported,1\nB,rejected,2\nC,supported,3\n")
	all, err := readTable(path, 0, 2, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(all.Columns) != 3 || all.Columns[0] != "sample_id" {
		t.Fatalf("unexpected columns: %v", all.Columns)
	}
	if all.Total != 3 || len(all.Rows) != 2 {
		t.Fatalf("unexpected pagination: total=%d rows=%d", all.Total, len(all.Rows))
	}
	filtered, err := readTable(path, 0, 10, "ms2_status", "supported")
	if err != nil {
		t.Fatal(err)
	}
	if filtered.Total != 2 || len(filtered.Rows) != 2 {
		t.Fatalf("unexpected filter result: total=%d rows=%d", filtered.Total, len(filtered.Rows))
	}
	if _, err := readTable(path, 0, 10, "missing", "x"); err == nil {
		t.Fatal("expected unknown filter column error")
	}
}

func TestResolveTablePathContainment(t *testing.T) {
	root := t.TempDir()
	inside := filepath.Join(root, "sub", "pairs.csv")
	writeTable(t, inside, "a,b\n1,2\n")
	if _, err := resolveTablePath(root, "sub/pairs.csv"); err != nil {
		t.Fatal(err)
	}
	if _, err := resolveTablePath(root, "../outside.csv"); err == nil {
		t.Fatal("expected path escape error")
	}
	outside := filepath.Join(t.TempDir(), "outside.csv")
	writeTable(t, outside, "a,b\n1,2\n")
	if _, err := resolveTablePath(root, outside); err == nil {
		t.Fatal("expected absolute path escape error")
	}
	nonTable := filepath.Join(root, "summary.json")
	writeTable(t, nonTable, "{}")
	if _, err := resolveTablePath(root, "summary.json"); err == nil {
		t.Fatal("expected non-table extension error")
	}
}

func TestResolveTablePathSymlinkedRoot(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("creating symlinks requires elevated privileges on Windows")
	}
	realRoot := t.TempDir()
	writeTable(t, filepath.Join(realRoot, "pairs.csv"), "a,b\n1,2\n")
	linkRoot := filepath.Join(t.TempDir(), "run-link")
	if err := os.Symlink(realRoot, linkRoot); err != nil {
		t.Skipf("cannot create symlink: %v", err)
	}
	if _, err := resolveTablePath(linkRoot, "pairs.csv"); err != nil {
		t.Fatalf("symlinked root rejected: %v", err)
	}
	if _, err := resolveTablePath(linkRoot, "../outside.csv"); err == nil {
		t.Fatal("expected path escape error through symlinked root")
	}
}

func TestCollectTables(t *testing.T) {
	root := t.TempDir()
	writeTable(t, filepath.Join(root, "a.csv"), "x\n1\n")
	writeTable(t, filepath.Join(root, "sub", "b.tsv"), "x\n1\n")
	writeTable(t, filepath.Join(root, "c.json"), "{}")
	tables, err := collectTables(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(tables) != 2 {
		t.Fatalf("unexpected tables: %v", tables)
	}
}
