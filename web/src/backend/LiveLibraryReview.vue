<script setup>
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import {
  PhArrowClockwise,
  PhCheckCircle,
  PhClock,
  PhFileCsv,
  PhFlask,
  PhPlay,
  PhWarningCircle,
  PhX,
} from '@phosphor-icons/vue'
import { api } from '../api'

const props = defineProps({
  run: { type: Object, default: null },
})
const emit = defineEmits(['updated'])

const PAGE = 50

const STATUS_OPTIONS = [
  { value: '', label: 'All statuses' },
  { value: 'ms2_supported', label: 'ms2_supported' },
  { value: 'ms2_weak', label: 'ms2_weak' },
  { value: 'ms2_rejected', label: 'ms2_rejected' },
  { value: 'no_ms2', label: 'no_ms2' },
  { value: 'ms1_exact_mass', label: 'ms1_exact_mass' },
]

const DECISION_OPTIONS = [
  { value: '', label: 'All decisions' },
  { value: 'pending', label: 'Pending' },
  { value: 'accepted', label: 'Accepted' },
  { value: 'rejected', label: 'Rejected' },
  { value: 'deferred', label: 'Deferred' },
]

const libraries = ref([])
const librariesLoading = ref(false)
const librariesError = ref('')
const selectedLibraryId = ref('')
const manualSpectra = ref('')
const manualCompounds = ref('')
const rtReleases = ref([])
const selectedRtReleaseId = ref('')

const libraryJobs = ref([])
const jobsLoading = ref(false)
const jobsError = ref('')
const selectedPolarity = ref('neg')
const polarityTouched = ref(false)
const starting = ref(false)
const retrying = ref(false)
const actionNotice = ref('')

let pollTimer = null
let polledJobId = ''

const reviewer = ref('local')

const reviews = ref([])
const reviewsError = ref('')

const candidateType = ref('spectrum')
const statusFilter = ref('')
const decisionFilter = ref('')
const query = ref('')
const appliedQuery = ref('')
const offset = ref(0)
const candidates = ref(null)
const candidatesLoading = ref(false)
const candidatesError = ref('')
const noteDrafts = reactive({})
const savingKey = ref('')
const saveError = ref('')

const selectedKeys = ref(new Set())
const bulkNote = ref('')
const bulkBusy = ref('')
const bulkNotice = ref('')

const exporting = ref(false)
const exportResult = ref(null)
const exportError = ref('')

let candidateRequestSeq = 0

const polarityOptions = computed(() => {
  const config = String(props.run?.config?.polarity || '').toLowerCase()
  if (config === 'neg' || config === 'pos') return [config]
  return ['neg', 'pos']
})

const spectrumLibraries = computed(() => libraries.value.filter((entry) => entry.has_spectra))
const selectedLibrary = computed(
  () => libraries.value.find((entry) => entry.id === selectedLibraryId.value) || null,
)
const effectiveSpectra = computed(
  () => manualSpectra.value.trim() || selectedLibrary.value?.spectra_path || '',
)
const effectiveCompounds = computed(
  () => manualCompounds.value.trim() || selectedLibrary.value?.compounds_path || '',
)
const rtReleaseOptions = computed(() =>
  rtReleases.value.filter((release) => Number(release.rt_model_entries) > 0),
)
const selectedRtRelease = computed(
  () => rtReleaseOptions.value.find((release) => release.id === selectedRtReleaseId.value) || null,
)
const canStart = computed(() => Boolean(props.run?.id) && Boolean(effectiveSpectra.value) && !starting.value)

function jobPolarity(job) {
  return String(job?.request?.polarity || 'neg').toLowerCase()
}

const matchingJobs = computed(() =>
  libraryJobs.value.filter((job) => jobPolarity(job) === selectedPolarity.value),
)
const latestJob = computed(() => matchingJobs.value[0] || null)
const succeededJob = computed(
  () => matchingJobs.value.find((job) => job.status === 'succeeded') || null,
)
const activeJob = computed(
  () => matchingJobs.value.find((job) => ['queued', 'running'].includes(job.status)) || null,
)
const succeededJobId = computed(() => succeededJob.value?.id || '')
const latestTerminalFailure = computed(
  () => Boolean(latestJob.value) && ['failed', 'cancelled'].includes(latestJob.value.status),
)

const total = computed(() => candidates.value?.total || 0)
const rows = computed(() => candidates.value?.rows || [])
const selectedRows = computed(() => rows.value.filter((row) => selectedKeys.value.has(row.candidate_key)))
const selectedCount = computed(() => selectedRows.value.length)
const allPageSelected = computed(
  () => rows.value.length > 0 && selectedRows.value.length === rows.value.length,
)
const hasPrev = computed(() => offset.value > 0)
const hasNext = computed(() => offset.value + rows.value.length < total.value)
const decisionCounts = computed(
  () => candidates.value?.decision_counts || { pending: 0, accepted: 0, rejected: 0, deferred: 0 },
)
const statusCounts = computed(() => candidates.value?.status_counts || {})
const acceptedCount = computed(
  () => reviews.value.filter((review) => review.decision === 'accepted').length,
)
const reviewCounts = computed(() => {
  const counts = { accepted: 0, rejected: 0, deferred: 0 }
  for (const review of reviews.value) {
    if (review.decision in counts) counts[review.decision]++
  }
  return counts
})
const reviewCountTotal = computed(
  () => reviewCounts.value.accepted + reviewCounts.value.rejected + reviewCounts.value.deferred,
)

function clearJobPoll() {
  if (pollTimer) clearTimeout(pollTimer)
  pollTimer = null
  polledJobId = ''
}

function ensureJobPoll() {
  const active = libraryJobs.value.find((job) => ['queued', 'running'].includes(job.status))
  if (!active) {
    if (polledJobId) clearJobPoll()
    return
  }
  if (polledJobId === active.id && pollTimer) return
  clearJobPoll()
  polledJobId = active.id
  pollTimer = setTimeout(pollOnce, 1000)
}

async function pollOnce() {
  pollTimer = null
  const jobId = polledJobId
  if (!jobId || !props.run?.id) return
  try {
    const job = await api.getJob(jobId)
    const index = libraryJobs.value.findIndex((entry) => entry.id === jobId)
    if (index >= 0) libraryJobs.value.splice(index, 1, job)
    else libraryJobs.value.unshift(job)
    if (['queued', 'running'].includes(job.status)) {
      pollTimer = setTimeout(pollOnce, 1000)
      return
    }
    polledJobId = ''
    emit('updated')
    await loadReviews()
  } catch (err) {
    jobsError.value = String(err?.message || err)
    pollTimer = setTimeout(pollOnce, 2000)
  }
}

async function loadJobs() {
  if (!props.run?.id) return
  jobsLoading.value = true
  jobsError.value = ''
  try {
    const data = await api.runJobs(props.run.id)
    libraryJobs.value = (data.jobs || []).filter((job) => job.kind === 'library_match')
    if (!polarityTouched.value && props.run?.config?.polarity === 'both' && libraryJobs.value.length) {
      const latestPolarity = jobPolarity(libraryJobs.value[0])
      if (polarityOptions.value.includes(latestPolarity)) selectedPolarity.value = latestPolarity
    }
    ensureJobPoll()
  } catch (err) {
    jobsError.value = String(err?.message || err)
  } finally {
    jobsLoading.value = false
  }
}

