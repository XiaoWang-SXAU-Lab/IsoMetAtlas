<script setup>
import { computed, onMounted, ref, watch } from 'vue'
import { PhArrowClockwise, PhChartBar, PhWarningCircle } from '@phosphor-icons/vue'
import ChartCard from '../components/charts/ChartCard.vue'
import { api } from '../api'
import {
  baseGrid,
  categoryAxis,
  chartTheme,
  legend,
  seriesPalette,
  tooltip,
  valueAxis,
} from '../charts/theme'

const props = defineProps({
  run: { type: Object, default: null },
})

const loading = ref(false)
const loadError = ref('')
const results = ref(null)

const runId = computed(() => props.run?.id || '')
const runStatus = computed(() => props.run?.status || '')
const hasResults = computed(() => Boolean(results.value && !loadError.value))

async function loadResults(silent = false) {
  if (!runId.value) return
  if (!silent) loading.value = true
  loadError.value = ''
  try {
    results.value = await api.getRunResults(runId.value)
  } catch (err) {
    if (!silent) {
      results.value = null
      loadError.value = String(err?.message || err)
    }
  } finally {
    if (!silent) loading.value = false
  }
}

watch(
  () => [runId.value, runStatus.value],
  ([id], previous) => {
    if (!id) {
      results.value = null
      return
    }
    if (previous && previous[0] !== id) loadResults()
    else if (runStatus.value === 'succeeded' || runStatus.value === 'failed' || runStatus.value === 'cancelled') {
      loadResults(true)
    }
  },
)

onMounted(() => loadResults())

const polarities = computed(() => {
  const raw = results.value?.polarities
  return Array.isArray(raw) && raw.length ? raw : ['neg']
})

function asNumber(value, fallback = 0) {
  const n = Number(value)
  return Number.isFinite(n) ? n : fallback
}

function fmtInt(value) {
  return new Intl.NumberFormat('en-US').format(asNumber(value))
}

function fmtPct(value, digits = 1) {
  const n = Number(value)
  if (!Number.isFinite(n)) return '—'
  return `${(n * 100).toFixed(digits)}%`
}

function fmtNum(value, digits = 2) {
  const n = Number(value)
  return Number.isFinite(n) ? n.toFixed(digits) : '—'
}

const consensusCounts = computed(() => results.value?.consensus?.feature_counts || {})
const associateSummary = computed(() => results.value?.associate || null)
const associateTotals = computed(() => associateSummary.value?.totals || null)
const isotopeByPolarity = computed(() => results.value?.isotope || {})
const mirrorByPolarity = computed(() => results.value?.mirror || {})
const networkByPolarity = computed(() => results.value?.network || {})
const featureFinder = computed(() => results.value?.featurefinder || null)

const statCards = computed(() => {
  const cards = []
  const ff = featureFinder.value
  if (ff && asNumber(ff.total) > 0) {
    const sampleTime = (ff.samples || []).reduce((sum, sample) => sum + asNumber(sample.elapsed_seconds), 0)
    cards.push({
      label: 'Feature detection',
      value: `${fmtInt(ff.succeeded)} / ${fmtInt(ff.total)}`,
      detail: `samples succeeded · ${fmtNum(sampleTime, 1)} s sample-time · ${ff.mode || '—'}`,
      tone: asNumber(ff.failed) > 0 ? 'bad' : 'ok',
    })
  }
  const consensusTotal = Object.values(consensusCounts.value).reduce((sum, n) => sum + asNumber(n), 0)
  if (results.value?.consensus) {
    cards.push({
      label: 'Consensus features',
      value: fmtInt(consensusTotal),
      detail: polarities.value
        .filter((pol) => Object.prototype.hasOwnProperty.call(consensusCounts.value, pol))
        .map((pol) => `${pol} ${fmtInt(consensusCounts.value[pol])}`)
        .join(' · ') || 'TextExporter counts',
      tone: 'ok',
    })
  }
  const totals = associateTotals.value
  if (totals && asNumber(totals.ms2_count) > 0) {
    cards.push({
      label: 'MS2 assigned',
      value: fmtInt(totals.ms2_assigned),
      detail: `${fmtPct(totals.assignment_rate)} of ${fmtInt(totals.ms2_count)} MS2 scans · ${fmtInt(totals.ambiguous)} ambiguous`,
      tone: 'busy',
    })
  }
  let cleanPairs = 0
  let pairCandidates = 0
  let hasPair = false
  for (const pol of Object.keys(isotopeByPolarity.value)) {
    const pairing = isotopeByPolarity.value[pol]?.pairing
    if (!pairing) continue
    hasPair = true
    cleanPairs += asNumber(pairing.clean_pairs)
    pairCandidates += asNumber(pairing.pair_candidates)
  }
  if (hasPair) {
    cards.push({
      label: 'Isotope pairs',
      value: fmtInt(cleanPairs),
      detail: `clean of ${fmtInt(pairCandidates)} pair candidates`,
      tone: 'amber',
    })
  }
  let supported = 0
  let supportedAmbig = 0
  let hasMirror = false
  for (const pol of Object.keys(mirrorByPolarity.value)) {
    const m = mirrorByPolarity.value[pol]
    if (!m) continue
    hasMirror = true
    supported += asNumber(m.supported)
    supportedAmbig += asNumber(m.supported_ambiguous)
  }
  if (hasMirror) {
    cards.push({
      label: 'MS2 mirror support',
      value: fmtInt(supported),
      detail: `${fmtInt(supportedAmbig)} ambiguous supported pairs`,
      tone: 'ok',
    })
  }
  let edges = 0
  let components = 0
  let dedup = 0
  let hasNetwork = false
  for (const pol of Object.keys(networkByPolarity.value)) {
    const n = networkByPolarity.value[pol]
    if (!n) continue
    hasNetwork = true
    edges += asNumber(n.edges)
    components += asNumber(n.components)
    dedup += asNumber(n.dedup_groups)
  }
  if (hasNetwork) {
    cards.push({
      label: 'Feature network',
      value: fmtInt(edges),
      detail: `edges · ${fmtInt(components)} components · ${fmtInt(dedup)} dedup groups`,
      tone: 'violet',
    })
  }
  return cards
})

