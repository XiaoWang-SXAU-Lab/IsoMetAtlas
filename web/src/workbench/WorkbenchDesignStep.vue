<script setup>
import { computed, reactive, ref, watch } from 'vue'
import { PhArrowClockwise, PhPlay, PhTrash, PhUploadSimple, PhWarningCircle } from '@phosphor-icons/vue'
import { api } from '../api'

const props = defineProps({
  project: { type: Object, default: null },
  samples: { type: Array, default: () => [] },
  workflow: { type: Object, default: null },
  workflowRun: { type: Object, default: null },
  gatedRuns: { type: Array, default: () => [] },
})
const emit = defineEmits(['refresh', 'select-run'])

const ROLE_OPTIONS = ['qc', 'blank', 'mock', 'label', 'standard', 'unknown']
const uploadInput = ref(null)
const uploadFile = ref(null)
const uploadForm = reactive({ sample_id: '', role: 'qc', polarity: 'neg', normalized_id: '', group: '' })
const registerForm = reactive({ mzml_path: '', sample_id: '', role: 'qc', polarity: 'neg', normalized_id: '', group: '' })
const busy = ref('')
const error = ref('')
const notice = ref('')

const designStep = computed(() => props.workflow?.steps?.find((step) => step.step_key === 'design') || null)
const reference = computed(() => props.project?.reference_sample || '')
const sampleCounts = computed(() => {
  const counts = { neg: 0, pos: 0 }
  for (const sample of props.samples) counts[sample.polarity] = (counts[sample.polarity] || 0) + 1
  return counts
})

function clearMessages() {
  error.value = ''
  notice.value = ''
}

