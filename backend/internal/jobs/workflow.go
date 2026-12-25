package jobs

import (
	"fmt"
	"os"
	"strings"
	"unicode/utf8"
)

const (
	WorkflowStepDesign        = "design"
	WorkflowStepFeatures      = "features_consensus"
	WorkflowStepQC            = "qc_assessment"
	WorkflowStepAssociation   = "ms2_association"
	WorkflowStepIsotopeMirror = "isotope_mirror"
	WorkflowStepNetwork       = "feature_network"
	WorkflowStepAnnotation    = "annotation_release"
)

const (
	WorkflowNotStarted       = "not_started"
	WorkflowRunning          = "running"
	WorkflowReviewRequired   = "review_required"
	WorkflowApproved         = "approved"
	WorkflowRevisionRequired = "revision_required"
	WorkflowFailed           = "failed"
	WorkflowStale            = "stale"
)

type workflowStepDef struct {
	Key   string
	Title string
}

var workflowStepDefs = []workflowStepDef{
	{WorkflowStepDesign, "Data Import & Experimental Design"},
	{WorkflowStepFeatures, "Feature Detection & Consensus"},
	{WorkflowStepQC, "QC & Feature Assessment"},
	{WorkflowStepAssociation, "MS1–MS2 Evidence Association"},
	{WorkflowStepIsotopeMirror, "Isotope Pairing & MS2 Mirror Validation"},
	{WorkflowStepNetwork, "Feature Network"},
	{WorkflowStepAnnotation, "Annotation, Curation & Release"},
}

type WorkflowStepView struct {
	*WorkflowStep
	Locked         bool                  `json:"locked"`
	LockedReason   string                `json:"locked_reason,omitempty"`
	AllowedActions []string              `json:"allowed_actions"`
	Progress       *WorkflowStepProgress `json:"progress,omitempty"`
}

type WorkflowView struct {
	RunID         string             `json:"run_id"`
	ProjectID     string             `json:"project_id"`
	Status        Status             `json:"status"`
	ExecutionMode string             `json:"execution_mode"`
	Revision      int                `json:"revision"`
	ParentRunID   string             `json:"parent_run_id,omitempty"`
	SupersededBy  string             `json:"superseded_by,omitempty"`
	ChangedStep   string             `json:"changed_step,omitempty"`
	CreatedAt     string             `json:"created_at"`
	UpdatedAt     string             `json:"updated_at"`
	CurrentStep   string             `json:"current_step"`
	Steps         []WorkflowStepView `json:"steps"`
}

type workflowRevisionSpec struct {
	parent        *WorkflowRun
	oldRun        *Run
	changedStep   string
	changedParams map[string]any
	actor         string
	note          string
}

func workflowStepDefByKey(key string) (workflowStepDef, bool) {
	for _, def := range workflowStepDefs {
		if def.Key == key {
			return def, true
		}
	}
	return workflowStepDef{}, false
}

func workflowStepPosition(key string) int {
	for i, def := range workflowStepDefs {
		if def.Key == key {
			return i + 1
		}
	}
	return 0
}

func normalizeWorkflowActor(value string) (string, error) {
	actor := strings.TrimSpace(value)
	if actor == "" {
		actor = "local"
	}
	if utf8.RuneCountInString(actor) > 100 {
		return "", invalidf("actor/reviewer is too long (max 100 characters)")
	}
	return actor, nil
}

func normalizeWorkflowNote(note string, required bool) (string, error) {
	note = strings.TrimSpace(note)
	if required && note == "" {
		return "", invalidf("note is required for this action")
	}
	if utf8.RuneCountInString(note) > 2000 {
		return "", invalidf("note is too long (max 2000 characters)")
	}
	return note, nil
}

func workflowStateLabel(state string) string {
	return strings.ReplaceAll(state, "_", " ")
}

func workflowAllowedActions(step *WorkflowStep, locked bool) []string {
	if locked {
		return []string{}
	}
	switch step.State {
	case WorkflowRunning:
		return []string{"cancel"}
	case WorkflowReviewRequired:
		if step.StepKey == WorkflowStepDesign {
			return []string{"approve", "request_revision"}
		}
		return []string{"approve", "request_revision", "revise"}
	case WorkflowApproved:
		if step.StepKey == WorkflowStepDesign {
			return []string{}
		}
		return []string{"revise"}
	case WorkflowNotStarted:
		if step.StepKey == WorkflowStepDesign {
			return []string{}
		}
		return []string{"run"}
	case WorkflowFailed:
		if step.StepKey == WorkflowStepDesign {
			return []string{}
		}
		return []string{"retry", "revise"}
	case WorkflowRevisionRequired:
		if step.StepKey == WorkflowStepDesign {
			return []string{}
		}
		return []string{"run", "revise"}
	case WorkflowStale:
		return []string{}
	default:
		return []string{}
	}
}

