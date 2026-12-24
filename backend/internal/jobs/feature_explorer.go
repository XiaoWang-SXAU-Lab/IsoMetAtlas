package jobs

import (
	"bufio"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

const (
	featureExplorerMZTolPPM     = 10.0
	featureExplorerRTTolSeconds = 5.0
)

// FeatureExplorerFilter controls the paged feature evidence table.
type FeatureExplorerFilter struct {
	Polarity    string
	Q           string
	Preset      string
	Annotation  string
	Mirror      string
	Network     string
	Review      string
	Sort        string
	MinDetected int
	Offset      int
	Limit       int
}

type explorerSample struct {
	Sample    string  `json:"sample"`
	Stem      string  `json:"-"`
	Role      string  `json:"role,omitempty"`
	Group     string  `json:"group,omitempty"`
	MZ        float64 `json:"mz,omitempty"`
	RTSeconds float64 `json:"rt_seconds,omitempty"`
	Intensity float64 `json:"intensity"`
	Charge    int     `json:"charge,omitempty"`
}

type explorerIsotope struct {
	ChainID              int     `json:"chain_id,omitempty"`
	ChainStartIndex      int     `json:"chain_start_index,omitempty"`
	IsotopeIndex         int     `json:"isotope_index,omitempty"`
	ParentIndex          int     `json:"parent_index,omitempty"`
	ShiftN               float64 `json:"shift_n,omitempty"`
	ChargeUsed           int     `json:"charge_used,omitempty"`
	MassErrorPPM         float64 `json:"mass_error_ppm,omitempty"`
	RTErrorSeconds       float64 `json:"rt_error_seconds,omitempty"`
	IntensityRatio       float64 `json:"intensity_ratio,omitempty"`
	Score                float64 `json:"score,omitempty"`
	CooccurrenceSamples  int     `json:"cooccurrence_samples,omitempty"`
	RelationshipEvidence string  `json:"relationship_evidence,omitempty"`
	IsChainStart         bool    `json:"is_chain_start"`
}

type explorerPair struct {
	LightFeatureIndex        int     `json:"light_feature_index"`
	HeavyFeatureIndex        int     `json:"heavy_feature_index"`
	N13C                     int     `json:"n_13c"`
	ChargeUsed               int     `json:"charge_used,omitempty"`
	EvidenceClass            string  `json:"evidence_class,omitempty"`
	Status                   string  `json:"status,omitempty"`
	Flags                    string  `json:"flags,omitempty"`
	MassErrorPPM             float64 `json:"mass_error_ppm,omitempty"`
	RTErrorSeconds           float64 `json:"rt_error_seconds,omitempty"`
	Score                    float64 `json:"score,omitempty"`
	MirrorStatus             string  `json:"mirror_status,omitempty"`
	MirrorCosine             float64 `json:"mirror_cosine,omitempty"`
	MirrorUnshiftedCosine    float64 `json:"mirror_unshifted_cosine,omitempty"`
	MirrorMatchedFraction    float64 `json:"mirror_matched_fraction,omitempty"`
	MirrorShiftCharge        int     `json:"mirror_shift_charge,omitempty"`
	MirrorShiftMode          string  `json:"mirror_shift_mode,omitempty"`
	MirrorLabeledFragments   int     `json:"mirror_labeled_fragments,omitempty"`
	MirrorSupportSamplePairs int     `json:"mirror_support_sample_pairs,omitempty"`
	MirrorSamplePairs        int     `json:"mirror_sample_pairs,omitempty"`
	MirrorLightSample        string  `json:"mirror_light_sample,omitempty"`
	MirrorHeavySample        string  `json:"mirror_heavy_sample,omitempty"`
	MirrorLightScan          string  `json:"mirror_light_scan,omitempty"`
	MirrorHeavyScan          string  `json:"mirror_heavy_scan,omitempty"`
}

type explorerScan struct {
	Sample            string  `json:"sample"`
	Stem              string  `json:"-"`
	Role              string  `json:"role,omitempty"`
	Group             string  `json:"group,omitempty"`
	Ms2ID             string  `json:"ms2_id,omitempty"`
	Ms2ScanIndex      int     `json:"ms2_scan_index"`
	Ms2RTSeconds      float64 `json:"ms2_rt_seconds"`
	PrecursorMZ       float64 `json:"precursor_mz,omitempty"`
	PrecursorCharge   int     `json:"precursor_charge,omitempty"`
	FeatureMZ         float64 `json:"feature_mz"`
	FeatureRTSeconds  float64 `json:"feature_rt_seconds"`
	MzErrorPPM        float64 `json:"mz_error_ppm,omitempty"`
	RTErrorSeconds    float64 `json:"rt_error_seconds,omitempty"`
	AssignmentQuality string  `json:"assignment_quality,omitempty"`
	CandidateCount    int     `json:"candidate_count,omitempty"`
}

type explorerSpectrumCandidate struct {
	FeatureIndex      int      `json:"feature_index"`
	QueryMZ           float64  `json:"query_mz,omitempty"`
	QueryRTSeconds    float64  `json:"query_rt_seconds,omitempty"`
	QuerySample       string   `json:"query_sample,omitempty"`
	ObservedScans     int      `json:"observed_scans,omitempty"`
	ObservedPeaks     int      `json:"observed_peaks,omitempty"`
	LibrarySpectrumID string   `json:"library_spectrum_id,omitempty"`
	LibrarySource     string   `json:"library_source,omitempty"`
	LibraryCompoundID string   `json:"library_compound_id,omitempty"`
	CompoundName      string   `json:"compound_name,omitempty"`
	Formula           string   `json:"formula,omitempty"`
	InChIKey          string   `json:"inchikey,omitempty"`
	LibraryAdduct     string   `json:"library_adduct,omitempty"`
	Cosine            float64  `json:"cosine,omitempty"`
	MatchedFraction   float64  `json:"matched_fraction,omitempty"`
	MatchedPeaks      int      `json:"matched_peaks,omitempty"`
	DecoyCosine       float64  `json:"decoy_cosine,omitempty"`
	ScoreMargin       float64  `json:"score_margin,omitempty"`
	Status            string   `json:"status,omitempty"`
	Flags             string   `json:"flags,omitempty"`
	TDCOutcome        string   `json:"tdc_outcome,omitempty"`
	FDRQValue         *float64 `json:"fdr_qvalue,omitempty"`
	RTStatus          string   `json:"rt_status,omitempty"`
	RTReferenceSec    float64  `json:"rt_reference_seconds,omitempty"`
	RTErrorSec        float64  `json:"rt_error_seconds,omitempty"`
	RTToleranceSec    float64  `json:"rt_tolerance_seconds,omitempty"`
}

type explorerCompoundCandidate struct {
	FeatureIndex   int     `json:"feature_index"`
	QueryMZ        float64 `json:"query_mz,omitempty"`
	QueryRTSeconds float64 `json:"query_rt_seconds,omitempty"`
	QuerySample    string  `json:"query_sample,omitempty"`
	CompoundID     string  `json:"compound_id,omitempty"`
	CompoundName   string  `json:"compound_name,omitempty"`
	Formula        string  `json:"formula,omitempty"`
	ExactMass      float64 `json:"exact_mass,omitempty"`
	Adduct         string  `json:"adduct,omitempty"`
	TheoreticalMZ  float64 `json:"theoretical_mz,omitempty"`
	MzErrorPPM     float64 `json:"mz_error_ppm,omitempty"`
	Status         string  `json:"status,omitempty"`
	Flags          string  `json:"flags,omitempty"`
	Source         string  `json:"source,omitempty"`
	RTStatus       string  `json:"rt_status,omitempty"`
	RTReferenceSec float64 `json:"rt_reference_seconds,omitempty"`
	RTErrorSec     float64 `json:"rt_error_seconds,omitempty"`
	RTToleranceSec float64 `json:"rt_tolerance_seconds,omitempty"`
}

type explorerEdge struct {
	From                 int     `json:"from"`
	To                   int     `json:"to"`
	Kind                 string  `json:"kind"`
	Annotation           string  `json:"annotation,omitempty"`
	Status               string  `json:"status,omitempty"`
	CoreEdge             bool    `json:"core_edge"`
	ComponentID          string  `json:"component_id,omitempty"`
	Charge               int     `json:"charge,omitempty"`
	MzErrorPPM           float64 `json:"mz_error_ppm,omitempty"`
	MassErrorDa          float64 `json:"mass_error_da,omitempty"`
	RTDiffSeconds        float64 `json:"rt_diff_seconds,omitempty"`
	Correlation          float64 `json:"correlation,omitempty"`
	SharedSamples        int     `json:"shared_samples,omitempty"`
	CooccurrenceFraction float64 `json:"cooccurrence_fraction,omitempty"`
	IntensityRatio       float64 `json:"intensity_ratio,omitempty"`
}

type featureEdgeDetail struct {
	explorerEdge
	OtherFeatureIndex int `json:"other_feature_index"`
}

type featureExplorerFeature struct {
	Index                       int
	MZ                          float64
	RTSeconds                   float64
	Intensity                   float64
	WidthCF                     float64
	Charge                      int
	QualityCF                   string
	Samples                     []explorerSample
	SamplesDetected             int
	Isotope                     *explorerIsotope
	MonoisotopicStatus          string
	MonoisotopicChainLength     int
	MonoisotopicChildren        int
	C12Fraction                 float64
	C13Fraction                 float64
	MedianIntensity             float64
	NodePresent                 bool
	NodeChainStart              string
	NodeRelationship            string
	NodeParentIndex             string
	ComponentID                 string
	ComponentSize               int
	Representative              bool
	RepresentativeReason        string
	RecurrentClusterID          string
	RecurrentMemberCount        int
	RecurrentRTSpan             float64
	PairsLight                  []*explorerPair
	PairsHeavy                  []*explorerPair
	MatchedScans                []explorerScan
	SpectrumCandidates          []explorerSpectrumCandidate
	CompoundCandidates          []explorerCompoundCandidate
	Reviews                     []*LibraryReview
	EdgeCount                   int
	CoreEdgeCount               int
	PairCount                   int
	CleanPairCount              int
	MirrorSupported             bool
	BestMirrorStatus            string
	BestMirrorCosine            float64
	BestAnnotationStatus        string
	BestCosine                  float64
	BestLibrarySpectrumID       string
	BestCompoundName            string
	BestTDCOutcome              string
	BestFDRQValue               *float64
	BestRTStatus                string
	LibraryObservedScans        int
	BestCompoundCandidateName   string
	BestCompoundCandidateStatus string
	BestCompoundCandidateAdduct string
	ReviewAccepted              int
	ReviewRejected              int
	ReviewDeferred              int
	searchText                  string
}

type FeatureExplorerSummary struct {
	TotalFeatures          int `json:"total_features"`
	WithMS2                int `json:"with_ms2"`
	WithSpectrumCandidates int `json:"with_spectrum_candidates"`
	WithCompoundCandidates int `json:"with_compound_candidates"`
	WithPair               int `json:"with_pair"`
	CleanPair              int `json:"clean_pair"`
	WithMirrorSupported    int `json:"with_mirror_supported"`
	WithNetworkEdge        int `json:"with_network_edge"`
	InComponent            int `json:"in_component"`
	WithCuration           int `json:"with_curation"`
	CuratedAccepted        int `json:"curated_accepted"`
}

type featureExplorerIndex struct {
	RunID        string
	Polarity     string
	Features     []*featureExplorerFeature
	Edges        []explorerEdge
	Components   map[string]map[string]string
	Summary      FeatureExplorerSummary
	Warnings     []string
	Artifacts    map[string]any
	LibraryJobID string
}

type featureExplorerRow struct {
	FeatureIndex                int      `json:"feature_index"`
	MZ                          float64  `json:"mz"`
	RTSeconds                   float64  `json:"rt_seconds"`
	Charge                      int      `json:"charge"`
	QualityCF                   string   `json:"quality_cf,omitempty"`
	IntensityCF                 float64  `json:"intensity_cf"`
	WidthCF                     float64  `json:"width_cf,omitempty"`
	SamplesDetected             int      `json:"samples_detected"`
	SamplesTotal                int      `json:"samples_total"`
	C12Fraction                 float64  `json:"c12_fraction,omitempty"`
	C13Fraction                 float64  `json:"c13_fraction,omitempty"`
	MedianIntensity             float64  `json:"median_intensity,omitempty"`
	PairRole                    string   `json:"pair_role"`
	PairCount                   int      `json:"pair_count"`
	CleanPairCount              int      `json:"clean_pair_count"`
	BestMirrorStatus            string   `json:"best_mirror_status,omitempty"`
	BestMirrorCosine            float64  `json:"best_mirror_cosine,omitempty"`
	MirrorSupported             bool     `json:"mirror_supported"`
	MS2ScanCount                int      `json:"ms2_scan_count"`
	LibraryObservedScans        int      `json:"library_observed_scans"`
	MS2SampleCount              int      `json:"ms2_sample_count"`
	SpectrumCandidateCount      int      `json:"spectrum_candidate_count"`
	BestAnnotationStatus        string   `json:"best_annotation_status,omitempty"`
	BestCosine                  float64  `json:"best_cosine,omitempty"`
	BestLibrarySpectrumID       string   `json:"best_library_spectrum_id,omitempty"`
	BestCompoundName            string   `json:"best_compound_name,omitempty"`
	BestTDCOutcome              string   `json:"best_tdc_outcome,omitempty"`
	BestFDRQValue               *float64 `json:"best_fdr_qvalue,omitempty"`
	BestRTStatus                string   `json:"best_rt_status,omitempty"`
	CompoundCandidateCount      int      `json:"compound_candidate_count"`
	BestCompoundCandidateName   string   `json:"best_compound_candidate_name,omitempty"`
	BestCompoundCandidateStatus string   `json:"best_compound_candidate_status,omitempty"`
	BestCompoundCandidateAdduct string   `json:"best_compound_candidate_adduct,omitempty"`
	NetworkComponentID          string   `json:"network_component_id,omitempty"`
	NetworkComponentSize        int      `json:"network_component_size,omitempty"`
	NetworkEdgeCount            int      `json:"network_edge_count"`
	NetworkCoreEdgeCount        int      `json:"network_core_edge_count"`
	RecurrentClusterID          string   `json:"recurrent_cluster_id,omitempty"`
	ReviewCount                 int      `json:"review_count"`
	ReviewAccepted              int      `json:"review_accepted"`
	ReviewRejected              int      `json:"review_rejected"`
	ReviewDeferred              int      `json:"review_deferred"`
}

func readCSVIfExists(path string) ([]map[string]string, bool, error) {
	if _, err := os.Stat(path); err != nil {
		if os.IsNotExist(err) {
			return nil, false, nil
		}
		return nil, false, err
	}
	_, rows, err := readCSVMap(path)
	if err != nil {
		return nil, true, err
	}
	return rows, true, nil
}

func intValue(value string) int {
	n, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil {
		return 0
	}
	return n
}

func intFromIndex(value string) (int, bool) {
	n, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil || n < 0 {
		return 0, false
	}
	return n, true
}

func sampleMetadataByStem(run *Run, pol string) map[string]pipelineManifestSample {
	out := map[string]pipelineManifestSample{}
	if run.ManifestPath == "" {
		return out
	}
	manifest, err := readPipelineManifest(run.ManifestPath)
	if err != nil {
		return out
	}
	for _, sample := range manifest.Samples {
		if sample.Polarity != "" && pol != "" && sample.Polarity != pol {
			continue
		}
		keys := []string{
			sampleStem(sample.MzMLPath),
			strings.ToLower(strings.TrimSpace(sample.SampleID)),
			strings.ToLower(strings.TrimSpace(sample.NormalizedID)),
		}
		for _, key := range keys {
			if key != "" {
				out[key] = sample
			}
		}
	}
	return out
}

func parseExplorerConsensus(run *Run, pol string) ([]*featureExplorerFeature, error) {
	path := activeConsensusPath(run, pol)
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	manifestByStem := sampleMetadataByStem(run, pol)
	cfCols := map[string]int{}
	sampleCols := map[int]map[string]int{}
	mapPaths := map[int]string{}
	features := make([]*featureExplorerFeature, 0)
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for scanner.Scan() {
		line := scanner.Text()
		switch {
		case strings.HasPrefix(line, "#CONSENSUS\t"):
			fields := strings.Split(line, "\t")
			for i, raw := range fields {
				token := strings.TrimPrefix(strings.TrimSpace(raw), "\ufeff")
				switch token {
				case "rt_cf", "mz_cf", "intensity_cf", "charge_cf", "width_cf", "quality_cf":
					cfCols[token] = i
					continue
				}
				if idx := strings.LastIndex(token, "_"); idx > 0 {
					suffix := token[idx+1:]
					sampleIndex, err := strconv.Atoi(suffix)
					if err != nil || sampleIndex < 0 {
						continue
					}
					prefix := token[:idx]
					switch prefix {
					case "rt", "mz", "intensity", "charge", "width":
						if sampleCols[sampleIndex] == nil {
							sampleCols[sampleIndex] = map[string]int{}
						}
						sampleCols[sampleIndex][prefix] = i
					}
				}
			}
		case strings.HasPrefix(line, "MAP\t") || strings.HasPrefix(line, "#MAP\t"):
			fields := strings.Split(line, "\t")
			if len(fields) < 3 {
				continue
			}
			idx, err := strconv.Atoi(strings.TrimSpace(fields[1]))
			if err == nil {
				mapPaths[idx] = strings.TrimSpace(fields[2])
			}
		case strings.HasPrefix(line, "CONSENSUS\t"):
			fields := strings.Split(line, "\t")
			getCol := func(cols map[string]int, key string) string {
				if col, ok := cols[key]; ok && col < len(fields) {
					return strings.TrimSpace(fields[col])
				}
				return ""
			}
			feature := &featureExplorerFeature{Index: len(features)}
			feature.RTSeconds, _ = parseOptionalFloat(getCol(cfCols, "rt_cf"))
			feature.MZ, _ = parseOptionalFloat(getCol(cfCols, "mz_cf"))
			feature.Intensity, _ = parseOptionalFloat(getCol(cfCols, "intensity_cf"))
			feature.WidthCF, _ = parseOptionalFloat(getCol(cfCols, "width_cf"))
			feature.Charge = intValue(getCol(cfCols, "charge_cf"))
			feature.QualityCF = getCol(cfCols, "quality_cf")

			sampleIndices := make([]int, 0, len(sampleCols))
			for idx := range sampleCols {
				sampleIndices = append(sampleIndices, idx)
			}
			sort.Ints(sampleIndices)
			for _, sampleIndex := range sampleIndices {
				cols := sampleCols[sampleIndex]
				stem := sampleStem(mapPaths[sampleIndex])
				meta, found := manifestByStem[stem]
				sampleID := stem
				role, group := "unknown", ""
				if found {
					if strings.TrimSpace(meta.SampleID) != "" {
						sampleID = meta.SampleID
					}
					role = meta.Role
					group = meta.Group
				}
				sample := explorerSample{Sample: sampleID, Stem: stem, Role: role, Group: group}
				sample.MZ, _ = parseOptionalFloat(getCol(cols, "mz"))
				sample.RTSeconds, _ = parseOptionalFloat(getCol(cols, "rt"))
				sample.Intensity, _ = parseOptionalFloat(getCol(cols, "intensity"))
				sample.Charge = intValue(getCol(cols, "charge"))
				if sample.Intensity > 0 {
					feature.SamplesDetected++
				}
				feature.Samples = append(feature.Samples, sample)
			}
			features = append(features, feature)
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read consensus: %w", err)
	}
	if len(features) == 0 {
		return nil, fmt.Errorf("consensus %s contains no CONSENSUS rows", path)
	}
	return features, nil
}

func loadExplorerIsotopeTables(run *Run, pol string, features []*featureExplorerFeature) {
	rows, _, err := readCSVIfExists(filepath.Join(run.RunDir, "isotope", pol, "isotopes.csv"))
	if err == nil {
		for _, row := range rows {
			idx, ok := intFromIndex(row["feature_index"])
			if !ok || idx >= len(features) {
				continue
			}
			if features[idx].Isotope != nil {
				continue
			}
			isotype := &explorerIsotope{
				ChainID: intValue(row["chain_id"]), ChainStartIndex: intValue(row["chain_start_index"]),
				IsotopeIndex: intValue(row["isotope_index"]), ParentIndex: intValue(row["parent_index"]),
				ChargeUsed: intValue(row["charge_used"]), CooccurrenceSamples: intValue(row["cooccurrence_samples"]),
				RelationshipEvidence: strings.TrimSpace(row["relationship_evidence"]),
				IsChainStart:         truthy(row["is_chain_start"]),
			}
			isotype.ShiftN, _ = parseOptionalFloat(row["shift_n"])
			isotype.MassErrorPPM, _ = parseOptionalFloat(row["mass_error_ppm"])
			isotype.RTErrorSeconds, _ = parseOptionalFloat(row["rt_error_seconds"])
			isotype.IntensityRatio, _ = parseOptionalFloat(row["intensity_ratio"])
			isotype.Score, _ = parseOptionalFloat(row["score"])
			features[idx].Isotope = isotype
		}
	}
	rows, _, err = readCSVIfExists(filepath.Join(run.RunDir, "isotope", pol, "monoisotopic-features.csv"))
	if err == nil {
		for _, row := range rows {
			idx, ok := intFromIndex(row["feature_index"])
			if !ok || idx >= len(features) {
				continue
			}
			feature := features[idx]
			feature.MonoisotopicStatus = strings.TrimSpace(row["monoisotopic_status"])
			feature.MonoisotopicChainLength = intValue(row["chain_length"])
			feature.MonoisotopicChildren = intValue(row["isotope_children"])
			if c12, ok := parseOptionalFloat(row["c12_fraction"]); ok && feature.C12Fraction == 0 {
				feature.C12Fraction = c12
			}
			if c13, ok := parseOptionalFloat(row["c13_fraction"]); ok && feature.C13Fraction == 0 {
				feature.C13Fraction = c13
			}
		}
	}
}

func parseExplorerPairs(run *Run, pol string, features []*featureExplorerFeature, warnings *[]string) (int, int) {
	rows, ok, err := readCSVIfExists(filepath.Join(run.RunDir, "isotope", pol, "light-heavy-pairs.csv"))
	if err != nil {
		*warnings = append(*warnings, fmt.Sprintf("isotope pairs: %v", err))
		return 0, 0
	}
	if !ok {
		*warnings = append(*warnings, "isotope pairing artifacts are not available for this polarity yet.")
		return 0, 0
	}
	mirrorRows, _, _ := readCSVIfExists(filepath.Join(run.RunDir, "mirror", pol, "light-heavy-pairs-with-ms2.csv"))
	mirrorByKey := map[string]map[string]string{}
	for _, row := range mirrorRows {
		key := strings.TrimSpace(row["light_feature_index"]) + "|" + strings.TrimSpace(row["heavy_feature_index"])
		mirrorByKey[key] = row
	}
	pairCount := 0
	for _, row := range rows {
		lightIndex, ok1 := intFromIndex(row["light_feature_index"])
		heavyIndex, ok2 := intFromIndex(row["heavy_feature_index"])
		if !ok1 || !ok2 || lightIndex >= len(features) || heavyIndex >= len(features) {
			continue
		}
		pair := &explorerPair{
			LightFeatureIndex: lightIndex, HeavyFeatureIndex: heavyIndex,
			N13C: intValue(row["n_13c"]), ChargeUsed: intValue(row["charge_used"]),
			EvidenceClass: strings.TrimSpace(row["evidence_class"]), Status: strings.TrimSpace(row["status"]),
			Flags: strings.TrimSpace(row["flags"]),
		}
		pair.MassErrorPPM, _ = parseOptionalFloat(row["mass_error_ppm"])
		pair.RTErrorSeconds, _ = parseOptionalFloat(row["rt_error_seconds"])
		pair.Score, _ = parseOptionalFloat(row["score"])
		if mirror, found := mirrorByKey[fmt.Sprintf("%d|%d", lightIndex, heavyIndex)]; found {
			pair.MirrorStatus = strings.TrimSpace(mirror["ms2_status"])
			pair.MirrorCosine, _ = parseOptionalFloat(mirror["ms2_best_cosine"])
			pair.MirrorUnshiftedCosine, _ = parseOptionalFloat(mirror["ms2_best_unshifted_cosine"])
			pair.MirrorMatchedFraction, _ = parseOptionalFloat(mirror["ms2_best_matched_fraction"])
			pair.MirrorShiftCharge = intValue(mirror["ms2_best_shift_charge"])
			pair.MirrorShiftMode = strings.TrimSpace(mirror["ms2_best_shift_mode"])
			pair.MirrorLabeledFragments = intValue(mirror["ms2_best_labeled_fragments"])
			pair.MirrorSupportSamplePairs = intValue(mirror["ms2_support_sample_pairs"])
			pair.MirrorSamplePairs = intValue(mirror["ms2_sample_pairs"])
			pair.MirrorLightSample = strings.TrimSpace(mirror["ms2_light_sample"])
			pair.MirrorHeavySample = strings.TrimSpace(mirror["ms2_heavy_sample"])
			pair.MirrorLightScan = strings.TrimSpace(mirror["ms2_light_scan"])
			pair.MirrorHeavyScan = strings.TrimSpace(mirror["ms2_heavy_scan"])
		}
		features[lightIndex].PairsLight = append(features[lightIndex].PairsLight, pair)
		features[heavyIndex].PairsHeavy = append(features[heavyIndex].PairsHeavy, pair)
		pairCount++
	}
	for _, feature := range features {
		feature.PairCount = len(feature.PairsLight) + len(feature.PairsHeavy)
		bestRank := len(mirrorStatusOrder) + 1
		consider := func(pair *explorerPair) {
			if strings.EqualFold(pair.EvidenceClass, "clean") {
				feature.CleanPairCount++
			}
			status := strings.ToLower(strings.TrimSpace(pair.MirrorStatus))
			if status != "" {
				if strings.HasPrefix(status, "supported") {
					feature.MirrorSupported = true
				}
				if rank, ok := mirrorStatusOrder[status]; ok && rank < bestRank {
					bestRank = rank
					feature.BestMirrorStatus = pair.MirrorStatus
				}
			}
			if pair.MirrorCosine > feature.BestMirrorCosine {
				feature.BestMirrorCosine = pair.MirrorCosine
			}
		}
		for _, pair := range feature.PairsLight {
			consider(pair)
		}
		for _, pair := range feature.PairsHeavy {
			consider(pair)
		}
	}
	return pairCount, len(mirrorRows)
}

var mirrorStatusOrder = map[string]int{
	"supported": 0, "supported_ambiguous": 1, "supported_hypothesis_ambiguous": 2,
	"weak": 3, "rejected": 4, "no_ms2": 5,
}

type assignmentFeatureEntry struct {
	MZ        float64
	RTSeconds float64
	Scans     []explorerScan
	seen      map[int]bool
}

type assignmentTable struct {
	Entries []*assignmentFeatureEntry
}

func (t *assignmentTable) nearestScans(mz, rt float64) []explorerScan {
	if t == nil || len(t.Entries) == 0 || mz <= 0 {
		return nil
	}
	lo := mz * (1 - featureExplorerMZTolPPM*1e-6)
	hi := mz * (1 + featureExplorerMZTolPPM*1e-6)
	start := sort.Search(len(t.Entries), func(i int) bool { return t.Entries[i].MZ >= lo })
	best := -1
	bestScore := math.Inf(1)
	for i := start; i < len(t.Entries) && t.Entries[i].MZ <= hi; i++ {
		entry := t.Entries[i]
		rtErr := math.Abs(entry.RTSeconds - rt)
		if rtErr > featureExplorerRTTolSeconds {
			continue
		}
		mzErr := math.Abs(entry.MZ-mz) / mz * 1e6
		score := math.Pow(mzErr/featureExplorerMZTolPPM, 2) + math.Pow(rtErr/featureExplorerRTTolSeconds, 2)
		if score < bestScore {
			bestScore = score
			best = i
		}
	}
	if best < 0 {
		return nil
	}
	return t.Entries[best].Scans
}

func loadExplorerAssignments(run *Run, pol string, features []*featureExplorerFeature, warnings *[]string) (int, int) {
	dir := filepath.Join(run.RunDir, "associate", "assignments", pol)
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			*warnings = append(*warnings, "association assignment tables are not available for this polarity yet.")
			return 0, 0
		}
		*warnings = append(*warnings, fmt.Sprintf("association assignments: %v", err))
		return 0, 0
	}
	tables := map[string]*assignmentTable{}
	fileCount := 0
	rowCount := 0
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(strings.ToLower(entry.Name()), ".assignments.csv") {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		_, rows, err := readCSVMap(path)
		if err != nil {
			*warnings = append(*warnings, fmt.Sprintf("assignment table %s: %v", entry.Name(), err))
			continue
		}
		fileCount++
		lowerName := strings.ToLower(entry.Name())
		stem := lowerName[:strings.Index(lowerName, ".assignments.csv")]
		byFeature := map[string]*assignmentFeatureEntry{}
		for _, row := range rows {
			if !truthy(row["best_owner"]) {
				continue
			}
			featureID := strings.TrimSpace(row["feature_id"])
			featureMZ, ok1 := parseOptionalFloat(row["feature_mz"])
			featureRT, ok2 := parseOptionalFloat(row["feature_rt_seconds"])
			scanIndex, err := strconv.Atoi(strings.TrimSpace(row["ms2_scan_index"]))
			if featureID == "" || !ok1 || !ok2 || err != nil || scanIndex < 0 {
				continue
			}
			item := byFeature[featureID]
			if item == nil {
				item = &assignmentFeatureEntry{MZ: featureMZ, RTSeconds: featureRT, seen: map[int]bool{}}
				byFeature[featureID] = item
			}
			if item.seen[scanIndex] {
				continue
			}
			item.seen[scanIndex] = true
			scan := explorerScan{
				Stem: stem, Ms2ID: strings.TrimSpace(row["ms2_id"]), Ms2ScanIndex: scanIndex,
				FeatureMZ: featureMZ, FeatureRTSeconds: featureRT,
				AssignmentQuality: strings.TrimSpace(row["assignment_quality"]),
				CandidateCount:    intValue(row["candidate_count"]),
			}
			scan.Sample = strings.TrimSpace(row["sample_id"])
			if scan.Sample == "" {
				scan.Sample = stem
			}
			scan.Ms2RTSeconds, _ = parseOptionalFloat(row["ms2_rt_seconds"])
			scan.PrecursorMZ, _ = parseOptionalFloat(row["precursor_mz"])
			scan.PrecursorCharge = intValue(row["precursor_charge"])
			scan.MzErrorPPM, _ = parseOptionalFloat(row["mz_error_ppm"])
			scan.RTErrorSeconds, _ = parseOptionalFloat(row["rt_error_seconds"])
			item.Scans = append(item.Scans, scan)
		}
		table := &assignmentTable{}
		for _, item := range byFeature {
			table.Entries = append(table.Entries, item)
		}
		sort.Slice(table.Entries, func(i, j int) bool { return table.Entries[i].MZ < table.Entries[j].MZ })
		tables[stem] = table
	}
	for _, feature := range features {
		for _, sample := range feature.Samples {
			if sample.Intensity <= 0 || sample.MZ <= 0 {
				continue
			}
			key := strings.ToLower(strings.TrimSpace(sample.Stem))
			table := tables[key]
			if table == nil {
				table = tables[strings.ToLower(strings.TrimSpace(sample.Sample))]
			}
			scans := table.nearestScans(sample.MZ, sample.RTSeconds)
			for _, scan := range scans {
				scan.Sample = sample.Sample
				scan.Stem = sample.Stem
				scan.Role = sample.Role
				scan.Group = sample.Group
				feature.MatchedScans = append(feature.MatchedScans, scan)
				rowCount++
			}
		}
	}
	return fileCount, rowCount
}

