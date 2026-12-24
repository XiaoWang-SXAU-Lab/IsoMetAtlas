<script setup>
import { computed, ref } from 'vue'
import {
  PhArrowsLeftRight,
  PhArrowClockwise,
  PhCheckCircle,
  PhDownloadSimple,
  PhFileCsv,
  PhFiles,
  PhFlask,
  PhFolderOpen,
  PhGraph,
  PhInfo,
  PhPath,
  PhPulse,
  PhShieldCheck,
  PhSparkle,
  PhTreeStructure,
  PhUploadSimple,
  PhWarningCircle,
  PhWaveform,
} from '@phosphor-icons/vue'
import {
  addRawFiles,
  applySampleSheet,
  loadReferenceDataset,
  pushToast,
  workspace,
} from '../../store/workspace'
import { downloadSampleTemplate, readSampleSheetFile } from '../../utils/sampleSheet'
import { fmtInt, fmtNum, fmtSci } from '../../utils/format'

defineProps({ tab: { type: String, default: 'data' } })

const stepId = computed(() => workspace.activeStep)
const samples = computed(() => workspace.samples || [])
const project = computed(() => workspace.project || {})
const peak = computed(() => workspace.results.peak || {})
const qc = computed(() => workspace.results.qc || {})
const pairing = computed(() => workspace.results.pairing || {})
const network = computed(() => workspace.results.network || {})
const annotation = computed(() => workspace.results.annotation || {})
const pathway = computed(() => workspace.results.pathway || {})
const peakMetrics = computed(() => peak.value.metrics || {})
const qcMetrics = computed(() => qc.value.metrics || {})
const pairingMetrics = computed(() => pairing.value.metrics || {})
const networkMetrics = computed(() => network.value.metrics || {})
const annotationMetrics = computed(() => annotation.value.metrics || {})
const pathwayMetrics = computed(() => pathway.value.metrics || {})
const tuning = computed(() => peak.value.tuning || [])
const selectedPair = computed(() => pairing.value.selected || {})
const selectedCluster = computed(() => network.value.selected || {})
const selectedAnnotation = computed(() => annotation.value.selected || {})

const dragging = ref(false)
const totalSizeGB = computed(() => samples.value.reduce((sum, s) => sum + (Number(s.sizeMB) || 0), 0) / 1024)
const mappedCount = computed(() => samples.value.filter((s) => s.group && s.group !== 'Unassigned').length)
const unassigned = computed(() => samples.value.length - mappedCount.value)
const groupSummary = computed(() => {
  const counts = {}
  for (const sample of samples.value) counts[sample.group || 'Unassigned'] = (counts[sample.group || 'Unassigned'] || 0) + 1
  return ['QC', 'Blank', 'C12', 'C13', 'IS', 'Unassigned']
    .filter((key) => counts[key])
    .map((key) => `${key} ${counts[key]}`)
    .join(' · ')
})
const groupFor = computed(() => Object.fromEntries(samples.value.map((s) => [s.id, s.group])))
const validationSummary = computed(() => workspace.validation?.summary || null)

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

function loadReference() {
  loadReferenceDataset()
}

function profileLabel(profile) {
  return (
    {
      baseline: 'Baseline',
      ppm8: 'ppm 8',
      width3_20: 'Width 3–20 s',
      sn5: 'S/N 5',
    }[profile.id] || profile.label || profile.id
  )
}

function profileChange(profile) {
  return (
    {
      baseline: 'Original CentWave settings',
      ppm8: 'Mass tolerance 15 → 8 ppm',
      width3_20: 'Peak width 5–30 → 3–20 s',
      sn5: 'Threshold 10 → 5',
    }[profile.id] || ''
  )
}

function evidenceStatusLabel(value) {
  return (
    {
      ms2_hit: 'MS2-level',
      ms2_carbon_conflict: 'MS2 C-conflict',
      ms1_only_hit: 'MS1-only',
      ms1_carbon_conflict: 'MS1 C-conflict',
      none: 'Unannotated',
    }[value] || value || '—'
  )
}

// Small human descriptions for the selected network node/edge while the
// interactive selection lives in the main chart card.
const selectedClusterNode = computed(() => {
  const selected = selectedCluster.value
  const id = selected.selectedNodeId
  return (selected.nodes || []).find((node) => node.id === id) || (selected.contextNodes || []).find((node) => node.id === id) || null
})
</script>

