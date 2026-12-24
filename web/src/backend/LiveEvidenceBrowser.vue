<script setup>
import { computed, onMounted, ref, watch } from 'vue'
import { PhArrowClockwise, PhFileCsv, PhWarningCircle } from '@phosphor-icons/vue'
import { api } from '../api'

const props = defineProps({
  run: { type: Object, default: null },
  jobs: { type: Array, default: () => [] },
})

const PAGE = 50

const inventory = ref([])
const inventoryLoading = ref(false)
const inventoryError = ref('')

const assignmentFiles = computed(() =>
  inventory.value.filter((entry) => /\.assignments\.(csv|tsv|parquet)$/i.test(entry.path)),
)
const parquetFiles = computed(() => inventory.value.filter((entry) => /\.parquet$/i.test(entry.path)))

const selectedAssignment = ref('')
const assignmentFilter = ref('')
const assignmentOffset = ref(0)
const assignmentData = ref(null)
const assignmentLoading = ref(false)
const assignmentError = ref('')

const selectedParquet = ref('')
const parquetOffset = ref(0)
const parquetData = ref(null)
const parquetLoading = ref(false)
const parquetError = ref('')

const QUALITY_OPTIONS = [
  { value: '', label: 'All qualities' },
  { value: 'unique', label: 'unique' },
  { value: 'shared_best_owner', label: 'shared_best_owner' },
  { value: 'shared_non_owner', label: 'shared_non_owner' },
  { value: 'ambiguous', label: 'ambiguous' },
  { value: 'no_feature', label: 'no_feature' },
  { value: 'no_precursor', label: 'no_precursor' },
]

const PREFERRED_ASSIGNMENT_COLUMNS = [
  'ms2_id',
  'ms2_scan_index',
  'ms2_rt_seconds',
  'precursor_mz',
  'precursor_charge',
  'precursor_source',
  'feature_id',
  'feature_mz',
  'feature_rt_seconds',
  'mz_error_ppm',
  'rt_error_seconds',
  'candidate_rank',
  'candidate_count',
  'best_owner',
  'assignment_quality',
  'charge_match',
]

const assignmentColumns = computed(() => {
  const columns = assignmentData.value?.columns || []
  const preferred = PREFERRED_ASSIGNMENT_COLUMNS.filter((col) => columns.includes(col))
  return preferred.length ? preferred : columns
})

const assignmentTotal = computed(() => assignmentData.value?.total || 0)
const assignmentHasPrev = computed(() => assignmentOffset.value > 0)
const assignmentHasNext = computed(
  () => assignmentOffset.value + (assignmentData.value?.rows?.length || 0) < assignmentTotal.value,
)

const parquetTotal = computed(() => parquetData.value?.total || 0)
const parquetHasPrev = computed(() => parquetOffset.value > 0)
const parquetHasNext = computed(
  () => parquetOffset.value + (parquetData.value?.rows?.length || 0) < parquetTotal.value,
)

const runStatus = computed(() => props.run?.status || '')
const jobSignature = computed(() => (props.jobs || []).map((job) => `${job.id}:${job.status}`).join('|'))

function findEntry(path) {
  return inventory.value.find((entry) => entry.path === path) || null
}

function pickAssignment() {
  const files = assignmentFiles.value
  if (!files.length) {
    selectedAssignment.value = ''
    assignmentData.value = null
    return
  }
  if (files.some((entry) => entry.path === selectedAssignment.value)) return
  const csv = files.find((entry) => /\.(csv|tsv)$/i.test(entry.path)) || files[0]
  selectedAssignment.value = csv.path
  assignmentFilter.value = ''
  assignmentOffset.value = 0
}

function pickParquet() {
  const files = parquetFiles.value
  if (!files.length) {
    selectedParquet.value = ''
    parquetData.value = null
    return
  }
  if (files.some((entry) => entry.path === selectedParquet.value)) return
  selectedParquet.value = files[0].path
  parquetOffset.value = 0
}

