package jobs

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// ConsensusFilterOptions mirrors the opt-in thresholds of
// scripts/filter_consensus.py. Zero values are no-ops except MaxBlankFraction
// (default 1.0 = disabled) and blank tolerances.
type ConsensusFilterOptions struct {
	MinQCFraction           float64  `json:"min_qc_fraction"`
	MinC12Fraction          float64  `json:"min_c12_fraction"`
	MinC13Fraction          float64  `json:"min_c13_fraction"`
	MinLabeledGroupFraction float64  `json:"min_labeled_group_fraction"`
	MinBiologicalFraction   float64  `json:"min_biological_fraction"`
	MinBioMedianIntensity   float64  `json:"min_bio_median_intensity"`
	MinBioMedianQuantile    float64  `json:"min_bio_median_quantile"`
	MaxBlankFraction        float64  `json:"max_blank_fraction"`
	MaxBlankRatio           *float64 `json:"max_blank_ratio"`
	BlankMzTolPPM           float64  `json:"blank_mz_tol_ppm"`
	BlankRTTolSeconds       float64  `json:"blank_rt_tol_seconds"`
}

type ConsensusFilterPreset struct {
	ID          string
	Label       string
	Description string
	Options     ConsensusFilterOptions
}

func ratioPtr(value float64) *float64 { return &value }

func defaultConsensusFilterOptions() ConsensusFilterOptions {
	return ConsensusFilterOptions{
		MaxBlankFraction:  1.0,
		BlankMzTolPPM:     10.0,
		BlankRTTolSeconds: 6.0,
	}
}

func consensusFilterPresets() []ConsensusFilterPreset {
	base := defaultConsensusFilterOptions()
	with := func(mutate func(*ConsensusFilterOptions)) ConsensusFilterOptions {
		opt := base
		mutate(&opt)
		return opt
	}
	return []ConsensusFilterPreset{
		{ID: "full", Label: "Full (no filter)", Description: "Keep every consensus feature; no filtered-consensus artifact is written.", Options: base},
		{ID: "labeled", Label: "Labeled", Description: "Labeled-group fraction ≥ 0.5 (max of C12/C13 presence).", Options: with(func(o *ConsensusFilterOptions) { o.MinLabeledGroupFraction = 0.5 })},
		{ID: "labeled-no-blank", Label: "Labeled, no blank hits", Description: "Labeled-group ≥ 0.5 and no blank featureXML hit.", Options: with(func(o *ConsensusFilterOptions) {
			o.MinLabeledGroupFraction = 0.5
			o.MaxBlankFraction = 0.0
		})},
		{ID: "labeled-qc", Label: "Labeled + QC", Description: "Labeled-group ≥ 0.5 and detected in ≥ 0.5 of QC samples.", Options: with(func(o *ConsensusFilterOptions) {
			o.MinLabeledGroupFraction = 0.5
			o.MinQCFraction = 0.5
		})},
		{ID: "labeled-qc-no-blank", Label: "Labeled + QC, no blank hits", Description: "Labeled-group ≥ 0.5, QC fraction ≥ 0.5 and no blank hit.", Options: with(func(o *ConsensusFilterOptions) {
			o.MinLabeledGroupFraction = 0.5
			o.MinQCFraction = 0.5
			o.MaxBlankFraction = 0.0
		})},
		{ID: "labeled-qc-ratio", Label: "Labeled + QC, blank ratio ≤ 0.1", Description: "Labeled-group ≥ 0.5, QC fraction ≥ 0.5 and blank max / biological median ≤ 0.1.", Options: with(func(o *ConsensusFilterOptions) {
			o.MinLabeledGroupFraction = 0.5
			o.MinQCFraction = 0.5
			o.MaxBlankRatio = ratioPtr(0.1)
		})},
		{ID: "labeled-qc-no-blank-int25", Label: "Labeled + QC, no blank, intensity q25", Description: "labeled-qc-no-blank plus biological median intensity ≥ q25 of base-passing features.", Options: with(func(o *ConsensusFilterOptions) {
			o.MinLabeledGroupFraction = 0.5
			o.MinQCFraction = 0.5
			o.MaxBlankFraction = 0.0
			o.MinBioMedianQuantile = 0.25
		})},
		{ID: "bio-qc", Label: "Biological + QC", Description: "Biological fraction ≥ 0.5 and QC fraction ≥ 0.5.", Options: with(func(o *ConsensusFilterOptions) {
			o.MinBiologicalFraction = 0.5
			o.MinQCFraction = 0.5
		})},
		{ID: "bio-qc-no-blank", Label: "Biological + QC, no blank hits", Description: "Biological fraction ≥ 0.5, QC fraction ≥ 0.5 and no blank hit.", Options: with(func(o *ConsensusFilterOptions) {
			o.MinBiologicalFraction = 0.5
			o.MinQCFraction = 0.5
			o.MaxBlankFraction = 0.0
		})},
		{ID: "c12-no-blank", Label: "C12 only, no blank hits (legacy comparison)", Description: "C12 fraction ≥ 0.5 and no blank hit; legacy comparison only, not suitable as isotope-network input.", Options: with(func(o *ConsensusFilterOptions) {
			o.MinC12Fraction = 0.5
			o.MaxBlankFraction = 0.0
		})},
		{ID: "c12-qc-no-blank", Label: "C12 + QC, no blank hits (legacy comparison)", Description: "C12 fraction ≥ 0.5, QC fraction ≥ 0.5 and no blank hit; legacy comparison only.", Options: with(func(o *ConsensusFilterOptions) {
			o.MinC12Fraction = 0.5
			o.MinQCFraction = 0.5
			o.MaxBlankFraction = 0.0
		})},
	}
}