func (m *Manager) buildWorkflowViewLocked(run *Run, meta *WorkflowRun) (*WorkflowView, error) {
	steps := m.store.ListWorkflowSteps(run.ID)
	views := make([]WorkflowStepView, 0, len(steps))
	current := ""
	for i, step := range steps {
		view := WorkflowStepView{WorkflowStep: step}
		if i > 0 && steps[i-1].State != WorkflowApproved {
			view.Locked = true
			view.LockedReason = fmt.Sprintf("Step %d (%s) must be approved first", steps[i-1].Position, steps[i-1].Title)
		}
		view.AllowedActions = workflowAllowedActions(step, view.Locked)
		if step.State == WorkflowRunning {
			view.Progress = m.workflowStepProgress(run, step)
		}
		if current == "" && step.State != WorkflowApproved && step.State != WorkflowStale {
			current = step.StepKey
		}
		views = append(views, view)
	}
	if len(steps) > 0 && views[len(views)-1].State == WorkflowApproved {
		current = ""
	}
	return &WorkflowView{
		RunID:         run.ID,
		ProjectID:     run.ProjectID,
		Status:        run.Status,
		ExecutionMode: meta.ExecutionMode,
		Revision:      meta.Revision,
		ParentRunID:   meta.ParentRunID,
		SupersededBy:  meta.SupersededBy,
		ChangedStep:   meta.ChangedStep,
		CreatedAt:     meta.CreatedAt,
		UpdatedAt:     meta.UpdatedAt,
		CurrentStep:   current,
		Steps:         views,
	}, nil
}

// CreateWorkflowRun creates a gated analysis: a fresh immutable run directory,
// a deterministic design lock snapshot and the seven workflow steps. Only the
// design step is ready for review; no compute job starts automatically.
func (m *Manager) CreateWorkflowRun(projectID string, rawCfg PipelineConfig) (*WorkflowView, error) {
	m.workflowMu.Lock()
	defer m.workflowMu.Unlock()
	run, meta, err := m.createGatedRunLocked(projectID, rawCfg, nil)
	if err != nil {
		return nil, err
	}
	return m.buildWorkflowViewLocked(run, meta)
}