func loadExplorerNetwork(run *Run, pol string, features []*featureExplorerFeature, warnings *[]string) ([]explorerEdge, map[string]map[string]string, int, int, bool) {
	nodes, ok, err := readCSVIfExists(filepath.Join(run.RunDir, "network", pol, "network-nodes.csv"))
	if err != nil {
		*warnings = append(*warnings, fmt.Sprintf("network nodes: %v", err))
	}
	edges, edgesOK, edgesErr := readCSVIfExists(filepath.Join(run.RunDir, "network", pol, "network-edges.csv"))
	if edgesErr != nil {
		*warnings = append(*warnings, fmt.Sprintf("network edges: %v", edgesErr))
	}
	if !ok && !edgesOK {
		*warnings = append(*warnings, "feature-network artifacts are not available for this polarity yet.")
		return nil, nil, 0, 0, false
	}
	for _, row := range nodes {
		idx, parsed := intFromIndex(row["feature_index"])
		if !parsed || idx >= len(features) {
			continue
		}
		feature := features[idx]
		feature.NodePresent = true
		feature.C12Fraction, _ = parseOptionalFloat(row["c12_fraction"])
		feature.C13Fraction, _ = parseOptionalFloat(row["c13_fraction"])
		feature.MedianIntensity, _ = parseOptionalFloat(row["median_intensity"])
		feature.NodeChainStart = strings.TrimSpace(row["isotope_chain_start"])
		feature.NodeRelationship = strings.TrimSpace(row["isotope_relationship_evidence"])
		feature.NodeParentIndex = strings.TrimSpace(row["isotope_parent_index"])
		feature.ComponentID = strings.TrimSpace(row["component_id"])
		feature.ComponentSize = intValue(row["component_size"])
		feature.Representative = truthy(row["representative"])
		feature.RepresentativeReason = strings.TrimSpace(row["representative_reason"])
		feature.RecurrentClusterID = strings.TrimSpace(row["recurrent_cluster_id"])
		feature.RecurrentMemberCount = intValue(row["recurrent_member_count"])
		feature.RecurrentRTSpan, _ = parseOptionalFloat(row["recurrent_rt_span"])
	}
	components := map[string]map[string]string{}
	if componentRows, _, componentErr := readCSVIfExists(filepath.Join(run.RunDir, "network", pol, "network-components.csv")); componentErr == nil {
		for _, row := range componentRows {
			id := strings.TrimSpace(row["component_id"])
			if id != "" {
				components[id] = row
			}
		}
	}
	outEdges := make([]explorerEdge, 0, len(edges))
	for _, row := range edges {
		from, ok1 := intFromIndex(row["from"])
		to, ok2 := intFromIndex(row["to"])
		if !ok1 || !ok2 || from >= len(features) || to >= len(features) {
			continue
		}
		edge := explorerEdge{
			From: from, To: to, Kind: strings.TrimSpace(row["kind"]),
			Annotation: strings.TrimSpace(row["annotation"]), Status: strings.TrimSpace(row["status"]),
			CoreEdge: truthy(row["core_edge"]), ComponentID: strings.TrimSpace(row["component_id"]),
			Charge: intValue(row["charge"]), SharedSamples: intValue(row["shared_samples"]),
		}
		edge.MzErrorPPM, _ = parseOptionalFloat(row["mz_error_ppm"])
		edge.MassErrorDa, _ = parseOptionalFloat(row["mass_error_da"])
		edge.RTDiffSeconds, _ = parseOptionalFloat(row["rt_diff_seconds"])
		edge.Correlation, _ = parseOptionalFloat(row["correlation"])
		edge.CooccurrenceFraction, _ = parseOptionalFloat(row["cooccurrence_fraction"])
		edge.IntensityRatio, _ = parseOptionalFloat(row["intensity_ratio"])
		outEdges = append(outEdges, edge)
		features[from].EdgeCount++
		features[to].EdgeCount++
		if edge.CoreEdge {
			features[from].CoreEdgeCount++
			features[to].CoreEdgeCount++
		}
	}
	return outEdges, components, len(nodes), len(outEdges), true
}

