<script setup>
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import {
  PhArrowClockwise,
  PhArrowLeft,
  PhCheckCircle,
  PhClock,
  PhDownloadSimple,
  PhPlus,
  PhSpinnerGap,
  PhStop,
  PhWarningCircle,
} from '@phosphor-icons/vue'
import { api } from '../api'
import WorkbenchDesignStep from './WorkbenchDesignStep.vue'
import WorkbenchQcStep from './WorkbenchQcStep.vue'
import { QC_FILTER_PRESETS } from './qcFilterPresets'
import LiveRunResults from '../backend/LiveRunResults.vue'
import LiveFeatureOverview from '../backend/LiveFeatureOverview.vue'
import LiveAssociationOverview from '../backend/LiveAssociationOverview.vue'
import LivePairingCharts from '../backend/LivePairingCharts.vue'
import LiveEvidenceBrowser from '../backend/LiveEvidenceBrowser.vue'
import LiveNetworkView from '../backend/LiveNetworkView.vue'
import LivePairingView from '../backend/LivePairingView.vue'
import LiveAnnotationView from '../backend/LiveAnnotationView.vue'
import FeatureExplorer from '../backend/FeatureExplorer.vue'
import LiveLibraryReview from '../backend/LiveLibraryReview.vue'
import LivePathwayPanel from './LivePathwayPanel.vue'
import WorkbenchProgress from './WorkbenchProgress.vue'
import LiveLibraryRelease from '../backend/LiveLibraryRelease.vue'

const STEP_META = [
  { key: 'design', number: 1, nav: 'Design', title: 'Data Import & Experimental Design' },
  { key: 'features_consensus', number: 2, nav: 'Features', title: 'Feature Detection & Consensus' },
  { key: 'qc_assessment', number: 3, nav: 'QC', title: 'QC & Feature Assessment' },
  { key: 'ms2_association', number: 4, nav: 'Association', title: 'MS1–MS2 Evidence Association' },
  { key: 'isotope_mirror', number: 5, nav: 'Isotope/Mirror', title: 'Isotope Pairing & MS2 Mirror Validation' },
  { key: 'feature_network', number: 6, nav: 'Network', title: 'Feature Network' },
  { key: 'annotation_release', number: 7, nav: 'Annotation', title: 'Annotation, Curation & Release' },
]

const healthOk = ref(false)
const healthChecking = ref(false)
const healthText = ref('Checking API…')

const projects = ref([])
const selectedProjectId = ref('')
const project = ref(null)
const samples = ref([])
const runs = ref([])
const projectsLoading = ref(false)
const projectLoading = ref(false)

const newProjectOpen = ref(false)
const newProjectForm = reactive({ name: '', description: '' })
const creatingProject = ref(false)
const deletingProject = ref(false)

const createOpen = ref(false)
const createForm = reactive({ polarity: 'neg', reference_sample: '', workers: 2, threads: 2 })
const creatingRun = ref(false)
const deletingRun = ref(false)

const selectedRunId = ref('')
const workflow = ref(null)
const workflowRun = ref(null)
const workflowLoading = ref(false)
const focusedStepKey = ref('')
const runJobs = ref([])
const results = ref(null)
const resultsError = ref('')
const workflowError = ref('')
const actionBusy = ref('')
const error = ref('')
const notice = ref('')
const actor = ref('local')
const reviewNote = ref('')
const pathwayRefreshKey = ref(0)

const libraries = ref([])
const rtReleases = ref([])
const selectedLibraryId = ref('')
const selectedRtReleaseId = ref('')

const ffForm = reactive({ workers: 2, threads: 2, noise_threshold_int: 500, mass_error_ppm: 10, chrom_fwhm: 5, chrom_peak_snr: 3 })
const assocForm = reactive({ workers: 2, mz_tol_ppm: 10, rt_tol_seconds: 30 })
const isoForm = reactive({
  mz_tol_ppm: 10, rt_tol_seconds: 3, max_label_shift: 20, min_enrichment: 1.5, min_group_fraction: 0.2,
  mirror_mz_tol_ppm: 10, mirror_rt_tol_seconds: 3, min_cosine: 0.5, min_matched_fraction: 0.1,
})
const netForm = reactive({ mz_tol_ppm: 5, rt_tol_seconds: 3, min_shared_samples: 3, min_correlation: 0.75, strong_correlation: 0.9 })
const qcFilterPreset = ref('full')
const annForm = reactive({ spectra: '', compounds: '', rt_model: '', polarity: 'all' })

let pollTimer = null
let pollGeneration = 0

const gatedRuns = computed(() => runs.value.filter((entry) => entry.config?.execution_mode === 'gated'))
const projectPolarities = computed(() => {
  const set = new Set(samples.value.map((sample) => sample.polarity).filter(Boolean))
  return [...set].sort()
})
const referenceOptions = computed(() => {
  const polarity = createForm.polarity
  return samples.value.filter((sample) => sample.role !== 'blank' && (polarity === 'both' || sample.polarity === polarity))
})
const activeRunPolarityOptions = computed(() => {
  const pol = workflowRun.value?.config?.polarity
  if (pol === 'neg' || pol === 'pos') return [pol]
  return projectPolarities.value.length ? projectPolarities.value : ['neg', 'pos']
})
const libraryOptions = computed(() => libraries.value.filter((entry) => entry.has_spectra && Number(entry.spectra_count ?? 1) > 0))
const rtReleaseOptions = computed(() => rtReleases.value.filter((release) => Number(release.rt_model_entries) > 0))

const focusedStep = computed(() => workflow.value?.steps?.find((step) => step.step_key === focusedStepKey.value) || workflow.value?.steps?.[0] || null)
const runningStep = computed(() => workflow.value?.steps?.find((step) => step.state === 'running') || null)
const focusedMeta = computed(() => STEP_META.find((meta) => meta.key === focusedStepKey.value) || STEP_META[0])
const isRunning = computed(() => Boolean(workflow.value?.steps?.some((step) => step.state === 'running')))
const isComputeStep = computed(() => focusedStepKey.value !== 'design')
const focusedLocked = computed(() => Boolean(focusedStep.value?.locked))
async function onCurationUpdated() {
  pathwayRefreshKey.value++
  await refreshRunArtifacts()
}

const canRunStep = computed(() => {
  if (!selectedRunId.value || !focusedStep.value || actionBusy.value) return false
  if (focusedLocked.value || isRunning.value || isComputeStep.value === false) return false
  return ['not_started', 'failed', 'revision_required'].includes(focusedStep.value.state)
})
const canReviseStep = computed(() => {
  if (!selectedRunId.value || !focusedStep.value || actionBusy.value || !isComputeStep.value) return false
  return ['approved', 'review_required', 'revision_required', 'failed'].includes(focusedStep.value.state) && !focusedLocked.value
})
const canApprove = computed(() => focusedStep.value?.state === 'review_required' && !actionBusy.value)
const canRequestRevision = computed(() => focusedStep.value?.state === 'review_required' && !actionBusy.value)
const currentStepIndex = computed(() => STEP_META.findIndex((meta) => meta.key === focusedStepKey.value))
const annotationReady = computed(() => ['review_required', 'approved'].includes(focusedStep.value?.state || ''))

function readStorage(key, fallback = '') {
  try {
    return window.localStorage.getItem(key) || fallback
  } catch {
    return fallback
  }
}

function writeStorage(key, value) {
  try {
    if (value === undefined || value === null || value === '') window.localStorage.removeItem(key)
    else window.localStorage.setItem(key, String(value))
  } catch {
    // ignore private-mode storage failures
  }
}

function clearMessages() {
  error.value = ''
  notice.value = ''
}

async function checkHealth() {
  healthChecking.value = true
  try {
    const info = await api.health()
    healthOk.value = true
    healthText.value = `API online · v${info.version || '?'}`
  } catch (err) {
    healthOk.value = false
    healthText.value = `API offline · ${err.message || 'unreachable'}`
  } finally {
    healthChecking.value = false
  }
}

async function loadSupportData() {
  try {
    const [libData, releaseData] = await Promise.all([
      api.listLibraries().catch(() => ({ libraries: [] })),
      api.listLibraryReleases().catch(() => ({ releases: [] })),
    ])
    libraries.value = libData.libraries || []
    rtReleases.value = releaseData.releases || []
    if (!selectedLibraryId.value && libraryOptions.value.length) {
      selectedLibraryId.value = libraryOptions.value[0].id
    }
    if (selectedLibraryId.value && !libraryOptions.value.some((entry) => entry.id === selectedLibraryId.value)) {
      selectedLibraryId.value = libraryOptions.value[0]?.id || ''
    }
  } catch {
    libraries.value = []
    rtReleases.value = []
  }
}

function pickDefaultLibraryForAnnotation() {
  if (annForm.spectra) return
  const preferred = libraryOptions.value.find((entry) => entry.id === selectedLibraryId.value) || libraryOptions.value[0]
  if (preferred) {
    selectedLibraryId.value = preferred.id
    annForm.spectra = preferred.spectra_path || ''
    annForm.compounds = preferred.compounds_path || ''
  }
}

async function loadProjects() {
  projectsLoading.value = true
  try {
    const data = await api.listProjects()
    projects.value = data.projects || []
  } catch (err) {
    error.value = `Could not load projects: ${err?.message || err}`
  } finally {
    projectsLoading.value = false
  }
}