func (m *Manager) createGatedRunLocked(projectID string, rawCfg PipelineConfig, revision *workflowRevisionSpec) (*Run, *WorkflowRun, error) {
	rawCfg.ExecutionMode = "gated"
	run, _, err := m.prepareRun(projectID, rawCfg)
	if err != nil {
		return nil, nil, err
	}
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.RemoveAll(run.RunDir)
		}
	}()

	designPath, designHash, err := m.writeDesignLock(run)
	if err != nil {
		return nil, nil, err
	}
	nowText := now()
	meta := &WorkflowRun{
		RunID: run.ID, ExecutionMode: "gated", Revision: 1,
		CreatedAt: nowText, UpdatedAt: nowText,
	}
	var inheritedDesign *WorkflowStep
	if revision != nil && revision.parent != nil && revision.oldRun != nil {
		meta.Revision = revision.parent.Revision + 1
		meta.ParentRunID = revision.oldRun.ID
		meta.ChangedStep = revision.changedStep
		run.RetryOf = revision.oldRun.ID
		oldDesign, ok := m.store.GetWorkflowStep(revision.oldRun.ID, WorkflowStepDesign)
		if ok && oldDesign.State == WorkflowApproved && len(oldDesign.Artifacts) > 0 {
			oldBytes, oldErr := os.ReadFile(oldDesign.Artifacts[0])
			newBytes, newErr := os.ReadFile(designPath)
			if oldErr == nil && newErr == nil && string(oldBytes) == string(newBytes) {
				inheritedDesign = oldDesign
			}
		}
	}

	designState := WorkflowReviewRequired
	if inheritedDesign != nil {
		designState = WorkflowApproved
		run.Status = StatusReady
	} else {
		run.Status = StatusAwaitingReview
	}
	if err := m.store.SaveRun(run); err != nil {
		return nil, nil, err
	}
	if err := m.store.SaveWorkflowRun(meta); err != nil {
		return nil, nil, err
	}

	oldSteps := map[string]*WorkflowStep{}
	if revision != nil && revision.oldRun != nil {
		for _, step := range m.store.ListWorkflowSteps(revision.oldRun.ID) {
			oldSteps[step.StepKey] = step
		}
	}
	for i, def := range workflowStepDefs {
		step := &WorkflowStep{
			RunID: run.ID, StepKey: def.Key, Position: i + 1, Title: def.Title,
			Revision: meta.Revision, UpdatedAt: nowText,
		}
		if def.Key == WorkflowStepDesign {
			step.State = designState
			step.Artifacts = []string{designPath}
			step.OutputHash = designHash
			step.Params = map[string]any{}
			step.ParamsHash = hashJSONValue(step.Params)
			if inheritedDesign != nil {
				step.Reviewer = inheritedDesign.Reviewer
				step.ReviewNote = inheritedDesign.ReviewNote
				step.ReviewedAt = inheritedDesign.ReviewedAt
			}
			step.JobIDs = []string{}
		} else {
			params := defaultWorkflowParams(run, def.Key)
			if old, ok := oldSteps[def.Key]; ok {
				params = cloneRequest(old.Params)
			}
			if revision != nil && def.Key == revision.changedStep {
				params = cloneRequest(revision.changedParams)
			}
			if params == nil {
				params = map[string]any{}
			}
			step.State = WorkflowNotStarted
			step.Params = params
			step.ParamsHash = hashJSONValue(params)
			step.JobIDs = []string{}
			step.Artifacts = []string{}
		}
		if err := m.store.SaveWorkflowStep(step); err != nil {
			return nil, nil, err
		}
	}
	createdPayload := map[string]any{
		"execution_mode": "gated",
		"revision":       meta.Revision,
		"design_hash":    designHash,
		"samples":        workflowManifestSampleCount(run),
	}
	if err := m.store.AddWorkflowEvent(run.ID, "", "run_created", "local", "", createdPayload); err != nil {
		return nil, nil, err
	}
	if inheritedDesign != nil {
		_ = m.store.AddWorkflowEvent(run.ID, WorkflowStepDesign, "design_inherited", "system", "design lock unchanged from parent run", map[string]any{
			"parent_run_id": run.RetryOf,
			"reviewer":      inheritedDesign.Reviewer,
			"design_hash":   designHash,
		})
	} else {
		_ = m.store.AddWorkflowEvent(run.ID, WorkflowStepDesign, "step_review_required", "system", "", map[string]any{
			"design_hash": designHash,
		})
	}
	if revision != nil {
		_ = m.store.AddWorkflowEvent(run.ID, revision.changedStep, "revision_created", revision.actor, revision.note, map[string]any{
			"parent_run_id": run.RetryOf,
			"revision":      meta.Revision,
			"changed_step":  revision.changedStep,
			"params_hash":   hashJSONValue(revision.changedParams),
		})
	}
	cleanup = false
	return run, meta, nil
}

func workflowManifestSampleCount(run *Run) int {
	manifest, err := readPipelineManifest(run.ManifestPath)
	if err != nil {
		return 0
	}
	return len(manifest.Samples)
}

func (m *Manager) GetWorkflow(runID string) (*WorkflowView, error) {
	m.workflowMu.Lock()
	defer m.workflowMu.Unlock()
	run, ok := m.store.GetRun(runID)
	if !ok {
		return nil, notFoundf("run %q not found", runID)
	}
	meta, ok := m.store.GetWorkflowRun(runID)
	if !ok {
		return nil, invalidf("run %q is not a gated workflow", runID)
	}
	return m.buildWorkflowViewLocked(run, meta)
}

func (m *Manager) GetWorkflowAudit(runID string) (map[string]any, error) {
	if _, ok := m.store.GetRun(runID); !ok {
		return nil, notFoundf("run %q not found", runID)
	}
	events := m.store.ListWorkflowEvents(runID)
	return map[string]any{"run_id": runID, "events": events}, nil
}

func (m *Manager) RunWorkflowStep(runID, stepKey string, overrides map[string]any, actor string) (*WorkflowView, error) {
	m.workflowMu.Lock()
	defer m.workflowMu.Unlock()
	return m.startWorkflowStepLocked(runID, stepKey, overrides, actor, "")
}

