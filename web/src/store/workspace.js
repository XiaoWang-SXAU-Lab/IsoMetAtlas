import { reactive, watch } from 'vue'
import { realData, realProject } from '../data/real.js'
import { STEPS, STEP_IDS, getStep, stepIndex } from '../data/steps.js'

// Real-data workbench store. Every result shown by the step views is the
// stored legacy IsoMetAtlas evidence export for the 4-run negative-mode C18
// reference subset. Step "runs" in this front-end-only preview replay that
// stored real evidence with a short progress state; they do not recompute
// uploaded files. The UI states this boundary in the topbar/footer and docs.

export const STORAGE_KEY = 'isometatlas.workbench.real.v1'
const STORAGE_VERSION = 1
const RESULT_KEYS = ['peak', 'qc', 'pairing', 'network', 'annotation', 'pathway']
const REFERENCE_RUN_AT = '20 Nov 2026 · 03:10'
const RUN_MS = {
  project: 1100,
  peak: 1500,
  qc: 1250,
  pairing: 1400,
  network: 1400,
  annotation: 1350,
  pathway: 1200,
}

const deepClone = (value) => (value == null ? value : JSON.parse(JSON.stringify(value)))

function cloneResults() {
  const results = {}
  for (const key of RESULT_KEYS) results[key] = deepClone(realData[key])
  return results
}

function buildReferenceState() {
  return {
    version: STORAGE_VERSION,
    datasetSource: 'reference',
    sampleSheetName: 'sample-ingest/summary.json',
    project: deepClone(realProject),
    samples: deepClone(realData.samples),
    validation: deepClone(realData.validation),
    results: cloneResults(),
    completed: Object.fromEntries(STEP_IDS.map((id) => [id, true])),
    activeStep: 'project',
    runAt: Object.fromEntries(STEP_IDS.map((id) => [id, REFERENCE_RUN_AT])),
    savedAt: Date.now(),
  }
}

export const workspace = reactive({
  ...buildReferenceState(),
  running: null,
  toasts: [],
  sidebarOpen: false,
  saveState: 'saved',
})

function loadPersistedState() {
  if (typeof window === 'undefined') return
  try {
    const raw = window.localStorage.getItem(STORAGE_KEY)
    if (!raw) return
    const saved = JSON.parse(raw)
    if (!saved || saved.version !== STORAGE_VERSION) return
    if (!STEP_IDS.includes(saved.activeStep)) saved.activeStep = 'project'
    workspace.datasetSource = saved.datasetSource === 'reference' ? 'reference' : 'custom'
    workspace.sampleSheetName = saved.sampleSheetName || null
    workspace.project = { ...workspace.project, ...(saved.project || {}) }
    if (Array.isArray(saved.samples)) workspace.samples = saved.samples
    workspace.validation = saved.validation ?? null
    workspace.completed = Object.fromEntries(
      STEP_IDS.map((id) => [id, Boolean(saved.completed?.[id])]),
    )
    workspace.runAt = { ...(saved.runAt || {}) }
    workspace.activeStep = saved.activeStep
    workspace.savedAt = saved.savedAt || Date.now()
    // Never restore a session on a locked step.
    if (stepIndex(workspace.activeStep) > 0) {
      const prev = STEP_IDS[stepIndex(workspace.activeStep) - 1]
      if (!workspace.completed[prev]) workspace.activeStep = 'project'
    }
    workspace.results = cloneResults()
  } catch {
    // Corrupt local drafts fall back to the complete real reference workspace.
  }
}

loadPersistedState()

function serializeState() {
  return {
    version: STORAGE_VERSION,
    datasetSource: workspace.datasetSource,
    sampleSheetName: workspace.sampleSheetName,
    project: workspace.project,
    samples: workspace.samples,
    validation: workspace.validation,
    completed: workspace.completed,
    activeStep: workspace.activeStep,
    runAt: workspace.runAt,
    savedAt: workspace.savedAt,
  }
}

let saveTimer = null
function persistSoon() {
  if (typeof window === 'undefined') return
  workspace.saveState = 'saving'
  window.clearTimeout(saveTimer)
  saveTimer = window.setTimeout(() => {
    try {
      workspace.savedAt = Date.now()
      window.localStorage.setItem(STORAGE_KEY, JSON.stringify(serializeState()))
      workspace.saveState = 'saved'
    } catch {
      workspace.saveState = 'error'
    }
  }, 180)
}

