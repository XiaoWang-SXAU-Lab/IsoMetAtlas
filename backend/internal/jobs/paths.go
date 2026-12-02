package jobs

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// validateRelComponent rejects a manifest value that is used directly as one
// path component. It is deliberately stricter than the host filesystem so that
// a Windows-authored manifest is also safe when tested on Unix and vice versa.
func validateRelComponent(field, value string) error {
	if value == "" {
		return fmt.Errorf("%s must not be empty", field)
	}
	if value == "." || value == ".." {
		return fmt.Errorf("%s must not be %q", field, value)
	}
	if strings.ContainsAny(value, `/\`) || strings.ContainsRune(value, ':') || strings.ContainsRune(value, 0) {
		return fmt.Errorf("%s must be a single safe path component (got %q)", field, value)
	}
	return nil
}

// cleanRelPath normalizes a manifest-relative path to slash form and rejects
// absolute paths, drive-qualified paths, UNC paths, NUL bytes and parent
// components that escape the root. Interior "." and ".." components are
// collapsed by path.Clean before the containment check.
func cleanRelPath(field, value string) (string, error) {
	if strings.ContainsRune(value, 0) {
		return "", fmt.Errorf("%s must not contain NUL", field)
	}
	normalized := strings.ReplaceAll(value, `\`, "/")
	if normalized == "" {
		return "", fmt.Errorf("%s must not be empty", field)
	}
	if strings.HasPrefix(normalized, "/") || path.IsAbs(normalized) {
		return "", fmt.Errorf("%s must be relative to work_root (got %q)", field, value)
	}
	if len(normalized) >= 2 && isASCIIAlpha(normalized[0]) && normalized[1] == ':' {
		return "", fmt.Errorf("%s must not be drive-qualified (got %q)", field, value)
	}
	if strings.ContainsRune(normalized, ':') {
		return "", fmt.Errorf("%s must not contain ':' (got %q)", field, value)
	}
	cleaned := path.Clean(normalized)
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") {
		return "", fmt.Errorf("%s must stay inside work_root (got %q)", field, value)
	}
	return cleaned, nil
}

func isASCIIAlpha(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}

// withinRoot reports whether target is root or a descendant of root. Both
// arguments must be absolute and cleaned.
func withinRoot(root, target string) bool {
	rel, err := filepath.Rel(root, target)
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel))
}

// resolveWithin joins a clean slash-relative path under root, resolves any
// existing symlinks one component at a time, and rejects a component that
// resolves outside root. Missing components are allowed (the caller may create
// them later).
func resolveWithin(root, rel string) (string, error) {
	rootReal, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", fmt.Errorf("resolve root %s: %w", root, err)
	}
	current := rootReal
	for _, part := range strings.Split(rel, "/") {
		if part == "" || part == "." {
			continue
		}
		if part == ".." {
			return "", fmt.Errorf("relative path must not contain '..': %s", rel)
		}
		current = filepath.Join(current, filepath.FromSlash(part))
		info, err := os.Lstat(current)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return "", fmt.Errorf("inspect %s: %w", current, err)
		}
		if info.Mode()&os.ModeSymlink == 0 {
			continue
		}
		resolved, err := filepath.EvalSymlinks(current)
		if err != nil {
			return "", fmt.Errorf("resolve symlink %s: %w", current, err)
		}
		if !withinRoot(rootReal, resolved) {
			return "", fmt.Errorf("path escapes work_root via symlink: %s", current)
		}
		current = resolved
	}
	if !withinRoot(rootReal, current) {
		return "", fmt.Errorf("path escapes work_root: %s", current)
	}
	return current, nil
}
