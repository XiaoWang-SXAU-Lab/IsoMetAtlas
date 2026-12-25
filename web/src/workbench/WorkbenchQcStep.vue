<script setup>
import { computed, ref, watch } from 'vue'
import { PhArrowClockwise, PhWarningCircle } from '@phosphor-icons/vue'
import ChartCard from '../components/charts/ChartCard.vue'
import { api } from '../api'
import { baseGrid, categoryAxis, chartTheme, tooltip, valueAxis } from '../charts/theme'
import { qcFilterPresetMeta } from './qcFilterPresets'

const props = defineProps({
  run: { type: Object, default: null },
  workflow: { type: Object, default: null },
  filterPreset: { type: String, default: 'full' },
})

const loading = ref(false)
const error = ref('')
const qc = ref(null)
const preview = ref({})
const previewLoading = ref(false)
const previewError = ref('')
let seq = 0
let previewSeq = 0

const qcStep = computed(() => props.workflow?.steps?.find((step) => step.step_key === 'qc_assessment') || null)
const available = computed(() => Boolean(qc.value?.available))
const summary = computed(() => qc.value?.summary || null)
const polarities = computed(() => Object.entries(summary.value?.polarities || {}))
const selectedPresetMeta = computed(() => qcFilterPresetMeta(props.filterPreset))
const previewPolarities = computed(() => {
  const config = String(props.run?.config?.polarity || '').toLowerCase()
  if (config === 'both') return ['neg', 'pos']
  if (config === 'neg' || config === 'pos') return [config]
  return ['neg', 'pos']
})
const previewRows = computed(() =>
  previewPolarities.value
    .map((pol) => ({ pol, data: preview.value[pol] || null }))
    .filter((entry) => entry.data),
)
const appliedFilters = computed(() => Object.entries(qc.value?.filtered || {}))

async function loadPreview() {
  if (!props.run?.id) return
  const requestId = ++previewSeq
  previewLoading.value = true
  previewError.value = ''
  try {
    const entries = await Promise.all(
      previewPolarities.value.map(async (pol) => [
        pol,
        await api.getQcFilterPreview(props.run.id, {
          polarity: pol,
          preset: props.filterPreset || 'full',
        }),
      ]),
    )
    if (requestId !== previewSeq) return
    const next = {}
    for (const [pol, result] of entries) next[pol] = result
    preview.value = next
  } catch (err) {
    if (requestId !== previewSeq) return
    preview.value = {}
    previewError.value = String(err?.message || err)
  } finally {
    if (requestId === previewSeq) previewLoading.value = false
  }
}

function activeThresholds(filterSummary) {
  const options = filterSummary?.options || {}
  const items = []
  if (options.min_qc_fraction > 0) items.push(`QC fraction ≥ ${options.min_qc_fraction}`)
  if (options.min_c12_fraction > 0) items.push(`C12 fraction ≥ ${options.min_c12_fraction}`)
  if (options.min_c13_fraction > 0) items.push(`C13 fraction ≥ ${options.min_c13_fraction}`)
  if (options.min_labeled_group_fraction > 0) items.push(`Labeled-group fraction ≥ ${options.min_labeled_group_fraction}`)
  if (options.min_biological_fraction > 0) items.push(`Biological fraction ≥ ${options.min_biological_fraction}`)
  if (options.min_bio_median_intensity > 0) items.push(`Biological median intensity ≥ ${fmtInt(options.min_bio_median_intensity)}`)
  if (options.min_bio_median_quantile > 0) items.push(`Biological median intensity ≥ q${Math.round(options.min_bio_median_quantile * 100)}`)
  if (options.max_blank_fraction < 1) items.push(`Blank hit fraction ≤ ${options.max_blank_fraction}`)
  if (options.max_blank_ratio !== null && options.max_blank_ratio !== undefined) items.push(`Blank ratio ≤ ${options.max_blank_ratio}`)
  if (filterSummary?.blank_featurexml?.length) items.push(`Blank match: ${options.blank_mz_tol_ppm} ppm / ${options.blank_rt_tol_seconds} s · ${filterSummary.blank_featurexml.length} blank file${filterSummary.blank_featurexml.length === 1 ? '' : 's'}`)
  return items
}

function droppedTotal(filterSummary) {
  return Number(filterSummary?.counts?.dropped_by_filter?.any || 0)
}