watch(
  () => [
    workspace.activeStep,
    workspace.samples,
    workspace.project,
    workspace.completed,
    workspace.validation,
    workspace.datasetSource,
    workspace.sampleSheetName,
  ],
  persistSoon,
  { deep: true },
)

// ---------------------------------------------------------------------------
// Toast helpers
// ---------------------------------------------------------------------------
let toastId = 0
export function pushToast({ title, message = '', tone = 'neutral', timeout = 4600 }) {
  const id = ++toastId
  workspace.toasts.push({ id, title, message, tone })
  if (typeof window !== 'undefined') window.setTimeout(() => dismissToast(id), timeout)
  return id
}

export function dismissToast(id) {
  const index = workspace.toasts.findIndex((toast) => toast.id === id)
  if (index >= 0) workspace.toasts.splice(index, 1)
}

// ---------------------------------------------------------------------------
// Step state
// ---------------------------------------------------------------------------
export function isUnlocked(id) {
  const idx = stepIndex(id)
  if (idx <= 0) return true
  return Boolean(workspace.completed[STEP_IDS[idx - 1]])
}

// The real evidence is read-only in this viewer; no dirty/stale states arise.
// These helpers stay part of the shared component contract.
export function isDirty() {
  return false
}

export function isStale() {
  return false
}

export function staleReason() {
  return ''
}

export function stepSummary(id) {
  if (!workspace.completed[id]) {
    return id === 'project' ? 'Awaiting validation' : 'Not loaded yet'
  }
  return getStep(id).summary
}

export function activeStepMeta() {
  return getStep(workspace.activeStep)
}

export function nextStepId(id = workspace.activeStep) {
  const idx = stepIndex(id)
  return idx >= 0 && idx < STEP_IDS.length - 1 ? STEP_IDS[idx + 1] : null
}

export function previousStepId(id = workspace.activeStep) {
  const idx = stepIndex(id)
  return idx > 0 ? STEP_IDS[idx - 1] : null
}

export function selectStep(id) {
  if (!STEP_IDS.includes(id)) return
  if (!isUnlocked(id)) return
  if (workspace.running) return
  workspace.activeStep = id
  workspace.sidebarOpen = false
  if (typeof window !== 'undefined') {
    const target = `#/step/${id}`
    if (window.location.hash !== target) window.history.replaceState(null, '', target)
    window.scrollTo({ top: 0 })
  }
}

// ---------------------------------------------------------------------------
// Local input editing (project initialization only)
// ---------------------------------------------------------------------------
function markCustomData() {
  workspace.datasetSource = 'custom'
}

function slugFromFile(name) {
  return name
    .replace(/\.mzml$/i, '')
    .replace(/[^\w.-]+/g, '-')
    .replace(/^-+|-+$/g, '')
}

export function addRawFiles(fileList) {
  const files = Array.from(fileList || [])
  if (!files.length) return 0
  let added = 0
  for (const file of files) {
    const id = slugFromFile(file.name) || `sample-${workspace.samples.length + 1}`
    if (workspace.samples.some((s) => s.fileName === file.name || s.id === id)) continue
    workspace.samples.push({
      id,
      fileName: file.name,
      path: `uploads/${file.name}`,
      group: 'Unassigned',
      role: 'unknown',
      tissue: '—',
      replicate: null,
      polarity: workspace.project.polarity || 'negative',
      injection: workspace.samples.length + 1,
      sizeMB: Number((file.size / 1048576).toFixed(1)),
      ms1Scans: 0,
      ms2Scans: 0,
      status: 'advisory',
      note: 'Awaiting sample sheet mapping',
    })
    added += 1
  }
  if (added) {
    markCustomData()
    pushToast({
      title: `${added} raw file${added === 1 ? '' : 's'} added`,
      message: 'Map groups and tissue in the sample sheet, then validate again.',
      tone: 'success',
    })
  }
  return added
}