func loadExplorerLibrary(m *Manager, runID, pol string, features []*featureExplorerFeature, warnings *[]string) (*Job, int, int) {
	job, found := m.latestLibraryJob(runID, pol)
	if !found {
		*warnings = append(*warnings, "no succeeded library_match job is available for this polarity; annotation fields are empty.")
		return nil, 0, 0
	}
	outDir, _ := stringParam(job.Request, "out_dir", false, "")
	specRows, specOK, specErr := readCSVIfExists(filepath.Join(outDir, "library-candidates.csv"))
	if specErr != nil {
		*warnings = append(*warnings, fmt.Sprintf("library spectrum candidates: %v", specErr))
	} else if !specOK {
		*warnings = append(*warnings, "library spectrum candidates are not available for this library job.")
	}
	specRank := map[string]int{"ms2_supported": 0, "ms2_weak": 1, "ms2_rejected": 2, "no_ms2": 3}
	for _, row := range specRows {
		idx, ok := intFromIndex(row["feature_index"])
		if !ok || idx >= len(features) {
			continue
		}
		feature := features[idx]
		candidate := explorerSpectrumCandidate{
			FeatureIndex: idx, QuerySample: strings.TrimSpace(row["query_sample"]),
			ObservedScans: intValue(row["observed_scans"]), ObservedPeaks: intValue(row["observed_peaks"]),
			LibrarySpectrumID: strings.TrimSpace(row["library_spectrum_id"]),
			LibrarySource:     strings.TrimSpace(row["library_source"]),
			LibraryCompoundID: strings.TrimSpace(row["library_compound_id"]),
			CompoundName:      strings.TrimSpace(row["compound_name"]), Formula: strings.TrimSpace(row["formula"]),
			InChIKey: strings.TrimSpace(row["inchikey"]), LibraryAdduct: strings.TrimSpace(row["library_adduct"]),
			MatchedPeaks: intValue(row["matched_peaks"]), Status: strings.TrimSpace(row["status"]),
			Flags: strings.TrimSpace(row["flags"]), TDCOutcome: strings.TrimSpace(row["tdc_outcome"]),
			RTStatus: strings.TrimSpace(row["rt_status"]),
		}
		candidate.QueryMZ, _ = parseOptionalFloat(row["query_mz"])
		candidate.QueryRTSeconds, _ = parseOptionalFloat(row["query_rt_seconds"])
		candidate.Cosine, _ = parseOptionalFloat(row["cosine"])
		candidate.MatchedFraction, _ = parseOptionalFloat(row["matched_fraction"])
		candidate.DecoyCosine, _ = parseOptionalFloat(row["decoy_cosine"])
		candidate.ScoreMargin, _ = parseOptionalFloat(row["score_margin"])
		candidate.RTReferenceSec, _ = parseOptionalFloat(row["rt_reference_seconds"])
		candidate.RTErrorSec, _ = parseOptionalFloat(row["rt_error_seconds"])
		candidate.RTToleranceSec, _ = parseOptionalFloat(row["rt_tolerance_seconds"])
		if qval, ok := parseOptionalFloat(row["fdr_qvalue"]); ok {
			value := qval
			candidate.FDRQValue = &value
		}
		if candidate.ObservedScans > feature.LibraryObservedScans {
			feature.LibraryObservedScans = candidate.ObservedScans
		}
		feature.SpectrumCandidates = append(feature.SpectrumCandidates, candidate)
	}
	for _, feature := range features {
		sort.SliceStable(feature.SpectrumCandidates, func(i, j int) bool {
			left, right := feature.SpectrumCandidates[i], feature.SpectrumCandidates[j]
			lr, lok := specRank[left.Status]
			if !lok {
				lr = 99
			}
			rr, rok := specRank[right.Status]
			if !rok {
				rr = 99
			}
			if lr != rr {
				return lr < rr
			}
			if left.Cosine != right.Cosine {
				return left.Cosine > right.Cosine
			}
			return left.LibrarySpectrumID < right.LibrarySpectrumID
		})
		if len(feature.SpectrumCandidates) > 0 {
			best := feature.SpectrumCandidates[0]
			feature.BestAnnotationStatus = best.Status
			feature.BestCosine = best.Cosine
			feature.BestLibrarySpectrumID = best.LibrarySpectrumID
			feature.BestCompoundName = best.CompoundName
			feature.BestTDCOutcome = best.TDCOutcome
			feature.BestRTStatus = best.RTStatus
			feature.BestFDRQValue = best.FDRQValue
		}
	}
	compRows, compOK, compErr := readCSVIfExists(filepath.Join(outDir, "library-compounds-candidates.csv"))
	if compErr != nil {
		*warnings = append(*warnings, fmt.Sprintf("library compound candidates: %v", compErr))
	} else if !compOK {
		*warnings = append(*warnings, "library compound candidates are not available for this library job.")
	}
	for _, row := range compRows {
		idx, ok := intFromIndex(row["feature_index"])
		if !ok || idx >= len(features) {
			continue
		}
		candidate := explorerCompoundCandidate{
			FeatureIndex: idx, QuerySample: strings.TrimSpace(row["query_sample"]),
			CompoundID: strings.TrimSpace(row["compound_id"]), CompoundName: strings.TrimSpace(row["compound_name"]),
			Formula: strings.TrimSpace(row["formula"]), Adduct: strings.TrimSpace(row["adduct"]),
			Status: strings.TrimSpace(row["status"]), Flags: strings.TrimSpace(row["flags"]),
			Source: strings.TrimSpace(row["source"]), RTStatus: strings.TrimSpace(row["rt_status"]),
		}
		candidate.QueryMZ, _ = parseOptionalFloat(row["query_mz"])
		candidate.QueryRTSeconds, _ = parseOptionalFloat(row["query_rt_seconds"])
		candidate.ExactMass, _ = parseOptionalFloat(row["exact_mass"])
		candidate.TheoreticalMZ, _ = parseOptionalFloat(row["theoretical_mz"])
		candidate.MzErrorPPM, _ = parseOptionalFloat(row["mz_error_ppm"])
		candidate.RTReferenceSec, _ = parseOptionalFloat(row["rt_reference_seconds"])
		candidate.RTErrorSec, _ = parseOptionalFloat(row["rt_error_seconds"])
		candidate.RTToleranceSec, _ = parseOptionalFloat(row["rt_tolerance_seconds"])
		features[idx].CompoundCandidates = append(features[idx].CompoundCandidates, candidate)
	}
	for _, feature := range features {
		sort.SliceStable(feature.CompoundCandidates, func(i, j int) bool {
			left, right := feature.CompoundCandidates[i], feature.CompoundCandidates[j]
			lm, rm := math.Abs(left.MzErrorPPM), math.Abs(right.MzErrorPPM)
			if lm != rm {
				return lm < rm
			}
			return left.CompoundName < right.CompoundName
		})
		if len(feature.CompoundCandidates) > 0 {
			best := feature.CompoundCandidates[0]
			feature.BestCompoundCandidateName = best.CompoundName
			feature.BestCompoundCandidateStatus = best.Status
			feature.BestCompoundCandidateAdduct = best.Adduct
		}
	}
	for _, review := range m.store.ListLibraryReviews(runID, pol) {
		if review == nil || review.FeatureIndex < 0 || review.FeatureIndex >= len(features) {
			continue
		}
		feature := features[review.FeatureIndex]
		feature.Reviews = append(feature.Reviews, review)
		switch strings.ToLower(strings.TrimSpace(review.Decision)) {
		case "accepted":
			feature.ReviewAccepted++
		case "rejected":
			feature.ReviewRejected++
		case "deferred":
			feature.ReviewDeferred++
		}
	}
	return job, len(specRows), len(compRows)
}

