package jobs

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// pathway enrichment is a post-annotation, read-only derivation over
// curated accepted candidates. It never changes run artifacts, reviews or
// workflow gates, and it is not a pathway activity/causality claim.

type pathwayInfo struct {
	ID      string
	Name    string
	Members map[string]struct{}
}

type pathwayMapData struct {
	Path          string
	Pathways      map[string]*pathwayInfo
	CompoundNames map[string]string
	Background    map[string]struct{}
}

var keggCompoundIDPattern = regexp.MustCompile(`(?i)\bC\d{5}\b`)

func normalizeKEGGCompoundID(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if match := keggCompoundIDPattern.FindString(s); match != "" {
		return strings.ToUpper(match)
	}
	return strings.ToUpper(s)
}

func discoverPathwayMap(libraryDir string) string {
	root := strings.TrimSpace(libraryDir)
	if root == "" {
		return ""
	}
	candidates := []string{
		filepath.Join(root, "pathways", "kegg-gmx-pathway-compound-map.tsv"),
		filepath.Join(root, "kegg-gmx-pathway-compound-map.tsv"),
		filepath.Join(root, "pathway-map.tsv"),
	}
	for _, candidate := range candidates {
		if info, err := os.Stat(candidate); err == nil && info.Mode().IsRegular() {
			if abs, err := filepath.Abs(candidate); err == nil {
				return abs
			}
			return candidate
		}
	}
	return ""
}

func loadPathwayMap(path string) (*pathwayMapData, error) {
	_, rows, err := readCSVMap(path)
	if err != nil {
		return nil, err
	}
	data := &pathwayMapData{
		Path:          path,
		Pathways:      map[string]*pathwayInfo{},
		CompoundNames: map[string]string{},
		Background:    map[string]struct{}{},
	}
	for _, row := range rows {
		pid := strings.TrimSpace(row["pathway_id"])
		cid := normalizeKEGGCompoundID(row["compound_id"])
		if pid == "" || cid == "" {
			continue
		}
		p, ok := data.Pathways[pid]
		if !ok {
			p = &pathwayInfo{ID: pid, Name: strings.TrimSpace(row["pathway_name"]), Members: map[string]struct{}{}}
			if p.Name == "" {
				p.Name = pid
			}
			data.Pathways[pid] = p
		}
		p.Members[cid] = struct{}{}
		data.Background[cid] = struct{}{}
		if name := strings.TrimSpace(row["compound_name"]); name != "" {
			data.CompoundNames[cid] = name
		}
	}
	return data, nil
}

func logChoose(n, k int) float64 {
	if k < 0 || k > n || n < 0 {
		return math.Inf(-1)
	}
	a, _ := math.Lgamma(float64(n + 1))
	b, _ := math.Lgamma(float64(k + 1))
	c, _ := math.Lgamma(float64(n - k + 1))
	return a - b - c
}

// hypergeomUpperTail returns P(X >= k) for X ~ Hypergeometric(N, K, n):
// population N, K successes, n draws.
func hypergeomUpperTail(N, K, n, k int) float64 {
	if k <= 0 {
		return 1
	}
	if N <= 0 || K <= 0 || n <= 0 || K > N || n > N || k > K || k > n {
		return 0
	}
	maxI := K
	if n < maxI {
		maxI = n
	}
	logDen := logChoose(N, n)
	logs := make([]float64, 0, maxI-k+1)
	for i := k; i <= maxI; i++ {
		if N-K < n-i {
			continue
		}
		logs = append(logs, logChoose(K, i)+logChoose(N-K, n-i))
	}
	if len(logs) == 0 {
		return 0
	}
	maxLog := logs[0]
	for _, value := range logs[1:] {
		if value > maxLog {
			maxLog = value
		}
	}
	sum := 0.0
	for _, value := range logs {
		sum += math.Exp(value - maxLog)
	}
	p := math.Exp(maxLog - logDen + math.Log(sum))
	if math.IsNaN(p) || p < 0 {
		return 0
	}
	if p > 1 {
		return 1
	}
	return p
}

// benjaminiHochberg returns BH-adjusted q-values aligned to the input order.
func benjaminiHochberg(pvalues []float64) []float64 {
	m := len(pvalues)
	qvalues := make([]float64, m)
	if m == 0 {
		return qvalues
	}
	order := make([]int, m)
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(i, j int) bool {
		return pvalues[order[i]] < pvalues[order[j]]
	})
	runningMin := 1.0
	for rank := m; rank >= 1; rank-- {
		idx := order[rank-1]
		value := pvalues[idx] * float64(m) / float64(rank)
		if value < runningMin {
			runningMin = value
		}
		if runningMin < 0 {
			runningMin = 0
		}
		if runningMin > 1 {
			runningMin = 1
		}
		qvalues[idx] = runningMin
	}
	return qvalues
}