func consensusFilterPresetByID(id string) (ConsensusFilterPreset, bool) {
	normalized := strings.ToLower(strings.TrimSpace(id))
	if normalized == "" {
		normalized = "full"
	}
	for _, preset := range consensusFilterPresets() {
		if preset.ID == normalized {
			return preset, true
		}
	}
	return ConsensusFilterPreset{}, false
}

func validateConsensusFilterOptions(opt ConsensusFilterOptions) error {
	check01 := func(name string, value float64) error {
		if math.IsNaN(value) || math.IsInf(value, 0) || value < 0 || value > 1 {
			return fmt.Errorf("%s must be in 0..1", name)
		}
		return nil
	}
	for _, pair := range []struct {
		name  string
		value float64
	}{
		{"min_qc_fraction", opt.MinQCFraction},
		{"min_c12_fraction", opt.MinC12Fraction},
		{"min_c13_fraction", opt.MinC13Fraction},
		{"min_labeled_group_fraction", opt.MinLabeledGroupFraction},
		{"min_biological_fraction", opt.MinBiologicalFraction},
		{"min_bio_median_quantile", opt.MinBioMedianQuantile},
		{"max_blank_fraction", opt.MaxBlankFraction},
	} {
		if err := check01(pair.name, pair.value); err != nil {
			return err
		}
	}
	if math.IsNaN(opt.MinBioMedianIntensity) || math.IsInf(opt.MinBioMedianIntensity, 0) || opt.MinBioMedianIntensity < 0 {
		return fmt.Errorf("min_bio_median_intensity must be >= 0")
	}
	if opt.MaxBlankRatio != nil && (math.IsNaN(*opt.MaxBlankRatio) || math.IsInf(*opt.MaxBlankRatio, 0) || *opt.MaxBlankRatio < 0) {
		return fmt.Errorf("max_blank_ratio must be >= 0")
	}
	if math.IsNaN(opt.BlankMzTolPPM) || math.IsInf(opt.BlankMzTolPPM, 0) || opt.BlankMzTolPPM <= 0 {
		return fmt.Errorf("blank_mz_tol_ppm must be > 0")
	}
	if math.IsNaN(opt.BlankRTTolSeconds) || math.IsInf(opt.BlankRTTolSeconds, 0) || opt.BlankRTTolSeconds < 0 {
		return fmt.Errorf("blank_rt_tol_seconds must be >= 0")
	}
	return nil
}

func consensusFilterOptionsNeedBlanks(opt ConsensusFilterOptions) bool {
	return opt.MaxBlankFraction < 1.0 || opt.MaxBlankRatio != nil
}

func consensusFilterIsNoop(opt ConsensusFilterOptions) bool {
	return opt.MinQCFraction == 0 && opt.MinC12Fraction == 0 && opt.MinC13Fraction == 0 &&
		opt.MinLabeledGroupFraction == 0 && opt.MinBiologicalFraction == 0 &&
		opt.MinBioMedianIntensity == 0 && opt.MinBioMedianQuantile == 0 &&
		opt.MaxBlankFraction >= 1.0 && opt.MaxBlankRatio == nil
}

func parseConsensusFilterParams(params map[string]any) (ConsensusFilterOptions, string, error) {
	filter, err := paramsMap(params, "filter")
	if err != nil {
		return ConsensusFilterOptions{}, "", invalidf("filter must be an object")
	}
	if len(filter) == 0 {
		return defaultConsensusFilterOptions(), "full", nil
	}
	presetID, err := stringParam(filter, "preset", false, "full")
	if err != nil {
		return ConsensusFilterOptions{}, "", invalidf("filter.preset must be a string")
	}
	presetID = strings.ToLower(strings.TrimSpace(presetID))
	if presetID == "" {
		presetID = "full"
	}
	preset, ok := consensusFilterPresetByID(presetID)
	if !ok {
		return ConsensusFilterOptions{}, "", invalidf("unknown QC filter preset %q", presetID)
	}
	options := preset.Options
	numeric := []struct {
		key    string
		target *float64
	}{
		{"min_qc_fraction", &options.MinQCFraction},
		{"min_c12_fraction", &options.MinC12Fraction},
		{"min_c13_fraction", &options.MinC13Fraction},
		{"min_labeled_group_fraction", &options.MinLabeledGroupFraction},
		{"min_biological_fraction", &options.MinBiologicalFraction},
		{"min_bio_median_intensity", &options.MinBioMedianIntensity},
		{"min_bio_median_quantile", &options.MinBioMedianQuantile},
		{"max_blank_fraction", &options.MaxBlankFraction},
		{"blank_mz_tol_ppm", &options.BlankMzTolPPM},
		{"blank_rt_tol_seconds", &options.BlankRTTolSeconds},
	}
	for _, field := range numeric {
		if _, exists := filter[field.key]; !exists {
			continue
		}
		value, err := floatParam(filter, field.key, *field.target)
		if err != nil {
			return ConsensusFilterOptions{}, "", invalidf("filter.%s must be a number", field.key)
		}
		*field.target = value
	}
	if raw, exists := filter["max_blank_ratio"]; exists {
		if raw == nil || raw == "" {
			options.MaxBlankRatio = nil
		} else {
			value, err := floatParam(filter, "max_blank_ratio", 0)
			if err != nil {
				return ConsensusFilterOptions{}, "", invalidf("filter.max_blank_ratio must be a number")
			}
			options.MaxBlankRatio = ratioPtr(value)
		}
	}
	if err := validateConsensusFilterOptions(options); err != nil {
		return ConsensusFilterOptions{}, "", invalidf("filter: %v", err)
	}
	return options, presetID, nil
}