func (m *Manager) RetryWorkflowStep(runID, stepKey string, actor string) (*WorkflowView, error) {
	m.workflowMu.Lock()
	defer m.workflowMu.Unlock()
	return m.startWorkflowStepLocked(runID, stepKey, nil, actor, WorkflowFailed)
}

func (m *Manager) startWorkflowStepLocked(runID, stepKey string, overrides map[string]any, actor, requireState string) (*WorkflowView, error) {
	actor, err := normalizeWorkflowActor(actor)
	if err != nil {
		return nil, err
	}
	run, ok := m.store.GetRun(runID)
	if !ok {
		return nil, notFoundf("run %q not found", runID)
	}
	meta, ok := m.store.GetWorkflowRun(runID)
	if !ok {
		return nil, invalidf("run %q is not a gated workflow", runID)
	}
	if meta.SupersededBy != "" || run.Status == StatusStale {
		return nil, conflictf("run %q has been superseded by %s; use the new revision", runID, meta.SupersededBy)
	}
	if stepKey == WorkflowStepDesign {
		return nil, invalidf("step %q has no compute job; approve or request revision on the design step", stepKey)
	}
	if _, ok := workflowStepDefByKey(stepKey); !ok {
		return nil, notFoundf("unknown workflow step %q", stepKey)
	}
	steps := m.store.ListWorkflowSteps(runID)
	var step *WorkflowStep
	var previous *WorkflowStep
	for i, item := range steps {
		if item.StepKey == stepKey {
			step = item
			if i > 0 {
				previous = steps[i-1]
			}
			break
		}
	}
	if step == nil {
		return nil, notFoundf("workflow step %q not found in run %s", stepKey, runID)
	}
	if previous != nil && previous.State != WorkflowApproved {
		return nil, conflictf("step %q is locked: step %d (%s) is %s and must be approved first", stepKey, previous.Position, previous.Title, workflowStateLabel(previous.State))
	}
	if requireState != "" && step.State != requireState {
		return nil, conflictf("step %q is %s; only %s steps can be retried this way", stepKey, workflowStateLabel(step.State), requireState)
	}
	switch step.State {
	case WorkflowNotStarted, WorkflowFailed, WorkflowRevisionRequired:
	default:
		return nil, conflictf("step %q is %s and cannot be run", stepKey, workflowStateLabel(step.State))
	}

	baseParams := step.Params
	if baseParams == nil {
		baseParams = map[string]any{}
	}
	effective := mergeWorkflowParams(baseParams, overrides)
	if effective == nil {
		effective = map[string]any{}
	}
	if step.State == WorkflowFailed || step.State == WorkflowRevisionRequired {
		if err := cleanupWorkflowStepOutputs(run, stepKey, effective); err != nil {
			return nil, err
		}
	}
	if err := m.validateWorkflowStep(run, stepKey, effective); err != nil {
		return nil, err
	}
	inputHash, err := workflowInputHash(steps, step.Position)
	if err != nil {
		return nil, err
	}
	if stepKey == WorkflowStepAnnotation {
		if polarities, err := workflowLibraryPolarities(run, effective); err == nil {
			for _, pol := range polarities {
				_ = m.store.DeleteLibraryReviews(run.ID, pol)
			}
		}
	}

	step.Attempt++
	step.State = WorkflowRunning
	step.Params = effective
	step.ParamsHash = hashJSONValue(effective)
	step.InputHash = inputHash
	step.OutputHash = ""
	step.JobIDs = []string{}
	step.Artifacts = []string{}
	step.Reviewer = ""
	step.ReviewNote = ""
	step.ReviewedAt = ""
	step.StaleReason = ""
	step.Error = ""
	step.UpdatedAt = now()
	if err := m.store.SaveWorkflowStep(step); err != nil {
		return nil, err
	}
	run.Status = StatusRunning
	if run.StartedAt == "" {
		run.StartedAt = now()
	}
	run.Error = ""
	if err := m.store.SaveRun(run); err != nil {
		return nil, err
	}
	meta.UpdatedAt = now()
	if err := m.store.SaveWorkflowRun(meta); err != nil {
		return nil, err
	}
	if err := m.store.AddWorkflowEvent(run.ID, stepKey, "step_started", actor, "", map[string]any{
		"attempt":     step.Attempt,
		"params_hash": step.ParamsHash,
		"input_hash":  step.InputHash,
	}); err != nil {
		return nil, err
	}
	go m.executeWorkflowStepAsync(run.ID, stepKey, step.Attempt, actor)
	return m.buildWorkflowViewLocked(run, meta)
}