async function loadLibraries() {
  librariesLoading.value = true
  librariesError.value = ''
  try {
    const data = await api.listLibraries()
    libraries.value = data.libraries || []
    if (
      !selectedLibraryId.value ||
      !libraries.value.some((entry) => entry.id === selectedLibraryId.value && entry.has_spectra)
    ) {
      selectedLibraryId.value = spectrumLibraries.value[0]?.id || ''
    }
  } catch (err) {
    librariesError.value = String(err?.message || err)
    libraries.value = []
  } finally {
    librariesLoading.value = false
  }
}

async function loadRtReleases() {
  try {
    const data = await api.listLibraryReleases()
    rtReleases.value = data.releases || []
    if (selectedRtReleaseId.value && !rtReleaseOptions.value.some((release) => release.id === selectedRtReleaseId.value)) {
      selectedRtReleaseId.value = ''
    }
  } catch {
    rtReleases.value = []
  }
}

async function loadReviews() {
  if (!props.run?.id) return
  reviewsError.value = ''
  try {
    const data = await api.listCuration(props.run.id, { polarity: selectedPolarity.value })
    reviews.value = data.reviews || []
  } catch (err) {
    reviewsError.value = String(err?.message || err)
    reviews.value = []
  }
}

async function loadCandidates() {
  const job = succeededJob.value
  if (!job || jobPolarity(job) !== selectedPolarity.value) {
    candidates.value = null
    candidatesError.value = ''
    return
  }
  const seq = ++candidateRequestSeq
  candidatesLoading.value = true
  candidatesError.value = ''
  try {
    const data = await api.listLibraryCandidates(props.run.id, {
      polarity: selectedPolarity.value,
      type: candidateType.value,
      status: candidateType.value === 'spectrum' ? statusFilter.value : '',
      decision: decisionFilter.value,
      q: appliedQuery.value,
      offset: offset.value,
      limit: PAGE,
    })
    if (seq !== candidateRequestSeq) return
    candidates.value = data
  } catch (err) {
    if (seq !== candidateRequestSeq) return
    candidates.value = null
    candidatesError.value = String(err?.message || err)
  } finally {
    if (seq === candidateRequestSeq) candidatesLoading.value = false
  }
}

async function refreshAll() {
  actionNotice.value = ''
  await Promise.all([loadLibraries(), loadJobs(), loadReviews(), loadRtReleases()])
}

function resetForRun() {
  clearJobPoll()
  actionNotice.value = ''
  jobsError.value = ''
  reviewsError.value = ''
  candidatesError.value = ''
  saveError.value = ''
  exportError.value = ''
  libraryJobs.value = []
  reviews.value = []
  candidates.value = null
  candidatesLoading.value = false
  exportResult.value = null
  candidateType.value = 'spectrum'
  statusFilter.value = ''
  decisionFilter.value = ''
  query.value = ''
  appliedQuery.value = ''
  offset.value = 0
  polarityTouched.value = false
  const config = String(props.run?.config?.polarity || '').toLowerCase()
  selectedPolarity.value = config === 'pos' ? 'pos' : 'neg'
  for (const key of Object.keys(noteDrafts)) delete noteDrafts[key]
  if (!props.run?.id) return
  loadJobs()
  loadReviews()
}

function onPolarityChange() {
  polarityTouched.value = true
  statusFilter.value = ''
  decisionFilter.value = ''
  query.value = ''
  appliedQuery.value = ''
  offset.value = 0
  exportResult.value = null
  exportError.value = ''
  actionNotice.value = ''
}

async function startLibraryMatch() {
  if (!props.run?.id || !canStart.value) return
  actionNotice.value = ''
  jobsError.value = ''
  starting.value = true
  try {
    const payload = {
      polarity: selectedPolarity.value,
      spectra: effectiveSpectra.value,
      include_no_ms2: true,
    }
    if (effectiveCompounds.value) payload.compounds = effectiveCompounds.value
    if (selectedRtRelease.value?.rt_model_path) payload.rt_model = selectedRtRelease.value.rt_model_path
    const job = await api.createLibraryMatch(props.run.id, payload)
    actionNotice.value = `Library match job ${job.id} queued.`
    await loadJobs()
    emit('updated')
  } catch (err) {
    jobsError.value = String(err?.message || err)
  } finally {
    starting.value = false
  }
}

async function retryLatestJob() {
  if (!latestJob.value) return
  actionNotice.value = ''
  jobsError.value = ''
  retrying.value = true
  try {
    await api.retryJob(latestJob.value.id)
    actionNotice.value = `Retry requested for ${latestJob.value.id}.`
    await loadJobs()
    emit('updated')
  } catch (err) {
    jobsError.value = String(err?.message || err)
  } finally {
    retrying.value = false
  }
}

function onCandidateTypeChange(type) {
  if (candidateType.value === type) return
  candidateType.value = type
  statusFilter.value = ''
  decisionFilter.value = ''
  query.value = ''
  appliedQuery.value = ''
  offset.value = 0
}

function applySearch() {
  appliedQuery.value = query.value.trim()
  offset.value = 0
}

function clearSearch() {
  query.value = ''
  appliedQuery.value = ''
  offset.value = 0
}

function onStatusChange() {
  offset.value = 0
}

function onDecisionFilterChange() {
  offset.value = 0
}

function goPage(delta) {
  const next = offset.value + delta * PAGE
  if (next < 0) return
  offset.value = next
}

function noteFor(row) {
  return noteDrafts[row.candidate_key] !== undefined
    ? noteDrafts[row.candidate_key]
    : row.decision_note || ''
}

function setNote(row, value) {
  noteDrafts[row.candidate_key] = value
}

function clearSelection() {
  selectedKeys.value = new Set()
  bulkNote.value = ''
  bulkNotice.value = ''
}

function isSelected(row) {
  return selectedKeys.value.has(row.candidate_key)
}

function toggleRow(row) {
  const next = new Set(selectedKeys.value)
  if (next.has(row.candidate_key)) next.delete(row.candidate_key)
  else next.add(row.candidate_key)
  selectedKeys.value = next
}

function toggleAllPage() {
  const next = new Set(selectedKeys.value)
  if (allPageSelected.value) {
    for (const row of rows.value) next.delete(row.candidate_key)
  } else {
    for (const row of rows.value) next.add(row.candidate_key)
  }
  selectedKeys.value = next
}

function applySavedReviewToRow(row, saved) {
  const previous = row.decision || 'pending'
  row.decision = saved.decision
  row.decision_note = saved.note || ''
  row.reviewer = saved.reviewer || ''
  row.review_updated_at = saved.updated_at || ''
  delete noteDrafts[row.candidate_key]
  if (candidates.value?.decision_counts && previous !== saved.decision) {
    const counts = candidates.value.decision_counts
    if (previous in counts && counts[previous] > 0) counts[previous]--
    counts[saved.decision] = (counts[saved.decision] || 0) + 1
  }
  const index = reviews.value.findIndex(
    (review) =>
      review.candidate_key === saved.candidate_key &&
      review.candidate_type === saved.candidate_type,
  )
  if (index >= 0) reviews.value.splice(index, 1, saved)
  else reviews.value.unshift(saved)
}