async function loadInventory() {
  if (!props.run) return
  inventoryLoading.value = true
  inventoryError.value = ''
  try {
    const jobs = props.jobs || []
    const chunks = await Promise.all(
      jobs.map(async (job) => {
        if (job.status === 'queued' || job.status === 'running') return []
        try {
          const data = await api.tables(job.id)
          return (data.tables || []).map((table) => ({
            ...table,
            jobId: job.id,
            step: job.step || '',
            kind: job.kind || '',
          }))
        } catch {
          return []
        }
      }),
    )
    inventory.value = chunks.flat().sort((a, b) => a.path.localeCompare(b.path))
    pickAssignment()
    pickParquet()
  } catch (err) {
    inventoryError.value = String(err?.message || err)
  } finally {
    inventoryLoading.value = false
  }
}

async function loadAssignmentPage() {
  const entry = findEntry(selectedAssignment.value)
  if (!entry) {
    assignmentData.value = null
    return
  }
  assignmentLoading.value = true
  assignmentError.value = ''
  const activeFilter = assignmentFilter.value || ''
  try {
    assignmentData.value = await api.table(entry.jobId, {
      path: entry.path,
      offset: assignmentOffset.value,
      limit: PAGE,
      filter_col: activeFilter ? 'assignment_quality' : undefined,
      filter_value: activeFilter || undefined,
    })
  } catch (err) {
    assignmentError.value = String(err?.message || err)
    assignmentData.value = null
  } finally {
    assignmentLoading.value = false
  }
}

async function loadParquetPage() {
  const entry = findEntry(selectedParquet.value)
  if (!entry) {
    parquetData.value = null
    return
  }
  parquetLoading.value = true
  parquetError.value = ''
  try {
    parquetData.value = await api.table(entry.jobId, {
      path: entry.path,
      offset: parquetOffset.value,
      limit: PAGE,
    })
  } catch (err) {
    parquetError.value = String(err?.message || err)
    parquetData.value = null
  } finally {
    parquetLoading.value = false
  }
}

function onAssignmentChange(event) {
  selectedAssignment.value = event.target.value
  assignmentFilter.value = ''
  assignmentOffset.value = 0
}

function onAssignmentFilterChange() {
  assignmentOffset.value = 0
}

function onParquetChange(event) {
  selectedParquet.value = event.target.value
  parquetOffset.value = 0
}

function cell(row, column) {
  const columns = assignmentData.value?.columns || []
  const index = columns.indexOf(column)
  return index >= 0 && index < row.length ? row[index] : ''
}

function parquetCell(row, index) {
  return row[index] ?? ''
}

function qualityOf(row) {
  return cell(row, 'assignment_quality')
}

function qualityTone(quality) {
  switch (quality) {
    case 'unique':
      return 'ok'
    case 'shared_best_owner':
      return 'info'
    case 'shared_non_owner':
      return 'warn'
    case 'ambiguous':
      return 'bad'
    case 'no_precursor':
      return 'warn'
    default:
      return 'muted'
  }
}

function rowTone(row) {
  const quality = qualityOf(row)
  if (quality === 'ambiguous') return 'is-ambiguous'
  if (quality === 'shared_non_owner') return 'is-shared'
  return ''
}

function shortPath(path) {
  return String(path || '').split('/').slice(-2).join('/')
}