type blankXMLFeature struct {
	Positions []struct {
		Dim   string `xml:"dim,attr"`
		Value string `xml:",chardata"`
	} `xml:"position"`
	Intensity string `xml:"intensity"`
}

type blankFeature struct {
	MZ        float64
	RTSeconds float64
	Intensity float64
}

type blankSample struct {
	Path     string
	SHA256   string
	Features []blankFeature
	MZs      []float64
}

func decodeFeatureXML(data []byte, dst any) error {
	decoder := xml.NewDecoder(bytes.NewReader(data))
	decoder.CharsetReader = func(charset string, input io.Reader) (io.Reader, error) {
		switch strings.ToLower(strings.TrimSpace(charset)) {
		case "iso-8859-1", "latin1", "latin-1", "windows-1252":
			raw, err := io.ReadAll(input)
			if err != nil {
				return nil, err
			}
			var builder strings.Builder
			for _, b := range raw {
				builder.WriteRune(rune(b))
			}
			return strings.NewReader(builder.String()), nil
		default:
			return input, nil
		}
	}
	return decoder.Decode(dst)
}

func readBlankFeatureXML(path string) (*blankSample, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var nested struct {
		FeatureLists []struct {
			Features []blankXMLFeature `xml:"feature"`
		} `xml:"featureList"`
	}
	features := make([]blankXMLFeature, 0)
	if err := decodeFeatureXML(data, &nested); err == nil && len(nested.FeatureLists) > 0 {
		for _, list := range nested.FeatureLists {
			features = append(features, list.Features...)
		}
	} else {
		var flat struct {
			Features []blankXMLFeature `xml:"feature"`
		}
		if err := decodeFeatureXML(data, &flat); err != nil {
			return nil, fmt.Errorf("parse featureXML %s: %w", filepath.Base(path), err)
		}
		features = append(features, flat.Features...)
	}
	out := &blankSample{Path: path}
	if sum, err := sha256File(path); err == nil {
		out.SHA256 = sum
	}
	for _, raw := range features {
		var rt, mz *float64
		for _, pos := range raw.Positions {
			value := strings.TrimSpace(pos.Value)
			parsed, err := strconv.ParseFloat(value, 64)
			if err != nil {
				continue
			}
			switch pos.Dim {
			case "0":
				v := parsed
				rt = &v
			case "1":
				v := parsed
				mz = &v
			}
		}
		intensity, _ := strconv.ParseFloat(strings.TrimSpace(raw.Intensity), 64)
		if rt == nil || mz == nil || math.IsNaN(*mz) || math.IsInf(*mz, 0) || *mz <= 0 ||
			math.IsNaN(*rt) || math.IsInf(*rt, 0) || *rt < 0 {
			continue
		}
		if math.IsNaN(intensity) || math.IsInf(intensity, 0) {
			intensity = 0
		}
		out.Features = append(out.Features, blankFeature{MZ: *mz, RTSeconds: *rt, Intensity: intensity})
	}
	sort.Slice(out.Features, func(i, j int) bool { return out.Features[i].MZ < out.Features[j].MZ })
	out.MZs = make([]float64, len(out.Features))
	for i, feature := range out.Features {
		out.MZs[i] = feature.MZ
	}
	return out, nil
}

func blankMatchIntensity(blank *blankSample, mz, rt, mzTolPPM, rtTolSeconds float64) float64 {
	window := mz * mzTolPPM * 1e-6
	start := sort.SearchFloat64s(blank.MZs, mz-window)
	best := 0.0
	for i := start; i < len(blank.Features) && blank.Features[i].MZ <= mz+window; i++ {
		feature := blank.Features[i]
		if math.Abs(feature.RTSeconds-rt) <= rtTolSeconds && feature.Intensity > best {
			best = feature.Intensity
		}
	}
	return best
}

type consensusFilterSample struct {
	Index    int
	Filename string
	Group    string
}