<template>
  <!-- =====================================================================
       STEP 01 · PROJECT INITIALIZATION
  ====================================================================== -->
  <div v-if="stepId === 'project' && tab === 'data'" class="sb-pane">
    <div class="sb-group">
      <div class="sb-group-title">Working directory</div>
      <label class="sb-field">
        <span class="sb-label">Reference workspace <small>local path</small></span>
        <span class="sb-input-affix">
          <PhFolderOpen :size="14" aria-hidden="true" />
          <input v-model="workspace.project.path" class="sb-input is-mono" type="text" spellcheck="false" autocomplete="off" />
        </span>
        <span class="sb-hint">Real legacy evidence workspace. Results are stored and read-only in this preview.</span>
      </label>
    </div>

    <div class="sb-group">
      <div class="sb-group-title">Real mzML runs</div>
      <div class="sb-file-list">
        <div v-for="sample in samples" :key="sample.id" class="sb-file">
          <span>{{ sample.fileName }}</span>
          <span>{{ fmtNum(sample.sizeMB, 1) }} MB</span>
        </div>
      </div>
      <div v-if="samples.length" class="sb-summary">
        <div class="sb-summary-head">
          <span class="sb-summary-title"><PhFiles :size="14" weight="bold" aria-hidden="true" /> {{ samples.length }} files loaded</span>
          <span class="sb-summary-tag">{{ fmtNum(totalSizeGB, 2) }} GB</span>
        </div>
        <div class="sb-summary-grid single-col">
          <div class="sb-summary-cell">
            <span>Roles</span>
            <strong>{{ groupSummary || '—' }}</strong>
          </div>
        </div>
      </div>
      <label
        class="sb-dropzone"
        :class="{ 'is-dragging': dragging }"
        @dragover.prevent="dragging = true"
        @dragleave.prevent="dragging = false"
        @drop.prevent="onDrop"
      >
        <input type="file" multiple accept=".mzML,.mzml" aria-label="Add mzML raw files" @change="onRawChange" />
        <span class="sb-dropzone-icon" aria-hidden="true"><PhUploadSimple :size="17" weight="bold" /></span>
        <strong>Add local mzML files</strong>
        <small>or <span class="sb-browse">browse files</span> · the stored real evidence below is not recomputed</small>
      </label>
    </div>

    <div class="sb-group">
      <div class="sb-group-title">Sample metadata</div>
      <div class="sb-summary">
        <div class="sb-summary-head">
          <span class="sb-summary-title"><PhFileCsv :size="14" weight="bold" aria-hidden="true" /> {{ workspace.sampleSheetName || 'No sample sheet' }}</span>
          <span class="sb-summary-tag">{{ mappedCount }} / {{ samples.length }} mapped</span>
        </div>
        <div class="sb-summary-grid single-col">
          <div class="sb-summary-cell">
            <span>Real sample roles</span>
            <strong>{{ groupSummary || '—' }}</strong>
          </div>
          <div class="sb-summary-cell">
            <span>Injection order</span>
            <strong>BK_05 → QC_01 → C12 leaf → C13 leaf</strong>
          </div>
        </div>
      </div>
      <div class="sb-link-row">
        <label class="sb-link-btn">
          <input type="file" accept=".csv,.tsv,.txt" class="sr-only" aria-label="Upload sample sheet CSV or TSV" @change="onSheetChange" />
          <PhUploadSimple :size="13" weight="bold" aria-hidden="true" /> Upload sample sheet
        </label>
        <button class="sb-link-btn" type="button" @click="downloadSampleTemplate">
          <PhDownloadSimple :size="13" weight="bold" aria-hidden="true" /> Template
        </button>
      </div>
      <div v-if="unassigned" class="sb-warning">
        <PhWarningCircle :size="14" weight="fill" aria-hidden="true" />
        <span>{{ unassigned }} file{{ unassigned === 1 ? '' : 's' }} still need a group and role. Upload a sample sheet with <code>sample_id, group, role, tissue, replicate, injection</code>.</span>
      </div>
    </div>

    <div class="sb-group">
      <div class="sb-group-title">Scope of this real export</div>
      <div class="sb-warning">
        <PhWarningCircle :size="14" weight="fill" aria-hidden="true" />
        <span><strong>4 of 29</strong> negative-mode runs. The full C18 manifest includes <code>ISNEG</code>; this legacy evidence export does not.</span>
      </div>
      <div class="sb-info">
        <PhInfo :size="14" weight="fill" aria-hidden="true" />
        <span>Single pooled QC injection (<code>QC_01</code>). QC–QC reproducibility and drift are not estimable — no synthetic values are substituted.</span>
      </div>
    </div>

    <button v-if="workspace.datasetSource !== 'reference'" class="sb-link-btn" type="button" @click="loadReference">
      <PhSparkle :size="13" weight="fill" aria-hidden="true" /> Load the real 4-run reference dataset
    </button>
    <div v-else class="sb-info">
      <PhCheckCircle :size="14" weight="fill" aria-hidden="true" />
      <span>Real evidence active · {{ fmtInt(peakMetrics.features) }} features · {{ fmtInt(networkMetrics.nodes) }} network nodes · {{ fmtInt(annotationMetrics.accepted) }} accepted library annotations.</span>
    </div>
  </div>

  <div v-else-if="stepId === 'project' && tab === 'params'" class="sb-pane">
    <div class="sb-group">
      <div class="sb-group-title">Reference acquisition</div>
      <div class="sb-summary">
        <div class="sb-readonly-row"><span>Acquisition mode</span><strong>DDA · MS1 + MS2</strong></div>
        <div class="sb-readonly-row"><span>Polarity</span><strong>Negative · ESI−</strong></div>
        <div class="sb-readonly-row"><span>Chromatography</span><strong>C18 · Orbitrap</strong></div>
        <div class="sb-readonly-row"><span>Organism</span><strong>{{ project.species || 'Glycine max' }}</strong></div>
        <div class="sb-readonly-row"><span>Legacy pipeline</span><strong>xcms CentWave + tidymass</strong></div>
      </div>
    </div>

    <div class="sb-group">
      <div class="sb-group-title">Evidence scope</div>
      <div class="sb-summary">
        <div class="sb-readonly-row"><span>Reference subset</span><strong class="mono">4 runs · negative mode</strong></div>
        <div class="sb-readonly-row"><span>Full C18 manifest</span><strong class="mono">29 neg · includes ISNEG</strong></div>
        <div class="sb-readonly-row"><span>QC injections in subset</span><strong class="mono">1 · QC_01</strong></div>
        <div class="sb-readonly-row"><span>Evidence schema</span><strong class="mono">{{ project.evidenceSchema || 'isometatlas-dashboard-1' }}</strong></div>
      </div>
      <div class="sb-info">
        <PhShieldCheck :size="14" weight="fill" aria-hidden="true" />
        <span>Files were parsed for scan counts and validation, but all charts, tables and traces are real stored legacy evidence; the browser does not rerun the analysis.</span>
      </div>
    </div>

    <div class="sb-group">
      <div class="sb-group-title">Validation state</div>
      <div v-if="validationSummary" class="sb-summary">
        <div class="sb-readonly-row"><span>Checks passed</span><strong class="mono">{{ validationSummary.passed }}</strong></div>
        <div class="sb-readonly-row"><span>Advisories</span><strong class="mono">{{ validationSummary.warnings }}</strong></div>
        <div class="sb-readonly-row"><span>Failed</span><strong class="mono">{{ validationSummary.failed }}</strong></div>
      </div>
      <div v-else class="sb-warning">
        <PhWarningCircle :size="14" weight="fill" aria-hidden="true" />
        <span>Not validated yet. Use “Validate raw inputs” below.</span>
      </div>
    </div>
    <div class="sb-info">
      <PhInfo :size="14" weight="fill" aria-hidden="true" />
      <span>Scope caveats: 4-run subset; ISNEG in full manifest only; single QC; no synthetic QC metrics; annotations are putative with no standards or FDR.</span>
    </div>
  </div>

  <!-- =====================================================================
       STEP 02 · PEAK PICKING
  ====================================================================== -->
  <div v-else-if="stepId === 'peak' && tab === 'data'" class="sb-pane">
    <div class="sb-group">
      <div class="sb-group-title">Real feature table</div>
      <div class="sb-summary">
        <div class="sb-summary-head">
          <span class="sb-summary-title"><PhWaveform :size="14" weight="bold" aria-hidden="true" /> Peak_table.csv</span>
          <span class="sb-summary-tag">legacy xcms</span>
        </div>
        <div class="sb-summary-grid">
          <div class="sb-summary-cell"><span>Feature rows</span><strong>{{ fmtInt(peakMetrics.features) }}</strong></div>
          <div class="sb-summary-cell"><span>Peak detections (Σ npeaks)</span><strong>{{ fmtInt(peakMetrics.peaks) }}</strong></div>
          <div class="sb-summary-cell"><span>Runs quantified</span><strong>4 real mzML</strong></div>
          <div class="sb-summary-cell"><span>In all four runs</span><strong>{{ fmtInt(peakMetrics.completeAcrossAll) }}</strong></div>
        </div>
      </div>
      <div class="sb-hint">Rows are real features grouped from the legacy feature table; sample columns are the real intensities for BK_05, ¹²C leaf, ¹³C leaf and QC_01.</div>
    </div>

    <div class="sb-group">
      <div class="sb-group-title">Parameter pilot</div>
      <div class="sb-summary">
        <div class="sb-summary-head">
          <span class="sb-summary-title"><PhFiles :size="14" weight="bold" aria-hidden="true" /> tuning-pilot-001</span>
          <span class="sb-summary-tag">48 CentWave tasks</span>
        </div>
        <div class="sb-options">
          <div class="sb-readonly-row"><span>Profiles</span><strong>4 · one factor each</strong></div>
          <div class="sb-readonly-row"><span>Windows</span><strong>early · middle · late (held-out)</strong></div>
          <div class="sb-readonly-row"><span>Retained</span><strong>baseline · not auto-applied</strong></div>
        </div>
      </div>
      <div class="sb-info">
        <PhInfo :size="14" weight="fill" aria-hidden="true" />
        <span>This was a one-factor sensitivity pilot, not a global optimum search. No alternative profile was applied automatically.</span>
      </div>
    </div>

    <div class="sb-group">
      <div class="sb-group-title">Files used</div>
      <div class="sb-summary">
        <div class="sb-readonly-row"><span>Feature table</span><strong class="mono">Peak_table.csv</strong></div>
        <div class="sb-readonly-row"><span>Pilot metrics</span><strong class="mono">tuning-pilot-001/metrics.csv</strong></div>
        <div class="sb-readonly-row"><span>Summary</span><strong class="mono">tuning-pilot-001-review/summary.csv</strong></div>
      </div>
    </div>
  </div>

  <div v-else-if="stepId === 'peak' && tab === 'params'" class="sb-pane">
    <div class="sb-group">
      <div class="sb-group-title">Baseline CentWave parameters</div>
      <div class="sb-summary">
        <div class="sb-readonly-row"><span>Mass tolerance</span><strong class="mono">15 ppm</strong></div>
        <div class="sb-readonly-row"><span>Peak width</span><strong class="mono">5–30 s</strong></div>
        <div class="sb-readonly-row"><span>S/N threshold</span><strong class="mono">10</strong></div>
        <div class="sb-readonly-row"><span>Noise</span><strong class="mono">500</strong></div>
        <div class="sb-readonly-row"><span>Prefilter</span><strong class="mono">3 scans / 500</strong></div>
        <div class="sb-readonly-row"><span>Integrate / mzdiff</span><strong class="mono">2 / 0.01</strong></div>
      </div>
      <div class="sb-hint">Baseline retained after the sensitivity pilot. These are stored legacy run settings.</div>
    </div>

    <div class="sb-group">
      <div class="sb-group-title">Real profiles tested</div>
      <div class="sb-options">
        <div v-for="profile in tuning" :key="profile.id" class="sb-option is-on">
          <span class="sb-option-box" aria-hidden="true"><PhCheckCircle v-if="profile.id === 'baseline'" :size="14" weight="fill" /></span>
          <span class="sb-option-copy">
            <strong>{{ profileLabel(profile) }} <small style="color: var(--side-muted); font-weight: 500">· {{ fmtInt(profile.biologicalPeaks) }} bio peaks</small></strong>
            <small>{{ profileChange(profile) }} · {{ fmtInt(profile.blankPeaks) }} blank peaks · {{ fmtInt(profile.edgeWarnings) }} edge warnings</small>
          </span>
        </div>
      </div>
      <div class="sb-info">
        <PhShieldCheck :size="14" weight="fill" aria-hidden="true" />
        <span>{{ peak.decision || 'Baseline retained. The pilot did not establish a better global profile; no profile was applied automatically.' }}</span>
      </div>
    </div>

    <div class="sb-group">
      <div class="sb-group-title">How to read the pilot</div>
      <div class="sb-summary">
        <div class="sb-readonly-row"><span>Evaluation windows</span><strong>40–180 · 300–600 · 720–900 s</strong></div>
        <div class="sb-readonly-row"><span>Late window</span><strong>held out</strong></div>
        <div class="sb-readonly-row"><span>S/N=5</span><strong>more peaks, more flags</strong></div>
        <div class="sb-readonly-row"><span>Width 3–20 s</span><strong>fewer baseline matches</strong></div>
      </div>
      <div class="sb-info">
        <PhInfo :size="14" weight="fill" aria-hidden="true" />
        <span>Peak counts and warning flags are review proxies, not validated error rates. Baseline was kept because no alternative was convincingly better.</span>
      </div>
    </div>
  </div>

  <!-- =====================================================================
       STEP 03 · DATA QC
  ====================================================================== -->
  <div v-else-if="stepId === 'qc' && tab === 'data'" class="sb-pane">
    <div class="sb-group">
      <div class="sb-group-title">Input table</div>
      <div class="sb-summary">
        <div class="sb-summary-head">
          <span class="sb-summary-title"><PhPulse :size="14" weight="bold" aria-hidden="true" /> Real sample intensities</span>
          <span class="sb-summary-tag">4 runs</span>
        </div>
        <div class="sb-summary-grid">
          <div class="sb-summary-cell"><span>Features</span><strong>{{ fmtInt(qcMetrics.features) }}</strong></div>
          <div class="sb-summary-cell"><span>Detected in all 4</span><strong>{{ fmtInt(qcMetrics.completeAll) }}</strong></div>
        </div>
      </div>
      <div class="sb-file-list">
        <div v-for="s in qc.table || []" :key="s.sample" class="sb-file">
          <span>{{ s.sample }}</span>
          <span>{{ fmtInt(s.features) }} features · {{ fmtNum(s.missingPct, 1) }}% missing</span>
        </div>
      </div>
    </div>

    <div class="sb-group">
      <div class="sb-group-title">Real design coverage</div>
      <div class="sb-summary">
        <div class="sb-readonly-row"><span>Blank</span><strong>BK_05 · 1 run</strong></div>
        <div class="sb-readonly-row"><span>Pooled QC</span><strong>QC_01 · 1 run</strong></div>
        <div class="sb-readonly-row"><span>¹²C light</span><strong>soybean-C12-leaf-1</strong></div>
        <div class="sb-readonly-row"><span>¹³C heavy</span><strong>soybean-C13-leaf-1</strong></div>
        <div class="sb-readonly-row"><span>ISNEG</span><strong>not in this export</strong></div>
      </div>
    </div>

    <div class="sb-warning">
      <PhWarningCircle :size="14" weight="fill" aria-hidden="true" />
      <span><strong>Single QC injection.</strong> QC–QC reproducibility and injection drift cannot be estimated from this 4-run export. No synthetic QC metrics are shown.</span>
    </div>
    <div class="sb-info">
      <PhInfo :size="14" weight="fill" aria-hidden="true" />
      <span>These are real sample-level diagnostics (correlation, completeness, blank/QC ratio), not a pass/fail QC gate.</span>
    </div>
  </div>

  <div v-else-if="stepId === 'qc' && tab === 'params'" class="sb-pane">
    <div class="sb-group">
      <div class="sb-group-title">Diagnostic definitions</div>
      <div class="sb-summary">
        <div class="sb-readonly-row"><span>Correlation</span><strong>Pearson r on log₁₀ intensity</strong></div>
        <div class="sb-readonly-row"><span>Feature scope</span><strong>shared detected features</strong></div>
        <div class="sb-readonly-row"><span>Completeness</span><strong>detected in 1–4 runs</strong></div>
        <div class="sb-readonly-row"><span>Blank / QC ratio</span><strong>both intensities &gt; 0</strong></div>
        <div class="sb-readonly-row"><span>Paired features</span><strong class="mono">{{ fmtInt(qcMetrics.pairedFeatureCount) }}</strong></div>
      </div>
    </div>

    <div class="sb-group">
      <div class="sb-group-title">Observed real diagnostics</div>
      <div class="sb-summary">
        <div class="sb-readonly-row"><span>Median pairwise r</span><strong class="mono">{{ fmtNum(qcMetrics.medianPairwiseCorrelation, 3) }}</strong></div>
        <div class="sb-readonly-row"><span>C12 leaf ↔ QC r</span><strong class="mono">{{ fmtNum(qcMetrics.c12QcCorrelation, 3) }}</strong></div>
        <div class="sb-readonly-row"><span>C13 leaf ↔ QC r</span><strong class="mono">{{ fmtNum(qcMetrics.c13QcCorrelation, 3) }}</strong></div>
        <div class="sb-readonly-row"><span>Median blank/QC ratio</span><strong class="mono">{{ fmtNum(qcMetrics.blankQcMedianRatio, 2) }}</strong></div>
        <div class="sb-readonly-row"><span>Blank ratio &lt; 0.05</span><strong class="mono">{{ fmtNum(qcMetrics.blankQcLowPct, 1) }}%</strong></div>
      </div>
    </div>

    <div class="sb-group">
      <div class="sb-group-title">Analytical caveats</div>
      <div class="sb-warning">
        <PhWarningCircle :size="14" weight="fill" aria-hidden="true" />
        <span>Blank-positive features are common in this legacy feature table (median blank/QC ≈ {{ fmtNum(qcMetrics.blankQcMedianRatio, 2) }}). That is a real limitation, not a passed QC gate.</span>
      </div>
      <div class="sb-info">
        <PhShieldCheck :size="14" weight="fill" aria-hidden="true" />
        <span>Only QC_01 is available, so reproducibility (CV, QC–QC correlation) and drift are explicitly not reported.</span>
      </div>
    </div>
  </div>

  <!-- =====================================================================
       STEP 04 · LIGHT–HEAVY PAIRING
  ====================================================================== -->
  <div v-else-if="stepId === 'pairing' && tab === 'data'" class="sb-pane">
    <div class="sb-group">
      <div class="sb-group-title">Real evidence tables</div>
      <div class="sb-summary">
        <div class="sb-summary-head">
          <span class="sb-summary-title"><PhArrowsLeftRight :size="14" weight="bold" aria-hidden="true" /> pairs.json</span>
          <span class="sb-summary-tag">legacy export</span>
        </div>
        <div class="sb-summary-grid">
          <div class="sb-summary-cell"><span>Pair rows</span><strong>{{ fmtInt(pairingMetrics.pairRows) }}</strong></div>
          <div class="sb-summary-cell"><span>Uniform candidates</span><strong>{{ fmtInt(pairingMetrics.candidates) }}</strong></div>
          <div class="sb-summary-cell"><span>Network-only hypotheses</span><strong>{{ fmtInt(pairingMetrics.networkHypotheses) }}</strong></div>
          <div class="sb-summary-cell"><span>With network support</span><strong>{{ fmtInt(pairingMetrics.withNetworkSupport) }}</strong></div>
        </div>
      </div>
    </div>

    <div class="sb-group">
      <div class="sb-group-title">Focused real pair</div>
      <div class="sb-summary">
        <div class="sb-summary-head">
          <span class="sb-summary-title"><PhSparkle :size="14" weight="fill" aria-hidden="true" /> {{ selectedPair.pairId || 'P01092' }} · {{ selectedPair.compound || 'daidzin' }}</span>
          <span class="sb-summary-tag">uniform candidate</span>
        </div>
        <div class="sb-readonly-row"><span>Light m/z</span><strong class="mono">{{ fmtNum(selectedPair.lightMz, 4) }}</strong></div>
        <div class="sb-readonly-row"><span>Heavy m/z</span><strong class="mono">{{ fmtNum(selectedPair.heavyMz, 4) }}</strong></div>
        <div class="sb-readonly-row"><span>RT / ¹³C count</span><strong class="mono">{{ fmtNum(selectedPair.rt, 1) }} s · {{ selectedPair.carbon }} C</strong></div>
        <div class="sb-readonly-row"><span>Label probability</span><strong class="mono">{{ fmtNum(selectedPair.labelP, 3) }}</strong></div>
        <div class="sb-readonly-row"><span>Evidence class</span><strong>{{ selectedPair.evidenceClass || '—' }}</strong></div>
        <div class="sb-readonly-row"><span>Network pair</span><strong class="mono">{{ selectedPair.networkPairId || '—' }}</strong></div>
      </div>
    </div>

    <div class="sb-info">
      <PhInfo :size="14" weight="fill" aria-hidden="true" />
      <span>EIC and MS1 traces are extracted from the real mzML files with native RT, ±8 ppm and ±30 s. The selected pair links to CL0007 in the feature network.</span>
    </div>
    <div class="sb-hint">Candidate evidence is putative; “network-only” hypotheses do not have a uniform extracted-envelope candidate.</div>
  </div>

  <div v-else-if="stepId === 'pairing' && tab === 'params'" class="sb-pane">
    <div class="sb-group">
      <div class="sb-group-title">Candidate evidence layers</div>
      <div class="sb-summary">
        <div v-for="layer in pairing.layers || []" :key="layer.id" class="sb-readonly-row">
          <span>{{ layer.label || layer.id }}</span>
          <strong class="mono">{{ fmtInt(layer.count) }}</strong>
        </div>
      </div>
      <div class="sb-hint">Layer counts cover all {{ fmtInt(pairingMetrics.pairRows) }} pair rows; the scatter and table focus on the {{ fmtInt(pairingMetrics.candidates) }} uniform candidates.</div>
    </div>

    <div class="sb-group">
      <div class="sb-group-title">Candidate annotation status</div>
      <div class="sb-summary">
        <div v-for="row in pairing.candidateStatus || []" :key="row.status" class="sb-readonly-row">
          <span>{{ row.label || evidenceStatusLabel(row.status) }}</span>
          <strong class="mono">{{ fmtInt(row.count) }}</strong>
        </div>
      </div>
    </div>

    <div class="sb-group">
      <div class="sb-group-title">Focused pair evidence</div>
      <div class="sb-summary">
        <div class="sb-readonly-row"><span>Mock (C12) area</span><strong class="mono">{{ fmtInt(selectedPair.mockArea) }}</strong></div>
        <div class="sb-readonly-row"><span>Label (C13) area</span><strong class="mono">{{ fmtInt(selectedPair.labelArea) }}</strong></div>
        <div class="sb-readonly-row"><span>QC area</span><strong class="mono">{{ fmtInt(selectedPair.qcArea) }}</strong></div>
        <div class="sb-readonly-row"><span>Blank area</span><strong class="mono">{{ selectedPair.blankArea == null ? '—' : fmtInt(selectedPair.blankArea) }}</strong></div>
        <div class="sb-readonly-row"><span>Annotation</span><strong>{{ selectedPair.annotationStatus || '—' }} · C{{ selectedPair.annotationCarbons ?? '—' }}</strong></div>
      </div>
    </div>

    <div class="sb-warning">
      <PhWarningCircle :size="14" weight="fill" aria-hidden="true" />
      <span>Legacy uniform-envelope candidates and network-only hypotheses use different evidence rules. They stay separate; neither is a confirmed metabolite identity.</span>
    </div>
    <div class="sb-info">
      <PhInfo :size="14" weight="fill" aria-hidden="true" />
      <span>Real trace settings: native mzML RT · ±8 ppm EIC · ±30 s window · MS1 window ±80 m/z (pairing).</span>
    </div>
  </div>

  <!-- =====================================================================
       STEP 05 · FEATURE NETWORK
  ====================================================================== -->
  <div v-else-if="stepId === 'network' && tab === 'data'" class="sb-pane">
    <div class="sb-group">
      <div class="sb-group-title">Real network export</div>
      <div class="sb-summary">
        <div class="sb-summary-head">
          <span class="sb-summary-title"><PhGraph :size="14" weight="bold" aria-hidden="true" /> network.json</span>
          <span class="sb-summary-tag">isometatlas-dashboard-1</span>
        </div>
        <div class="sb-summary-grid">
          <div class="sb-summary-cell"><span>Nodes</span><strong>{{ fmtInt(networkMetrics.nodes) }}</strong></div>
          <div class="sb-summary-cell"><span>Clusters</span><strong>{{ fmtInt(networkMetrics.clusters) }}</strong></div>
          <div class="sb-summary-cell"><span>Clustered nodes</span><strong>{{ fmtInt(networkMetrics.clusteredNodes) }}</strong></div>
          <div class="sb-summary-cell"><span>Singleton nodes</span><strong>{{ fmtInt(networkMetrics.singletons) }}</strong></div>
          <div class="sb-summary-cell"><span>Core edges</span><strong>{{ fmtInt(networkMetrics.coreEdges) }}</strong></div>
          <div class="sb-summary-cell"><span>Context edges</span><strong>{{ fmtInt(networkMetrics.contextEdges) }}</strong></div>
        </div>
      </div>
    </div>

    <div class="sb-group">
      <div class="sb-group-title">Focus cluster</div>
      <div class="sb-summary">
        <div class="sb-summary-head">
          <span class="sb-summary-title"><PhTreeStructure :size="14" weight="bold" aria-hidden="true" /> {{ selectedCluster.clusterId || 'CL0007' }}</span>
          <span class="sb-summary-tag">{{ selectedCluster.nodeCount || 8 }} nodes · {{ (selectedCluster.edges || []).length }} internal edges</span>
        </div>
        <div class="sb-readonly-row"><span>Selected node</span><strong class="mono">{{ selectedClusterNode?.label || 'M461T312_3_NEG' }}</strong></div>
        <div class="sb-readonly-row"><span>Annotation</span><strong>{{ selectedClusterNode?.compound || selectedAnnotation.metabolite || 'daidzin' }}</strong></div>
        <div class="sb-readonly-row"><span>Incident relations</span><strong>{{ (selectedCluster.incidentEdges || []).length }} · isotope/adduct/ISF</strong></div>
        <div class="sb-readonly-row"><span>Cluster node labels</span><strong class="mono">{{ (selectedCluster.nodes || []).slice(0, 3).map((n) => n.shortId || n.id).join(' · ') }}</strong></div>
      </div>
      <div class="sb-hint">Click a node in the graph to update this focus; choose an incident relation to redraw the A/B MS1 overlay. The graph shows this focused cluster plus real context neighbors, not all {{ fmtInt(networkMetrics.clusters) }} clusters.</div>
    </div>

    <div class="sb-group">
      <div class="sb-group-title">Real traces</div>
      <div class="sb-summary">
        <div class="sb-readonly-row"><span>EIC sample</span><strong>soybean-C12-leaf-1 (mock)</strong></div>
        <div class="sb-readonly-row"><span>EIC window</span><strong class="mono">±30 s · ±8 ppm</strong></div>
        <div class="sb-readonly-row"><span>MS1 overlay</span><strong>mock · ±300 m/z</strong></div>
        <div class="sb-readonly-row"><span>RT source</span><strong>native mzML seconds</strong></div>
      </div>
    </div>
  </div>

  <div v-else-if="stepId === 'network' && tab === 'params'" class="sb-pane">
    <div class="sb-group">
      <div class="sb-group-title">Legacy network rules</div>
      <div class="sb-summary">
        <div class="sb-readonly-row"><span>Cluster definition</span><strong>connected core isotope/adduct components</strong></div>
        <div class="sb-readonly-row"><span>ISF edges</span><strong>context · do not merge clusters</strong></div>
        <div class="sb-readonly-row"><span>Minimum cluster size</span><strong>2 features</strong></div>
        <div class="sb-readonly-row"><span>Largest cluster</span><strong>{{ networkMetrics.largestCluster }} features</strong></div>
        <div class="sb-readonly-row"><span>Recurrent-ion layer</span><strong>not in this export</strong></div>
      </div>
      <div class="sb-info">
        <PhShieldCheck :size="14" weight="fill" aria-hidden="true" />
        <span>Core edges are isotope/adduct relations; ISF context edges are shown separately and do not merge clusters. No recurrent-ion layer exists in the legacy network.</span>
      </div>
    </div>

    <div class="sb-group">
      <div class="sb-group-title">Edge evidence mix</div>
      <div class="sb-summary">
        <div v-for="row in network.evidence || []" :key="row.type" class="sb-readonly-row">
          <span>{{ row.type }}</span>
          <strong class="mono">{{ fmtInt(row.count) }} edges</strong>
        </div>
      </div>
      <div class="sb-hint">Counts cover all {{ fmtInt(networkMetrics.edges) }} edges, split across core and context. Type names come from the real legacy export.</div>
    </div>

    <div class="sb-group">
      <div class="sb-group-title">Focused inspection</div>
      <div class="sb-summary">
        <div class="sb-readonly-row"><span>Focus cluster</span><strong class="mono">{{ selectedCluster.clusterId || 'CL0007' }}</strong></div>
        <div class="sb-readonly-row"><span>Graph scope</span><strong>real cluster + context neighbor(s)</strong></div>
        <div class="sb-readonly-row"><span>EIC overlay</span><strong>selected node + up to 5 members</strong></div>
        <div class="sb-readonly-row"><span>MS1 relation</span><strong>A/B spectra with m/z markers</strong></div>
      </div>
      <div class="sb-info">
        <PhInfo :size="14" weight="fill" aria-hidden="true" />
        <span>Traces are real mzML extractions. EIC peaks come from summed MS1 intensity in ±8 ppm around each node m/z; apex MS1 spectra are top peaks within ±300 m/z.</span>
      </div>
    </div>
  </div>

  <!-- =====================================================================
       STEP 06 · METABOLITE ANNOTATION
  ====================================================================== -->
  <div v-else-if="stepId === 'annotation' && tab === 'data'" class="sb-pane">
    <div class="sb-group">
      <div class="sb-group-title">Real annotation evidence</div>
      <div class="sb-summary">
        <div class="sb-summary-head">
          <span class="sb-summary-title"><PhFlask :size="14" weight="bold" aria-hidden="true" /> annotations.json + mirror.json</span>
          <span class="sb-summary-tag">putative</span>
        </div>
        <div class="sb-summary-grid">
          <div class="sb-summary-cell"><span>Candidates</span><strong>{{ fmtInt(annotationMetrics.candidates) }}</strong></div>
          <div class="sb-summary-cell"><span>Accepted annotations</span><strong>{{ fmtInt(annotationMetrics.accepted) }}</strong></div>
          <div class="sb-summary-cell"><span>MS2-level</span><strong>{{ fmtInt(annotationMetrics.ms2Level) }}</strong></div>
          <div class="sb-summary-cell"><span>MS1-only</span><strong>{{ fmtInt(annotationMetrics.ms1Only) }}</strong></div>
          <div class="sb-summary-cell"><span>MS1 C-conflicts</span><strong>{{ fmtInt(annotationMetrics.ms1CarbonConflicts) }}</strong></div>
          <div class="sb-summary-cell"><span>Unannotated</span><strong>{{ fmtInt(annotationMetrics.unannotated) }}</strong></div>
        </div>
      </div>
    </div>

    <div class="sb-group">
      <div class="sb-group-title">Focused real annotation</div>
      <div class="sb-summary">
        <div class="sb-summary-head">
          <span class="sb-summary-title"><PhSparkle :size="14" weight="fill" aria-hidden="true" /> {{ selectedAnnotation.metabolite || 'daidzin' }} · {{ selectedAnnotation.nodeId ? 'CP26086' : 'C-019' }}</span>
          <span class="sb-summary-tag">{{ selectedAnnotation.source || 'PlantCyc-gma' }}</span>
        </div>
        <div class="sb-readonly-row"><span>Formula / carbons</span><strong class="mono">{{ selectedAnnotation.formula || '—' }} · C{{ selectedAnnotation.carbons ?? '—' }}</strong></div>
        <div class="sb-readonly-row"><span>Adduct</span><strong class="mono">{{ selectedAnnotation.adduct || '—' }}</strong></div>
        <div class="sb-readonly-row"><span>Observed m/z</span><strong class="mono">{{ fmtNum(selectedAnnotation.observedMz, 4) }}</strong></div>
        <div class="sb-readonly-row"><span>RT</span><strong class="mono">{{ fmtNum(selectedAnnotation.rt, 2) }} s</strong></div>
        <div class="sb-readonly-row"><span>Library score</span><strong class="mono">{{ fmtNum(selectedAnnotation.score, 3) }}</strong></div>
        <div class="sb-readonly-row"><span>Status</span><strong>{{ selectedAnnotation.confidence || 'MS2-level' }} · {{ selectedAnnotation.annotationStatus || 'ms2_hit' }}</strong></div>
        <div class="sb-readonly-row"><span>Library mirror</span><strong>{{ (selectedAnnotation.mirrorLibrary || []).length }} peaks</strong></div>
      </div>
    </div>

    <div class="sb-group">
      <div class="sb-group-title">Libraries searched</div>
      <div class="sb-summary">
        <div v-for="row in annotation.sources || []" :key="row.source" class="sb-readonly-row">
          <span>{{ row.source }}</span>
          <strong class="mono">{{ fmtInt(row.total ?? ((row.ms2 || 0) + (row.ms1Only || 0))) }}</strong>
        </div>
      </div>
      <div class="sb-hint">HMDB, MassBank, MoNA, KEGG-gmx and PlantCyc-gma were part of the legacy candidate search. Observed MS2 comes from the real mzML files.</div>
    </div>

    <div class="sb-warning">
      <PhWarningCircle :size="14" weight="fill" aria-hidden="true" />
      <span>Putative annotations only. There are no authentic standards, no FDR control and no independent validation. Do not treat a library match as a confirmed identity.</span>
    </div>
  </div>

  <div v-else-if="stepId === 'annotation' && tab === 'params'" class="sb-pane">
    <div class="sb-group">
      <div class="sb-group-title">Real evidence rules</div>
      <div class="sb-summary">
        <div class="sb-readonly-row"><span>Library search</span><strong>HMDB · MassBank · MoNA · KEGG-gmx · PlantCyc-gma</strong></div>
        <div class="sb-readonly-row"><span>MS2-level hits</span><strong class="mono">{{ fmtInt(annotationMetrics.ms2Level) }} · putative</strong></div>
        <div class="sb-readonly-row"><span>MS1-only hits</span><strong class="mono">{{ fmtInt(annotationMetrics.ms1Only) }} · top-20 candidate set</strong></div>
        <div class="sb-readonly-row"><span>MS1 carbon conflict</span><strong class="mono">{{ fmtInt(annotationMetrics.ms1CarbonConflicts) }} rejected</strong></div>
        <div class="sb-readonly-row"><span>Unannotated candidates</span><strong class="mono">{{ fmtInt(annotationMetrics.unannotated) }}</strong></div>
      </div>
      <div class="sb-info">
        <PhShieldCheck :size="14" weight="fill" aria-hidden="true" />
        <span>MS1 hits were filtered to formulas whose carbon count matches the ¹³C envelope model. MS2-level hits remain library-level evidence; carbon conflicts stay explicit.</span>
      </div>
    </div>

    <div class="sb-group">
      <div class="sb-group-title">MS2 mirror & provenance</div>
      <div class="sb-summary">
        <div class="sb-readonly-row"><span>Observed spectrum</span><strong>real mzML MS2 · apex window</strong></div>
        <div class="sb-readonly-row"><span>Precursor match</span><strong class="mono">±10 ppm · ±15 s</strong></div>
        <div class="sb-readonly-row"><span>Library spectrum</span><strong class="mono">{{ (selectedAnnotation.mirrorLibrary || []).length }} real peaks</strong></div>
        <div class="sb-readonly-row"><span>Library score</span><strong class="mono">{{ fmtNum(selectedAnnotation.score, 3) }} (real source score)</strong></div>
        <div class="sb-readonly-row"><span>Reference compound</span><strong class="mono">{{ selectedAnnotation.libraryId || 'plantcyc_gma_ms2' }}</strong></div>
      </div>
      <div class="sb-hint">The real legacy export does not record a ClassyFire class; no chemical taxonomy is fabricated here.</div>
    </div>

    <div class="sb-group">
      <div class="sb-group-title">Interpretation boundary</div>
      <div class="sb-warning">
        <PhWarningCircle :size="14" weight="fill" aria-hidden="true" />
        <span>{{ (annotation.limitations || ['Putative library annotations; no standards, no FDR, no independent validation.'])[0] }}</span>
      </div>
      <div class="sb-info">
        <PhInfo :size="14" weight="fill" aria-hidden="true" />
        <span>All counts and scores are from the real legacy annotation/ evidence export. No synthetic values are substituted.</span>
      </div>
    </div>
  </div>

  <!-- =====================================================================
       STEP 07 · FUNCTIONAL / PATHWAY ANNOTATION
  ====================================================================== -->
  <div v-else-if="stepId === 'pathway' && tab === 'data'" class="sb-pane">
    <div class="sb-group">
      <div class="sb-group-title">Real mapping input</div>
      <div class="sb-summary">
        <div class="sb-summary-head">
          <span class="sb-summary-title"><PhPath :size="14" weight="bold" aria-hidden="true" /> KEGG-gmx · legacy library</span>
          <span class="sb-summary-tag">derived ORA</span>
        </div>
        <div class="sb-summary-grid">
          <div class="sb-summary-cell"><span>Accepted annotations</span><strong>{{ fmtInt(pathwayMetrics.annotatedMetabolites) }}</strong></div>
          <div class="sb-summary-cell"><span>Mapped to KEGG-gmx IDs</span><strong>{{ fmtInt(pathwayMetrics.mappedMetabolites) }}</strong></div>
          <div class="sb-summary-cell"><span>Pathways tested</span><strong>{{ fmtInt(pathwayMetrics.pathwaysTested) }}</strong></div>
          <div class="sb-summary-cell"><span>Significant FDR &lt; 0.05</span><strong>{{ fmtInt(pathwayMetrics.significantPathways) }}</strong></div>
        </div>
      </div>
      <div class="sb-hint">Real accepted annotations were matched to the legacy KEGG-gmx compound/pathway catalogue ({{ fmtInt(pathway.backgroundSize || 1308) }} pathway-mapped compounds, {{ fmtInt(pathway.pathwayCount || 106) }} pathways).</div>
    </div>

    <div class="sb-group">
      <div class="sb-group-title">Top real pathway signal</div>
      <div class="sb-summary">
        <div class="sb-readonly-row"><span>Top pathway</span><strong>{{ pathwayMetrics.topPathway || '—' }}</strong></div>
        <div class="sb-readonly-row"><span>Hits / pathway size</span><strong class="mono">{{ pathway.enrichment?.[0]?.hits ?? '—' }} / {{ pathway.enrichment?.[0]?.pathwaySize ?? '—' }}</strong></div>
        <div class="sb-readonly-row"><span>FDR</span><strong class="mono">{{ pathway.enrichment?.[0]?.fdr != null ? fmtSci(pathway.enrichment[0].fdr) : '—' }}</strong></div>
        <div class="sb-readonly-row"><span>Functional categories</span><strong>{{ fmtInt(pathwayMetrics.categoryCount) }} · KEGG groups</strong></div>
      </div>
    </div>

    <div class="sb-warning">
      <PhWarningCircle :size="14" weight="fill" aria-hidden="true" />
      <span><strong>ClassyFire was not run</strong> in the legacy pipeline. Chemical taxonomy is unavailable; the class view shows KEGG pathway functional categories instead.</span>
    </div>
    <div class="sb-info">
      <PhInfo :size="14" weight="fill" aria-hidden="true" />
      <span>Pathway over-representation is a descriptive, real-data derivation (hypergeometric test, BH-adjusted). It does not establish pathway flux, direction or causality.</span>
    </div>
  </div>

  <div v-else class="sb-pane">
    <div class="sb-group">
      <div class="sb-group-title">Derived ORA method</div>
      <div class="sb-summary">
        <div class="sb-readonly-row"><span>Foreground</span><strong class="mono">{{ fmtInt(pathwayMetrics.mappedMetabolites) }} mapped accepted metabolites</strong></div>
        <div class="sb-readonly-row"><span>Background</span><strong class="mono">{{ fmtInt(pathway.backgroundSize || 1308) }} KEGG-gmx mapped compounds</strong></div>
        <div class="sb-readonly-row"><span>Test</span><strong>hypergeometric over-representation</strong></div>
        <div class="sb-readonly-row"><span>Adjustment</span><strong>Benjamini–Hochberg</strong></div>
        <div class="sb-readonly-row"><span>Significance</span><strong class="mono">FDR &lt; 0.05</strong></div>
      </div>
      <div class="sb-info">
        <PhShieldCheck :size="14" weight="fill" aria-hidden="true" />
        <span>{{ pathway.method || 'Accepted annotations mapped to KEGG-gmx pathways; hypergeometric ORA with BH FDR; background = all pathway-mapped KEGG-gmx compounds.' }}</span>
      </div>
    </div>

    <div class="sb-group">
      <div class="sb-group-title">Background & scope</div>
      <div class="sb-summary">
        <div class="sb-readonly-row"><span>Library</span><strong>MetMiner-KEGG-gmx-001</strong></div>
        <div class="sb-readonly-row"><span>Pathway catalogue</span><strong>{{ fmtInt(pathway.pathwayCount || 106) }} real KEGG-gmx pathways</strong></div>
        <div class="sb-readonly-row"><span>Annotation basis</span><strong>legacy putative accepted set</strong></div>
        <div class="sb-readonly-row"><span>Chemical class</span><strong>ClassyFire not run</strong></div>
        <div class="sb-readonly-row"><span>Interpretation</span><strong>descriptive, not causal</strong></div>
      </div>
    </div>

    <div class="sb-group">
      <div class="sb-group-title">Caveats</div>
      <div class="sb-warning">
        <PhWarningCircle :size="14" weight="fill" aria-hidden="true" />
        <span>Only {{ fmtInt(pathwayMetrics.mappedMetabolites) }} of {{ fmtInt(pathwayMetrics.annotatedMetabolites) }} accepted annotations map to KEGG-gmx pathway compounds; {{ fmtInt((pathwayMetrics.annotatedMetabolites || 0) - (pathwayMetrics.mappedMetabolites || 0)) }} do not map by exact name or KEGG ID. The derived ORA is exploratory and depends on those annotations.</span>
      </div>
      <div class="sb-info">
        <PhTreeStructure :size="14" weight="bold" aria-hidden="true" />
        <span>Functional categories are a navigation aid derived from KEGG pathway names; they are not ClassyFire chemical classes.</span>
      </div>
    </div>
  </div>
</template>

<style scoped>
.single-col {
  grid-template-columns: 1fr;
}

.single-col .sb-summary-cell strong {
  white-space: normal;
  overflow: visible;
  text-overflow: clip;
}

.sb-file-list {
  max-height: 116px;
}

.sb-link-btn input[type='file'] {
  position: absolute;
  width: 1px;
  height: 1px;
  opacity: 0;
  pointer-events: none;
}

.sb-option.is-on {
  cursor: default;
}

.sb-option.is-on:hover {
  border-color: rgba(96, 165, 250, 0.36);
  background: rgba(96, 165, 250, 0.085);
}
</style>
