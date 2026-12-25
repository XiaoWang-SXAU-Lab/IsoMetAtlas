<script setup>
import { computed, ref, watch } from 'vue'
import {
  PhArrowClockwise,
  PhCheckCircle,
  PhPencilSimple,
  PhTrash,
  PhUploadSimple,
  PhWarningCircle,
  PhX,
} from '@phosphor-icons/vue'
import { api } from '../api'
import ChartCard from '../components/charts/ChartCard.vue'
import { baseGrid, categoryAxis, chartTheme, tooltip, valueAxis } from '../charts/theme'
import SampleInfoWizard from './SampleInfoWizard.vue'
import {
  inferPolarityFromFilename,
  inferRoleFromFilename,
  sampleStem,
} from './sampleInfo'

const props = defineProps({
  project: { type: Object, default: null },
  samples: { type: Array, default: () => [] },
  workflow: { type: Object, default: null },
  workflowRun: { type: Object, default: null },
  gatedRuns: { type: Array, default: () => [] },
})
const emit = defineEmits(['refresh', 'select-run'])

const fileInput = ref(null)
const dragActive = ref(false)
const pendingFiles = ref([])
const uploadItems = ref([])
const uploading = ref(false)
const busy = ref('')
const error = ref('')
const notice = ref('')

const wizardOpen = ref(false)
const wizardMode = ref('upload')
const wizardSamples = ref([])
const wizardHighlight = ref([])
const wizardKey = ref(0)

const uploadedThisSession = new Set()

const designStep = computed(() => props.workflow?.steps?.find((step) => step.step_key === 'design') || null)
const reference = computed(() => props.project?.reference_sample || '')
const sampleCounts = computed(() => {
  const counts = { neg: 0, pos: 0 }
  for (const sample of props.samples) counts[sample.polarity] = (counts[sample.polarity] || 0) + 1
  return counts
})
const customColumns = computed(() => {
  const cols = []
  const seen = new Set()
  for (const sample of props.samples) {
    for (const key of Object.keys(sample.metadata || {})) {
      const lower = key.toLowerCase()
      if (!seen.has(lower)) {
        seen.add(lower)
        cols.push(key)
      }
    }
  }
  return cols
})
const designRoleOption = computed(() => {
  if (!props.samples.length) return null
  const roles = []
  const counts = { neg: {}, pos: {} }
  for (const sample of props.samples) {
    const role = String(sample.role || 'unknown')
    if (!roles.includes(role)) roles.push(role)
    counts[sample.polarity === 'pos' ? 'pos' : 'neg'][role] = (counts[sample.polarity === 'pos' ? 'pos' : 'neg'][role] || 0) + 1
  }
  return {
    animationDuration: 400,
    grid: baseGrid({ top: 30, bottom: 30, left: 44, right: 16 }),
    legend: { top: 0, right: 0, itemWidth: 9, itemHeight: 9, textStyle: { color: chartTheme.inkSoft, fontSize: 9 } },
    tooltip: tooltip({ trigger: 'axis', axisPointer: { type: 'shadow' } }),
    xAxis: categoryAxis({ data: roles }),
    yAxis: valueAxis({ name: 'samples', nameTextStyle: { color: chartTheme.muted, fontSize: 9 }, minInterval: 1 }),
    series: [
      { name: 'neg', type: 'bar', stack: 'samples', barMaxWidth: 30, itemStyle: { color: chartTheme.teal }, data: roles.map((role) => counts.neg[role] || 0), label: { show: true, position: 'inside', color: '#fff', fontSize: 8.5, formatter: (params) => params.value || '' } },
      { name: 'pos', type: 'bar', stack: 'samples', barMaxWidth: 30, itemStyle: { color: chartTheme.orange }, data: roles.map((role) => counts.pos[role] || 0), label: { show: true, position: 'inside', color: '#fff', fontSize: 8.5, formatter: (params) => params.value || '' } },
    ],
  }
})