async function saveDecision(row, decision) {
  if (!props.run?.id || savingKey.value) return
  saveError.value = ''
  exportError.value = ''
  savingKey.value = row.candidate_key
  const note = noteFor(row)
  try {
    const saved = await api.saveCuration(props.run.id, {
      polarity: selectedPolarity.value,
      candidate_type: candidateType.value,
      feature_index: Number(row.feature_index),
      library_spectrum_id: row.library_spectrum_id || '',
      compound_id: candidateType.value === 'compound' ? row.compound_id || '' : '',
      adduct: row.library_adduct || row.adduct || '',
      compound_name: row.compound_name || '',
      decision,
      note,
      reviewer: reviewer.value.trim() || 'local',
    })
    const target = rows.value.find((item) => item.candidate_key === row.candidate_key) || row
    applySavedReviewToRow(target, saved)
    exportResult.value = null
    emit('updated')
  } catch (err) {
    saveError.value = String(err?.message || err)
  } finally {
    savingKey.value = ''
  }
}

async function applyBulkDecision(decision) {
  if (!props.run?.id || bulkBusy.value || savingKey.value) return
  saveError.value = ''
  exportError.value = ''
  bulkNotice.value = ''
  const chosen = selectedRows.value
  if (!chosen.length) {
    saveError.value = 'Select at least one candidate row before applying a bulk decision.'
    return
  }
  bulkBusy.value = decision
  try {
    const note = bulkNote.value.trim()
    const result = await api.bulkSaveCuration(props.run.id, {
      polarity: selectedPolarity.value,
      candidate_type: candidateType.value,
      decision,
      note,
      reviewer: reviewer.value.trim() || 'local',
      items: chosen.map((row) => ({
        feature_index: Number(row.feature_index),
        library_spectrum_id: row.library_spectrum_id || '',
        compound_id: candidateType.value === 'compound' ? row.compound_id || '' : '',
        adduct: row.library_adduct || row.adduct || '',
        compound_name: row.compound_name || '',
      })),
    })
    const savedByKey = new Map((result.reviews || []).map((review) => [review.candidate_key, review]))
    for (const row of chosen) {
      const saved = savedByKey.get(row.candidate_key)
      if (saved) applySavedReviewToRow(row, saved)
    }
    selectedKeys.value = new Set()
    bulkNote.value = ''
    bulkNotice.value = `${result.updated} candidate${result.updated === 1 ? '' : 's'} marked ${decision}${note ? ` · note: ${note}` : ''}.`
    exportResult.value = null
    await loadReviews()
    emit('updated')
  } catch (err) {
    saveError.value = String(err?.message || err)
  } finally {
    bulkBusy.value = ''
  }
}

async function exportLibrary() {
  if (!props.run?.id || exporting.value) return
  exporting.value = true
  exportError.value = ''
  actionNotice.value = ''
  try {
    exportResult.value = await api.exportLibrary(props.run.id, {
      polarity: selectedPolarity.value,
    })
  } catch (err) {
    exportError.value = String(err?.message || err)
  } finally {
    exporting.value = false
  }
}

function statusTone(status) {
  switch (status) {
    case 'ms2_supported':
      return 'ok'
    case 'ms2_weak':
      return 'warn'
    case 'ms2_rejected':
      return 'bad'
    case 'ms1_exact_mass':
      return 'info'
    default:
      return 'muted'
  }
}

function decisionTone(decision) {
  switch (decision) {
    case 'accepted':
      return 'ok'
    case 'rejected':
      return 'bad'
    case 'deferred':
      return 'warn'
    default:
      return 'muted'
  }
}

function rowTone(row) {
  if (row.decision === 'accepted') return 'is-accepted'
  if (row.decision === 'rejected') return 'is-rejected'
  if (row.decision === 'deferred') return 'is-deferred'
  return ''
}

function label(value) {
  return String(value || 'unknown').replace(/_/g, ' ')
}

function fmtNumber(value, digits = 3) {
  if (value === '' || value === undefined || value === null) return '—'
  const number = Number(value)
  return Number.isFinite(number) ? number.toFixed(digits) : String(value)
}

function fmtPercent(value) {
  if (value === '' || value === undefined || value === null) return '—'
  const number = Number(value)
  return Number.isFinite(number) ? `${Math.round(number * 100)}%` : String(value)
}

function fmtQ(value) {
  if (value === '' || value === undefined || value === null) return '—'
  const number = Number(value)
  if (!Number.isFinite(number)) return String(value)
  if (number === 0) return '0'
  return number < 0.001 ? number.toExponential(1) : number.toFixed(3)
}

function rtTone(status) {
  switch (status) {
    case 'rt_consistent':
      return 'ok'
    case 'rt_outlier':
      return 'bad'
    default:
      return 'muted'
  }
}

function shortPath(path) {
  return String(path || '').split('/').slice(-2).join('/')
}

function downloadHref(exportId) {
  return api.libraryExportUrl(props.run.id, exportId)
}

watch(
  () => props.run?.id,
  () => {
    resetForRun()
  },
)

watch(
  () => [selectedPolarity.value, succeededJobId.value, candidateType.value, statusFilter.value, decisionFilter.value, appliedQuery.value, offset.value],
  () => {
    clearSelection()
    loadCandidates()
  },
)

watch(
  () => selectedPolarity.value,
  () => {
    loadReviews()
  },
)

onMounted(() => {
  loadLibraries()
  loadRtReleases()
  resetForRun()
})

onBeforeUnmount(() => {
  clearJobPoll()
})
</script>

