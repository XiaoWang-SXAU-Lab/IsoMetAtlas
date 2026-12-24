<script setup>
import { computed, onBeforeUnmount, onMounted, reactive, ref } from 'vue'
import {
  PhArrowClockwise,
  PhArrowLeft,
  PhCheckCircle,
  PhClock,
  PhFileCsv,
  PhFlask,
  PhFolderOpen,
  PhListChecks,
  PhPlay,
  PhPlus,
  PhSpinnerGap,
  PhStop,
  PhTrash,
  PhUploadSimple,
  PhWarningCircle,
  PhX,
} from '@phosphor-icons/vue'
import { api } from '../api'
import LiveRunResults from './LiveRunResults.vue'
import LiveAnnotationView from './LiveAnnotationView.vue'
import LiveNetworkView from './LiveNetworkView.vue'
import LiveEvidenceBrowser from './LiveEvidenceBrowser.vue'
import LiveLibraryReview from './LiveLibraryReview.vue'
import LiveLibraryRelease from './LiveLibraryRelease.vue'

const healthOk = ref(false)
const healthChecking = ref(false)
const healthText = ref('Checking backend…')
const notice = ref('')
const error = ref('')

const projects = ref([])
const selectedProjectId = ref('')
const project = ref(null)
const samples = ref([])
const runs = ref([])
const selectedRunId = ref('')
const run = ref(null)
const runJobs = ref([])

const busy = reactive({
  projects: false,
  project: false,
  samples: false,
  runCreate: false,
  runAction: false,
})
const creatingProject = ref(false)
const projectForm = reactive({ name: '', description: '' })

const uploadFile = ref(null)
const uploadInput = ref(null)
const uploadForm = reactive({ sample_id: '', role: 'qc', polarity: 'neg', normalized_id: '', group: '' })
const registerForm = reactive({ mzml_path: '', sample_id: '', role: 'unknown', polarity: 'neg', normalized_id: '', group: '' })

const runForm = reactive({
  polarity: 'both',
  workers: 4,
  threads: 2,
  noise_threshold_int: 500,
  mass_error_ppm: 10,
  chrom_fwhm: 5,
  chrom_peak_snr: 3,
  assoc_mz_tol_ppm: 10,
  assoc_rt_tol_seconds: 30,
  isotope_min_enrichment: 1.5,
  mirror_min_cosine: 0.5,
  network_mz_tol_ppm: 5,
  network_rt_tol_seconds: 3,
  network_min_correlation: 0.75,
})

const activeJobId = ref('')
const activeLog = ref('')
const activeTables = ref([])
const activeJobLoading = ref(false)

let pollTimer = null

const ROLE_OPTIONS = ['qc', 'blank', 'mock', 'label', 'standard', 'unknown']

const activeJob = computed(() => runJobs.value.find((job) => job.id === activeJobId.value) || null)
const activeRun = computed(() => run.value && run.value.status && ['queued', 'running'].includes(run.value.status))
const canRetryRun = computed(() => run.value && ['failed', 'cancelled'].includes(run.value.status))
const sampleSummary = computed(() => {
  const counts = {}
  for (const sample of samples.value) counts[sample.polarity] = (counts[sample.polarity] || 0) + 1
  return `${samples.value.length} sample${samples.value.length === 1 ? '' : 's'} · neg ${counts.neg || 0} / pos ${counts.pos || 0}`
})

function clearMessages() {
  notice.value = ''
  error.value = ''
}

function showError(err, fallback = 'Request failed') {
  error.value = String(err?.message || err || fallback)
}

