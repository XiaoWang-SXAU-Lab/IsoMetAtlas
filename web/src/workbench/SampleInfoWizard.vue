<script setup>
import { computed, onBeforeUnmount, onMounted, reactive, ref } from 'vue'
import {
  PhDownloadSimple,
  PhPlus,
  PhTrash,
  PhUploadSimple,
  PhWarningCircle,
  PhX,
} from '@phosphor-icons/vue'
import { api } from '../api'
import {
  ROLE_OPTIONS,
  applySampleInfoToDraft,
  buildSampleInfoTemplate,
  defaultGroupForRole,
  parseSampleInfoTable,
} from './sampleInfo'

const props = defineProps({
  project: { type: Object, required: true },
  samples: { type: Array, required: true },
  highlightIds: { type: Array, default: () => [] },
  mode: { type: String, default: 'upload' },
})
const emit = defineEmits(['close', 'saved'])

const BUILTIN_COLUMNS = ['sample_id', 'role', 'polarity', 'normalized_id', 'group', 'injection_order', 'batch', 'reference']

const draft = ref([])
const extraColumns = ref([])
const referenceId = ref(props.project?.reference_sample || '')
const infoInput = ref(null)
const error = ref('')
const infoNotice = ref('')
const infoWarnings = ref([])
const loadingInfo = ref(false)
const saving = ref(false)
const selected = ref(new Set())
const addColumnName = ref('')
const query = ref('')
const bulk = reactive({ role: '', polarity: '', group: '', batch: '' })

function initialColumns(samples) {
  const cols = []
  const seen = new Set()
  for (const sample of samples) {
    for (const key of Object.keys(sample.metadata || {})) {
      const lower = key.toLowerCase()
      if (!seen.has(lower)) {
        seen.add(lower)
        cols.push(key)
      }
    }
  }
  return cols
}

function initialDraft(samples) {
  return samples.map((sample) => ({
    sample_id: sample.sample_id,
    role: ROLE_OPTIONS.includes(sample.role) ? sample.role : 'unknown',
    polarity: sample.polarity === 'pos' ? 'pos' : 'neg',
    normalized_id: sample.normalized_id || sample.sample_id,
    group: sample.group || defaultGroupForRole(sample.role || 'unknown'),
    injection_order: sample.injection_order ? sample.injection_order : '',
    batch: sample.batch || '',
    metadata: { ...(sample.metadata || {}) },
  }))
}

draft.value = initialDraft(props.samples)
extraColumns.value = initialColumns(props.samples)

const highlightSet = computed(() => new Set(props.highlightIds || []))
const filteredRows = computed(() => {
  const q = query.value.trim().toLowerCase()
  if (!q) return draft.value
  return draft.value.filter((row) => {
    if (String(row.sample_id).toLowerCase().includes(q)) return true
    if (String(row.group).toLowerCase().includes(q)) return true
    if (String(row.batch).toLowerCase().includes(q)) return true
    if (String(row.role).toLowerCase().includes(q)) return true
    if (String(row.polarity).toLowerCase().includes(q)) return true
    return extraColumns.value.some((col) => String(row.metadata?.[col] || '').toLowerCase().includes(q))
  })
})
const selectedCount = computed(() => selected.value.size)
const allFilteredSelected = computed(() => filteredRows.value.length > 0 && filteredRows.value.every((row) => selected.value.has(row.sample_id)))
const unknownRoleCount = computed(() => draft.value.filter((row) => !row.role || row.role === 'unknown').length)
const hasBulkValues = computed(() => Boolean(bulk.role || bulk.polarity || bulk.group.trim() || bulk.batch.trim()))

function clearMessages() {
  error.value = ''
  infoNotice.value = ''
  infoWarnings.value = []
}

function selectedRows() {
  return draft.value.filter((row) => selected.value.has(row.sample_id))
}

function toggleRow(sampleId) {
  const next = new Set(selected.value)
  if (next.has(sampleId)) next.delete(sampleId)
  else next.add(sampleId)
  selected.value = next
}

