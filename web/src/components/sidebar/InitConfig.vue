<script setup>
import { computed, ref } from 'vue'
import {
  PhArrowClockwise,
  PhCheckCircle,
  PhDownloadSimple,
  PhFileCsv,
  PhFolderOpen,
  PhSparkle,
  PhUploadSimple,
  PhWarningCircle,
} from '@phosphor-icons/vue'
import {
  addRawFiles,
  applySampleSheet,
  loadDemoDataset,
  pushToast,
  workspace,
} from '../../store/workspace'
import { downloadSampleTemplate, readSampleSheetFile } from '../../utils/sampleSheet'
import { fmtNum } from '../../utils/format'

defineProps({ tab: { type: String, default: 'data' } })

const rawInput = ref()
const sheetInput = ref()
const dragging = ref(false)

const samples = computed(() => workspace.samples)
const totalSizeGB = computed(() => samples.value.reduce((sum, sample) => sum + (Number(sample.sizeMB) || 0), 0) / 1024)
const mappedCount = computed(() => samples.value.filter((sample) => sample.group && sample.group !== 'Unassigned').length)
const unassigned = computed(() => samples.value.length - mappedCount.value)
const groupSummary = computed(() => {
  const counts = {}
  for (const sample of samples.value) counts[sample.group || 'Unassigned'] = (counts[sample.group || 'Unassigned'] || 0) + 1
  return ['QC', 'Blank', 'C12', 'C13', 'IS', 'Unassigned']
    .filter((key) => counts[key])
    .map((key) => `${key} ${counts[key]}`)
    .join(' · ')
})
function addFiles(files) {
  const count = addRawFiles(files)
  if (!count && files?.length) {
    pushToast({ title: 'Files already present', message: 'Those file names are already in this project.', tone: 'neutral' })
  }
}

function onRawChange(event) {
  addFiles(event.target.files)
  event.target.value = ''
}

function onDrop(event) {
  dragging.value = false
  addFiles(event.dataTransfer?.files)
}

async function onSheetChange(event) {
  const file = event.target.files?.[0]
  event.target.value = ''
  if (!file) return
  try {
    const parsed = await readSampleSheetFile(file)
    applySampleSheet(parsed.rows, parsed.fileName)
  } catch (error) {
    pushToast({ title: 'Sample sheet not applied', message: String(error?.message || error), tone: 'warning' })
  }
}