<template>
  <section v-if="run" class="library-review" aria-labelledby="library-review-title">
    <header class="library-head">
      <div>
        <p class="library-kicker">Library curation</p>
        <h3 id="library-review-title">Spectral library candidates &amp; ¹³C library entries</h3>
        <p>
          Review precursor-matched MS2 library hits and MS1 exact-mass compound candidates from the Rust library matcher.
          Accepted entries export as an auditable TSV with provenance, limitations and a hashed manifest.
        </p>
      </div>
      <button class="btn btn-soft" type="button" :disabled="jobsLoading || librariesLoading" @click="refreshAll">
        <PhArrowClockwise :size="14" weight="bold" :class="{ spin: jobsLoading || librariesLoading }" aria-hidden="true" />
        Refresh
      </button>
    </header>

    <p v-if="jobsError" class="library-error" role="alert">
      <PhWarningCircle :size="15" weight="fill" aria-hidden="true" />
      {{ jobsError }}
    </p>
    <p v-if="actionNotice" class="library-notice" role="status">{{ actionNotice }}</p>

    <div class="library-top-grid">
      <article class="library-panel job-panel" aria-labelledby="library-job-title">
        <header class="panel-title-row">
          <div>
            <h4 id="library-job-title">Library match job</h4>
            <p>Latest <code>library_match</code> job for this run and polarity.</p>
          </div>
          <PhFlask :size="17" weight="bold" aria-hidden="true" />
        </header>

        <div class="job-picker">
          <label class="field">
            <span class="field-label">Polarity</span>
            <select v-model="selectedPolarity" class="input" :disabled="polarityOptions.length < 2" @change="onPolarityChange">
              <option v-for="option in polarityOptions" :key="option" :value="option">{{ option }}</option>
            </select>
          </label>
        </div>

        <div v-if="activeJob" class="job-state is-busy" role="status">
          <PhArrowClockwise :size="15" weight="bold" class="spin" aria-hidden="true" />
          <div>
            <strong>Library match {{ label(activeJob.status) }}</strong>
            <span class="mono">{{ activeJob.id }}</span>
          </div>
        </div>

        <template v-else-if="latestTerminalFailure">
          <div class="job-state is-bad" role="alert">
            <PhWarningCircle :size="15" weight="fill" aria-hidden="true" />
            <div>
              <strong>Library match {{ label(latestJob.status) }}</strong>
              <span class="mono">{{ latestJob.id }}</span>
              <span v-if="latestJob.error" class="job-error-text">{{ latestJob.error }}</span>
            </div>
            <button class="btn btn-soft retry-btn" type="button" :disabled="retrying" @click="retryLatestJob">
              {{ retrying ? 'Retrying…' : 'Retry job' }}
            </button>
          </div>
        </template>

        <template v-else-if="latestJob && latestJob.status === 'succeeded'">
          <dl class="job-meta">
            <div>
              <dt>Job</dt>
              <dd class="mono">{{ latestJob.id }}</dd>
            </div>
            <div>
              <dt>Status</dt>
              <dd><span class="state-pill tone-ok">succeeded</span></dd>
            </div>
            <div>
              <dt>Output</dt>
              <dd class="mono" :title="latestJob.request?.out_dir || ''">{{ shortPath(latestJob.request?.out_dir) || '—' }}</dd>
            </div>
          </dl>
        </template>

        <template v-else>
          <div class="start-form">
            <p v-if="librariesLoading" class="panel-muted">Loading library catalog…</p>
            <p v-else-if="librariesError" class="library-error" role="alert">
              <PhWarningCircle :size="15" weight="fill" aria-hidden="true" />
              {{ librariesError }}
            </p>
            <template v-else>
              <label v-if="spectrumLibraries.length" class="field">
                <span class="field-label">Library catalog <em>library-spectra.tsv</em></span>
                <select v-model="selectedLibraryId" class="input">
                  <option v-for="entry in spectrumLibraries" :key="entry.id" :value="entry.id">
                    {{ entry.id }}{{ entry.has_compounds ? ' · spectra + compounds' : ' · spectra' }}
                  </option>
                </select>
              </label>
              <p v-else class="panel-muted">
                No configured library catalog was found. Enter canonical library paths below, or restart the API with
                <code>--library-dir</code>.
              </p>
              <details v-if="spectrumLibraries.length" class="manual-details">
                <summary>Use custom library paths</summary>
                <label class="field">
                  <span class="field-label">library-spectra.tsv path</span>
                  <input v-model="manualSpectra" class="input mono" type="text" placeholder="optional override" />
                </label>
                <label class="field">
                  <span class="field-label">library-compounds.tsv path <em>optional</em></span>
                  <input v-model="manualCompounds" class="input mono" type="text" placeholder="optional" />
                </label>
              </details>
              <template v-else>
                <label class="field">
                  <span class="field-label">library-spectra.tsv path</span>
                  <input v-model="manualSpectra" class="input mono" type="text" placeholder="/path/to/library-spectra.tsv" />
                </label>
                <label class="field">
                  <span class="field-label">library-compounds.tsv path <em>optional</em></span>
                  <input v-model="manualCompounds" class="input mono" type="text" placeholder="/path/to/library-compounds.tsv" />
                </label>
              </template>
            </template>

            <label v-if="rtReleaseOptions.length" class="field">
              <span class="field-label">RT model release <em>optional · from versioned releases</em></span>
              <select v-model="selectedRtReleaseId" class="input">
                <option value="">None (observed RT only)</option>
                <option v-for="release in rtReleaseOptions" :key="release.id" :value="release.id">
                  {{ release.version }} · {{ release.name }} · {{ release.rt_model_entries }} RT rows
                </option>
              </select>
            </label>

            <div class="start-actions">
              <button class="btn btn-primary" type="button" :disabled="!canStart" @click="startLibraryMatch">
                <PhPlay :size="13" weight="fill" aria-hidden="true" />
                {{ starting ? 'Starting…' : 'Run library match' }}
              </button>
              <span class="panel-muted">
                Uses the run's consensus TSV, assignments and mzML scans. Results appear below when finished.
              </span>
            </div>
          </div>
        </template>
      </article>

      <article class="library-panel export-panel" aria-labelledby="library-export-title">
        <header class="panel-title-row">
          <div>
            <h4 id="library-export-title">Auditable library export</h4>
            <p>Accepted candidates become ¹³C library entries with reviewer, notes, evidence scores and provenance.</p>
          </div>
          <PhFileCsv :size="17" weight="bold" aria-hidden="true" />
        </header>

        <div class="export-summary">
          <span class="state-pill tone-ok">{{ reviewCounts.accepted }} accepted</span>
          <span class="state-pill tone-bad">{{ reviewCounts.rejected }} rejected</span>
          <span class="state-pill tone-warn">{{ reviewCounts.deferred }} deferred</span>
          <span v-if="reviewsError" class="inline-error" role="alert">{{ reviewsError }}</span>
        </div>
        <p class="panel-muted">
          Reviews are stored per run and polarity in {{ reviewCountTotal ? 'the backend store' : 'the backend store; none yet' }}. Export writes
          <code>library-entries.tsv</code> plus <code>library-export.json</code> (SHA-256 manifest and limitations).
        </p>

        <div class="export-actions">
          <label class="field reviewer-field">
            <span class="field-label">Reviewer</span>
            <input v-model="reviewer" class="input" type="text" maxlength="100" placeholder="local" />
          </label>
          <button class="btn btn-primary" type="button" :disabled="exporting || !acceptedCount" @click="exportLibrary">
            <PhFileCsv :size="14" weight="bold" aria-hidden="true" />
            {{ exporting ? 'Exporting…' : `Export ${acceptedCount} accepted` }}
          </button>
        </div>

        <p v-if="exportError" class="library-error" role="alert">
          <PhWarningCircle :size="15" weight="fill" aria-hidden="true" />
          {{ exportError }}
        </p>
        <div v-if="exportResult" class="export-result" role="status">
          <div class="export-result-head">
            <div>
              <strong>Export {{ exportResult.export_id }}</strong>
              <span class="mono">{{ exportResult.rows_written }} entries · {{ exportResult.generated_at }}</span>
            </div>
            <a class="btn btn-soft" :href="downloadHref(exportResult.export_id)" download>
              <PhFileCsv :size="13" weight="bold" aria-hidden="true" />
              Download TSV
            </a>
          </div>
          <p class="panel-muted">
            Provenance stays on disk at <span class="mono">{{ exportResult.entries_path }}</span>. Accepted evidence is
            not an identity confirmation or a calibrated-FDR finding; library licence fields travel with each row.
          </p>
        </div>
        <p v-else-if="!acceptedCount" class="panel-muted">
          Accept at least one candidate below to enable export.
        </p>
      </article>
    </div>

    <article v-if="succeededJob" class="library-panel candidates-panel" aria-labelledby="library-candidates-title">
      <header class="candidates-head">
        <div>
          <h4 id="library-candidates-title">Candidate review queue</h4>
          <p class="panel-muted">
            Job <span class="mono">{{ succeededJob.id }}</span> · {{ selectedPolarity }} ·
            {{ candidatesLoading ? 'loading…' : `${total} matching rows` }}
          </p>
        </div>
        <div class="type-tabs" role="tablist" aria-label="Candidate type">
          <button
            class="type-tab"
            type="button"
            role="tab"
            :aria-selected="candidateType === 'spectrum'"
            :class="{ 'is-active': candidateType === 'spectrum' }"
            @click="onCandidateTypeChange('spectrum')"
          >
            MS2 spectrum candidates
          </button>
          <button
            class="type-tab"
            type="button"
            role="tab"
            :aria-selected="candidateType === 'compound'"
            :class="{ 'is-active': candidateType === 'compound' }"
            @click="onCandidateTypeChange('compound')"
          >
            MS1 compound candidates
          </button>
        </div>
      </header>

      <div class="decision-summary" aria-live="polite">
        <span class="state-pill tone-ok">{{ decisionCounts.accepted || 0 }} accepted</span>
        <span class="state-pill tone-bad">{{ decisionCounts.rejected || 0 }} rejected</span>
        <span class="state-pill tone-warn">{{ decisionCounts.deferred || 0 }} deferred</span>
        <span class="state-pill tone-muted">{{ decisionCounts.pending || 0 }} pending</span>
        <span v-if="candidateType === 'spectrum'" class="summary-sep" aria-hidden="true">·</span>
        <template v-if="candidateType === 'spectrum'">
          <span v-for="(count, key) in statusCounts" :key="key" class="summary-meta">
            {{ label(key) }}: <strong>{{ count }}</strong>
          </span>
        </template>
      </div>

      <form class="candidate-controls" role="search" @submit.prevent="applySearch">
        <label class="field">
          <span class="field-label">Search candidate</span>
          <div class="search-row">
            <input
              v-model="query"
              class="input"
              type="search"
              placeholder="compound, library id, feature # or sample"
              aria-label="Search candidates"
            />
            <button class="btn btn-soft" type="submit">Search</button>
            <button v-if="appliedQuery" class="btn btn-soft" type="button" @click="clearSearch">Clear</button>
          </div>
        </label>
        <label class="field">
          <span class="field-label">Status</span>
          <select v-model="statusFilter" class="input" :disabled="candidateType !== 'spectrum'" @change="onStatusChange">
            <option v-for="option in (candidateType === 'spectrum' ? STATUS_OPTIONS : STATUS_OPTIONS.filter((item) => item.value === 'ms1_exact_mass' || item.value === ''))" :key="option.value" :value="option.value">
              {{ option.label }}
            </option>
          </select>
        </label>
        <label class="field">
          <span class="field-label">Decision</span>
          <select v-model="decisionFilter" class="input" @change="onDecisionFilterChange">
            <option v-for="option in DECISION_OPTIONS" :key="option.value" :value="option.value">{{ option.label }}</option>
          </select>
        </label>
      </form>

      <p v-if="candidatesError" class="library-error" role="alert">
        <PhWarningCircle :size="15" weight="fill" aria-hidden="true" />
        {{ candidatesError }}
      </p>
      <p v-if="saveError" class="library-error" role="alert">
        <PhWarningCircle :size="15" weight="fill" aria-hidden="true" />
        {{ saveError }}
      </p>

      <div v-if="rows.length" class="bulk-bar" role="group" aria-label="Bulk curation actions">
        <label class="bulk-select">
          <input type="checkbox" :checked="allPageSelected" :disabled="!rows.length" aria-label="Select all candidates on this page" @change="toggleAllPage" />
          <span>{{ selectedCount ? `${selectedCount} selected` : 'Select page' }}</span>
        </label>
        <input
          v-model="bulkNote"
          class="input bulk-note"
          type="text"
          maxlength="2000"
          placeholder="Bulk review note (optional)"
          aria-label="Bulk review note"
          :disabled="!selectedCount || Boolean(bulkBusy)"
        />
        <div class="bulk-actions">
          <button class="btn btn-primary bulk-btn" type="button" :disabled="!selectedCount || Boolean(bulkBusy) || Boolean(savingKey)" @click="applyBulkDecision('accepted')">
            <PhCheckCircle :size="13" weight="bold" aria-hidden="true" />
            {{ bulkBusy === 'accepted' ? 'Accepting…' : `Accept selected${selectedCount ? ` (${selectedCount})` : ''}` }}
          </button>
          <button class="btn btn-soft bulk-btn" type="button" :disabled="!selectedCount || Boolean(bulkBusy) || Boolean(savingKey)" @click="applyBulkDecision('rejected')">
            <PhX :size="13" weight="bold" aria-hidden="true" />
            {{ bulkBusy === 'rejected' ? 'Rejecting…' : `Reject selected${selectedCount ? ` (${selectedCount})` : ''}` }}
          </button>
          <button class="btn btn-soft bulk-btn" type="button" :disabled="!selectedCount || Boolean(bulkBusy) || Boolean(savingKey)" @click="applyBulkDecision('deferred')">
            <PhClock :size="13" weight="bold" aria-hidden="true" />
            {{ bulkBusy === 'deferred' ? 'Deferring…' : `Defer selected${selectedCount ? ` (${selectedCount})` : ''}` }}
          </button>
          <button v-if="selectedCount" class="btn btn-soft bulk-btn" type="button" :disabled="Boolean(bulkBusy)" @click="clearSelection">Clear</button>
        </div>
      </div>
      <p v-if="bulkNotice" class="library-notice" role="status">{{ bulkNotice }}</p>

      <div class="table-scroll-wrap" :aria-busy="candidatesLoading">
        <table class="review-table">
          <thead>
            <tr>
              <th scope="col" class="select-col">
                <input type="checkbox" :checked="allPageSelected" :disabled="!rows.length" aria-label="Select all candidates on this page" @change="toggleAllPage" />
              </th>
              <th scope="col">Feature</th>
              <th scope="col">Query m/z</th>
              <th scope="col">RT (s)</th>
              <th scope="col">Sample</th>
              <th scope="col">Candidate</th>
              <th scope="col">{{ candidateType === 'spectrum' ? 'Library adduct' : 'Adduct' }}</th>
              <template v-if="candidateType === 'spectrum'">
                <th scope="col">Cosine</th>
                <th scope="col">Matched</th>
                <th scope="col">Peaks</th>
                <th scope="col">Decoy</th>
                <th scope="col">FDR q</th>
                <th scope="col">Status</th>
                <th scope="col">RT model</th>
              </template>
              <template v-else>
                <th scope="col">Δ ppm</th>
                <th scope="col">Formula</th>
                <th scope="col">Status</th>
                <th scope="col">RT model</th>
              </template>
              <th scope="col">Decision &amp; note</th>
            </tr>
          </thead>
          <tbody v-if="rows.length">
            <tr v-for="row in rows" :key="row.candidate_key" :class="rowTone(row)">
              <td class="select-col">
                <input type="checkbox" :checked="isSelected(row)" :aria-label="`Select ${row.compound_name || row.candidate_key}`" @change="toggleRow(row)" />
              </td>
              <td><span class="mono">{{ row.feature_index }}</span></td>
              <td><span class="mono">{{ fmtNumber(row.query_mz, 4) }}</span></td>
              <td><span class="mono">{{ fmtNumber(row.query_rt_seconds, 1) }}</span></td>
              <td><span class="mono">{{ row.query_sample || '—' }}</span></td>
              <td>
                <div class="candidate-cell">
                  <strong :title="row.compound_name || ''">{{ row.compound_name || 'Unnamed compound' }}</strong>
                  <span class="mono candidate-id" :title="candidateType === 'spectrum' ? row.library_spectrum_id : row.compound_id">
                    {{ candidateType === 'spectrum' ? row.library_spectrum_id : row.compound_id }}
                  </span>
                </div>
              </td>
              <td><span class="mono">{{ (candidateType === 'spectrum' ? row.library_adduct : row.adduct) || '—' }}</span></td>
              <template v-if="candidateType === 'spectrum'">
                <td><span class="mono">{{ fmtNumber(row.cosine, 3) }}</span></td>
                <td><span class="mono">{{ fmtPercent(row.matched_fraction) }}</span></td>
                <td><span class="mono">{{ row.matched_peaks || '—' }}</span></td>
                <td><span class="mono">{{ fmtNumber(row.decoy_cosine, 3) }}</span></td>
                <td>
                  <span class="mono q-value" :title="row.tdc_outcome ? `TDC outcome: ${row.tdc_outcome}` : ''">{{ fmtQ(row.fdr_qvalue) }}</span>
                  <span v-if="row.tdc_outcome" class="tdc-tag">{{ row.tdc_outcome }}</span>
                </td>
                <td>
                  <span class="state-pill" :class="'tone-' + statusTone(row.status)">{{ label(row.status) }}</span>
                </td>
                <td>
                  <span class="state-pill" :class="'tone-' + rtTone(row.rt_status)" :title="row.rt_error_seconds ? `ΔRT ${fmtNumber(row.rt_error_seconds, 1)} s` : ''">{{ label(row.rt_status) }}</span>
                </td>
              </template>
              <template v-else>
                <td><span class="mono">{{ fmtNumber(row.mz_error_ppm, 2) }}</span></td>
                <td><span class="mono">{{ row.formula || '—' }}</span></td>
                <td>
                  <span class="state-pill" :class="'tone-' + statusTone(row.status)">{{ label(row.status) }}</span>
                </td>
                <td>
                  <span class="state-pill" :class="'tone-' + rtTone(row.rt_status)" :title="row.rt_error_seconds ? `ΔRT ${fmtNumber(row.rt_error_seconds, 1)} s` : ''">{{ label(row.rt_status) }}</span>
                </td>
              </template>
              <td class="decision-cell">
                <div class="decision-buttons" role="group" :aria-label="`Decision for ${row.compound_name || row.candidate_key}`">
                  <button
                    class="decision-btn is-accept"
                    type="button"
                    :class="{ 'is-selected': row.decision === 'accepted' }"
                    :aria-pressed="row.decision === 'accepted'"
                    :disabled="savingKey === row.candidate_key"
                    @click="saveDecision(row, 'accepted')"
                  >
                    <PhCheckCircle :size="12" weight="bold" aria-hidden="true" /> Accept
                  </button>
                  <button
                    class="decision-btn is-reject"
                    type="button"
                    :class="{ 'is-selected': row.decision === 'rejected' }"
                    :aria-pressed="row.decision === 'rejected'"
                    :disabled="savingKey === row.candidate_key"
                    @click="saveDecision(row, 'rejected')"
                  >
                    <PhX :size="12" weight="bold" aria-hidden="true" /> Reject
                  </button>
                  <button
                    class="decision-btn is-defer"
                    type="button"
                    :class="{ 'is-selected': row.decision === 'deferred' }"
                    :aria-pressed="row.decision === 'deferred'"
                    :disabled="savingKey === row.candidate_key"
                    @click="saveDecision(row, 'deferred')"
                  >
                    <PhClock :size="12" weight="bold" aria-hidden="true" /> Defer
                  </button>
                </div>
                <input
                  class="input note-input"
                  type="text"
                  :value="noteFor(row)"
                  :disabled="savingKey === row.candidate_key"
                  placeholder="Review note (optional)"
                  :aria-label="`Review note for ${row.compound_name || row.candidate_key}`"
                  @input="setNote(row, $event.target.value)"
                />
              </td>
            </tr>
          </tbody>
        </table>
        <p v-if="candidatesLoading && !candidates" class="panel-empty">Loading candidates…</p>
        <p v-else-if="!candidatesLoading && candidates && !rows.length" class="panel-empty">
          No candidates match these filters.
        </p>
      </div>

      <footer class="candidates-pager">
        <span class="pager-meta">
          {{ total ? `${offset + 1}–${offset + rows.length} of ${total}` : '0 rows' }}
          <span v-if="candidatesLoading"> · loading…</span>
        </span>
        <div class="pager-actions">
          <button class="btn btn-soft pager-btn" type="button" :disabled="!hasPrev || candidatesLoading" @click="goPage(-1)">Previous</button>
          <button class="btn btn-soft pager-btn" type="button" :disabled="!hasNext || candidatesLoading" @click="goPage(1)">Next</button>
        </div>
      </footer>
      <p class="candidates-note">
        <template v-if="candidateType === 'spectrum'">
          Cosine is sqrt-intensity greedy matching against the library MS2 spectrum; <code>decoy_cosine</code> is a
          shifted-fragment control (+2.501234 Da). <code>FDR q</code> is the feature-level target-decoy competition
          q-value estimate (decoy wins ties; TDC outcome shown as a tag) — an empirical estimate, not independently
          validated FDR. <code>RT model</code> compares observed feature RT with a release RT model when supplied;
          otherwise it is <code>no_rt_model</code>.
        </template>
        <template v-else>
          Compound candidates are MS1 exact-mass adduct matches within tolerance; they carry no MS2 confirmation and
          are labelled <code>ms1_exact_mass</code>. Reviewers decide whether to accept, reject or defer each row.
        </template>
      </p>
    </article>
  </section>