function toggleAllFiltered() {
  const next = new Set(selected.value)
  if (allFilteredSelected.value) {
    for (const row of filteredRows.value) next.delete(row.sample_id)
  } else {
    for (const row of filteredRows.value) next.add(row.sample_id)
  }
  selected.value = next
}

function clearSelection() {
  selected.value = new Set()
}

function onRoleChange(row) {
  if (!row.group || ROLE_OPTIONS.some((role) => defaultGroupForRole(role) === row.group)) {
    row.group = defaultGroupForRole(row.role)
  }
  if (row.role === 'blank' && referenceId.value === row.sample_id) {
    referenceId.value = ''
  }
}

function applyBulk() {
  clearMessages()
  const targets = selectedRows()
  if (!targets.length) {
    error.value = 'Select at least one sample row (or Select all) before applying bulk edits.'
    return
  }
  if (!hasBulkValues.value) {
    error.value = 'Choose a role/polarity or enter a group/batch value to apply.'
    return
  }
  for (const row of targets) {
    if (bulk.role) {
      row.role = bulk.role
      if (!row.group || ROLE_OPTIONS.some((role) => defaultGroupForRole(role) === row.group)) {
        row.group = defaultGroupForRole(bulk.role)
      }
      if (row.role === 'blank' && referenceId.value === row.sample_id) referenceId.value = ''
    }
    if (bulk.polarity) row.polarity = bulk.polarity
    if (bulk.group.trim()) row.group = bulk.group.trim()
    if (bulk.batch.trim()) row.batch = bulk.batch.trim()
  }
  clearSelection()
}

function fillSequentialOrder() {
  clearMessages()
  const targets = selectedRows()
  const rows = targets.length ? targets : draft.value
  rows.forEach((row, index) => {
    row.injection_order = index + 1
  })
  if (targets.length) clearSelection()
}

function addColumn() {
  clearMessages()
  const name = addColumnName.value.trim()
  if (!name) {
    error.value = 'Enter a name for the new sample field.'
    return
  }
  if (name.length > 64) {
    error.value = 'Custom field names are limited to 64 characters.'
    return
  }
  const lower = name.toLowerCase()
  if (BUILTIN_COLUMNS.includes(lower)) {
    error.value = `"${name}" is a built-in column name; choose another name.`
    return
  }
  if (extraColumns.value.some((col) => col.toLowerCase() === lower)) {
    error.value = `Custom field "${name}" already exists.`
    return
  }
  extraColumns.value = [...extraColumns.value, name]
  for (const row of draft.value) {
    if (!row.metadata) row.metadata = {}
    if (row.metadata[name] === undefined) row.metadata[name] = ''
  }
  addColumnName.value = ''
}

function removeColumn(column) {
  extraColumns.value = extraColumns.value.filter((col) => col !== column)
  for (const row of draft.value) {
    if (row.metadata) delete row.metadata[column]
  }
}

function templateCsv() {
  return buildSampleInfoTemplate(
    draft.value.map((row) => ({
      ...row,
      metadata: Object.fromEntries(extraColumns.value.map((col) => [col, row.metadata?.[col] || ''])),
    })),
    extraColumns.value,
    referenceId.value,
  )
}

function downloadTemplate() {
  const blob = new Blob([templateCsv()], { type: 'text/csv;charset=utf-8' })
  const url = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = url
  link.download = `sample-info-template-${String(props.project.name || 'project').replace(/[^\w.-]+/g, '-')}.csv`
  document.body.appendChild(link)
  link.click()
  link.remove()
  URL.revokeObjectURL(url)
}