function initCreateForm(preferOpen = false) {
  const nonBlank = samples.value.filter((sample) => sample.role !== 'blank')
  const pols = [...new Set(nonBlank.map((sample) => sample.polarity))]
  let polarity = 'neg'
  if (pols.includes('neg') && pols.filter((p) => p === 'neg').length >= 2) polarity = 'neg'
  else if (pols.includes('pos') && nonBlank.filter((s) => s.polarity === 'pos').length >= 2) polarity = 'pos'
  else if (pols.length) polarity = pols[0]
  createForm.polarity = polarity
  const candidates = nonBlank.filter((sample) => polarity === 'both' || sample.polarity === polarity)
  const existingRef = project.value?.reference_sample
  const ref = candidates.find((sample) => sample.sample_id === existingRef)?.sample_id || candidates[0]?.sample_id || ''
  createForm.reference_sample = ref
  createForm.workers = 2
  createForm.threads = 2
  if (preferOpen) createOpen.value = true
}

async function loadProjectData(silent = false) {
  if (!selectedProjectId.value) {
    project.value = null
    samples.value = []
    runs.value = []
    return
  }
  if (!silent) projectLoading.value = true
  try {
    const [p, s, r] = await Promise.all([
      api.getProject(selectedProjectId.value),
      api.listSamples(selectedProjectId.value),
      api.listRuns(selectedProjectId.value),
    ])
    project.value = p
    samples.value = s.samples || []
    runs.value = r.runs || []
  } catch (err) {
    if (!silent) error.value = `Could not load project: ${err?.message || err}`
  } finally {
    if (!silent) projectLoading.value = false
  }
}

async function selectProject(projectId) {
  if (!projectId) return
  selectedProjectId.value = projectId
  writeStorage('isometatlas.workbench.project', projectId)
  clearMessages()
  clearPoll()
  workflow.value = null
  workflowRun.value = null
  selectedRunId.value = ''
  focusedStepKey.value = ''
  runJobs.value = []
  results.value = null
  createOpen.value = false
  await loadProjectData()
  initCreateForm(!gatedRuns.value.length)
  const savedRun = readStorage('isometatlas.workbench.run')
  const target = gatedRuns.value.find((entry) => entry.id === savedRun)?.id || gatedRuns.value[0]?.id || ''
  if (target) await selectRun(target)
}

async function onProjectRefresh() {
  await loadProjectData(true)
  if (!workflow.value) initCreateForm(createOpen.value)
}

async function createProject() {
  clearMessages()
  if (!newProjectForm.name.trim()) {
    error.value = 'New project name is required.'
    return
  }
  creatingProject.value = true
  try {
    const created = await api.createProject({ name: newProjectForm.name.trim(), description: newProjectForm.description.trim() })
    newProjectForm.name = ''
    newProjectForm.description = ''
    newProjectOpen.value = false
    await loadProjects()
    await selectProject(created.id)
    notice.value = `Project ${created.name} created. Add samples in the Design step.`
  } catch (err) {
    error.value = String(err?.message || err)
  } finally {
    creatingProject.value = false
  }
}

async function deleteSelectedProject() {
  clearMessages()
  if (!project.value || deletingProject.value) return
  const target = project.value
  const message = `Delete project "${target.name}" and ALL its samples, runs, jobs, workflow state and artifacts? This cannot be undone. Immutable library releases are kept.`
  if (typeof window !== 'undefined' && !window.confirm(message)) return
  deletingProject.value = true
  try {
    const result = await api.deleteProject(target.id)
    clearPoll()
    writeStorage('isometatlas.workbench.project', '')
    writeStorage('isometatlas.workbench.run', '')
    selectedProjectId.value = ''
    selectedRunId.value = ''
    project.value = null
    samples.value = []
    runs.value = []
    workflow.value = null
    workflowRun.value = null
    focusedStepKey.value = ''
    runJobs.value = []
    results.value = null
    await Promise.all([loadProjects(), loadSupportData()])
    if (projects.value.length) {
      await selectProject(projects.value[0].id)
    }
    notice.value = `Deleted project "${result.project_name || target.name}" (${result.runs_deleted} run${result.runs_deleted === 1 ? '' : 's'}, ${result.jobs_deleted} job${result.jobs_deleted === 1 ? '' : 's'}).`
  } catch (err) {
    error.value = String(err?.message || err)
  } finally {
    deletingProject.value = false
  }
}

async function deleteSelectedRun() {
  clearMessages()
  if (!selectedRunId.value || deletingRun.value) return
  const runId = selectedRunId.value
  const message = `Delete analysis "${runId}" and its run directory, jobs, workflow state and curation reviews? This cannot be undone. Immutable library releases are kept.`
  if (typeof window !== 'undefined' && !window.confirm(message)) return
  deletingRun.value = true
  try {
    const result = await api.deleteRun(runId)
    clearPoll()
    writeStorage('isometatlas.workbench.run', '')
    selectedRunId.value = ''
    workflow.value = null
    workflowRun.value = null
    focusedStepKey.value = ''
    runJobs.value = []
    results.value = null
    await loadProjectData(true)
    const nextRun = gatedRuns.value[0]?.id || ''
    if (nextRun) await selectRun(nextRun)
    notice.value = `Deleted analysis ${runId} (${result.jobs_deleted} job${result.jobs_deleted === 1 ? '' : 's'}, ${result.referencing_releases} referencing release${result.referencing_releases === 1 ? '' : 's'} kept).`
  } catch (err) {
    error.value = String(err?.message || err)
  } finally {
    deletingRun.value = false
  }
}

function onCreatePolarityChange() {
  const options = referenceOptions.value
  if (!options.some((sample) => sample.sample_id === createForm.reference_sample)) {
    createForm.reference_sample = options[0]?.sample_id || ''
  }
}

async function createGated() {
  clearMessages()
  if (!selectedProjectId.value) return
  creatingRun.value = true
  try {
    const view = await api.createRun(selectedProjectId.value, {
      execution_mode: 'gated',
      polarity: createForm.polarity,
      reference_sample: createForm.reference_sample || undefined,
      workers: Number(createForm.workers) || 2,
      threads: Number(createForm.threads) || 2,
    })
    createOpen.value = false
    await loadProjectData(true)
    selectedRunId.value = view.run_id
    writeStorage('isometatlas.workbench.run', view.run_id)
    applyWorkflow(view, { focus: 'design' })
    reviewNote.value = ''
    notice.value = `Gated analysis ${view.run_id} created. Review the design and approve Step 1.`
    await refreshRunArtifacts()
  } catch (err) {
    error.value = String(err?.message || err)
  } finally {
    creatingRun.value = false
  }
}

function clearPoll() {
  pollGeneration++
  if (pollTimer) {
    clearTimeout(pollTimer)
    pollTimer = null
  }
}

function applyWorkflow(view, options = {}) {
  workflow.value = view
  const isNewRun = options.focus === 'design' || (view.run_id && options.force) || !focusedStepKey.value
  const keys = new Set((view.steps || []).map((step) => step.step_key))
  if (options.focus && keys.has(options.focus)) focusedStepKey.value = options.focus
  else if (isNewRun || !keys.has(focusedStepKey.value)) {
    focusedStepKey.value = view.current_step || view.steps?.[view.steps.length - 1]?.step_key || 'design'
  }
}

function nextStepKey(afterKey) {
  const index = STEP_META.findIndex((meta) => meta.key === afterKey)
  return index >= 0 && index + 1 < STEP_META.length ? STEP_META[index + 1].key : ''
}

function schedulePoll() {
  if (pollTimer) clearTimeout(pollTimer)
  if (!selectedRunId.value || !isRunning.value) return
  const generation = pollGeneration
  pollTimer = setTimeout(async () => {
    pollTimer = null
    if (generation !== pollGeneration || !selectedRunId.value) return
    const finished = await refreshWorkflow(true)
    if (finished) await refreshRunArtifacts()
    schedulePoll()
  }, 500)
}

async function refreshWorkflow(silent = false) {
  if (!selectedRunId.value) return false
  const runId = selectedRunId.value
  const wasRunning = isRunning.value
  if (!silent) workflowLoading.value = true
  workflowError.value = ''
  try {
    const view = await api.getWorkflow(runId)
    if (runId !== selectedRunId.value) return false
    applyWorkflow(view)
    const stillRunning = view.steps?.some((step) => step.state === 'running')
    if (!stillRunning) schedulePoll()
    return wasRunning && !stillRunning
  } catch (err) {
    workflowError.value = String(err?.message || err)
    return false
  } finally {
    if (!silent) workflowLoading.value = false
  }
}

async function refreshRunArtifacts() {
  if (!selectedRunId.value) return
  const runId = selectedRunId.value
  try {
    const [runData, jobsData, resultsData] = await Promise.all([
      api.getRun(runId),
      api.runJobs(runId).catch(() => ({ jobs: [] })),
      api.getRunResults(runId).catch((err) => ({ _error: String(err?.message || err) })),
    ])
    if (runId !== selectedRunId.value) return
    workflowRun.value = runData
    runJobs.value = jobsData.jobs || []
    resultsError.value = resultsData?._error || ''
    results.value = resultsData?._error ? null : resultsData
  } catch (err) {
    if (runId === selectedRunId.value) error.value = String(err?.message || err)
  }
}

