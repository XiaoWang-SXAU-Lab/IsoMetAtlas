package jobs

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDiscoverConfigsDirSearchesParents(t *testing.T) {
	root := t.TempDir()
	relations := filepath.Join(root, "configs", "relations")
	if err := os.MkdirAll(relations, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(relations, "adducts-negative.csv"), []byte("name\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	nested := filepath.Join(root, "web", "dist")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	previous, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(nested); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(previous) })
	t.Setenv("ISOMETATLAS_CONFIGS_DIR", "")
	got := discoverConfigsDir("")
	want, _ := filepath.Abs(filepath.Join(root, "configs"))
	if resolved, err := filepath.EvalSymlinks(want); err == nil {
		want = resolved
	}
	if got != want {
		t.Fatalf("discoverConfigsDir() = %q, want %q", got, want)
	}
	manager := &Manager{cfg: Config{ConfigsDir: want}}
	if path := manager.configPath("relations/adducts-negative.csv"); path != filepath.Join(want, "relations", "adducts-negative.csv") {
		t.Fatalf("configPath() = %q", path)
	}
}
