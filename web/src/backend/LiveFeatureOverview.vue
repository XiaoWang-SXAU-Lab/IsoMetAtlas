<script setup>
import { computed, ref, watch } from 'vue'
import { PhArrowClockwise, PhChartBar, PhWarningCircle } from '@phosphor-icons/vue'
import ChartCard from '../components/charts/ChartCard.vue'
import { api } from '../api'
import { baseGrid, categoryAxis, chartTheme, tooltip, valueAxis } from '../charts/theme'

const props = defineProps({
  run: { type: Object, default: null },
})

const loading = ref(false)
const error = ref('')
const data = ref(null)
const polarity = ref('')
let seq = 0

const polarityOptions = computed(() => {
  const configured = props.run?.config?.polarity
  if (configured === 'neg' || configured === 'pos') return [configured]
  return ['neg', 'pos']
})
const available = computed(() => Boolean(data.value?.available))
const totalFeatures = computed(() => Number(data.value?.total_features || 0))
const samples = computed(() => data.value?.samples || [])
const completeness = computed(() => data.value?.detection_distribution || [])
const landscape = computed(() => data.value?.landscape || null)

function asNumber(value) {
  const n = Number(value)
  return Number.isFinite(n) ? n : 0
}
function fmtInt(value) {
  return new Intl.NumberFormat('en-US').format(asNumber(value))
}
function roleColor(role) {
  switch (String(role || '').toLowerCase()) {
    case 'qc': return chartTheme.teal
    case 'blank': return chartTheme.slate
    case 'label': return chartTheme.orange
    case 'mock': return chartTheme.sky
    case 'standard': return chartTheme.violet
    default: return chartTheme.faint
  }
}

async function loadOverview() {
  if (!props.run?.id) return
  if (!polarity.value || !polarityOptions.value.includes(polarity.value)) {
    polarity.value = polarityOptions.value[0] || 'neg'
  }
  const requestId = ++seq
  loading.value = true
  error.value = ''
  try {
    const response = await api.getRunFeatureOverview(props.run.id, { polarity: polarity.value })
    if (requestId !== seq) return
    data.value = response
  } catch (err) {
    if (requestId !== seq) return
    data.value = null
    error.value = String(err?.message || err)
  } finally {
    if (requestId === seq) loading.value = false
  }
}

const landscapeOption = computed(() => {
  const land = landscape.value
  if (!land || !Array.isArray(land.counts)) return null
  return {
    animationDuration: 400,
    grid: { left: 50, right: 20, top: 12, bottom: 40, containLabel: false },
    tooltip: tooltip({
      trigger: 'item',
      formatter: (params) => {
        const value = params.value || []
        const rtLabel = land.rt_labels?.[value[0]] ?? ''
        const mzLabel = land.mz_labels?.[value[1]] ?? ''
        return `RT ≈ ${rtLabel} s · m/z ≈ ${mzLabel}<br/>features: ${fmtInt(value[2])}`
      },
    }),
    visualMap: {
      show: false,
      min: 0,
      max: Math.max(1, asNumber(land.max_count)),
      inRange: { color: ['#eff6ff', '#bfdbfe', '#60a5fa', '#2563eb', '#1e3a8a'] },
    },
    xAxis: categoryAxis({
      type: 'category',
      data: land.rt_labels || [],
      name: 'RT (s)',
      nameLocation: 'middle',
      nameGap: 25,
      nameTextStyle: { color: chartTheme.muted, fontSize: 9 },
      axisLabel: { color: chartTheme.muted, fontSize: 8, interval: 3, fontFamily: 'monospace' },
      splitArea: { show: false },
    }),
    yAxis: categoryAxis({
      type: 'category',
      data: land.mz_labels || [],
      name: 'm/z',
      nameLocation: 'middle',
      nameGap: 36,
      nameTextStyle: { color: chartTheme.muted, fontSize: 9 },
      axisLabel: { color: chartTheme.muted, fontSize: 8, interval: 2, fontFamily: 'monospace' },
      splitArea: { show: false },
    }),
    series: [
      {
        name: 'Feature count',
        type: 'heatmap',
        data: land.counts,
        progressive: 0,
        emphasis: { itemStyle: { borderColor: '#0f1b33', borderWidth: 1 } },
      },
    ],
  }
})

const sampleOption = computed(() => {
  const rows = [...samples.value].sort((a, b) => asNumber(b.detected_features) - asNumber(a.detected_features))
  if (!rows.length) return null
  return {
    animationDuration: 400,
    grid: baseGrid({ left: 130, right: 56, top: 10, bottom: 28 }),
    tooltip: tooltip({
      trigger: 'axis',
      axisPointer: { type: 'shadow' },
      formatter: (params) => {
        const row = rows[params?.[0]?.dataIndex]
        if (!row) return ''
        return `${row.sample_id} · role ${row.role}<br/>detected ${fmtInt(row.detected_features)} / ${fmtInt(row.total_features)} (${(asNumber(row.detection_fraction) * 100).toFixed(1)}%)`
      },
    }),
    xAxis: valueAxis({ name: 'detected features', nameTextStyle: { color: chartTheme.muted, fontSize: 9 } }),
    yAxis: categoryAxis({
      data: rows.map((row) => row.sample_id),
      axisLabel: { color: chartTheme.inkSoft, fontSize: 9, width: 120, overflow: 'truncate' },
    }),
    series: [
      {
        name: 'Detected features',
        type: 'bar',
        barMaxWidth: 18,
        data: rows.map((row) => ({
          value: asNumber(row.detected_features),
          itemStyle: { color: roleColor(row.role), borderRadius: [0, 3, 3, 0] },
        })),
        label: { show: true, position: 'right', color: chartTheme.muted, fontSize: 9, formatter: (params) => fmtInt(params.value) },
      },
    ],
  }
})

