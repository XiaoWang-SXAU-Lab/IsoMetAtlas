<script setup>
import { computed, ref, watch } from 'vue'
import { PhArrowClockwise, PhWarningCircle } from '@phosphor-icons/vue'
import ChartCard from '../components/charts/ChartCard.vue'
import { api } from '../api'
import { baseGrid, categoryAxis, chartTheme, legend, tooltip, valueAxis } from '../charts/theme'

const props = defineProps({
  run: { type: Object, default: null },
})

const loading = ref(false)
const error = ref('')
const data = ref(null)
let seq = 0

const associate = computed(() => data.value?.associate || null)
const samples = computed(() => associate.value?.samples || [])
const totals = computed(() => associate.value?.totals || {})
const byRole = computed(() => associate.value?.by_role || [])

function asNumber(value) {
  const n = Number(value)
  return Number.isFinite(n) ? n : 0
}
function fmtInt(value) {
  return new Intl.NumberFormat('en-US').format(asNumber(value))
}
function fmtPct(value) {
  return `${(asNumber(value) * 100).toFixed(1)}%`
}
function roleColor(role) {
  switch (String(role || '').toLowerCase()) {
    case 'qc': return chartTheme.teal
    case 'blank': return chartTheme.slate
    case 'label': return chartTheme.orange
    case 'mock': return chartTheme.sky
    default: return chartTheme.violet
  }
}

async function load() {
  if (!props.run?.id) return
  const id = ++seq
  loading.value = true
  error.value = ''
  try {
    const response = await api.getRunResults(props.run.id)
    if (id !== seq) return
    data.value = response
  } catch (err) {
    if (id !== seq) return
    error.value = String(err?.message || err)
    data.value = null
  } finally {
    if (id === seq) loading.value = false
  }
}

const cards = computed(() => {
  if (!associate.value) return []
  return [
    { label: 'MS2 scans', value: fmtInt(totals.value.ms2_count), detail: `${fmtInt(totals.value.ms2_with_selected_ion)} with selected precursor ion` },
    { label: 'Assigned to features', value: fmtInt(totals.value.ms2_assigned), detail: `${fmtPct(totals.value.assignment_rate)} of MS2 scans` },
    { label: 'Unique owners', value: fmtInt(totals.value.unique), detail: `shared best owner ${fmtInt(totals.value.shared_best_owner)}` },
    { label: 'No feature / ambiguous', value: `${fmtInt(totals.value.no_feature)} / ${fmtInt(totals.value.ambiguous)}`, detail: `no precursor ${fmtInt(totals.value.no_precursor)}` },
  ]
})

const outcomesOption = computed(() => {
  const rows = samples.value
  if (!rows.length) return null
  const series = [
    { key: 'unique', label: 'Unique owner', color: chartTheme.teal },
    { key: 'shared_best_owner', label: 'Shared best owner', color: chartTheme.sky },
    { key: 'ambiguous', label: 'Ambiguous', color: chartTheme.golden },
    { key: 'no_feature', label: 'No feature', color: chartTheme.slate },
    { key: 'no_precursor', label: 'No precursor', color: chartTheme.rose },
  ]
  return {
    animationDuration: 400,
    grid: baseGrid({ top: 34, bottom: 42, left: 58, right: 18 }),
    legend: legend({ top: 0, right: 0, itemWidth: 9, itemHeight: 9, textStyle: { color: chartTheme.inkSoft, fontSize: 9 } }),
    tooltip: tooltip({ trigger: 'axis', axisPointer: { type: 'shadow' } }),
    xAxis: categoryAxis({
      data: rows.map((row) => row.sample_id),
      axisLabel: { color: chartTheme.inkSoft, fontSize: 9, rotate: rows.length > 5 ? 28 : 0, interval: 0, width: 80, overflow: 'truncate' },
    }),
    yAxis: valueAxis({ name: 'MS2 scans', nameTextStyle: { color: chartTheme.muted, fontSize: 9 } }),
    series: series.map((entry) => ({
      name: entry.label,
      type: 'bar',
      stack: 'scans',
      barMaxWidth: 34,
      itemStyle: { color: entry.color },
      emphasis: { focus: 'series' },
      data: rows.map((row) => Math.max(0, asNumber(row[entry.key]))),
    })),
  }
})

const rateOption = computed(() => {
  const rows = byRole.value.length
    ? byRole.value.map((row) => ({ key: row.key, rate: asNumber(row.assignment_rate), assigned: row.ms2_assigned, ms2: row.ms2_count, samples: row.samples }))
    : samples.value.map((row) => ({ key: row.sample_id, rate: asNumber(row.assignment_rate), assigned: row.ms2_assigned, ms2: row.ms2_count, samples: 1 }))
  if (!rows.length) return null
  return {
    animationDuration: 400,
    grid: baseGrid({ top: 14, bottom: 34, left: 120, right: 54 }),
    tooltip: tooltip({
      trigger: 'axis',
      axisPointer: { type: 'shadow' },
      formatter: (params) => {
        const row = rows[params?.[0]?.dataIndex]
        return row ? `${row.key}${row.samples > 1 ? ` · ${row.samples} samples` : ''}<br/>${fmtInt(row.assigned)} / ${fmtInt(row.ms2)} assigned (${(row.rate * 100).toFixed(1)}%)` : ''
      },
    }),
    xAxis: valueAxis({ min: 0, max: 100, name: 'Assignment rate (%)', nameTextStyle: { color: chartTheme.muted, fontSize: 9 } }),
    yAxis: categoryAxis({
      data: rows.map((row) => row.key),
      inverse: true,
      axisLabel: { color: chartTheme.inkSoft, fontSize: 10, width: 106, overflow: 'truncate' },
    }),
    series: [
      {
        name: 'Assignment rate',
        type: 'bar',
        barMaxWidth: 18,
        data: rows.map((row) => ({
          value: row.rate * 100,
          itemStyle: { color: roleColor(byRole.value.length ? row.key : (samples.value.find((sample) => sample.sample_id === row.key)?.role || row.key)), borderRadius: [0, 3, 3, 0] },
        })),
        label: { show: true, position: 'right', color: chartTheme.muted, fontSize: 9, formatter: (params) => `${Number(params.value).toFixed(1)}%` },
      },
    ],
  }
})