function droppedShare(filterSummary) {
  const featuresIn = Number(filterSummary?.counts?.features_in || 0)
  return featuresIn > 0 ? droppedTotal(filterSummary) / featuresIn : 0
}

function blankSummary(filterSummary) {
  const options = filterSummary?.options || {}
  if (options.max_blank_fraction < 1) return `no blank hit (> ${options.max_blank_fraction})`
  if (options.max_blank_ratio !== null && options.max_blank_ratio !== undefined) return `blank ratio ≤ ${options.max_blank_ratio}`
  return 'disabled'
}

function filterDropOption(pol, filterSummary) {
  const drops = filterSummary?.counts?.dropped_by_filter || {}
  const keys = ['qc_fraction', 'labeled_group_fraction', 'biological_fraction', 'c12_fraction', 'c13_fraction', 'intensity', 'blank_fraction', 'blank_ratio']
  const labels = []
  const values = []
  for (const key of keys) {
    const value = Number(drops[key] || 0)
    if (!value) continue
    labels.push(key.replace(/_/g, ' '))
    values.push(value)
  }
  if (!labels.length) return null
  return {
    animationDuration: 400,
    grid: baseGrid({ top: 8, bottom: 28, left: 132, right: 44 }),
    tooltip: tooltip({ trigger: 'axis', axisPointer: { type: 'shadow' } }),
    xAxis: valueAxis({
      min: 0,
      name: 'Features dropped',
      nameTextStyle: { color: chartTheme.muted, fontSize: 9 },
      splitNumber: 3,
      axisLabel: { color: chartTheme.muted, fontSize: 9, fontFamily: "'JetBrains Mono Variable', monospace" },
    }),
    yAxis: categoryAxis({
      data: labels,
      axisLabel: { color: chartTheme.inkSoft, fontSize: 9.5 },
    }),
    series: [
      {
        name: 'Dropped features',
        type: 'bar',
        barMaxWidth: 14,
        itemStyle: { color: chartTheme.rose, borderRadius: [0, 3, 3, 0] },
        label: { show: true, position: 'right', color: chartTheme.muted, fontSize: 9, fontFamily: "'JetBrains Mono Variable', monospace" },
        data: values,
      },
    ],
  }
}

async function loadQc() {
  if (!props.run?.id) return
  const requestId = ++seq
  loading.value = true
  error.value = ''
  try {
    const data = await api.getRunQC(props.run.id)
    if (requestId !== seq) return
    qc.value = data
  } catch (err) {
    if (requestId !== seq) return
    qc.value = null
    error.value = String(err?.message || err)
  } finally {
    if (requestId === seq) loading.value = false
  }
}

function fmtInt(value) {
  const n = Number(value)
  return Number.isFinite(n) ? new Intl.NumberFormat('en-US').format(n) : '—'
}

function fmtNum(value, digits = 2) {
  const n = Number(value)
  return Number.isFinite(n) ? n.toFixed(digits) : '—'
}

function fmtPct(value, digits = 1) {
  const n = Number(value)
  return Number.isFinite(n) ? `${(n * 100).toFixed(digits)}%` : '—'
}

function fmtFraction(value) {
  const n = Number(value)
  return Number.isFinite(n) ? `${(n * 100).toFixed(1)}%` : '—'
}

function fmtIntensity(value) {
  const n = Number(value)
  if (!Number.isFinite(n) || n <= 0) return '—'
  if (n >= 1e9) return `${(n / 1e9).toFixed(2)}B`
  if (n >= 1e6) return `${(n / 1e6).toFixed(1)}M`
  if (n >= 1e3) return `${(n / 1e3).toFixed(1)}K`
  return n.toFixed(0)
}

function sampleTone(role) {
  if (role === 'qc') return 'ok'
  if (role === 'blank') return 'muted'
  if (role === 'label') return 'warn'
  if (role === 'mock') return 'info'
  return 'muted'
}

function sampleColor(role) {
  if (role === 'qc') return chartTheme.teal
  if (role === 'blank') return chartTheme.slate
  if (role === 'label') return chartTheme.orange
  if (role === 'mock') return chartTheme.sky
  return chartTheme.violet
}