type pathwayLibraryCompound struct {
	KEGGID string
	Name   string
}

type pathwayAcceptedHit struct {
	KEGGID string
	Name   string
}

func (m *Manager) GetRunPathway(runID, requestedPolarity string) (map[string]any, error) {
	run, ok := m.store.GetRun(runID)
	if !ok {
		return nil, notFoundf("run %q not found", runID)
	}
	pol, err := resolveRunPolarity(run, requestedPolarity, false)
	if err != nil {
		return nil, err
	}
	out := map[string]any{
		"schema_version": "1.0",
		"run_id":         runID,
		"polarity":       pol,
		"available":      false,
		"enrichment":     []any{},
		"foreground":     []any{},
		"warnings":       []string{},
		"boundaries": []string{
			"Pathway over-representation is a descriptive, post-annotation derivation over curated accepted candidates only; pending, rejected and deferred candidates are excluded.",
			"Foreground is the unique set of KEGG compound IDs from accepted entries that exist in the supplied pathway map; the background is all compounds in that map.",
			"P-values are hypergeometric upper-tail probabilities with Benjamini-Hochberg FDR across tested pathways.",
			"No pathway flux, direction, activation or causality is inferred; pathway map licensing and redistribution are the user's responsibility.",
		},
	}
	job, found := m.latestLibraryJob(runID, pol)
	if !found {
		out["reason"] = "No succeeded library_match job exists for this run and polarity yet. Run annotation (Step 7) before pathway enrichment."
		return out, nil
	}
	mapPath := strings.TrimSpace(m.cfg.PathwayMapPath)
	if mapPath == "" {
		out["reason"] = "No pathway map configured. Start the API with --pathway-map <kegg-gmx-pathway-compound-map.tsv> (or set ISOMETATLAS_PATHWAY_MAP)."
		return out, nil
	}
	pathwayMap, err := loadPathwayMap(mapPath)
	if err != nil {
		out["reason"] = fmt.Sprintf("Pathway map could not be read: %v", err)
		return out, nil
	}
	if len(pathwayMap.Pathways) == 0 || len(pathwayMap.Background) == 0 {
		out["reason"] = "Pathway map has no pathway/compound rows (expected pathway_id, pathway_name, compound_id columns)."
		return out, nil
	}

	outDir, _ := stringParam(job.Request, "out_dir", false, "")
	spectrumRows := []map[string]string{}
	compoundRows := []map[string]string{}
	warnings := make([]string, 0)
	if outDir != "" {
		if _, rows, err := readCSVMap(filepath.Join(outDir, "library-candidates.csv")); err == nil {
			spectrumRows = rows
		} else if !os.IsNotExist(err) {
			warnings = append(warnings, "library-candidates.csv could not be read: "+err.Error())
		}
		if _, rows, err := readCSVMap(filepath.Join(outDir, "library-compounds-candidates.csv")); err == nil {
			compoundRows = rows
		} else if !os.IsNotExist(err) {
			warnings = append(warnings, "library-compounds-candidates.csv could not be read: "+err.Error())
		}
	} else {
		warnings = append(warnings, "latest library_match job has no out_dir; accepted candidates cannot be resolved")
	}
	spectrumByKey := map[string]map[string]string{}
	for _, row := range spectrumRows {
		spectrumByKey[candidateKeyFromRow(row, "spectrum")] = row
	}
	compoundByKey := map[string]map[string]string{}
	for _, row := range compoundRows {
		compoundByKey[candidateKeyFromRow(row, "compound")] = row
	}

	metaPath := ""
	if compoundsPath, _ := stringParam(job.Request, "compounds", false, ""); strings.TrimSpace(compoundsPath) != "" {
		metaPath = compoundsPath
	} else if spectraPath, _ := stringParam(job.Request, "spectra", false, ""); strings.TrimSpace(spectraPath) != "" {
		metaPath = filepath.Join(filepath.Dir(spectraPath), "library-compounds.tsv")
	}
	metadataLoaded := false
	metadataAvailable := false
	metadataByID := map[string]pathwayLibraryCompound{}
	loadMetadata := func() {
		if metadataLoaded {
			return
		}
		metadataLoaded = true
		if metaPath == "" {
			return
		}
		_, rows, err := readCSVMap(metaPath)
		if err != nil {
			warnings = append(warnings, "library compound metadata could not be read; spectrum candidates may not map to KEGG IDs")
			return
		}
		metadataAvailable = true
		for _, row := range rows {
			id := strings.TrimSpace(row["compound_id"])
			if id == "" {
				continue
			}
			metadataByID[id] = pathwayLibraryCompound{
				KEGGID: normalizeKEGGCompoundID(row["kegg_id"]),
				Name:   strings.TrimSpace(row["compound_name"]),
			}
		}
	}

	reviews := m.store.ListLibraryReviews(runID, pol)
	accepted := make([]*LibraryReview, 0)
	for _, review := range reviews {
		if review.Decision == "accepted" {
			accepted = append(accepted, review)
		}
	}
	typeCounts := map[string]int{"spectrum": 0, "compound": 0}
	foregroundSets := map[string]map[string]struct{}{}
	foregroundNames := map[string]map[string]struct{}{}
	foregroundEntries := map[string]int{}
	mappedEntries := 0
	unmappedEntries := 0
	missingCandidateRows := 0
	notInMap := 0
	for _, review := range accepted {
		ctype := strings.ToLower(strings.TrimSpace(review.CandidateType))
		if ctype != "compound" {
			ctype = "spectrum"
		}
		typeCounts[ctype]++
		var row map[string]string
		if ctype == "compound" {
			row = compoundByKey[candidateKey("compound", review.FeatureIndex, "", review.CompoundID, review.Adduct)]
		} else {
			row = spectrumByKey[candidateKey("spectrum", review.FeatureIndex, review.LibrarySpectrumID, "", "")]
		}
		if row == nil {
			missingCandidateRows++
		}
		var keggID, name, compoundID string
		if ctype == "compound" {
			if row != nil {
				compoundID = strings.TrimSpace(row["compound_id"])
				keggID = normalizeKEGGCompoundID(row["kegg_id"])
				name = strings.TrimSpace(row["compound_name"])
			}
			if compoundID == "" {
				compoundID = strings.TrimSpace(review.CompoundID)
			}
			if name == "" {
				name = strings.TrimSpace(review.CompoundName)
			}
			if keggID == "" && compoundID != "" {
				loadMetadata()
				if meta, ok := metadataByID[compoundID]; ok {
					keggID = meta.KEGGID
					if name == "" {
						name = meta.Name
					}
				}
			}
		} else {
			if row != nil {
				compoundID = strings.TrimSpace(row["library_compound_id"])
				if compoundID == "" {
					compoundID = strings.TrimSpace(row["compound_id"])
				}
				keggID = normalizeKEGGCompoundID(row["kegg_id"])
				name = strings.TrimSpace(row["compound_name"])
			}
			if compoundID == "" {
				compoundID = strings.TrimSpace(review.CompoundID)
			}
			if name == "" {
				name = strings.TrimSpace(review.CompoundName)
			}
			if keggID == "" && compoundID != "" {
				loadMetadata()
				if meta, ok := metadataByID[compoundID]; ok {
					keggID = meta.KEGGID
					if name == "" {
						name = meta.Name
					}
				}
			}
		}
		if keggID == "" {
			unmappedEntries++
			continue
		}
		if _, ok := pathwayMap.Background[keggID]; !ok {
			unmappedEntries++
			notInMap++
			continue
		}
		mappedEntries++
		if foregroundSets[keggID] == nil {
			foregroundSets[keggID] = map[string]struct{}{}
			foregroundNames[keggID] = map[string]struct{}{}
		}
		foregroundEntries[keggID]++
		if name != "" {
			foregroundNames[keggID][name] = struct{}{}
		}
		if mappedName := pathwayMap.CompoundNames[keggID]; mappedName != "" {
			foregroundNames[keggID][mappedName] = struct{}{}
		}
	}

	foregroundIDs := make([]string, 0, len(foregroundSets))
	for id := range foregroundSets {
		foregroundIDs = append(foregroundIDs, id)
	}
	sort.Strings(foregroundIDs)
	foreground := make([]map[string]any, 0, len(foregroundIDs))
	for _, id := range foregroundIDs {
		names := sortedSet(foregroundNames[id])
		pathways := make([]map[string]any, 0)
		for _, pid := range sortedPathwayIDs(pathwayMap.Pathways) {
			info := pathwayMap.Pathways[pid]
			if _, ok := info.Members[id]; ok {
				pathways = append(pathways, map[string]any{"pathway_id": info.ID, "pathway_name": info.Name})
			}
		}
		displayName := id
		if len(names) > 0 {
			displayName = names[0]
		}
		foreground = append(foreground, map[string]any{
			"kegg_id":          id,
			"compound_name":    displayName,
			"compound_names":   names,
			"accepted_entries": foregroundEntries[id],
			"pathway_count":    len(pathways),
			"pathways":         pathways,
		})
	}

	pathwayIDs := sortedPathwayIDs(pathwayMap.Pathways)
	enrichment := make([]map[string]any, 0)
	significant := 0
	tested := 0
	if len(foregroundIDs) > 0 {
		N := len(pathwayMap.Background)
		n := len(foregroundIDs)
		pvalues := make([]float64, 0, len(pathwayIDs))
		drafts := make([]map[string]any, 0, len(pathwayIDs))
		for _, pid := range pathwayIDs {
			info := pathwayMap.Pathways[pid]
			K := len(info.Members)
			hits := make([]string, 0)
			for _, id := range foregroundIDs {
				if _, ok := info.Members[id]; ok {
					hits = append(hits, id)
				}
			}
			k := len(hits)
			expected := 0.0
			if N > 0 {
				expected = float64(n) * float64(K) / float64(N)
			}
			fold := 0.0
			if expected > 0 {
				fold = float64(k) / expected
			}
			p := hypergeomUpperTail(N, K, n, k)
			pvalues = append(pvalues, p)
			hitCompounds := make([]map[string]any, 0, len(hits))
			for _, id := range hits {
				hitCompounds = append(hitCompounds, map[string]any{
					"kegg_id":       id,
					"compound_name": pathwayMap.CompoundNames[id],
				})
			}
			drafts = append(drafts, map[string]any{
				"pathway_id":      info.ID,
				"pathway_name":    info.Name,
				"pathway_size":    K,
				"hits":            k,
				"expected":        expected,
				"fold_enrichment": fold,
				"p_value":         p,
				"hit_kegg_ids":    hits,
				"hit_compounds":   hitCompounds,
			})
		}
		qvalues := benjaminiHochberg(pvalues)
		for i, draft := range drafts {
			draft["fdr"] = qvalues[i]
			if qvalues[i] < 0.05 {
				significant++
			}
			enrichment = append(enrichment, draft)
		}
		tested = len(enrichment)
		sort.SliceStable(enrichment, func(i, j int) bool {
			pi := enrichment[i]["p_value"].(float64)
			pj := enrichment[j]["p_value"].(float64)
			if pi != pj {
				return pi < pj
			}
			hi := enrichment[i]["hits"].(int)
			hj := enrichment[j]["hits"].(int)
			if hi != hj {
				return hi > hj
			}
			return enrichment[i]["pathway_id"].(string) < enrichment[j]["pathway_id"].(string)
		})
		if len(enrichment) > 0 && enrichment[0]["hits"].(int) > 0 {
			out["top_pathway"] = map[string]any{
				"pathway_id":   enrichment[0]["pathway_id"],
				"pathway_name": enrichment[0]["pathway_name"],
				"hits":         enrichment[0]["hits"],
				"pathway_size": enrichment[0]["pathway_size"],
				"p_value":      enrichment[0]["p_value"],
				"fdr":          enrichment[0]["fdr"],
			}
		}
	}
	if unmappedEntries > 0 {
		detail := fmt.Sprintf("%d accepted entries could not be mapped to a KEGG compound in the pathway map", unmappedEntries)
		if notInMap > 0 {
			detail += fmt.Sprintf(" (%d absent from the map background)", notInMap)
		}
		warnings = append(warnings, detail)
	}
	if missingCandidateRows > 0 {
		warnings = append(warnings, fmt.Sprintf("%d accepted reviews had no matching row in the latest library_match outputs", missingCandidateRows))
	}
	acceptedCount := len(accepted)
	sampleInfo := map[string]any{
		"accepted_entries":  acceptedCount,
		"mapped_entries":    mappedEntries,
		"unmapped_entries":  unmappedEntries,
		"unique_kegg_ids":   len(foregroundIDs),
		"accepted_spectrum": typeCounts["spectrum"],
		"accepted_compound": typeCounts["compound"],
		"source_job_id":     job.ID,
		"library_metadata":  metadataAvailable,
	}
	summary := map[string]any{
		"accepted_entries":      acceptedCount,
		"mapped_entries":        mappedEntries,
		"unique_kegg_ids":       len(foregroundIDs),
		"background_compounds":  len(pathwayMap.Background),
		"pathway_catalog_count": len(pathwayMap.Pathways),
		"pathways_tested":       tested,
		"significant_fdr_0_05":  significant,
	}
	out["available"] = true
	out["map"] = map[string]any{
		"path":           pathwayMap.Path,
		"pathway_count":  len(pathwayMap.Pathways),
		"compound_count": len(pathwayMap.Background),
	}
	out["source"] = sampleInfo
	out["summary"] = summary
	out["foreground"] = foreground
	out["enrichment"] = enrichment
	out["warnings"] = warnings
	if len(foregroundIDs) == 0 {
		out["message"] = "No accepted curated candidates map to the pathway background yet. Accept candidates in Library Review above to build the foreground set."
	}
	return out, nil
}

func sortedSet(set map[string]struct{}) []string {
	out := make([]string, 0, len(set))
	for value := range set {
		out = append(out, value)
	}
	sort.Strings(out)
	return out
}

func sortedPathwayIDs(pathways map[string]*pathwayInfo) []string {
	ids := make([]string, 0, len(pathways))
	for id := range pathways {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}
