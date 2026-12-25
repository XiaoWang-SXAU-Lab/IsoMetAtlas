package jobs

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// WorkflowStepProgress is derived live from child jobs and on-disk outputs for
// a running workflow step. It is read-only and never persisted.
type WorkflowStepProgress struct {
	Percent        int     `json:"percent"`
	Indeterminate  bool    `json:"indeterminate,omitempty"`
	Stage          string  `json:"stage"`
	Label          string  `json:"label"`
	Detail         string  `json:"detail,omitempty"`
	CompletedUnits int     `json:"completed_units,omitempty"`
	TotalUnits     int     `json:"total_units,omitempty"`
	ActiveJobID    string  `json:"active_job_id,omitempty"`
	ActiveJobKind  string  `json:"active_job_kind,omitempty"`
	ElapsedSeconds float64 `json:"elapsed_seconds"`
	UpdatedAt      string  `json:"updated_at"`
}

func clampPercent(value float64) int {
	if value < 1 {
		return 1
	}
	if value > 99 {
		return 99
	}
	return int(value + 0.5)
}

func (m *Manager) workflowStepProgress(run *Run, step *WorkflowStep) *WorkflowStepProgress {
	if step == nil || run == nil || step.State != WorkflowRunning {
		return nil
	}
	p := &WorkflowStepProgress{
		Stage:     step.StepKey,
		Label:     "Preparing step",
		Detail:    "Waiting for the workflow runner",
		UpdatedAt: now(),
	}
	if started, err := time.Parse(time.RFC3339, step.UpdatedAt); err == nil {
		if elapsed := time.Since(started).Seconds(); elapsed > 0 {
			p.ElapsedSeconds = elapsed
		}
	}
	manifest, _ := readPipelineManifest(run.ManifestPath)
	policy := strings.ToLower(strings.TrimSpace(run.Config.Polarity))
	if policy == "" {
		policy = "both"
	}
	selectedSamples := func(includeBlank bool) []pipelineManifestSample {
		out := make([]pipelineManifestSample, 0, len(manifest.Samples))
		for _, sample := range manifest.Samples {
			if policy != "both" && sample.Polarity != policy {
				continue
			}
			if !includeBlank && sample.Role == "blank" {
				continue
			}
			out = append(out, sample)
		}
		return out
	}
	polarities := func(includeBlank bool) []string {
		set := map[string]bool{}
		for _, sample := range manifest.Samples {
			if policy != "both" && sample.Polarity != policy {
				continue
			}
			if !includeBlank && sample.Role == "blank" {
				continue
			}
			if sample.Polarity != "" {
				set[sample.Polarity] = true
			}
		}
		out := make([]string, 0, len(set))
		for pol := range set {
			out = append(out, pol)
		}
		sort.Strings(out)
		return out
	}

	allJobs := m.store.ListJobs("", run.ID)
	jobs := make([]*Job, 0)
	for _, job := range allJobs {
		if job.Step == step.StepKey && job.Attempt == step.Attempt {
			jobs = append(jobs, job)
		}
	}
	sort.SliceStable(jobs, func(i, j int) bool {
		if jobs[i].CreatedAt != jobs[j].CreatedAt {
			return jobs[i].CreatedAt < jobs[j].CreatedAt
		}
		return jobs[i].ID < jobs[j].ID
	})
	active := func() *Job {
		for i := len(jobs) - 1; i >= 0; i-- {
			if jobs[i].Status == StatusRunning || jobs[i].Status == StatusQueued {
				return jobs[i]
			}
		}
		return nil
	}
	setActive := func(job *Job) {
		if job == nil {
			return
		}
		p.ActiveJobID = job.ID
		p.ActiveJobKind = job.Kind
	}

	switch step.StepKey {
	case WorkflowStepFeatures:
		expected := 2
		succeeded := 0
		for _, job := range jobs {
			if job.Status == StatusSucceeded {
				succeeded++
			}
		}
		if len(jobs) == 0 {
			p.Percent = 1
			p.Indeterminate = true
			p.Stage = "feature_detection"
			p.Label = "Preparing feature detection"
			p.Detail = "Collecting approved samples from the design lock"
			return p
		}
		ffJob := jobs[0]
		if ffJob.Kind == "openms_featurefinder" && ffJob.Status != StatusSucceeded && ffJob.Status != StatusFailed && ffJob.Status != StatusCancelled {
			samples := selectedSamples(true)
			total := len(samples)
			done := 0
			missing := make([]string, 0, 2)
			for _, sample := range samples {
				path := filepath.Join(run.RunDir, "features", sample.Polarity, "features", sample.NormalizedID+".featureXML")
				if info, err := os.Stat(path); err == nil && !info.IsDir() && info.Size() > 0 {
					done++
				} else if len(missing) < 2 {
					missing = append(missing, sample.SampleID)
				}
			}
			p.Stage = "feature_detection"
			p.Label = "Detecting features (OpenMS FeatureFinderMetabo)"
			p.CompletedUnits = done
			p.TotalUnits = total
			p.ActiveJobID = ffJob.ID
			p.ActiveJobKind = ffJob.Kind
			if total > 0 {
				p.Detail = fmt.Sprintf("%d / %d samples finished", done, total)
				if ffJob.Status == StatusQueued {
					p.Detail = fmt.Sprintf("Queued · %d samples ready", total)
				} else if len(missing) > 0 {
					p.Detail += " · running/next: " + strings.Join(missing, ", ")
				}
				fraction := float64(done) / float64(total)
				p.Percent = clampPercent(2 + 53*fraction)
			} else {
				p.Percent = 5
				p.Indeterminate = true
				p.Detail = "Running FeatureFinderMetabo"
			}
			return p
		}
		// FeatureFinder finished; consensus is starting/running or all done.
		consensusJob := (*Job)(nil)
		for _, job := range jobs {
			if job.Kind == "openms_consensus" {
				consensusJob = job
				break
			}
		}
		if succeeded >= expected || (consensusJob != nil && consensusJob.Status == StatusSucceeded) {
			p.Percent = 98
			p.Stage = "finalizing"
			p.Label = "Finalizing step artifacts"
			p.Detail = "Hashing feature/consensus outputs and writing the audit trail"
			p.CompletedUnits = expected
			p.TotalUnits = expected
			return p
		}
		p.Stage = "consensus"
		p.Label = "Building consensus (MapAligner · FeatureLinker · TextExporter)"
		p.CompletedUnits = 0
		p.TotalUnits = 1
		if consensusJob != nil {
			setActive(consensusJob)
			pols := polarities(false)
			written := 0
			for _, pol := range pols {
				path := filepath.Join(run.RunDir, "consensus", pol+".tsv")
				if info, err := os.Stat(path); err == nil && !info.IsDir() && info.Size() > 0 {
					written++
				}
			}
			if len(pols) > 0 {
				p.Percent = clampPercent(56 + 36*float64(written)/float64(len(pols)))
				p.Detail = fmt.Sprintf("Aligning & linking non-blank samples (%s) · %d / %d consensus TSV written", strings.Join(pols, ", "), written, len(pols))
			} else {
				p.Percent = 62
				p.Indeterminate = true
				p.Detail = "Aligning & linking non-blank samples"
			}
		} else {
			p.Percent = 55
			p.Indeterminate = true
			p.Detail = "Preparing consensus alignment and linking"
		}
		return p

	case WorkflowStepAssociation:
		expected := 1
		if len(jobs) == 0 {
			p.Percent = 1
			p.Indeterminate = true
			p.Stage = "association"
			p.Label = "Preparing MS1–MS2 association"
			p.Detail = "Selecting samples and featureXML inputs"
			return p
		}
		job := jobs[0]
		setActive(job)
		if job.Status == StatusSucceeded {
			p.Percent = 98
			p.Stage = "finalizing"
			p.Label = "Finalizing step artifacts"
			p.Detail = "Summarising assignment tables and writing the audit trail"
			p.CompletedUnits = expected
			p.TotalUnits = expected
			return p
		}
		samples := selectedSamples(true)
		total := len(samples)
		done := map[string]bool{}
		assignRoot := filepath.Join(run.RunDir, "associate", "assignments")
		_ = filepath.WalkDir(assignRoot, func(path string, d os.DirEntry, err error) error {
			if err != nil || d == nil || d.IsDir() {
				return nil
			}
			name := strings.ToLower(d.Name())
			for _, suffix := range []string{".assignments.csv", ".assignments.parquet"} {
				if strings.HasSuffix(name, suffix) {
					done[strings.TrimSuffix(name, suffix)] = true
				}
			}
			return nil
		})
		p.Stage = "association"
		p.Label = "Associating MS2 scans to MS1 features"
		p.CompletedUnits = minInt(len(done), total)
		p.TotalUnits = total
		if total > 0 {
			p.Detail = fmt.Sprintf("%d / %d sample assignment tables written", p.CompletedUnits, total)
			p.Percent = clampPercent(3 + 92*float64(p.CompletedUnits)/float64(total))
			if job.Status == StatusQueued {
				p.Percent = 2
				p.Detail = fmt.Sprintf("Queued · %d samples", total)
			}
		} else {
			p.Percent = 5
			p.Indeterminate = true
			p.Detail = "Running scan-level association"
		}
		return p

	case WorkflowStepIsotopeMirror:
		pols, err := workflowActivePolarities(run)
		if err != nil || len(pols) == 0 {
			pols = polarities(true)
		}
		expected := 2 * maxInt(1, len(pols))
		succeeded := 0
		for _, job := range jobs {
			if job.Status == StatusSucceeded {
				succeeded++
			}
		}
		if len(jobs) == 0 {
			p.Percent = 1
			p.Indeterminate = true
			p.Stage = "isotope_pairing"
			p.Label = "Preparing isotope pairing"
			p.Detail = "Reading consensus features for active polarities"
			return p
		}
		act := active()
		if act == nil && succeeded >= expected {
			p.Percent = 98
			p.Stage = "finalizing"
			p.Label = "Finalizing step artifacts"
			p.Detail = "Hashing isotope pair and mirror outputs; writing audit trail"
			p.CompletedUnits = succeeded
			p.TotalUnits = expected
			return p
		}
		if act == nil {
			act = jobs[len(jobs)-1]
		}
		setActive(act)
		pol := ""
		if value, err := stringParam(act.Request, "out_dir", false, ""); err == nil {
			pol = filepath.Base(value)
		}
		if act.Kind == "ms2_mirror" {
			p.Stage = "ms2_mirror"
			p.Label = "Validating MS2 mirror spectra"
		} else {
			p.Stage = "isotope_pairing"
			p.Label = "Pairing 12C / 13C isotope candidates"
		}
		if pol != "" {
			p.Detail = fmt.Sprintf("Polarity %s · child job %d of %d", pol, minInt(succeeded+1, expected), expected)
		} else {
			p.Detail = fmt.Sprintf("Child job %d of %d", minInt(succeeded+1, expected), expected)
		}
		sub := 0.35
		if act.Status == StatusQueued {
			sub = 0.05
		}
		p.CompletedUnits = succeeded
		p.TotalUnits = expected
		p.Percent = clampPercent(3 + 92*(float64(succeeded)+sub)/float64(expected))
		return p

	case WorkflowStepNetwork:
		pols, err := workflowActivePolarities(run)
		if err != nil || len(pols) == 0 {
			pols = polarities(true)
		}
		expected := maxInt(1, len(pols))
		return m.workflowSimpleJobProgress(run, step, jobs, expected, "feature_network", "Building feature network", "network", "Constructing isotope, adduct, ISF and recurrent-ion edges", p)

	case WorkflowStepAnnotation:
		pols, err := workflowLibraryPolarities(run, step.Params)
		if err != nil || len(pols) == 0 {
			pols = polarities(true)
		}
		expected := maxInt(1, len(pols))
		return m.workflowSimpleJobProgress(run, step, jobs, expected, "library_match", "Matching spectral library candidates", "annotation", "Resolving library spectra, compound ions and MS2 mirror evidence", p)

	case WorkflowStepQC:
		p.Percent = 35
		p.Indeterminate = true
		p.Stage = "qc_assessment"
		p.Label = "Computing QC assessment"
		p.Detail = "Sample detection, missingness, replicate & blank metrics; optional filter preview"
		return p
	default:
		p.Indeterminate = true
		p.Percent = 20
		return p
	}
}