function fmtBytes(value) {
  const n = Number(value) || 0
  if (n < 1024) return `${n} B`
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`
  if (n < 1024 * 1024 * 1024) return `${(n / (1024 * 1024)).toFixed(1)} MB`
  return `${(n / (1024 * 1024 * 1024)).toFixed(2)} GB`
}

function fmtTime(value) {
  if (!value) return '—'
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return value
  return date.toLocaleString()
}

function shortSha(value) {
  return value ? `${String(value).slice(0, 10)}…` : '—'
}

function statusTone(status) {
  if (status === 'succeeded' || status === 'complete') return 'ok'
  if (status === 'failed' || status === 'error') return 'bad'
  if (status === 'running' || status === 'queued' || status === 'pending') return 'busy'
  if (status === 'cancelled') return 'warn'
  return 'muted'
}

function statusLabel(status) {
  return String(status || 'unknown').replace(/_/g, ' ')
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

async function loadProjects() {
  busy.projects = true
  try {
    const data = await api.listProjects()
    projects.value = data.projects || []
  } catch (err) {
    showError(err, 'Could not load projects')
  } finally {
    busy.projects = false
  }
}

async function loadProjectData(projectId) {
  if (!projectId) return
  busy.project = true
  try {
    const [p, s, r] = await Promise.all([
      api.getProject(projectId),
      api.listSamples(projectId),
      api.listRuns(projectId),
    ])
    project.value = p
    samples.value = s.samples || []
    runs.value = r.runs || []
    if (selectedRunId.value && !runs.value.some((entry) => entry.id === selectedRunId.value)) {
      selectedRunId.value = ''
      run.value = null
      runJobs.value = []
    }
  } catch (err) {
    showError(err, 'Could not load project')
  } finally {
    busy.project = false
  }
}

async function selectProject(projectId) {
  clearPoll()
  clearMessages()
  selectedProjectId.value = projectId
  selectedRunId.value = ''
  run.value = null
  runJobs.value = []
  activeJobId.value = ''
  uploadFile.value = null
  Object.assign(uploadForm, { sample_id: '', role: 'qc', polarity: 'neg', normalized_id: '', group: '' })
  Object.assign(registerForm, { mzml_path: '', sample_id: '', role: 'unknown', polarity: 'neg', normalized_id: '', group: '' })
  await loadProjectData(projectId)
}

async function refreshAll() {
  clearMessages()
  await checkHealth()
  if (!healthOk.value) return
  await loadProjects()
  if (selectedProjectId.value) await loadProjectData(selectedProjectId.value)
}

async function createProject() {
  clearMessages()
  if (!projectForm.name.trim()) {
    error.value = 'Project name is required.'
    return
  }
  creatingProject.value = true
  try {
    const created = await api.createProject({
      name: projectForm.name.trim(),
      description: projectForm.description.trim(),
    })
    projectForm.name = ''
    projectForm.description = ''
    await loadProjects()
    await selectProject(created.id)
    notice.value = `Project ${created.name} created.`
  } catch (err) {
    showError(err, 'Could not create project')
  } finally {
    creatingProject.value = false
  }
}

async function onReferenceChange(event) {
  clearMessages()
  const reference = event.target.value
  try {
    const updated = await api.updateProject(project.value.id, { reference_sample: reference })
    project.value = updated
    notice.value = reference ? `Reference sample set to ${reference}.` : 'Reference sample cleared.'
  } catch (err) {
    showError(err, 'Could not update reference sample')
    await loadProjectData(project.value.id)
  }
}

function onUploadFileChange(event) {
  const file = event.target.files?.[0] || null
  uploadFile.value = file
  if (!file) return
  const stem = file.name.replace(/\.mzml$/i, '')
  if (!uploadForm.normalized_id.trim()) uploadForm.normalized_id = stem
  if (!uploadForm.sample_id.trim()) uploadForm.sample_id = stem
}

async function submitUpload() {
  clearMessages()
  if (!uploadFile.value) {
    error.value = 'Choose a .mzML file first.'
    return
  }
  busy.samples = true
  try {
    const sample = await api.uploadSample(project.value.id, uploadFile.value, {
      sample_id: uploadForm.sample_id,
      role: uploadForm.role,
      polarity: uploadForm.polarity,
      normalized_id: uploadForm.normalized_id,
      group: uploadForm.group,
    })
    notice.value = `Uploaded ${sample.sample_id} (${fmtBytes(sample.bytes)}).`
    uploadFile.value = null
    if (uploadInput.value) uploadInput.value.value = ''
    Object.assign(uploadForm, { sample_id: '', role: 'qc', polarity: 'neg', normalized_id: '', group: '' })
    await loadProjectData(project.value.id)
  } catch (err) {
    showError(err, 'Upload failed')
  } finally {
    busy.samples = false
  }
}

async function submitRegister() {
  clearMessages()
  if (!registerForm.mzml_path.trim()) {
    error.value = 'Local mzML path is required.'
    return
  }
  busy.samples = true
  try {
    const sample = await api.registerSample(project.value.id, {
      mzml_path: registerForm.mzml_path.trim(),
      sample_id: registerForm.sample_id,
      role: registerForm.role,
      polarity: registerForm.polarity,
      normalized_id: registerForm.normalized_id,
      group: registerForm.group,
    })
    notice.value = `Registered ${sample.sample_id} (copied into project storage).`
    Object.assign(registerForm, { mzml_path: '', sample_id: '', role: 'unknown', polarity: 'neg', normalized_id: '', group: '' })
    await loadProjectData(project.value.id)
  } catch (err) {
    showError(err, 'Registration failed')
  } finally {
    busy.samples = false
  }
}

async function removeSample(sample) {
  if (typeof window !== 'undefined' && !window.confirm(`Remove sample "${sample.sample_id}" and its managed mzML copy?`)) return
  clearMessages()
  try {
    await api.deleteSample(project.value.id, sample.sample_id)
    notice.value = `Removed ${sample.sample_id}.`
    await loadProjectData(project.value.id)
  } catch (err) {
    showError(err, 'Could not remove sample')
  }
}

function numeric(value, fallback = 0) {
  const number = Number(value)
  return Number.isFinite(number) ? number : fallback
}

function runPayload() {
  return {
    polarity: runForm.polarity,
    workers: numeric(runForm.workers, 4),
    threads: numeric(runForm.threads, 2),
    feature_finder: {
      noise_threshold_int: numeric(runForm.noise_threshold_int, 500),
      mass_error_ppm: numeric(runForm.mass_error_ppm, 10),
      chrom_fwhm: numeric(runForm.chrom_fwhm, 5),
      chrom_peak_snr: numeric(runForm.chrom_peak_snr, 3),
    },
    association: {
      mz_tol_ppm: numeric(runForm.assoc_mz_tol_ppm, 10),
      rt_tol_seconds: numeric(runForm.assoc_rt_tol_seconds, 30),
    },
    isotope: { min_enrichment: numeric(runForm.isotope_min_enrichment, 1.5) },
    mirror: { min_cosine: numeric(runForm.mirror_min_cosine, 0.5) },
    network: {
      mz_tol_ppm: numeric(runForm.network_mz_tol_ppm, 5),
      rt_tol_seconds: numeric(runForm.network_rt_tol_seconds, 3),
      min_correlation: numeric(runForm.network_min_correlation, 0.75),
    },
  }
}

async function startRun() {
  clearMessages()
  if (!project.value) return
  busy.runCreate = true
  try {
    const created = await api.createRun(project.value.id, runPayload())
    notice.value = `Run ${created.id} created — the backend is executing the step pipeline.`
    await loadProjectData(project.value.id)
    await selectRun(created.id)
  } catch (err) {
    showError(err, 'Could not start run')
  } finally {
    busy.runCreate = false
  }
}

async function refreshRunSilently() {
  if (!run.value?.id) return
  await loadRun(run.value.id, true)
  if (selectedProjectId.value) {
    try {
      const data = await api.listRuns(selectedProjectId.value)
      runs.value = data.runs || []
    } catch {
      // keep the last run list on transient refresh errors
    }
  }
}

async function loadRun(runId, silent = false) {
  if (!runId) return
  if (!silent) busy.project = true
  try {
    const [r, j] = await Promise.all([api.getRun(runId), api.runJobs(runId)])
    run.value = r
    runJobs.value = j.jobs || []
    if (!silent && activeJobId.value && !runJobs.value.some((job) => job.id === activeJobId.value)) {
      activeJobId.value = ''
      activeLog.value = ''
      activeTables.value = []
    }
  } catch (err) {
    if (!silent) showError(err, 'Could not load run')
  } finally {
    if (!silent) busy.project = false
  }
}

function clearPoll() {
  if (pollTimer) {
    clearTimeout(pollTimer)
    pollTimer = null
  }
}

function schedulePoll() {
  clearPoll()
  if (!run.value || !['queued', 'running'].includes(run.value.status)) return
  const polledRunId = run.value.id
  pollTimer = setTimeout(async () => {
    if (selectedRunId.value !== polledRunId) return
    await loadRun(polledRunId, true)
    if (selectedProjectId.value) {
      try {
        const data = await api.listRuns(selectedProjectId.value)
        runs.value = data.runs || []
      } catch {
        // keep the last run list on transient refresh errors
      }
    }
    if (run.value && ['queued', 'running'].includes(run.value.status)) schedulePoll()
  }, 1500)
}

async function selectRun(runId) {
  clearMessages()
  clearPoll()
  selectedRunId.value = runId
  activeJobId.value = ''
  activeLog.value = ''
  activeTables.value = []
  await loadRun(runId)
  schedulePoll()
}

async function cancelRun() {
  if (!run.value) return
  clearMessages()
  busy.runAction = true
  try {
    await api.cancelRun(run.value.id)
    notice.value = 'Cancellation requested.'
    await loadRun(run.value.id, true)
    schedulePoll()
  } catch (err) {
    showError(err, 'Could not cancel run')
  } finally {
    busy.runAction = false
  }
}

async function retryRun() {
  if (!run.value) return
  clearMessages()
  busy.runAction = true
  try {
    const created = await api.retryRun(run.value.id)
    notice.value = `Retry run ${created.id} created (retry_of ${run.value.id}).`
    await loadProjectData(project.value.id)
    await selectRun(created.id)
  } catch (err) {
    showError(err, 'Could not retry run')
  } finally {
    busy.runAction = false
  }
}

async function inspectJob(jobId) {
  if (activeJobId.value === jobId) {
    activeJobId.value = ''
    activeLog.value = ''
    activeTables.value = []
    return
  }
  activeJobId.value = jobId
  activeJobLoading.value = true
  activeLog.value = 'Loading log…'
  activeTables.value = []
  try {
    const text = await api.log(jobId)
    activeLog.value = typeof text === 'string' ? text : JSON.stringify(text, null, 2)
  } catch (err) {
    activeLog.value = `Log not available: ${err.message}`
  }
  try {
    const data = await api.tables(jobId)
    activeTables.value = data.tables || []
  } catch {
    activeTables.value = []
  } finally {
    activeJobLoading.value = false
  }
}

function jobForStep(step) {
  return runJobs.value.find((job) => job.id === step.job_id) || null
}

function stepJobId(step) {
  return step.job_id || jobForStep(step)?.id || ''
}

function onRunKeydown(event) {
  if (event.key === 'Escape' && activeJobId.value) {
    activeJobId.value = ''
    activeLog.value = ''
    activeTables.value = []
  }
}

onMounted(async () => {
  window.addEventListener('keydown', onRunKeydown)
  await checkHealth()
  if (healthOk.value) await loadProjects()
})

onBeforeUnmount(() => {
  clearPoll()
  window.removeEventListener('keydown', onRunKeydown)
})
</script>

<template>
  <div class="live">
    <header class="live-nav">
      <div class="live-frame live-nav-inner">
        <a class="live-brand" href="#/" aria-label="IsoMetAtlas overview">
          <img src="/isometatlas-icon.png" alt="" width="34" height="34" />
          <span>
            <strong>IsoMetAtlas</strong>
            <small>Live backend · projects &amp; runs</small>
          </span>
        </a>
        <nav class="live-links" aria-label="Primary navigation">
          <a href="#/">Overview</a>
          <a href="#/step/project">Evidence workbench</a>
          <a href="#/backend" aria-current="page">Live projects</a>
        </nav>
        <div class="live-nav-status">
          <span class="health-chip" :class="healthOk ? 'is-ok' : 'is-off'" role="status" :title="healthText">
            <i aria-hidden="true"></i>
            {{ healthOk ? 'API online' : 'API offline' }}
          </span>
          <button class="icon-btn" type="button" aria-label="Refresh backend status and data" :disabled="healthChecking" @click="refreshAll">
            <PhArrowClockwise :size="14" weight="bold" :class="{ spin: healthChecking }" aria-hidden="true" />
          </button>
        </div>
      </div>
    </header>

    <main class="live-frame live-main">
      <section class="live-heading">
        <div>
          <p class="live-eyebrow">M3 orchestration · live backend</p>
          <h1>Projects &amp; runs</h1>
          <p class="live-sub">
            Create a project, upload or register mzML samples, pick a reference sample, and start the full
            OpenMS → Rust evidence pipeline. Runs are stored by the Go API in SQLite with per-step jobs,
            logs and artifacts.
          </p>
        </div>
        <div class="live-heading-aside">
          <span class="mono">{{ healthText }}</span>
          <a class="btn btn-soft" href="#/"><PhArrowLeft :size="14" weight="bold" aria-hidden="true" /> Back to overview</a>
        </div>
      </section>

      <div v-if="!healthOk" class="offline-panel" role="alert">
        <PhWarningCircle :size="20" weight="fill" aria-hidden="true" />
        <div>
          <strong>Backend API is not reachable.</strong>
          <p>
            Start <code>isometatlas-api</code> on <code>127.0.0.1:8080</code> and reload this page. In dev/preview the
            <code>/api</code> proxy forwards to that address; when the API serves the built web UI directly, use its
            own base URL.
          </p>
        </div>
      </div>

      <p v-if="error" class="live-banner is-error" role="alert"><PhWarningCircle :size="15" weight="fill" aria-hidden="true" /> {{ error }}</p>
      <p v-if="notice" class="live-banner is-ok" role="status"><PhCheckCircle :size="15" weight="fill" aria-hidden="true" /> {{ notice }}</p>

      <div class="live-layout">
        <aside class="panel projects-panel" aria-label="Projects">
          <header class="panel-head">
            <div>
              <h2>Projects</h2>
              <p>{{ projects.length }} saved in the backend</p>
            </div>
            <PhFolderOpen :size="17" weight="bold" aria-hidden="true" />
          </header>

          <div class="project-list" :aria-busy="busy.projects">
            <p v-if="!projects.length && !busy.projects" class="empty-copy">No backend projects yet. Create the first one below.</p>
            <button
              v-for="entry in projects"
              :key="entry.id"
              type="button"
              class="project-item"
              :class="{ 'is-active': entry.id === selectedProjectId }"
              @click="selectProject(entry.id)"
            >
              <span class="project-item-title">{{ entry.name }}</span>
              <span class="project-item-meta mono">{{ entry.id }}</span>
            </button>
          </div>

          <form class="project-create" @submit.prevent="createProject">
            <label class="field">
              <span class="field-label">New project name</span>
              <input v-model="projectForm.name" class="input" type="text" placeholder="e.g. Soybean ¹³C live pilot" autocomplete="off" />
            </label>
            <label class="field">
              <span class="field-label">Description <em>optional</em></span>
              <input v-model="projectForm.description" class="input" type="text" placeholder="Short study note" autocomplete="off" />
            </label>
            <button class="btn btn-primary" type="submit" :disabled="creatingProject || !projectForm.name.trim()">
              <PhSpinnerGap v-if="creatingProject" :size="14" class="spin" aria-hidden="true" />
              <PhPlus v-else :size="14" weight="bold" aria-hidden="true" />
              Create project
            </button>
          </form>
        </aside>

        <div class="live-content">
          <div v-if="!selectedProjectId" class="panel welcome-panel">
            <PhFlask :size="30" weight="duotone" aria-hidden="true" />
            <h2>Select or create a backend project</h2>
            <p>
              The existing Evidence workbench remains a read-only view of the stored legacy 4-run export.
              This live area drives the new Go API: upload mzML files, configure parameters, run the full
              pipeline and inspect each step's job, log and artifacts.
            </p>
          </div>

          <template v-else>
            <section class="panel project-head-card" aria-label="Selected project">
              <div class="project-head-main">
                <div>
                  <p class="panel-kicker mono">{{ project?.id }}</p>
                  <h2>{{ project?.name || 'Project' }}</h2>
                  <p v-if="project?.description" class="project-desc">{{ project.description }}</p>
                </div>
                <button class="btn btn-soft" type="button" :disabled="busy.project" @click="loadProjectData(selectedProjectId)">
                  <PhArrowClockwise :size="14" weight="bold" :class="{ spin: busy.project }" aria-hidden="true" />
                  Refresh
                </button>
              </div>
              <label class="field reference-field">
                <span class="field-label">Reference sample <em>non-blank; recorded in the run manifest</em></span>
                <select class="input" :value="project?.reference_sample || ''" @change="onReferenceChange">
                  <option value="">Auto — first QC, else first non-blank</option>
                  <option v-for="sample in samples.filter((s) => s.role !== 'blank')" :key="sample.sample_id" :value="sample.sample_id">
                    {{ sample.sample_id }} · {{ sample.role }} · {{ sample.polarity }}
                  </option>
                </select>
              </label>
            </section>

            <section class="panel" aria-labelledby="samples-title">
              <header class="panel-head">
                <div>
                  <h2 id="samples-title">Samples</h2>
                  <p>{{ sampleSummary }}</p>
                </div>
                <PhFileCsv :size="17" weight="bold" aria-hidden="true" />
              </header>

              <div class="sample-forms">
                <form class="form-card" @submit.prevent="submitUpload">
                  <h3><PhUploadSimple :size="15" weight="bold" aria-hidden="true" /> Upload mzML</h3>
                  <label class="field field-file">
                    <span class="field-label">mzML file <em>.mzML required</em></span>
                    <input ref="uploadInput" class="input file-input" type="file" accept=".mzML,.mzml" @change="onUploadFileChange" />
                  </label>
                  <div class="form-grid-4">
                    <label class="field">
                      <span class="field-label">Sample ID</span>
                      <input v-model="uploadForm.sample_id" class="input" type="text" placeholder="QC_01" />
                    </label>
                    <label class="field">
                      <span class="field-label">Role</span>
                      <select v-model="uploadForm.role" class="input">
                        <option v-for="role in ROLE_OPTIONS" :key="role" :value="role">{{ role }}</option>
                      </select>
                    </label>
                    <label class="field">
                      <span class="field-label">Polarity</span>
                      <select v-model="uploadForm.polarity" class="input">
                        <option value="neg">neg</option>
                        <option value="pos">pos</option>
                      </select>
                    </label>
                    <label class="field">
                      <span class="field-label">Normalized ID</span>
                      <input v-model="uploadForm.normalized_id" class="input" type="text" placeholder="QC_01" />
                    </label>
                  </div>
                  <div class="form-inline-foot">
                    <label class="field field-inline">
                      <span class="field-label">Group <em>optional</em></span>
                      <input v-model="uploadForm.group" class="input" type="text" placeholder="role default" />
                    </label>
                    <button class="btn btn-primary" type="submit" :disabled="busy.samples || !uploadFile">
                      <PhUploadSimple :size="14" weight="bold" aria-hidden="true" />
                      Upload sample
                    </button>
                  </div>
                </form>

                <form class="form-card" @submit.prevent="submitRegister">
                  <h3><PhFolderOpen :size="15" weight="bold" aria-hidden="true" /> Register local path</h3>
                  <label class="field field-file">
                    <span class="field-label">Absolute or workspace-relative mzML path <em>copied into project storage</em></span>
                    <input v-model="registerForm.mzml_path" class="input is-mono" type="text" placeholder="/path/to/QC_01.mzML" spellcheck="false" />
                  </label>
                  <div class="form-grid-4">
                    <label class="field">
                      <span class="field-label">Sample ID</span>
                      <input v-model="registerForm.sample_id" class="input" type="text" placeholder="derived from filename" />
                    </label>
                    <label class="field">
                      <span class="field-label">Role</span>
                      <select v-model="registerForm.role" class="input">
                        <option v-for="role in ROLE_OPTIONS" :key="role" :value="role">{{ role }}</option>
                      </select>
                    </label>
                    <label class="field">
                      <span class="field-label">Polarity</span>
                      <select v-model="registerForm.polarity" class="input">
                        <option value="neg">neg</option>
                        <option value="pos">pos</option>
                      </select>
                    </label>
                    <label class="field">
                      <span class="field-label">Normalized ID</span>
                      <input v-model="registerForm.normalized_id" class="input" type="text" placeholder="derived from filename" />
                    </label>
                  </div>
                  <div class="form-inline-foot">
                    <label class="field field-inline">
                      <span class="field-label">Group <em>optional</em></span>
                      <input v-model="registerForm.group" class="input" type="text" placeholder="role default" />
                    </label>
                    <button class="btn btn-soft" type="submit" :disabled="busy.samples || !registerForm.mzml_path.trim()">
                      <PhFolderOpen :size="14" weight="bold" aria-hidden="true" />
                      Register sample
                    </button>
                  </div>
                </form>
              </div>

              <div class="table-wrap" :aria-busy="busy.samples">
                <table v-if="samples.length" class="data-table">
                  <thead>
                    <tr>
                      <th>Sample</th>
                      <th>Role</th>
                      <th>Group</th>
                      <th>Polarity</th>
                      <th>Normalized</th>
                      <th>Size</th>
                      <th>SHA-256</th>
                      <th><span class="sr-only">Actions</span></th>
                    </tr>
                  </thead>
                  <tbody>
                    <tr v-for="sample in samples" :key="sample.sample_id">
                      <td>
                        <strong>{{ sample.sample_id }}</strong>
                        <span class="cell-sub mono">{{ sample.mzml_rel }}</span>
                      </td>
                      <td><span class="badge" :class="sample.role === 'blank' ? 'tone-muted' : 'tone-teal'">{{ sample.role }}</span></td>
                      <td>{{ sample.group }}</td>
                      <td><span class="mono">{{ sample.polarity }}</span></td>
                      <td><span class="mono">{{ sample.normalized_id }}</span></td>
                      <td><span class="mono">{{ fmtBytes(sample.bytes) }}</span></td>
                      <td><span class="mono" :title="sample.sha256">{{ shortSha(sample.sha256) }}</span></td>
                      <td class="cell-actions">
                        <button class="icon-btn danger-icon" type="button" :aria-label="`Remove sample ${sample.sample_id}`" title="Remove sample" @click="removeSample(sample)">
                          <PhTrash :size="14" weight="bold" aria-hidden="true" />
                        </button>
                      </td>
                    </tr>
                  </tbody>
                </table>
                <p v-else class="empty-copy">No samples yet. Upload mzML files or register local paths above. A full run needs at least two non-blank samples per active polarity.</p>
              </div>
            </section>

            <section class="panel" aria-labelledby="run-config-title">
              <header class="panel-head">
                <div>
                  <h2 id="run-config-title">Run configuration</h2>
                  <p>One click creates an immutable run and chains FeatureFinder → consensus → association → isotope → mirror → network.</p>
                </div>
                <PhListChecks :size="17" weight="bold" aria-hidden="true" />
              </header>
              <form class="run-config-form" @submit.prevent="startRun">
                <fieldset class="config-group">
                  <legend>Core</legend>
                  <div class="config-grid">
                    <label class="field">
                      <span class="field-label">Polarity</span>
                      <select v-model="runForm.polarity" class="input">
                        <option value="both">both</option>
                        <option value="neg">neg</option>
                        <option value="pos">pos</option>
                      </select>
                    </label>
                    <label class="field">
                      <span class="field-label">Workers</span>
                      <input v-model.number="runForm.workers" class="input" type="number" min="1" max="64" />
                    </label>
                    <label class="field">
                      <span class="field-label">Threads</span>
                      <input v-model.number="runForm.threads" class="input" type="number" min="1" max="128" />
                    </label>
                  </div>
                </fieldset>
                <fieldset class="config-group">
                  <legend>OpenMS FeatureFinderMetabo</legend>
                  <div class="config-grid is-wide">
                    <label class="field">
                      <span class="field-label">Noise threshold</span>
                      <input v-model.number="runForm.noise_threshold_int" class="input" type="number" step="100" />
                    </label>
                    <label class="field">
                      <span class="field-label">Mass error ppm</span>
                      <input v-model.number="runForm.mass_error_ppm" class="input" type="number" step="1" />
                    </label>
                    <label class="field">
                      <span class="field-label">Chrom FWHM s</span>
                      <input v-model.number="runForm.chrom_fwhm" class="input" type="number" step="1" />
                    </label>
                    <label class="field">
                      <span class="field-label">Chrom peak SNR</span>
                      <input v-model.number="runForm.chrom_peak_snr" class="input" type="number" step="1" />
                    </label>
                  </div>
                </fieldset>
                <fieldset class="config-group">
                  <legend>Association · isotope · mirror · network</legend>
                  <div class="config-grid is-wide">
                    <label class="field">
                      <span class="field-label">Assoc m/z ppm</span>
                      <input v-model.number="runForm.assoc_mz_tol_ppm" class="input" type="number" step="1" />
                    </label>
                    <label class="field">
                      <span class="field-label">Assoc RT s</span>
                      <input v-model.number="runForm.assoc_rt_tol_seconds" class="input" type="number" step="1" />
                    </label>
                    <label class="field">
                      <span class="field-label">Min enrichment</span>
                      <input v-model.number="runForm.isotope_min_enrichment" class="input" type="number" step="0.1" />
                    </label>
                    <label class="field">
                      <span class="field-label">Mirror min cosine</span>
                      <input v-model.number="runForm.mirror_min_cosine" class="input" type="number" step="0.05" />
                    </label>
                    <label class="field">
                      <span class="field-label">Network m/z ppm</span>
                      <input v-model.number="runForm.network_mz_tol_ppm" class="input" type="number" step="1" />
                    </label>
                    <label class="field">
                      <span class="field-label">Network RT s</span>
                      <input v-model.number="runForm.network_rt_tol_seconds" class="input" type="number" step="1" />
                    </label>
                    <label class="field">
                      <span class="field-label">Min correlation</span>
                      <input v-model.number="runForm.network_min_correlation" class="input" type="number" step="0.05" />
                    </label>
                  </div>
                </fieldset>
                <div class="run-config-foot">
                  <p class="hint">
                    Reference: <strong>{{ project?.reference_sample || 'auto' }}</strong>.
                    Steps run as child jobs with individual logs/artifacts; failures can be retried as a new run.
                  </p>
                  <button class="btn btn-primary" type="submit" :disabled="busy.runCreate || !samples.length">
                    <PhSpinnerGap v-if="busy.runCreate" :size="14" class="spin" aria-hidden="true" />
                    <PhPlay v-else :size="14" weight="fill" aria-hidden="true" />
                    Start full run
                  </button>
                </div>
              </form>
            </section>

            <section class="panel" aria-labelledby="runs-title">
              <header class="panel-head">
                <div>
                  <h2 id="runs-title">Runs</h2>
                  <p>{{ runs.length }} run{{ runs.length === 1 ? '' : 's' }} in this project</p>
                </div>
                <PhClock :size="17" weight="bold" aria-hidden="true" />
              </header>

              <div v-if="!runs.length" class="empty-copy">No runs yet. Configure parameters above and start the first full run.</div>
              <div v-else class="runs-layout">
                <div class="run-list" :aria-busy="busy.project">
                  <button
                    v-for="entry in runs"
                    :key="entry.id"
                    type="button"
                    class="run-item"
                    :class="{ 'is-active': entry.id === selectedRunId }"
                    @click="selectRun(entry.id)"
                  >
                    <span class="run-item-top">
                      <span class="run-id mono">{{ entry.id }}</span>
                      <span class="status-dot" :class="'is-' + statusTone(entry.status)">{{ statusLabel(entry.status) }}</span>
                    </span>
                    <span class="run-item-meta">{{ entry.config?.polarity || 'both' }} · {{ entry.steps?.length || 0 }} steps · {{ fmtTime(entry.created_at) }}</span>
                    <span v-if="entry.retry_of" class="run-item-meta mono">retry of {{ entry.retry_of }}</span>
                  </button>
                </div>

                <div v-if="run" class="run-detail">
                  <div class="run-detail-head">
                    <div>
                      <p class="panel-kicker mono">{{ run.id }}<span v-if="run.retry_of"> · retry of {{ run.retry_of }}</span></p>
                      <h3>{{ run.project_id }}</h3>
                      <p class="run-detail-meta">
                        <span class="status-dot" :class="'is-' + statusTone(run.status)">{{ statusLabel(run.status) }}</span>
                        <span>created {{ fmtTime(run.created_at) }}</span>
                        <span v-if="run.finished_at">finished {{ fmtTime(run.finished_at) }}</span>
                      </p>
                    </div>
                    <div class="run-actions">
                      <button v-if="activeRun" class="btn btn-soft danger-btn" type="button" :disabled="busy.runAction" @click="cancelRun">
                        <PhStop :size="14" weight="fill" aria-hidden="true" />
                        Cancel
                      </button>
                      <button v-if="canRetryRun" class="btn btn-primary" type="button" :disabled="busy.runAction" @click="retryRun">
                        <PhArrowClockwise :size="14" weight="bold" aria-hidden="true" />
                        Retry as new run
                      </button>
                    </div>
                  </div>

                  <p v-if="run.error" class="run-error" role="alert"><PhWarningCircle :size="14" weight="fill" aria-hidden="true" /> {{ run.error }}</p>

                  <ol class="step-list">
                    <li v-for="step in run.steps || []" :key="step.key" class="step-row">
                      <span class="step-bullet" :class="'is-' + statusTone(step.status)">
                        <PhCheckCircle v-if="step.status === 'succeeded'" :size="15" weight="fill" aria-hidden="true" />
                        <PhSpinnerGap v-else-if="step.status === 'running'" :size="15" class="spin" aria-hidden="true" />
                        <PhWarningCircle v-else-if="step.status === 'failed' || step.status === 'cancelled'" :size="15" weight="fill" aria-hidden="true" />
                        <PhClock v-else :size="15" aria-hidden="true" />
                      </span>
                      <div class="step-copy">
                        <strong>{{ step.key }}</strong>
                        <span class="step-kind mono">{{ step.kind }}<template v-if="step.job_id"> · {{ step.job_id }}</template></span>
                        <span v-if="step.error" class="step-error">{{ step.error }}</span>
                      </div>
                      <div class="step-side">
                        <span class="status-dot" :class="'is-' + statusTone(step.status)">{{ statusLabel(step.status) }}</span>
                        <button
                          v-if="stepJobId(step)"
                          class="btn btn-soft step-log-btn"
                          type="button"
                          :aria-expanded="activeJobId === stepJobId(step)"
                          @click="inspectJob(stepJobId(step))"
                        >
                          {{ activeJobId === stepJobId(step) ? 'Hide' : 'Log' }}
                        </button>
                      </div>
                    </li>
                  </ol>

                  <LiveRunResults :run="run" />
                  <LiveAnnotationView :run="run" />
                  <LiveNetworkView :run="run" />
                  <LiveEvidenceBrowser :run="run" :jobs="runJobs" />
                  <LiveLibraryReview :run="run" @updated="refreshRunSilently" />

                  <div v-if="activeJobId" class="job-inspector">
                    <header class="job-inspector-head">
                      <div>
                        <strong>Step job {{ activeJobId }}</strong>
                        <span v-if="activeJob" class="mono">{{ activeJob.kind }} · {{ statusLabel(activeJob.status) }}</span>
                      </div>
                      <button class="icon-btn" type="button" aria-label="Close job details" @click="inspectJob(activeJobId)">
                        <PhX :size="14" weight="bold" aria-hidden="true" />
                      </button>
                    </header>
                    <div v-if="activeTables.length" class="artifact-tables">
                      <span class="field-label">Evidence tables</span>
                      <ul>
                        <li v-for="table in activeTables" :key="table.path">
                          <span class="mono">{{ table.path }}</span>
                          <span class="muted">{{ fmtBytes(table.bytes) }}</span>
                        </li>
                      </ul>
                    </div>
                    <div v-if="activeJob && activeJob.artifacts?.length" class="artifact-list">
                      <span class="field-label">Artifacts</span>
                      <ul>
                        <li v-for="artifact in activeJob.artifacts" :key="artifact" class="mono">{{ artifact }}</li>
                      </ul>
                    </div>
                    <div class="log-block">
                      <span class="field-label">Command log</span>
                      <pre class="log-output">{{ activeJobLoading ? 'Loading log…' : (activeLog || 'No log content.') }}</pre>
                    </div>
                  </div>
                </div>
              </div>
            </section>
          </template>
        </div>
      </div>

      <LiveLibraryRelease v-if="healthOk" @updated="refreshAll" />
    </main>

    <footer class="live-footer">
      <div class="live-frame live-footer-inner">
        <span><strong>IsoMetAtlas</strong> · live backend projects &amp; runs (local desktop API)</span>
        <span>Global LLM scope: deterministic OpenMS/Rust execution · results are stored evidence, not identity claims</span>
      </div>
    </footer>
  </div>
</template>

<style scoped>
.live {
  min-height: 100vh;
  display: flex;
  flex-direction: column;
  color: var(--ink);
  background: var(--paper);
}

.live-frame {
  width: min(1460px, calc(100% - 56px));
  margin-inline: auto;
}

.live-nav {
  position: sticky;
  top: 0;
  z-index: 40;
  border-bottom: 1px solid var(--line);
  background: rgba(255, 255, 255, 0.94);
  backdrop-filter: blur(12px) saturate(140%);
  -webkit-backdrop-filter: blur(12px) saturate(140%);
}

.live-nav-inner {
  display: flex;
  align-items: center;
  gap: 20px;
  min-height: 60px;
}

.live-brand {
  display: inline-flex;
  align-items: center;
  gap: 9px;
  flex: none;
  color: inherit;
  text-decoration: none;
}

.live-brand img {
  border: 1px solid var(--line);
  border-radius: 8px;
}

.live-brand strong {
  display: block;
  font-size: 14px;
  font-weight: 700;
  letter-spacing: -0.02em;
  line-height: 1.1;
  color: var(--ink-strong);
}

.live-brand small {
  display: block;
  color: var(--faint);
  font-family: var(--font-mono);
  font-size: 8.5px;
  letter-spacing: 0.05em;
  line-height: 1.35;
  text-transform: uppercase;
}

.live-links {
  display: flex;
  align-items: center;
  gap: 2px;
  margin-left: auto;
}

.live-links a {
  padding: 7px 10px;
  border-radius: 6px;
  color: var(--ink-soft);
  font-size: 12px;
  font-weight: 500;
  text-decoration: none;
  transition: background-color 150ms ease, color 150ms ease;
}

.live-links a:hover {
  background: var(--surface-sunken);
  color: var(--ink-strong);
}

.live-links a[aria-current='page'] {
  background: var(--teal-soft);
  color: var(--color-primary);
  font-weight: 600;
}

.live-nav-status {
  display: flex;
  align-items: center;
  gap: 8px;
  flex: none;
}

.health-chip {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 4px 9px;
  border: 1px solid var(--line);
  border-radius: 999px;
  font-family: var(--font-mono);
  font-size: 10px;
  white-space: nowrap;
}

.health-chip i {
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: currentColor;
}

.health-chip.is-ok {
  border-color: #a7f3d0;
  background: var(--success-soft);
  color: var(--success);
}

.health-chip.is-off {
  border-color: #fecaca;
  background: var(--danger-soft);
  color: var(--danger);
}

.live-main {
  flex: 1;
  padding: 24px 0 48px;
}

.live-heading {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 20px;
  margin-bottom: 18px;
}

.live-eyebrow {
  color: var(--teal-deep);
  font-family: var(--font-mono);
  font-size: 10px;
  font-weight: 600;
  letter-spacing: 0.07em;
  text-transform: uppercase;
}

.live-heading h1 {
  margin-top: 4px;
  color: var(--ink-strong);
  font-size: clamp(26px, 2.6vw, 34px);
  font-weight: 700;
  letter-spacing: -0.03em;
  line-height: 1.1;
}

.live-sub {
  max-width: 78ch;
  margin-top: 8px;
  color: var(--muted);
  font-size: 12.5px;
  line-height: 1.65;
}

.live-heading-aside {
  display: flex;
  flex-direction: column;
  align-items: flex-end;
  gap: 8px;
  flex: none;
  color: var(--faint);
  font-size: 10.5px;
}

.offline-panel {
  display: flex;
  align-items: flex-start;
  gap: 10px;
  margin-bottom: 14px;
  padding: 14px 16px;
  border: 1px solid #fecaca;
  border-radius: 10px;
  background: var(--danger-soft);
  color: #7f1d1d;
  font-size: 12px;
  line-height: 1.6;
}

.offline-panel > svg {
  flex: none;
  margin-top: 1px;
  color: var(--danger);
}

.offline-panel strong {
  display: block;
  font-weight: 650;
}

.offline-panel p {
  margin-top: 3px;
}

.offline-panel code {
  padding: 1px 4px;
  border: 1px solid #fecaca;
  border-radius: 4px;
  background: #ffffff;
  font-family: var(--font-mono);
  font-size: 11px;
}

.live-banner {
  display: flex;
  align-items: flex-start;
  gap: 7px;
  margin-bottom: 12px;
  padding: 10px 12px;
  border-radius: 8px;
  font-size: 12px;
  line-height: 1.55;
}

.live-banner > svg {
  flex: none;
  margin-top: 1px;
}

.live-banner.is-error {
  border: 1px solid #fecaca;
  background: var(--danger-soft);
  color: #991b1b;
}

.live-banner.is-ok {
  border: 1px solid #a7f3d0;
  background: var(--success-soft);
  color: #065f46;
}

.live-layout {
  display: grid;
  grid-template-columns: 264px minmax(0, 1fr);
  gap: 14px;
  align-items: start;
}

.live-content {
  display: flex;
  flex-direction: column;
  gap: 14px;
  min-width: 0;
}

.panel {
  min-width: 0;
  padding: 16px;
  border: 1px solid var(--line);
  border-radius: 12px;
  background: var(--surface);
  box-shadow: 0 1px 2px rgba(15, 27, 51, 0.04);
}

.panel-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 10px;
  margin-bottom: 12px;
}

.panel-head h2 {
  color: var(--ink-strong);
  font-size: 14.5px;
  font-weight: 650;
  letter-spacing: -0.015em;
  line-height: 1.25;
}

.panel-head p {
  margin-top: 2px;
  color: var(--faint);
  font-size: 10.5px;
  line-height: 1.45;
}

.panel-head > svg {
  flex: none;
  margin-top: 2px;
  color: var(--color-secondary);
}

.panel-kicker {
  color: var(--faint);
  font-size: 10px;
  letter-spacing: 0.01em;
}

.projects-panel {
  position: sticky;
  top: 76px;
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.projects-panel .panel-head {
  margin-bottom: 0;
}

.project-list {
  display: flex;
  flex-direction: column;
  gap: 4px;
  max-height: 300px;
  overflow: auto;
}

.project-item {
  display: flex;
  flex-direction: column;
  gap: 2px;
  padding: 9px 10px;
  border: 1px solid transparent;
  border-radius: 8px;
  background: transparent;
  text-align: left;
  transition: background-color 140ms ease, border-color 140ms ease;
}

.project-item:hover {
  background: var(--surface-muted);
}

.project-item.is-active {
  border-color: #bfdbfe;
  background: var(--teal-wash);
}

.project-item-title {
  color: var(--ink);
  font-size: 12.5px;
  font-weight: 600;
  line-height: 1.3;
}

.project-item-meta {
  color: var(--faint);
  font-size: 9.5px;
}

.project-create {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding-top: 12px;
  border-top: 1px solid var(--line);
}

.field {
  display: flex;
  flex-direction: column;
  gap: 4px;
  min-width: 0;
}

.field-label {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 6px;
  color: var(--ink-soft);
  font-size: 10.5px;
  font-weight: 600;
  line-height: 1.35;
}

.field-label em {
  color: var(--faint);
  font-size: 9.5px;
  font-style: normal;
  font-weight: 400;
}

.input {
  width: 100%;
  min-height: 34px;
  padding: 6px 9px;
  border: 1px solid var(--line-strong);
  border-radius: 7px;
  background: #ffffff;
  color: var(--ink);
  font-size: 12px;
  line-height: 1.4;
}

.input.is-mono {
  font-family: var(--font-mono);
  font-size: 11px;
}

.input:focus {
  outline: none;
  border-color: var(--color-secondary);
  box-shadow: 0 0 0 3px rgba(59, 130, 246, 0.16);
}

.file-input {
  padding: 5px 7px;
  font-size: 11px;
}

.btn {
  border-radius: 8px;
  min-height: 34px;
  font-size: 12px;
}

.btn-soft {
  border-color: var(--line-strong);
  background: var(--surface);
  color: var(--ink);
}

.btn-soft:hover:not(:disabled) {
  border-color: #93c5fd;
  color: var(--color-primary);
}

.welcome-panel {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 8px;
  padding: 44px 24px;
  text-align: center;
}

.welcome-panel > svg {
  color: var(--color-secondary);
}

.welcome-panel h2 {
  font-size: 17px;
  font-weight: 650;
  color: var(--ink-strong);
}

.welcome-panel p {
  max-width: 62ch;
  color: var(--muted);
  font-size: 12.5px;
  line-height: 1.65;
}

.project-head-card {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.project-head-main {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
}

.project-head-main h2 {
  margin-top: 2px;
  color: var(--ink-strong);
  font-size: 20px;
  font-weight: 700;
  letter-spacing: -0.025em;
  line-height: 1.2;
}

.project-desc {
  margin-top: 4px;
  color: var(--muted);
  font-size: 12px;
  line-height: 1.5;
}

.reference-field {
  max-width: 520px;
}

.sample-forms {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 12px;
  margin-bottom: 14px;
}

.form-card {
  display: flex;
  flex-direction: column;
  gap: 9px;
  padding: 12px;
  border: 1px solid var(--line);
  border-radius: 10px;
  background: var(--surface-muted);
}

.form-card h3 {
  display: flex;
  align-items: center;
  gap: 6px;
  color: var(--ink);
  font-size: 12px;
  font-weight: 650;
}

.form-card h3 svg {
  color: var(--color-secondary);
}

.form-grid-4 {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 8px;
}

.form-inline-foot {
  display: flex;
  align-items: flex-end;
  gap: 8px;
}

.field-inline {
  flex: 1;
}

.form-inline-foot .btn {
  flex: none;
}

.table-wrap {
  position: relative;
  max-width: 100%;
  overflow-x: auto;
  border: 1px solid var(--line);
  border-radius: 10px;
}

.data-table {
  width: 100%;
  border-collapse: collapse;
  font-size: 11.5px;
}

.data-table th {
  padding: 8px 10px;
  border-bottom: 1px solid var(--line);
  background: var(--surface-muted);
  color: var(--muted);
  font-family: var(--font-mono);
  font-size: 9.5px;
  font-weight: 600;
  letter-spacing: 0.04em;
  text-align: left;
  text-transform: uppercase;
  white-space: nowrap;
}

.data-table td {
  padding: 8px 10px;
  border-bottom: 1px solid var(--line);
  vertical-align: top;
  color: var(--ink-soft);
}

.data-table tbody tr:last-child td {
  border-bottom: 0;
}

.data-table tbody tr:hover td {
  background: #fafcff;
}

.data-table strong {
  color: var(--ink);
  font-weight: 600;
}

.cell-sub {
  display: block;
  margin-top: 2px;
  color: var(--faint);
  font-size: 9.5px;
}

.cell-actions {
  width: 42px;
  text-align: right;
}

.danger-icon:hover:not(:disabled) {
  border-color: #fecaca;
  background: var(--danger-soft);
  color: var(--danger);
}

.danger-btn:hover:not(:disabled) {
  border-color: #fecaca;
  color: var(--danger);
}

.empty-copy {
  padding: 14px 4px;
  color: var(--faint);
  font-size: 11.5px;
  line-height: 1.6;
}

.run-config-form {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.config-group {
  margin: 0;
  padding: 10px 12px 12px;
  border: 1px solid var(--line);
  border-radius: 9px;
  background: var(--surface-muted);
}

.config-group legend {
  padding: 0 5px;
  color: var(--muted);
  font-family: var(--font-mono);
  font-size: 9.5px;
  font-weight: 600;
  letter-spacing: 0.05em;
  text-transform: uppercase;
}

.config-grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 9px;
}

.config-grid.is-wide {
  grid-template-columns: repeat(4, minmax(0, 1fr));
}

.run-config-foot {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 14px;
  padding-top: 4px;
}

.hint {
  color: var(--muted);
  font-size: 11px;
  line-height: 1.55;
}

.hint strong {
  color: var(--ink);
  font-weight: 600;
}

.runs-layout {
  display: grid;
  grid-template-columns: 250px minmax(0, 1fr);
  gap: 14px;
  align-items: start;
}

.run-list {
  display: flex;
  flex-direction: column;
  gap: 5px;
  max-height: 520px;
  overflow: auto;
}

.run-item {
  display: flex;
  flex-direction: column;
  gap: 3px;
  padding: 9px 10px;
  border: 1px solid var(--line);
  border-radius: 8px;
  background: var(--surface);
  text-align: left;
  transition: border-color 140ms ease, background-color 140ms ease;
}

.run-item:hover {
  border-color: #93c5fd;
}

.run-item.is-active {
  border-color: var(--color-secondary);
  background: var(--teal-wash);
}

.run-item-top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 6px;
}

.run-id {
  overflow: hidden;
  color: var(--ink);
  font-size: 10px;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.run-item-meta {
  color: var(--faint);
  font-size: 10px;
  line-height: 1.4;
}

.status-dot {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  flex: none;
  padding: 2px 7px;
  border-radius: 999px;
  font-family: var(--font-mono);
  font-size: 9.5px;
  font-weight: 600;
  letter-spacing: 0.02em;
  text-transform: uppercase;
  white-space: nowrap;
}

.status-dot::before {
  content: '';
  width: 5px;
  height: 5px;
  border-radius: 50%;
  background: currentColor;
}

.status-dot.is-ok {
  background: var(--success-soft);
  color: var(--success);
}

.status-dot.is-bad {
  background: var(--danger-soft);
  color: var(--danger);
}

.status-dot.is-busy {
  background: var(--teal-soft);
  color: var(--teal-deep);
}

.status-dot.is-warn {
  background: var(--warning-soft);
  color: var(--warning);
}

.status-dot.is-muted {
  background: var(--surface-sunken);
  color: var(--muted);
}

.run-detail {
  min-width: 0;
  padding: 14px;
  border: 1px solid var(--line);
  border-radius: 10px;
  background: var(--surface-muted);
}

.run-detail-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
}

.run-detail-head h3 {
  margin-top: 2px;
  color: var(--ink-strong);
  font-size: 14px;
  font-weight: 650;
  line-height: 1.25;
}

.run-detail-meta {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px 10px;
  margin-top: 5px;
  color: var(--faint);
  font-size: 10px;
}

.run-actions {
  display: flex;
  align-items: center;
  gap: 6px;
  flex: none;
}

.run-error {
  display: flex;
  align-items: flex-start;
  gap: 6px;
  margin-top: 10px;
  padding: 8px 10px;
  border: 1px solid #fecaca;
  border-radius: 7px;
  background: var(--danger-soft);
  color: #991b1b;
  font-size: 11px;
  line-height: 1.5;
}

.run-error > svg {
  flex: none;
  margin-top: 1px;
}

.step-list {
  display: flex;
  flex-direction: column;
  gap: 6px;
  margin-top: 12px;
}

.step-row {
  display: flex;
  align-items: flex-start;
  gap: 9px;
  padding: 9px 10px;
  border: 1px solid var(--line);
  border-radius: 8px;
  background: var(--surface);
}

.step-bullet {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex: none;
  width: 24px;
  height: 24px;
  border-radius: 6px;
  background: var(--surface-sunken);
  color: var(--muted);
}

.step-bullet.is-ok {
  background: var(--success-soft);
  color: var(--success);
}

.step-bullet.is-busy {
  background: var(--teal-soft);
  color: var(--teal-deep);
}

.step-bullet.is-bad {
  background: var(--danger-soft);
  color: var(--danger);
}

.step-bullet.is-warn {
  background: var(--warning-soft);
  color: var(--warning);
}

.step-copy {
  display: flex;
  flex-direction: column;
  gap: 1px;
  min-width: 0;
  flex: 1;
}

.step-copy strong {
  color: var(--ink-strong);
  font-size: 12px;
  font-weight: 600;
}

.step-kind {
  color: var(--faint);
  font-size: 9.5px;
  overflow-wrap: anywhere;
}

.step-error {
  margin-top: 2px;
  color: var(--danger);
  font-size: 10.5px;
  line-height: 1.45;
}

.step-side {
  display: flex;
  align-items: center;
  gap: 6px;
  flex: none;
}

.step-log-btn {
  min-height: 26px;
  padding: 0 8px;
  font-size: 10.5px;
}

.job-inspector {
  margin-top: 12px;
  border: 1px solid var(--line);
  border-radius: 9px;
  background: var(--surface);
  overflow: hidden;
}

.job-inspector-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding: 9px 10px;
  border-bottom: 1px solid var(--line);
  background: var(--surface-muted);
}

.job-inspector-head strong {
  display: block;
  color: var(--ink-strong);
  font-size: 11.5px;
  font-weight: 600;
}

.job-inspector-head span {
  display: block;
  margin-top: 1px;
  color: var(--faint);
  font-size: 9.5px;
}

.artifact-tables,
.artifact-list,
.log-block {
  padding: 9px 10px;
  border-bottom: 1px solid var(--line);
}

.artifact-tables:last-child,
.artifact-list:last-child,
.log-block:last-child {
  border-bottom: 0;
}

.artifact-tables ul,
.artifact-list ul {
  display: flex;
  flex-direction: column;
  gap: 3px;
  margin-top: 5px;
  font-size: 10.5px;
  line-height: 1.45;
}

.artifact-tables li {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  color: var(--ink-soft);
}

.artifact-list li {
  color: var(--muted);
  overflow-wrap: anywhere;
}

.log-output {
  max-height: 260px;
  margin-top: 5px;
  overflow: auto;
  padding: 9px 10px;
  border: 1px solid #1e3a5f;
  border-radius: 7px;
  background: #0b1730;
  color: #dbeafe;
  font-family: var(--font-mono);
  font-size: 10px;
  line-height: 1.55;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}

.live-footer {
  border-top: 1px solid var(--line);
  background: var(--surface);
}

.live-footer-inner {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 8px 20px;
  padding: 14px 0;
  color: var(--faint);
  font-size: 10.5px;
  line-height: 1.5;
}

.live-footer strong {
  color: var(--ink-soft);
  font-weight: 600;
}

.spin {
  animation: spin 0.9s linear infinite;
}

@keyframes spin {
  to {
    transform: rotate(360deg);
  }
}

@media (max-width: 1160px) {
  .live-layout {
    grid-template-columns: minmax(0, 1fr);
  }

  .projects-panel {
    position: static;
  }

  .project-list {
    flex-direction: row;
    flex-wrap: wrap;
    max-height: none;
  }

  .project-item {
    min-width: 190px;
    border-color: var(--line);
  }

  .project-create {
    flex-direction: row;
    flex-wrap: wrap;
    align-items: flex-end;
  }

  .project-create .field {
    flex: 1 1 180px;
  }
}

@media (max-width: 900px) {
  .sample-forms {
    grid-template-columns: minmax(0, 1fr);
  }

  .config-grid.is-wide {
    grid-template-columns: repeat(3, minmax(0, 1fr));
  }

  .runs-layout {
    grid-template-columns: minmax(0, 1fr);
  }

  .run-list {
    flex-direction: row;
    flex-wrap: wrap;
    max-height: none;
  }

  .run-item {
    min-width: 200px;
    flex: 1 1 200px;
  }
}

@media (max-width: 680px) {
  .live-frame {
    width: calc(100% - 24px);
  }

  .live-nav-inner {
    flex-wrap: wrap;
    gap: 8px;
    padding: 8px 0;
  }

  .live-links {
    order: 3;
    width: 100%;
    margin-left: 0;
    overflow-x: auto;
  }

  .live-nav-status {
    margin-left: auto;
  }

  .live-heading {
    flex-direction: column;
    gap: 10px;
  }

  .live-heading-aside {
    align-items: flex-start;
  }

  .form-grid-4,
  .config-grid,
  .config-grid.is-wide {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .form-inline-foot,
  .run-config-foot,
  .run-detail-head {
    flex-direction: column;
    align-items: stretch;
  }

  .run-actions {
    flex-wrap: wrap;
  }

  .panel {
    padding: 13px;
  }
}

@media (max-width: 440px) {
  .form-grid-4,
  .config-grid,
  .config-grid.is-wide {
    grid-template-columns: minmax(0, 1fr);
  }
}

@media (prefers-reduced-motion: reduce) {
  .spin {
    animation: none;
  }
}
</style>