function correlationOption(polSummary) {
  const matrix = polSummary?.correlation_matrix
  const samples = matrix?.samples || []
  if (samples.length < 2 || !Array.isArray(matrix.values)) return null
  const values = []
  for (let i = 0; i < samples.length; i++) {
    for (let j = 0; j < samples.length; j++) {
      values.push([j, i, Number(matrix.values[i]?.[j] ?? 0)])
    }
  }
  return {
    animationDuration: 400,
    grid: { left: 84, right: 16, top: 10, bottom: 78 },
    tooltip: tooltip({
      trigger: 'item',
      formatter: (params) => {
        const [x, y, value] = params.value || []
        const a = samples[y]
        const b = samples[x]
        return `${a?.sample_id} (${a?.role}) × ${b?.sample_id} (${b?.role})<br/>Pearson r (log1p): ${Number(value).toFixed(3)}`
      },
    }),
    xAxis: categoryAxis({
      type: 'category',
      data: samples.map((sample) => sample.sample_id),
      axisLabel: { color: chartTheme.inkSoft, fontSize: 9, rotate: 28, interval: 0, width: 70, overflow: 'truncate' },
      splitArea: { show: false },
    }),
    yAxis: categoryAxis({
      type: 'category',
      data: samples.map((sample) => `${sample.sample_id} · ${sample.role}`),
      inverse: true,
      axisLabel: { color: chartTheme.inkSoft, fontSize: 9, width: 76, overflow: 'truncate' },
      splitArea: { show: false },
    }),
    visualMap: {
      min: -1,
      max: 1,
      calculable: false,
      orient: 'horizontal',
      left: 'center',
      bottom: 4,
      itemWidth: 10,
      itemHeight: 90,
      text: ['+1', '−1'],
      textStyle: { color: chartTheme.muted, fontSize: 8.5 },
      inRange: { color: ['#e11d48', '#f8fafc', '#2563eb'] },
    },
    series: [
      {
        name: 'Pearson r',
        type: 'heatmap',
        data: values,
        label: {
          show: true,
          color: chartTheme.ink,
          fontSize: 8.5,
          formatter: (params) => Number(params.value?.[2] ?? 0).toFixed(2),
        },
        emphasis: { itemStyle: { borderColor: '#0f1b33', borderWidth: 1 } },
      },
    ],
  }
}

function completenessOption(polSummary) {
  const rows = polSummary?.detection_completeness || []
  const sampleCount = (polSummary?.samples || []).length
  if (!rows.length || !sampleCount) return null
  return {
    animationDuration: 400,
    grid: baseGrid({ top: 14, bottom: 32, left: 56, right: 20 }),
    tooltip: tooltip({
      trigger: 'axis',
      axisPointer: { type: 'shadow' },
      formatter: (params) => {
        const row = rows[params?.[0]?.dataIndex]
        return row ? `Detected in ${row.detected_samples} / ${sampleCount} samples<br/>features: ${fmtInt(row.features)}` : ''
      },
    }),
    xAxis: categoryAxis({
      name: 'samples detected',
      nameLocation: 'middle',
      nameGap: 21,
      nameTextStyle: { color: chartTheme.muted, fontSize: 9 },
      data: rows.map((row) => `${row.detected_samples}/${sampleCount}`),
    }),
    yAxis: valueAxis({ name: 'features', nameTextStyle: { color: chartTheme.muted, fontSize: 9 } }),
    series: [
      {
        name: 'Features',
        type: 'bar',
        barMaxWidth: 34,
        data: rows.map((row) => ({
          value: Number(row.features || 0),
          itemStyle: {
            color: row.detected_samples === sampleCount ? chartTheme.teal : row.detected_samples <= 1 ? chartTheme.faint : chartTheme.sky,
            borderRadius: [3, 3, 0, 0],
          },
        })),
        label: { show: true, position: 'top', color: chartTheme.muted, fontSize: 8.5, formatter: (params) => fmtInt(params.value) },
      },
    ],
  }
}

