package jobs

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

type SampleInput struct {
	SampleID     string
	Role         string
	Polarity     string
	NormalizedID string
	Group        string
	SourceName   string
}

type ProjectPatch struct {
	Name            *string
	Description     *string
	ReferenceSample *string
}

func (m *Manager) CreateProject(name, description string) (*Project, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, invalidf("project name is required")
	}
	if len(name) > 200 {
		return nil, invalidf("project name is too long")
	}
	t := now()
	project := &Project{
		ID:          newProjectID(),
		Name:        name,
		Description: strings.TrimSpace(description),
		CreatedAt:   t,
		UpdatedAt:   t,
	}
	if err := m.store.CreateProject(project); err != nil {
		return nil, err
	}
	return cloneProject(project), nil
}

func (m *Manager) GetProject(id string) (*Project, error) {
	project, ok := m.store.GetProject(id)
	if !ok {
		return nil, notFoundf("project %q not found", id)
	}
	return cloneProject(project), nil
}

func (m *Manager) ListProjects() []*Project {
	list := m.store.ListProjects()
	out := make([]*Project, 0, len(list))
	for _, p := range list {
		out = append(out, cloneProject(p))
	}
	return out
}

func (m *Manager) UpdateProject(id string, patch ProjectPatch) (*Project, error) {
	project, ok := m.store.GetProject(id)
	if !ok {
		return nil, notFoundf("project %q not found", id)
	}
	if patch.Name != nil {
		name := strings.TrimSpace(*patch.Name)
		if name == "" {
			return nil, invalidf("project name must not be empty")
		}
		if len(name) > 200 {
			return nil, invalidf("project name is too long")
		}
		project.Name = name
	}
	if patch.Description != nil {
		project.Description = strings.TrimSpace(*patch.Description)
	}
	if patch.ReferenceSample != nil {
		reference := strings.TrimSpace(*patch.ReferenceSample)
		if reference != "" {
			sample, ok := m.store.GetSample(id, reference)
			if !ok {
				return nil, invalidf("reference sample %q is not in this project", reference)
			}
			if sample.Role == "blank" {
				return nil, invalidf("reference sample must not be a blank")
			}
			reference = sample.SampleID
		}
		project.ReferenceSample = reference
	}
	project.UpdatedAt = now()
	if err := m.store.UpdateProject(project); err != nil {
		if err == ErrNotFound {
			return nil, notFoundf("project %q not found", id)
		}
		return nil, err
	}
	return cloneProject(project), nil
}

func validateSampleID(value string) error {
	if value == "" {
		return fmt.Errorf("sample_id must not be empty")
	}
	if len(value) > 128 {
		return fmt.Errorf("sample_id is too long")
	}
	if strings.ContainsAny(value, "/\\\x00") {
		return fmt.Errorf("sample_id must not contain path separators or NUL")
	}
	for _, r := range value {
		if r < 0x20 || r == 0x7f {
			return fmt.Errorf("sample_id must not contain control characters")
		}
	}
	return nil
}

func (m *Manager) ProjectDir(projectID string) string {
	return filepath.Join(m.cfg.DataDir, "projects", projectID)
}