type consensusFilterRecord struct {
	LineIndex      int
	InputIndex     int
	MZ             float64
	RTSeconds      float64
	Charge         int
	Intensities    map[int]float64
	Median         float64
	blankMatched   int
	blankMax       float64
	blankFraction  float64
	blankRatio     *float64
	passQC         bool
	passC12        bool
	passC13        bool
	passLabeled    bool
	passBiological bool
	passIntensity  bool
	passBlankFrac  bool
	passBlankRatio bool
	passed         bool
	outputIndex    int
	c12Fraction    float64
	c13Fraction    float64
	labeledFrac    float64
	bioFraction    float64
	qcFraction     float64
	bioPositive    int
}

type consensusFilterSummary struct {
	Tool            string                       `json:"tool"`
	Preset          string                       `json:"preset"`
	GeneratedAt     string                       `json:"generated_at"`
	Input           string                       `json:"input"`
	InputSHA256     string                       `json:"input_sha256"`
	Output          string                       `json:"output,omitempty"`
	OutputSHA256    string                       `json:"output_sha256,omitempty"`
	Notes           string                       `json:"notes"`
	Samples         map[string]int               `json:"samples"`
	BlankFeatureXML []ConsensusFilterBlankInfo   `json:"blank_featurexml"`
	Options         ConsensusFilterOptions       `json:"options"`
	Intensity       ConsensusFilterIntensityInfo `json:"intensity_threshold"`
	Counts          ConsensusFilterCounts        `json:"counts"`
}

type ConsensusFilterBlankInfo struct {
	Path     string `json:"path"`
	SHA256   string `json:"sha256"`
	Features int    `json:"features"`
}

type ConsensusFilterIntensityInfo struct {
	QuantileValue             float64 `json:"quantile_value"`
	EffectiveFloor            float64 `json:"effective_floor"`
	PositiveBiologicalMedians int     `json:"positive_biological_medians"`
}

type ConsensusFilterCounts struct {
	FeaturesIn      int            `json:"features_in"`
	FeaturesOut     int            `json:"features_out"`
	InvalidRows     int            `json:"invalid_rows"`
	DroppedByFilter map[string]int `json:"dropped_by_filter"`
}

type consensusFilterResult struct {
	Summary      consensusFilterSummary
	FilteredData []byte
	AuditHeader  []string
	AuditRows    [][]string
	OutDir       string
}

var consensusFilterAuditFields = []string{
	"input_feature_index", "output_feature_index", "mz", "rt_seconds", "charge",
	"c12_fraction", "c13_fraction", "labeled_group_fraction", "qc_fraction",
	"biological_fraction", "biological_positive", "biological_median_intensity",
	"blank_samples", "blank_samples_matched", "blank_fraction", "blank_max_intensity",
	"blank_ratio", "pass_qc", "pass_c12_fraction", "pass_c13_fraction",
	"pass_labeled_group_fraction", "pass_biological_fraction", "pass_intensity",
	"pass_blank_fraction", "pass_blank_ratio", "passed",
}

func consensusSampleGroup(filename string) string {
	name := strings.ToLower(strings.ReplaceAll(filename, "\\", "/"))
	switch {
	case strings.Contains(name, "c12"):
		return "c12"
	case strings.Contains(name, "c13"):
		return "c13"
	case strings.Contains(name, "qc"):
		return "qc"
	case strings.Contains(name, "isneg") || strings.Contains(name, "ispos") || strings.Contains(name, "/is"):
		return "is"
	case strings.Contains(name, "bk") || strings.Contains(name, "blank"):
		return "blank"
	default:
		return "other"
	}
}

func splitLinesKeepEnds(text string) []string {
	lines := make([]string, 0)
	start := 0
	for i := 0; i < len(text); i++ {
		if text[i] == '\n' {
			lines = append(lines, text[start:i+1])
			start = i + 1
		}
	}
	if start < len(text) {
		lines = append(lines, text[start:])
	}
	return lines
}

func consensusFilterFraction(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	positive := 0
	for _, value := range values {
		if value > 0 {
			positive++
		}
	}
	return float64(positive) / float64(len(values))
}

func consensusFilterQuantile(sortedValues []float64, q float64) float64 {
	if len(sortedValues) == 0 || q <= 0 {
		return 0
	}
	position := float64(len(sortedValues)-1) * q
	lower := int(math.Floor(position))
	upper := lower + 1
	if upper >= len(sortedValues) {
		upper = len(sortedValues) - 1
	}
	weight := position - float64(lower)
	return sortedValues[lower] + (sortedValues[upper]-sortedValues[lower])*weight
}

func formatConsensusFloat(value float64, precision int) string {
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return ""
	}
	return strconv.FormatFloat(value, 'g', precision, 64)
}