async function selectRun(runId) {
  clearMessages()
  clearPoll()
  selectedRunId.value = runId || ''
  workflow.value = null
  workflowRun.value = null
  focusedStepKey.value = ''
  runJobs.value = []
  results.value = null
  reviewNote.value = ''
  if (!runId) {
    writeStorage('isometatlas.workbench.run', '')
    return
  }
  writeStorage('isometatlas.workbench.run', runId)
  workflowLoading.value = true
  workflowError.value = ''
  try {
    const [view, runData, jobsData, resultsData] = await Promise.all([
      api.getWorkflow(runId),
      api.getRun(runId),
      api.runJobs(runId).catch(() => ({ jobs: [] })),
      api.getRunResults(runId).catch(() => null),
    ])
    if (runId !== selectedRunId.value) return
    const initialFocus = view.current_step
      || view.steps?.find((step) => step.state === 'review_required')?.step_key
      || view.steps?.[view.steps.length - 1]?.step_key
      || 'design'
    applyWorkflow(view, { focus: initialFocus })
    workflowRun.value = runData
    runJobs.value = jobsData.jobs || []
    results.value = resultsData
    syncFormsForStep()
    schedulePoll()
  } catch (err) {
    if (runId !== selectedRunId.value) return
    workflowError.value = String(err?.message || err)
  } finally {
    if (runId === selectedRunId.value) workflowLoading.value = false
  }
}

function onRunSelectChange() {
  selectRun(selectedRunId.value)
}

function syncFormsForStep() {
  const step = focusedStep.value
  const params = step?.params || {}
  if (focusedStepKey.value === 'features_consensus') {
    const ff = params.feature_finder || {}
    ffForm.workers = params.workers ?? 2
    ffForm.threads = params.threads ?? 2
    ffForm.noise_threshold_int = ff.noise_threshold_int ?? 500
    ffForm.mass_error_ppm = ff.mass_error_ppm ?? 10
    ffForm.chrom_fwhm = ff.chrom_fwhm ?? 5
    ffForm.chrom_peak_snr = ff.chrom_peak_snr ?? 3
  } else if (focusedStepKey.value === 'qc_assessment') {
    qcFilterPreset.value = params.filter?.preset || 'full'
  } else if (focusedStepKey.value === 'ms2_association') {
    const association = params.association || {}
    assocForm.workers = params.workers ?? 2
    assocForm.mz_tol_ppm = association.mz_tol_ppm ?? 10
    assocForm.rt_tol_seconds = association.rt_tol_seconds ?? 30
  } else if (focusedStepKey.value === 'isotope_mirror') {
    const isotope = params.isotope || {}
    const mirror = params.mirror || {}
    isoForm.mz_tol_ppm = isotope.mz_tol_ppm ?? 10
    isoForm.rt_tol_seconds = isotope.rt_tol_seconds ?? 3
    isoForm.max_label_shift = isotope.max_label_shift ?? 20
    isoForm.min_enrichment = isotope.min_enrichment ?? 1.5
    isoForm.min_group_fraction = isotope.min_group_fraction ?? 0.2
    isoForm.mirror_mz_tol_ppm = mirror.mz_tol_ppm ?? 10
    isoForm.mirror_rt_tol_seconds = mirror.rt_tol_seconds ?? 3
    isoForm.min_cosine = mirror.min_cosine ?? 0.5
    isoForm.min_matched_fraction = mirror.min_matched_fraction ?? 0.1
  } else if (focusedStepKey.value === 'feature_network') {
    const network = params.network || {}
    netForm.mz_tol_ppm = network.mz_tol_ppm ?? 5
    netForm.rt_tol_seconds = network.rt_tol_seconds ?? 3
    netForm.min_shared_samples = network.min_shared_samples ?? 3
    netForm.min_correlation = network.min_correlation ?? 0.75
    netForm.strong_correlation = network.strong_correlation ?? 0.9
  } else if (focusedStepKey.value === 'annotation_release') {
    annForm.spectra = params.spectra || annForm.spectra || ''
    annForm.compounds = params.compounds || annForm.compounds || ''
    annForm.rt_model = params.rt_model || annForm.rt_model || ''
    annForm.polarity = params.polarity || 'all'
    if (!annForm.spectra) pickDefaultLibraryForAnnotation()
    selectedLibraryId.value = libraryOptions.value.find(
      (entry) => entry.spectra_path === annForm.spectra && entry.compounds_path === annForm.compounds,
    )?.id || ''
    selectedRtReleaseId.value = rtReleaseOptions.value.find((release) => release.rt_model_path === annForm.rt_model)?.id || ''
  }
}

function onLibrarySelect() {
  const library = libraryOptions.value.find((entry) => entry.id === selectedLibraryId.value)
  if (!library) return
  annForm.spectra = library.spectra_path || ''
  annForm.compounds = library.compounds_path || ''
}

function onRtReleaseSelect() {
  const release = rtReleaseOptions.value.find((entry) => entry.id === selectedRtReleaseId.value)
  annForm.rt_model = release?.rt_model_path || ''
}

function buildStepParams() {
  const num = (value, fallback) => {
    const n = Number(value)
    return Number.isFinite(n) ? n : fallback
  }
  switch (focusedStepKey.value) {
    case 'features_consensus':
      return {
        workers: num(ffForm.workers, 2),
        threads: num(ffForm.threads, 2),
        feature_finder: {
          noise_threshold_int: num(ffForm.noise_threshold_int, 500),
          mass_error_ppm: num(ffForm.mass_error_ppm, 10),
          chrom_fwhm: num(ffForm.chrom_fwhm, 5),
          chrom_peak_snr: num(ffForm.chrom_peak_snr, 3),
        },
      }
    case 'qc_assessment':
      return {
        filter: {
          preset: qcFilterPreset.value || 'full',
        },
      }
    case 'ms2_association':
      return {
        workers: num(assocForm.workers, 2),
        association: { mz_tol_ppm: num(assocForm.mz_tol_ppm, 10), rt_tol_seconds: num(assocForm.rt_tol_seconds, 30) },
      }
    case 'isotope_mirror':
      return {
        isotope: {
          mz_tol_ppm: num(isoForm.mz_tol_ppm, 10),
          rt_tol_seconds: num(isoForm.rt_tol_seconds, 3),
          max_label_shift: num(isoForm.max_label_shift, 20),
          min_enrichment: num(isoForm.min_enrichment, 1.5),
          min_group_fraction: num(isoForm.min_group_fraction, 0.2),
        },
        mirror: {
          mz_tol_ppm: num(isoForm.mirror_mz_tol_ppm, 10),
          rt_tol_seconds: num(isoForm.mirror_rt_tol_seconds, 3),
          min_cosine: num(isoForm.min_cosine, 0.5),
          min_matched_fraction: num(isoForm.min_matched_fraction, 0.1),
        },
      }
    case 'feature_network':
      return {
        network: {
          mz_tol_ppm: num(netForm.mz_tol_ppm, 5),
          rt_tol_seconds: num(netForm.rt_tol_seconds, 3),
          min_shared_samples: num(netForm.min_shared_samples, 3),
          min_correlation: num(netForm.min_correlation, 0.75),
          strong_correlation: num(netForm.strong_correlation, 0.9),
        },
      }
    case 'annotation_release': {
      const params = { spectra: annForm.spectra.trim() }
      if (annForm.compounds.trim()) params.compounds = annForm.compounds.trim()
      if (annForm.rt_model.trim()) params.rt_model = annForm.rt_model.trim()
      if (annForm.polarity && annForm.polarity !== 'all') params.polarity = annForm.polarity
      return params
    }
    default:
      return {}
  }
}

async function afterWorkflowMutation(view, message, options = {}) {
  applyWorkflow(view, options)
  notice.value = message
  if (options.focus) focusedStepKey.value = options.focus
  syncFormsForStep()
  schedulePoll()
  await refreshRunArtifacts()
  await loadProjectData(true)
}

async function runStepAction() {
  if (!canRunStep.value || !selectedRunId.value) return
  clearMessages()
  actionBusy.value = 'run'
  try {
    const view = await api.runWorkflowStep(selectedRunId.value, focusedStepKey.value, {
      actor: actor.value.trim() || 'local',
      params: buildStepParams(),
    })
    await afterWorkflowMutation(view, `Step ${focusedMeta.value.number} (${focusedMeta.value.nav}) started.`)
  } catch (err) {
    error.value = String(err?.message || err)
  } finally {
    actionBusy.value = ''
  }
}

async function reviseStepAction() {
  if (!canReviseStep.value || !selectedRunId.value) return
  clearMessages()
  actionBusy.value = 'revise'
  try {
    const previousFocus = focusedStepKey.value
    const child = await api.reviseWorkflowStep(selectedRunId.value, {
      step_key: previousFocus,
      params: buildStepParams(),
      reviewer: actor.value.trim() || 'local',
      note: reviewNote.value.trim() || 'parameters revised',
    })
    writeStorage('isometatlas.workbench.run', child.run_id)
    selectedRunId.value = child.run_id
    reviewNote.value = ''
    await afterWorkflowMutation(child, `Created revision ${child.revision} in run ${child.run_id}; previous run is now stale.`, { focus: previousFocus, force: true })
  } catch (err) {
    error.value = String(err?.message || err)
  } finally {
    actionBusy.value = ''
  }
}

async function cancelStepAction() {
  if (!selectedRunId.value) return
  clearMessages()
  actionBusy.value = 'cancel'
  try {
    await api.cancelRun(selectedRunId.value)
    notice.value = 'Cancellation requested for the running step.'
    schedulePoll()
  } catch (err) {
    error.value = String(err?.message || err)
  } finally {
    actionBusy.value = ''
  }
}

async function approveStepAction() {
  if (!canApprove.value || !selectedRunId.value) return
  clearMessages()
  actionBusy.value = 'approve'
  try {
    const approvedKey = focusedStepKey.value
    const view = await api.approveWorkflowStep(selectedRunId.value, approvedKey, {
      reviewer: actor.value.trim() || 'local',
      note: reviewNote.value.trim(),
    })
    const nextKey = view.status === 'succeeded' ? 'annotation_release' : nextStepKey(approvedKey)
    reviewNote.value = ''
    const message = view.status === 'succeeded'
      ? 'All seven steps approved — analysis completed.'
      : `Approved ${STEP_META.find((meta) => meta.key === approvedKey)?.nav || approvedKey}. Continue with Step ${STEP_META.find((meta) => meta.key === nextKey)?.number || ''}.`
    await afterWorkflowMutation(view, message, { focus: nextKey || approvedKey })
  } catch (err) {
    error.value = String(err?.message || err)
  } finally {
    actionBusy.value = ''
  }
}

