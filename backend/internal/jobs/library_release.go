package jobs

import (
	"encoding/csv"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

type LibraryReleaseInput struct {
	RunIDs                 []string `json:"run_ids"`
	Name                   string   `json:"name"`
	Version                string   `json:"version"`
	CreatedBy              string   `json:"created_by"`
	MinRTModelObservations int      `json:"min_rt_model_observations"`
}

type LibraryReleaseSource struct {
	RunID              string         `json:"run_id"`
	ProjectID          string         `json:"project_id"`
	ProjectName        string         `json:"project_name"`
	RunCreatedAt       string         `json:"run_created_at"`
	AcceptedReviews    int            `json:"accepted_reviews"`
	RejectedReviews    int            `json:"rejected_reviews"`
	DeferredReviews    int            `json:"deferred_reviews"`
	AcceptedByPolarity map[string]int `json:"accepted_by_polarity"`
}

type releaseInstance struct {
	review      *LibraryReview
	raw         map[string]string
	run         *Run
	projectName string
}

type releaseGroup struct {
	entryType         string
	polarity          string
	entryKey          string
	librarySpectrumID string
	compoundID        string
	adduct            string
	compoundName      string
	formula           string
	inchikey          string
	librarySource     string
	license           string
	statuses          map[string]struct{}
	tdcOutcomes       map[string]struct{}
	rtStatuses        map[string]struct{}
	flags             map[string]struct{}
	runIDs            map[string]struct{}
	reviewers         map[string]struct{}
	notes             map[string]struct{}
	queryMZs          []float64
	queryRTs          []float64
	rtByRun           map[string][]float64
	precursorErrors   []float64
	cosines           []float64
	matchedFractions  []float64
	fdrQValues        []float64
	acceptances       int
	rtModelSeconds    *float64
	rtModelTolerance  *float64
	rtModelN          int
}

var releaseEntryColumns = []string{
	"release_id", "release_version", "entry_type", "entry_key", "polarity",
	"compound_id", "compound_name", "library_spectrum_id", "adduct", "formula",
	"inchikey", "library_source", "license", "n_runs", "n_acceptances",
	"run_ids", "statuses", "tdc_outcomes", "rt_statuses", "query_mz_median",
	"query_rt_seconds_median", "query_rt_seconds_mad", "precursor_error_ppm_median",
	"cosine_median", "cosine_max", "matched_fraction_median", "fdr_qvalue_min",
	"rt_model_seconds", "rt_model_tolerance_seconds", "rt_model_n", "reviewers",
	"notes", "flags",
}

var releaseRTModelColumns = []string{
	"key_type", "key", "adduct", "polarity", "rt_model_seconds",
	"rt_tolerance_seconds", "rt_model_n", "rt_model_mad_seconds",
}

func validReleaseVersion(value string) bool {
	if len(value) == 0 || len(value) > 64 {
		return false
	}
	for i, r := range value {
		alnum := (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')
		if i == 0 && !alnum {
			return false
		}
		if !alnum && r != '.' && r != '_' && r != '-' {
			return false
		}
	}
	return true
}

func (m *Manager) ListLibraryReleaseSources() []LibraryReleaseSource {
	out := make([]LibraryReleaseSource, 0)
	for _, run := range m.store.ListRuns("") {
		if run.Status != StatusSucceeded {
			continue
		}
		source := LibraryReleaseSource{
			RunID: run.ID, ProjectID: run.ProjectID, RunCreatedAt: run.CreatedAt,
			AcceptedByPolarity: map[string]int{},
		}
		if project, ok := m.store.GetProject(run.ProjectID); ok {
			source.ProjectName = project.Name
		}
		for _, review := range m.store.ListLibraryReviews(run.ID, "") {
			switch review.Decision {
			case "accepted":
				source.AcceptedReviews++
				source.AcceptedByPolarity[review.Polarity]++
			case "rejected":
				source.RejectedReviews++
			case "deferred":
				source.DeferredReviews++
			}
		}
		if source.AcceptedReviews > 0 {
			out = append(out, source)
		}
	}
	return out
}

func (m *Manager) GetLibraryRelease(id string) (*LibraryRelease, error) {
	release, ok := m.store.GetLibraryRelease(strings.TrimSpace(id))
	if !ok {
		return nil, notFoundf("library release %q not found", id)
	}
	return release, nil
}

func (m *Manager) ListLibraryReleases() []*LibraryRelease {
	return m.store.ListLibraryReleases()
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func uniqueSorted(values []string) []string {
	seen := map[string]struct{}{}
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" {
			seen[value] = struct{}{}
		}
	}
	out := make([]string, 0, len(seen))
	for value := range seen {
		out = append(out, value)
	}
	sort.Strings(out)
	return out
}

func joinSet(values map[string]struct{}, sep string) string {
	return strings.Join(sortedKeys(values), sep)
}

func median(values []float64) (float64, bool) {
	if len(values) == 0 {
		return 0, false
	}
	ordered := append([]float64(nil), values...)
	sort.Float64s(ordered)
	mid := len(ordered) / 2
	if len(ordered)%2 == 1 {
		return ordered[mid], true
	}
	return (ordered[mid-1] + ordered[mid]) / 2, true
}

func medianAbsDev(values []float64, center float64) (float64, bool) {
	if len(values) == 0 {
		return 0, false
	}
	deviation := make([]float64, 0, len(values))
	for _, value := range values {
		deviation = append(deviation, math.Abs(value-center))
	}
	return median(deviation)
}

func parseReleaseFloat(value string) (float64, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0, false
	}
	parsed, err := strconv.ParseFloat(value, 64)
	if err != nil || math.IsNaN(parsed) || math.IsInf(parsed, 0) {
		return 0, false
	}
	return parsed, true
}