func buildFeatureExplorerSearch(feature *featureExplorerFeature) string {
	parts := []string{
		strconv.Itoa(feature.Index), fmt.Sprintf("%.4f", feature.MZ), fmt.Sprintf("%.2f", feature.RTSeconds),
		feature.QualityCF, feature.ComponentID, feature.RecurrentClusterID,
	}
	for _, candidate := range feature.SpectrumCandidates {
		parts = append(parts, candidate.CompoundName, candidate.LibrarySpectrumID,
			candidate.LibraryCompoundID, candidate.Formula, candidate.InChIKey, candidate.LibraryAdduct)
	}
	for _, candidate := range feature.CompoundCandidates {
		parts = append(parts, candidate.CompoundName, candidate.CompoundID, candidate.Formula, candidate.Adduct)
	}
	for _, pair := range feature.PairsLight {
		if pair.HeavyFeatureIndex != feature.Index {
			parts = append(parts, strconv.Itoa(pair.HeavyFeatureIndex))
		}
	}
	for _, pair := range feature.PairsHeavy {
		if pair.LightFeatureIndex != feature.Index {
			parts = append(parts, strconv.Itoa(pair.LightFeatureIndex))
		}
	}
	return strings.ToLower(strings.Join(parts, " "))
}

func buildFeatureExplorerIndex(m *Manager, run *Run, pol string, job *Job) (*featureExplorerIndex, error) {
	features, err := parseExplorerConsensus(run, pol)
	if err != nil {
		return nil, fmt.Errorf("parse consensus: %w", err)
	}
	warnings := make([]string, 0)
	artifacts := map[string]any{
		"consensus":          true,
		"consensus_filtered": activeConsensusPath(run, pol) != filepath.Join(run.RunDir, "consensus", pol+".tsv"),
	}
	loadExplorerIsotopeTables(run, pol, features)
	pairCount, mirrorCount := parseExplorerPairs(run, pol, features, &warnings)
	artifacts["isotope_pairs"] = pairCount
	artifacts["mirror_pairs"] = mirrorCount
	assignmentFiles, assignmentRows := loadExplorerAssignments(run, pol, features, &warnings)
	artifacts["assignment_files"] = assignmentFiles
	artifacts["assignment_rows_used"] = assignmentRows
	edges, components, nodeCount, edgeCount, networkOK := loadExplorerNetwork(run, pol, features, &warnings)
	artifacts["network_nodes"] = nodeCount
	artifacts["network_edges"] = edgeCount
	artifacts["network"] = networkOK
	libraryJob, spectrumRows, compoundRows := loadExplorerLibrary(m, run.ID, pol, features, &warnings)
	artifacts["library_spectrum_candidates"] = spectrumRows
	artifacts["library_compound_candidates"] = compoundRows
	libraryJobID := ""
	if libraryJob != nil {
		libraryJobID = libraryJob.ID
		artifacts["library_job_id"] = libraryJob.ID
	}
	artifacts["library"] = libraryJob != nil

	index := &featureExplorerIndex{
		RunID: run.ID, Polarity: pol, Features: features, Edges: edges, Components: components,
		Warnings: warnings, Artifacts: artifacts, LibraryJobID: libraryJobID,
	}
	summary := FeatureExplorerSummary{TotalFeatures: len(features)}
	for _, feature := range features {
		feature.searchText = buildFeatureExplorerSearch(feature)
		if featureMS2EvidenceCount(feature) > 0 {
			summary.WithMS2++
		}
		if len(feature.SpectrumCandidates) > 0 {
			summary.WithSpectrumCandidates++
		}
		if len(feature.CompoundCandidates) > 0 {
			summary.WithCompoundCandidates++
		}
		if feature.PairCount > 0 {
			summary.WithPair++
		}
		if feature.CleanPairCount > 0 {
			summary.CleanPair++
		}
		if feature.MirrorSupported {
			summary.WithMirrorSupported++
		}
		if feature.EdgeCount > 0 {
			summary.WithNetworkEdge++
		}
		if feature.ComponentID != "" {
			summary.InComponent++
		}
		if len(feature.Reviews) > 0 {
			summary.WithCuration++
		}
		if feature.ReviewAccepted > 0 {
			summary.CuratedAccepted++
		}
	}
	index.Summary = summary
	return index, nil
}