export function applySampleSheet(rows, fileName = 'sample_info.csv') {
  if (!Array.isArray(rows) || !rows.length) {
    pushToast({ title: 'Sample sheet is empty', message: 'Expected at least one sample row with sample_id and group.', tone: 'warning' })
    return false
  }
  const existing = new Map(workspace.samples.map((s) => [s.id, s]))
  const next = []
  const roleMap = {
    blank: 'blank',
    is: 'internal_standard',
    internal_standard: 'internal_standard',
    qc: 'qc',
    c12: 'mock',
    mock: 'mock',
    light: 'mock',
    c13: 'label',
    label: 'label',
    heavy: 'label',
    unknown: 'unknown',
  }
  rows.forEach((row, index) => {
    const rawId = String(row.sample_id || row.sample || row.id || row.sample_name || '').trim()
    if (!rawId) return
    const id = rawId.replace(/^(neg|pos):/i, '')
    const prev = existing.get(id) || {}
    const fileName = row.file || row.file_name || row.filename || prev.fileName || `${id}.mzML`
    let group = String(row.group || '').trim()
    const roleIn = String(row.role || group || '').trim().toLowerCase()
    let role = roleMap[roleIn] || prev.role || 'unknown'
    if (!group) {
      group = { blank: 'Blank', internal_standard: 'IS', qc: 'QC', mock: 'C12', label: 'C13' }[role] || 'Unassigned'
    }
    if (role === 'unknown' && group) role = roleMap[group.toLowerCase()] || 'unknown'
    const replicateRaw = row.replicate ?? row.rep ?? prev.replicate
    const replicate = replicateRaw === '' || replicateRaw == null ? null : Number(replicateRaw)
    const injectionRaw = row.injection ?? row.injection_order ?? row.order ?? prev.injection
    const injection = Number.isFinite(Number(injectionRaw)) ? Number(injectionRaw) : index + 1
    const sizeRaw = row.size_mb ?? row.sizeMB ?? prev.sizeMB
    const sizeMB = Number.isFinite(Number(sizeRaw)) && Number(sizeRaw) > 0 ? Number(Number(sizeRaw).toFixed(1)) : Number(prev.sizeMB || 0)
    next.push({
      ...prev,
      id,
      fileName,
      path: prev.path || `uploads/${fileName}`,
      group,
      role,
      tissue: String(row.tissue || prev.tissue || '—').trim() || '—',
      replicate: Number.isFinite(replicate) ? replicate : null,
      polarity: String(row.polarity || workspace.project.polarity || 'negative').trim(),
      injection,
      sizeMB: sizeMB || 0,
      ms1Scans: Number(prev.ms1Scans || 0),
      ms2Scans: Number(prev.ms2Scans || 0),
      status: group === 'Unassigned' ? 'advisory' : prev.status || 'valid',
      note: prev.note || '',
    })
  })
  if (!next.length) {
    pushToast({ title: 'No sample rows found', message: 'The sheet needs a sample_id column.', tone: 'warning' })
    return false
  }
  for (const prev of workspace.samples) {
    if (!next.some((row) => row.id === prev.id)) next.push(prev)
  }
  workspace.samples = next
  workspace.sampleSheetName = fileName
  workspace.datasetSource = 'custom'
  workspace.validation = null
  pushToast({
    title: 'Sample sheet mapped',
    message: `${next.length} sample records updated. Re-validate the raw inputs.`,
    tone: 'success',
  })
  return true
}

// ---------------------------------------------------------------------------
// Validation
// ---------------------------------------------------------------------------
function isReferenceDataset() {
  const ids = workspace.samples.map((sample) => sample.id).sort()
  return ids.length === 4 && ['BK_05', 'QC_01', 'soybean-C12-leaf-1', 'soybean-C13-leaf-1'].every((id) => ids.includes(id))
}