</template>

<style scoped>
.library-review {
  margin-top: 14px;
  padding: 14px;
  border: 1px solid var(--line);
  border-radius: 10px;
  background: var(--surface);
}

.library-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
}

.library-kicker {
  color: var(--teal-deep);
  font-family: var(--font-mono);
  font-size: 9.5px;
  font-weight: 600;
  letter-spacing: 0.06em;
  text-transform: uppercase;
}

.library-head h3 {
  margin-top: 2px;
  color: var(--ink-strong);
  font-size: 14px;
  font-weight: 650;
  letter-spacing: -0.015em;
}

.library-head p:last-child {
  max-width: 94ch;
  margin-top: 3px;
  color: var(--muted);
  font-size: 11px;
  line-height: 1.5;
}

.library-head .btn {
  flex: none;
  min-height: 30px;
  font-size: 10.5px;
}

.library-error,
.library-notice {
  display: flex;
  align-items: flex-start;
  gap: 6px;
  margin-top: 10px;
  padding: 7px 9px;
  border-radius: 7px;
  font-size: 11px;
  line-height: 1.45;
}

.library-error {
  border: 1px solid #fecaca;
  background: var(--danger-soft);
  color: var(--danger);
}

.library-notice {
  border: 1px solid #bbf7d0;
  background: var(--success-soft);
  color: var(--success);
}