async function requestRevisionAction() {
  if (!canRequestRevision.value || !selectedRunId.value) return
  clearMessages()
  if (!reviewNote.value.trim()) {
    error.value = 'Enter a review note explaining what must be revised before requesting a revision.'
    return
  }
  actionBusy.value = 'request-revision'
  try {
    const view = await api.requestWorkflowRevision(selectedRunId.value, focusedStepKey.value, {
      reviewer: actor.value.trim() || 'local',
      note: reviewNote.value.trim(),
    })
    reviewNote.value = ''
    await afterWorkflowMutation(view, `Revision requested for ${focusedMeta.value.nav}; downstream steps remain locked.`)
  } catch (err) {
    error.value = String(err?.message || err)
  } finally {
    actionBusy.value = ''
  }
}

function switchStep(stepKey) {
  if (!workflow.value) return
  focusedStepKey.value = stepKey
  reviewNote.value = ''
  error.value = ''
  notice.value = ''
  syncFormsForStep()
}

function stepStateLabel(state) {
  return ({
    not_started: 'Not started',
    running: 'Running',
    review_required: 'Review required',
    approved: 'Approved',
    revision_required: 'Revision required',
    failed: 'Failed',
    stale: 'Stale',
    awaiting_review: 'Awaiting review',
    ready: 'Ready',
    succeeded: 'Succeeded',
    failed_run: 'Failed',
  })[state] || String(state || 'unknown').replace(/_/g, ' ')
}

function stepStateTone(state) {
  return ({
    approved: 'ok',
    review_required: 'warn',
    running: 'busy',
    revision_required: 'warn',
    failed: 'bad',
    stale: 'muted',
    not_started: 'muted',
  })[state] || 'muted'
}

function stepIconTone(step) {
  if (step.locked) return 'locked'
  return stepStateTone(step.state)
}

function artifactSummaryText(step) {
  const parts = []
  if (step.attempt) parts.push(`attempt ${step.attempt}`)
  if (step.reviewer) parts.push(`reviewer ${step.reviewer}`)
  if (step.output_hash) parts.push(`out ${step.output_hash.slice(0, 12)}…`)
  return parts.join(' · ')
}

function liveKey(stepKey) {
  const step = workflow.value?.steps?.find((entry) => entry.step_key === stepKey)
  return `${stepKey}-${workflow.value?.run_id || ''}-${workflow.value?.revision || ''}-${step?.attempt || 0}-${step?.state || ''}`
}

const stepTraceParams = computed(() => {
  try {
    return JSON.stringify(focusedStep.value?.params || {}, null, 2)
  } catch {
    return '{}'
  }
})

const showCreateForm = computed(() => createOpen.value || !gatedRuns.value.length)

watch(
  () => [focusedStepKey.value, workflow.value?.run_id],
  () => {
    reviewNote.value = ''
    syncFormsForStep()
  },
)

watch(
  () => [focusedStep.value?.state, focusedStep.value?.attempt, focusedStep.value?.params_hash],
  () => {
    syncFormsForStep()
  },
)

watch(
  () => workflow.value?.run_id,
  () => {
    syncFormsForStep()
  },
)

onMounted(async () => {
  actor.value = readStorage('isometatlas.workbench.actor', 'local')
  await checkHealth()
  if (!healthOk.value) return
  await Promise.all([loadProjects(), loadSupportData()])
  const savedProject = readStorage('isometatlas.workbench.project')
  const targetProject = projects.value.find((entry) => entry.id === savedProject)?.id || projects.value[0]?.id || ''
  if (targetProject) await selectProject(targetProject)
})

onBeforeUnmount(() => {
  clearPoll()
})

watch(actor, (value) => writeStorage('isometatlas.workbench.actor', value))
</script>