function computeCustomValidation() {
  const samples = workspace.samples
  const counts = samples.reduce((acc, s) => {
    acc[s.group] = (acc[s.group] || 0) + 1
    return acc
  }, {})
  const unassigned = samples.filter((s) => s.group === 'Unassigned' || s.role === 'unknown').length
  const badExt = samples.filter((s) => !/\.mzml$/i.test(s.fileName || '')).length
  const zeroSize = samples.filter((s) => !s.sizeMB).length
  const noQC = !counts.QC
  const noBlank = !counts.Blank
  const noLabeled = !(counts.C12 || counts.C13)
  const warnings = []
  const checks = [
    {
      id: 'inventory',
      title: 'Raw file inventory',
      detail: `${samples.length} mzML file${samples.length === 1 ? '' : 's'} registered in this project.`,
      status: 'pass',
      value: `${samples.length} files`,
      meta: 'preflight',
    },
    {
      id: 'format',
      title: 'Raw format & extension',
      detail: badExt ? `${badExt} file(s) do not use the .mzML extension and will be skipped.` : 'All files declare the .mzML extension; no upload is recomputed in this front-end preview.',
      status: badExt ? 'warn' : 'pass',
      value: badExt ? `${samples.length - badExt} / ${samples.length}` : `${samples.length} / ${samples.length}`,
      meta: 'preflight',
    },
    {
      id: 'roles',
      title: 'Sample roles resolved',
      detail: unassigned ? `${unassigned} sample(s) have no group or role. Upload a sample sheet to map them.` : 'Every sample has a group, role and injection position.',
      status: unassigned ? 'warn' : 'pass',
      value: unassigned ? `${samples.length - unassigned} / ${samples.length}` : `${samples.length} / ${samples.length}`,
      meta: 'sample sheet',
    },
    {
      id: 'qc',
      title: 'QC & blank anchors',
      detail: noQC || noBlank ? 'At least one QC and one process blank are needed for meaningful diagnostics.' : `${counts.QC} QC injection${counts.QC === 1 ? '' : 's'} and ${counts.Blank} process blank${counts.Blank === 1 ? '' : 's'} are present.`,
      status: noQC || noBlank ? 'warn' : 'pass',
      value: `${counts.QC || 0} QC · ${counts.Blank || 0} blank`,
      meta: 'design',
    },
    {
      id: 'labeled',
      title: 'Labeled sample coverage',
      detail: noLabeled ? 'No ¹²C / ¹³C labeled sample groups were found for pairing.' : 'Light and heavy sample groups are present for isotope pairing.',
      status: noLabeled ? 'warn' : 'pass',
      value: noLabeled ? 'missing' : `${(counts.C12 || 0) + (counts.C13 || 0)} labeled`,
      meta: 'design',
    },
    {
      id: 'injection',
      title: 'Injection design',
      detail: 'QC and blank placement are descriptive in this static evidence viewer.',
      status: samples.some((s) => !s.injection) ? 'warn' : 'pass',
      value: samples.some((s) => !s.injection) ? 'incomplete' : 'ordered',
      meta: 'design',
    },
    {
      id: 'size',
      title: 'File size sanity',
      detail: zeroSize ? `${zeroSize} file(s) have no recorded size.` : 'Every raw file reports a non-zero size.',
      status: zeroSize ? 'warn' : 'pass',
      value: zeroSize ? `${samples.length - zeroSize} / ${samples.length}` : `${samples.length} / ${samples.length}`,
      meta: 'preflight',
    },
  ]
  if (unassigned) warnings.push({ title: `${unassigned} sample${unassigned === 1 ? '' : 's'} awaiting mapping`, detail: 'Open Data input → Sample information and load a sample sheet.', sample: '—', level: 'warn' })
  if (noQC || noBlank) warnings.push({ title: 'QC / blank anchors incomplete', detail: 'Some sample diagnostics may not be meaningful without both QC and blank groups.', sample: '—', level: 'warn' })
  if (badExt) warnings.push({ title: 'Non-mzML files present', detail: 'Only .mzML files are consumed by the legacy processing pipeline.', sample: '—', level: 'warn' })
  if (zeroSize) warnings.push({ title: 'File size missing', detail: 'Re-add raw files so size metadata can be recorded.', sample: '—', level: 'info' })
  if (!unassigned && !noQC && !noBlank && !badExt) {
    warnings.push({ title: 'Stored reference evidence only', detail: 'Custom inputs are listed for project organization; this front-end preview does not recompute results for uploaded files.', sample: '—', level: 'info' })
  }
  const passed = checks.filter((c) => c.status === 'pass').length
  const warned = checks.filter((c) => c.status === 'warn').length
  return {
    status: 'passed',
    score: Math.max(60, 100 - warned * 6),
    summary: { passed, warnings: warned, failed: 0 },
    checks,
    advisories: warnings,
  }
}