function blankRatioOption(polSummary) {
  const bins = polSummary?.blank_ratio_histogram || []
  if (!bins.length || !bins.some((bin) => Number(bin.count) > 0)) return null
  return {
    animationDuration: 400,
    grid: baseGrid({ top: 16, bottom: 48, left: 54, right: 18 }),
    tooltip: tooltip({
      trigger: 'axis',
      axisPointer: { type: 'shadow' },
      formatter: (params) => {
        const bin = bins[params?.[0]?.dataIndex]
        return bin ? `blank / non-blank mean intensity ratio ${bin.label}<br/>features: ${fmtInt(bin.count)}` : ''
      },
    }),
    xAxis: categoryAxis({
      name: 'blank / non-blank mean intensity ratio',
      nameLocation: 'middle',
      nameGap: 34,
      nameTextStyle: { color: chartTheme.muted, fontSize: 9 },
      data: bins.map((bin) => bin.label),
      axisLabel: { color: chartTheme.inkSoft, fontSize: 8.5, rotate: 24, interval: 0 },
    }),
    yAxis: valueAxis({ name: 'features', nameTextStyle: { color: chartTheme.muted, fontSize: 9 } }),
    series: [
      {
        name: 'Features',
        type: 'bar',
        barMaxWidth: 36,
        data: bins.map((bin) => ({
          value: Number(bin.count || 0),
          itemStyle: {
            color: bin.high_blank ? chartTheme.orange : String(bin.label).startsWith('0') ? chartTheme.slate : chartTheme.teal,
            borderRadius: [3, 3, 0, 0],
          },
        })),
        label: { show: true, position: 'top', color: chartTheme.muted, fontSize: 8.5, formatter: (params) => fmtInt(params.value) },
      },
    ],
  }
}

function detectionOption(polSummary) {
  const samples = polSummary?.samples || []
  if (!samples.length) return null
  return {
    animationDuration: 400,
    grid: baseGrid({ top: 12, bottom: 30, left: 118, right: 38 }),
    tooltip: tooltip({ trigger: 'axis', axisPointer: { type: 'shadow' } }),
    xAxis: valueAxis({ min: 0, max: 100, name: 'Detected (%)', nameTextStyle: { color: chartTheme.muted, fontSize: 9 } }),
    yAxis: categoryAxis({
      data: samples.map((sample) => sample.sample_id),
      axisLabel: { color: chartTheme.inkSoft, fontSize: 10, width: 106, overflow: 'truncate' },
    }),
    series: [
      {
        name: 'Detected features',
        type: 'bar',
        barMaxWidth: 16,
        data: samples.map((sample) => ({
          value: Math.max(0, (1 - Number(sample.missing_fraction || 0)) * 100),
          itemStyle: { color: sampleColor(sample.role), borderRadius: [0, 3, 3, 0] },
        })),
        label: {
          show: true,
          position: 'right',
          color: chartTheme.muted,
          fontSize: 9,
          formatter: (params) => `${Number(params.value).toFixed(1)}%`,
        },
      },
    ],
  }
}

watch(
  () => [props.run?.id, props.filterPreset, previewPolarities.value.join('|')],
  () => loadPreview(),
  { immediate: true },
)

watch(
  () => [props.run?.id, qcStep.value?.state, qcStep.value?.attempt],
  () => loadQc(),
  { immediate: true },
)
</script>