function barBase() {
  return {
    animationDuration: 500,
    grid: baseGrid({ top: 34, bottom: 46, left: 12, right: 18 }),
    tooltip: tooltip(),
  }
}

function stackedOption(categories, series) {
  if (!categories.length || !series.length) return null
  return {
    ...barBase(),
    legend: legend({ top: 0 }),
    xAxis: categoryAxis({ data: categories, axisLabel: { interval: 0, rotate: categories.length > 6 ? 28 : 0, hideOverlap: false } }),
    yAxis: valueAxis(),
    series: series.map((entry, index) => ({
      name: entry.name,
      type: 'bar',
      stack: entry.stack || 'total',
      barMaxWidth: 30,
      itemStyle: { color: entry.color || seriesPalette[index % seriesPalette.length], borderRadius: [3, 3, 0, 0] },
      emphasis: { focus: 'series' },
      data: entry.data,
    })),
  }
}

const consensusOption = computed(() => {
  const data = consensusCounts.value || {}
  const keys = polarities.value.filter((pol) => Object.prototype.hasOwnProperty.call(data, pol))
  if (!keys.length) return null
  return stackedOption(keys.map((pol) => pol.toUpperCase()), [
    { name: 'Consensus features', data: keys.map((pol) => asNumber(data[pol])), color: chartTheme.teal },
  ])
})

const associateOption = computed(() => {
  const summary = associateSummary.value
  if (!summary) return null
  const samples = Array.isArray(summary.samples) ? summary.samples : []
  if (samples.length) {
    const categories = samples.slice(0, 24).map((s) => s.normalized_id || s.sample_id)
    const values = (key) => samples.slice(0, 24).map((s) => asNumber(s[key]))
    return stackedOption(categories, [
      { name: 'Assigned', data: values('ms2_assigned'), color: chartTheme.teal },
      { name: 'Ambiguous', data: values('ambiguous'), color: chartTheme.golden },
      { name: 'No feature', data: values('no_feature'), color: chartTheme.slate },
      { name: 'No precursor', data: values('no_precursor'), color: chartTheme.rose },
    ])
  }
  const totals = summary.totals
  if (!totals) return null
  return stackedOption(['Assigned', 'Ambiguous', 'No feature', 'No precursor'], [
    {
      name: 'MS2 scans',
      data: [asNumber(totals.ms2_assigned), asNumber(totals.ambiguous), asNumber(totals.no_feature), asNumber(totals.no_precursor)],
      color: chartTheme.teal,
    },
  ])
})

