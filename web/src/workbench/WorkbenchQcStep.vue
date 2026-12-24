<script setup>
import { computed, ref, watch } from 'vue'
import { PhArrowClockwise, PhWarningCircle } from '@phosphor-icons/vue'
import ChartCard from '../components/charts/ChartCard.vue'
import { api } from '../api'
import { baseGrid, categoryAxis, chartTheme, tooltip, valueAxis } from '../charts/theme'

const props = defineProps({
  run: { type: Object, default: null },
  workflow: { type: Object, default: null },
})

const loading = ref(false)
const error = ref('')
const qc = ref(null)
let seq = 0

const qcStep = computed(() => props.workflow?.steps?.find((step) => step.step_key === 'qc_assessment') || null)
const available = computed(() => Boolean(qc.value?.available))
const summary = computed(() => qc.value?.summary || null)
const polarities = computed(() => Object.entries(summary.value?.polarities || {}))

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
      </div>

      <div v-if="summary.limits?.length" class="wb-panel qc-limits">
        <h4>Assessment boundaries</h4>
        <ul>
          <li v-for="item in summary.limits" :key="item">{{ item }}</li>
        </ul>
      </div>
    </template>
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
.muted { color: var(--faint); font-weight: 400; }
.spin { animation: qc-spin 0.9s linear infinite; }
@keyframes qc-spin { to { transform: rotate(360deg); } }
@media (max-width: 1150px) { .qc-stats { grid-template-columns: repeat(2, minmax(0, 1fr)); } .qc-grid { grid-template-columns: minmax(0, 1fr); } }
@media (max-width: 620px) { .qc-head { flex-direction: column; } .qc-stats { grid-template-columns: minmax(0, 1fr); } }
</style>
