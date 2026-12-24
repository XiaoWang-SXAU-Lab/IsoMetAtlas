package jobs

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

const reviewPackSchemaVersion = "1.0"

type reviewPackEntry struct {
	Name string
	Data []byte
}

type reviewPackFile struct {
	Name   string `json:"name"`
	Bytes  int    `json:"bytes"`
	SHA256 string `json:"sha256"`
}

type reviewPackManifest struct {
	SchemaVersion string           `json:"schema_version"`
	RunID         string           `json:"run_id"`
	RunStatus     string           `json:"run_status"`
	ExecutionMode string           `json:"execution_mode"`
	ProjectID     string           `json:"project_id"`
	ProjectName   string           `json:"project_name,omitempty"`
	Polarity      string           `json:"polarity,omitempty"`
	CreatedAt     string           `json:"created_at,omitempty"`
	FinishedAt    string           `json:"finished_at,omitempty"`
	Files         []reviewPackFile `json:"files"`
	Boundaries    []string         `json:"boundaries"`
}

func sha256HexBytes(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func reviewPackJSON(name string, value any) (reviewPackEntry, error) {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return reviewPackEntry{}, fmt.Errorf("marshal %s: %w", name, err)
	}
	return reviewPackEntry{Name: name, Data: append(data, '\n')}, nil
}

func reviewPackTrimFeatures(raw map[string]any) map[string]any {
	out := map[string]any{}
	for _, key := range []string{"run_id", "polarity", "available", "reason", "summary", "artifacts", "warnings"} {
		if value, ok := raw[key]; ok {
			out[key] = value
		}
	}
	return out
}

func reviewPackTrimPairing(raw map[string]any) map[string]any {
	out := map[string]any{}
	for _, key := range []string{"run_id", "polarity", "available", "reason", "mirror_available", "counts", "isotope_summary", "mirror_summary", "warnings"} {
		if value, ok := raw[key]; ok {
			out[key] = value
		}
	}
	return out
}