const designSequenceOption = computed(() => {
  if (!props.samples.length) return null
  const withOrder = props.samples.filter((sample) => Number(sample.injection_order) > 0)
  if (withOrder.length) {
    const ordered = [...withOrder].sort((a, b) => Number(a.injection_order) - Number(b.injection_order))
    const batches = [...new Set(ordered.map((sample) => sample.batch || 'Unassigned'))]
    const palette = [chartTheme.teal, chartTheme.orange, chartTheme.sky, chartTheme.violet, chartTheme.green, chartTheme.golden]
    const colorMap = Object.fromEntries(batches.map((batch, index) => [batch, palette[index % palette.length]]))
    return {
      animationDuration: 400,
      grid: baseGrid({ top: 10, bottom: 28, left: 132, right: 50 }),
      tooltip: tooltip({
        trigger: 'axis',
        axisPointer: { type: 'shadow' },
        formatter: (params) => {
          const row = ordered[params?.[0]?.dataIndex]
          return row ? `${row.sample_id} · injection #${row.injection_order}<br/>batch ${row.batch || 'unassigned'} · ${row.role}/${row.polarity}` : ''
        },
      }),
      xAxis: valueAxis({ name: 'injection order', nameTextStyle: { color: chartTheme.muted, fontSize: 9 }, minInterval: 1 }),
      yAxis: categoryAxis({ data: ordered.map((sample) => sample.sample_id), inverse: true, axisLabel: { color: chartTheme.inkSoft, fontSize: 9, width: 122, overflow: 'truncate' } }),
      series: [{
        name: 'Injection order',
        type: 'bar',
        barMaxWidth: 16,
        data: ordered.map((sample) => ({ value: Number(sample.injection_order), itemStyle: { color: colorMap[sample.batch || 'Unassigned'], borderRadius: [0, 3, 3, 0] } })),
        label: { show: true, position: 'right', color: chartTheme.muted, fontSize: 8.5, formatter: (params) => `#${params.value}` },
      }],
    }
  }
  const palette = [chartTheme.teal, chartTheme.orange, chartTheme.sky, chartTheme.violet, chartTheme.green, chartTheme.golden]
  const rows = [...props.samples].map((sample) => ({ id: sample.sample_id, mb: Number(sample.bytes || 0) / (1024 * 1024), role: sample.role })).sort((a, b) => b.mb - a.mb)
  const roleColor = (role) => ({ qc: chartTheme.teal, blank: chartTheme.slate, label: chartTheme.orange, mock: chartTheme.sky })[role] || chartTheme.violet
  return {
    animationDuration: 400,
    grid: baseGrid({ top: 10, bottom: 28, left: 132, right: 56 }),
    tooltip: tooltip({ trigger: 'axis', axisPointer: { type: 'shadow' }, formatter: (params) => `${rows[params?.[0]?.dataIndex]?.id}<br/>${rows[params?.[0]?.dataIndex]?.mb.toFixed(2)} MB · role ${rows[params?.[0]?.dataIndex]?.role}` }),
    xAxis: valueAxis({ name: 'file size (MB)', nameTextStyle: { color: chartTheme.muted, fontSize: 9 } }),
    yAxis: categoryAxis({ data: rows.map((row) => row.id), inverse: true, axisLabel: { color: chartTheme.inkSoft, fontSize: 9, width: 122, overflow: 'truncate' } }),
    series: [{ name: 'File size', type: 'bar', barMaxWidth: 16, data: rows.map((row, index) => ({ value: Number(row.mb.toFixed(2)), itemStyle: { color: roleColor(row.role) || palette[index % palette.length], borderRadius: [0, 3, 3, 0] } })), label: { show: true, position: 'right', color: chartTheme.muted, fontSize: 8.5, formatter: (params) => `${params.value} MB` } }],
  }
})

const pendingBytes = computed(() => pendingFiles.value.reduce((sum, file) => sum + (file.size || 0), 0))
const uploadStats = computed(() => ({
  total: uploadItems.value.length,
  done: uploadItems.value.filter((item) => item.status === 'done').length,
  failed: uploadItems.value.filter((item) => item.status === 'error').length,
  active: uploadItems.value.filter((item) => item.status === 'uploading').length,
  queued: uploadItems.value.filter((item) => item.status === 'queued').length,
}))
const uploadProgress = computed(() => {
  if (!uploadStats.value.total) return 0
  return Math.round(((uploadStats.value.done + uploadStats.value.failed) / uploadStats.value.total) * 100)
})
const hasFailedUploads = computed(() => uploadStats.value.failed > 0)

function clearMessages() {
  error.value = ''
  notice.value = ''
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
  return Number.isNaN(date.getTime()) ? value : date.toLocaleString()
}

function stepStatusLabel(status) {
  return String(status || 'unknown').replace(/_/g, ' ')
}

function addFiles(fileList) {
  clearMessages()
  const existingIds = new Set(props.samples.map((sample) => sample.sample_id.toLowerCase()))
  const known = new Set(pendingFiles.value.map((file) => file.name.toLowerCase()))
  const accepted = []
  const skipped = []
  for (const file of Array.from(fileList || [])) {
    if (!/\.mzml$/i.test(file.name)) {
      skipped.push(`${file.name} (not .mzML)`)
      continue
    }
    const stem = sampleStem(file.name)
    if (!stem) {
      skipped.push(`${file.name} (empty sample name)`)
      continue
    }
    if (existingIds.has(stem.toLowerCase())) {
      skipped.push(`${file.name} (sample "${stem}" already exists)`)
      continue
    }
    if (known.has(file.name.toLowerCase())) continue
    known.add(file.name.toLowerCase())
    accepted.push(file)
  }
  if (accepted.length) {
    pendingFiles.value = [...pendingFiles.value, ...accepted]
  }
  if (skipped.length) {
    const preview = skipped.slice(0, 4).join(', ')
    error.value = `Skipped ${skipped.length} file${skipped.length === 1 ? '' : 's'}: ${preview}${skipped.length > 4 ? ', …' : ''}`
  }
}