async function onInfoFile(event) {
  clearMessages()
  const file = event.target.files?.[0]
  event.target.value = ''
  if (!file) return
  loadingInfo.value = true
  try {
    const text = await file.text()
    const parsed = parseSampleInfoTable(text)
    if (!parsed.rows.length) {
      error.value = parsed.warnings[0] || 'No usable rows found in the sample info file.'
      return
    }
    const result = applySampleInfoToDraft(draft.value, parsed)
    const mergedColumns = [...extraColumns.value]
    for (const column of result.extraColumns) {
      if (!mergedColumns.some((col) => col.toLowerCase() === column.toLowerCase())) mergedColumns.push(column)
    }
    extraColumns.value = mergedColumns
    for (const row of draft.value) {
      for (const col of extraColumns.value) {
        if (row.metadata?.[col] === undefined) {
          if (!row.metadata) row.metadata = {}
          row.metadata[col] = ''
        }
      }
    }
    if (result.referenceId) referenceId.value = result.referenceId
    infoNotice.value = `${file.name}: matched ${result.matched} of ${draft.value.length} sample${draft.value.length === 1 ? '' : 's'}` +
      (result.extraColumns.length ? ` · added column${result.extraColumns.length === 1 ? '' : 's'} ${result.extraColumns.join(', ')}` : '') + '.'
    const warnings = [...(parsed.warnings || [])]
    if (result.unmatchedRows.length) {
      const preview = result.unmatchedRows.slice(0, 5).join(', ')
      warnings.push(`${result.unmatchedRows.length} row(s) in the table had no matching uploaded sample and were ignored: ${preview}${result.unmatchedRows.length > 5 ? ', …' : ''}`)
    }
    infoWarnings.value = warnings
    if (result.matched === 0) {
      error.value = 'No rows in the sample info table matched these samples (matched by sample_id / filename).'
    }
  } catch (err) {
    error.value = `Could not read sample info file: ${err?.message || err}`
  } finally {
    loadingInfo.value = false
  }
}

function buildUpdates() {
  return draft.value.map((row) => {
    const metadata = {}
    for (const col of extraColumns.value) {
      const value = String(row.metadata?.[col] ?? '').trim()
      if (value) metadata[col] = value
    }
    return {
      sample_id: row.sample_id,
      role: row.role || 'unknown',
      polarity: row.polarity || 'neg',
      normalized_id: String(row.normalized_id || '').trim(),
      group: String(row.group || '').trim(),
      injection_order: row.injection_order === '' || row.injection_order === null || row.injection_order === undefined
        ? 0
        : Number(row.injection_order),
      batch: String(row.batch || '').trim(),
      metadata,
    }
  })
}

function validate() {
  const problems = []
  if (!draft.value.length) problems.push('There are no samples to save.')
  const norms = new Map()
  for (const row of draft.value) {
    if (!row.role || !ROLE_OPTIONS.includes(row.role)) problems.push(`${row.sample_id}: choose a valid role.`)
    if (row.polarity !== 'neg' && row.polarity !== 'pos') problems.push(`${row.sample_id}: polarity must be neg or pos.`)
    if (!String(row.normalized_id || '').trim()) problems.push(`${row.sample_id}: normalized ID is required.`)
    if (row.injection_order !== '' && row.injection_order !== null && row.injection_order !== undefined) {
      const n = Number(row.injection_order)
      if (!Number.isInteger(n) || n < 1 || n > 1000000) problems.push(`${row.sample_id}: injection order must be a whole number ≥ 1 (or blank).`)
    }
    const normKey = `${row.polarity}\u0000${String(row.normalized_id || '').trim().toLowerCase()}`
    if (norms.has(normKey)) problems.push(`${row.sample_id}: normalized ID "${String(row.normalized_id).trim()}" duplicates ${norms.get(normKey)} for polarity ${row.polarity}.`)
    else norms.set(normKey, row.sample_id)
  }
  if (referenceId.value) {
    const refRow = draft.value.find((row) => row.sample_id === referenceId.value)
    if (refRow && refRow.role === 'blank') problems.push('The reference sample cannot have role "blank".')
  }
  return problems
}