func (m *Manager) AddSample(projectID string, input SampleInput, sourcePath string) (*Sample, error) {
	m.sampleMu.Lock()
	defer m.sampleMu.Unlock()
	project, ok := m.store.GetProject(projectID)
	if !ok {
		return nil, notFoundf("project %q not found", projectID)
	}
	_ = project
	role, err := normalizeRole(input.Role)
	if err != nil {
		return nil, err
	}
	polarity := strings.ToLower(strings.TrimSpace(input.Polarity))
	if polarity != "pos" && polarity != "neg" {
		return nil, invalidf(`polarity must be "pos" or "neg"`)
	}
	sourceName := strings.TrimSpace(input.SourceName)
	if sourceName == "" {
		sourceName = filepath.Base(sourcePath)
	}
	ext := filepath.Ext(sourceName)
	if !strings.EqualFold(ext, ".mzml") {
		return nil, invalidf("only .mzML files can be registered (got %q)", sourceName)
	}
	normalized := strings.TrimSpace(input.NormalizedID)
	if normalized == "" {
		base := filepath.Base(sourceName)
		normalized = strings.TrimSuffix(base, filepath.Ext(base))
	}
	if err := validateRelComponent("normalized_id", normalized); err != nil {
		return nil, invalidf("%s", err.Error())
	}
	sampleID := strings.TrimSpace(input.SampleID)
	if sampleID == "" {
		sampleID = normalized
	}
	if err := validateSampleID(sampleID); err != nil {
		return nil, invalidf("%s", err.Error())
	}
	group := strings.TrimSpace(input.Group)
	if group == "" {
		group = defaultGroupForRole(role)
	}
	if strings.ContainsAny(group, "/\\\x00") || len(group) > 128 {
		return nil, invalidf("group is not a valid label")
	}

	sourcePath = strings.TrimSpace(sourcePath)
	if sourcePath == "" {
		return nil, invalidf("mzml_path is required")
	}
	info, err := os.Lstat(sourcePath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, notFoundf("mzML source %q not found", sourcePath)
		}
		return nil, invalidf("inspect mzmL source: %v", err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return nil, invalidf("mzML source must not be a symlink")
	}
	if !info.Mode().IsRegular() {
		return nil, invalidf("mzML source must be a regular file")
	}
	if info.Size() <= 0 {
		return nil, invalidf("mzML source is empty")
	}
	if info.Size() > m.cfg.MaxUploadBytes {
		return nil, invalidf("mzML source exceeds the maximum allowed size of %d bytes", m.cfg.MaxUploadBytes)
	}

	// Duplicate checks before any file is copied.
	for _, existing := range m.store.ListSamples(projectID) {
		if existing.SampleID == sampleID {
			return nil, conflictf("sample %q already exists in project", sampleID)
		}
		if existing.Polarity == polarity && strings.EqualFold(existing.NormalizedID, normalized) {
			return nil, conflictf("normalized_id %q is already used for polarity %s", normalized, polarity)
		}
	}

	projectDir := m.ProjectDir(projectID)
	rel := filepath.ToSlash(filepath.Join("mzml", polarity, normalized+".mzML"))
	projectAbs, err := filepath.Abs(projectDir)
	if err != nil {
		return nil, fmt.Errorf("resolve project directory: %w", err)
	}
	if err := os.MkdirAll(projectAbs, 0o755); err != nil {
		return nil, fmt.Errorf("create project directory: %w", err)
	}
	rootReal, err := filepath.EvalSymlinks(projectAbs)
	if err != nil {
		return nil, fmt.Errorf("resolve project directory symlinks: %w", err)
	}
	target, err := resolveWithinOrCreate(projectAbs, rel)
	if err != nil {
		return nil, invalidf("resolve sample path: %v", err)
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return nil, fmt.Errorf("create mzml directory: %w", err)
	}
	parentReal, err := filepath.EvalSymlinks(filepath.Dir(target))
	if err != nil {
		return nil, fmt.Errorf("resolve mzml directory symlinks: %w", err)
	}
	if !withinRoot(rootReal, parentReal) {
		return nil, invalidf("mzml destination escapes the project directory")
	}
	target = filepath.Join(parentReal, filepath.Base(target))

	sha, size, err := ingestFile(sourcePath, target, m.cfg.MaxUploadBytes, info.Size())
	if err != nil {
		return nil, err
	}

	sample := &Sample{
		ProjectID:    projectID,
		SampleID:     sampleID,
		Role:         role,
		Group:        group,
		Polarity:     polarity,
		NormalizedID: normalized,
		MzMLPath:     target,
		MzMLRel:      rel,
		Bytes:        size,
		SHA256:       sha,
		CreatedAt:    now(),
	}
	if err := m.store.AddSample(sample); err != nil {
		_ = os.Remove(target)
		return nil, err
	}
	return cloneSample(sample), nil
}

// resolveWithinOrCreate is resolveWithin for a project root that may not exist
// yet. It resolves the nearest existing ancestor and then reattaches the
// missing suffix, rejecting any escaping relative path.
func resolveWithinOrCreate(root, rel string) (string, error) {
	rel = filepath.ToSlash(rel)
	if strings.Contains(rel, "..") {
		for _, part := range strings.Split(rel, "/") {
			if part == ".." {
				return "", fmt.Errorf("relative path must not contain '..'")
			}
		}
	}
	if strings.HasPrefix(rel, "/") {
		return "", fmt.Errorf("relative path must not be absolute")
	}
	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	target := filepath.Join(rootAbs, filepath.FromSlash(rel))
	if !withinRoot(rootAbs, target) {
		return "", fmt.Errorf("path escapes project root")
	}
	return target, nil
}