const isotopeOption = computed(() => {
  const entries = Object.entries(isotopeByPolarity.value).filter(([, value]) => value && (value.isotope || value.pairing))
  if (!entries.length) return null
  const metrics = [
    { key: 'features', label: 'Consensus features', get: (v) => v.isotope?.features },
    { key: 'chains', label: 'Isotope chains', get: (v) => v.isotope?.chains },
    { key: 'pairs', label: 'Pair candidates', get: (v) => v.pairing?.pair_candidates },
    { key: 'clean', label: 'Clean pairs', get: (v) => v.pairing?.clean_pairs },
    { key: 'ambiguous', label: 'Ambiguous lights', get: (v) => v.pairing?.ambiguous_lights },
  ]
  return stackedOption(
    metrics.map((metric) => metric.label),
    entries.map(([pol, value], index) => ({
      name: pol.toUpperCase(),
      stack: pol,
      color: seriesPalette[index % seriesPalette.length],
      data: metrics.map((metric) => asNumber(metric.get(value))),
    })),
  )
})

const mirrorOption = computed(() => {
  const entries = Object.entries(mirrorByPolarity.value).filter(([, value]) => value)
  if (!entries.length) return null
  const metrics = [
    { key: 'supported', label: 'Supported', color: chartTheme.teal },
    { key: 'supported_ambiguous', label: 'Supported ambiguous', color: chartTheme.sky },
    { key: 'weak', label: 'Weak', color: chartTheme.golden },
    { key: 'rejected', label: 'Rejected', color: chartTheme.rose },
    { key: 'no_ms2', label: 'No MS2', color: chartTheme.slate },
  ]
  return stackedOption(
    metrics.map((metric) => metric.label),
    entries.map(([pol, value], index) => ({
      name: pol.toUpperCase(),
      stack: pol,
      color: seriesPalette[index % seriesPalette.length],
      data: metrics.map((metric) => asNumber(value[metric.key])),
    })),
  )
})

const networkOption = computed(() => {
  const entries = Object.entries(networkByPolarity.value).filter(([, value]) => value)
  if (!entries.length) return null
  const kindSet = new Set()
  for (const [, value] of entries) {
    for (const key of Object.keys(value.edges_by_kind || {})) kindSet.add(key)
  }
  const kinds = [...kindSet]
  if (!kinds.length) return null
  return stackedOption(
    kinds.map((kind) => kind.toUpperCase()),
    entries.map(([pol, value], index) => ({
      name: pol.toUpperCase(),
      stack: pol,
      color: seriesPalette[index % seriesPalette.length],
      data: kinds.map((kind) => asNumber(value.edges_by_kind?.[kind])),
    })),
  )
})

const warnings = computed(() => (Array.isArray(results.value?.warnings) ? results.value.warnings : []))
</script>

<template>
  <section v-if="run" class="live-results" aria-labelledby="live-results-title">
    <header class="results-head">
      <div>
        <p class="results-kicker">Live run results</p>
        <h3 id="live-results-title">Stored evidence from {{ run.id }}</h3>
        <p>Aggregated from this run's step summaries and consensus tables. Charts show real stored values only.</p>
      </div>
      <button class="btn btn-soft" type="button" :disabled="loading" @click="loadResults()">
        <PhArrowClockwise :size="14" weight="bold" :class="{ spin: loading }" aria-hidden="true" />
        Refresh results
      </button>
    </header>

    <p v-if="loadError" class="results-error" role="alert">
      <PhWarningCircle :size="15" weight="fill" aria-hidden="true" />
      Could not load run results: {{ loadError }}
    </p>
    <p v-else-if="loading && !results" class="results-empty">Loading stored run summaries…</p>
    <template v-else-if="hasResults">
      <div v-if="statCards.length" class="result-stats">
        <article v-for="card in statCards" :key="card.label" class="result-stat" :class="'tone-' + card.tone">
          <span class="result-stat-label">{{ card.label }}</span>
          <strong class="mono">{{ card.value }}</strong>
          <small>{{ card.detail }}</small>
        </article>
      </div>

      <div v-if="warnings.length" class="results-warnings">
        <strong>Some artifacts are not available yet:</strong>
        <ul>
          <li v-for="warning in warnings" :key="warning">{{ warning }}</li>
        </ul>
      </div>

      <div v-if="consensusOption || associateOption || isotopeOption || mirrorOption || networkOption" class="results-grid">
        <ChartCard
          v-if="consensusOption"
          title="Consensus features by polarity"
          subtitle="CONSENSUS rows exported by TextExporter from the OpenMS consensus TSV."
          :option="consensusOption"
          height="250px"
          chart-aria-label="Consensus feature counts by polarity"
        />
        <ChartCard
          v-if="associateOption"
          title="MS2 scan assignment outcomes"
          subtitle="Scan-level MS1–MS2 associations per sample from the Rust batch summary."
          :option="associateOption"
          height="270px"
          chart-aria-label="MS2 assignment outcome bars"
        />
        <ChartCard
          v-if="isotopeOption"
          title="Isotope chains and light–heavy pairs"
          subtitle="Chain recognition and C12/C13 candidate pairing counts per polarity."
          :option="isotopeOption"
          height="270px"
          chart-aria-label="Isotope chain and pairing counts"
        />
        <ChartCard
          v-if="mirrorOption"
          title="MS2 mirror validation outcomes"
          subtitle="Pair candidate validation against shifted MS2 mirror spectra."
          :option="mirrorOption"
          height="270px"
          chart-aria-label="MS2 mirror outcome counts"
        />
        <ChartCard
          v-if="networkOption"
          title="Feature network edges by relation kind"
          subtitle="Isotope, adduct, ISF and recurrent-ion relation counts from the network summary."
          :option="networkOption"
          height="270px"
          chart-aria-label="Feature network edge counts by relation kind"
        />
      </div>
      <p v-else class="results-empty">
        <PhChartBar :size="16" weight="bold" aria-hidden="true" />
        The run has no chartable summaries yet (steps may still be running or failed before writing results).
      </p>
    </template>
  </section>