func reviewPackReviewsCSV(reviews []*LibraryReview) ([]byte, error) {
	var buffer bytes.Buffer
	writer := csv.NewWriter(&buffer)
	header := []string{
		"run_id", "polarity", "candidate_key", "candidate_type", "feature_index",
		"library_spectrum_id", "compound_id", "compound_name", "adduct", "decision",
		"reviewer", "note", "updated_at",
	}
	if err := writer.Write(header); err != nil {
		return nil, err
	}
	for _, review := range reviews {
		if err := writer.Write([]string{
			review.RunID, review.Polarity, review.CandidateKey, review.CandidateType,
			strconv.Itoa(review.FeatureIndex), review.LibrarySpectrumID, review.CompoundID,
			review.CompoundName, review.Adduct, review.Decision, review.Reviewer,
			review.Note, review.UpdatedAt,
		}); err != nil {
			return nil, err
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}

func reviewPackCurationSummary(reviews []*LibraryReview) map[string]any {
	byDecision := map[string]int{"accepted": 0, "rejected": 0, "deferred": 0}
	byType := map[string]int{"spectrum": 0, "compound": 0}
	byPolarity := map[string]map[string]int{}
	for _, review := range reviews {
		decision := strings.ToLower(strings.TrimSpace(review.Decision))
		byDecision[decision]++
		byType[review.CandidateType]++
		if byPolarity[review.Polarity] == nil {
			byPolarity[review.Polarity] = map[string]int{"accepted": 0, "rejected": 0, "deferred": 0}
		}
		byPolarity[review.Polarity][decision]++
	}
	return map[string]any{
		"total": len(reviews), "by_decision": byDecision,
		"by_type": byType, "by_polarity": byPolarity,
	}
}

func reviewPackSummaryMarkdown(run *Run, project *Project, workflow *WorkflowView, results map[string]any, qc map[string]any, featuresByPol, pairingByPol map[string]any, reviews []*LibraryReview, polarities []string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# IsoMetAtlas review pack — run %s\n\n", run.ID)
	if project != nil {
		fmt.Fprintf(&b, "- Project: %s (%s)\n", project.Name, project.ID)
	} else {
		fmt.Fprintf(&b, "- Project: %s\n", run.ProjectID)
	}
	fmt.Fprintf(&b, "- Run status: %s\n", run.Status)
	fmt.Fprintf(&b, "- Polarity: %s\n", run.Config.Polarity)
	fmt.Fprintf(&b, "- Created: %s\n", run.CreatedAt)
	if run.FinishedAt != "" {
		fmt.Fprintf(&b, "- Finished: %s\n", run.FinishedAt)
	}
	if run.ReferenceSample != "" {
		fmt.Fprintf(&b, "- Reference sample: %s\n", run.ReferenceSample)
	}
	b.WriteString("\n## Workflow\n\n")
	if workflow == nil {
		b.WriteString("Legacy auto-run (no gated workflow state).\n")
	} else {
		fmt.Fprintf(&b, "- Revision: %d\n- Workflow status: %s\n- Current step: %s\n", workflow.Revision, workflow.Status, workflow.CurrentStep)
		if workflow.ParentRunID != "" {
			fmt.Fprintf(&b, "- Parent run: %s\n", workflow.ParentRunID)
		}
		b.WriteString("\n| Step | State | Reviewer | Reviewed at | Output hash |\n|---|---|---|---|---|\n")
		for _, step := range workflow.Steps {
			fmt.Fprintf(&b, "| %d. %s | %s | %s | %s | %s |\n",
				step.Position, step.Title, step.State, step.Reviewer, step.ReviewedAt, step.OutputHash)
		}
	}
	b.WriteString("\n## Evidence summaries\n")
	for _, pol := range polarities {
		fmt.Fprintf(&b, "\n### %s\n", pol)
		if raw, ok := featuresByPol[pol].(map[string]any); ok {
			if available, _ := raw["available"].(bool); available {
				if summary, ok := raw["summary"].(FeatureExplorerSummary); ok {
					fmt.Fprintf(&b, "- Consensus features: %d\n", summary.TotalFeatures)
					fmt.Fprintf(&b, "- Features with MS2 evidence: %d · library spectrum candidates: %d · compound candidates: %d\n",
						summary.WithMS2, summary.WithSpectrumCandidates, summary.WithCompoundCandidates)
					fmt.Fprintf(&b, "- Features with isotope pair evidence: %d (clean %d) · mirror supported: %d\n",
						summary.WithPair, summary.CleanPair, summary.WithMirrorSupported)
					fmt.Fprintf(&b, "- Features with network edges: %d (in components %d) · curated: %d (accepted %d)\n",
						summary.WithNetworkEdge, summary.InComponent, summary.WithCuration, summary.CuratedAccepted)
				}
			} else if reason, _ := raw["reason"].(string); reason != "" {
				fmt.Fprintf(&b, "- Feature explorer unavailable: %s\n", reason)
			}
		}
		if raw, ok := pairingByPol[pol].(map[string]any); ok {
			if available, _ := raw["available"].(bool); available {
				if counts, ok := raw["counts"].(map[string]any); ok {
					fmt.Fprintf(&b, "- Isotope pair rows: %v\n", counts["pairs_total"])
					if evidence, ok := counts["evidence_class"].(map[string]int); ok {
						fmt.Fprintf(&b, "- Pair evidence classes: clean %d · candidate %d\n", evidence["clean"], evidence["candidate"])
					}
					if mirror, ok := counts["mirror_status"].(map[string]int); ok {
						fmt.Fprintf(&b, "- Mirror statuses: supported %d · supported_ambiguous %d · supported_hypothesis_ambiguous %d · weak %d · rejected %d · no_ms2 %d\n",
							mirror["supported"], mirror["supported_ambiguous"], mirror["supported_hypothesis_ambiguous"],
							mirror["weak"], mirror["rejected"], mirror["no_ms2"])
					}
				}
			} else if reason, _ := raw["reason"].(string); reason != "" {
				fmt.Fprintf(&b, "- Pairing evidence unavailable: %s\n", reason)
			}
		}
	}
	b.WriteString("\n## QC and results\n\n")
	if qcAvailable, _ := qc["available"].(bool); qcAvailable {
		b.WriteString("- QC assessment artifact is present (qc.json).\n")
	} else {
		b.WriteString("- QC assessment is not available.\n")
	}
	if filtered, ok := qc["filtered"].(map[string]any); ok && len(filtered) > 0 {
		keys := sortedKeys(filtered)
		for _, pol := range keys {
			if item, ok := filtered[pol].(map[string]any); ok {
				fmt.Fprintf(&b, "- QC filter applied (%s): preset %v\n", pol, item["preset"])
			}
		}
	} else {
		b.WriteString("- QC filter: full / not applied.\n")
	}
	if results != nil {
		b.WriteString("- Run results summary is in results.json.\n")
	}
	counts := reviewPackCurationSummary(reviews)
	byDecision := counts["by_decision"].(map[string]int)
	fmt.Fprintf(&b, "\n## Curation\n\n- Total reviews: %d (accepted %d · rejected %d · deferred %d)\n",
		len(reviews), byDecision["accepted"], byDecision["rejected"], byDecision["deferred"])
	b.WriteString("\n## Boundaries\n\n")
	b.WriteString("- This is a deterministic audit/review pack built from persisted run artifacts and workflow state; no wall-clock timestamp or generative AI text is generated.\n")
	b.WriteString("- Library matches, isotope pairs, mirror support, network relations and filtered features are candidate evidence, not identities, calibrated FDR or library-admission validation.\n")
	b.WriteString("- Original unfiltered consensus, filtered views, curation decisions and workflow approvals remain the source of truth; this zip is a snapshot for review.\n")
	return b.String()
}

// BuildReviewPack builds a deterministic ZIP review pack for one run. Repeated
// calls with unchanged persisted state return byte-identical ZIP content.
func (m *Manager) BuildReviewPack(runID string) (string, []byte, error) {
	run, ok := m.store.GetRun(runID)
	if !ok {
		return "", nil, notFoundf("run %q not found", runID)
	}
	var project *Project
	if value, ok := m.store.GetProject(run.ProjectID); ok {
		project = value
	}
	executionMode := "legacy"
	var workflow *WorkflowView
	events := []*WorkflowEvent{}
	if _, gated := m.store.GetWorkflowRun(runID); gated {
		view, err := m.GetWorkflow(runID)
		if err != nil {
			return "", nil, err
		}
		workflow = view
		executionMode = "gated"
		events = m.store.ListWorkflowEvents(runID)
	}
	jobs := m.store.ListJobs("", runID)
	sort.SliceStable(jobs, func(i, j int) bool {
		if jobs[i].CreatedAt != jobs[j].CreatedAt {
			return jobs[i].CreatedAt < jobs[j].CreatedAt
		}
		return jobs[i].ID < jobs[j].ID
	})
	reviews := m.store.ListLibraryReviews(runID, "")
	sort.SliceStable(reviews, func(i, j int) bool {
		if reviews[i].Polarity != reviews[j].Polarity {
			return reviews[i].Polarity < reviews[j].Polarity
		}
		if reviews[i].CandidateType != reviews[j].CandidateType {
			return reviews[i].CandidateType < reviews[j].CandidateType
		}
		if reviews[i].CandidateKey != reviews[j].CandidateKey {
			return reviews[i].CandidateKey < reviews[j].CandidateKey
		}
		return reviews[i].UpdatedAt < reviews[j].UpdatedAt
	})
	releases := make([]*LibraryRelease, 0)
	for _, release := range m.store.ListLibraryReleases() {
		for _, sourceRunID := range release.SourceRunIDs {
			if sourceRunID == runID {
				releases = append(releases, release)
				break
			}
		}
	}
	sort.SliceStable(releases, func(i, j int) bool {
		if releases[i].CreatedAt != releases[j].CreatedAt {
			return releases[i].CreatedAt < releases[j].CreatedAt
		}
		return releases[i].ID < releases[j].ID
	})
	results, err := m.RunResults(runID)
	if err != nil {
		return "", nil, err
	}
	qc, err := m.GetQCAssessment(runID)
	if err != nil {
		return "", nil, err
	}
	polarities := runPolarities(run)
	if len(polarities) == 0 {
		if manifest, manifestErr := readPipelineManifest(run.ManifestPath); manifestErr == nil {
			polarities = manifestPolarities(manifest)
		}
	}
	if len(polarities) == 0 && run.Config.Polarity != "" && run.Config.Polarity != "both" {
		polarities = []string{run.Config.Polarity}
	}
	featuresByPol := map[string]any{}
	pairingByPol := map[string]any{}
	for _, pol := range polarities {
		features, featureErr := m.RunFeatureExplorer(runID, FeatureExplorerFilter{Polarity: pol, Limit: 1})
		if featureErr != nil {
			featuresByPol[pol] = map[string]any{"run_id": runID, "polarity": pol, "available": false, "error": featureErr.Error()}
		} else {
			featuresByPol[pol] = reviewPackTrimFeatures(features)
		}
		pairing, pairingErr := m.RunPairing(runID, PairingFilter{Polarity: pol, Limit: 1})
		if pairingErr != nil {
			pairingByPol[pol] = map[string]any{"run_id": runID, "polarity": pol, "available": false, "error": pairingErr.Error()}
		} else {
			pairingByPol[pol] = reviewPackTrimPairing(pairing)
		}
	}

	entries := map[string][]byte{}
	addJSON := func(name string, value any) error {
		entry, err := reviewPackJSON(name, value)
		if err != nil {
			return err
		}
		entries[entry.Name] = entry.Data
		return nil
	}
	readme := "IsoMetAtlas deterministic review pack\n" +
		"=====================================\n\n" +
		"Files:\n" +
		"- manifest.json: schema, run identity, file sizes/SHA-256 and boundaries\n" +
		"- checksums.sha256: SHA-256 of every content file in this pack\n" +
		"- summary.md: deterministic human-readable summary (no AI-generated text)\n" +
		"- run.json: persisted run + project metadata\n" +
		"- workflow.json: gated workflow steps/approvals/hashes/events (or legacy marker)\n" +
		"- jobs.json: child job records with requests, commands, artifacts and exit codes\n" +
		"- results.json: summary artifacts (feature/consensus/association/isotope/mirror/network)\n" +
		"- qc.json: QC assessment and applied QC filter summaries\n" +
		"- features-summary.json: Feature Explorer summary/artifacts/warnings per polarity\n" +
		"- pairing-summary.json: isotope pair + MS2 mirror counts per polarity\n" +
		"- curation-reviews.csv: all persisted curation reviews for this run\n" +
		"- curation-summary.json: review counts by decision/type/polarity\n" +
		"- library-releases.json: releases referencing this run, if any\n\n" +
		"Boundaries: candidate evidence only; not identity, calibrated FDR or library-admission validation.\n" +
		"Determinism: ZIP entry order, names, modes and timestamps are fixed; JSON keys are sorted by encoding/json.\n"
	entries["README.txt"] = []byte(readme)
	if err := addJSON("run.json", map[string]any{"run": run, "project": project}); err != nil {
		return "", nil, err
	}
	if err := addJSON("workflow.json", map[string]any{"execution_mode": executionMode, "workflow": workflow, "events": events}); err != nil {
		return "", nil, err
	}
	if err := addJSON("jobs.json", map[string]any{"run_id": runID, "jobs": jobs}); err != nil {
		return "", nil, err
	}
	if err := addJSON("results.json", results); err != nil {
		return "", nil, err
	}
	if err := addJSON("qc.json", qc); err != nil {
		return "", nil, err
	}
	if err := addJSON("features-summary.json", map[string]any{"run_id": runID, "polarities": featuresByPol}); err != nil {
		return "", nil, err
	}
	if err := addJSON("pairing-summary.json", map[string]any{"run_id": runID, "polarities": pairingByPol}); err != nil {
		return "", nil, err
	}
	reviewCSV, err := reviewPackReviewsCSV(reviews)
	if err != nil {
		return "", nil, err
	}
	entries["curation-reviews.csv"] = reviewCSV
	if err := addJSON("curation-summary.json", reviewPackCurationSummary(reviews)); err != nil {
		return "", nil, err
	}
	if err := addJSON("library-releases.json", map[string]any{"run_id": runID, "releases": releases}); err != nil {
		return "", nil, err
	}
	entries["summary.md"] = []byte(reviewPackSummaryMarkdown(run, project, workflow, results, qc, featuresByPol, pairingByPol, reviews, polarities))

	names := make([]string, 0, len(entries))
	for name := range entries {
		names = append(names, name)
	}
	sort.Strings(names)
	fileList := make([]reviewPackFile, 0, len(names)+1)
	var checksumBuilder strings.Builder
	for _, name := range names {
		data := entries[name]
		digest := sha256HexBytes(data)
		fileList = append(fileList, reviewPackFile{Name: name, Bytes: len(data), SHA256: digest})
		fmt.Fprintf(&checksumBuilder, "%s  %s\n", digest, name)
	}
	checksumBytes := []byte(checksumBuilder.String())
	fileList = append(fileList, reviewPackFile{Name: "checksums.sha256", Bytes: len(checksumBytes), SHA256: sha256HexBytes(checksumBytes)})
	sort.SliceStable(fileList, func(i, j int) bool { return fileList[i].Name < fileList[j].Name })
	entries["checksums.sha256"] = checksumBytes
	manifest := reviewPackManifest{
		SchemaVersion: reviewPackSchemaVersion, RunID: run.ID, RunStatus: string(run.Status),
		ExecutionMode: executionMode, ProjectID: run.ProjectID, Polarity: run.Config.Polarity,
		CreatedAt: run.CreatedAt, FinishedAt: run.FinishedAt, Files: fileList,
		Boundaries: []string{
			"Candidate evidence only; not identity, calibrated FDR or library-admission validation.",
			"ZIP entries use fixed timestamps/order; no generated-at wall clock is included.",
			"Original run artifacts remain the source of truth.",
		},
	}
	if project != nil {
		manifest.ProjectName = project.Name
	}
	manifestData, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return "", nil, err
	}
	entries["manifest.json"] = append(manifestData, '\n')

	zipNames := make([]string, 0, len(entries))
	for name := range entries {
		zipNames = append(zipNames, name)
	}
	sort.Strings(zipNames)
	var buffer bytes.Buffer
	archive := zip.NewWriter(&buffer)
	fixedTime := time.Date(1980, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, name := range zipNames {
		header := &zip.FileHeader{Name: name, Method: zip.Deflate, Modified: fixedTime}
		header.SetMode(0o644)
		writer, err := archive.CreateHeader(header)
		if err != nil {
			return "", nil, err
		}
		if _, err := writer.Write(entries[name]); err != nil {
			return "", nil, err
		}
	}
	if err := archive.Close(); err != nil {
		return "", nil, err
	}
	return fmt.Sprintf("isometatlas-review-pack-%s.zip", run.ID), buffer.Bytes(), nil
}