async function save() {
  clearMessages()
  const problems = validate()
  if (problems.length) {
    error.value = problems[0] + (problems.length > 1 ? ` (+${problems.length - 1} more issue${problems.length > 2 ? 's' : ''})` : '')
    return
  }
  saving.value = true
  try {
    const updates = buildUpdates()
    await api.batchUpdateSamples(props.project.id, updates)
    if ((props.project.reference_sample || '') !== (referenceId.value || '')) {
      await api.updateProject(props.project.id, { reference_sample: referenceId.value || '' })
    }
    emit('saved', { count: updates.length })
  } catch (err) {
    error.value = String(err?.message || err)
  } finally {
    saving.value = false
  }
}

function requestClose() {
  if (saving.value) return
  emit('close')
}

function onKeydown(event) {
  if (event.key === 'Escape') requestClose()
}

onMounted(() => window.addEventListener('keydown', onKeydown))
onBeforeUnmount(() => window.removeEventListener('keydown', onKeydown))

</script>

<template>
  <Teleport to="body">
    <div class="si-backdrop" role="presentation" @click.self="requestClose">
      <section class="si-modal" role="dialog" aria-modal="true" aria-labelledby="si-title">
        <header class="si-header">
          <div>
            <p class="si-kicker">{{ mode === 'upload' ? 'Upload complete · next step' : 'Project samples' }}</p>
            <h2 id="si-title">{{ mode === 'upload' ? 'Set sample information' : 'Edit sample information' }}</h2>
            <p class="si-subtitle">
              Fill the experimental metadata for {{ draft.length }} sample{{ draft.length === 1 ? '' : 's' }}.
              Import a CSV/TSV table to fill everything at once, or edit inline / apply values to selected rows.
            </p>
          </div>
          <button class="si-close" type="button" :disabled="saving" aria-label="Close sample information" @click="requestClose">
            <PhX :size="18" weight="bold" aria-hidden="true" />
          </button>
        </header>

        <div class="si-body">
          <p v-if="error" class="si-error" role="alert">
            <PhWarningCircle :size="16" weight="fill" aria-hidden="true" /> {{ error }}
          </p>
          <div v-if="infoNotice" class="si-info" role="status">
            <span>{{ infoNotice }}</span>
            <ul v-if="infoWarnings.length">
              <li v-for="warning in infoWarnings" :key="warning">{{ warning }}</li>
            </ul>
          </div>

          <div class="si-import-grid">
            <div class="si-import-card">
              <h3>Have a sample_info table?</h3>
              <p>
                Upload a <strong>.csv</strong> or <strong>.tsv</strong> table. Rows are matched by
                <code>sample_id</code> / <code>filename</code>; recognized columns fill Role, Polarity, Group,
                Normalized ID, Injection order, Batch and Reference. Extra columns are added automatically.
              </p>
              <div class="si-import-actions">
                <label class="btn btn-soft si-file-btn">
                  <PhUploadSimple :size="14" weight="bold" aria-hidden="true" />
                  {{ loadingInfo ? 'Reading…' : 'Upload sample_info CSV / TSV' }}
                  <input ref="infoInput" type="file" accept=".csv,.tsv,.txt,text/csv,text/tab-separated-values" :disabled="loadingInfo" @change="onInfoFile" />
                </label>
                <button class="btn btn-soft" type="button" @click="downloadTemplate">
                  <PhDownloadSimple :size="14" weight="bold" aria-hidden="true" /> Download template CSV
                </button>
              </div>
            </div>
            <div class="si-import-card si-import-card--manual">
              <h3>No table? Fill manually — fast</h3>
              <ul>
                <li>Select rows (or <strong>Select all</strong>) and use the bulk bar for Role, Polarity, Group and Batch.</li>
                <li><strong>Fill sequential order</strong> assigns injection order 1..N in table order.</li>
                <li><strong>+ Add column</strong> extends the table with fields such as <code>treated</code>, <code>operator</code> or <code>plate</code>.</li>
              </ul>
            </div>
          </div>

          <div class="si-toolbar">
            <div class="si-toolbar-left">
              <label class="si-check-label">
                <input type="checkbox" :checked="allFilteredSelected" :disabled="!filteredRows.length" @change="toggleAllFiltered" />
                <span>{{ allFilteredSelected ? 'Clear visible' : 'Select all' }}</span>
              </label>
              <span class="si-selected-count">{{ selectedCount }} selected</span>
              <input v-model="query" class="input si-search" type="search" placeholder="Filter samples, group, batch, custom fields…" aria-label="Filter sample rows" />
            </div>
            <div class="si-toolbar-right">
              <span v-if="unknownRoleCount" class="si-warning-chip">{{ unknownRoleCount }} role still unknown</span>
              <span class="si-total">{{ draft.length }} row{{ draft.length === 1 ? '' : 's' }}</span>
            </div>
          </div>

          <div class="si-bulk-bar" role="group" aria-label="Bulk sample information">
            <label class="si-inline-field">
              <span>Role</span>
              <select v-model="bulk.role" class="input si-small-select">
                <option value="">No change</option>
                <option v-for="role in ROLE_OPTIONS" :key="role" :value="role">{{ role }}</option>
              </select>
            </label>
            <label class="si-inline-field">
              <span>Polarity</span>
              <select v-model="bulk.polarity" class="input si-small-select">
                <option value="">No change</option>
                <option value="neg">neg</option>
                <option value="pos">pos</option>
              </select>
            </label>
            <label class="si-inline-field">
              <span>Group</span>
              <input v-model="bulk.group" class="input si-small-input" type="text" placeholder="unchanged" />
            </label>
            <label class="si-inline-field">
              <span>Batch</span>
              <input v-model="bulk.batch" class="input si-small-input" type="text" placeholder="unchanged" />
            </label>
            <button class="btn btn-primary si-bulk-btn" type="button" :disabled="!selectedCount || !hasBulkValues" @click="applyBulk">
              Apply to selected
            </button>
            <button class="btn btn-soft si-bulk-btn" type="button" :disabled="!draft.length" @click="fillSequentialOrder">
              Fill sequential order
            </button>
          </div>

          <div class="si-table-wrap">
            <table class="si-table">
              <thead>
                <tr>
                  <th scope="col" class="si-col-check">
                    <span class="sr-only">Select</span>
                  </th>
                  <th scope="col">Sample ID</th>
                  <th scope="col">Role</th>
                  <th scope="col">Polarity</th>
                  <th scope="col">Group</th>
                  <th scope="col">Normalized ID</th>
                  <th scope="col">Injection #</th>
                  <th scope="col">Batch</th>
                  <th scope="col">Reference</th>
                  <th v-for="column in extraColumns" :key="column" scope="col">
                    <span class="si-extra-head">
                      {{ column }}
                      <button class="si-remove-col" type="button" :aria-label="`Remove column ${column}`" :title="`Remove column ${column}`" @click="removeColumn(column)">
                        <PhX :size="11" weight="bold" aria-hidden="true" />
                      </button>
                    </span>
                  </th>
                  <th scope="col">Files</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="row in filteredRows" :key="row.sample_id" :class="{ 'is-selected': selected.has(row.sample_id), 'is-new': highlightSet.has(row.sample_id) }">
                  <td class="si-col-check">
                    <input type="checkbox" :checked="selected.has(row.sample_id)" :aria-label="`Select ${row.sample_id}`" @change="toggleRow(row.sample_id)" />
                  </td>
                  <td>
                    <span class="mono si-sample-id">{{ row.sample_id }}</span>
                    <span v-if="highlightSet.has(row.sample_id)" class="si-new-badge">new</span>
                  </td>
                  <td>
                    <select v-model="row.role" class="input si-cell-input" :aria-label="`Role for ${row.sample_id}`" @change="onRoleChange(row)">
                      <option v-for="role in ROLE_OPTIONS" :key="role" :value="role">{{ role }}</option>
                    </select>
                  </td>
                  <td>
                    <select v-model="row.polarity" class="input si-cell-input si-w-72" :aria-label="`Polarity for ${row.sample_id}`">
                      <option value="neg">neg</option>
                      <option value="pos">pos</option>
                    </select>
                  </td>
                  <td><input v-model="row.group" class="input si-cell-input si-w-100" type="text" :aria-label="`Group for ${row.sample_id}`" /></td>
                  <td><input v-model="row.normalized_id" class="input si-cell-input mono si-w-120" type="text" :aria-label="`Normalized ID for ${row.sample_id}`" /></td>
                  <td><input v-model="row.injection_order" class="input si-cell-input si-w-64" type="number" min="1" step="1" :aria-label="`Injection order for ${row.sample_id}`" /></td>
                  <td><input v-model="row.batch" class="input si-cell-input si-w-110" type="text" placeholder="Batch 1" :aria-label="`Batch for ${row.sample_id}`" /></td>
                  <td class="si-ref-cell">
                    <input
                      type="radio"
                      name="si-reference-sample"
                      :checked="referenceId === row.sample_id"
                      :disabled="row.role === 'blank'"
                      :aria-label="`Reference sample ${row.sample_id}`"
                      @change="referenceId = row.sample_id"
                    />
                  </td>
                  <td v-for="column in extraColumns" :key="column">
                    <input
                      class="input si-cell-input si-w-110"
                      type="text"
                      :value="row.metadata?.[column] || ''"
                      :aria-label="`${column} for ${row.sample_id}`"
                      @input="row.metadata[column] = $event.target.value"
                    />
                  </td>
                  <td><span class="si-files-hint">mzML stored</span></td>
                </tr>
              </tbody>
            </table>
            <p v-if="!filteredRows.length" class="si-empty">No samples match this filter.</p>
          </div>

          <div class="si-add-column">
            <span class="si-add-label">Add a custom column:</span>
            <input v-model="addColumnName" class="input si-add-input" type="text" maxlength="64" placeholder="e.g. treated, operator, plate" aria-label="New sample column name" @keydown.enter.prevent="addColumn" />
            <button class="btn btn-soft" type="button" @click="addColumn">
              <PhPlus :size="13" weight="bold" aria-hidden="true" /> Add column
            </button>
            <span class="si-add-hint">Any custom column can be filled per row or via the sample_info table (empty cells are not stored).</span>
          </div>
        </div>

        <footer class="si-footer">
          <div class="si-footer-note">
            Reference sample: <strong>{{ referenceId || 'auto (first QC / non-blank)' }}</strong>
            · Blank roles cannot be the reference.
          </div>
          <div class="si-footer-actions">
            <button class="btn btn-soft" type="button" :disabled="saving" @click="requestClose">Cancel</button>
            <button class="btn btn-primary" type="button" :disabled="saving" @click="save">
              {{ saving ? 'Saving sample information…' : `Save sample information (${draft.length})` }}
            </button>
          </div>
        </footer>
      </section>
    </div>
  </Teleport>