const completenessOption = computed(() => {
  const rows = completeness.value
  if (!rows.length || !samples.value.length) return null
  const totalSamples = samples.value.length
  return {
    animationDuration: 400,
    grid: baseGrid({ top: 16, bottom: 34, left: 56, right: 20 }),
    tooltip: tooltip({
      trigger: 'axis',
      axisPointer: { type: 'shadow' },
      formatter: (params) => {
        const row = rows[params?.[0]?.dataIndex]
        if (!row) return ''
        return `Detected in ${row.detected_samples} of ${totalSamples} samples<br/>features: ${fmtInt(row.features)}`
      },
    }),
    xAxis: categoryAxis({
      name: 'number of samples with non-zero intensity',
      nameLocation: 'middle',
      nameGap: 22,
      nameTextStyle: { color: chartTheme.muted, fontSize: 9 },
      data: rows.map((row) => `${row.detected_samples}/${totalSamples}`),
    }),
    yAxis: valueAxis({ name: 'features', nameTextStyle: { color: chartTheme.muted, fontSize: 9 } }),
    series: [
      {
        name: 'Features',
        type: 'bar',
        barMaxWidth: 34,
        data: rows.map((row) => ({
          value: asNumber(row.features),
          itemStyle: {
            color: row.detected_samples === totalSamples ? chartTheme.teal : row.detected_samples <= 1 ? chartTheme.faint : chartTheme.sky,
            borderRadius: [3, 3, 0, 0],
          },
        })),
        label: { show: true, position: 'top', color: chartTheme.muted, fontSize: 8.5, formatter: (params) => fmtInt(params.value) },
      },
    ],
  }
})

const summaryCards = computed(() => {
  if (!available.value) return []
  const top = [...samples.value].sort((a, b) => asNumber(b.detected_features) - asNumber(a.detected_features))[0]
  const complete = completeness.value.find((row) => row.detected_samples === samples.value.length)
  return [
    { label: 'Consensus features', value: fmtInt(totalFeatures.value), detail: data.value?.consensus_filtered ? 'active filtered consensus' : 'raw consensus TSV', tone: 'ok' },
    { label: 'Samples', value: fmtInt(samples.value.length), detail: `${samples.value.map((row) => row.sample_id).join(' · ').slice(0, 72)}` },
    { label: 'Top sample coverage', value: top ? `${((asNumber(top.detection_fraction) * 100)).toFixed(1)}%` : '—', detail: top ? `${top.sample_id} · ${fmtInt(top.detected_features)} features` : '—' },
    { label: 'Detected in all samples', value: fmtInt(complete?.features || 0), detail: 'shared detection core' },
  ]
})

function changePolarity() {
  loadOverview()
}

watch(
  () => [props.run?.id, props.run?.config?.polarity],
  () => {
    if (!props.run?.id) return
    polarity.value = polarityOptions.value[0] || 'neg'
    loadOverview()
  },
  { immediate: true },
)
</script>