func fmtFloat(value float64, ok bool) string {
	if !ok {
		return ""
	}
	return strconv.FormatFloat(value, 'g', -1, 64)
}

func fmtFloatPtr(value *float64) string {
	if value == nil {
		return ""
	}
	return strconv.FormatFloat(*value, 'g', -1, 64)
}

func addReleaseValue(group *releaseGroup, target *string, value string) {
	value = strings.TrimSpace(value)
	if value == "" {
		return
	}
	if *target == "" {
		*target = value
	} else if *target != value && (target == &group.librarySource || target == &group.license) {
		existing := strings.Split(*target, "; ")
		for _, part := range existing {
			if part == value {
				return
			}
		}
		*target = *target + "; " + value
	}
}

func addInstanceToGroup(groups map[string]*releaseGroup, inst *releaseInstance) {
	review := inst.review
	raw := inst.raw
	ctype := review.CandidateType
	pol := review.Polarity
	if raw == nil {
		raw = map[string]string{}
	}
	spectrumID := strings.TrimSpace(raw["library_spectrum_id"])
	if spectrumID == "" {
		spectrumID = review.LibrarySpectrumID
	}
	compoundID := strings.TrimSpace(raw["compound_id"])
	if compoundID == "" {
		compoundID = strings.TrimSpace(raw["library_compound_id"])
	}
	if compoundID == "" {
		compoundID = review.CompoundID
	}
	adduct := strings.TrimSpace(raw["library_adduct"])
	if adduct == "" {
		adduct = strings.TrimSpace(raw["adduct"])
	}
	if adduct == "" {
		adduct = review.Adduct
	}
	var key string
	if ctype == "compound" {
		key = fmt.Sprintf("compound:%s:%s:%s", pol, compoundID, adduct)
	} else {
		key = fmt.Sprintf("spectrum:%s:%s", pol, spectrumID)
	}
	group, ok := groups[key]
	if !ok {
		group = &releaseGroup{
			entryType: ctype, polarity: pol, entryKey: key,
			librarySpectrumID: spectrumID, compoundID: compoundID, adduct: adduct,
			statuses: map[string]struct{}{}, tdcOutcomes: map[string]struct{}{},
			rtStatuses: map[string]struct{}{}, flags: map[string]struct{}{},
			runIDs: map[string]struct{}{}, reviewers: map[string]struct{}{},
			notes: map[string]struct{}{}, rtByRun: map[string][]float64{},
		}
		groups[key] = group
	}
	if group.librarySpectrumID == "" {
		group.librarySpectrumID = spectrumID
	}
	if group.compoundID == "" {
		group.compoundID = compoundID
	}
	if group.adduct == "" {
		group.adduct = adduct
	}
	compoundName := strings.TrimSpace(raw["compound_name"])
	if compoundName == "" {
		compoundName = review.CompoundName
	}
	if group.compoundName == "" {
		group.compoundName = compoundName
	}
	if group.formula == "" {
		group.formula = strings.TrimSpace(raw["formula"])
	}
	if group.inchikey == "" {
		group.inchikey = strings.TrimSpace(raw["inchikey"])
	}
	libSource := strings.TrimSpace(raw["library_source"])
	if libSource == "" {
		libSource = strings.TrimSpace(raw["source"])
	}
	if libSource != "" {
		addReleaseValue(group, &group.librarySource, libSource)
	}
	license := strings.TrimSpace(raw["library_license"])
	if license == "" {
		license = strings.TrimSpace(raw["license"])
	}
	if license != "" {
		addReleaseValue(group, &group.license, license)
	}

	group.acceptances++
	group.runIDs[inst.run.ID] = struct{}{}
	reviewer := strings.TrimSpace(review.Reviewer)
	if reviewer == "" {
		reviewer = "local"
	}
	group.reviewers[reviewer] = struct{}{}
	if note := strings.TrimSpace(review.Note); note != "" {
		note = strings.Join(strings.Fields(note), " ")
		group.notes[fmt.Sprintf("%s/%s: %s", inst.run.ID, reviewer, note)] = struct{}{}
	}
	if len(raw) == 0 {
		group.flags["candidate_row_missing"] = struct{}{}
	} else {
		for _, flag := range strings.Split(raw["flags"], ";") {
			flag = strings.TrimSpace(flag)
			if flag != "" {
				group.flags[flag] = struct{}{}
			}
		}
	}
	status := strings.TrimSpace(raw["status"])
	if status == "" {
		if ctype == "compound" {
			status = "ms1_exact_mass"
		} else {
			status = "unknown"
		}
	}
	group.statuses[status] = struct{}{}
	if outcome := strings.TrimSpace(raw["tdc_outcome"]); outcome != "" {
		group.tdcOutcomes[outcome] = struct{}{}
	}
	rtStatus := strings.TrimSpace(raw["rt_status"])
	if rtStatus == "" {
		rtStatus = "no_rt_model"
	}
	group.rtStatuses[rtStatus] = struct{}{}

	if mz, ok := parseReleaseFloat(raw["query_mz"]); ok {
		group.queryMZs = append(group.queryMZs, mz)
	}
	if rt, ok := parseReleaseFloat(raw["query_rt_seconds"]); ok {
		group.queryRTs = append(group.queryRTs, rt)
		group.rtByRun[inst.run.ID] = append(group.rtByRun[inst.run.ID], rt)
	}
	if value, ok := parseReleaseFloat(raw["precursor_error_ppm"]); ok {
		group.precursorErrors = append(group.precursorErrors, value)
	}
	if value, ok := parseReleaseFloat(raw["cosine"]); ok {
		group.cosines = append(group.cosines, value)
	}
	if value, ok := parseReleaseFloat(raw["matched_fraction"]); ok {
		group.matchedFractions = append(group.matchedFractions, value)
	}
	if value, ok := parseReleaseFloat(raw["fdr_qvalue"]); ok {
		group.fdrQValues = append(group.fdrQValues, value)
	}
}

