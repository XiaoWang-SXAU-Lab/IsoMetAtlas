<script setup>
import { computed, ref, watch } from 'vue'
import { PhArrowClockwise, PhWarningCircle } from '@phosphor-icons/vue'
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
const counts = computed(() => data.value?.counts || {})
const available = computed(() => Boolean(data.value?.available))

function asNumber(value) {
  const n = Number(value)
  return Number.isFinite(n) ? n : 0
}
function fmtInt(value) {
  return new Intl.NumberFormat('en-US').format(asNumber(value))
}

async function load() {
  if (!props.run?.id) return
  if (!polarity.value || !polarityOptions.value.includes(polarity.value)) polarity.value = polarityOptions.value[0] || 'neg'
  const id = ++seq
  loading.value = true
  error.value = ''
  try {
    const response = await api.getRunPairing(props.run.id, { polarity: polarity.value, limit: 1 })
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

function barOption(rows, titleColors) {
  if (!rows.length || !rows.some((row) => row.value > 0)) return null
  return {
    animationDuration: 400,
    grid: baseGrid({ top: 8, bottom: 28, left: 150, right: 58 }),
    tooltip: tooltip({
      trigger: 'axis',
      axisPointer: { type: 'shadow' },
      formatter: (params) => {
        const row = rows[params?.[0]?.dataIndex]
        if (!row) return ''
        const total = rows.reduce((sum, item) => sum + item.value, 0)
        const share = total > 0 ? `${((row.value / total) * 100).toFixed(1)}%` : '0%'
        return `${row.label}<br/>${fmtInt(row.value)} (${share})`
      },
    }),
    xAxis: valueAxis({ name: 'pairs', nameTextStyle: { color: chartTheme.muted, fontSize: 9 } }),
    yAxis: categoryAxis({
      data: rows.map((row) => row.label),
      inverse: true,
      axisLabel: { color: chartTheme.inkSoft, fontSize: 9.5, width: 136, overflow: 'truncate' },
    }),
    series: [
      {
        name: 'Pairs',
        type: 'bar',
        barMaxWidth: 16,
        data: rows.map((row) => ({
          value: row.value,
          itemStyle: { color: titleColors(row.key), borderRadius: [0, 3, 3, 0] },
        })),
        label: { show: true, position: 'right', color: chartTheme.muted, fontSize: 8.5, formatter: (params) => fmtInt(params.value) },
      },
    ],
  }
}

function toneColor(status) {
  const text = String(status || '').toLowerCase()
  if (text === 'supported' || text === 'best' || text === 'clean') return chartTheme.teal
  if (text.includes('ambiguous') || text === 'candidate' || text === 'weak') return chartTheme.golden
  if (text === 'rejected') return chartTheme.rose
  if (text === 'no_ms2' || text === 'no_feature') return chartTheme.slate
  return chartTheme.sky
}

const pairStatusOption = computed(() => {
  const group = counts.value.pair_status || {}
  const rows = [
    { key: 'best', label: 'best pair', value: asNumber(group.best) },
    { key: 'candidate', label: 'candidate pair', value: asNumber(group.candidate) },
    { key: 'ambiguous', label: 'ambiguous pair', value: asNumber(group.ambiguous) },
  ]
  return barOption(rows, toneColor)
})

const mirrorOption = computed(() => {
  const group = counts.value.mirror_status || {}
  const rows = [
    { key: 'supported', label: 'supported', value: asNumber(group.supported) },
    { key: 'supported_ambiguous', label: 'supported · ambiguous', value: asNumber(group.supported_ambiguous) },
    { key: 'supported_hypothesis_ambiguous', label: 'hypothesis ambiguous', value: asNumber(group.supported_hypothesis_ambiguous) },
    { key: 'weak', label: 'weak', value: asNumber(group.weak) },
    { key: 'rejected', label: 'rejected', value: asNumber(group.rejected) },
    { key: 'no_ms2', label: 'no MS2', value: asNumber(group.no_ms2) },
  ]
  return barOption(rows, toneColor)
})

const evidenceOption = computed(() => {
  const group = counts.value.evidence_class || {}
  const rows = [
    { key: 'clean', label: 'clean isotope pairs', value: asNumber(group.clean) },
    { key: 'candidate', label: 'candidate pairs', value: asNumber(group.candidate) },
  ]
  if (!rows.some((row) => row.value > 0)) return null
  const total = rows.reduce((sum, row) => sum + row.value, 0)
  return {
    animationDuration: 400,
    tooltip: tooltip({
      trigger: 'item',
      formatter: (params) => `${params.name}<br/>${fmtInt(params.value)} (${((params.value / total) * 100).toFixed(1)}%)`,
    }),
    legend: { bottom: 0, left: 'center', textStyle: { color: chartTheme.inkSoft, fontSize: 9.5 }, itemWidth: 9, itemHeight: 9 },
    series: [
      {
        name: 'Isotope evidence class',
        type: 'pie',
        radius: ['46%', '70%'],
        center: ['50%', '44%'],
        avoidLabelOverlap: true,
        label: { color: chartTheme.inkSoft, fontSize: 9, formatter: '{b}\n{c}' },
        data: rows.map((row) => ({
          name: row.label,
          value: row.value,
          itemStyle: { color: row.key === 'clean' ? chartTheme.teal : chartTheme.golden },
        })),
      },
    ],
  }
})

watch(
  () => [props.run?.id, props.run?.config?.polarity],
  () => load(),
  { immediate: true },
)
</script>

<template>
  <section v-if="run" class="pairing-charts" aria-labelledby="pairing-charts-title">
    <header class="pairing-head">
      <div>
        <p class="pairing-kicker">Step 5 · isotope &amp; mirror evidence charts</p>
        <h3 id="pairing-charts-title">Pair status, evidence class &amp; MS2 mirror validation mix</h3>
        <p>Pair-level counts from the isotope pairing and MS2 mirror join. Candidate pairs remain evidence, not identities.</p>
      </div>
      <div class="pairing-actions">
        <label v-if="polarityOptions.length > 1" class="field">
          <span class="field-label">Polarity</span>
          <select v-model="polarity" class="input pairing-select" @change="load">
            <option v-for="option in polarityOptions" :key="option" :value="option">{{ option }}</option>
          </select>
        </label>
        <button class="btn btn-soft" type="button" :disabled="loading" @click="load">
          <PhArrowClockwise :size="13" weight="bold" :class="{ spin: loading }" aria-hidden="true" /> Refresh pairing charts
        </button>
      </div>
    </header>
    <p v-if="error" class="pairing-error" role="alert"><PhWarningCircle :size="15" weight="fill" aria-hidden="true" /> Could not load pairing charts: {{ error }}</p>
    <p v-else-if="loading && !data" class="pairing-empty">Loading pairing counts…</p>
    <div v-else-if="data && !available" class="pairing-empty"><strong>No pairing evidence yet.</strong><p>{{ data.reason || 'Run Step 5 (Isotope/Mirror) first.' }}</p></div>
    <template v-else-if="data && available">
      <div class="pairing-chart-grid">
        <ChartCard
          v-if="evidenceOption"
          title="Pair evidence class"
          subtitle="Clean isotope pairs vs candidate pairs from the pairing table."
          :option="evidenceOption"
          height="260px"
          :zoomable="false"
          chart-aria-label="Doughnut chart of clean versus candidate isotope pair evidence classes"
        />
        <ChartCard
          v-if="pairStatusOption"
          title="Pair status distribution"
          subtitle="best vs candidate vs ambiguous pair status counts."
          :option="pairStatusOption"
          height="250px"
          :zoomable="false"
          chart-aria-label="Bar chart of isotope pair status counts"
        />
        <ChartCard
          v-if="mirrorOption"
          title="MS2 mirror validation outcomes"
          subtitle="Pair-level mirror outcome counts: supported, ambiguous variants, weak, rejected and no MS2."
          :option="mirrorOption"
          height="280px"
          :zoomable="false"
          chart-aria-label="Bar chart of MS2 mirror validation outcomes"
        />
      </div>
    </template>
  </section>
</template>

<style scoped>
.pairing-charts { display: flex; flex-direction: column; gap: 11px; min-width: 0; margin-top: 14px; padding: 13px; border: 1px solid var(--line); border-radius: 11px; background: var(--surface); }
.pairing-head { display: flex; align-items: flex-start; justify-content: space-between; gap: 12px; flex-wrap: wrap; }
.pairing-kicker { color: var(--teal-deep); font-family: var(--font-mono); font-size: 8.5px; font-weight: 600; letter-spacing: 0.06em; text-transform: uppercase; }
.pairing-head h3 { margin-top: 2px; color: var(--ink-strong); font-size: 14px; font-weight: 680; letter-spacing: -0.015em; }
.pairing-head p { max-width: 82ch; margin-top: 3px; color: var(--muted); font-size: 10.5px; line-height: 1.45; }
.pairing-actions { display: flex; align-items: flex-end; gap: 7px; flex: none; }
.pairing-actions .btn { min-height: 29px; font-size: 10px; }
.pairing-select { min-height: 28px; min-width: 70px; }
.field { display: flex; flex-direction: column; gap: 2px; }
.field-label { color: var(--ink-soft); font-size: 9px; font-weight: 600; }
.input { border: 1px solid var(--line-strong); border-radius: 6px; background: #fff; color: var(--ink); font-size: 10.5px; padding: 4px 7px; }
.pairing-error { display: flex; align-items: flex-start; gap: 6px; padding: 8px 9px; border: 1px solid #fecaca; border-radius: 7px; background: var(--danger-soft); color: var(--danger); font-size: 10.5px; }
.pairing-empty { padding: 16px 12px; border: 1px dashed var(--line-strong); border-radius: 9px; background: var(--surface-muted); color: var(--muted); font-size: 10.5px; line-height: 1.5; }
.pairing-empty strong { display: block; color: var(--ink-soft); }
.pairing-empty p { margin: 2px 0 0; }
.pairing-chart-grid { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 10px; align-items: start; }
.pairing-chart-grid > :nth-child(3) { grid-column: 1 / -1; }
.spin { animation: pairing-spin 0.9s linear infinite; }
@keyframes pairing-spin { to { transform: rotate(360deg); } }
@media (max-width: 900px) { .pairing-chart-grid { grid-template-columns: minmax(0, 1fr); } .pairing-chart-grid > :nth-child(3) { grid-column: auto; } .pairing-head { flex-direction: column; } .pairing-actions { width: 100%; flex-wrap: wrap; } }
</style>