func ingestFile(sourcePath, target string, maxBytes int64, expectedSize int64) (string, int64, error) {
	if expectedSize > maxBytes {
		return "", 0, invalidf("mzML exceeds the maximum allowed size of %d bytes", maxBytes)
	}
	if absSource, err := filepath.Abs(sourcePath); err == nil {
		if absTarget, err := filepath.Abs(target); err == nil && absSource == absTarget {
			file, err := os.Open(sourcePath)
			if err != nil {
				return "", 0, fmt.Errorf("open existing managed mzML: %w", err)
			}
			defer file.Close()
			hasher := sha256.New()
			size, err := io.Copy(hasher, io.LimitReader(file, maxBytes+1))
			if err != nil {
				return "", 0, fmt.Errorf("hash existing managed mzML: %w", err)
			}
			if size > maxBytes {
				return "", 0, invalidf("mzML exceeds the maximum allowed size of %d bytes", maxBytes)
			}
			return hex.EncodeToString(hasher.Sum(nil)), size, nil
		}
	}
	src, err := os.Open(sourcePath)
	if err != nil {
		return "", 0, fmt.Errorf("open source: %w", err)
	}
	defer src.Close()
	tmp, err := os.CreateTemp(filepath.Dir(target), ".ingest-*")
	if err != nil {
		return "", 0, fmt.Errorf("create temp file: %w", err)
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()
	hasher := sha256.New()
	written, err := io.Copy(io.MultiWriter(tmp, hasher), io.LimitReader(src, maxBytes+1))
	if err != nil {
		tmp.Close()
		return "", 0, fmt.Errorf("copy mzML: %w", err)
	}
	if written > maxBytes {
		tmp.Close()
		return "", 0, invalidf("mzML exceeds the maximum allowed size of %d bytes", maxBytes)
	}
	if written == 0 {
		tmp.Close()
		return "", 0, invalidf("mzML file is empty")
	}
	if err := tmp.Close(); err != nil {
		return "", 0, fmt.Errorf("close temp file: %w", err)
	}
	if err := os.Rename(tmpPath, target); err != nil {
		return "", 0, fmt.Errorf("store mzML: %w", err)
	}
	cleanup = false
	return hex.EncodeToString(hasher.Sum(nil)), written, nil
}

func (m *Manager) ListSamples(projectID string) ([]*Sample, error) {
	if _, ok := m.store.GetProject(projectID); !ok {
		return nil, notFoundf("project %q not found", projectID)
	}
	list := m.store.ListSamples(projectID)
	out := make([]*Sample, 0, len(list))
	for _, sample := range list {
		out = append(out, cloneSample(sample))
	}
	return out, nil
}

func (m *Manager) GetSample(projectID, sampleID string) (*Sample, error) {
	if _, ok := m.store.GetProject(projectID); !ok {
		return nil, notFoundf("project %q not found", projectID)
	}
	sample, ok := m.store.GetSample(projectID, sampleID)
	if !ok {
		return nil, notFoundf("sample %q not found", sampleID)
	}
	return cloneSample(sample), nil
}

func (m *Manager) DeleteSample(projectID, sampleID string) error {
	m.sampleMu.Lock()
	defer m.sampleMu.Unlock()
	if _, ok := m.store.GetProject(projectID); !ok {
		return notFoundf("project %q not found", projectID)
	}
	sample, ok := m.store.GetSample(projectID, sampleID)
	if !ok {
		return notFoundf("sample %q not found", sampleID)
	}
	// Remove the managed mzML copy first. Only files inside this project's
	// mzml directory are ever removed.
	projectDir := m.ProjectDir(projectID)
	mzmlRoot, _ := filepath.Abs(filepath.Join(projectDir, "mzml"))
	if real, err := filepath.EvalSymlinks(mzmlRoot); err == nil {
		mzmlRoot = real
	}
	if abs, err := filepath.Abs(sample.MzMLPath); err == nil {
		if real, err := filepath.EvalSymlinks(abs); err == nil {
			abs = real
		}
		if withinRoot(mzmlRoot, abs) {
			if err := os.Remove(abs); err != nil && !os.IsNotExist(err) {
				return fmt.Errorf("remove mzML file: %w", err)
			}
		}
	}
	if err := m.store.DeleteSample(projectID, sample.SampleID); err != nil {
		return err
	}
	if project, ok := m.store.GetProject(projectID); ok && project.ReferenceSample == sample.SampleID {
		project.ReferenceSample = ""
		project.UpdatedAt = now()
		_ = m.store.UpdateProject(project)
	}
	return nil
}