<template>
  <div class="qc-step">
    <p v-if="error" class="wb-error" role="alert">
      <PhWarningCircle :size="15" weight="fill" aria-hidden="true" /> Could not load QC assessment: {{ error }}
    </p>
    <p v-else-if="loading && !qc" class="wb-empty">Loading QC assessment…</p>
    <div v-else-if="qc && !available" class="wb-empty">
      <strong>QC assessment not generated yet.</strong>
      <p>{{ qc.reason || 'Run Step 3 from the sidebar to compute QC metrics from the consensus table.' }}</p>
    </div>
    <template v-else-if="qc && available && summary">
      <div class="qc-head">
        <div>
          <p class="wb-kicker">Step 3 · QC &amp; feature assessment</p>
          <h3>QC assessment <span class="muted">({{ fmtInt(summary.polarities ? Object.keys(summary.polarities).length : 0) }} polarit{{ Object.keys(summary.polarities || {}).length === 1 ? 'y' : 'ies' }})</span></h3>
          <p>{{ summary.note }}</p>
        </div>
        <button class="btn btn-soft" type="button" :disabled="loading" @click="loadQc">
          <PhArrowClockwise :size="13" weight="bold" :class="{ spin: loading }" aria-hidden="true" /> Refresh QC
        </button>
      </div>

      <div v-for="[pol, polSummary] in polarities" :key="pol" class="qc-polarity">
        <div class="qc-stats">
          <article class="qc-stat">
            <span>Polarity</span>
            <strong class="mono">{{ pol }}</strong>
            <small>{{ fmtInt(polSummary.features_total) }} consensus features</small>
          </article>
          <article class="qc-stat">
            <span>QC replicates</span>
            <strong class="mono">{{ polSummary.qc_replicates?.status === 'computable' ? `${polSummary.qc_replicates.n_qc} QC` : 'Not computable' }}</strong>
            <small v-if="polSummary.qc_replicates?.status === 'computable'">median CV {{ fmtNum(polSummary.qc_replicates.cv_median_percent, 1) }}% · {{ fmtPct(polSummary.qc_replicates.fraction_cv_le_30) }} CV ≤ 30%</small>
            <small v-else>{{ polSummary.qc_replicates?.reason }}</small>
          </article>
          <article class="qc-stat">
            <span>QC correlation</span>
            <strong class="mono">{{ polSummary.qc_replicates?.status === 'computable' ? fmtNum(polSummary.qc_replicates.correlation_median, 3) : '—' }}</strong>
            <small>{{ polSummary.qc_replicates?.status === 'computable' ? `median Pearson (log1p), ${polSummary.qc_replicates.correlation_pairs} pair(s)` : 'Requires ≥2 QC samples' }}</small>
          </article>
          <article class="qc-stat">
            <span>Blank signal</span>
            <strong class="mono">{{ polSummary.blank?.status === 'computable' ? fmtFraction(polSummary.blank.blank_signal_fraction ?? 0) : 'Not computable' }}</strong>
            <small v-if="polSummary.blank?.status === 'computable'">{{ polSummary.blank.n_blank }} blank / {{ polSummary.blank.n_nonblank }} non-blank · median blank/non-blank ratio {{ fmtFraction(polSummary.blank.blank_over_nonblank_median_ratio ?? 0) }}</small>
            <small v-else>{{ polSummary.blank?.reason }}</small>
          </article>
        </div>

        <div class="qc-grid">
          <article class="wb-panel">
            <header class="wb-panel-head">
              <div>
                <h4>Sample detection &amp; missingness</h4>
                <p>Role counts: {{ Object.entries(polSummary.role_counts || {}).map(([role, count]) => `${role} ${count}`).join(' · ') }}</p>
              </div>
            </header>
            <div class="table-scroll">
              <table class="qc-table">
                <thead>
                  <tr>
                    <th scope="col">Sample</th>
                    <th scope="col">Role</th>
                    <th scope="col">Detected</th>
                    <th scope="col">Missing</th>
                    <th scope="col">Median intensity</th>
                  </tr>
                </thead>
                <tbody>
                  <tr v-for="sample in polSummary.samples || []" :key="sample.sample_id">
                    <td><span class="mono">{{ sample.sample_id }}</span></td>
                    <td><span class="pill" :class="'tone-' + sampleTone(sample.role)">{{ sample.role }}</span></td>
                    <td><span class="mono">{{ fmtInt(sample.detected_features) }}</span></td>
                    <td><span class="mono">{{ fmtPct(sample.missing_fraction) }}</span></td>
                    <td><span class="mono">{{ fmtIntensity(sample.median_intensity) }}</span></td>
                  </tr>
                </tbody>
              </table>
            </div>
          </article>
          <ChartCard
            v-if="detectionOption(polSummary)"
            :title="`Detected features by sample · ${pol}`"
            subtitle="Per-sample fraction of consensus features with non-zero intensity (color by role)."
            :option="detectionOption(polSummary)"
            height="240px"
            :zoomable="false"
            :chart-aria-label="`Detected feature fraction by sample for ${pol}`"
          />
        </div>

        <div class="qc-chart-grid" v-if="correlationOption(polSummary) || completenessOption(polSummary) || blankRatioOption(polSummary)">
          <ChartCard
            v-if="correlationOption(polSummary)"
            :title="`Sample correlation matrix · ${pol}`"
            subtitle="Pairwise Pearson r on log1p consensus intensity across all samples · diagonal = 1 · blue positive, red negative."
            :option="correlationOption(polSummary)"
            height="310px"
            :zoomable="false"
            :chart-aria-label="`Sample correlation heatmap for ${pol}`"
          />
          <ChartCard
            v-if="completenessOption(polSummary)"
            :title="`Feature detection completeness · ${pol}`"
            :subtitle="`Consensus features by number of samples with non-zero intensity · ${fmtInt(polSummary.features_total)} features`"
            :option="completenessOption(polSummary)"
            height="310px"
            :zoomable="false"
            :chart-aria-label="`Feature detection completeness histogram for ${pol}`"
          />
          <ChartCard
            v-if="blankRatioOption(polSummary)"
            class="qc-chart-wide"
            :title="`Blank / non-blank intensity ratio · ${pol}`"
            subtitle="Per-feature blank mean vs non-blank mean intensity across samples detected in non-blank samples · orange = blank at or above non-blank."
            :option="blankRatioOption(polSummary)"
            height="270px"
            :zoomable="false"
            :chart-aria-label="`Blank versus non-blank intensity ratio histogram for ${pol}`"
          />
        </div>
      </div>

      <div v-if="summary.limits?.length" class="wb-panel qc-limits">
        <h4>Assessment boundaries</h4>
        <ul>
          <li v-for="item in summary.limits" :key="item">{{ item }}</li>
        </ul>
      </div>
    </template>

    <section class="wb-panel qc-filter-panel" aria-labelledby="qc-filter-preview-title">
      <header class="qc-filter-head">
        <div>
          <p class="wb-kicker">QC filter preset preview</p>
          <h4 id="qc-filter-preview-title">{{ selectedPresetMeta.label }}</h4>
          <p>{{ selectedPresetMeta.detail }}</p>
        </div>
        <button class="btn btn-soft" type="button" :disabled="previewLoading" @click="loadPreview">
          <PhArrowClockwise :size="13" weight="bold" :class="{ spin: previewLoading }" aria-hidden="true" /> Refresh preview
        </button>
      </header>

      <p v-if="appliedFilters.length" class="qc-applied">
        <span class="qc-applied-label">Applied at QC run:</span>
        <span v-for="[pol, filterSummary] in appliedFilters" :key="pol" class="pill tone-ok">
          {{ pol }} · {{ filterSummary.preset }} · {{ fmtInt(filterSummary.counts.features_in) }} → {{ fmtInt(filterSummary.counts.features_out) }} features
        </span>
      </p>

      <p v-if="previewError" class="wb-error" role="alert">
        <PhWarningCircle :size="15" weight="fill" aria-hidden="true" /> Could not preview filter preset: {{ previewError }}
      </p>
      <p v-else-if="previewLoading && !previewRows.length" class="wb-empty">Computing filter preview against the consensus table…</p>
      <p v-else-if="!previewRows.length" class="wb-empty">Consensus features are not available yet; approve/run Step 2 first.</p>

      <div v-for="entry in previewRows" :key="entry.pol" class="qc-preview-block">
        <p v-if="!entry.data.available" class="wb-empty">
          <strong>{{ entry.pol }} preview unavailable.</strong>
          <span>{{ entry.data.reason }}</span>
        </p>
        <template v-else>
          <div class="qc-stats">
            <article class="qc-stat">
              <span>Preset / polarity</span>
              <strong class="mono">{{ entry.data.preset }} · {{ entry.pol }}</strong>
              <small>{{ entry.data.summary.counts.invalid_rows }} malformed row(s) preserved; unfiltered consensus is never modified.</small>
            </article>
            <article class="qc-stat">
              <span>Features after filter</span>
              <strong class="mono">{{ fmtInt(entry.data.summary.counts.features_out) }}</strong>
              <small>
                of {{ fmtInt(entry.data.summary.counts.features_in) }} ·
                dropped {{ fmtInt(droppedTotal(entry.data.summary)) }} ({{ fmtPct(droppedShare(entry.data.summary)) }})
              </small>
            </article>
            <article class="qc-stat">
              <span>Intensity floor</span>
              <strong class="mono">{{ entry.data.summary.intensity_threshold.effective_floor > 0 ? fmtIntensity(entry.data.summary.intensity_threshold.effective_floor) : 'None' }}</strong>
              <small v-if="entry.data.summary.intensity_threshold.quantile_value > 0">q{{ Math.round((entry.data.summary.options.min_bio_median_quantile || 0) * 100) }} quantile {{ fmtIntensity(entry.data.summary.intensity_threshold.quantile_value) }} · {{ fmtInt(entry.data.summary.intensity_threshold.positive_biological_medians) }} positive medians</small>
              <small v-else>No biological median intensity threshold.</small>
            </article>
            <article class="qc-stat">
              <span>Blank filter</span>
              <strong class="mono">{{ blankSummary(entry.data.summary) }}</strong>
              <small>
                {{ entry.data.summary.blank_featurexml?.length || 0 }} blank featureXML file(s)
                <template v-if="entry.data.summary.blank_featurexml?.length"> · {{ entry.data.summary.options.blank_mz_tol_ppm }} ppm / {{ entry.data.summary.options.blank_rt_tol_seconds }} s</template>
              </small>
            </article>
          </div>

          <div class="qc-filter-detail">
            <ChartCard
              v-if="filterDropOption(entry.pol, entry.data.summary)"
              :title="`Dropped features by rule · ${entry.pol}`"
              subtitle="Preview counts per filter rule; rules can overlap, so bars are not additive."
              :option="filterDropOption(entry.pol, entry.data.summary)"
              height="220px"
              :zoomable="false"
              :chart-aria-label="`Dropped feature counts by filter rule for ${entry.pol}`"
            />
            <p v-else class="qc-no-drops">No features would be dropped by this preset.</p>
            <div class="qc-filter-notes">
              <p>
                <strong>Preview only.</strong>
                Run this QC step to write <code>qc/filtered/{{ entry.pol }}/filtered-consensus.tsv</code>,
                <code>filter-audit.csv</code> and <code>filter-summary.json</code>. Downstream steps then use the
                filtered consensus view; the original Step 2 consensus remains intact.
              </p>
              <details v-if="activeThresholds(entry.data.summary).length">
                <summary>Effective thresholds ({{ activeThresholds(entry.data.summary).length }})</summary>
                <ul>
                  <li v-for="item in activeThresholds(entry.data.summary)" :key="item">{{ item }}</li>
                </ul>
              </details>
              <details>
                <summary>Dropped by rule (overlapping counts)</summary>
                <ul>
                  <li v-for="[key, value] in Object.entries(entry.data.summary.counts.dropped_by_filter || {})" :key="key">
                    {{ key.replace(/_/g, ' ') }}: {{ fmtInt(value) }}
                  </li>
                </ul>
              </details>
            </div>
          </div>
        </template>
      </div>
    </section>
  </div>