func (m *Manager) workflowSimpleJobProgress(
	run *Run,
	step *WorkflowStep,
	jobs []*Job,
	expected int,
	kind, label, stage, detail string,
	p *WorkflowStepProgress,
) *WorkflowStepProgress {
	_ = run
	_ = step
	if len(jobs) == 0 {
		p.Percent = 1
		p.Indeterminate = true
		p.Stage = stage
		p.Label = "Preparing " + strings.ToLower(label)
		p.Detail = "Waiting for the child job to start"
		return p
	}
	succeeded := 0
	var activeJob *Job
	for _, job := range jobs {
		if job.Status == StatusSucceeded {
			succeeded++
		}
		if job.Kind == kind && (job.Status == StatusRunning || job.Status == StatusQueued) {
			activeJob = job
		}
	}
	if succeeded >= expected && activeJob == nil {
		p.Percent = 98
		p.Stage = "finalizing"
		p.Label = "Finalizing step artifacts"
		p.Detail = "Hashing outputs and writing the workflow audit trail"
		p.CompletedUnits = succeeded
		p.TotalUnits = expected
		return p
	}
	p.Stage = stage
	p.Label = label
	p.CompletedUnits = succeeded
	p.TotalUnits = expected
	p.ActiveJobID = ""
	p.ActiveJobKind = ""
	if activeJob != nil {
		p.ActiveJobID = activeJob.ID
		p.ActiveJobKind = activeJob.Kind
		pol := ""
		if value, err := stringParam(activeJob.Request, "out_dir", false, ""); err == nil {
			pol = filepath.Base(value)
		}
		if pol != "" && pol != "." && pol != "/" {
			p.Detail = fmt.Sprintf("Polarity %s · job %d of %d · %s", pol, minInt(succeeded+1, expected), expected, detail)
		} else {
			p.Detail = fmt.Sprintf("Job %d of %d · %s", minInt(succeeded+1, expected), expected, detail)
		}
		sub := 0.35
		if activeJob.Status == StatusQueued {
			sub = 0.05
		}
		p.Percent = clampPercent(3 + 92*(float64(succeeded)+sub)/float64(expected))
	} else {
		p.Detail = detail
		p.Percent = clampPercent(3 + 92*float64(succeeded)/float64(expected))
	}
	return p
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