function onFileInput(event) {
  addFiles(event.target.files)
  if (fileInput.value) fileInput.value.value = ''
}

function onDrop(event) {
  dragActive.value = false
  addFiles(event.dataTransfer?.files)
}

function clearPending() {
  if (uploading.value) return
  pendingFiles.value = []
  clearMessages()
}

function dismissUploadItems() {
  if (uploading.value) return
  uploadItems.value = []
}

async function uploadOne(item) {
  item.status = 'uploading'
  item.error = ''
  const stem = sampleStem(item.file.name)
  const role = inferRoleFromFilename(item.file.name)
  const polarity = inferPolarityFromFilename(item.file.name)
  try {
    const sample = await api.uploadSample(props.project.id, item.file, {
      sample_id: stem,
      role,
      polarity,
      normalized_id: stem,
    })
    item.sampleId = sample.sample_id
    item.role = sample.role
    item.polarity = sample.polarity
    item.status = 'done'
    uploadedThisSession.add(sample.sample_id)
  } catch (err) {
    item.status = 'error'
    item.error = String(err?.message || err)
  }
}

async function runQueue(queue) {
  if (!props.project || !queue.length) return
  uploading.value = true
  clearMessages()
  const snapshot = [...queue]
  let cursor = 0
  const worker = async () => {
    while (cursor < snapshot.length) {
      const item = snapshot[cursor]
      cursor++
      await uploadOne(item)
    }
  }
  await Promise.all([worker(), worker()])
  uploading.value = false
  const stats = uploadStats.value
  emit('refresh')
  if (uploadedThisSession.size) {
    try {
      const latest = await api.listSamples(props.project.id)
      const all = latest.samples || []
      const highlights = [...uploadedThisSession]
      const present = new Set(all.map((sample) => sample.sample_id))
      if (highlights.some((id) => present.has(id))) {
        wizardSamples.value = all
        wizardHighlight.value = highlights.filter((id) => present.has(id))
        wizardMode.value = 'upload'
        wizardKey.value++
        wizardOpen.value = true
      }
    } catch {
      emit('refresh')
    }
  }
  if (stats.failed) {
    error.value = `${stats.failed} of ${stats.total} file${stats.total === 1 ? '' : 's'} failed to upload. Review the errors below and retry failed files.`
  }
  if (stats.done) {
    notice.value = `${stats.done} mzML file${stats.done === 1 ? '' : 's'} uploaded. Complete sample information in the wizard.`
  }
}

async function startUpload() {
  if (!props.project || !pendingFiles.value.length || uploading.value) return
  clearMessages()
  uploadItems.value = pendingFiles.value.map((file) => ({
    id: `${file.name}-${file.size}-${file.lastModified || 0}`,
    file,
    name: file.name,
    size: file.size,
    status: 'queued',
    error: '',
    sampleId: '',
  }))
  pendingFiles.value = []
  await runQueue(uploadItems.value)
}

async function retryFailed() {
  if (uploading.value) return
  const failed = uploadItems.value.filter((item) => item.status === 'error')
  if (!failed.length) return
  error.value = ''
  for (const item of failed) {
    item.status = 'queued'
    item.error = ''
  }
  await runQueue(failed)
}

async function openEditWizard() {
  clearMessages()
  try {
    const latest = await api.listSamples(props.project.id)
    wizardSamples.value = latest.samples || []
    wizardHighlight.value = []
    wizardMode.value = 'edit'
    wizardKey.value++
    wizardOpen.value = true
  } catch (err) {
    error.value = String(err?.message || err)
  }
}

function onWizardSaved(result) {
  wizardOpen.value = false
  notice.value = `Sample information saved for ${result?.count ?? 0} sample${result?.count === 1 ? '' : 's'}.`
  emit('refresh')
}

function onWizardClose() {
  wizardOpen.value = false
}

async function setReference(sample) {
  clearMessages()
  if (!props.project || sample.role === 'blank') return
  busy.value = 'reference'
  try {
    await api.updateProject(props.project.id, { reference_sample: sample.sample_id })
    notice.value = `Reference sample set to ${sample.sample_id}.`
    emit('refresh')
  } catch (err) {
    error.value = String(err?.message || err)
  } finally {
    busy.value = ''
  }
}