func featureMS2EvidenceCount(feature *featureExplorerFeature) int {
	count := len(feature.MatchedScans)
	if feature.LibraryObservedScans > count {
		count = feature.LibraryObservedScans
	}
	return count
}

func featureMS2SampleCount(feature *featureExplorerFeature) int {
	samples := map[string]bool{}
	for _, scan := range feature.MatchedScans {
		samples[strings.ToLower(scan.Stem)] = true
	}
	return len(samples)
}

func featureRow(feature *featureExplorerFeature) featureExplorerRow {
	role := "none"
	switch {
	case len(feature.PairsLight) > 0 && len(feature.PairsHeavy) > 0:
		role = "both"
	case len(feature.PairsLight) > 0:
		role = "light"
	case len(feature.PairsHeavy) > 0:
		role = "heavy"
	}
	return featureExplorerRow{
		FeatureIndex: feature.Index, MZ: feature.MZ, RTSeconds: feature.RTSeconds, Charge: feature.Charge,
		QualityCF: feature.QualityCF, IntensityCF: feature.Intensity, WidthCF: feature.WidthCF,
		SamplesDetected: feature.SamplesDetected, SamplesTotal: len(feature.Samples),
		C12Fraction: feature.C12Fraction, C13Fraction: feature.C13Fraction, MedianIntensity: feature.MedianIntensity,
		PairRole: role, PairCount: feature.PairCount, CleanPairCount: feature.CleanPairCount,
		BestMirrorStatus: feature.BestMirrorStatus, BestMirrorCosine: feature.BestMirrorCosine,
		MirrorSupported: feature.MirrorSupported, MS2ScanCount: len(feature.MatchedScans),
		LibraryObservedScans: feature.LibraryObservedScans, MS2SampleCount: featureMS2SampleCount(feature),
		SpectrumCandidateCount: len(feature.SpectrumCandidates), BestAnnotationStatus: feature.BestAnnotationStatus,
		BestCosine: feature.BestCosine, BestLibrarySpectrumID: feature.BestLibrarySpectrumID,
		BestCompoundName: feature.BestCompoundName, BestTDCOutcome: feature.BestTDCOutcome,
		BestFDRQValue: feature.BestFDRQValue, BestRTStatus: feature.BestRTStatus,
		CompoundCandidateCount:      len(feature.CompoundCandidates),
		BestCompoundCandidateName:   feature.BestCompoundCandidateName,
		BestCompoundCandidateStatus: feature.BestCompoundCandidateStatus,
		BestCompoundCandidateAdduct: feature.BestCompoundCandidateAdduct,
		NetworkComponentID:          feature.ComponentID, NetworkComponentSize: feature.ComponentSize,
		NetworkEdgeCount: feature.EdgeCount, NetworkCoreEdgeCount: feature.CoreEdgeCount,
		RecurrentClusterID: feature.RecurrentClusterID, ReviewCount: len(feature.Reviews),
		ReviewAccepted: feature.ReviewAccepted, ReviewRejected: feature.ReviewRejected, ReviewDeferred: feature.ReviewDeferred,
	}
}