function setPolarity(value) {
  workspace.params.project.polarity = value
  workspace.project.polarity = value
  for (const sample of workspace.samples) {
    sample.polarity = value
    if (sample.path) sample.path = sample.path.replace(/mzml\/(neg|pos)\//, `mzml/${value === 'positive' ? 'pos' : 'neg'}/`)
  }
}

function loadDemo() {
  loadDemoDataset()
}
</script>

<template>
  <div v-if="tab === 'data'" class="sb-pane">
    <div class="sb-group">
      <div class="sb-group-title">Working directory</div>
      <label class="sb-field">
        <span class="sb-label">Project workspace <small>local path</small></span>
        <span class="sb-input-affix">
          <PhFolderOpen :size="14" aria-hidden="true" />
          <input v-model="workspace.project.path" class="sb-input is-mono" type="text" spellcheck="false" placeholder="~/IsoMetAtlas/projects/…" autocomplete="off" />
        </span>
        <span class="sb-hint">Runs, manifests and exports are written here. Created on the first run.</span>
      </label>
    </div>

    <div class="sb-group">
      <div class="sb-group-title">Raw LC–MS files</div>
      <label
        class="sb-dropzone"
        :class="{ 'is-dragging': dragging }"
        @dragover.prevent="dragging = true"
        @dragleave.prevent="dragging = false"
        @drop.prevent="onDrop"
      >
        <input ref="rawInput" type="file" multiple accept=".mzML,.mzml" aria-label="Add mzML raw files" @change="onRawChange" />
        <span class="sb-dropzone-icon" aria-hidden="true"><PhUploadSimple :size="17" weight="bold" /></span>
        <strong>{{ samples.length ? 'Drop more mzML files here' : 'Drop centroided mzML files here' }}</strong>
        <small>or <span class="sb-browse">browse files</span> · vendor RAW must be converted first</small>
      </label>

      <div v-if="samples.length" class="sb-file-summary">
        <span class="sb-file-summary-copy">
          <PhCheckCircle :size="13" weight="fill" aria-hidden="true" />
          {{ samples.length }} mzML files loaded
          <small>{{ samples[0]?.fileName }}{{ samples.length > 1 ? ' …' : '' }}</small>
        </span>
        <span class="sb-file-summary-size mono">{{ fmtNum(totalSizeGB, 2) }} GB</span>
      </div>
      <div v-else class="sb-warning">
        <PhWarningCircle :size="14" weight="fill" aria-hidden="true" />
        <span>No raw files yet. Add mzML files or load the demo dataset before validating.</span>
      </div>
    </div>

    <div class="sb-group">
      <div class="sb-group-title">Sample information</div>
      <div class="sb-summary">
        <div class="sb-summary-head">
          <span class="sb-summary-title"><PhFileCsv :size="14" weight="bold" aria-hidden="true" /> {{ workspace.sampleSheetName || 'No sample sheet' }}</span>
          <span class="sb-summary-tag">{{ mappedCount }} / {{ samples.length }} mapped</span>
        </div>
        <div class="sb-summary-grid single-col">
          <div class="sb-summary-cell">
            <span>Roles</span>
            <strong :title="groupSummary">{{ groupSummary || '—' }}</strong>
          </div>
          <div class="sb-summary-cell">
            <span>Injection order</span>
            <strong>{{ samples.length ? 'recorded for all samples' : '—' }}</strong>
          </div>
        </div>
      </div>

      <div class="sb-link-row">
        <label class="sb-link-btn">
          <input ref="sheetInput" type="file" accept=".csv,.tsv,.txt" class="sr-only" aria-label="Upload sample sheet CSV or TSV" @change="onSheetChange" />
          <PhUploadSimple :size="13" weight="bold" aria-hidden="true" /> Upload sample sheet
        </label>
        <button class="sb-link-btn" type="button" @click="downloadSampleTemplate">
          <PhDownloadSimple :size="13" weight="bold" aria-hidden="true" /> Download template
        </button>
      </div>

      <div v-if="unassigned" class="sb-warning">
        <PhWarningCircle :size="14" weight="fill" aria-hidden="true" />
        <span>{{ unassigned }} file{{ unassigned === 1 ? '' : 's' }} still need a group and role. Upload a sample sheet with <code>sample_id, group, role, tissue, replicate, injection</code>.</span>
      </div>
      <div v-else-if="samples.length" class="sb-info">
        <PhCheckCircle :size="14" weight="fill" aria-hidden="true" />
        <span>All {{ samples.length }} samples are mapped to a role. Sample sheet is editable as CSV before validating.</span>
      </div>

      <button v-if="workspace.datasetSource !== 'demo'" class="sb-link-btn" type="button" @click="loadDemo">
        <PhSparkle :size="13" weight="fill" aria-hidden="true" /> Load the 29-file demo dataset
      </button>
    </div>

    <div v-if="workspace.datasetSource === 'demo'" class="sb-info">
      <PhSparkle :size="14" weight="fill" aria-hidden="true" />
      <span>Demo inputs follow the real full-C18 negative-mode design: 3 blanks, 1 IS, 7 QC, 9 ¹²C and 9 ¹³C samples. All charts and results are simulated illustrative fixtures, not real analysis output.</span>
    </div>
  </div>

  <div v-else class="sb-pane">
    <div class="sb-group">
      <div class="sb-group-title">Acquisition</div>
      <div class="sb-field">
        <span class="sb-label">Acquisition mode</span>
        <div class="sb-segmented sb-segmented-wide" role="group" aria-label="Acquisition mode">
          <button type="button" :class="{ 'is-active': workspace.params.project.acquisition === 'DDA' }" @click="workspace.params.project.acquisition = 'DDA'">DDA</button>
          <button type="button" disabled title="DIA is outside the v1 preview" :class="{ 'is-active': workspace.params.project.acquisition === 'DIA' }">DIA <span class="soon">soon</span></button>
        </div>
        <span class="sb-hint">DDA data provide the MS1–MS2 links needed for light / heavy mirror evidence.</span>
      </div>

      <div class="sb-field">
        <span class="sb-label">Polarity</span>
        <div class="sb-segmented sb-segmented-wide" role="group" aria-label="Ionisation polarity">
          <button type="button" :class="{ 'is-active': workspace.params.project.polarity === 'negative' }" @click="setPolarity('negative')">Negative · ESI−</button>
          <button type="button" :class="{ 'is-active': workspace.params.project.polarity === 'positive' }" @click="setPolarity('positive')">Positive · ESI+</button>
        </div>
        <span class="sb-hint">The demo report is negative mode. Switching polarity marks the step for re-validation.</span>
      </div>
    </div>

    <div class="sb-group">
      <div class="sb-group-title">Preflight checks</div>
      <div class="sb-toggle-row">
        <span class="sb-toggle-copy"><strong>Inspect MS2 precursor metadata</strong><small>Flag scans without precursor m/z or charge.</small></span>
        <button class="sb-switch" :class="{ 'is-on': workspace.params.project.checkPrecursor }" type="button" role="switch" :aria-checked="workspace.params.project.checkPrecursor" aria-label="Inspect MS2 precursor metadata" @click="workspace.params.project.checkPrecursor = !workspace.params.project.checkPrecursor"></button>
      </div>
      <div class="sb-toggle-row">
        <span class="sb-toggle-copy"><strong>Require role mapping</strong><small>Treat unassigned samples as an advisory before validation.</small></span>
        <button class="sb-switch" :class="{ 'is-on': workspace.params.project.strictRoles }" type="button" role="switch" :aria-checked="workspace.params.project.strictRoles" aria-label="Require sample role mapping" @click="workspace.params.project.strictRoles = !workspace.params.project.strictRoles"></button>
      </div>
    </div>

    <div class="sb-group">
      <div class="sb-group-title">Expected input contract</div>
      <div class="sb-summary">
        <div class="sb-readonly-row"><span>Raw format</span><strong>centroided mzML</strong></div>
        <div class="sb-readonly-row"><span>Retention time</span><strong>seconds</strong></div>
        <div class="sb-readonly-row"><span>Polarity branch</span><strong class="mono">{{ workspace.params.project.polarity === 'positive' ? 'positive' : 'negative' }}</strong></div>
        <div class="sb-readonly-row"><span>Sample sheet</span><strong>CSV / TSV</strong></div>
      </div>
      <div class="sb-info">
        <PhArrowClockwise :size="14" weight="bold" aria-hidden="true" />
        <span>Validation is a browser preflight in this preview. Full mzML parsing and spectrum checks execute with OpenMS once peak picking starts.</span>
      </div>
    </div>
  </div>
</template>

<style scoped>
.soon {
  display: inline-block;
  margin-left: 3px;
  border: 1px solid var(--side-line-strong);
  border-radius: 4px;
  padding: 0 3px;
  color: var(--side-muted);
  font-size: 7px;
  font-weight: 600;
  letter-spacing: 0.04em;
  vertical-align: 1px;
  text-transform: uppercase;
}

.sb-segmented > button:disabled {
  opacity: 0.45;
}

.sb-file-list {
  max-height: 92px;
}

.sb-file-summary {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  border: 1px solid var(--side-line);
  border-radius: 9px;
  background: rgba(255, 255, 255, 0.035);
  padding: 7px 9px;
}

.sb-file-summary-copy {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 4px;
  min-width: 0;
  color: var(--side-soft);
  font-size: 10.5px;
  font-weight: 600;
}

.sb-file-summary-copy svg {
  color: var(--teal-bright);
}

.sb-file-summary-copy small {
  overflow: hidden;
  max-width: 170px;
  color: var(--side-muted);
  font-family: var(--font-mono);
  font-size: 8.8px;
  font-weight: 400;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.sb-file-summary-size {
  flex: none;
  color: #93c5fd;
  font-size: 9px;
}

.single-col {
  grid-template-columns: 1fr;
}

.single-col .sb-summary-cell strong {
  white-space: normal;
  overflow: visible;
  text-overflow: clip;
}

.sb-link-btn input[type='file'] {
  position: absolute;
  width: 1px;
  height: 1px;
  opacity: 0;
  pointer-events: none;
}
</style>