<template>
  <section v-if="run" class="feature-overview" aria-labelledby="feature-overview-title">
    <header class="overview-head">
      <div>
        <p class="overview-kicker">Step 2 · live feature landscape</p>
        <h3 id="feature-overview-title">Feature distribution, sample coverage &amp; quantified features</h3>
        <p>Descriptive aggregates computed from this run's active consensus TSV — no filtering or identity claims.</p>
      </div>
      <div class="overview-actions">
        <label v-if="polarityOptions.length > 1" class="field">
          <span class="field-label">Polarity</span>
          <select v-model="polarity" class="input overview-select" @change="changePolarity">
            <option v-for="option in polarityOptions" :key="option" :value="option">{{ option }}</option>
          </select>
        </label>
        <button class="btn btn-soft" type="button" :disabled="loading" @click="loadOverview">
          <PhArrowClockwise :size="13" weight="bold" :class="{ spin: loading }" aria-hidden="true" /> Refresh overview
        </button>
      </div>
    </header>

    <p v-if="error" class="overview-error" role="alert"><PhWarningCircle :size="15" weight="fill" aria-hidden="true" /> Could not load feature overview: {{ error }}</p>
    <p v-else-if="loading && !data" class="overview-empty">Loading feature landscape…</p>
    <div v-else-if="data && !available" class="overview-empty">
      <PhChartBar :size="18" weight="bold" aria-hidden="true" />
      <div><strong>No feature overview yet.</strong><p>{{ data.reason }}</p></div>
    </div>
    <template v-else-if="data && available">
      <div class="overview-cards">
        <article v-for="card in summaryCards" :key="card.label" class="overview-card" :class="'tone-' + (card.tone || 'muted')">
          <span>{{ card.label }}</span>
          <strong class="mono">{{ card.value }}</strong>
          <small>{{ card.detail }}</small>
        </article>
      </div>
      <div class="overview-charts-grid">
        <ChartCard
          v-if="landscapeOption"
          title="Feature landscape · RT × m/z"
          :subtitle="`2D histogram of ${fmtInt(totalFeatures)} consensus features · ${landscape?.rt_bins} × ${landscape?.mz_bins} bins · colour = feature count`"
          :option="landscapeOption"
          height="320px"
          :zoomable="false"
          chart-aria-label="RT versus m/z heatmap of consensus feature counts"
        />
        <ChartCard
          v-if="sampleOption"
          title="Quantified features by sample"
          subtitle="Consensus features with non-zero intensity per sample · bar colour encodes sample role."
          :option="sampleOption"
          height="280px"
          :zoomable="false"
          chart-aria-label="Detected consensus feature count by sample"
        />
        <ChartCard
          v-if="completenessOption"
          title="Feature detection completeness"
          :subtitle="`Features by number of samples with non-zero intensity · ${fmtInt(totalFeatures)} consensus features`"
          :option="completenessOption"
          height="280px"
          :zoomable="false"
          chart-aria-label="Histogram of consensus feature detection across samples"
        />
      </div>
      <div v-if="(data.limitations || []).length" class="overview-limits">
        <p v-for="limit in data.limitations" :key="limit">{{ limit }}</p>
      </div>
    </template>
  </section>
</template>

<style scoped>
.feature-overview { display: flex; flex-direction: column; gap: 11px; min-width: 0; margin-top: 14px; padding: 13px; border: 1px solid var(--line); border-radius: 11px; background: var(--surface); }
.overview-head { display: flex; align-items: flex-start; justify-content: space-between; gap: 12px; flex-wrap: wrap; }
.overview-kicker { color: var(--teal-deep); font-family: var(--font-mono); font-size: 8.5px; font-weight: 600; letter-spacing: 0.06em; text-transform: uppercase; }
.overview-head h3 { margin-top: 2px; color: var(--ink-strong); font-size: 14px; font-weight: 680; letter-spacing: -0.015em; }
.overview-head p { max-width: 82ch; margin-top: 3px; color: var(--muted); font-size: 10.5px; line-height: 1.45; }
.overview-actions { display: flex; align-items: flex-end; gap: 7px; flex: none; }
.overview-actions .btn { min-height: 29px; font-size: 10px; }
.overview-select { min-height: 28px; min-width: 72px; }
.field { display: flex; flex-direction: column; gap: 2px; }
.field-label { color: var(--ink-soft); font-size: 9px; font-weight: 600; }
.input { border: 1px solid var(--line-strong); border-radius: 6px; background: #fff; color: var(--ink); font-size: 10.5px; padding: 4px 7px; }
.overview-error { display: flex; align-items: flex-start; gap: 6px; padding: 8px 9px; border: 1px solid #fecaca; border-radius: 7px; background: var(--danger-soft); color: var(--danger); font-size: 10.5px; }
.overview-empty { display: flex; align-items: flex-start; gap: 8px; padding: 16px 12px; border: 1px dashed var(--line-strong); border-radius: 9px; background: var(--surface-muted); color: var(--muted); font-size: 10.5px; line-height: 1.5; }
.overview-empty strong { display: block; color: var(--ink-soft); }
.overview-empty p { margin: 2px 0 0; }
.overview-cards { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 8px; }
.overview-card { display: flex; flex-direction: column; gap: 2px; padding: 9px 10px; border: 1px solid var(--line); border-radius: 8px; background: var(--surface-muted); min-width: 0; }
.overview-card span { color: var(--muted); font-size: 8.5px; font-weight: 600; letter-spacing: 0.04em; text-transform: uppercase; }
.overview-card strong { color: var(--ink-strong); font-size: 16px; font-weight: 650; line-height: 1.25; }
.overview-card small { color: var(--faint); font-size: 9px; line-height: 1.4; overflow-wrap: anywhere; }
.overview-card.tone-ok strong { color: var(--success); }
.overview-charts-grid { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 10px; align-items: start; }
.overview-charts-grid > :first-child { grid-column: 1 / -1; }
.overview-limits { color: var(--faint); font-size: 9.5px; line-height: 1.45; }
.overview-limits p { margin: 1px 0; }
.spin { animation: overview-spin 0.9s linear infinite; }
@keyframes overview-spin { to { transform: rotate(360deg); } }
@media (max-width: 1100px) { .overview-cards { grid-template-columns: repeat(2, minmax(0, 1fr)); } }
@media (max-width: 760px) { .overview-charts-grid { grid-template-columns: minmax(0, 1fr); } .overview-head { flex-direction: column; } .overview-actions { width: 100%; flex-wrap: wrap; } }
@media (max-width: 520px) { .overview-cards { grid-template-columns: minmax(0, 1fr); } }
</style>