func (m *Manager) ApproveWorkflowStep(runID, stepKey, reviewer, note string) (*WorkflowView, error) {
	m.workflowMu.Lock()
	defer m.workflowMu.Unlock()
	reviewer, err := normalizeWorkflowActor(reviewer)
	if err != nil {
		return nil, err
	}
	note, err = normalizeWorkflowNote(note, false)
	if err != nil {
		return nil, err
	}
	run, ok := m.store.GetRun(runID)
	if !ok {
		return nil, notFoundf("run %q not found", runID)
	}
	meta, ok := m.store.GetWorkflowRun(runID)
	if !ok {
		return nil, invalidf("run %q is not a gated workflow", runID)
	}
	if meta.SupersededBy != "" || run.Status == StatusStale {
		return nil, conflictf("run %q has been superseded by %s", runID, meta.SupersededBy)
	}
	step, ok := m.store.GetWorkflowStep(runID, stepKey)
	if !ok {
		return nil, notFoundf("workflow step %q not found in run %s", stepKey, runID)
	}
	if step.State != WorkflowReviewRequired {
		return nil, conflictf("step %q is %s; only review_required steps can be approved", stepKey, workflowStateLabel(step.State))
	}
	if step.OutputHash == "" {
		return nil, conflictf("step %q has no recorded output hash and cannot be approved", stepKey)
	}
	steps := m.store.ListWorkflowSteps(runID)
	for i, item := range steps {
		if item.StepKey == stepKey && i > 0 && steps[i-1].State != WorkflowApproved {
			return nil, conflictf("step %q cannot be approved before step %d (%s) is approved", stepKey, steps[i-1].Position, steps[i-1].Title)
		}
	}
	step.State = WorkflowApproved
	step.Reviewer = reviewer
	step.ReviewNote = note
	step.ReviewedAt = now()
	step.UpdatedAt = step.ReviewedAt
	if err := m.store.SaveWorkflowStep(step); err != nil {
		return nil, err
	}
	allApproved := true
	for _, item := range steps {
		if item.StepKey == stepKey {
			continue
		}
		if item.State != WorkflowApproved {
			allApproved = false
		}
	}
	if allApproved {
		run.Status = StatusSucceeded
		run.FinishedAt = now()
	} else {
		run.Status = StatusReady
	}
	run.Error = ""
	if err := m.store.SaveRun(run); err != nil {
		return nil, err
	}
	meta.UpdatedAt = now()
	if err := m.store.SaveWorkflowRun(meta); err != nil {
		return nil, err
	}
	_ = m.store.AddWorkflowEvent(runID, stepKey, "step_approved", reviewer, note, map[string]any{
		"attempt":      step.Attempt,
		"output_hash":  step.OutputHash,
		"all_approved": allApproved,
	})
	if allApproved {
		_ = m.store.AddWorkflowEvent(runID, "", "workflow_completed", reviewer, note, map[string]any{
			"revision": meta.Revision,
		})
	}
	return m.buildWorkflowViewLocked(run, meta)
}

func (m *Manager) RequestWorkflowStepRevision(runID, stepKey, reviewer, note string) (*WorkflowView, error) {
	m.workflowMu.Lock()
	defer m.workflowMu.Unlock()
	reviewer, err := normalizeWorkflowActor(reviewer)
	if err != nil {
		return nil, err
	}
	note, err = normalizeWorkflowNote(note, true)
	if err != nil {
		return nil, err
	}
	run, ok := m.store.GetRun(runID)
	if !ok {
		return nil, notFoundf("run %q not found", runID)
	}
	meta, ok := m.store.GetWorkflowRun(runID)
	if !ok {
		return nil, invalidf("run %q is not a gated workflow", runID)
	}
	step, ok := m.store.GetWorkflowStep(runID, stepKey)
	if !ok {
		return nil, notFoundf("workflow step %q not found in run %s", stepKey, runID)
	}
	if step.State != WorkflowReviewRequired {
		return nil, conflictf("step %q is %s; only review_required steps can request revision", stepKey, workflowStateLabel(step.State))
	}
	step.State = WorkflowRevisionRequired
	step.Reviewer = reviewer
	step.ReviewNote = note
	step.ReviewedAt = now()
	step.UpdatedAt = step.ReviewedAt
	if err := m.store.SaveWorkflowStep(step); err != nil {
		return nil, err
	}
	run.Status = StatusRevisionRequired
	if err := m.store.SaveRun(run); err != nil {
		return nil, err
	}
	meta.UpdatedAt = now()
	if err := m.store.SaveWorkflowRun(meta); err != nil {
		return nil, err
	}
	_ = m.store.AddWorkflowEvent(runID, stepKey, "revision_requested", reviewer, note, map[string]any{
		"attempt": step.Attempt,
	})
	return m.buildWorkflowViewLocked(run, meta)
}