func normalizeFeatureExplorerFilter(filter FeatureExplorerFilter) (FeatureExplorerFilter, error) {
	if filter.Offset < 0 {
		filter.Offset = 0
	}
	if filter.Limit <= 0 {
		filter.Limit = 50
	}
	if filter.Limit > 200 {
		filter.Limit = 200
	}
	if filter.MinDetected < 0 {
		return filter, invalidf("min_detected must be >= 0")
	}
	enum := func(name, value string, allowed ...string) (string, error) {
		value = strings.ToLower(strings.TrimSpace(value))
		if value == "" || value == "all" || value == "any" {
			return "", nil
		}
		for _, item := range allowed {
			if value == item {
				return value, nil
			}
		}
		return "", invalidf("%s must be one of %s", name, strings.Join(allowed, ", "))
	}
	var err error
	if filter.Preset, err = enum("preset", filter.Preset, "ms2", "spectrum", "compound", "annotated", "unannotated", "pair", "clean_pair", "mirror_supported", "network_component", "network_edge", "curated", "accepted", "rejected", "unpaired"); err != nil {
		return filter, err
	}
	if filter.Annotation, err = enum("annotation", filter.Annotation, "spectrum", "compound", "annotated", "supported", "weak", "rejected", "none"); err != nil {
		return filter, err
	}
	if filter.Mirror, err = enum("mirror", filter.Mirror, "supported", "supported_ambiguous", "supported_hypothesis_ambiguous", "weak", "rejected", "no_ms2"); err != nil {
		return filter, err
	}
	if filter.Network, err = enum("network", filter.Network, "component", "edge", "none"); err != nil {
		return filter, err
	}
	if filter.Review, err = enum("review", filter.Review, "reviewed", "accepted", "rejected", "deferred", "none"); err != nil {
		return filter, err
	}
	filter.Sort = strings.ToLower(strings.TrimSpace(filter.Sort))
	if filter.Sort == "" {
		filter.Sort = "index"
	}
	if filter.Sort == "feature_index" {
		filter.Sort = "index"
	}
	switch filter.Sort {
	case "index", "mz", "rt", "intensity", "detected", "ms2", "annotation":
	default:
		return filter, invalidf("sort must be one of index, mz, rt, intensity, detected, ms2, annotation")
	}
	return filter, nil
}