export function runProjectValidationPreview() {
  if (!workspace.samples.length) return null
  if (isReferenceDataset() && workspace.datasetSource === 'reference') return deepClone(realData.validation)
  return computeCustomValidation()
}

// ---------------------------------------------------------------------------
// Step execution — replay stored real evidence with progress feedback
// ---------------------------------------------------------------------------
let activeRunToken = 0

function wait(ms) {
  return new Promise((resolve) => window.setTimeout(resolve, ms))
}

export async function runStep(id = workspace.activeStep) {
  if (workspace.running) return false
  if (!isUnlocked(id)) return false
  if (id === 'project' && !workspace.samples.length) {
    pushToast({ title: 'No raw files yet', message: 'Add mzML files or load the real reference dataset before validating.', tone: 'warning' })
    return false
  }
  const token = ++activeRunToken
  const meta = getStep(id)
  const phases = meta.phases || ['Working']
  workspace.running = { id, percent: 0, phaseIndex: 0, phase: phases[0] }
  workspace.saveState = 'saved'

  const startedAt = Date.now()
  const total = RUN_MS[id] || 1300
  while (true) {
    if (token !== activeRunToken) return false
    const elapsed = Date.now() - startedAt
    const percent = Math.min(100, Math.round((elapsed / total) * 100))
    const phaseIndex = Math.min(phases.length - 1, Math.floor((percent / 100) * phases.length))
    workspace.running = { id, percent, phaseIndex, phase: phases[phaseIndex] }
    if (elapsed >= total) break
    await wait(55)
  }
  if (token !== activeRunToken) return false

  if (id === 'project') {
    workspace.validation = runProjectValidationPreview()
  }
  workspace.running = null
  workspace.completed[id] = true
  workspace.runAt[id] = 'Just now'
  pushToast({
    title: `${meta.nav} loaded`,
    message: idxLast(id) ? 'The real reference evidence is complete. Export a review pack or inspect any step.' : 'Real evidence is ready. Continue to the next step when you are ready.',
    tone: 'success',
  })
  return true
}

function idxLast(id) {
  return stepIndex(id) === STEP_IDS.length - 1
}

// ---------------------------------------------------------------------------
// Reference dataset + project lifecycle
// ---------------------------------------------------------------------------
export function loadReferenceDataset() {
  workspace.samples = deepClone(realData.samples)
  workspace.sampleSheetName = 'sample-ingest/summary.json'
  workspace.datasetSource = 'reference'
  workspace.validation = null
  workspace.results = cloneResults()
  workspace.project.polarity = 'negative'
  for (const id of STEP_IDS) {
    workspace.completed[id] = false
    workspace.runAt[id] = null
  }
  workspace.activeStep = 'project'
  workspace.running = null
  persistSoon()
  pushToast({
    title: 'Real reference dataset loaded',
    message: '4 real negative-mode mzML runs and the legacy sample manifest are ready to validate.',
    tone: 'teal',
  })
}

// Compatibility alias for existing components / dialog bindings.
export const loadDemoDataset = loadReferenceDataset

export function createProject({ name, path, species = 'Glycine max', description = '', polarity = 'negative' }) {
  const cleanName = String(name || '').trim() || 'Untitled project'
  const cleanPath = String(path || '').trim() || `~/IsoMetAtlas/projects/${cleanName.toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-+|-+$/g, '') || 'untitled'}`
  activeRunToken += 1
  workspace.datasetSource = 'custom'
  workspace.sampleSheetName = null
  workspace.project = {
    id: `project-${Date.now()}`,
    name: cleanName,
    code: 'DRAFT-01',
    path: cleanPath,
    species,
    tissue: '—',
    description: description || 'New IsoMetAtlas project. Load the real 4-run reference dataset to explore the stored evidence.',
    polarity,
    method: 'C18 · DDA · Orbitrap · real legacy evidence reference',
    operator: 'Local workspace',
    createdAt: new Date().toISOString().slice(0, 10),
    lastRun: null,
    dataMode: 'real',
  }
  workspace.samples = []
  workspace.validation = null
  workspace.results = cloneResults()
  workspace.completed = Object.fromEntries(STEP_IDS.map((id) => [id, false]))
  workspace.activeStep = 'project'
  workspace.runAt = {}
  workspace.running = null
  workspace.toasts = []
  persistSoon()
  pushToast({
    title: 'Project created',
    message: 'Load the real reference dataset or add local mzML files in Data input to begin.',
    tone: 'teal',
  })
  if (typeof window !== 'undefined') window.history.replaceState(null, '', '#/step/project')
}