function fmtBytes(value) {
  const n = Number(value) || 0
  if (n < 1024) return `${n} B`
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`
  return `${(n / (1024 * 1024)).toFixed(1)} MB`
}

function fmtTime(value) {
  if (!value) return '—'
  const date = new Date(value)
  return Number.isNaN(date.getTime()) ? value : date.toLocaleString()
}

function stepStatusLabel(status) {
  return String(status || 'unknown').replace(/_/g, ' ')
}

function onFileChange(event) {
  const file = event.target.files?.[0] || null
  uploadFile.value = file
  if (file && !uploadForm.sample_id.trim()) {
    const stem = file.name.replace(/\.[^.]+$/, '')
    uploadForm.sample_id = stem
    if (!uploadForm.normalized_id.trim()) uploadForm.normalized_id = stem
  }
}

async function doUpload() {
  clearMessages()
  if (!props.project) return
  if (!uploadForm.sample_id.trim()) {
    error.value = 'Sample ID is required before uploading.'
    return
  }
  if (!uploadFile.value) {
    error.value = 'Choose an .mzML file to upload.'
    return
  }
  busy.value = 'upload'
  try {
    const sample = await api.uploadSample(props.project.id, uploadFile.value, { ...uploadForm })
    notice.value = `Uploaded ${sample.sample_id}.`
    uploadFile.value = null
    if (uploadInput.value) uploadInput.value.value = ''
    Object.assign(uploadForm, { sample_id: '', role: 'qc', polarity: uploadForm.polarity, normalized_id: '', group: '' })
    emit('refresh')
  } catch (err) {
    error.value = String(err?.message || err)
  } finally {
    busy.value = ''
  }
}

async function doRegister() {
  clearMessages()
  if (!props.project) return
  if (!registerForm.mzml_path.trim()) {
    error.value = 'Local mzML path is required.'
    return
  }
  busy.value = 'register'
  try {
    const sample = await api.registerSample(props.project.id, {
      mzml_path: registerForm.mzml_path.trim(),
      sample_id: registerForm.sample_id.trim(),
      role: registerForm.role,
      polarity: registerForm.polarity,
      normalized_id: registerForm.normalized_id.trim(),
      group: registerForm.group.trim(),
    })
    notice.value = `Registered ${sample.sample_id} (copied into managed project storage).`
    Object.assign(registerForm, { mzml_path: '', sample_id: '', role: 'qc', polarity: registerForm.polarity, normalized_id: '', group: '' })
    emit('refresh')
  } catch (err) {
    error.value = String(err?.message || err)
  } finally {
    busy.value = ''
  }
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
    uploadFile.value = null
    if (uploadInput.value) uploadInput.value.value = ''
    Object.assign(uploadForm, { sample_id: '', role: 'qc', polarity: 'neg', normalized_id: '', group: '' })
    Object.assign(registerForm, { mzml_path: '', sample_id: '', role: 'qc', polarity: 'neg', normalized_id: '', group: '' })
  },
)
</script>

<template>
  <div class="design-step">
    <div v-if="!project" class="wb-empty">
      <PhWarningCircle :size="22" weight="bold" aria-hidden="true" />
      <strong>No project selected.</strong>
      <p>Select or create a project in the sidebar to configure samples and the experimental design.</p>
    </div>
    <template v-else>
      <p v-if="error" class="wb-error" role="alert">
        <PhWarningCircle :size="15" weight="fill" aria-hidden="true" /> {{ error }}
      </p>
      <p v-if="notice" class="wb-notice" role="status">{{ notice }}</p>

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
          <button class="btn btn-soft" type="button" :disabled="Boolean(busy)" @click="emit('refresh')">
            <PhArrowClockwise :size="13" weight="bold" aria-hidden="true" /> Refresh project
          </button>
        </header>

        <div class="design-forms">
          <form class="design-card" @submit.prevent="doUpload">
            <h4><PhUploadSimple :size="15" weight="bold" aria-hidden="true" /> Upload mzML</h4>
            <div class="field-grid">
              <label class="field field--wide">
                <span class="field-label">mzML file</span>
                <input ref="uploadInput" class="input file-input" type="file" accept=".mzML,.mzml" @change="onFileChange" />
              </label>
              <label class="field">
                <span class="field-label">Sample ID</span>
                <input v-model="uploadForm.sample_id" class="input" type="text" placeholder="e.g. QC_03" />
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
                <input v-model="uploadForm.normalized_id" class="input" type="text" placeholder="defaults to sample ID" />
              </label>
              <label class="field">
                <span class="field-label">Group</span>
                <input v-model="uploadForm.group" class="input" type="text" placeholder="optional" />
              </label>
            </div>
            <button class="btn btn-primary" type="submit" :disabled="busy === 'upload'">
              {{ busy === 'upload' ? 'Uploading…' : 'Upload sample' }}
            </button>
          </form>

          <form class="design-card" @submit.prevent="doRegister">
            <h4><PhPlay :size="14" weight="bold" aria-hidden="true" /> Register local mzML path</h4>
            <div class="field-grid">
              <label class="field field--wide">
                <span class="field-label">Local mzML path</span>
                <input v-model="registerForm.mzml_path" class="input mono" type="text" placeholder="/data/sample.mzML" />
              </label>
              <label class="field">
                <span class="field-label">Sample ID</span>
                <input v-model="registerForm.sample_id" class="input" type="text" placeholder="defaults from filename" />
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
                <input v-model="registerForm.normalized_id" class="input" type="text" placeholder="defaults to sample ID" />
              </label>
              <label class="field">
                <span class="field-label">Group</span>
                <input v-model="registerForm.group" class="input" type="text" placeholder="optional" />
              </label>
            </div>
            <button class="btn btn-soft" type="submit" :disabled="busy === 'register'">
              {{ busy === 'register' ? 'Registering…' : 'Register sample' }}
            </button>
          </form>
        </div>

        <div class="table-scroll">
          <table class="wb-table">
            <thead>
              <tr>
                <th scope="col">Sample</th>
                <th scope="col">Role</th>
                <th scope="col">Polarity</th>
                <th scope="col">Group</th>
                <th scope="col">Normalized</th>
                <th scope="col">Size</th>
                <th scope="col">SHA-256</th>
                <th scope="col">Reference</th>
                <th scope="col">Actions</th>
              </tr>
            </thead>
            <tbody v-if="samples.length">
              <tr v-for="sample in samples" :key="sample.sample_id">
                <td><strong class="mono">{{ sample.sample_id }}</strong></td>
                <td>{{ sample.role }}</td>
                <td><span class="pill">{{ sample.polarity }}</span></td>
                <td>{{ sample.group || '—' }}</td>
                <td><span class="mono">{{ sample.normalized_id }}</span></td>
                <td><span class="mono">{{ fmtBytes(sample.bytes) }}</span></td>
                <td><span class="mono muted">{{ sample.sha256 ? sample.sha256.slice(0, 10) + '…' : '—' }}</span></td>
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
          <p v-if="!samples.length" class="table-empty">No samples yet. Upload or register at least two non-blank samples per active polarity for consensus.</p>
        </div>
        <p class="wb-hint">
          Consensus requires at least two non-blank samples per active polarity. Blank samples are excluded from
          consensus. A gated analysis snapshots samples into its design lock when created; later project sample edits
          affect new analyses only.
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
.wb-error, .wb-notice { display: flex; align-items: flex-start; gap: 6px; padding: 7px 9px; border-radius: 7px; font-size: 11px; line-height: 1.45; }
.wb-error { border: 1px solid #fecaca; background: var(--danger-soft); color: var(--danger); }
.wb-notice { border: 1px solid #bbf7d0; background: var(--success-soft); color: var(--success); }
.wb-empty { display: flex; flex-direction: column; align-items: center; gap: 5px; padding: 30px 14px; border: 1px dashed var(--line-strong); border-radius: 10px; color: var(--muted); font-size: 11px; text-align: center; background: var(--surface); }
.wb-empty--small { padding: 16px 12px; align-items: flex-start; text-align: left; }
.wb-empty strong { color: var(--ink-soft); }
.wb-empty p { margin: 0; line-height: 1.5; }
.design-forms { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 10px; margin-top: 11px; }
.design-card { display: flex; flex-direction: column; gap: 8px; padding: 10px; border: 1px solid var(--line); border-radius: 8px; background: var(--surface-muted); min-width: 0; }
.design-card h4 { display: flex; align-items: center; gap: 5px; color: var(--ink-strong); font-size: 11px; font-weight: 650; }
.field-grid { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 7px; }
.field { display: flex; flex-direction: column; gap: 3px; min-width: 0; }
.field--wide { grid-column: span 2; }
.field-label { color: var(--ink-soft); font-size: 9.5px; font-weight: 600; }
.input { width: 100%; min-height: 29px; padding: 4px 7px; border: 1px solid var(--line-strong); border-radius: 6px; background: #fff; color: var(--ink); font-size: 10.5px; }
.file-input { padding: 3px 5px; font-size: 10px; }
.file-input::file-selector-button { margin-right: 6px; border: 1px solid var(--line-strong); border-radius: 5px; background: var(--surface-muted); color: var(--ink-soft); font-size: 9.5px; padding: 3px 6px; cursor: pointer; }
.design-card .btn { align-self: flex-start; min-height: 29px; font-size: 10.5px; }
.table-scroll { margin-top: 11px; overflow: auto; border: 1px solid var(--line); border-radius: 8px; background: var(--surface); }
.wb-table { width: 100%; min-width: 760px; border-collapse: collapse; font-size: 10.5px; }
.wb-table th { padding: 6px 7px; border-bottom: 1px solid var(--line); background: var(--surface-muted); color: var(--muted); font-family: var(--font-mono); font-size: 8.5px; letter-spacing: 0.04em; text-align: left; text-transform: uppercase; white-space: nowrap; }
.wb-table td { padding: 6px 7px; border-bottom: 1px solid var(--line); color: var(--ink-soft); white-space: nowrap; }
.wb-table tbody tr:last-child td { border-bottom: 0; }
.pill { display: inline-flex; align-items: center; padding: 2px 6px; border-radius: 999px; background: var(--surface-sunken); color: var(--muted); font-family: var(--font-mono); font-size: 9px; font-weight: 600; line-height: 1.4; white-space: nowrap; }
.pill.tone-ok { background: var(--success-soft); color: var(--success); }
.pill.tone-bad { background: var(--danger-soft); color: var(--danger); }
.pill.tone-warn { background: var(--warning-soft); color: var(--warning); }
.pill.tone-muted { background: var(--surface-sunken); color: var(--muted); }
.link-btn { padding: 0; border: 0; background: none; color: var(--color-secondary); font-size: 10px; font-weight: 600; cursor: pointer; text-decoration: underline; }
.link-btn:disabled { opacity: 0.5; cursor: wait; }
.icon-btn { display: inline-flex; align-items: center; justify-content: center; width: 24px; height: 24px; border: 1px solid var(--line); border-radius: 6px; background: var(--surface); color: var(--muted); cursor: pointer; }
.icon-btn:hover:not(:disabled) { border-color: #fca5a5; color: var(--danger); }
.icon-btn:disabled { opacity: 0.5; cursor: wait; }
.muted { color: var(--faint); }
.table-empty { padding: 18px 12px; color: var(--muted); font-size: 11px; text-align: center; }
.wb-hint { margin-top: 8px; color: var(--faint); font-size: 10px; line-height: 1.5; }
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
@media (max-width: 1000px) { .design-forms { grid-template-columns: minmax(0, 1fr); } }
@media (max-width: 620px) { .field-grid { grid-template-columns: repeat(2, minmax(0, 1fr)); } .field--wide { grid-column: 1 / -1; } .meta-grid { grid-template-columns: minmax(0, 1fr); } }
</style>