func featureMatchesPreset(feature *featureExplorerFeature, preset string) bool {
	switch preset {
	case "":
		return true
	case "ms2":
		return featureMS2EvidenceCount(feature) > 0
	case "spectrum":
		return len(feature.SpectrumCandidates) > 0
	case "compound":
		return len(feature.CompoundCandidates) > 0
	case "annotated":
		return len(feature.SpectrumCandidates) > 0 || len(feature.CompoundCandidates) > 0
	case "unannotated":
		return len(feature.SpectrumCandidates) == 0 && len(feature.CompoundCandidates) == 0
	case "pair":
		return feature.PairCount > 0
	case "clean_pair":
		return feature.CleanPairCount > 0
	case "mirror_supported":
		return feature.MirrorSupported
	case "network_component":
		return feature.ComponentID != ""
	case "network_edge":
		return feature.EdgeCount > 0
	case "curated":
		return len(feature.Reviews) > 0
	case "accepted":
		return feature.ReviewAccepted > 0
	case "rejected":
		return feature.ReviewRejected > 0
	case "unpaired":
		return feature.PairCount == 0
	}
	return false
}

func featureHasMirrorStatus(feature *featureExplorerFeature, status string) bool {
	match := func(pair *explorerPair) bool {
		value := strings.ToLower(strings.TrimSpace(pair.MirrorStatus))
		if value == "" {
			return false
		}
		if status == "supported" {
			return strings.HasPrefix(value, "supported")
		}
		return value == status
	}
	for _, pair := range feature.PairsLight {
		if match(pair) {
			return true
		}
	}
	for _, pair := range feature.PairsHeavy {
		if match(pair) {
			return true
		}
	}
	return false
}

func featureMatchesFilter(feature *featureExplorerFeature, filter FeatureExplorerFilter, query string) bool {
	if feature.SamplesDetected < filter.MinDetected {
		return false
	}
	if query != "" && !strings.Contains(feature.searchText, query) {
		return false
	}
	if !featureMatchesPreset(feature, filter.Preset) {
		return false
	}
	if filter.Annotation != "" {
		switch filter.Annotation {
		case "spectrum":
			if len(feature.SpectrumCandidates) == 0 {
				return false
			}
		case "compound":
			if len(feature.CompoundCandidates) == 0 {
				return false
			}
		case "annotated":
			if len(feature.SpectrumCandidates) == 0 && len(feature.CompoundCandidates) == 0 {
				return false
			}
		case "supported":
			if feature.BestAnnotationStatus != "ms2_supported" {
				return false
			}
		case "weak":
			if feature.BestAnnotationStatus != "ms2_weak" {
				return false
			}
		case "rejected":
			if feature.BestAnnotationStatus != "ms2_rejected" {
				return false
			}
		case "none":
			if len(feature.SpectrumCandidates) > 0 || len(feature.CompoundCandidates) > 0 {
				return false
			}
		}
	}
	if filter.Mirror != "" && !featureHasMirrorStatus(feature, filter.Mirror) {
		return false
	}
	if filter.Network != "" {
		switch filter.Network {
		case "component":
			if feature.ComponentID == "" {
				return false
			}
		case "edge":
			if feature.EdgeCount == 0 {
				return false
			}
		case "none":
			if feature.ComponentID != "" || feature.EdgeCount > 0 {
				return false
			}
		}
	}
	if filter.Review != "" {
		switch filter.Review {
		case "reviewed":
			if len(feature.Reviews) == 0 {
				return false
			}
		case "accepted":
			if feature.ReviewAccepted == 0 {
				return false
			}
		case "rejected":
			if feature.ReviewRejected == 0 {
				return false
			}
		case "deferred":
			if feature.ReviewDeferred == 0 {
				return false
			}
		case "none":
			if len(feature.Reviews) > 0 {
				return false
			}
		}
	}
	return true
}

func sortFeatureExplorerRows(features []*featureExplorerFeature, sortKey string) {
	sort.SliceStable(features, func(i, j int) bool {
		left, right := features[i], features[j]
		switch sortKey {
		case "mz":
			if left.MZ != right.MZ {
				return left.MZ < right.MZ
			}
		case "rt":
			if left.RTSeconds != right.RTSeconds {
				return left.RTSeconds < right.RTSeconds
			}
		case "intensity":
			if left.Intensity != right.Intensity {
				return left.Intensity > right.Intensity
			}
		case "detected":
			if left.SamplesDetected != right.SamplesDetected {
				return left.SamplesDetected > right.SamplesDetected
			}
		case "ms2":
			lm, rm := featureMS2EvidenceCount(left), featureMS2EvidenceCount(right)
			if lm != rm {
				return lm > rm
			}
		case "annotation":
			if left.BestCosine != right.BestCosine {
				return left.BestCosine > right.BestCosine
			}
		}
		return left.Index < right.Index
	})
}

func featureExplorerFileStamp(path string) string {
	info, err := os.Stat(path)
	if err != nil {
		return path + ":missing"
	}
	return fmt.Sprintf("%s:%d:%d", path, info.Size(), info.ModTime().UnixNano())
}

func featureExplorerAssignmentsStamp(dir string) string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return dir + ":missing"
	}
	parts := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(strings.ToLower(entry.Name()), ".assignments.csv") {
			continue
		}
		parts = append(parts, featureExplorerFileStamp(filepath.Join(dir, entry.Name())))
	}
	sort.Strings(parts)
	return strings.Join(parts, "|")
}

func featureExplorerStamp(run *Run, pol string, job *Job) string {
	paths := []string{
		activeConsensusPath(run, pol),
		filepath.Join(run.RunDir, "consensus", pol+".tsv"),
		filepath.Join(run.RunDir, "isotope", pol, "light-heavy-pairs.csv"),
		filepath.Join(run.RunDir, "isotope", pol, "isotopes.csv"),
		filepath.Join(run.RunDir, "isotope", pol, "monoisotopic-features.csv"),
		filepath.Join(run.RunDir, "mirror", pol, "light-heavy-pairs-with-ms2.csv"),
		filepath.Join(run.RunDir, "network", pol, "network-nodes.csv"),
		filepath.Join(run.RunDir, "network", pol, "network-edges.csv"),
		filepath.Join(run.RunDir, "network", pol, "network-components.csv"),
	}
	parts := make([]string, 0, len(paths)+4)
	for _, path := range paths {
		parts = append(parts, featureExplorerFileStamp(path))
	}
	parts = append(parts, featureExplorerAssignmentsStamp(filepath.Join(run.RunDir, "associate", "assignments", pol)))
	if job != nil {
		outDir, _ := stringParam(job.Request, "out_dir", false, "")
		parts = append(parts, job.ID, featureExplorerFileStamp(filepath.Join(outDir, "library-candidates.csv")),
			featureExplorerFileStamp(filepath.Join(outDir, "library-compounds-candidates.csv")))
	} else {
		parts = append(parts, "no-library-job")
	}
	return strings.Join(parts, "||")
}

func (m *Manager) featureExplorerIndex(run *Run, pol string) (*featureExplorerIndex, error) {
	job, found := m.latestLibraryJob(run.ID, pol)
	var libraryJob *Job
	if found {
		libraryJob = job
	}
	stamp := featureExplorerStamp(run, pol, libraryJob)
	m.featureMu.Lock()
	defer m.featureMu.Unlock()
	if m.featureCache != nil && m.featureCacheKey == stamp {
		return m.featureCache, nil
	}
	index, err := buildFeatureExplorerIndex(m, run, pol, libraryJob)
	if err != nil {
		return nil, err
	}
	m.featureCache = index
	m.featureCacheKey = stamp
	return index, nil
}