func computeConsensusFilter(consensusPath string, blankPaths []string, options ConsensusFilterOptions, preset string) (*consensusFilterResult, error) {
	if err := validateConsensusFilterOptions(options); err != nil {
		return nil, invalidf("invalid QC filter options: %v", err)
	}
	if consensusFilterOptionsNeedBlanks(options) && len(blankPaths) == 0 {
		return nil, invalidf("QC filter requires at least one blank sample featureXML")
	}
	raw, err := os.ReadFile(consensusPath)
	if err != nil {
		return nil, err
	}
	absInput, _ := filepath.Abs(consensusPath)
	lines := splitLinesKeepEnds(string(raw))
	samples := make([]consensusFilterSample, 0)
	columns := map[string]int{}
	records := make([]*consensusFilterRecord, 0)
	invalidRows := 0
	inputIndex := 0
	headerSeen := false
	for lineIndex, line := range lines {
		body := strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r")
		if strings.HasPrefix(body, "#CONSENSUS\t") {
			fields := strings.Split(body, "\t")[1:]
			for i, name := range fields {
				columns[strings.TrimPrefix(name, "\ufeff")] = i
			}
			headerSeen = true
			continue
		}
		if strings.HasPrefix(body, "MAP\t") {
			fields := strings.Split(body, "\t")
			if len(fields) >= 3 {
				idx, err := strconv.Atoi(strings.TrimSpace(fields[1]))
				if err != nil {
					continue
				}
				filename := strings.TrimSpace(fields[2])
				samples = append(samples, consensusFilterSample{Index: idx, Filename: filename, Group: consensusSampleGroup(filename)})
			}
			continue
		}
		if !strings.HasPrefix(body, "CONSENSUS\t") {
			continue
		}
		if !headerSeen {
			return nil, fmt.Errorf("consensus data row appears before the #CONSENSUS header")
		}
		fields := strings.Split(body, "\t")[1:]
		field := func(name string) string {
			pos, ok := columns[name]
			if !ok || pos >= len(fields) {
				return ""
			}
			return fields[pos]
		}
		mz, err1 := strconv.ParseFloat(strings.TrimSpace(field("mz_cf")), 64)
		rt, err2 := strconv.ParseFloat(strings.TrimSpace(field("rt_cf")), 64)
		if err1 != nil || err2 != nil || math.IsNaN(mz) || math.IsInf(mz, 0) || mz <= 0 ||
			math.IsNaN(rt) || math.IsInf(rt, 0) || rt < 0 {
			invalidRows++
			continue
		}
		charge := 0
		if value, err := strconv.ParseFloat(strings.TrimSpace(field("charge_cf")), 64); err == nil && !math.IsNaN(value) && !math.IsInf(value, 0) {
			charge = int(math.Round(value))
		}
		intensities := map[int]float64{}
		for _, sample := range samples {
			value, err := strconv.ParseFloat(strings.TrimSpace(field(fmt.Sprintf("intensity_%d", sample.Index))), 64)
			if err == nil && !math.IsNaN(value) && !math.IsInf(value, 0) && value > 0 {
				intensities[sample.Index] = value
			}
		}
		records = append(records, &consensusFilterRecord{
			LineIndex: lineIndex, InputIndex: inputIndex, MZ: mz, RTSeconds: rt,
			Charge: charge, Intensities: intensities,
		})
		inputIndex++
	}
	if !headerSeen {
		return nil, fmt.Errorf("consensus table has no #CONSENSUS header")
	}
	if len(samples) == 0 {
		return nil, fmt.Errorf("consensus table has no MAP sample rows")
	}
	groups := map[string][]consensusFilterSample{}
	for _, sample := range samples {
		groups[sample.Group] = append(groups[sample.Group], sample)
	}
	biological := append(append([]consensusFilterSample{}, groups["c12"]...), groups["c13"]...)
	sort.Slice(biological, func(i, j int) bool { return biological[i].Index < biological[j].Index })
	c12, c13, qc, standard := groups["c12"], groups["c13"], groups["qc"], groups["is"]
	if options.MinQCFraction > 0 && len(qc) == 0 {
		return nil, invalidf("min_qc_fraction is set but the table has no QC samples")
	}
	if options.MinBiologicalFraction > 0 && len(biological) == 0 {
		return nil, invalidf("min_biological_fraction is set but the table has no C12/C13 samples")
	}
	if options.MinC12Fraction > 0 && len(c12) == 0 {
		return nil, invalidf("min_c12_fraction is set but the table has no C12 samples")
	}
	if options.MinC13Fraction > 0 && len(c13) == 0 {
		return nil, invalidf("min_c13_fraction is set but the table has no C13 samples")
	}
	if options.MinLabeledGroupFraction > 0 && len(c12) == 0 && len(c13) == 0 {
		return nil, invalidf("min_labeled_group_fraction is set but the table has no C12/C13 samples")
	}
	blanks := make([]*blankSample, 0, len(blankPaths))
	for _, path := range blankPaths {
		blank, err := readBlankFeatureXML(path)
		if err != nil {
			return nil, err
		}
		blanks = append(blanks, blank)
	}
	for _, record := range records {
		values := make([]float64, 0, len(biological))
		for _, sample := range biological {
			if value := record.Intensities[sample.Index]; value > 0 {
				values = append(values, value)
			}
		}
		if len(values) > 0 {
			record.Median, _ = medianFloat(values)
		}
		record.c12Fraction = consensusFilterFraction(intensityValues(record, c12))
		record.c13Fraction = consensusFilterFraction(intensityValues(record, c13))
		record.labeledFrac = math.Max(record.c12Fraction, record.c13Fraction)
		record.bioFraction = consensusFilterFraction(intensityValues(record, biological))
		record.qcFraction = consensusFilterFraction(intensityValues(record, qc))
		for _, sample := range biological {
			if record.Intensities[sample.Index] > 0 {
				record.bioPositive++
			}
		}
		for _, blank := range blanks {
			value := blankMatchIntensity(blank, record.MZ, record.RTSeconds, options.BlankMzTolPPM, options.BlankRTTolSeconds)
			if value > 0 {
				record.blankMatched++
				if value > record.blankMax {
					record.blankMax = value
				}
			}
		}
		if len(blanks) > 0 {
			record.blankFraction = float64(record.blankMatched) / float64(len(blanks))
		}
		switch {
		case len(blanks) == 0:
			value := 0.0
			record.blankRatio = &value
		case record.Median > 0:
			value := record.blankMax / record.Median
			record.blankRatio = &value
		default:
			record.blankRatio = nil
		}
		record.passQC = record.qcFraction >= options.MinQCFraction
		record.passC12 = record.c12Fraction >= options.MinC12Fraction
		record.passC13 = record.c13Fraction >= options.MinC13Fraction
		record.passLabeled = record.labeledFrac >= options.MinLabeledGroupFraction
		record.passBiological = record.bioFraction >= options.MinBiologicalFraction
		record.passBlankFrac = record.blankFraction <= options.MaxBlankFraction
		if options.MaxBlankRatio == nil {
			record.passBlankRatio = true
		} else {
			record.passBlankRatio = record.blankRatio != nil && *record.blankRatio <= *options.MaxBlankRatio
		}
	}
	quantilePopulation := records
	if options.MinBioMedianQuantile > 0 && preset == "labeled-qc-no-blank-int25" {
		quantilePopulation = make([]*consensusFilterRecord, 0)
		for _, record := range records {
			if record.passQC && record.passC12 && record.passC13 && record.passLabeled &&
				record.passBiological && record.passBlankFrac && record.passBlankRatio {
				quantilePopulation = append(quantilePopulation, record)
			}
		}
	}
	positiveMedians := make([]float64, 0)
	for _, record := range quantilePopulation {
		if record.Median > 0 {
			positiveMedians = append(positiveMedians, record.Median)
		}
	}
	sort.Float64s(positiveMedians)
	quantileValue := consensusFilterQuantile(positiveMedians, options.MinBioMedianQuantile)
	effectiveFloor := math.Max(options.MinBioMedianIntensity, quantileValue)

	dropped := map[string]int{
		"qc_fraction": 0, "c12_fraction": 0, "c13_fraction": 0,
		"labeled_group_fraction": 0, "biological_fraction": 0, "intensity": 0,
		"blank_fraction": 0, "blank_ratio": 0, "any": 0,
	}
	outputIndex := 0
	passedLines := map[int]bool{}
	auditRows := make([][]string, 0, len(records))
	for _, record := range records {
		record.passIntensity = record.Median >= effectiveFloor
		record.passed = record.passQC && record.passC12 && record.passC13 && record.passLabeled &&
			record.passBiological && record.passIntensity && record.passBlankFrac && record.passBlankRatio
		if !record.passQC {
			dropped["qc_fraction"]++
		}
		if !record.passC12 {
			dropped["c12_fraction"]++
		}
		if !record.passC13 {
			dropped["c13_fraction"]++
		}
		if !record.passLabeled {
			dropped["labeled_group_fraction"]++
		}
		if !record.passBiological {
			dropped["biological_fraction"]++
		}
		if !record.passIntensity {
			dropped["intensity"]++
		}
		if !record.passBlankFrac {
			dropped["blank_fraction"]++
		}
		if !record.passBlankRatio {
			dropped["blank_ratio"]++
		}
		outputIndexText := ""
		if record.passed {
			passedLines[record.LineIndex] = true
			record.outputIndex = outputIndex
			outputIndexText = strconv.Itoa(outputIndex)
			outputIndex++
		} else {
			dropped["any"]++
		}
		blankRatioText := ""
		if record.blankRatio != nil {
			blankRatioText = formatConsensusFloat(*record.blankRatio, 6)
		}
		auditRows = append(auditRows, []string{
			strconv.Itoa(record.InputIndex), outputIndexText,
			formatConsensusFloat(record.MZ, 10), formatConsensusFloat(record.RTSeconds, 10),
			strconv.Itoa(record.Charge),
			formatConsensusFloat(record.c12Fraction, 6), formatConsensusFloat(record.c13Fraction, 6),
			formatConsensusFloat(record.labeledFrac, 6), formatConsensusFloat(record.qcFraction, 6),
			formatConsensusFloat(record.bioFraction, 6), strconv.Itoa(record.bioPositive),
			formatConsensusFloat(record.Median, 10),
			strconv.Itoa(len(blanks)), strconv.Itoa(record.blankMatched),
			formatConsensusFloat(record.blankFraction, 6), formatConsensusFloat(record.blankMax, 10),
			blankRatioText,
			strconv.FormatBool(record.passQC), strconv.FormatBool(record.passC12), strconv.FormatBool(record.passC13),
			strconv.FormatBool(record.passLabeled), strconv.FormatBool(record.passBiological),
			strconv.FormatBool(record.passIntensity), strconv.FormatBool(record.passBlankFrac),
			strconv.FormatBool(record.passBlankRatio), strconv.FormatBool(record.passed),
		})
	}
	var filtered strings.Builder
	validLineIndices := map[int]bool{}
	for _, record := range records {
		validLineIndices[record.LineIndex] = true
	}
	for lineIndex, line := range lines {
		if validLineIndices[lineIndex] && !passedLines[lineIndex] {
			continue
		}
		filtered.WriteString(line)
	}
	blankInfo := make([]ConsensusFilterBlankInfo, 0, len(blanks))
	for _, blank := range blanks {
		blankInfo = append(blankInfo, ConsensusFilterBlankInfo{Path: blank.Path, SHA256: blank.SHA256, Features: len(blank.Features)})
	}
	inputSHA, _ := sha256File(consensusPath)
	summary := consensusFilterSummary{
		Tool: "isometatlas consensus filter (Go; matches scripts/filter_consensus.py)", Preset: preset,
		GeneratedAt: time.Now().UTC().Format(time.RFC3339), Input: absInput, InputSHA256: inputSHA,
		Notes: "Candidate-evidence filtering only; not identity, FDR or library-admission validation.",
		Samples: map[string]int{
			"total": len(samples), "c12": len(c12), "c13": len(c13),
			"qc": len(qc), "is": len(standard), "other": len(groups["other"]),
		},
		BlankFeatureXML: blankInfo, Options: options,
		Intensity: ConsensusFilterIntensityInfo{
			QuantileValue: quantileValue, EffectiveFloor: effectiveFloor,
			PositiveBiologicalMedians: len(positiveMedians),
		},
		Counts: ConsensusFilterCounts{
			FeaturesIn: len(records), FeaturesOut: outputIndex, InvalidRows: invalidRows,
			DroppedByFilter: dropped,
		},
	}
	return &consensusFilterResult{
		Summary: summary, FilteredData: []byte(filtered.String()),
		AuditHeader: append([]string{}, consensusFilterAuditFields...), AuditRows: auditRows,
	}, nil
}