func minSlice(values []float64) (float64, bool) {
	if len(values) == 0 {
		return 0, false
	}
	minimum := values[0]
	for _, value := range values[1:] {
		if value < minimum {
			minimum = value
		}
	}
	return minimum, true
}

func maxSlice(values []float64) (float64, bool) {
	if len(values) == 0 {
		return 0, false
	}
	maximum := values[0]
	for _, value := range values[1:] {
		if value > maximum {
			maximum = value
		}
	}
	return maximum, true
}

// CreateLibraryRelease merges accepted library candidates across one or more
// runs into an immutable, versioned release directory (TSV entries, RT model
// TSV and hashed JSON manifest). The release record is stored in SQLite or
// PostgreSQL; files always live under the local data directory.
func (m *Manager) CreateLibraryRelease(input LibraryReleaseInput) (*LibraryRelease, error) {
	m.releaseMu.Lock()
	defer m.releaseMu.Unlock()

	name := strings.TrimSpace(input.Name)
	if utf8.RuneCountInString(name) > 120 {
		return nil, invalidf("name is too long (max 120 characters)")
	}
	createdBy := strings.TrimSpace(input.CreatedBy)
	if createdBy == "" {
		createdBy = "local"
	}
	if utf8.RuneCountInString(createdBy) > 100 {
		return nil, invalidf("created_by is too long (max 100 characters)")
	}
	minRTObs := input.MinRTModelObservations
	if minRTObs == 0 {
		minRTObs = 2
	}
	if minRTObs < 1 || minRTObs > 100 {
		return nil, invalidf("min_rt_model_observations must be between 1 and 100")
	}
	version := strings.TrimSpace(input.Version)
	if version != "" {
		if !validReleaseVersion(version) {
			return nil, invalidf("version must match [A-Za-z0-9][A-Za-z0-9._-]{0,63}")
		}
		if _, exists := m.store.GetLibraryReleaseByVersion(version); exists {
			return nil, conflictf("library release version %q already exists", version)
		}
	} else {
		for i := 1; ; i++ {
			candidate := fmt.Sprintf("v%d", i)
			if _, exists := m.store.GetLibraryReleaseByVersion(candidate); !exists {
				version = candidate
				break
			}
		}
	}
	if name == "" {
		name = "IsoMetAtlas library release " + version
	}

	strictRuns := len(input.RunIDs) > 0
	runIDSet := map[string]struct{}{}
	for _, id := range input.RunIDs {
		id = strings.TrimSpace(id)
		if id != "" {
			runIDSet[id] = struct{}{}
		}
	}
	runIDs := sortedKeys(runIDSet)
	if len(runIDs) == 0 {
		for _, source := range m.LibraryReleaseSourcesForRuns() {
			runIDs = append(runIDs, source)
		}
		sort.Strings(runIDs)
	}
	if len(runIDs) == 0 {
		return nil, invalidf("no accepted library candidates are available to release")
	}

	instances := make([]*releaseInstance, 0)
	contributingRunIDs := make([]string, 0)
	runSummaries := make([]map[string]any, 0)
	for _, runID := range runIDs {
		run, ok := m.store.GetRun(runID)
		if !ok {
			return nil, notFoundf("run %q not found", runID)
		}
		if run.Status != StatusSucceeded {
			return nil, conflictf("run %s is %s; library release requires succeeded runs", run.ID, run.Status)
		}
		reviews := m.store.ListLibraryReviews(runID, "")
		acceptedByPolarity := map[string][]*LibraryReview{}
		for _, review := range reviews {
			if review.Decision == "accepted" {
				acceptedByPolarity[review.Polarity] = append(acceptedByPolarity[review.Polarity], review)
			}
		}
		if len(acceptedByPolarity) == 0 {
			if strictRuns {
				return nil, invalidf("run %s has no accepted library candidates", run.ID)
			}
			continue
		}
		runCount := 0
		for _, polarity := range sortedKeys(acceptedByPolarity) {
			candidateMaps := map[string]map[string]map[string]string{}
			if job, found := m.latestLibraryJob(runID, polarity); found {
				outDir, _ := stringParam(job.Request, "out_dir", false, "")
				for _, spec := range []struct{ ctype, file string }{
					{"spectrum", "library-candidates.csv"},
					{"compound", "library-compounds-candidates.csv"},
				} {
					_, rows, err := readCSVMap(filepath.Join(outDir, spec.file))
					if err != nil {
						continue
					}
					byKey := map[string]map[string]string{}
					for _, row := range rows {
						byKey[candidateKeyFromRow(row, spec.ctype)] = row
					}
					candidateMaps[spec.ctype] = byKey
				}
			}
			for _, review := range acceptedByPolarity[polarity] {
				var raw map[string]string
				if byType := candidateMaps[review.CandidateType]; byType != nil {
					raw = byType[review.CandidateKey]
				}
				projectName := ""
				if project, ok := m.store.GetProject(run.ProjectID); ok {
					projectName = project.Name
				}
				instances = append(instances, &releaseInstance{
					review: review, raw: raw, run: run, projectName: projectName,
				})
				runCount++
			}
		}
		if runCount > 0 {
			contributingRunIDs = append(contributingRunIDs, run.ID)
			runSummaries = append(runSummaries, map[string]any{
				"run_id":     run.ID,
				"project_id": run.ProjectID,
				"project_name": func() string {
					if p, ok := m.store.GetProject(run.ProjectID); ok {
						return p.Name
					}
					return ""
				}(),
				"accepted_reviews": runCount,
			})
		}
	}
	if len(instances) == 0 {
		return nil, invalidf("no accepted library candidates are available to release")
	}
	sort.Strings(contributingRunIDs)

	groups := map[string]*releaseGroup{}
	for _, inst := range instances {
		addInstanceToGroup(groups, inst)
	}
	groupKeys := sortedKeys(groups)
	type modelOut struct {
		keyType, key, adduct, polarity string
		seconds, tolerance, mad        float64
		n                              int
	}
	modelOuts := make([]modelOut, 0)
	spectrumCount := 0
	compoundCount := 0
	for _, key := range groupKeys {
		group := groups[key]
		if group.entryType == "compound" {
			compoundCount++
		} else {
			spectrumCount++
		}
		if len(group.rtByRun) >= minRTObs {
			perRun := make([]float64, 0, len(group.rtByRun))
			for _, runID := range sortedKeys(group.rtByRun) {
				if center, ok := median(group.rtByRun[runID]); ok {
					perRun = append(perRun, center)
				}
			}
			if len(perRun) >= minRTObs {
				rtCenter, ok := median(perRun)
				if ok {
					mad, _ := medianAbsDev(perRun, rtCenter)
					tolerance := math.Max(30.0, 3.0*1.4826*mad)
					group.rtModelSeconds = &rtCenter
					group.rtModelTolerance = &tolerance
					group.rtModelN = len(perRun)
					keyType, modelKey := "library_spectrum_id", group.librarySpectrumID
					if group.entryType == "compound" {
						keyType, modelKey = "compound_id", group.compoundID
					}
					modelOuts = append(modelOuts, modelOut{
						keyType: keyType, key: modelKey, adduct: group.adduct,
						polarity: group.polarity, seconds: rtCenter,
						tolerance: tolerance, mad: mad, n: len(perRun),
					})
				}
			}
		}
	}
	sort.Slice(modelOuts, func(i, j int) bool {
		a, b := modelOuts[i], modelOuts[j]
		if a.keyType != b.keyType {
			return a.keyType < b.keyType
		}
		if a.polarity != b.polarity {
			return a.polarity < b.polarity
		}
		if a.key != b.key {
			return a.key < b.key
		}
		return a.adduct < b.adduct
	})
	now := time.Now().UTC()
	createdAt := now.Format(time.RFC3339)
	releaseID := "rel-" + now.Format("20060102-150405") + "-" + randomHex(3)
	releaseDir := filepath.Join(m.cfg.DataDir, "library-releases", releaseID)
	if err := os.MkdirAll(filepath.Dir(releaseDir), 0o755); err != nil {
		return nil, fmt.Errorf("create release parent directory: %w", err)
	}
	if err := os.Mkdir(releaseDir, 0o755); err != nil {
		return nil, conflictf("release directory already exists: %s", releaseDir)
	}
	cleanup := func() { _ = os.RemoveAll(releaseDir) }

	entriesPath := filepath.Join(releaseDir, "library-release-entries.tsv")
	entriesFile, err := os.Create(entriesPath)
	if err != nil {
		cleanup()
		return nil, fmt.Errorf("create release entries: %w", err)
	}
	entriesWriter := csv.NewWriter(entriesFile)
	entriesWriter.Comma = '\t'
	_ = entriesWriter.Write(releaseEntryColumns)
	for _, key := range groupKeys {
		group := groups[key]
		writeRow := func(col string) string {
			switch col {
			case "release_id":
				return releaseID
			case "release_version":
				return version
			case "entry_type":
				return group.entryType
			case "entry_key":
				return group.entryKey
			case "polarity":
				return group.polarity
			case "compound_id":
				return group.compoundID
			case "compound_name":
				return group.compoundName
			case "library_spectrum_id":
				return group.librarySpectrumID
			case "adduct":
				return group.adduct
			case "formula":
				return group.formula
			case "inchikey":
				return group.inchikey
			case "library_source":
				return group.librarySource
			case "license":
				return group.license
			case "n_runs":
				return strconv.Itoa(len(group.runIDs))
			case "n_acceptances":
				return strconv.Itoa(group.acceptances)
			case "run_ids":
				return joinSet(group.runIDs, "; ")
			case "statuses":
				return joinSet(group.statuses, "; ")
			case "tdc_outcomes":
				return joinSet(group.tdcOutcomes, "; ")
			case "rt_statuses":
				return joinSet(group.rtStatuses, "; ")
			case "query_mz_median":
				value, _ := median(group.queryMZs)
				return fmtFloat(value, len(group.queryMZs) > 0)
			case "query_rt_seconds_median":
				value, _ := median(group.queryRTs)
				return fmtFloat(value, len(group.queryRTs) > 0)
			case "query_rt_seconds_mad":
				center, ok := median(group.queryRTs)
				mad, madOK := medianAbsDev(group.queryRTs, center)
				return fmtFloat(mad, ok && madOK)
			case "precursor_error_ppm_median":
				value, _ := median(group.precursorErrors)
				return fmtFloat(value, len(group.precursorErrors) > 0)
			case "cosine_median":
				value, _ := median(group.cosines)
				return fmtFloat(value, len(group.cosines) > 0)
			case "cosine_max":
				value, _ := maxSlice(group.cosines)
				return fmtFloat(value, len(group.cosines) > 0)
			case "matched_fraction_median":
				value, _ := median(group.matchedFractions)
				return fmtFloat(value, len(group.matchedFractions) > 0)
			case "fdr_qvalue_min":
				value, _ := minSlice(group.fdrQValues)
				return fmtFloat(value, len(group.fdrQValues) > 0)
			case "rt_model_seconds":
				return fmtFloatPtr(group.rtModelSeconds)
			case "rt_model_tolerance_seconds":
				return fmtFloatPtr(group.rtModelTolerance)
			case "rt_model_n":
				if group.rtModelN == 0 {
					return ""
				}
				return strconv.Itoa(group.rtModelN)
			case "reviewers":
				return joinSet(group.reviewers, "; ")
			case "notes":
				return joinSet(group.notes, " | ")
			case "flags":
				return joinSet(group.flags, "; ")
			}
			return ""
		}
		record := make([]string, len(releaseEntryColumns))
		for i, col := range releaseEntryColumns {
			record[i] = writeRow(col)
		}
		if err := entriesWriter.Write(record); err != nil {
			entriesFile.Close()
			cleanup()
			return nil, fmt.Errorf("write release entries: %w", err)
		}
	}
	entriesWriter.Flush()
	if err := entriesWriter.Error(); err != nil {
		entriesFile.Close()
		cleanup()
		return nil, fmt.Errorf("flush release entries: %w", err)
	}
	if err := entriesFile.Close(); err != nil {
		cleanup()
		return nil, fmt.Errorf("close release entries: %w", err)
	}

	rtModelPath := filepath.Join(releaseDir, "rt-model.tsv")
	rtFile, err := os.Create(rtModelPath)
	if err != nil {
		cleanup()
		return nil, fmt.Errorf("create release rt model: %w", err)
	}
	rtWriter := csv.NewWriter(rtFile)
	rtWriter.Comma = '\t'
	_ = rtWriter.Write(releaseRTModelColumns)
	for _, row := range modelOuts {
		_ = rtWriter.Write([]string{
			row.keyType, row.key, row.adduct, row.polarity,
			fmtFloat(row.seconds, true), fmtFloat(row.tolerance, true),
			strconv.Itoa(row.n), fmtFloat(row.mad, true),
		})
	}
	rtWriter.Flush()
	if err := rtWriter.Error(); err != nil {
		rtFile.Close()
		cleanup()
		return nil, fmt.Errorf("flush release rt model: %w", err)
	}
	if err := rtFile.Close(); err != nil {
		cleanup()
		return nil, fmt.Errorf("close release rt model: %w", err)
	}

	entriesInfo, err := os.Stat(entriesPath)
	if err != nil {
		cleanup()
		return nil, err
	}
	entriesSHA, err := sha256File(entriesPath)
	if err != nil {
		cleanup()
		return nil, err
	}
	rtModelSHA, err := sha256File(rtModelPath)
	if err != nil {
		cleanup()
		return nil, err
	}
	rtModelInfo, _ := os.Stat(rtModelPath)
	rtModelBytes := int64(0)
	if rtModelInfo != nil {
		rtModelBytes = rtModelInfo.Size()
	}
	manifestPath := filepath.Join(releaseDir, "library-release.json")
	manifest := map[string]any{
		"schema_version": "1.0",
		"release_id":     releaseID,
		"version":        version,
		"name":           name,
		"created_at":     createdAt,
		"created_by":     createdBy,
		"selection": map[string]any{
			"run_ids":                   contributingRunIDs,
			"min_rt_model_observations": minRTObs,
		},
		"source_runs": runSummaries,
		"counts": map[string]any{
			"accepted_reviews": len(instances),
			"merged_entries":   len(groupKeys),
			"spectrum_entries": spectrumCount,
			"compound_entries": compoundCount,
			"runs_used":        len(contributingRunIDs),
			"rt_model_entries": len(modelOuts),
		},
		"merge_policy": map[string]any{
			"spectrum_identity": "polarity + library_spectrum_id",
			"compound_identity": "polarity + compound_id + adduct",
			"rt_model":          "per-run median observed RT, then median/MAD across runs; emitted only when distinct accepted runs >= min_rt_model_observations; tolerance = max(30 s, 3 * 1.4826 * MAD)",
			"scores":            "cosine_median/max and matched_fraction_median across accepted instances; fdr_qvalue_min is the minimum reported TDC q-value",
		},
		"files": map[string]any{
			"entries": map[string]any{
				"name": "library-release-entries.tsv", "path": entriesPath,
				"bytes": entriesInfo.Size(), "sha256": entriesSHA,
			},
			"rt_model": map[string]any{
				"name": "rt-model.tsv", "path": rtModelPath,
				"bytes": rtModelBytes, "sha256": rtModelSHA,
			},
		},
		"entries_columns":  releaseEntryColumns,
		"rt_model_columns": releaseRTModelColumns,
		"notes": []string{
			"Release entries are curated candidate evidence accepted by a reviewer; they are not identity confirmations or a validated FDR/RT product.",
			"Releases are immutable snapshots; create a new version to incorporate later reviews, and old versions keep their original files and hashes.",
			"RT model rows require repeated independent run observations (default >= 2 runs) and are scoped to the LC method/polarity represented by those runs; no cross-method RT prediction is implied.",
			"TDC q-values, when present, are empirical feature-level target-decoy competition estimates against shifted-fragment decoys, not independently validated FDR.",
			"Library provenance and licence fields travel with each merged entry; no redistribution rights are granted by building a release.",
		},
	}
	if err := writeJSON(manifestPath, manifest); err != nil {
		cleanup()
		return nil, fmt.Errorf("write release manifest: %w", err)
	}
	manifestSHA, err := sha256File(manifestPath)
	if err != nil {
		cleanup()
		return nil, err
	}
	release := &LibraryRelease{
		ID: releaseID, Version: version, Name: name, CreatedAt: createdAt,
		CreatedBy: createdBy, Directory: releaseDir, ManifestPath: manifestPath,
		EntriesPath: entriesPath, EntriesSHA256: entriesSHA,
		RTModelPath: rtModelPath, RTModelSHA256: rtModelSHA,
		ManifestSHA256: manifestSHA, EntriesCount: len(groupKeys),
		SpectrumEntries: spectrumCount, CompoundEntries: compoundCount,
		RunsCount: len(contributingRunIDs), AcceptedReviews: len(instances),
		RTModelEntries: len(modelOuts), SourceRunIDs: contributingRunIDs,
	}
	if err := m.store.SaveLibraryRelease(release); err != nil {
		cleanup()
		return nil, err
	}
	if stored, ok := m.store.GetLibraryRelease(release.ID); ok {
		return stored, nil
	}
	return release, nil
}