<template>
  <div class="live-workbench">
    <header class="wb-topbar">
      <div class="wb-topbar-left">
        <a class="wb-brand" href="#/" aria-label="IsoMetAtlas home">
          <img src="/isometatlas-icon.png" alt="" width="30" height="30" />
          <span>
            <strong>IsoMetAtlas</strong>
            <small>Live Workbench</small>
          </span>
        </a>
        <span class="mode-pill">Live · gated</span>
      </div>
      <div class="wb-topbar-right">
        <span class="api-health" :class="{ 'is-bad': !healthOk }">
          <i aria-hidden="true"></i>{{ healthText }}
        </span>
        <button class="icon-btn" type="button" :disabled="healthChecking" aria-label="Refresh API health" @click="checkHealth">
          <PhArrowClockwise :size="14" weight="bold" :class="{ spin: healthChecking }" aria-hidden="true" />
        </button>
        <a class="btn btn-soft" href="#/"><PhArrowLeft :size="13" weight="bold" aria-hidden="true" /> Overview</a>
      </div>
    </header>

    <div v-if="!healthOk" class="wb-offline">
      <PhWarningCircle :size="22" weight="fill" aria-hidden="true" />
      <div>
        <strong>Backend API is not reachable.</strong>
        <p>Start <code>isometatlas-api</code> on <code>127.0.0.1:8080</code> and refresh this page.</p>
      </div>
    </div>

    <template v-else>
      <p v-if="error" class="wb-banner is-error" role="alert">
        <PhWarningCircle :size="15" weight="fill" aria-hidden="true" /> {{ error }}
      </p>
      <p v-if="notice" class="wb-banner is-ok" role="status">
        <PhCheckCircle :size="15" weight="fill" aria-hidden="true" /> {{ notice }}
      </p>

      <div class="wb-layout">
        <aside class="wb-sidebar" aria-label="Project, step parameters and controls">
          <section class="side-block">
            <p class="side-kicker">Project</p>
            <select v-model="selectedProjectId" class="input" aria-label="Select project" :disabled="projectsLoading || projectLoading" @change="selectProject(selectedProjectId)">
              <option value="">Select project…</option>
              <option v-for="entry in projects" :key="entry.id" :value="entry.id">{{ entry.name }}</option>
            </select>
            <div class="side-action-row">
              <button class="side-link" type="button" @click="newProjectOpen = !newProjectOpen">
                <PhPlus :size="12" weight="bold" aria-hidden="true" /> {{ newProjectOpen ? 'Close new project' : 'New project' }}
              </button>
              <button v-if="project" class="side-link danger-link" type="button" :disabled="deletingProject" @click="deleteSelectedProject">
                {{ deletingProject ? 'Deleting project…' : 'Delete project' }}
              </button>
            </div>
            <form v-if="newProjectOpen" class="side-form" @submit.prevent="createProject">
              <label class="field">
                <span class="field-label">Project name</span>
                <input v-model="newProjectForm.name" class="input" type="text" placeholder="e.g. Soybean ¹³C pilot" />
              </label>
              <label class="field">
                <span class="field-label">Description <em>optional</em></span>
                <input v-model="newProjectForm.description" class="input" type="text" placeholder="Short study note" />
              </label>
              <button class="btn btn-primary side-btn" type="submit" :disabled="creatingProject">
                <PhSpinnerGap v-if="creatingProject" :size="13" class="spin" aria-hidden="true" />
                {{ creatingProject ? 'Creating…' : 'Create project' }}
              </button>
            </form>
            <p v-if="project" class="side-meta">
              {{ samples.length }} sample{{ samples.length === 1 ? '' : 's' }} · ref {{ project.reference_sample || 'auto' }}
            </p>
          </section>

          <template v-if="project">
            <section class="side-block">
              <p class="side-kicker">Analysis</p>
              <select v-model="selectedRunId" class="input" aria-label="Select gated analysis" :disabled="workflowLoading" @change="onRunSelectChange">
                <option value="">No gated analysis selected</option>
                <option v-for="entry in gatedRuns" :key="entry.id" :value="entry.id">
                  {{ entry.id.slice(0, 22) }}… · {{ stepStateLabel(entry.status) }}
                </option>
              </select>
              <div class="side-action-row">
                <button class="side-link" type="button" @click="createOpen = !createOpen">
                  <PhPlus :size="12" weight="bold" aria-hidden="true" /> {{ createOpen ? 'Close new analysis' : 'New gated analysis' }}
                </button>
                <button v-if="selectedRunId" class="side-link danger-link" type="button" :disabled="deletingRun || isRunning" :title="isRunning ? 'Cancel the running step before deleting' : 'Delete this analysis'" @click="deleteSelectedRun">
                  {{ deletingRun ? 'Deleting analysis…' : 'Delete analysis' }}
                </button>
              </div>
              <form v-if="showCreateForm" class="side-form" @submit.prevent="createGated">
                <label class="field">
                  <span class="field-label">Polarity</span>
                  <select v-model="createForm.polarity" class="input" @change="onCreatePolarityChange">
                    <option value="neg">neg</option>
                    <option value="pos">pos</option>
                    <option value="both">both</option>
                  </select>
                </label>
                <label class="field">
                  <span class="field-label">Reference sample</span>
                  <select v-model="createForm.reference_sample" class="input">
                    <option value="">auto (QC first)</option>
                    <option v-for="sample in referenceOptions" :key="sample.sample_id" :value="sample.sample_id">{{ sample.sample_id }}</option>
                  </select>
                </label>
                <div class="side-grid-2">
                  <label class="field">
                    <span class="field-label">Workers</span>
                    <input v-model.number="createForm.workers" class="input" type="number" min="1" step="1" />
                  </label>
                  <label class="field">
                    <span class="field-label">Threads</span>
                    <input v-model.number="createForm.threads" class="input" type="number" min="1" step="1" />
                  </label>
                </div>
                <button class="btn btn-primary side-btn" type="submit" :disabled="creatingRun || !samples.length">
                  <PhSpinnerGap v-if="creatingRun" :size="13" class="spin" aria-hidden="true" />
                  {{ creatingRun ? 'Creating…' : 'Create gated analysis' }}
                </button>
                <p class="side-hint">Creates a new run snapshot in <code>awaiting_review</code>. No compute starts until you approve the design.</p>
              </form>
            </section>

            <template v-if="workflow">
              <section class="side-block">
                <p class="side-kicker">Current step</p>
                <div class="side-step-title">
                  <strong>{{ focusedStep?.position }}. {{ focusedStep?.title }}</strong>
                  <span class="state-pill" :class="'tone-' + stepStateTone(focusedStep?.state)">{{ stepStateLabel(focusedStep?.state) }}</span>
                </div>
                <p v-if="focusedStep?.locked" class="side-locked">{{ focusedStep.locked_reason }}</p>
                <p class="side-meta">Run <span class="mono">{{ workflow.run_id }}</span> · rev {{ workflow.revision }} · attempt {{ focusedStep?.attempt || 0 }}</p>
                <p v-if="focusedStep?.stale_reason" class="side-locked">{{ focusedStep.stale_reason }}</p>
                <button v-if="focusedStep?.state === 'stale' && workflow.superseded_by" class="btn btn-soft side-btn" type="button" @click="selectRun(workflow.superseded_by)">
                  Open revision {{ workflow.superseded_by }}
                </button>
              </section>

              <section class="side-block">
                <p class="side-kicker">Step parameters</p>
                <template v-if="focusedStepKey === 'design'">
                  <p class="side-hint">Step 1 is design review only. Configure sample roles and reference in the Design panel; create a new gated analysis to snapshot a changed design.</p>
                </template>
                <template v-else-if="focusedStepKey === 'features_consensus'">
                  <div class="side-grid-2">
                    <label class="field"><span class="field-label">Workers</span><input v-model.number="ffForm.workers" class="input" type="number" min="1" /></label>
                    <label class="field"><span class="field-label">Threads</span><input v-model.number="ffForm.threads" class="input" type="number" min="1" /></label>
                  </div>
                  <label class="field"><span class="field-label">Noise threshold</span><input v-model.number="ffForm.noise_threshold_int" class="input" type="number" step="50" /></label>
                  <div class="side-grid-2">
                    <label class="field"><span class="field-label">Mass error ppm</span><input v-model.number="ffForm.mass_error_ppm" class="input" type="number" step="1" /></label>
                    <label class="field"><span class="field-label">Chrom FWHM s</span><input v-model.number="ffForm.chrom_fwhm" class="input" type="number" step="1" /></label>
                  </div>
                  <label class="field"><span class="field-label">Chrom peak SNR</span><input v-model.number="ffForm.chrom_peak_snr" class="input" type="number" step="0.5" /></label>
                </template>
                <template v-else-if="focusedStepKey === 'qc_assessment'">
                  <label class="field">
                    <span class="field-label">Feature filter preset</span>
                    <select v-model="qcFilterPreset" class="input" aria-label="QC feature filter preset">
                      <option v-for="preset in QC_FILTER_PRESETS" :key="preset.id" :value="preset.id">{{ preset.label }}</option>
                    </select>
                  </label>
                  <p class="side-hint">
                    QC always assesses the unfiltered consensus table. A non-<code>full</code> preset also writes an
                    auditable filtered-consensus view used by downstream steps; the original consensus stays intact.
                    Preview counts appear in the QC panel before you run the step.
                  </p>
                </template>
                <template v-else-if="focusedStepKey === 'ms2_association'">
                  <label class="field"><span class="field-label">Workers</span><input v-model.number="assocForm.workers" class="input" type="number" min="1" /></label>
                  <div class="side-grid-2">
                    <label class="field"><span class="field-label">m/z tol ppm</span><input v-model.number="assocForm.mz_tol_ppm" class="input" type="number" step="1" /></label>
                    <label class="field"><span class="field-label">RT tol s</span><input v-model.number="assocForm.rt_tol_seconds" class="input" type="number" step="1" /></label>
                  </div>
                </template>
                <template v-else-if="focusedStepKey === 'isotope_mirror'">
                  <p class="side-group">Isotope pairing</p>
                  <div class="side-grid-2">
                    <label class="field"><span class="field-label">m/z tol ppm</span><input v-model.number="isoForm.mz_tol_ppm" class="input" type="number" step="1" /></label>
                    <label class="field"><span class="field-label">RT tol s</span><input v-model.number="isoForm.rt_tol_seconds" class="input" type="number" step="1" /></label>
                  </div>
                  <div class="side-grid-2">
                    <label class="field"><span class="field-label">Max label shift</span><input v-model.number="isoForm.max_label_shift" class="input" type="number" min="1" /></label>
                    <label class="field"><span class="field-label">Min enrichment</span><input v-model.number="isoForm.min_enrichment" class="input" type="number" step="0.1" /></label>
                  </div>
                  <label class="field"><span class="field-label">Min group fraction</span><input v-model.number="isoForm.min_group_fraction" class="input" type="number" step="0.05" min="0" max="1" /></label>
                  <p class="side-group">MS2 mirror</p>
                  <div class="side-grid-2">
                    <label class="field"><span class="field-label">Min cosine</span><input v-model.number="isoForm.min_cosine" class="input" type="number" step="0.05" min="0" max="1" /></label>
                    <label class="field"><span class="field-label">Min matched frac</span><input v-model.number="isoForm.min_matched_fraction" class="input" type="number" step="0.05" min="0" max="1" /></label>
                  </div>
                  <div class="side-grid-2">
                    <label class="field"><span class="field-label">Peak tol ppm</span><input v-model.number="isoForm.mirror_mz_tol_ppm" class="input" type="number" step="1" /></label>
                    <label class="field"><span class="field-label">Mirror RT tol s</span><input v-model.number="isoForm.mirror_rt_tol_seconds" class="input" type="number" step="1" /></label>
                  </div>
                </template>
                <template v-else-if="focusedStepKey === 'feature_network'">
                  <div class="side-grid-2">
                    <label class="field"><span class="field-label">m/z tol ppm</span><input v-model.number="netForm.mz_tol_ppm" class="input" type="number" step="1" /></label>
                    <label class="field"><span class="field-label">RT tol s</span><input v-model.number="netForm.rt_tol_seconds" class="input" type="number" step="1" /></label>
                  </div>
                  <div class="side-grid-2">
                    <label class="field"><span class="field-label">Min shared samples</span><input v-model.number="netForm.min_shared_samples" class="input" type="number" min="1" /></label>
                    <label class="field"><span class="field-label">Min correlation</span><input v-model.number="netForm.min_correlation" class="input" type="number" step="0.05" min="0" max="1" /></label>
                  </div>
                  <label class="field"><span class="field-label">Strong correlation</span><input v-model.number="netForm.strong_correlation" class="input" type="number" step="0.05" min="0" max="1" /></label>
                </template>
                <template v-else-if="focusedStepKey === 'annotation_release'">
                  <label class="field">
                    <span class="field-label">Library catalog</span>
                    <select v-model="selectedLibraryId" class="input" @change="onLibrarySelect">
                      <option value="">Manual paths</option>
                      <option v-for="library in libraryOptions" :key="library.id" :value="library.id">{{ library.id }}</option>
                    </select>
                  </label>
                  <label class="field">
                    <span class="field-label">RT model release <em>optional</em></span>
                    <select v-model="selectedRtReleaseId" class="input" @change="onRtReleaseSelect">
                      <option value="">None</option>
                      <option v-for="release in rtReleaseOptions" :key="release.id" :value="release.id">{{ release.version }} · {{ release.name }} ({{ release.rt_model_entries }} rows)</option>
                    </select>
                  </label>
                  <label class="field">
                    <span class="field-label">library-spectra.tsv</span>
                    <input v-model="annForm.spectra" class="input mono" type="text" placeholder="/path/library-spectra.tsv" />
                  </label>
                  <label class="field">
                    <span class="field-label">library-compounds.tsv <em>optional</em></span>
                    <input v-model="annForm.compounds" class="input mono" type="text" placeholder="/path/library-compounds.tsv" />
                  </label>
                  <label class="field">
                    <span class="field-label">rt-model.tsv <em>optional</em></span>
                    <input v-model="annForm.rt_model" class="input mono" type="text" placeholder="/path/rt-model.tsv" />
                  </label>
                  <label class="field">
                    <span class="field-label">Polarity</span>
                    <select v-model="annForm.polarity" class="input">
                      <option value="all">All active polarities</option>
                      <option v-for="pol in activeRunPolarityOptions" :key="pol" :value="pol">{{ pol }}</option>
                    </select>
                  </label>
                  <p class="side-hint">Runs <code>library_match</code> per selected polarity. After it completes, review candidates in the Annotation step main panel.</p>
                </template>
              </section>

              <section class="side-block">
                <p class="side-kicker">Step controls</p>
                <div class="side-actions">
                  <button v-if="canRunStep" class="btn btn-primary side-btn" type="button" :disabled="Boolean(actionBusy)" @click="runStepAction">
                    <PhSpinnerGap v-if="actionBusy === 'run'" :size="13" class="spin" aria-hidden="true" />
                    <PhCheckCircle v-else :size="13" weight="bold" aria-hidden="true" />
                    {{ actionBusy === 'run' ? 'Starting…' : focusedStep?.state === 'failed' ? 'Retry this step' : focusedStep?.state === 'revision_required' ? 'Run revised step' : 'Run this step' }}
                  </button>
                  <button v-if="focusedStep?.state === 'running'" class="btn btn-soft side-btn danger-btn" type="button" :disabled="Boolean(actionBusy)" @click="cancelStepAction">
                    <PhStop :size="13" weight="fill" aria-hidden="true" /> Stop running step
                  </button>
                  <button v-if="canReviseStep" class="btn btn-soft side-btn" type="button" :disabled="Boolean(actionBusy)" @click="reviseStepAction">
                    <PhClock :size="13" weight="bold" aria-hidden="true" />
                    {{ actionBusy === 'revise' ? 'Creating revision…' : 'Apply params as new revision' }}
                  </button>
                  <p v-if="focusedStep?.state === 'review_required'" class="side-hint">Review results in the main panel, then approve or request revision below.</p>
                  <p v-if="focusedStep?.state === 'approved' && isComputeStep" class="side-hint">Approved. Changing parameters later creates a new revision and marks downstream steps stale.</p>
                  <p v-if="focusedStep?.state === 'not_started' && focusedStep?.locked" class="side-hint">Locked by the previous step. Approve earlier steps to unlock.</p>
                </div>
              </section>

              <section class="side-block">
                <p class="side-kicker">Reviewer / actor</p>
                <input v-model="actor" class="input" type="text" maxlength="100" placeholder="local" aria-label="Reviewer or actor name" />
                <p class="side-hint">Recorded in approvals, revisions and workflow events.</p>
              </section>
            </template>
          </template>
        </aside>

        <main class="wb-main">
          <div v-if="!project" class="wb-welcome">
            <h1>Live Workbench</h1>
            <p>Select or create a project in the sidebar to import mzML samples and run a gated, seven-step analysis with human review.</p>
            <p v-if="projectLoading" class="muted">Loading project…</p>
          </div>

          <template v-else>
            <header class="wb-heading">
              <div>
                <p class="wb-kicker">Live Workbench · {{ project.name }}</p>
                <h1>{{ workflow ? (focusedMeta.title || 'Analysis') : 'Data import & experimental design' }}</h1>
                <p>
                  <template v-if="workflow">
                    Run <span class="mono">{{ workflow.run_id }}</span> · revision {{ workflow.revision }} · status <strong>{{ stepStateLabel(workflow.status) }}</strong>
                    <template v-if="workflow.parent_run_id"> · parent <span class="mono">{{ workflow.parent_run_id }}</span></template>
                  </template>
                  <template v-else>
                    Prepare project samples, roles and reference, then create a gated analysis in the sidebar. Analysis starts only after design approval.
                  </template>
                </p>
              </div>
              <button class="btn btn-soft" type="button" :disabled="workflowLoading || projectLoading" @click="workflow ? refreshWorkflow() : onProjectRefresh()">
                <PhArrowClockwise :size="13" weight="bold" :class="{ spin: workflowLoading || projectLoading }" aria-hidden="true" />
                Refresh
              </button>
            </header>

            <p v-if="workflowError" class="wb-banner is-error" role="alert">
              <PhWarningCircle :size="15" weight="fill" aria-hidden="true" /> {{ workflowError }}
            </p>

            <template v-if="workflow">
              <nav class="step-nav" aria-label="Seven analysis steps">
                <button
                  v-for="meta in STEP_META"
                  :key="meta.key"
                  type="button"
                  class="step-nav-item"
                  :class="{ 'is-active': focusedStepKey === meta.key, 'is-locked': workflow.steps.find((step) => step.step_key === meta.key)?.locked }"
                  :aria-current="focusedStepKey === meta.key ? 'step' : undefined"
                  @click="switchStep(meta.key)"
                >
                  <span class="step-nav-index">{{ meta.number }}</span>
                  <span class="step-nav-copy">
                    <strong>{{ meta.nav }}</strong>
                    <small>{{ stepStateLabel(workflow.steps.find((step) => step.step_key === meta.key)?.state) }}</small>
                  </span>
                  <span class="state-dot" :class="'tone-' + stepIconTone(workflow.steps.find((step) => step.step_key === meta.key) || {})"></span>
                </button>
              </nav>

              <div v-if="workflow.status === 'stale'" class="wb-banner is-warn" role="status">
                <PhWarningCircle :size="15" weight="fill" aria-hidden="true" />
                This analysis run was superseded by revision <span class="mono">{{ workflow.superseded_by }}</span>. Its downstream results are stale and read-only.
                <button v-if="workflow.superseded_by" class="link-btn" type="button" @click="selectRun(workflow.superseded_by)">Open revision</button>
              </div>

              <WorkbenchProgress v-if="runningStep" :key="runningStep.step_key" :step="runningStep" />

              <section class="step-header-card">
                <div>
                  <p class="wb-kicker">Step {{ focusedStep?.position || focusedMeta.number }} of 7</p>
                  <h2>{{ focusedStep?.title || focusedMeta.title }}</h2>
                  <p class="step-meta">
                    <span class="state-pill" :class="'tone-' + stepStateTone(focusedStep?.state)">{{ stepStateLabel(focusedStep?.state) }}</span>
                    <span v-if="focusedStep?.locked" class="locked-note">{{ focusedStep.locked_reason }}</span>
                    <span v-if="artifactSummaryText(focusedStep)" class="mono">{{ artifactSummaryText(focusedStep) }}</span>
                  </p>
                  <p v-if="focusedStep?.error" class="step-error-note">{{ focusedStep.error }}</p>
                  <p v-if="focusedStep?.stale_reason" class="step-error-note">{{ focusedStep.stale_reason }}</p>
                </div>
                <div class="step-header-actions">
                  <a
                    v-if="workflowRun"
                    class="btn btn-soft"
                    :href="api.reviewPackUrl(workflow.run_id)"
                    download
                    title="Download deterministic audit/review ZIP pack"
                  >
                    <PhDownloadSimple :size="13" weight="bold" aria-hidden="true" /> Review pack
                  </a>
                  <button class="btn btn-soft" type="button" :disabled="workflowLoading" @click="refreshWorkflow()">
                    <PhArrowClockwise :size="13" weight="bold" :class="{ spin: workflowLoading }" aria-hidden="true" /> Refresh workflow
                  </button>
                </div>
              </section>

              <div class="step-content">
                <template v-if="focusedStepKey === 'design'">
                  <WorkbenchDesignStep
                    :project="project"
                    :samples="samples"
                    :workflow="workflow"
                    :workflow-run="workflowRun"
                    :gated-runs="gatedRuns"
                    @refresh="onProjectRefresh"
                    @select-run="selectRun"
                  />
                </template>

                <template v-else-if="focusedStepKey === 'features_consensus'">
                  <div v-if="workflowRun" class="embedded-view">
                    <LiveRunResults :key="liveKey('features_consensus')" :run="workflowRun" />
                    <LiveFeatureOverview :key="'fo-' + liveKey('features_consensus')" :run="workflowRun" />
                    <FeatureExplorer :key="liveKey('features_consensus')" :run="workflowRun" />
                  </div>
                  <p v-else class="step-empty-inline">Run data is loading…</p>
                </template>

                <template v-else-if="focusedStepKey === 'qc_assessment'">
                  <WorkbenchQcStep :run="workflowRun" :workflow="workflow" :filter-preset="qcFilterPreset" />
                </template>

                <template v-else-if="focusedStepKey === 'ms2_association'">
                  <div v-if="workflowRun" class="embedded-view">
                    <LiveRunResults :key="liveKey('ms2_association')" :run="workflowRun" />
                    <LiveAssociationOverview :key="'assoc-' + liveKey('ms2_association')" :run="workflowRun" />
                    <LiveEvidenceBrowser :key="liveKey('ms2_association')" :run="workflowRun" :jobs="runJobs" />
                  </div>
                </template>

                <template v-else-if="focusedStepKey === 'isotope_mirror'">
                  <div v-if="workflowRun" class="embedded-view">
                    <LiveRunResults :key="liveKey('isotope_mirror')" :run="workflowRun" />
                    <LivePairingCharts :key="'pair-' + liveKey('isotope_mirror')" :run="workflowRun" />
                    <LivePairingView :key="liveKey('isotope_mirror')" :run="workflowRun" />
                  </div>
                </template>

                <template v-else-if="focusedStepKey === 'feature_network'">
                  <LiveNetworkView v-if="workflowRun" :key="liveKey('feature_network')" :run="workflowRun" />
                </template>

                <template v-else-if="focusedStepKey === 'annotation_release'">
                  <template v-if="annotationReady && workflowRun">
                    <div class="embedded-view">
                      <LiveAnnotationView :key="liveKey('annotation_release')" :run="workflowRun" />
                      <LiveLibraryReview :key="liveKey('annotation_release')" :run="workflowRun" @updated="onCurationUpdated" />
                      <LivePathwayPanel :run="workflowRun" :refresh-key="pathwayRefreshKey" />
                      <LiveLibraryRelease :key="`releases-${workflow.run_id}-${workflow.revision}`" />
                    </div>
                  </template>
                  <div v-else class="wb-empty-panel">
                    <PhWarningCircle :size="20" weight="bold" aria-hidden="true" />
                    <strong>Library annotation has not been generated for this step yet.</strong>
                    <p v-if="focusedStep?.state === 'running'">Library matching is running. Results will appear here when the step finishes.</p>
                    <p v-else-if="focusedStep?.state === 'failed'">The library match failed: {{ focusedStep?.error }}</p>
                    <p v-else>Select the library catalog and optional RT model in the sidebar, then click <em>Run this step</em>. After completion, annotation evidence, candidate curation and library releases appear here.</p>
                  </div>
                </template>
              </div>

              <section v-if="focusedStep?.state === 'review_required'" class="review-bar" aria-labelledby="review-bar-title">
                <header class="review-head">
                  <div>
                    <p class="wb-kicker">Human review</p>
                    <h3 id="review-bar-title">Review Step {{ focusedStep.position }} before continuing</h3>
                    <p>Approval unlocks the next step. Requesting a revision keeps the next step locked and records your note.</p>
                  </div>
                  <span class="state-pill tone-warn">review required</span>
                </header>
                <label class="field">
                  <span class="field-label">Review note <em>required for request revision; optional for approval</em></span>
                  <textarea v-model="reviewNote" class="input review-textarea" rows="2" maxlength="2000" placeholder="What did you check? What should change?" aria-label="Review note"></textarea>
                </label>
                <div class="review-actions">
                  <button class="btn btn-primary" type="button" :disabled="Boolean(actionBusy)" @click="approveStepAction">
                    <PhSpinnerGap v-if="actionBusy === 'approve'" :size="14" class="spin" aria-hidden="true" />
                    <PhCheckCircle v-else :size="14" weight="bold" aria-hidden="true" />
                    {{ actionBusy === 'approve' ? 'Approving…' : focusedStepKey === 'annotation_release' ? 'Approve & finish analysis' : 'Approve & continue' }}
                  </button>
                  <button class="btn btn-soft" type="button" :disabled="Boolean(actionBusy)" @click="requestRevisionAction">
                    <PhSpinnerGap v-if="actionBusy === 'request-revision'" :size="14" class="spin" aria-hidden="true" />
                    <PhClock v-else :size="14" weight="bold" aria-hidden="true" />
                    {{ actionBusy === 'request-revision' ? 'Requesting…' : 'Request revision' }}
                  </button>
                </div>
              </section>

              <section v-else-if="focusedStep?.state === 'failed'" class="wb-banner is-error" role="alert">
                <PhWarningCircle :size="15" weight="fill" aria-hidden="true" />
                Step failed: {{ focusedStep.error }} — use <em>Retry this step</em> in the sidebar after checking parameters.
              </section>

              <section v-else-if="focusedStep?.state === 'approved'" class="review-done">
                <PhCheckCircle :size="15" weight="fill" aria-hidden="true" />
                <span>
                  Approved by <strong>{{ focusedStep.reviewer || 'local' }}</strong>
                  <template v-if="focusedStep.reviewed_at"> · {{ focusedStep.reviewed_at }}</template>
                  <template v-if="focusedStep.review_note"> · “{{ focusedStep.review_note }}”</template>
                </span>
              </section>

              <details class="step-trace">
                <summary>Step audit trace (hashes, parameters, jobs, artifacts)</summary>
                <div class="trace-grid">
                  <div><span>Run</span><code>{{ workflow.run_id }}</code></div>
                  <div><span>Revision</span><code>{{ workflow.revision }}</code></div>
                  <div><span>Step key</span><code>{{ focusedStep?.step_key }}</code></div>
                  <div><span>Attempt</span><code>{{ focusedStep?.attempt || 0 }}</code></div>
                  <div><span>Params hash</span><code>{{ focusedStep?.params_hash || '—' }}</code></div>
                  <div><span>Input hash</span><code>{{ focusedStep?.input_hash || '—' }}</code></div>
                  <div><span>Output hash</span><code>{{ focusedStep?.output_hash || '—' }}</code></div>
                  <div><span>Reviewed at</span><code>{{ focusedStep?.reviewed_at || '—' }}</code></div>
                </div>
                <div class="trace-block">
                  <span>Job ids</span>
                  <code>{{ (focusedStep?.job_ids || []).join(', ') || 'none (approval/compute-free step)' }}</code>
                </div>
                <div class="trace-block">
                  <span>Artifacts</span>
                  <code v-for="artifact in focusedStep?.artifacts || []" :key="artifact">{{ artifact }}</code>
                </div>
                <div class="trace-block">
                  <span>Effective parameters</span>
                  <pre>{{ stepTraceParams }}</pre>
                </div>
              </details>
            </template>

            <template v-else>
              <div class="wb-banner is-info">
                <PhClock :size="15" weight="bold" aria-hidden="true" />
                {{ projectLoading ? 'Loading project…' : 'No gated analysis selected. Samples and design below are for project preparation; create a gated analysis in the sidebar to start the seven-step workflow.' }}
              </div>
              <WorkbenchDesignStep
                :project="project"
                :samples="samples"
                :workflow="null"
                :workflow-run="null"
                :gated-runs="gatedRuns"
                @refresh="onProjectRefresh"
                @select-run="selectRun"
              />
            </template>
          </template>
        </main>
      </div>
    </template>
  </div>
