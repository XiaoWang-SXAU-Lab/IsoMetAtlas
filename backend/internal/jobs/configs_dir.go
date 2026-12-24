package jobs

import (
	"os"
	"path/filepath"
	"strings"
)

// discoverConfigsDir resolves the directory containing relations/*.csv so
// network jobs do not depend on the API process working directory. Explicit
// --configs-dir / ISOMETATLAS_CONFIGS_DIR wins; otherwise search the working
// directory, the executable directory and their parents.
func discoverConfigsDir(explicit string) string {
	if dir := strings.TrimSpace(explicit); dir != "" {
		if abs, err := filepath.Abs(dir); err == nil {
			return abs
		}
		return dir
	}
	if env := strings.TrimSpace(os.Getenv("ISOMETATLAS_CONFIGS_DIR")); env != "" {
		if abs, err := filepath.Abs(env); err == nil {
			return abs
		}
		return env
	}
	roots := []string{}
	if cwd, err := os.Getwd(); err == nil && cwd != "" {
		roots = append(roots, cwd)
	}
	if exe, err := os.Executable(); err == nil && exe != "" {
		if resolved, err := filepath.EvalSymlinks(exe); err == nil {
			exe = resolved
		}
		roots = append(roots, filepath.Dir(exe))
	}
	for _, root := range roots {
		dir := root
		for depth := 0; depth < 5; depth++ {
			candidate := filepath.Join(dir, "configs")
			if _, err := os.Stat(filepath.Join(candidate, "relations", "adducts-negative.csv")); err == nil {
				if abs, err := filepath.Abs(candidate); err == nil {
					return abs
				}
				return candidate
			}
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
			dir = parent
		}
	}
	return ""
}

func (m *Manager) configPath(rel string) string {
	if m != nil && strings.TrimSpace(m.cfg.ConfigsDir) != "" {
		return filepath.Join(m.cfg.ConfigsDir, filepath.FromSlash(rel))
	}
	return rel
}
