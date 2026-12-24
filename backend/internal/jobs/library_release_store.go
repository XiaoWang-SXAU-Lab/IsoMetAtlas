package jobs

import (
	"encoding/json"
	"fmt"
)

// LibraryRelease is an immutable versioned snapshot of accepted library
// evidence materialised as TSV entries plus an RT model and hashed manifest.
type LibraryRelease struct {
	ID                   string   `json:"id"`
	Version              string   `json:"version"`
	Name                 string   `json:"name"`
	CreatedAt            string   `json:"created_at"`
	CreatedBy            string   `json:"created_by"`
	Directory            string   `json:"directory"`
	ManifestPath         string   `json:"manifest_path"`
	EntriesPath          string   `json:"entries_path"`
	EntriesSHA256        string   `json:"entries_sha256"`
	RTModelPath          string   `json:"rt_model_path"`
	RTModelSHA256        string   `json:"rt_model_sha256"`
	ManifestSHA256       string   `json:"manifest_sha256"`
	EntriesCount         int      `json:"entries_count"`
	SpectrumEntries      int      `json:"spectrum_entries"`
	CompoundEntries      int      `json:"compound_entries"`
	RunsCount            int      `json:"runs_count"`
	AcceptedReviews      int      `json:"accepted_reviews"`
	RTModelEntries       int      `json:"rt_model_entries"`
	SourceRunIDs         []string `json:"source_run_ids"`
	DownloadPath         string   `json:"download_path"`
	RTModelDownloadPath  string   `json:"rt_model_download_path"`
	ManifestDownloadPath string   `json:"manifest_download_path"`
}

const releaseColumns = `id, version, name, created_at, created_by, directory,
	manifest_path, entries_path, entries_sha256, rt_model_path, rt_model_sha256,
	manifest_sha256, entries_count, spectrum_entries, compound_entries,
	runs_count, accepted_reviews, rt_model_entries, source_run_ids_json`

func scanLibraryRelease(scanner interface{ Scan(...any) error }) (*LibraryRelease, error) {
	r := &LibraryRelease{}
	var runsJSON string
	if err := scanner.Scan(
		&r.ID, &r.Version, &r.Name, &r.CreatedAt, &r.CreatedBy, &r.Directory,
		&r.ManifestPath, &r.EntriesPath, &r.EntriesSHA256, &r.RTModelPath, &r.RTModelSHA256,
		&r.ManifestSHA256, &r.EntriesCount, &r.SpectrumEntries, &r.CompoundEntries,
		&r.RunsCount, &r.AcceptedReviews, &r.RTModelEntries, &runsJSON,
	); err != nil {
		return nil, err
	}
	if err := json.Unmarshal([]byte(runsJSON), &r.SourceRunIDs); err != nil || r.SourceRunIDs == nil {
		r.SourceRunIDs = []string{}
	}
	r.DownloadPath = fmt.Sprintf("/api/library-releases/%s/download", r.ID)
	r.RTModelDownloadPath = fmt.Sprintf("/api/library-releases/%s/rt-model", r.ID)
	r.ManifestDownloadPath = fmt.Sprintf("/api/library-releases/%s/manifest", r.ID)
	return r, nil
}

func (s *Store) SaveLibraryRelease(r *LibraryRelease) error {
	if r == nil || r.ID == "" || r.Version == "" {
		return fmt.Errorf("release id and version are required")
	}
	runsJSON := mustJSON(r.SourceRunIDs)
	if r.SourceRunIDs == nil {
		runsJSON = "[]"
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.exec(`
		INSERT INTO library_releases (
			id, version, name, created_at, created_by, directory,
			manifest_path, entries_path, entries_sha256, rt_model_path, rt_model_sha256,
			manifest_sha256, entries_count, spectrum_entries, compound_entries,
			runs_count, accepted_reviews, rt_model_entries, source_run_ids_json
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		r.ID, r.Version, r.Name, r.CreatedAt, r.CreatedBy, r.Directory,
		r.ManifestPath, r.EntriesPath, r.EntriesSHA256, r.RTModelPath, r.RTModelSHA256,
		r.ManifestSHA256, r.EntriesCount, r.SpectrumEntries, r.CompoundEntries,
		r.RunsCount, r.AcceptedReviews, r.RTModelEntries, runsJSON,
	)
	if err != nil {
		return fmt.Errorf("save library release: %w", err)
	}
	return nil
}

func (s *Store) GetLibraryRelease(id string) (*LibraryRelease, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	row := s.queryRow(`SELECT `+releaseColumns+` FROM library_releases WHERE id = ?`, id)
	r, err := scanLibraryRelease(row)
	if err != nil {
		return nil, false
	}
	return r, true
}

func (s *Store) GetLibraryReleaseByVersion(version string) (*LibraryRelease, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	row := s.queryRow(`SELECT `+releaseColumns+` FROM library_releases WHERE version = ?`, version)
	r, err := scanLibraryRelease(row)
	if err != nil {
		return nil, false
	}
	return r, true
}

func (s *Store) ListLibraryReleases() []*LibraryRelease {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, err := s.query(`SELECT ` + releaseColumns + ` FROM library_releases ORDER BY created_at DESC, id DESC`)
	if err != nil {
		return []*LibraryRelease{}
	}
	defer rows.Close()
	out := make([]*LibraryRelease, 0)
	for rows.Next() {
		r, err := scanLibraryRelease(rows)
		if err != nil {
			continue
		}
		out = append(out, r)
	}
	return out
}