func intensityValues(record *consensusFilterRecord, samples []consensusFilterSample) []float64 {
	values := make([]float64, len(samples))
	for i, sample := range samples {
		values[i] = record.Intensities[sample.Index]
	}
	return values
}

func writeConsensusFilter(outDir string, result *consensusFilterResult) error {
	if info, err := os.Stat(outDir); err == nil {
		if !info.IsDir() {
			return fmt.Errorf("output path is not a directory: %s", outDir)
		}
		entries, err := os.ReadDir(outDir)
		if err != nil {
			return err
		}
		if len(entries) > 0 {
			return fmt.Errorf("output directory is not empty: %s", outDir)
		}
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return err
	}
	filteredPath := filepath.Join(outDir, "filtered-consensus.tsv")
	if err := os.WriteFile(filteredPath, result.FilteredData, 0o644); err != nil {
		return err
	}
	auditPath := filepath.Join(outDir, "filter-audit.csv")
	file, err := os.Create(auditPath)
	if err != nil {
		return err
	}
	writer := csv.NewWriter(file)
	_ = writer.Write(result.AuditHeader)
	for _, row := range result.AuditRows {
		_ = writer.Write(row)
	}
	writer.Flush()
	writeErr := writer.Error()
	closeErr := file.Close()
	if writeErr != nil {
		return writeErr
	}
	if closeErr != nil {
		return closeErr
	}
	absOut, _ := filepath.Abs(filteredPath)
	result.Summary.Output = absOut
	if sum, err := sha256File(filteredPath); err == nil {
		result.Summary.OutputSHA256 = sum
	}
	data, err := json.MarshalIndent(result.Summary, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(outDir, "filter-summary.json"), append(data, '\n'), 0o644)
}