func (m *Manager) ReviseWorkflowStep(runID, stepKey string, overrides map[string]any, actor, note string) (*WorkflowView, error) {
	m.workflowMu.Lock()
	defer m.workflowMu.Unlock()
	actor, err := normalizeWorkflowActor(actor)
	if err != nil {
		return nil, err
	}
	note, err = normalizeWorkflowNote(note, false)
	if err != nil {
		return nil, err
	}
	if stepKey == WorkflowStepDesign {
		return nil, invalidf("design revisions must be created as a new workflow run; revise a compute step or change the design and start a new run")
	}
	if _, ok := workflowStepDefByKey(stepKey); !ok {
		return nil, notFoundf("unknown workflow step %q", stepKey)
	}
	run, ok := m.store.GetRun(runID)
	if !ok {
		return nil, notFoundf("run %q not found", runID)
	}
	meta, ok := m.store.GetWorkflowRun(runID)
	if !ok {
		return nil, invalidf("run %q is not a gated workflow", runID)
	}
	if meta.SupersededBy != "" || run.Status == StatusStale {
		return nil, conflictf("run %q has already been superseded by %s", runID, meta.SupersededBy)
	}
	steps := m.store.ListWorkflowSteps(runID)
	var target *WorkflowStep
	for _, item := range steps {
		if item.StepKey == stepKey {
			target = item
			break
		}
	}
	if target == nil {
		return nil, notFoundf("workflow step %q not found in run %s", stepKey, runID)
	}
	switch target.State {
	case WorkflowApproved, WorkflowReviewRequired, WorkflowRevisionRequired, WorkflowFailed:
	default:
		return nil, conflictf("step %q is %s and cannot be revised", stepKey, workflowStateLabel(target.State))
	}
	baseParams := target.Params
	if baseParams == nil {
		baseParams = map[string]any{}
	}
	merged := mergeWorkflowParams(baseParams, overrides)
	if merged == nil {
		merged = map[string]any{}
	}
	if err := m.validateWorkflowStep(run, stepKey, merged); err != nil {
		return nil, err
	}
	childRun, childMeta, err := m.createGatedRunLocked(run.ProjectID, run.Config, &workflowRevisionSpec{
		parent: meta, oldRun: run, changedStep: stepKey,
		changedParams: merged, actor: actor, note: note,
	})
	if err != nil {
		return nil, err
	}
	for _, item := range steps {
		if item.Position >= target.Position {
			item.State = WorkflowStale
			item.StaleReason = fmt.Sprintf("superseded by %s (%s revision)", childRun.ID, stepKey)
			item.UpdatedAt = now()
			if err := m.store.SaveWorkflowStep(item); err != nil {
				return nil, err
			}
			_ = m.store.AddWorkflowEvent(runID, item.StepKey, "step_stale", actor, note, map[string]any{
				"superseded_by": childRun.ID,
			})
		}
	}
	meta.SupersededBy = childRun.ID
	meta.UpdatedAt = now()
	if err := m.store.SaveWorkflowRun(meta); err != nil {
		return nil, err
	}
	run.Status = StatusStale
	run.Error = fmt.Sprintf("superseded by revision %s (revision %d)", childRun.ID, childMeta.Revision)
	if err := m.store.SaveRun(run); err != nil {
		return nil, err
	}
	_ = m.store.AddWorkflowEvent(runID, "", "revision_created", actor, note, map[string]any{
		"child_run_id":   childRun.ID,
		"changed_step":   stepKey,
		"child_revision": childMeta.Revision,
	})
	// Reload the child run so the returned view reflects its persisted state.
	storedChild, _ := m.store.GetRun(childRun.ID)
	if storedChild == nil {
		storedChild = childRun
	}
	return m.buildWorkflowViewLocked(storedChild, childMeta)
}