// RunFeatureExplorer returns a filtered, sorted and paginated feature evidence
// table joining consensus, assignment scans, isotope/mirror pairs, network
// nodes/edges and library annotation candidates for one run polarity.
func (m *Manager) RunFeatureExplorer(runID string, filter FeatureExplorerFilter) (map[string]any, error) {
	run, ok := m.store.GetRun(runID)
	if !ok {
		return nil, notFoundf("run %q not found", runID)
	}
	pol, err := runStepPolarity(run, filter.Polarity)
	if err != nil {
		return nil, err
	}
	filter, err = normalizeFeatureExplorerFilter(filter)
	if err != nil {
		return nil, err
	}
	out := map[string]any{"run_id": runID, "polarity": pol, "available": false}
	if _, err := os.Stat(activeConsensusPath(run, pol)); err != nil {
		out["reason"] = "Consensus features are not available for this run and polarity yet."
		return out, nil
	}
	index, err := m.featureExplorerIndex(run, pol)
	if err != nil {
		return nil, err
	}
	query := strings.ToLower(strings.TrimSpace(filter.Q))
	matches := make([]*featureExplorerFeature, 0, len(index.Features))
	for _, feature := range index.Features {
		if featureMatchesFilter(feature, filter, query) {
			matches = append(matches, feature)
		}
	}
	sortFeatureExplorerRows(matches, filter.Sort)
	total := len(matches)
	rows := make([]featureExplorerRow, 0)
	if filter.Offset < total {
		end := filter.Offset + filter.Limit
		if end > total {
			end = total
		}
		for _, feature := range matches[filter.Offset:end] {
			rows = append(rows, featureRow(feature))
		}
	}
	out["available"] = true
	out["summary"] = index.Summary
	out["artifacts"] = index.Artifacts
	if len(index.Warnings) > 0 {
		out["warnings"] = index.Warnings
	}
	out["filter"] = map[string]any{
		"q": query, "preset": filter.Preset, "annotation": filter.Annotation, "mirror": filter.Mirror,
		"network": filter.Network, "review": filter.Review, "sort": filter.Sort, "min_detected": filter.MinDetected,
	}
	out["table"] = map[string]any{
		"total": total, "all_total": len(index.Features), "offset": filter.Offset,
		"limit": filter.Limit, "sort": filter.Sort, "rows": rows,
	}
	return out, nil
}

type featurePairDetail struct {
	Direction           string        `json:"direction"`
	PartnerFeatureIndex int           `json:"partner_feature_index"`
	Pair                *explorerPair `json:"pair"`
}

func pairDetails(feature *featureExplorerFeature, pairs []*explorerPair, direction string, limit int) ([]featurePairDetail, bool) {
	out := make([]featurePairDetail, 0, len(pairs))
	truncated := false
	for _, pair := range pairs {
		if len(out) >= limit {
			truncated = true
			break
		}
		partner := pair.LightFeatureIndex
		if direction == "light" {
			partner = pair.HeavyFeatureIndex
		}
		out = append(out, featurePairDetail{Direction: direction, PartnerFeatureIndex: partner, Pair: pair})
	}
	return out, truncated
}

// RunFeatureExplorerDetail returns all joined evidence for one consensus
// feature index, with bounded list sizes for large pair/edge/scan sets.
func (m *Manager) RunFeatureExplorerDetail(runID string, featureIndex int, polarity string) (map[string]any, error) {
	run, ok := m.store.GetRun(runID)
	if !ok {
		return nil, notFoundf("run %q not found", runID)
	}
	if featureIndex < 0 {
		return nil, invalidf("feature_index must be >= 0")
	}
	pol, err := runStepPolarity(run, polarity)
	if err != nil {
		return nil, err
	}
	out := map[string]any{"run_id": runID, "polarity": pol, "available": false}
	if _, err := os.Stat(activeConsensusPath(run, pol)); err != nil {
		out["reason"] = "Consensus features are not available for this run and polarity yet."
		return out, nil
	}
	index, err := m.featureExplorerIndex(run, pol)
	if err != nil {
		return nil, err
	}
	if featureIndex >= len(index.Features) {
		return nil, notFoundf("feature %d not found for run %s polarity %s", featureIndex, runID, pol)
	}
	feature := index.Features[featureIndex]

	pairsLight, lightTruncated := pairDetails(feature, feature.PairsLight, "light", 100)
	pairsHeavy, heavyTruncated := pairDetails(feature, feature.PairsHeavy, "heavy", 100)
	scans := feature.MatchedScans
	if scans == nil {
		scans = []explorerScan{}
	}
	scanTruncated := false
	if len(scans) > 50 {
		scans = scans[:50]
		scanTruncated = true
	}
	edges := make([]featureEdgeDetail, 0)
	edgeTruncated := false
	for _, edge := range index.Edges {
		if edge.From != feature.Index && edge.To != feature.Index {
			continue
		}
		if len(edges) >= 50 {
			edgeTruncated = true
			break
		}
		other := edge.To
		if edge.From == feature.Index {
			other = edge.To
		} else {
			other = edge.From
		}
		edges = append(edges, featureEdgeDetail{explorerEdge: edge, OtherFeatureIndex: other})
	}
	spectrumCandidates := feature.SpectrumCandidates
	if spectrumCandidates == nil {
		spectrumCandidates = []explorerSpectrumCandidate{}
	}
	spectrumTruncated := false
	if len(spectrumCandidates) > 20 {
		spectrumCandidates = spectrumCandidates[:20]
		spectrumTruncated = true
	}
	compoundCandidates := feature.CompoundCandidates
	if compoundCandidates == nil {
		compoundCandidates = []explorerCompoundCandidate{}
	}
	compoundTruncated := false
	if len(compoundCandidates) > 20 {
		compoundCandidates = compoundCandidates[:20]
		compoundTruncated = true
	}
	reviews := feature.Reviews
	if reviews == nil {
		reviews = []*LibraryReview{}
	}
	node := map[string]any{
		"feature_index": feature.Index, "mz": feature.MZ, "rt_seconds": feature.RTSeconds,
		"charge": feature.Charge, "c12_fraction": feature.C12Fraction, "c13_fraction": feature.C13Fraction,
		"median_intensity": feature.MedianIntensity, "isotope_chain_start": feature.NodeChainStart,
		"isotope_relationship_evidence": feature.NodeRelationship, "isotope_parent_index": feature.NodeParentIndex,
		"component_id": feature.ComponentID, "component_size": feature.ComponentSize,
		"representative": feature.Representative, "representative_reason": feature.RepresentativeReason,
		"recurrent_cluster_id": feature.RecurrentClusterID, "recurrent_member_count": feature.RecurrentMemberCount,
		"recurrent_rt_span": feature.RecurrentRTSpan,
	}
	var component map[string]string
	if feature.ComponentID != "" {
		component = index.Components[feature.ComponentID]
	}
	out["available"] = true
	out["warnings"] = index.Warnings
	out["feature"] = map[string]any{
		"feature_index": feature.Index, "mz": feature.MZ, "rt_seconds": feature.RTSeconds,
		"charge": feature.Charge, "intensity_cf": feature.Intensity, "width_cf": feature.WidthCF,
		"quality_cf": feature.QualityCF, "samples_detected": feature.SamplesDetected,
		"samples_total": len(feature.Samples), "samples": feature.Samples,
		"isotope": map[string]any{
			"record": feature.Isotope, "monoisotopic_status": feature.MonoisotopicStatus,
			"chain_length": feature.MonoisotopicChainLength, "isotope_children": feature.MonoisotopicChildren,
		},
		"pairs": map[string]any{
			"as_light": pairsLight, "as_heavy": pairsHeavy,
			"as_light_truncated": lightTruncated, "as_heavy_truncated": heavyTruncated,
			"pair_count": feature.PairCount, "clean_pair_count": feature.CleanPairCount,
			"best_mirror_status": feature.BestMirrorStatus, "best_mirror_cosine": feature.BestMirrorCosine,
		},
		"ms2": map[string]any{
			"scan_count": len(feature.MatchedScans), "sample_count": featureMS2SampleCount(feature),
			"scans": scans, "scans_truncated": scanTruncated,
			"assignment_mz_tol_ppm":     featureExplorerMZTolPPM,
			"assignment_rt_tol_seconds": featureExplorerRTTolSeconds,
			"note":                      "MS2 scans are geometry lookups to per-sample best-owner assignment features within 10 ppm and 5 s; they are not a new assignment and may be shared by features within tolerance.",
		},
		"network": map[string]any{
			"present": feature.NodePresent, "node": node, "component": component,
			"edge_count": feature.EdgeCount, "core_edge_count": feature.CoreEdgeCount,
			"edges": edges, "edges_truncated": edgeTruncated,
		},
		"annotation": map[string]any{
			"job_id":              index.LibraryJobID,
			"spectrum_candidates": spectrumCandidates, "spectrum_candidates_truncated": spectrumTruncated,
			"compound_candidates": compoundCandidates, "compound_candidates_truncated": compoundTruncated,
			"reviews": reviews,
		},
	}
	return out, nil
}