func blankFeatureXMLPaths(run *Run, pol string) ([]string, error) {
	manifest, err := readPipelineManifest(run.ManifestPath)
	if err != nil {
		return nil, fmt.Errorf("read manifest for blank samples: %w", err)
	}
	paths := make([]string, 0)
	for _, sample := range manifest.Samples {
		if sample.Polarity != pol || strings.ToLower(strings.TrimSpace(sample.Role)) != "blank" {
			continue
		}
		normalized := strings.TrimSpace(sample.NormalizedID)
		if normalized == "" {
			normalized = strings.TrimSpace(sample.SampleID)
		}
		path := filepath.Join(run.RunDir, "features", pol, "features", normalized+".featureXML")
		if _, err := os.Stat(path); err != nil {
			return nil, fmt.Errorf("blank featureXML for sample %s not found: %w", sample.SampleID, err)
		}
		paths = append(paths, path)
	}
	return paths, nil
}

func activeConsensusPath(run *Run, pol string) string {
	filtered := filepath.Join(run.RunDir, "qc", "filtered", pol, "filtered-consensus.tsv")
	if info, err := os.Stat(filtered); err == nil && !info.IsDir() {
		return filtered
	}
	return filepath.Join(run.RunDir, "consensus", pol+".tsv")
}

func previewNoopConsensusFilter(consensusPath, presetID string) (*consensusFilterResult, error) {
	raw, err := os.ReadFile(consensusPath)
	if err != nil {
		return nil, err
	}
	featuresIn := 0
	for _, line := range strings.Split(string(raw), "\n") {
		if strings.HasPrefix(line, "CONSENSUS\t") {
			featuresIn++
		}
	}
	preset, _ := consensusFilterPresetByID(presetID)
	inputSHA, _ := sha256File(consensusPath)
	absInput, _ := filepath.Abs(consensusPath)
	summary := consensusFilterSummary{
		Tool: "isometatlas consensus filter (Go; matches scripts/filter_consensus.py)", Preset: preset.ID,
		GeneratedAt: time.Now().UTC().Format(time.RFC3339), Input: absInput, InputSHA256: inputSHA,
		Notes:   "Candidate-evidence filtering only; not identity, FDR or library-admission validation.",
		Samples: map[string]int{}, BlankFeatureXML: []ConsensusFilterBlankInfo{},
		Options: preset.Options,
		Counts: ConsensusFilterCounts{
			FeaturesIn: featuresIn, FeaturesOut: featuresIn,
			DroppedByFilter: map[string]int{
				"qc_fraction": 0, "c12_fraction": 0, "c13_fraction": 0,
				"labeled_group_fraction": 0, "biological_fraction": 0, "intensity": 0,
				"blank_fraction": 0, "blank_ratio": 0, "any": 0,
			},
		},
	}
	return &consensusFilterResult{Summary: summary}, nil
}