async function removeSample(sample) {
  if (typeof window !== 'undefined' && !window.confirm(`Remove sample "${sample.sample_id}" and its managed mzML copy?`)) return
  clearMessages()
  busy.value = `delete:${sample.sample_id}`
  try {
    await api.deleteSample(props.project.id, sample.sample_id)
    notice.value = `Removed ${sample.sample_id}.`
    emit('refresh')
  } catch (err) {
    error.value = String(err?.message || err)
  } finally {
    busy.value = ''
  }
}

watch(
  () => props.project?.id,
  () => {
    clearMessages()
    pendingFiles.value = []
    uploadItems.value = []
    uploadedThisSession.clear()
    wizardOpen.value = false
    dragActive.value = false
  },
)
</script>

<template>
  <div class="design-step">
    <div v-if="!project" class="wb-empty">
      <PhWarningCircle :size="22" weight="bold" aria-hidden="true" />
      <strong>No project selected.</strong>
      <p>Select or create a project in the sidebar to import mzML samples and configure the experimental design.</p>
    </div>
    <template v-else>
      <p v-if="error" class="wb-error" role="alert">
        <PhWarningCircle :size="15" weight="fill" aria-hidden="true" /> {{ error }}
      </p>
      <p v-if="notice" class="wb-notice" role="status">
        <PhCheckCircle :size="15" weight="fill" aria-hidden="true" /> {{ notice }}
      </p>

      <section class="wb-panel" aria-labelledby="wb-design-samples-title">
        <header class="wb-panel-head">
          <div>
            <h3 id="wb-design-samples-title">Experimental design &amp; samples</h3>
            <p>
              {{ project.name }} · {{ samples.length }} sample{{ samples.length === 1 ? '' : 's' }}
              ({{ sampleCounts.neg || 0 }} neg / {{ sampleCounts.pos || 0 }} pos)
              · reference <strong>{{ reference || 'auto' }}</strong>
            </p>
          </div>
          <div class="panel-actions">
            <button class="btn btn-soft" type="button" :disabled="Boolean(busy) || !samples.length" @click="openEditWizard">
              <PhPencilSimple :size="13" weight="bold" aria-hidden="true" /> Edit sample information
            </button>
            <button class="btn btn-soft" type="button" :disabled="Boolean(busy) || uploading" @click="emit('refresh')">
              <PhArrowClockwise :size="13" weight="bold" aria-hidden="true" /> Refresh project
            </button>
          </div>
        </header>

        <div
          class="upload-zone"
          :class="{ 'is-dragging': dragActive, 'is-disabled': uploading }"
          @dragenter.prevent="dragActive = true"
          @dragover.prevent="dragActive = true"
          @dragleave.prevent="dragActive = false"
          @drop.prevent="onDrop"
        >
          <div class="upload-icon"><PhUploadSimple :size="24" weight="bold" aria-hidden="true" /></div>
          <div class="upload-copy">
            <strong>Drop mzML files here, or choose multiple files at once</strong>
            <p>
              Select all samples for this project in one dialog (e.g. 100 files). Files upload in the background;
              after upload, the <em>Set sample information</em> wizard opens to assign roles, polarity, batch,
              injection order and custom fields — or import a sample_info CSV/TSV table.
            </p>
          </div>
          <div class="upload-actions">
            <button class="btn btn-primary" type="button" :disabled="uploading" @click="fileInput?.click()">
              <PhUploadSimple :size="14" weight="bold" aria-hidden="true" /> Choose mzML files
            </button>
            <input
              ref="fileInput"
              class="upload-input"
              type="file"
              accept=".mzML,.mzml"
              multiple
              :disabled="uploading"
              aria-label="Choose mzML files"
              @change="onFileInput"
            />
          </div>
        </div>

        <div v-if="pendingFiles.length" class="pending-box">
          <div class="pending-head">
            <strong>{{ pendingFiles.length }} file{{ pendingFiles.length === 1 ? '' : 's' }} selected · {{ fmtBytes(pendingBytes) }}</strong>
            <span class="pending-hint">Sample IDs and preliminary roles/polarity are inferred from filenames; review them in the wizard.</span>
          </div>
          <ul class="pending-list">
            <li v-for="file in pendingFiles" :key="file.name">
              <span class="mono pending-name">{{ file.name }}</span>
              <span class="pending-size">{{ fmtBytes(file.size) }}</span>
              <button class="icon-x" type="button" :disabled="uploading" :aria-label="`Remove ${file.name}`" @click="pendingFiles = pendingFiles.filter((entry) => entry.name !== file.name)">
                <PhX :size="12" weight="bold" aria-hidden="true" />
              </button>
            </li>
          </ul>
          <div class="pending-actions">
            <button class="btn btn-primary" type="button" :disabled="uploading || !pendingFiles.length" @click="startUpload">
              <PhUploadSimple :size="14" weight="bold" aria-hidden="true" />
              {{ uploading ? 'Uploading…' : `Upload ${pendingFiles.length} mzML file${pendingFiles.length === 1 ? '' : 's'}` }}
            </button>
            <button class="btn btn-soft" type="button" :disabled="uploading" @click="clearPending">Clear selection</button>
          </div>
        </div>

        <div v-if="uploadItems.length" class="upload-progress-box" aria-live="polite">
          <div class="progress-head">
            <strong>
              <template v-if="uploading">Uploading {{ uploadStats.done + uploadStats.failed }} / {{ uploadStats.total }} · {{ uploadStats.active }} active, {{ uploadStats.queued }} queued</template>
              <template v-else>Upload finished · {{ uploadStats.done }} succeeded{{ uploadStats.failed ? `, ${uploadStats.failed} failed` : '' }}</template>
            </strong>
            <div class="progress-actions">
              <button v-if="hasFailedUploads && !uploading" class="btn btn-soft" type="button" @click="retryFailed">Retry failed</button>
              <button v-if="!uploading" class="btn btn-soft" type="button" @click="dismissUploadItems">Dismiss</button>
            </div>
          </div>
          <div class="progress-track" role="progressbar" :aria-valuenow="uploadProgress" aria-valuemin="0" aria-valuemax="100" aria-label="Sample upload progress">
            <span :style="{ width: uploadProgress + '%' }" :class="{ 'has-failures': hasFailedUploads }"></span>
          </div>
          <ul class="upload-items">
            <li v-for="item in uploadItems" :key="item.id" :class="'is-' + item.status">
              <span class="status-text">{{ item.status === 'queued' ? 'Queued' : item.status === 'uploading' ? 'Uploading…' : item.status === 'done' ? 'Uploaded' : 'Failed' }}</span>
              <span class="mono upload-name">{{ item.name }}</span>
              <span v-if="item.error" class="upload-error">{{ item.error }}</span>
              <span v-else-if="item.status === 'done' && item.sampleId" class="upload-meta">{{ item.sampleId }} · inferred {{ item.role }} / {{ item.polarity }}</span>
            </li>
          </ul>
        </div>

        <div class="table-toolbar">
          <h4>Project samples</h4>
          <span class="toolbar-hint">Injection order and batch are stored with each sample and snapshotted into every new gated analysis design lock.</span>
        </div>
        <div class="table-scroll">
          <table class="wb-table">
            <thead>
              <tr>
                <th scope="col">Sample</th>
                <th scope="col">Role</th>
                <th scope="col">Polarity</th>
                <th scope="col">Group</th>
                <th scope="col">Batch</th>
                <th scope="col">Injection</th>
                <th scope="col">Normalized</th>
                <th v-for="column in customColumns" :key="column" scope="col">{{ column }}</th>
                <th scope="col">Size</th>
                <th scope="col">Reference</th>
                <th scope="col">Actions</th>
              </tr>
            </thead>
            <tbody v-if="samples.length">
              <tr v-for="sample in samples" :key="sample.sample_id">
                <td><strong class="mono">{{ sample.sample_id }}</strong></td>
                <td><span class="role-pill">{{ sample.role }}</span></td>
                <td><span class="pill">{{ sample.polarity }}</span></td>
                <td>{{ sample.group || '—' }}</td>
                <td>{{ sample.batch || '—' }}</td>
                <td><span class="mono">{{ sample.injection_order || '—' }}</span></td>
                <td><span class="mono">{{ sample.normalized_id }}</span></td>
                <td v-for="column in customColumns" :key="column">{{ sample.metadata?.[column] || '—' }}</td>
                <td><span class="mono">{{ fmtBytes(sample.bytes) }}</span></td>
                <td>
                  <span v-if="reference === sample.sample_id" class="pill tone-ok">reference</span>
                  <span v-else-if="sample.role === 'blank'" class="muted">blank</span>
                  <button
                    v-else
                    class="link-btn"
                    type="button"
                    :disabled="Boolean(busy)"
                    @click="setReference(sample)"
                  >Set reference</button>
                </td>
                <td>
                  <button class="icon-btn" type="button" :disabled="Boolean(busy)" :aria-label="`Remove ${sample.sample_id}`" @click="removeSample(sample)">
                    <PhTrash :size="13" weight="bold" aria-hidden="true" />
                  </button>
                </td>
              </tr>
            </tbody>
          </table>
          <p v-if="!samples.length" class="table-empty">No samples yet. Select multiple mzML files above; after upload the sample-information wizard opens automatically.</p>
        </div>
        <div v-if="samples.length" class="design-chart-grid">
          <ChartCard
            v-if="designRoleOption"
            title="Sample design"
            subtitle="Project samples by role and polarity · review before creating a gated analysis."
            :option="designRoleOption"
            height="250px"
            :zoomable="false"
            chart-aria-label="Sample design role and polarity counts"
          />
          <ChartCard
            v-if="designSequenceOption"
            title="Batch & injection sequence"
            subtitle="Injection order and batch when recorded; otherwise sample file size by role as a data-depth indicator."
            :option="designSequenceOption"
            height="250px"
            :zoomable="false"
            chart-aria-label="Sample injection order or file size chart"
          />
        </div>
        <p class="wb-hint">
          Consensus requires at least two non-blank samples per active polarity. Blank samples are excluded from consensus.
          A gated analysis snapshots samples, injection order, batch and custom fields into its immutable design lock when created.
        </p>
      </section>

      <section class="wb-panel" aria-labelledby="wb-design-runs-title">
        <header class="wb-panel-head">
          <div>
            <h3 id="wb-design-runs-title">Gated analyses</h3>
            <p>Seven-step, human-approved analyses created for this project.</p>
          </div>
        </header>
        <div v-if="!gatedRuns.length" class="wb-empty wb-empty--small">
          <strong>No gated analysis yet.</strong>
          <p>Configure polarity, reference sample, workers and threads in the sidebar, then click <em>Create gated analysis</em>.</p>
        </div>
        <div v-else class="run-cards">
          <button
            v-for="entry in gatedRuns"
            :key="entry.id"
            type="button"
            class="run-card"
            :class="{ 'is-active': workflowRun?.id === entry.id }"
            @click="emit('select-run', entry.id)"
          >
            <span class="mono run-id">{{ entry.id }}</span>
            <span class="pill" :class="entry.status === 'succeeded' ? 'tone-ok' : entry.status === 'failed' ? 'tone-bad' : entry.status === 'stale' ? 'tone-warn' : 'tone-muted'">
              {{ stepStatusLabel(entry.status) }}
            </span>
            <span class="run-meta">{{ entry.config?.polarity || 'both' }} · ref {{ entry.reference_sample || 'auto' }} · {{ fmtTime(entry.created_at) }}</span>
          </button>
        </div>
      </section>

      <section v-if="workflow && workflowRun" class="wb-panel design-lock-panel" aria-labelledby="wb-design-lock-title">
        <header class="wb-panel-head">
          <div>
            <h3 id="wb-design-lock-title">Active analysis · design lock</h3>
            <p>Run <span class="mono">{{ workflow.run_id }}</span> · revision {{ workflow.revision }} · design state <strong>{{ stepStatusLabel(designStep?.state) }}</strong></p>
          </div>
        </header>
        <dl class="meta-grid">
          <div><dt>Run status</dt><dd><span class="mono">{{ stepStatusLabel(workflow.status) }}</span></dd></div>
          <div><dt>Design lock hash</dt><dd class="mono">{{ designStep?.output_hash || '—' }}</dd></div>
          <div><dt>Design lock file</dt><dd class="mono">{{ designStep?.artifacts?.[0] || '—' }}</dd></div>
          <div><dt>Approved by</dt><dd>{{ designStep?.reviewer || '—' }}{{ designStep?.reviewed_at ? ` · ${fmtTime(designStep.reviewed_at)}` : '' }}</dd></div>
        </dl>
        <p v-if="designStep?.state === 'review_required'" class="wb-hint">
          Review the samples, roles, reference and polarity above. Use <strong>Approve &amp; continue</strong> in the
          main panel to unlock Step 2, or request a revision with a note.
        </p>
        <p v-if="designStep?.state === 'approved'" class="wb-hint">
          Design approved. The design lock hash is stored in the workflow audit; changes to samples require a new
          gated analysis.
        </p>
      </section>

      <SampleInfoWizard
        v-if="wizardOpen && project"
        :key="wizardKey"
        :project="project"
        :samples="wizardSamples"
        :highlight-ids="wizardHighlight"
        :mode="wizardMode"
        @close="onWizardClose"
        @saved="onWizardSaved"
      />
    </template>
  </div>