function formatBytes(value) {
  const n = Number(value) || 0
  if (n < 1024) return `${n} B`
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`
  return `${(n / (1024 * 1024)).toFixed(1)} MB`
}

watch(
  () => props.run?.id,
  () => {
    selectedAssignment.value = ''
    selectedParquet.value = ''
    assignmentData.value = null
    parquetData.value = null
    inventory.value = []
    loadInventory()
  },
)

watch(
  () => [runStatus.value, jobSignature.value],
  () => {
    if (!props.run?.id) return
    // Gated runs keep status "awaiting_review" while individual steps finish, so
    // reload the table inventory whenever the job list changes (not only when
    // the whole legacy run reaches a terminal status).
    loadInventory()
  },
)

watch(
  () => [selectedAssignment.value, assignmentFilter.value, assignmentOffset.value],
  () => {
    if (selectedAssignment.value) loadAssignmentPage()
  },
)

watch(
  () => [selectedParquet.value, parquetOffset.value],
  () => {
    if (selectedParquet.value) loadParquetPage()
  },
)

onMounted(() => {
  if (props.run?.id) loadInventory()
})
</script>

<template>
  <section v-if="run" class="evidence-browser" aria-labelledby="evidence-browser-title">
    <header class="browser-head">
      <div>
        <p class="browser-kicker">Evidence browsers</p>
        <h3 id="evidence-browser-title">MS1–MS2 assignments &amp; Parquet tables</h3>
        <p>
          Assignment rows preserve every MS2 scan with explicit ambiguity flags; Parquet tables are read through the
          backend table API with the same pagination contract as CSV/TSV.
        </p>
      </div>
      <button class="btn btn-soft" type="button" :disabled="inventoryLoading" @click="loadInventory">
        <PhArrowClockwise :size="14" weight="bold" :class="{ spin: inventoryLoading }" aria-hidden="true" />
        Refresh tables
      </button>
    </header>

    <p v-if="inventoryError" class="browser-error" role="alert">
      <PhWarningCircle :size="15" weight="fill" aria-hidden="true" />
      {{ inventoryError }}
    </p>

    <div class="browser-grid">
      <article class="browser-panel" aria-labelledby="assignments-title">
        <header class="browser-panel-head">
          <div>
            <h4 id="assignments-title">MS1–MS2 assignment browser</h4>
            <p>Scan-level associations from the association batch step, incl. ambiguous / shared / no-feature scans.</p>
          </div>
          <PhFileCsv :size="17" weight="bold" aria-hidden="true" />
        </header>

        <div v-if="!assignmentFiles.length" class="browser-empty">
          {{ inventoryLoading ? 'Loading tables…' : 'No assignment tables are available for this run yet (associate step may not have completed).' }}
        </div>
        <template v-else>
          <div class="browser-controls">
            <label class="field">
              <span class="field-label">Assignment table <em>CSV or Parquet</em></span>
              <select class="input" :value="selectedAssignment" @change="onAssignmentChange">
                <option v-for="entry in assignmentFiles" :key="entry.path" :value="entry.path">
                  {{ shortPath(entry.path) }} · {{ formatBytes(entry.bytes) }} · {{ entry.step || entry.kind }}
                </option>
              </select>
            </label>
            <label class="field field-filter">
              <span class="field-label">Quality filter</span>
              <select v-model="assignmentFilter" class="input" @change="onAssignmentFilterChange">
                <option v-for="option in QUALITY_OPTIONS" :key="option.value" :value="option.value">{{ option.label }}</option>
              </select>
            </label>
          </div>

          <p v-if="assignmentError" class="browser-error" role="alert">
            <PhWarningCircle :size="15" weight="fill" aria-hidden="true" />
            {{ assignmentError }}
          </p>
          <div v-else class="table-scroll-wrap" :aria-busy="assignmentLoading">
            <table class="evidence-table is-assignment">
              <thead>
                <tr>
                  <th v-for="col in assignmentColumns" :key="col" scope="col">{{ col }}</th>
                </tr>
              </thead>
              <tbody v-if="assignmentData?.rows?.length">
                <tr v-for="(row, rowIndex) in assignmentData.rows" :key="assignmentOffset + '-' + rowIndex" :class="rowTone(row)">
                  <td v-for="col in assignmentColumns" :key="col">
                    <span v-if="col === 'assignment_quality'" class="quality-pill" :class="'tone-' + qualityTone(cell(row, col))">
                      {{ cell(row, col) || '—' }}
                    </span>
                    <span v-else class="mono cell-value">{{ cell(row, col) || '—' }}</span>
                  </td>
                </tr>
              </tbody>
            </table>
            <p v-if="assignmentLoading && !assignmentData" class="browser-empty">Loading assignment rows…</p>
            <p v-else-if="!assignmentLoading && assignmentData && !assignmentData.rows?.length" class="browser-empty">
              No assignment rows match this filter.
            </p>
          </div>

          <footer class="browser-pager">
            <span class="pager-meta">
              {{ assignmentTotal ? `${assignmentOffset + 1}–${assignmentOffset + (assignmentData?.rows?.length || 0)} of ${assignmentTotal}` : '0 rows' }}
              <template v-if="assignmentLoading"> · loading…</template>
            </span>
            <div class="pager-actions">
              <button class="btn btn-soft pager-btn" type="button" :disabled="!assignmentHasPrev || assignmentLoading" @click="assignmentOffset = Math.max(0, assignmentOffset - 50)">Previous</button>
              <button class="btn btn-soft pager-btn" type="button" :disabled="!assignmentHasNext || assignmentLoading" @click="assignmentOffset += 50">Next</button>
            </div>
          </footer>
          <p class="browser-note">
            Rows are one per MS2 scan or candidate; <code>ambiguous</code> scans have no single owner, and
            <code>shared_best_owner</code>/<code>shared_non_owner</code> keep shared-spectrum provenance instead of
            silently collapsing evidence.
          </p>
        </template>
      </article>

      <article class="browser-panel" aria-labelledby="parquet-title">
        <header class="browser-panel-head">
          <div>
            <h4 id="parquet-title">Parquet browser</h4>
            <p>Any <code>.parquet</code> artifact under this run's job directories, paged through the backend reader.</p>
          </div>
          <PhFileCsv :size="17" weight="bold" aria-hidden="true" />
        </header>

        <div v-if="!parquetFiles.length" class="browser-empty">
          {{ inventoryLoading ? 'Loading tables…' : 'No Parquet tables are available for this run. Enable association Parquet export to write assignments/*.assignments.parquet.' }}
        </div>
        <template v-else>
          <div class="browser-controls">
            <label class="field">
              <span class="field-label">Parquet artifact <em>read via backend</em></span>
              <select class="input" :value="selectedParquet" @change="onParquetChange">
                <option v-for="entry in parquetFiles" :key="entry.path" :value="entry.path">
                  {{ shortPath(entry.path) }} · {{ formatBytes(entry.bytes) }} · {{ entry.step || entry.kind }}
                </option>
              </select>
            </label>
          </div>

          <p v-if="parquetError" class="browser-error" role="alert">
            <PhWarningCircle :size="15" weight="fill" aria-hidden="true" />
            {{ parquetError }}
          </p>
          <div v-else class="table-scroll-wrap" :aria-busy="parquetLoading">
            <table class="evidence-table">
              <thead>
                <tr>
                  <th v-for="col in parquetData?.columns || []" :key="col" scope="col">{{ col }}</th>
                </tr>
              </thead>
              <tbody v-if="parquetData?.rows?.length">
                <tr v-for="(row, rowIndex) in parquetData.rows" :key="parquetOffset + '-' + rowIndex">
                  <td v-for="(value, colIndex) in row" :key="colIndex">
                    <span class="mono cell-value">{{ value === '' ? '—' : value }}</span>
                  </td>
                </tr>
              </tbody>
            </table>
            <p v-if="parquetLoading && !parquetData" class="browser-empty">Loading Parquet rows…</p>
            <p v-else-if="!parquetLoading && parquetData && !parquetData.rows?.length" class="browser-empty">This Parquet table has no rows.</p>
          </div>

          <footer class="browser-pager">
            <span class="pager-meta">
              {{ parquetTotal ? `${parquetOffset + 1}–${parquetOffset + (parquetData?.rows?.length || 0)} of ${parquetTotal}` : '0 rows' }}
              <template v-if="parquetLoading"> · loading…</template>
            </span>
            <div class="pager-actions">
              <button class="btn btn-soft pager-btn" type="button" :disabled="!parquetHasPrev || parquetLoading" @click="parquetOffset = Math.max(0, parquetOffset - 50)">Previous</button>
              <button class="btn btn-soft pager-btn" type="button" :disabled="!parquetHasNext || parquetLoading" @click="parquetOffset += 50">Next</button>
            </div>
          </footer>
        </template>
      </article>
    </div>
  </section>
</template>

<style scoped>
.evidence-browser {
  margin-top: 14px;
  padding: 14px;
  border: 1px solid var(--line);
  border-radius: 10px;
  background: var(--surface);
}

.browser-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
}

.browser-kicker {
  color: var(--teal-deep);
  font-family: var(--font-mono);
  font-size: 9.5px;
  font-weight: 600;
  letter-spacing: 0.06em;
  text-transform: uppercase;
}

.browser-head h3 {
  margin-top: 2px;
  color: var(--ink-strong);
  font-size: 14px;
  font-weight: 650;
  letter-spacing: -0.015em;
}

.browser-head p:last-child {
  max-width: 86ch;
  margin-top: 3px;
  color: var(--muted);
  font-size: 11px;
  line-height: 1.5;
}

.browser-head .btn {
  flex: none;
  min-height: 30px;
  font-size: 10.5px;
}

.browser-grid {
  display: grid;
  grid-template-columns: minmax(0, 1.25fr) minmax(0, 0.75fr);
  gap: 12px;
  margin-top: 12px;
}

.browser-panel {
  min-width: 0;
  padding: 12px;
  border: 1px solid var(--line);
  border-radius: 9px;
  background: var(--surface-muted);
}

.browser-panel-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 10px;
}

.browser-panel-head h4 {
  color: var(--ink-strong);
  font-size: 12.5px;
  font-weight: 650;
  letter-spacing: -0.01em;
}

.browser-panel-head p {
  margin-top: 2px;
  color: var(--faint);
  font-size: 10.5px;
  line-height: 1.45;
}

.browser-panel-head > svg {
  flex: none;
  margin-top: 1px;
  color: var(--color-secondary);
}

.browser-controls {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 160px;
  gap: 8px;
  margin-top: 10px;
}

.browser-panel[aria-labelledby='parquet-title'] .browser-controls {
  grid-template-columns: minmax(0, 1fr);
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

.table-scroll-wrap {
  position: relative;
  max-width: 100%;
  margin-top: 10px;
  overflow: auto;
  border: 1px solid var(--line);
  border-radius: 8px;
  background: var(--surface);
  max-height: 390px;
}

.evidence-table {
  width: 100%;
  min-width: max-content;
  border-collapse: collapse;
  font-size: 10.5px;
}

.evidence-table th {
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

.evidence-table td {
  padding: 6px 8px;
  border-bottom: 1px solid var(--line);
  color: var(--ink-soft);
  white-space: nowrap;
}

.evidence-table tbody tr:last-child td {
  border-bottom: 0;
}

.evidence-table tbody tr:hover td {
  background: #f8fbff;
}

.evidence-table tbody tr.is-ambiguous td {
  background: #fff5f5;
}

.evidence-table tbody tr.is-shared td {
  background: #fffbeb;
}

.cell-value {
  font-size: 10px;
}

.quality-pill {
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

.quality-pill.tone-ok {
  background: var(--success-soft);
  color: var(--success);
}

.quality-pill.tone-info {
  background: var(--teal-soft);
  color: var(--teal-deep);
}

.quality-pill.tone-warn {
  background: var(--warning-soft);
  color: var(--warning);
}

.quality-pill.tone-bad {
  background: var(--danger-soft);
  color: var(--danger);
}

.quality-pill.tone-muted {
  background: var(--surface-sunken);
  color: var(--muted);
}

.browser-pager {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  margin-top: 8px;
}

.pager-meta {
  color: var(--faint);
  font-family: var(--font-mono);
  font-size: 9.5px;
}

.pager-actions {
  display: flex;
  gap: 5px;
}

.pager-btn {
  min-height: 27px;
  padding: 0 9px;
  font-size: 10.5px;
}

.browser-empty {
  margin-top: 10px;
  padding: 14px 4px;
  color: var(--faint);
  font-size: 11px;
  line-height: 1.55;
}

.browser-error {
  display: flex;
  align-items: flex-start;
  gap: 6px;
  margin-top: 10px;
  padding: 8px 10px;
  border: 1px solid #fecaca;
  border-radius: 7px;
  background: var(--danger-soft);
  color: #991b1b;
  font-size: 10.5px;
  line-height: 1.45;
}

.browser-error > svg {
  flex: none;
  margin-top: 1px;
}

.browser-note {
  margin-top: 8px;
  color: var(--faint);
  font-size: 10px;
  line-height: 1.5;
}

.browser-note code {
  padding: 1px 3px;
  border: 1px solid var(--line);
  border-radius: 4px;
  background: var(--surface);
  font-family: var(--font-mono);
  font-size: 9px;
}

.spin {
  animation: spin 0.9s linear infinite;
}

@keyframes spin {
  to {
    transform: rotate(360deg);
  }
}

@media (max-width: 1120px) {
  .browser-grid {
    grid-template-columns: minmax(0, 1fr);
  }
}

@media (max-width: 680px) {
  .browser-head {
    flex-direction: column;
  }

  .browser-controls {
    grid-template-columns: minmax(0, 1fr);
  }
}

@media (prefers-reduced-motion: reduce) {
  .spin {
    animation: none;
  }
}
</style>