</template>

<style scoped>
.live-results {
  margin-top: 14px;
  padding: 14px;
  border: 1px solid var(--line);
  border-radius: 10px;
  background: var(--surface);
}

.results-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
}

.results-kicker {
  color: var(--teal-deep);
  font-family: var(--font-mono);
  font-size: 9.5px;
  font-weight: 600;
  letter-spacing: 0.06em;
  text-transform: uppercase;
}

.results-head h3 {
  margin-top: 2px;
  color: var(--ink-strong);
  font-size: 14px;
  font-weight: 650;
  letter-spacing: -0.015em;
}

.results-head p:last-child {
  margin-top: 3px;
  color: var(--muted);
  font-size: 11px;
  line-height: 1.5;
}

.results-head .btn {
  flex: none;
  min-height: 30px;
  font-size: 10.5px;
}

.result-stats {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(150px, 1fr));
  gap: 8px;
  margin-top: 12px;
}

.result-stat {
  position: relative;
  display: flex;
  flex-direction: column;
  gap: 3px;
  min-width: 0;
  padding: 9px 10px 9px 12px;
  border: 1px solid var(--line);
  border-radius: 8px;
  background: var(--surface-muted);
}

.result-stat::before {
  content: '';
  position: absolute;
  top: 9px;
  bottom: 9px;
  left: 0;
  width: 3px;
  border-radius: 0 3px 3px 0;
  background: var(--color-secondary);
}

.result-stat.tone-ok::before {
  background: var(--success);
}

.result-stat.tone-amber::before {
  background: var(--color-accent);
}

.result-stat.tone-busy::before {
  background: var(--color-secondary);
}

.result-stat.tone-violet::before {
  background: var(--violet);
}

.result-stat.tone-bad::before {
  background: var(--danger);
}

.result-stat-label {
  color: var(--muted);
  font-family: var(--font-mono);
  font-size: 9px;
  font-weight: 600;
  letter-spacing: 0.05em;
  text-transform: uppercase;
}

.result-stat strong {
  color: var(--ink-strong);
  font-size: 19px;
  font-weight: 600;
  letter-spacing: -0.03em;
  line-height: 1.1;
}

.result-stat small {
  color: var(--faint);
  font-size: 9.5px;
  line-height: 1.4;
}

.results-warnings {
  margin-top: 10px;
  padding: 8px 10px;
  border: 1px solid #fcd34d;
  border-radius: 7px;
  background: #fffbeb;
  color: #78350f;
  font-size: 10.5px;
  line-height: 1.5;
}

.results-warnings ul {
  margin: 3px 0 0 16px;
  list-style: disc;
}

.results-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 10px;
  margin-top: 12px;
}

.results-empty,
.results-error {
  display: flex;
  align-items: center;
  gap: 7px;
  margin-top: 10px;
  padding: 10px 11px;
  border: 1px dashed var(--line-strong);
  border-radius: 8px;
  color: var(--muted);
  font-size: 11px;
  line-height: 1.5;
}

.results-error {
  border-style: solid;
  border-color: #fecaca;
  background: var(--danger-soft);
  color: #991b1b;
}

.spin {
  animation: spin 0.9s linear infinite;
}

@keyframes spin {
  to {
    transform: rotate(360deg);
  }
}

@media (max-width: 1000px) {
  .results-grid {
    grid-template-columns: minmax(0, 1fr);
  }
}

@media (max-width: 680px) {
  .results-head {
    flex-direction: column;
  }
}

@media (prefers-reduced-motion: reduce) {
  .spin {
    animation: none;
  }
}
</style>