.library-top-grid {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 0.85fr);
  gap: 12px;
  margin-top: 12px;
}

.select-col { width: 30px; padding-right: 4px !important; text-align: center; }
.select-col input[type="checkbox"] { width: 14px; height: 14px; cursor: pointer; accent-color: var(--teal-deep); }
.bulk-bar { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; margin-bottom: 8px; padding: 8px 10px; border: 1px solid var(--line); border-radius: 8px; background: var(--surface); }
.bulk-select { display: inline-flex; align-items: center; gap: 5px; color: var(--ink-soft); font-size: 10.5px; font-weight: 600; cursor: pointer; white-space: nowrap; }
.bulk-select input { width: 14px; height: 14px; accent-color: var(--teal-deep); }
.bulk-note { flex: 1 1 220px; min-width: 160px; min-height: 30px; font-size: 11px; }
.bulk-actions { display: flex; align-items: center; gap: 6px; flex-wrap: wrap; }
.bulk-btn { min-height: 30px; font-size: 10px; }
@media (max-width: 620px) {
  .bulk-note { flex-basis: 100%; }
  .bulk-actions { width: 100%; }
  .bulk-btn { flex: 1 1 auto; }
}
.library-panel {
  min-width: 0;
  padding: 12px;
  border: 1px solid var(--line);
  border-radius: 9px;
  background: var(--surface-muted);
}