</template>

<style scoped>
.qc-step { display: flex; flex-direction: column; gap: 12px; min-width: 0; }
.wb-head { display: flex; align-items: flex-start; justify-content: space-between; gap: 10px; }
.qc-head { display: flex; align-items: flex-start; justify-content: space-between; gap: 10px; }
.qc-head h3 { margin-top: 2px; color: var(--ink-strong); font-size: 13px; font-weight: 650; }
.qc-head p { margin-top: 2px; color: var(--muted); font-size: 10.5px; line-height: 1.45; }
.wb-kicker { color: var(--teal-deep); font-family: var(--font-mono); font-size: 9px; font-weight: 600; letter-spacing: 0.06em; text-transform: uppercase; }
.wb-head .btn, .qc-head .btn { min-height: 28px; font-size: 10px; }
.wb-error { display: flex; align-items: flex-start; gap: 6px; padding: 7px 9px; border: 1px solid #fecaca; border-radius: 7px; background: var(--danger-soft); color: var(--danger); font-size: 11px; }
.wb-empty { padding: 24px 14px; border: 1px dashed var(--line-strong); border-radius: 10px; background: var(--surface); color: var(--muted); font-size: 11px; text-align: center; }
.wb-empty strong { display: block; color: var(--ink-soft); }
.wb-empty p { margin: 3px 0 0; }
.qc-polarity { display: flex; flex-direction: column; gap: 10px; }
.qc-stats { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 8px; }
.qc-stat { display: flex; flex-direction: column; gap: 2px; padding: 9px 10px; border: 1px solid var(--line); border-radius: 9px; background: var(--surface); }
.qc-stat span { color: var(--muted); font-size: 9px; font-weight: 600; letter-spacing: 0.03em; text-transform: uppercase; }
.qc-stat strong { color: var(--ink-strong); font-size: 15px; font-weight: 650; line-height: 1.3; }
.qc-stat small { color: var(--faint); font-size: 9.5px; line-height: 1.4; }
.qc-grid { display: grid; grid-template-columns: minmax(0, 1.12fr) minmax(0, 0.88fr); gap: 10px; align-items: start; }
.qc-chart-grid { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 10px; align-items: start; }
.qc-chart-grid .qc-chart-wide { grid-column: 1 / -1; }
.wb-panel { min-width: 0; padding: 12px; border: 1px solid var(--line); border-radius: 10px; background: var(--surface); }
.wb-panel-head h4 { color: var(--ink-strong); font-size: 12px; font-weight: 650; }
.wb-panel-head p { margin-top: 2px; color: var(--faint); font-size: 10px; line-height: 1.4; }
.table-scroll { margin-top: 9px; overflow: auto; border: 1px solid var(--line); border-radius: 8px; }
.qc-table { width: 100%; min-width: 520px; border-collapse: collapse; font-size: 10.5px; }
.qc-table th { padding: 6px 8px; border-bottom: 1px solid var(--line); background: var(--surface-muted); color: var(--muted); font-family: var(--font-mono); font-size: 8.5px; letter-spacing: 0.04em; text-align: left; text-transform: uppercase; white-space: nowrap; }
.qc-table td { padding: 6px 8px; border-bottom: 1px solid var(--line); color: var(--ink-soft); white-space: nowrap; }
.qc-table tbody tr:last-child td { border-bottom: 0; }
.pill { display: inline-flex; padding: 2px 6px; border-radius: 999px; background: var(--surface-sunken); color: var(--muted); font-family: var(--font-mono); font-size: 9px; font-weight: 600; line-height: 1.4; }
.pill.tone-ok { background: var(--success-soft); color: var(--success); }
.pill.tone-warn { background: var(--warning-soft); color: var(--warning); }
.pill.tone-info { background: #e0f2fe; color: #0369a1; }
.pill.tone-muted { background: var(--surface-sunken); color: var(--muted); }
.qc-limits h4 { color: var(--ink-soft); font-size: 10px; font-weight: 650; letter-spacing: 0.03em; text-transform: uppercase; }
.qc-limits ul { margin: 6px 0 0; padding-left: 16px; color: var(--muted); font-size: 10px; line-height: 1.55; }
.qc-filter-panel { display: flex; flex-direction: column; gap: 10px; }
.qc-filter-head { display: flex; align-items: flex-start; justify-content: space-between; gap: 10px; flex-wrap: wrap; }
.qc-filter-head h4 { margin: 2px 0 0; color: var(--ink-strong); font-size: 12px; font-weight: 650; }
.qc-filter-head p:last-child { margin: 3px 0 0; color: var(--muted); font-size: 10px; line-height: 1.45; max-width: 80ch; }
.qc-filter-head .btn { min-height: 28px; font-size: 10px; }
.qc-applied { display: flex; align-items: center; flex-wrap: wrap; gap: 5px; margin: 0; color: var(--muted); font-size: 10px; }
.qc-applied-label { font-weight: 650; color: var(--ink-soft); }
.qc-preview-block { display: flex; flex-direction: column; gap: 8px; }
.qc-filter-detail { display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, 1fr); gap: 10px; align-items: start; }
.qc-filter-notes { display: flex; flex-direction: column; gap: 5px; padding: 9px 10px; border: 1px solid var(--line); border-radius: 8px; background: var(--surface-muted); color: var(--muted); font-size: 10px; line-height: 1.5; }
.qc-filter-notes p { margin: 0; }
.qc-filter-notes strong { color: var(--ink-soft); }
.qc-filter-notes details summary { cursor: pointer; color: var(--ink-soft); font-weight: 600; }
.qc-filter-notes details ul { margin: 5px 0 0; padding-left: 16px; display: flex; flex-direction: column; gap: 2px; }
.qc-no-drops { margin: 0; padding: 11px 12px; border: 1px dashed var(--line-strong); border-radius: 8px; color: var(--muted); font-size: 10.5px; }
.muted { color: var(--faint); font-weight: 400; }
.spin { animation: qc-spin 0.9s linear infinite; }
@keyframes qc-spin { to { transform: rotate(360deg); } }
@media (max-width: 1150px) { .qc-stats { grid-template-columns: repeat(2, minmax(0, 1fr)); } .qc-grid, .qc-filter-detail { grid-template-columns: minmax(0, 1fr); } }
@media (max-width: 620px) { .qc-head { flex-direction: column; } .qc-stats { grid-template-columns: minmax(0, 1fr); } }
</style>