</template>

<style scoped>
.si-backdrop { position: fixed; inset: 0; z-index: 90; display: flex; align-items: center; justify-content: center; padding: 14px; background: rgba(15, 27, 51, 0.52); backdrop-filter: blur(4px); }
.si-modal { display: flex; flex-direction: column; width: min(1320px, calc(100vw - 28px)); max-height: calc(100vh - 28px); border: 1px solid var(--line-strong); border-radius: 14px; background: var(--surface); box-shadow: 0 28px 80px -24px rgba(8, 18, 38, 0.55); overflow: hidden; }
.si-header { display: flex; align-items: flex-start; justify-content: space-between; gap: 12px; padding: 16px 20px 12px; border-bottom: 1px solid var(--line); background: var(--surface); }
.si-kicker { color: var(--teal-deep); font-family: var(--font-mono); font-size: 9px; font-weight: 650; letter-spacing: 0.07em; text-transform: uppercase; }
.si-header h2 { margin-top: 2px; color: var(--ink-strong); font-size: 20px; font-weight: 680; letter-spacing: -0.02em; }
.si-subtitle { max-width: 90ch; margin-top: 3px; color: var(--muted); font-size: 11px; line-height: 1.5; }
.si-close { display: inline-flex; align-items: center; justify-content: center; flex: none; width: 32px; height: 32px; border: 1px solid var(--line); border-radius: 8px; background: var(--surface); color: var(--muted); cursor: pointer; }
.si-close:hover:not(:disabled) { border-color: var(--line-strong); color: var(--ink-strong); }
.si-body { flex: 1 1 auto; overflow: auto; padding: 12px 20px 16px; background: var(--paper); }
.si-error { display: flex; align-items: flex-start; gap: 7px; margin-bottom: 10px; padding: 8px 10px; border: 1px solid #fecaca; border-radius: 8px; background: var(--danger-soft); color: var(--danger); font-size: 11px; line-height: 1.45; }
.si-info { margin-bottom: 10px; padding: 8px 10px; border: 1px solid #bbf7d0; border-radius: 8px; background: var(--success-soft); color: var(--success); font-size: 11px; line-height: 1.45; }
.si-info ul { margin: 4px 0 0; padding-left: 18px; color: #92400e; }
.si-import-grid { display: grid; grid-template-columns: minmax(0, 1.05fr) minmax(0, 0.95fr); gap: 10px; }
.si-import-card { padding: 11px 12px; border: 1px solid var(--line); border-radius: 10px; background: var(--surface); }
.si-import-card h3 { color: var(--ink-strong); font-size: 12px; font-weight: 680; }
.si-import-card p, .si-import-card li { margin-top: 4px; color: var(--muted); font-size: 10.5px; line-height: 1.5; }
.si-import-card ul { margin: 2px 0 0; padding-left: 17px; }
.si-import-card code { font-family: var(--font-mono); font-size: 9.5px; }
.si-import-actions { display: flex; flex-wrap: wrap; gap: 7px; margin-top: 9px; }
.si-import-actions .btn { min-height: 30px; font-size: 10.5px; }
.si-file-btn { position: relative; overflow: hidden; cursor: pointer; }
.si-file-btn input { position: absolute; inset: 0; width: 100%; height: 100%; opacity: 0; cursor: pointer; }
.si-toolbar { display: flex; align-items: center; justify-content: space-between; gap: 10px; flex-wrap: wrap; margin-top: 11px; }
.si-toolbar-left, .si-toolbar-right { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
.si-check-label { display: inline-flex; align-items: center; gap: 5px; color: var(--ink-soft); font-size: 10.5px; font-weight: 600; cursor: pointer; white-space: nowrap; }
.si-check-label input { width: 14px; height: 14px; accent-color: var(--teal-deep); }
.si-selected-count, .si-total { color: var(--muted); font-size: 10px; white-space: nowrap; }
.si-search { width: 250px; min-height: 29px; }
.si-warning-chip { padding: 2px 7px; border: 1px solid #fde68a; border-radius: 999px; background: var(--warning-soft); color: var(--warning); font-size: 9.5px; font-weight: 600; white-space: nowrap; }
.si-bulk-bar { display: flex; align-items: flex-end; flex-wrap: wrap; gap: 7px; margin-top: 9px; padding: 9px 10px; border: 1px solid var(--line); border-radius: 9px; background: var(--surface); }
.si-inline-field { display: flex; flex-direction: column; gap: 2px; min-width: 0; }
.si-inline-field span { color: var(--ink-soft); font-size: 8.5px; font-weight: 650; letter-spacing: 0.03em; text-transform: uppercase; }
.si-small-select { min-height: 29px; min-width: 102px; }
.si-small-input { min-height: 29px; width: 112px; }
.si-bulk-btn { min-height: 29px; font-size: 10px; white-space: nowrap; }
.si-table-wrap { margin-top: 9px; overflow: auto; border: 1px solid var(--line); border-radius: 9px; background: var(--surface); max-height: 46vh; }
.si-table { width: max-content; min-width: 100%; border-collapse: separate; border-spacing: 0; font-size: 10.5px; }
.si-table th { position: sticky; top: 0; z-index: 2; padding: 7px 6px; border-bottom: 1px solid var(--line); background: var(--surface-muted); color: var(--muted); font-family: var(--font-mono); font-size: 8px; font-weight: 650; letter-spacing: 0.04em; text-align: left; text-transform: uppercase; white-space: nowrap; }
.si-table td { padding: 4px 5px; border-bottom: 1px solid var(--line); color: var(--ink-soft); vertical-align: middle; white-space: nowrap; }
.si-table tbody tr:last-child td { border-bottom: 0; }
.si-table tbody tr.is-selected td { background: #eff6ff; }
.si-table tbody tr.is-new td:first-child { box-shadow: inset 3px 0 0 var(--teal); }
.si-col-check { width: 30px; text-align: center !important; }
.si-col-check input { width: 14px; height: 14px; accent-color: var(--teal-deep); }
.si-sample-id { display: inline-block; max-width: 150px; overflow: hidden; color: var(--ink-strong); font-size: 10px; font-weight: 600; text-overflow: ellipsis; vertical-align: middle; }
.si-new-badge { display: inline-block; margin-left: 4px; padding: 1px 5px; border-radius: 999px; background: #dbeafe; color: #1d4ed8; font-family: var(--font-mono); font-size: 7.5px; font-weight: 650; text-transform: uppercase; vertical-align: middle; }
.si-cell-input { min-height: 27px; padding: 3px 5px; border-radius: 5px; font-size: 10px; }
.si-w-64 { width: 64px; }
.si-w-72 { width: 68px; }
.si-w-100 { width: 100px; }
.si-w-110 { width: 110px; }
.si-w-120 { width: 122px; }
.si-ref-cell { text-align: center; }
.si-ref-cell input { width: 14px; height: 14px; accent-color: var(--teal-deep); }
.si-files-hint { color: var(--faint); font-size: 9px; }
.si-extra-head { display: inline-flex; align-items: center; gap: 3px; }
.si-remove-col { display: inline-flex; align-items: center; justify-content: center; width: 16px; height: 16px; padding: 0; border: 0; border-radius: 4px; background: transparent; color: var(--faint); cursor: pointer; }
.si-remove-col:hover { background: var(--danger-soft); color: var(--danger); }
.si-empty { padding: 18px; color: var(--muted); font-size: 11px; text-align: center; }
.si-add-column { display: flex; align-items: center; flex-wrap: wrap; gap: 7px; margin-top: 10px; }
.si-add-label { color: var(--ink-soft); font-size: 10px; font-weight: 650; }
.si-add-input { width: 200px; min-height: 29px; }
.si-add-column .btn { min-height: 29px; font-size: 10px; }
.si-add-hint { color: var(--faint); font-size: 9.5px; line-height: 1.4; }
.si-footer { display: flex; align-items: center; justify-content: space-between; gap: 12px; flex-wrap: wrap; padding: 11px 20px; border-top: 1px solid var(--line); background: var(--surface); }
.si-footer-note { color: var(--muted); font-size: 10px; line-height: 1.4; }
.si-footer-note strong { color: var(--ink-soft); }
.si-footer-actions { display: flex; gap: 7px; margin-left: auto; }
.si-footer-actions .btn { min-height: 33px; font-size: 11px; }
.input { border: 1px solid var(--line-strong); background: #fff; color: var(--ink); border-radius: 6px; }
.input:focus { outline: none; border-color: var(--color-secondary); box-shadow: 0 0 0 3px rgba(59, 130, 246, 0.15); }
.sr-only { position: absolute; width: 1px; height: 1px; overflow: hidden; clip: rect(0 0 0 0); }
@media (max-width: 900px) {
  .si-import-grid { grid-template-columns: minmax(0, 1fr); }
  .si-modal { width: calc(100vw - 14px); max-height: calc(100vh - 14px); border-radius: 11px; }
  .si-header, .si-body, .si-footer { padding-left: 12px; padding-right: 12px; }
  .si-header h2 { font-size: 17px; }
  .si-search { width: 100%; }
  .si-toolbar-left { width: 100%; }
  .si-footer-actions { width: 100%; }
  .si-footer-actions .btn { flex: 1 1 auto; }
  .si-table-wrap { max-height: 42vh; }
}
</style>