export function restoreReferenceWorkspace() {
  activeRunToken += 1
  const fresh = buildReferenceState()
  workspace.datasetSource = fresh.datasetSource
  workspace.sampleSheetName = fresh.sampleSheetName
  workspace.project = fresh.project
  workspace.samples = fresh.samples
  workspace.validation = fresh.validation
  workspace.results = fresh.results
  workspace.completed = fresh.completed
  workspace.activeStep = 'project'
  workspace.runAt = fresh.runAt
  workspace.running = null
  persistSoon()
  if (typeof window !== 'undefined') window.history.replaceState(null, '', '#/step/project')
  pushToast({ title: 'Real reference workspace restored', message: 'The stored 4-run legacy evidence export is back in view.', tone: 'teal' })
}

// Compatibility alias.
export const restoreDemoWorkspace = restoreReferenceWorkspace

// ---------------------------------------------------------------------------
// Export review pack
// ---------------------------------------------------------------------------
function downloadBlob(filename, text, type = 'application/json') {
  const blob = new Blob([text], { type })
  const url = URL.createObjectURL(blob)
  const anchor = document.createElement('a')
  anchor.href = url
  anchor.download = filename
  document.body.appendChild(anchor)
  anchor.click()
  anchor.remove()
  window.setTimeout(() => URL.revokeObjectURL(url), 2000)
}

export function exportReviewPack() {
  const results = workspace.results
  const summary = {
    exportedAt: new Date().toISOString(),
    application: 'IsoMetAtlas front-end v1 — real reference view',
    note: 'Read-only view of a real legacy IsoMetAtlas evidence export (4-run negative-mode subset). No synthetic values. Evidence is putative; no standards/FDR/independent validation. Not recomputed in the browser.',
    project: workspace.project,
    sampleScope: {
      referenceSubset: 4,
      fullNegativeModeManifest: 29,
      hasISNEG: true,
      isIncludedInEvidenceExport: false,
      samples: workspace.samples.map((sample) => sample.id),
    },
    workflow: STEPS.map((step) => ({
      id: step.id,
      title: step.title,
      loaded: Boolean(workspace.completed[step.id]),
      runAt: workspace.runAt[step.id] || null,
      summary: workspace.completed[step.id] ? step.summary : 'Not loaded',
    })),
    validation: workspace.validation
      ? { summary: workspace.validation.summary, checks: workspace.validation.checks, advisories: workspace.validation.advisories }
      : null,
    metrics: {
      peak: results.peak?.metrics,
      qc: results.qc?.metrics,
      pairing: results.pairing?.metrics,
      network: results.network?.metrics,
      annotation: results.annotation?.metrics,
      pathway: results.pathway?.metrics,
    },
    focusedEvidence: {
      pair: results.pairing?.selected,
      networkCluster: results.network?.selected?.clusterId,
      networkNode: results.network?.selected?.selectedNodeId,
      annotation: results.annotation?.selected,
      pathway: results.pathway?.enrichment?.[0] || null,
    },
    provenance: {
      legacyDataset: realProject.id,
      evidenceSchema: realProject.evidenceSchema,
      sourceRuns: realProject.sourceRuns,
    },
  }
  const stamp = new Date().toISOString().slice(0, 10)
  const code = (workspace.project.code || 'review').replace(/[^\w-]+/g, '-')
  downloadBlob(`isometatlas-real-review-${code}-${stamp}.json`, JSON.stringify(summary, null, 2))
  pushToast({ title: 'Review pack exported', message: `isometatlas-real-review-${code}-${stamp}.json`, tone: 'success' })
}

export { realData, realProject }