.panel-title-row {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 10px;
}

.panel-title-row h4,
.candidates-head h4 {
  color: var(--ink-strong);
  font-size: 12.5px;
  font-weight: 650;
  letter-spacing: -0.01em;
}

.panel-title-row p,
.candidates-head p {
  margin-top: 2px;
  color: var(--faint);
  font-size: 10.5px;
  line-height: 1.45;
}

.panel-title-row > svg {
  flex: none;
  margin-top: 1px;
  color: var(--color-secondary);
}

.panel-muted {
  color: var(--muted);
  font-size: 10.5px;
  line-height: 1.5;
}

.inline-error {
  color: var(--danger);
  font-size: 10.5px;
}

.field {
  display: flex;
  flex-direction: column;
  gap: 4px;
  min-width: 0;
}

.field-label {
  color: var(--ink-soft);
  font-size: 10px;
  font-weight: 600;
  line-height: 1.35;
}

.field-label em {
  color: var(--faint);
  font-style: normal;
  font-weight: 400;
}

.input {
  width: 100%;
  min-height: 31px;
  padding: 5px 8px;
  border: 1px solid var(--line-strong);
  border-radius: 7px;
  background: #ffffff;
  color: var(--ink);
  font-size: 11px;
  line-height: 1.4;
}

.input:focus {
  outline: none;
  border-color: var(--color-secondary);
  box-shadow: 0 0 0 3px rgba(59, 130, 246, 0.15);
}

.input:disabled {
  background: var(--surface-sunken);
  color: var(--muted);
}

.job-picker {
  max-width: 180px;
  margin-top: 10px;
}

.job-state {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  margin-top: 10px;
  padding: 8px 9px;
  border: 1px solid var(--line);
  border-radius: 7px;
  font-size: 11px;
  line-height: 1.4;
}

.job-state > div {
  display: flex;
  flex: 1;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
}

.job-state.is-busy {
  border-color: #bfdbfe;
  background: #eff6ff;
  color: var(--color-secondary);
}

.job-state.is-bad {
  border-color: #fecaca;
  background: var(--danger-soft);
  color: var(--danger);
}

.job-state .mono {
  font-size: 10px;
  overflow-wrap: anywhere;
}

.job-error-text {
  font-size: 10.5px;
  overflow-wrap: anywhere;
}

.retry-btn {
  flex: none;
  min-height: 27px;
  font-size: 10px;
}

.job-meta {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 8px;
  margin: 10px 0 0;
}

.job-meta div {
  min-width: 0;
  padding: 7px 8px;
  border: 1px solid var(--line);
  border-radius: 7px;
  background: var(--surface);
}

.job-meta dt {
  color: var(--faint);
  font-size: 9px;
  font-weight: 600;
  letter-spacing: 0.04em;
  text-transform: uppercase;
}

.job-meta dd {
  margin: 3px 0 0;
  overflow: hidden;
  color: var(--ink-soft);
  font-size: 10px;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.start-form {
  display: flex;
  flex-direction: column;
  gap: 8px;
  margin-top: 10px;
}

.manual-details {
  padding: 7px 8px;
  border: 1px dashed var(--line-strong);
  border-radius: 7px;
  background: var(--surface);
  font-size: 10px;
  color: var(--muted);
}

.manual-details summary {
  cursor: pointer;
  font-weight: 600;
}

.manual-details .field {
  margin-top: 6px;
}

.start-actions {
  display: flex;
  align-items: center;
  gap: 9px;
  flex-wrap: wrap;
  margin-top: 2px;
}

.start-actions .btn {
  min-height: 30px;
  font-size: 10.5px;
}

.start-actions .panel-muted {
  flex: 1;
  min-width: 180px;
}

.export-summary {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  margin-top: 10px;
}

.export-actions {
  display: flex;
  align-items: flex-end;
  gap: 8px;
  margin-top: 10px;
}

.reviewer-field {
  max-width: 130px;
}

.export-actions .btn {
  min-height: 31px;
  font-size: 10.5px;
}

.export-result {
  margin-top: 10px;
  padding: 9px;
  border: 1px solid #bbf7d0;
  border-radius: 7px;
  background: var(--success-soft);
}

.export-result-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.export-result-head > div {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
  font-size: 11px;
}

.export-result-head .mono {
  color: var(--muted);
  font-size: 9.5px;
  overflow-wrap: anywhere;
}

.export-result-head .btn {
  flex: none;
  min-height: 28px;
  font-size: 10px;
  text-decoration: none;
}

.export-result .panel-muted {
  margin-top: 6px;
}

.export-result .mono {
  overflow-wrap: anywhere;
}

.state-pill {
  display: inline-flex;
  align-items: center;
  padding: 2px 6px;
  border-radius: 999px;
  font-family: var(--font-mono);
  font-size: 9px;
  font-weight: 600;
  line-height: 1.4;
  white-space: nowrap;
}

.state-pill.tone-ok {
  background: var(--success-soft);
  color: var(--success);
}

.state-pill.tone-info {
  background: var(--teal-soft);
  color: var(--teal-deep);
}

.state-pill.tone-warn {
  background: var(--warning-soft);
  color: var(--warning);
}

.state-pill.tone-bad {
  background: var(--danger-soft);
  color: var(--danger);
}

.state-pill.tone-muted {
  background: var(--surface-sunken);
  color: var(--muted);
}

.candidates-panel {
  margin-top: 12px;
}

.candidates-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 10px;
  flex-wrap: wrap;
}