// LibraryReleaseSourcesForRuns returns sorted run IDs that currently have at
// least one accepted library review.
func (m *Manager) LibraryReleaseSourcesForRuns() []string {
	ids := make([]string, 0)
	for _, source := range m.ListLibraryReleaseSources() {
		ids = append(ids, source.RunID)
	}
	return ids
}

// LibraryReleaseFile returns the absolute path, download filename and content
// type for a release file kind: entries, rt-model or manifest.
func (m *Manager) LibraryReleaseFile(releaseID, kind string) (string, string, string, error) {
	release, ok := m.store.GetLibraryRelease(strings.TrimSpace(releaseID))
	if !ok {
		return "", "", "", notFoundf("library release %q not found", releaseID)
	}
	var path, name, contentType string
	switch kind {
	case "entries":
		path = release.EntriesPath
		name = fmt.Sprintf("isometatlas-release-%s-entries.tsv", release.Version)
		contentType = "text/tab-separated-values; charset=utf-8"
	case "rt-model":
		path = release.RTModelPath
		name = fmt.Sprintf("isometatlas-release-%s-rt-model.tsv", release.Version)
		contentType = "text/tab-separated-values; charset=utf-8"
	case "manifest":
		path = release.ManifestPath
		name = fmt.Sprintf("isometatlas-release-%s-manifest.json", release.Version)
		contentType = "application/json; charset=utf-8"
	default:
		return "", "", "", invalidf("unknown release file kind %q", kind)
	}
	if path == "" {
		return "", "", "", notFoundf("release %s has no %s file", release.ID, kind)
	}
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return "", "", "", notFoundf("release %s %s file not found", release.ID, kind)
	}
	return path, name, contentType, nil
}