</template>

<style scoped>
.design-step { display: flex; flex-direction: column; gap: 12px; min-width: 0; }
.wb-panel { padding: 13px; border: 1px solid var(--line); border-radius: 10px; background: var(--surface); min-width: 0; }
.wb-panel-head { display: flex; align-items: flex-start; justify-content: space-between; gap: 10px; flex-wrap: wrap; }
.wb-panel-head h3 { color: var(--ink-strong); font-size: 13px; font-weight: 650; }
.wb-panel-head p { margin-top: 2px; color: var(--muted); font-size: 10.5px; line-height: 1.45; }
.wb-panel-head .btn { min-height: 28px; font-size: 10px; }
.panel-actions { display: flex; flex-wrap: wrap; gap: 6px; }
.wb-error, .wb-notice { display: flex; align-items: flex-start; gap: 6px; padding: 7px 9px; border-radius: 7px; font-size: 11px; line-height: 1.45; }
.wb-error { border: 1px solid #fecaca; background: var(--danger-soft); color: var(--danger); }
.wb-notice { border: 1px solid #bbf7d0; background: var(--success-soft); color: var(--success); }
.wb-empty { display: flex; flex-direction: column; align-items: center; gap: 5px; padding: 30px 14px; border: 1px dashed var(--line-strong); border-radius: 10px; color: var(--muted); font-size: 11px; text-align: center; background: var(--surface); }
.wb-empty--small { padding: 16px 12px; align-items: flex-start; text-align: left; }
.wb-empty strong { color: var(--ink-soft); }
.wb-empty p { margin: 0; line-height: 1.5; }

.upload-zone { display: flex; align-items: center; gap: 12px; margin-top: 11px; padding: 14px; border: 1.5px dashed var(--line-strong); border-radius: 10px; background: var(--surface-muted); transition: border-color 140ms ease, background-color 140ms ease; }
.upload-zone.is-dragging { border-color: var(--color-secondary); background: #eff6ff; }
.upload-zone.is-disabled { opacity: 0.72; }
.upload-icon { display: flex; align-items: center; justify-content: center; flex: none; width: 44px; height: 44px; border-radius: 10px; background: #e0ecff; color: var(--color-primary); }
.upload-copy { flex: 1 1 auto; min-width: 0; }
.upload-copy strong { display: block; color: var(--ink-strong); font-size: 12px; font-weight: 680; }
.upload-copy p { max-width: 82ch; margin-top: 3px; color: var(--muted); font-size: 10.5px; line-height: 1.5; }
.upload-actions { flex: none; }
.upload-actions .btn { min-height: 34px; font-size: 11px; }
.upload-input { position: absolute; width: 1px; height: 1px; overflow: hidden; opacity: 0; pointer-events: none; }

.pending-box, .upload-progress-box { margin-top: 10px; padding: 10px; border: 1px solid var(--line); border-radius: 9px; background: var(--surface); }
.pending-head, .progress-head { display: flex; align-items: center; justify-content: space-between; gap: 8px; flex-wrap: wrap; }
.pending-head strong, .progress-head strong { color: var(--ink-strong); font-size: 10.5px; }
.pending-hint { color: var(--faint); font-size: 9.5px; }
.pending-list, .upload-items { margin: 7px 0 0; padding: 0; list-style: none; max-height: 150px; overflow: auto; border: 1px solid var(--line); border-radius: 7px; }
.pending-list li { display: flex; align-items: center; gap: 8px; padding: 5px 7px; border-bottom: 1px solid var(--line); font-size: 10px; }
.pending-list li:last-child, .upload-items li:last-child { border-bottom: 0; }
.pending-name { flex: 1 1 auto; min-width: 0; overflow: hidden; color: var(--ink-soft); text-overflow: ellipsis; white-space: nowrap; }
.pending-size { flex: none; color: var(--faint); font-size: 9px; }
.icon-x { display: inline-flex; align-items: center; justify-content: center; flex: none; width: 20px; height: 20px; padding: 0; border: 0; border-radius: 4px; background: transparent; color: var(--faint); cursor: pointer; }
.icon-x:hover:not(:disabled) { background: var(--danger-soft); color: var(--danger); }
.pending-actions { display: flex; flex-wrap: wrap; gap: 7px; margin-top: 8px; }
.pending-actions .btn { min-height: 30px; font-size: 10.5px; }
.progress-actions { display: flex; gap: 6px; }
.progress-actions .btn { min-height: 25px; font-size: 9.5px; }
.progress-track { height: 7px; margin-top: 8px; overflow: hidden; border-radius: 999px; background: var(--surface-sunken); }
.progress-track span { display: block; height: 100%; border-radius: inherit; background: var(--color-secondary); transition: width 160ms ease; }
.progress-track span.has-failures { background: var(--warning); }
.upload-items li { display: flex; align-items: center; gap: 7px; flex-wrap: wrap; padding: 4px 7px; border-bottom: 1px solid var(--line); font-size: 10px; }
.status-text { flex: none; width: 68px; color: var(--muted); font-size: 9px; font-weight: 650; text-transform: uppercase; letter-spacing: 0.03em; }
.upload-items li.is-done .status-text { color: var(--success); }
.upload-items li.is-error .status-text { color: var(--danger); }
.upload-items li.is-uploading .status-text { color: var(--color-secondary); }
.upload-name { flex: 1 1 160px; min-width: 0; overflow: hidden; color: var(--ink-soft); text-overflow: ellipsis; white-space: nowrap; }
.upload-meta { color: var(--faint); font-size: 9px; }
.upload-error { color: var(--danger); font-size: 9px; }

.table-toolbar { display: flex; align-items: baseline; justify-content: space-between; gap: 10px; flex-wrap: wrap; margin-top: 13px; }
.table-toolbar h4 { color: var(--ink-strong); font-size: 11px; font-weight: 680; }
.toolbar-hint { color: var(--faint); font-size: 9.5px; line-height: 1.4; }
.table-scroll { margin-top: 8px; overflow: auto; border: 1px solid var(--line); border-radius: 8px; background: var(--surface); }
.wb-table { width: 100%; min-width: 860px; border-collapse: collapse; font-size: 10.5px; }
.wb-table th { padding: 6px 7px; border-bottom: 1px solid var(--line); background: var(--surface-muted); color: var(--muted); font-family: var(--font-mono); font-size: 8.5px; letter-spacing: 0.04em; text-align: left; text-transform: uppercase; white-space: nowrap; }
.wb-table td { padding: 6px 7px; border-bottom: 1px solid var(--line); color: var(--ink-soft); white-space: nowrap; }
.wb-table tbody tr:last-child td { border-bottom: 0; }
.pill, .role-pill { display: inline-flex; align-items: center; padding: 2px 6px; border-radius: 999px; background: var(--surface-sunken); color: var(--muted); font-family: var(--font-mono); font-size: 9px; font-weight: 600; line-height: 1.4; white-space: nowrap; }
.role-pill { background: #eef2ff; color: #3730a3; }
.pill.tone-ok { background: var(--success-soft); color: var(--success); }
.muted { color: var(--faint); }
.link-btn { padding: 0; border: 0; background: none; color: var(--color-secondary); font-size: 10px; font-weight: 600; cursor: pointer; text-decoration: underline; }
.link-btn:disabled { opacity: 0.5; cursor: wait; }
.icon-btn { display: inline-flex; align-items: center; justify-content: center; width: 24px; height: 24px; border: 1px solid var(--line); border-radius: 6px; background: var(--surface); color: var(--muted); cursor: pointer; }
.icon-btn:hover:not(:disabled) { border-color: #fca5a5; color: var(--danger); }
.icon-btn:disabled { opacity: 0.5; cursor: wait; }
.table-empty { padding: 18px 12px; color: var(--muted); font-size: 11px; text-align: center; }
.wb-hint { margin-top: 8px; color: var(--faint); font-size: 10px; line-height: 1.5; }
.design-chart-grid { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 10px; margin-top: 12px; align-items: start; }
.run-cards { display: flex; flex-wrap: wrap; gap: 8px; margin-top: 10px; }
.run-card { display: flex; flex-direction: column; align-items: flex-start; gap: 3px; padding: 8px 9px; border: 1px solid var(--line); border-radius: 8px; background: var(--surface-muted); text-align: left; cursor: pointer; }
.run-card:hover { border-color: var(--color-secondary); background: var(--teal-wash, #eff6ff); }
.run-card.is-active { border-color: var(--color-secondary); box-shadow: 0 0 0 2px rgba(37, 99, 235, 0.12); }
.run-id { color: var(--ink-soft); font-size: 9.5px; }
.run-meta { color: var(--faint); font-size: 9.5px; }
.meta-grid { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 7px; margin: 10px 0 0; }
.meta-grid > div { min-width: 0; padding: 7px 8px; border: 1px solid var(--line); border-radius: 7px; background: var(--surface-muted); }
.meta-grid dt { color: var(--faint); font-size: 8.5px; font-weight: 600; letter-spacing: 0.04em; text-transform: uppercase; }
.meta-grid dd { margin: 2px 0 0; color: var(--ink-soft); font-size: 10px; line-height: 1.45; overflow-wrap: anywhere; }
.meta-grid dd.mono { font-size: 9.5px; }
@media (max-width: 1000px) { .upload-zone { flex-wrap: wrap; } .upload-actions { width: 100%; } .upload-actions .btn { width: 100%; justify-content: center; } }
@media (max-width: 900px) { .design-chart-grid { grid-template-columns: minmax(0, 1fr); } }
@media (max-width: 620px) { .meta-grid { grid-template-columns: minmax(0, 1fr); } .panel-actions { width: 100%; } .panel-actions .btn { flex: 1 1 auto; justify-content: center; } }
</style>