// PreviewQCFilter computes filter-preview counts for one preset against the
// original consensus table without writing any artifacts.
func (m *Manager) PreviewQCFilter(runID, polarity, presetID string) (map[string]any, error) {
	run, ok := m.store.GetRun(runID)
	if !ok {
		return nil, notFoundf("run %q not found", runID)
	}
	pol, err := runStepPolarity(run, polarity)
	if err != nil {
		return nil, err
	}
	preset, ok := consensusFilterPresetByID(presetID)
	if !ok {
		return nil, invalidf("unknown QC filter preset %q", presetID)
	}
	if err := validateConsensusFilterOptions(preset.Options); err != nil {
		return nil, invalidf("invalid QC filter preset: %v", err)
	}
	out := map[string]any{"run_id": runID, "polarity": pol, "preset": preset.ID, "available": false}
	consensusPath := filepath.Join(run.RunDir, "consensus", pol+".tsv")
	if _, err := os.Stat(consensusPath); err != nil {
		out["reason"] = "Consensus features are not available for this run and polarity yet."
		return out, nil
	}
	blankPaths := make([]string, 0)
	if consensusFilterOptionsNeedBlanks(preset.Options) {
		blankPaths, err = blankFeatureXMLPaths(run, pol)
		if err != nil {
			out["reason"] = fmt.Sprintf("Preset %s requires blank sample featureXML files: %v", preset.ID, err)
			return out, nil
		}
		if len(blankPaths) == 0 {
			out["reason"] = fmt.Sprintf("Preset %s requires at least one blank sample, but this project has none for %s.", preset.ID, pol)
			return out, nil
		}
	}
	var result *consensusFilterResult
	if consensusFilterIsNoop(preset.Options) {
		result, err = previewNoopConsensusFilter(consensusPath, preset.ID)
	} else {
		result, err = computeConsensusFilter(consensusPath, blankPaths, preset.Options, preset.ID)
	}
	if err != nil {
		return nil, err
	}
	out["available"] = true
	out["summary"] = result.Summary
	return out, nil
}

func (m *Manager) applyQCFilter(run *Run, pol string, params map[string]any) error {
	options, presetID, err := parseConsensusFilterParams(params)
	if err != nil {
		return err
	}
	if consensusFilterIsNoop(options) {
		return nil
	}
	if err := validateConsensusFilterOptions(options); err != nil {
		return invalidf("QC filter parameters: %v", err)
	}
	blankPaths := make([]string, 0)
	if consensusFilterOptionsNeedBlanks(options) {
		blankPaths, err = blankFeatureXMLPaths(run, pol)
		if err != nil {
			return err
		}
		if len(blankPaths) == 0 {
			return invalidf("QC filter preset %q requires at least one blank sample for polarity %s", presetID, pol)
		}
	}
	consensusPath := filepath.Join(run.RunDir, "consensus", pol+".tsv")
	result, err := computeConsensusFilter(consensusPath, blankPaths, options, presetID)
	if err != nil {
		return err
	}
	outDir := filepath.Join(run.RunDir, "qc", "filtered", pol)
	// A retry after failure may have left partial files; qc owns this directory.
	if err := os.RemoveAll(outDir); err != nil {
		return err
	}
	return writeConsensusFilter(outDir, result)
}

func readConsensusFilterSummary(path string) (map[string]any, bool, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, false, nil
		}
		return nil, false, err
	}
	var summary map[string]any
	if err := json.Unmarshal(data, &summary); err != nil {
		return nil, false, err
	}
	return summary, true, nil
}