</template>

<style scoped>
.live-workbench {
  min-height: 100vh;
  color: var(--ink);
  background: var(--paper);
}

.wb-topbar {
  position: sticky;
  top: 0;
  z-index: 40;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 9px 24px;
  border-bottom: 1px solid var(--line);
  background: rgba(248, 250, 252, 0.94);
  backdrop-filter: blur(14px);
}

.wb-topbar-left, .wb-topbar-right { display: flex; align-items: center; gap: 10px; min-width: 0; }
.wb-brand { display: inline-flex; align-items: center; gap: 8px; color: var(--ink-strong); text-decoration: none; }
.wb-brand img { border-radius: 7px; }
.wb-brand span { display: flex; flex-direction: column; line-height: 1.2; }
.wb-brand strong { font-size: 13px; font-weight: 700; }
.wb-brand small { color: var(--muted); font-family: var(--font-mono); font-size: 8.5px; letter-spacing: 0.04em; text-transform: uppercase; }
.mode-pill { padding: 2px 7px; border: 1px solid rgba(37, 99, 235, 0.22); border-radius: 999px; background: #eff6ff; color: var(--teal-deep); font-family: var(--font-mono); font-size: 8.5px; font-weight: 600; white-space: nowrap; }
.api-health { display: inline-flex; align-items: center; gap: 5px; color: var(--muted); font-size: 10px; white-space: nowrap; }
.api-health i { width: 6px; height: 6px; border-radius: 50%; background: var(--success); }
.api-health.is-bad i { background: var(--danger); }
.wb-topbar .btn { min-height: 28px; font-size: 10px; text-decoration: none; }
.icon-btn { display: inline-flex; align-items: center; justify-content: center; width: 28px; height: 28px; border: 1px solid var(--line); border-radius: 7px; background: var(--surface); color: var(--ink-soft); cursor: pointer; }
.icon-btn:hover:not(:disabled) { border-color: var(--line-strong); color: var(--ink-strong); }
.icon-btn:disabled { opacity: 0.5; }

.wb-offline { display: flex; align-items: flex-start; gap: 10px; margin: 24px; padding: 16px; border: 1px solid #fecaca; border-radius: 10px; background: var(--danger-soft); color: var(--danger); }
.wb-offline strong { display: block; }
.wb-offline p { margin: 3px 0 0; font-size: 11px; }

.wb-banner { display: flex; align-items: flex-start; gap: 7px; margin: 12px 24px 0; padding: 8px 11px; border-radius: 8px; font-size: 11px; line-height: 1.45; }
.wb-banner.is-error { border: 1px solid #fecaca; background: var(--danger-soft); color: var(--danger); }
.wb-banner.is-ok { border: 1px solid #bbf7d0; background: var(--success-soft); color: var(--success); }
.wb-banner.is-info { border: 1px solid #bfdbfe; background: #eff6ff; color: #1d4ed8; margin: 0; }
.wb-banner.is-warn { border: 1px solid #fde68a; background: var(--warning-soft); color: var(--warning); margin: 0; }

.wb-layout { display: grid; grid-template-columns: 292px minmax(0, 1fr); gap: 14px; align-items: start; padding: 14px 24px 40px; }

.wb-sidebar { position: sticky; top: 58px; display: flex; flex-direction: column; gap: 10px; max-height: calc(100vh - 74px); overflow: auto; padding-right: 2px; }
.side-block { display: flex; flex-direction: column; gap: 7px; padding: 11px; border: 1px solid var(--line); border-radius: 10px; background: var(--surface); }
.side-kicker { color: var(--teal-deep); font-family: var(--font-mono); font-size: 8.5px; font-weight: 600; letter-spacing: 0.06em; text-transform: uppercase; }
.side-step-title { display: flex; align-items: flex-start; justify-content: space-between; gap: 8px; }
.side-step-title strong { color: var(--ink-strong); font-size: 11.5px; line-height: 1.35; }
.side-meta { color: var(--faint); font-size: 9.5px; line-height: 1.45; overflow-wrap: anywhere; }
.side-hint { color: var(--muted); font-size: 9.5px; line-height: 1.5; }
.side-hint code, .side-meta code { font-family: var(--font-mono); font-size: 9px; }
.side-locked { padding: 6px 7px; border: 1px solid #fde68a; border-radius: 6px; background: var(--warning-soft); color: var(--warning); font-size: 9.5px; line-height: 1.45; }
.side-link { display: inline-flex; align-items: center; gap: 4px; align-self: flex-start; padding: 0; border: 0; background: none; color: var(--color-secondary); font-size: 10px; font-weight: 600; cursor: pointer; }
.side-link.danger-link { color: var(--danger); }
.side-link.danger-link:hover { text-decoration: underline; }
.side-link:disabled { opacity: 0.55; cursor: not-allowed; text-decoration: none; }
.side-action-row { display: flex; align-items: center; justify-content: space-between; gap: 8px; flex-wrap: wrap; }
.side-form { display: flex; flex-direction: column; gap: 7px; padding-top: 6px; border-top: 1px dashed var(--line); }
.side-grid-2 { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 6px; }
.side-group { margin-top: 2px; color: var(--ink-soft); font-size: 9px; font-weight: 700; letter-spacing: 0.04em; text-transform: uppercase; }
.side-actions { display: flex; flex-direction: column; gap: 6px; }
.side-btn { width: 100%; justify-content: center; min-height: 30px; font-size: 10.5px; text-decoration: none; }
.danger-btn:hover:not(:disabled) { border-color: #fca5a5; color: var(--danger); }

.field { display: flex; flex-direction: column; gap: 3px; min-width: 0; }
.field-label { color: var(--ink-soft); font-size: 9.5px; font-weight: 600; line-height: 1.35; }
.field-label em { color: var(--faint); font-style: normal; font-weight: 400; }
.input { width: 100%; min-height: 30px; padding: 5px 7px; border: 1px solid var(--line-strong); border-radius: 7px; background: #fff; color: var(--ink); font-size: 10.5px; line-height: 1.4; }
.input:focus { outline: none; border-color: var(--color-secondary); box-shadow: 0 0 0 3px rgba(59, 130, 246, 0.15); }
.input:disabled { background: var(--surface-sunken); color: var(--muted); }

.wb-main { min-width: 0; display: flex; flex-direction: column; gap: 12px; }
.wb-welcome { padding: 42px 28px; border: 1px solid var(--line); border-radius: 12px; background: var(--surface); }
.wb-welcome h1 { color: var(--ink-strong); font-size: 22px; font-weight: 650; letter-spacing: -0.02em; }
.wb-welcome p { max-width: 66ch; margin-top: 6px; color: var(--muted); font-size: 12px; line-height: 1.55; }
.wb-heading { display: flex; align-items: flex-start; justify-content: space-between; gap: 12px; }
.wb-heading h1 { margin-top: 2px; color: var(--ink-strong); font-size: 19px; font-weight: 650; letter-spacing: -0.02em; }
.wb-heading p { margin-top: 3px; color: var(--muted); font-size: 11px; line-height: 1.5; overflow-wrap: anywhere; }
.wb-heading .btn { flex: none; min-height: 30px; font-size: 10px; }
.wb-kicker { color: var(--teal-deep); font-family: var(--font-mono); font-size: 8.5px; font-weight: 600; letter-spacing: 0.06em; text-transform: uppercase; }

.step-nav { display: flex; flex-wrap: wrap; gap: 6px; padding: 7px; border: 1px solid var(--line); border-radius: 11px; background: var(--surface); }
.step-nav-item { display: flex; align-items: center; gap: 6px; flex: 1 1 118px; min-width: 0; padding: 6px 8px; border: 1px solid transparent; border-radius: 8px; background: transparent; text-align: left; cursor: pointer; }
.step-nav-item:hover { background: var(--surface-muted); }
.step-nav-item.is-active { border-color: var(--color-secondary); background: #eff6ff; }
.step-nav-item.is-locked { opacity: 0.72; }
.step-nav-index { display: inline-flex; align-items: center; justify-content: center; flex: none; width: 19px; height: 19px; border-radius: 50%; background: var(--surface-sunken); color: var(--ink-soft); font-family: var(--font-mono); font-size: 9px; font-weight: 600; }
.step-nav-item.is-active .step-nav-index { background: var(--ink-strong); color: #fff; }
.step-nav-copy { display: flex; flex-direction: column; gap: 0; min-width: 0; }
.step-nav-copy strong { overflow: hidden; color: var(--ink-strong); font-size: 10px; font-weight: 650; text-overflow: ellipsis; white-space: nowrap; }
.step-nav-copy small { color: var(--muted); font-size: 8.5px; white-space: nowrap; }
.state-dot { flex: none; width: 6px; height: 6px; margin-left: auto; border-radius: 50%; background: var(--muted); }
.state-dot.tone-ok { background: var(--success); }
.state-dot.tone-warn { background: var(--warning); }
.state-dot.tone-busy { background: var(--color-secondary); }
.state-dot.tone-bad { background: var(--danger); }
.state-dot.tone-muted, .state-dot.tone-locked { background: var(--faint); }

.step-header-card { display: flex; align-items: flex-start; justify-content: space-between; gap: 12px; padding: 12px 13px; border: 1px solid var(--line); border-radius: 10px; background: var(--surface); }
.step-header-card h2 { margin-top: 2px; color: var(--ink-strong); font-size: 15px; font-weight: 650; letter-spacing: -0.01em; }
.step-meta { display: flex; align-items: center; flex-wrap: wrap; gap: 6px 9px; margin-top: 5px; color: var(--muted); font-size: 10px; }
.step-meta .mono { font-size: 9.5px; }
.locked-note { color: var(--warning); }
.step-error-note { margin-top: 5px; color: var(--danger); font-size: 10px; line-height: 1.45; }
.step-header-card .btn { flex: none; min-height: 29px; font-size: 10px; }
.step-header-actions { display: flex; align-items: center; gap: 6px; flex-wrap: wrap; justify-content: flex-end; }

.state-pill { display: inline-flex; align-items: center; padding: 2px 7px; border-radius: 999px; font-family: var(--font-mono); font-size: 9px; font-weight: 600; line-height: 1.4; white-space: nowrap; }
.state-pill.tone-ok { background: var(--success-soft); color: var(--success); }
.state-pill.tone-warn { background: var(--warning-soft); color: var(--warning); }
.state-pill.tone-busy { background: #dbeafe; color: #1d4ed8; }
.state-pill.tone-bad { background: var(--danger-soft); color: var(--danger); }
.state-pill.tone-muted { background: var(--surface-sunken); color: var(--muted); }

.step-content { min-width: 0; }
.embedded-view { display: flex; flex-direction: column; gap: 0; min-width: 0; }
.step-empty-inline, .wb-empty-panel { display: flex; flex-direction: column; align-items: center; gap: 5px; padding: 28px 16px; border: 1px dashed var(--line-strong); border-radius: 10px; background: var(--surface); color: var(--muted); font-size: 11px; line-height: 1.5; text-align: center; }
.wb-empty-panel strong { color: var(--ink-soft); }
.wb-empty-panel p { max-width: 70ch; margin: 0; }

.review-bar { display: flex; flex-direction: column; gap: 9px; padding: 13px; border: 1px solid #fcd34d; border-radius: 10px; background: #fffdf5; }
.review-head { display: flex; align-items: flex-start; justify-content: space-between; gap: 10px; }
.review-head h3 { margin-top: 2px; color: var(--ink-strong); font-size: 13px; font-weight: 650; }
.review-head p { margin-top: 2px; color: var(--muted); font-size: 10.5px; line-height: 1.45; }
.review-textarea { resize: vertical; min-height: 52px; font-family: inherit; }
.review-actions { display: flex; gap: 7px; flex-wrap: wrap; }
.review-actions .btn { min-height: 32px; font-size: 11px; }
.review-done { display: flex; align-items: flex-start; gap: 6px; padding: 9px 11px; border: 1px solid #bbf7d0; border-radius: 8px; background: var(--success-soft); color: var(--success); font-size: 10.5px; line-height: 1.45; }

.step-trace { padding: 9px 11px; border: 1px solid var(--line); border-radius: 9px; background: var(--surface); font-size: 10px; }
.step-trace summary { color: var(--ink-soft); font-weight: 600; cursor: pointer; }
.trace-grid { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 6px; margin-top: 9px; }
.trace-grid > div { display: flex; flex-direction: column; gap: 1px; min-width: 0; padding: 6px 7px; border: 1px solid var(--line); border-radius: 6px; background: var(--surface-muted); }
.trace-grid span, .trace-block > span { color: var(--faint); font-size: 8.5px; font-weight: 600; letter-spacing: 0.04em; text-transform: uppercase; }
.trace-grid code, .trace-block code { display: block; color: var(--ink-soft); font-family: var(--font-mono); font-size: 9px; overflow-wrap: anywhere; }
.trace-block { display: flex; flex-direction: column; gap: 3px; margin-top: 8px; }
.trace-block pre { margin: 2px 0 0; padding: 8px; overflow: auto; border: 1px solid var(--line); border-radius: 6px; background: var(--surface-muted); color: var(--ink-soft); font-family: var(--font-mono); font-size: 9px; line-height: 1.5; }

.muted { color: var(--faint); }
.spin { animation: wb-spin 0.9s linear infinite; }
@keyframes wb-spin { to { transform: rotate(360deg); } }

@media (max-width: 1080px) {
  .wb-layout { grid-template-columns: minmax(0, 1fr); padding: 12px 14px 28px; }
  .wb-sidebar { position: static; max-height: none; display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); align-items: start; }
}
@media (max-width: 760px) {
  .wb-topbar { flex-wrap: wrap; padding: 8px 12px; }
  .wb-banner { margin: 10px 12px 0; }
  .wb-sidebar { grid-template-columns: minmax(0, 1fr); }
  .wb-heading, .step-header-card, .review-head { flex-direction: column; }
  .step-nav { flex-wrap: nowrap; overflow-x: auto; }
  .step-nav-item { flex: none; width: 132px; }
  .trace-grid { grid-template-columns: minmax(0, 1fr); }
}
</style>