.type-tabs {
  display: inline-flex;
  padding: 2px;
  border: 1px solid var(--line);
  border-radius: 8px;
  background: var(--surface);
}

.type-tab {
  padding: 5px 9px;
  border: 0;
  border-radius: 6px;
  background: transparent;
  color: var(--muted);
  font-size: 10.5px;
  font-weight: 600;
  cursor: pointer;
  white-space: nowrap;
}

.type-tab.is-active {
  background: var(--ink-strong);
  color: #ffffff;
}

.decision-summary {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px;
  margin-top: 10px;
}

.summary-sep {
  color: var(--faint);
}

.summary-meta {
  color: var(--muted);
  font-size: 10px;
}

.summary-meta strong {
  color: var(--ink-soft);
  font-family: var(--font-mono);
}

.candidate-controls {
  display: grid;
  grid-template-columns: minmax(220px, 1fr) 170px 170px;
  gap: 8px;
  margin-top: 10px;
}

.search-row {
  display: flex;
  gap: 6px;
}

.search-row .btn {
  flex: none;
  min-height: 31px;
  padding: 0 9px;
  font-size: 10px;
}

.table-scroll-wrap {
  position: relative;
  max-width: 100%;
  max-height: 460px;
  margin-top: 10px;
  overflow: auto;
  border: 1px solid var(--line);
  border-radius: 8px;
  background: var(--surface);
}

.review-table {
  width: 100%;
  min-width: max-content;
  border-collapse: collapse;
  font-size: 10.5px;
}

.review-table th {
  position: sticky;
  top: 0;
  z-index: 1;
  padding: 7px 8px;
  border-bottom: 1px solid var(--line);
  background: var(--surface-muted);
  color: var(--muted);
  font-family: var(--font-mono);
  font-size: 9px;
  font-weight: 600;
  letter-spacing: 0.04em;
  text-align: left;
  text-transform: uppercase;
  white-space: nowrap;
}

.review-table td {
  padding: 6px 8px;
  border-bottom: 1px solid var(--line);
  color: var(--ink-soft);
  vertical-align: top;
  white-space: nowrap;
}

.review-table tbody tr:last-child td {
  border-bottom: 0;
}

.review-table tbody tr:hover td {
  background: #f8fbff;
}

.review-table tbody tr.is-accepted td {
  background: #f4fdf7;
}

.review-table tbody tr.is-rejected td {
  background: #fff8f8;
}

.review-table tbody tr.is-deferred td {
  background: #fffdf5;
}

.q-value {
  display: inline-flex;
  align-items: center;
  gap: 4px;
}

.tdc-tag {
  margin-left: 4px;
  padding: 1px 4px;
  border-radius: 4px;
  background: var(--surface-sunken);
  color: var(--muted);
  font-family: var(--font-mono);
  font-size: 8px;
  line-height: 1.4;
  text-transform: uppercase;
}

.candidate-cell {
  display: flex;
  flex-direction: column;
  gap: 2px;
  max-width: 260px;
}

.candidate-cell strong {
  overflow: hidden;
  color: var(--ink-strong);
  font-size: 10.5px;
  font-weight: 600;
  text-overflow: ellipsis;
}

.candidate-id {
  overflow: hidden;
  color: var(--faint);
  font-size: 9px;
  text-overflow: ellipsis;
}

.decision-cell {
  min-width: 260px;
  white-space: normal;
}

.decision-buttons {
  display: flex;
  gap: 4px;
}

.decision-btn {
  display: inline-flex;
  align-items: center;
  gap: 3px;
  min-height: 25px;
  padding: 2px 6px;
  border: 1px solid var(--line-strong);
  border-radius: 6px;
  background: var(--surface);
  color: var(--muted);
  font-size: 9.5px;
  font-weight: 600;
  cursor: pointer;
  white-space: nowrap;
}

.decision-btn:hover:not(:disabled) {
  border-color: var(--line-strong);
  color: var(--ink-strong);
}

.decision-btn:disabled {
  cursor: wait;
  opacity: 0.55;
}

.decision-btn.is-accept.is-selected {
  border-color: #86efac;
  background: var(--success-soft);
  color: var(--success);
}

.decision-btn.is-reject.is-selected {
  border-color: #fca5a5;
  background: var(--danger-soft);
  color: var(--danger);
}

.decision-btn.is-defer.is-selected {
  border-color: #fcd34d;
  background: var(--warning-soft);
  color: var(--warning);
}

.note-input {
  min-height: 27px;
  margin-top: 5px;
  padding: 4px 6px;
  font-size: 10px;
}

.panel-empty {
  padding: 18px 12px;
  color: var(--muted);
  font-size: 11px;
  text-align: center;
}

.candidates-pager {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  margin-top: 9px;
}

.pager-meta {
  color: var(--muted);
  font-family: var(--font-mono);
  font-size: 9.5px;
}

.pager-actions {
  display: flex;
  gap: 6px;
}

.pager-btn {
  min-height: 27px;
  padding: 0 9px;
  font-size: 10px;
}

.candidates-note {
  margin-top: 8px;
  color: var(--faint);
  font-size: 10px;
  line-height: 1.5;
}

.candidates-note code,
.panel-muted code,
.start-form code {
  font-family: var(--font-mono);
  font-size: 9.5px;
}

.spin {
  animation: library-spin 0.9s linear infinite;
}

@keyframes library-spin {
  to {
    transform: rotate(360deg);
  }
}

@media (max-width: 980px) {
  .library-top-grid {
    grid-template-columns: minmax(0, 1fr);
  }

  .candidate-controls {
    grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
  }

  .candidate-controls .field:first-child {
    grid-column: 1 / -1;
  }
}

@media (max-width: 620px) {
  .library-head {
    flex-direction: column;
  }

  .job-meta {
    grid-template-columns: minmax(0, 1fr);
  }

  .candidate-controls {
    grid-template-columns: minmax(0, 1fr);
  }

  .export-actions {
    align-items: stretch;
    flex-direction: column;
  }

  .reviewer-field {
    max-width: none;
  }

  .export-result-head {
    align-items: flex-start;
    flex-direction: column;
  }
}
</style>