watch(
  () => [props.run?.id, props.run?.status],
  () => load(),
  { immediate: true },
)
</script>

<template>
  <section v-if="run" class="assoc-overview" aria-labelledby="assoc-overview-title">
    <header class="assoc-head">
      <div>
        <p class="assoc-kicker">Step 4 · association evidence charts</p>
        <h3 id="assoc-overview-title">MS2 scan outcomes &amp; assignment rate</h3>
        <p>MS1–MS2 evidence from the association batch summary · ambiguity and no-feature scans are kept explicit.</p>
      </div>
      <button class="btn btn-soft" type="button" :disabled="loading" @click="load">
        <PhArrowClockwise :size="13" weight="bold" :class="{ spin: loading }" aria-hidden="true" /> Refresh association charts
      </button>
    </header>
    <p v-if="error" class="assoc-error" role="alert"><PhWarningCircle :size="15" weight="fill" aria-hidden="true" /> Could not load association charts: {{ error }}</p>
    <p v-else-if="loading && !data" class="assoc-empty">Loading association summaries…</p>
    <div v-else-if="!associate" class="assoc-empty">
      <strong>No association summary yet.</strong>
      <p>Run Step 4 (MS1–MS2 Evidence Association) to populate these charts.</p>
    </div>
    <template v-else>
      <div class="assoc-cards">
        <article v-for="card in cards" :key="card.label" class="assoc-card">
          <span>{{ card.label }}</span><strong class="mono">{{ card.value }}</strong><small>{{ card.detail }}</small>
        </article>
      </div>
      <div class="assoc-charts">
        <ChartCard
          v-if="outcomesOption"
          title="MS2 assignment outcomes by sample"
          subtitle="Scan-level outcomes: unique owner, shared best owner, ambiguous, no feature, no precursor."
          :option="outcomesOption"
          height="290px"
          :zoomable="false"
          chart-aria-label="Stacked bar chart of MS2 assignment outcomes by sample"
        />
        <ChartCard
          v-if="rateOption"
          title="Assignment rate by role"
          subtitle="Assigned MS2 scans / all MS2 scans per role (or per sample when role totals are unavailable)."
          :option="rateOption"
          height="290px"
          :zoomable="false"
          chart-aria-label="Assignment rate bar chart by sample role"
        />
      </div>
    </template>
  </section>
</template>

<style scoped>
.assoc-overview { display: flex; flex-direction: column; gap: 11px; min-width: 0; margin-top: 14px; padding: 13px; border: 1px solid var(--line); border-radius: 11px; background: var(--surface); }
.assoc-head { display: flex; align-items: flex-start; justify-content: space-between; gap: 12px; flex-wrap: wrap; }
.assoc-kicker { color: var(--teal-deep); font-family: var(--font-mono); font-size: 8.5px; font-weight: 600; letter-spacing: 0.06em; text-transform: uppercase; }
.assoc-head h3 { margin-top: 2px; color: var(--ink-strong); font-size: 14px; font-weight: 680; letter-spacing: -0.015em; }
.assoc-head p { max-width: 82ch; margin-top: 3px; color: var(--muted); font-size: 10.5px; line-height: 1.45; }
.assoc-head .btn { min-height: 29px; font-size: 10px; }
.assoc-error { display: flex; align-items: flex-start; gap: 6px; padding: 8px 9px; border: 1px solid #fecaca; border-radius: 7px; background: var(--danger-soft); color: var(--danger); font-size: 10.5px; }
.assoc-empty { padding: 16px 12px; border: 1px dashed var(--line-strong); border-radius: 9px; background: var(--surface-muted); color: var(--muted); font-size: 10.5px; line-height: 1.5; }
.assoc-empty strong { display: block; color: var(--ink-soft); }
.assoc-empty p { margin: 2px 0 0; }
.assoc-cards { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 8px; }
.assoc-card { display: flex; flex-direction: column; gap: 2px; padding: 9px 10px; border: 1px solid var(--line); border-radius: 8px; background: var(--surface-muted); min-width: 0; }
.assoc-card span { color: var(--muted); font-size: 8.5px; font-weight: 600; letter-spacing: 0.04em; text-transform: uppercase; }
.assoc-card strong { color: var(--ink-strong); font-size: 16px; font-weight: 650; line-height: 1.25; }
.assoc-card small { color: var(--faint); font-size: 9px; line-height: 1.4; }
.assoc-charts { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 10px; align-items: start; }
.spin { animation: assoc-spin 0.9s linear infinite; }
@keyframes assoc-spin { to { transform: rotate(360deg); } }
@media (max-width: 1100px) { .assoc-cards { grid-template-columns: repeat(2, minmax(0, 1fr)); } .assoc-charts { grid-template-columns: minmax(0, 1fr); } }
@media (max-width: 520px) { .assoc-cards { grid-template-columns: minmax(0, 1fr); } }
</style>
