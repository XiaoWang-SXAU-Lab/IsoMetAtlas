<script setup>
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { PhArrowClockwise, PhChartBar, PhWarningCircle, PhX } from '@phosphor-icons/vue'
import ChartCard from '../components/charts/ChartCard.vue'
import { api } from '../api'
import {
  baseGrid,
  categoryAxis,
  chartTheme,
  legend,
  tooltip,
  valueAxis,
} from '../charts/theme'

const props = defineProps({
  run: { type: Object, default: null },
})

const PAGE = 50
const STATUS_OPTIONS = [
  { value: '', label: 'All statuses' },
  { value: 'ms2_supported', label: 'ms2_supported' },
  { value: 'ms2_weak', label: 'ms2_weak' },
  { value: 'ms2_rejected', label: 'ms2_rejected' },
  { value: 'no_ms2', label: 'no_ms2' },
]
const DECISION_OPTIONS = [
  { value: '', label: 'All decisions' },
  { value: 'pending', label: 'Pending' },
  { value: 'accepted', label: 'Accepted' },
  { value: 'rejected', label: 'Rejected' },
  { value: 'deferred', label: 'Deferred' },
]

const runId = computed(() => props.run?.id || '')
const polarityOptions = computed(() => {
  const config = String(props.run?.config?.polarity || '').toLowerCase()
  if (config === 'both') return ['neg', 'pos']
  if (config === 'neg' || config === 'pos') return [config]
  return ['neg', 'pos']
})

const polarity = ref('neg')
const annotation = ref(null)
const annotationLoading = ref(false)
const annotationError = ref('')

const candidateType = ref('spectrum')
const statusFilter = ref('')
const decisionFilter = ref('')
const query = ref('')
const appliedQuery = ref('')
const offset = ref(0)
const candidates = ref(null)
const candidatesLoading = ref(false)
const candidatesError = ref('')

const selectedKey = ref('')
const detail = ref(null)
const detailLoading = ref(false)
const detailError = ref('')
let detailSeq = 0
let candidatesSeq = 0
let annotationSeq = 0

const annotationAvailable = computed(() => Boolean(annotation.value?.available))

function initialPolarity() {
  const config = String(props.run?.config?.polarity || '').toLowerCase()
  return config === 'pos' ? 'pos' : 'neg'
}

function resetState() {
  annotation.value = null
  annotationError.value = ''
  candidates.value = null
  candidatesError.value = ''
  selectedKey.value = ''
  detail.value = null
  detailError.value = ''
  candidateType.value = 'spectrum'
  statusFilter.value = ''
  decisionFilter.value = ''
  query.value = ''
  appliedQuery.value = ''
  offset.value = 0
  polarity.value = initialPolarity()
}

async function loadAnnotation(silent = false) {
  if (!runId.value) return
  const seq = ++annotationSeq
  if (!silent) annotationLoading.value = true
  annotationError.value = ''
  try {
    const data = await api.getRunAnnotation(runId.value, { polarity: polarity.value })
    if (seq !== annotationSeq) return
    annotation.value = data
    if (data.available) await loadCandidates()
  } catch (err) {
    if (seq !== annotationSeq) return
    annotation.value = null
    annotationError.value = String(err?.message || err)
  } finally {
    if (seq === annotationSeq) annotationLoading.value = false
  }
}

async function loadCandidates() {
  if (!runId.value || !annotationAvailable.value) {
    candidates.value = null
    return
  }
  const seq = ++candidatesSeq
  candidatesLoading.value = true
  candidatesError.value = ''
  try {
    const data = await api.listLibraryCandidates(runId.value, {
      polarity: polarity.value,
      type: candidateType.value,
      status: candidateType.value === 'spectrum' ? statusFilter.value : '',
      decision: decisionFilter.value,
      q: appliedQuery.value,
      offset: offset.value,
      limit: PAGE,
    })
    if (seq !== candidatesSeq) return
    candidates.value = data
  } catch (err) {
    if (seq !== candidatesSeq) return
    candidates.value = null
    candidatesError.value = String(err?.message || err)
  } finally {
    if (seq === candidatesSeq) candidatesLoading.value = false
  }
}

function refresh() {
  selectedKey.value = ''
  detail.value = null
  detailError.value = ''
  loadAnnotation()
}

async function onPolarityChange() {
  selectedKey.value = ''
  detail.value = null
  detailError.value = ''
  candidates.value = null
  offset.value = 0
  await loadAnnotation()
}

function onCandidateTypeChange(type) {
  if (candidateType.value === type) return
  candidateType.value = type
  statusFilter.value = ''
  decisionFilter.value = ''
  query.value = ''
  appliedQuery.value = ''
  offset.value = 0
  selectedKey.value = ''
  detail.value = null
  detailError.value = ''
  loadCandidates()
}

function applySearch() {
  appliedQuery.value = query.value.trim()
  offset.value = 0
  loadCandidates()
}

function clearSearch() {
  query.value = ''
  appliedQuery.value = ''
  offset.value = 0
  loadCandidates()
}

function onFilterChange() {
  offset.value = 0
  loadCandidates()
}

function goPage(delta) {
  const next = offset.value + delta * PAGE
  if (next < 0) return
  offset.value = next
  loadCandidates()
}

async function openCandidate(row) {
  if (!runId.value) return
  selectedKey.value = row.candidate_key
  detailLoading.value = true
  detailError.value = ''
  detail.value = null
  const seq = ++detailSeq
  const params = {
    polarity: polarity.value,
    type: candidateType.value,
    feature_index: row.feature_index,
  }
  if (candidateType.value === 'spectrum') {
    params.library_spectrum_id = row.library_spectrum_id
  } else {
    params.compound_id = row.compound_id
    params.adduct = row.adduct
  }
  try {
    const data = await api.getAnnotationCandidate(runId.value, params)
    if (seq !== detailSeq) return
    detail.value = data
  } catch (err) {
    if (seq !== detailSeq) return
    detailError.value = String(err?.message || err)
  } finally {
    if (seq === detailSeq) detailLoading.value = false
  }
}

function closeDetail() {
  detailSeq++
  selectedKey.value = ''
  detail.value = null
  detailError.value = ''
  detailLoading.value = false
}

watch(
  () => props.run?.id,
  (id) => {
    if (!id) return
    resetState()
    loadAnnotation()
  },
)

onMounted(() => {
  if (runId.value) {
    resetState()
    loadAnnotation()
  }
})

const summary = computed(() => annotation.value?.summary || null)
const summaryCounts = computed(() => summary.value?.counts || {})
const summaryFdr = computed(() => summary.value?.fdr || null)
const summaryRt = computed(() => summary.value?.rt || null)
const annotationWarnings = computed(() => annotation.value?.warnings || [])

const statCards = computed(() => {
  if (!annotation.value?.available) return []
  const s = summary.value || {}
  const counts = summaryCounts.value
  const fdr = summaryFdr.value
  const rt = summaryRt.value
  const total = annotation.value.candidate_totals || {}
  const cards = [
    {
      label: 'MS2 candidates',
      value: fmtInt(counts.ms2_supported),
      detail: `supported · ${fmtInt(counts.ms2_weak)} weak · ${fmtInt(counts.ms2_rejected)} rejected`,
      tone: 'ok',
    },
    {
      label: 'Library features',
      value: fmtInt(s.features_with_candidates),
      detail: `of ${fmtInt(s.features_with_ms2)} features with observed MS2 · ${fmtInt(s.tested_pairs)} pairs tested`,
      tone: 'busy',
    },
    {
      label: 'FDR target features',
      value: fmtInt(fdr?.target_features),
      detail: `${fmtInt(fdr?.decoy_features)} decoy winners · ${fmtInt(fdr?.qvalue_le_0_01)} at q ≤ 0.01`,
      tone: 'violet',
    },
    {
      label: 'Compound candidates',
      value: fmtInt(total.compound),
      detail: `MS1 exact mass · ${fmtInt(s.features_with_compound_candidates)} features`,
      tone: 'amber',
    },
    {
      label: 'RT model',
      value: s.rt_model ? `${fmtInt(rt?.evaluated_rows)} evaluated` : 'Not supplied',
      detail: s.rt_model ? `${fmtInt(rt?.consistent)} consistent · ${fmtInt(rt?.outlier)} outlier` : `${fmtInt(s.rt_model_entries)} model entries`,
      tone: 'ok',
    },
  ]
  return cards
})

const calibrationOption = computed(() => {
  const rows = annotation.value?.calibration || []
  if (rows.length < 2) return null
  const sorted = [...rows].sort((a, b) => a.score_threshold - b.score_threshold)
  return {
    animationDuration: 500,
    grid: baseGrid({ top: 34, bottom: 42, left: 12, right: 20 }),
    tooltip: tooltip({ trigger: 'axis' }),
    legend: legend({ top: 0 }),
    xAxis: valueAxis({ name: 'Cosine threshold', nameLocation: 'middle', nameGap: 26, nameTextStyle: { color: chartTheme.muted, fontSize: 10 } }),
    yAxis: valueAxis({ min: 0, max: 1, name: 'FDR / q', nameTextStyle: { color: chartTheme.muted, fontSize: 10 } }),
    series: [
      {
        name: 'Estimated FDR',
        type: 'line',
        showSymbol: rows.length <= 60,
        symbolSize: 3,
        lineStyle: { color: chartTheme.orange, width: 1.6 },
        itemStyle: { color: chartTheme.orange },
        data: sorted.map((row) => [row.score_threshold, row.estimated_fdr]),
      },
      {
        name: 'Running q-value',
        type: 'line',
        showSymbol: rows.length <= 60,
        symbolSize: 3,
        lineStyle: { color: chartTheme.teal, width: 1.8 },
        itemStyle: { color: chartTheme.teal },
        data: sorted.map((row) => [row.score_threshold, row.qvalue_running_min]),
      },
    ],
  }
})

const histogramOption = computed(() => {
  const histogram = annotation.value?.score_histogram
  if (!histogram || !histogram.labels?.length) return null
  return {
    animationDuration: 500,
    grid: baseGrid({ top: 26, bottom: 38, left: 12, right: 18 }),
    tooltip: tooltip({ trigger: 'axis' }),
    xAxis: categoryAxis({ data: histogram.labels }),
    yAxis: valueAxis({ name: 'Candidates', nameTextStyle: { color: chartTheme.muted, fontSize: 10 } }),
    series: [
      {
        name: 'Spectrum candidates',
        type: 'bar',
        barMaxWidth: 26,
        itemStyle: { color: chartTheme.teal, borderRadius: [3, 3, 0, 0] },
        label: { show: true, position: 'top', color: chartTheme.muted, fontSize: 9, fontFamily: "'JetBrains Mono Variable', monospace" },
        data: histogram.counts,
      },
    ],
  }
})

function statusColor(status) {
  if (status === 'ms2_supported') return chartTheme.teal
  if (status === 'ms2_weak') return chartTheme.orange
  if (status === 'ms2_rejected') return chartTheme.rose
  return chartTheme.slate
}

const topCandidatesOption = computed(() => {
  const top = annotation.value?.top_candidates || []
  if (!top.length) return null
  const items = [...top].slice(0, 8).reverse()
  const labels = items.map((row) => `${row.compound_name || 'Unnamed'} · f${row.feature_index}`)
  return {
    animationDuration: 500,
    grid: baseGrid({ top: 12, bottom: 30, left: 132, right: 26 }),
    tooltip: tooltip({ trigger: 'axis', axisPointer: { type: 'shadow' } }),
    xAxis: valueAxis({ min: 0, max: 1, name: 'Cosine', nameTextStyle: { color: chartTheme.muted, fontSize: 10 } }),
    yAxis: categoryAxis({
      data: labels,
      axisLabel: { color: chartTheme.inkSoft, fontSize: 10, width: 112, overflow: 'truncate' },
    }),
    series: [
      {
        name: 'Cosine',
        type: 'bar',
        barMaxWidth: 16,
        data: items.map((row) => ({
          value: Number(row.cosine) || 0,
          itemStyle: { color: statusColor(row.status), borderRadius: [0, 3, 3, 0] },
        })),
        label: {
          show: true,
          position: 'right',
          color: chartTheme.muted,
          fontSize: 9,
          formatter: (params) => Number(params.value).toFixed(3),
        },
      },
    ],
  }
})

const rows = computed(() => candidates.value?.rows || [])
const total = computed(() => candidates.value?.total || 0)
const hasPrev = computed(() => offset.value > 0)
const hasNext = computed(() => offset.value + rows.value.length < total.value)

function statusTone(status) {
  if (status === 'ms2_supported' || status === 'ms1_exact_mass') return 'ok'
  if (status === 'ms2_weak' || status === 'no_ms2') return 'warn'
  if (status === 'ms2_rejected') return 'bad'
  return 'muted'
}

function rtTone(status) {
  if (status === 'rt_consistent') return 'ok'
  if (status === 'rt_outlier') return 'bad'
  return 'muted'
}

function decisionTone(decision) {
  if (decision === 'accepted') return 'ok'
  if (decision === 'rejected') return 'bad'
  if (decision === 'deferred') return 'warn'
  return 'muted'
}

function label(value) {
  return String(value || 'unknown').replace(/_/g, ' ')
}

function asNum(value) {
  const n = Number(value)
  return Number.isFinite(n) ? n : NaN
}

function fmtInt(value) {
  const n = asNum(value)
  if (!Number.isFinite(n)) return '—'
  return new Intl.NumberFormat('en-US').format(n)
}

function fmtNum(value, digits = 3) {
  const n = asNum(value)
  return Number.isFinite(n) ? n.toFixed(digits) : '—'
}

function fmtPct(value) {
  const n = asNum(value)
  return Number.isFinite(n) ? `${Math.round(n * 100)}%` : '—'
}

function fmtQ(value) {
  const n = asNum(value)
  if (!Number.isFinite(n)) return '—'
  if (n === 0) return '0'
  return n < 0.001 ? n.toExponential(2) : n.toFixed(3)
}

function shortId(value, limit = 44) {
  const text = String(value || '')
  return text.length > limit ? `${text.slice(0, limit - 1)}…` : text
}

function rowTone(row) {
  return selectedKey.value === row.candidate_key ? 'is-selected' : ''
}

const mirror = computed(() => detail.value?.mirror || null)
const mirrorOption = computed(() => {
  const m = mirror.value
  if (!m) return null
  const observed = m.observed_peaks || []
  const library = m.library_peaks || []
  const obsMax = Math.max(...observed.map((peak) => peak.intensity), 0)
  const libMax = Math.max(...library.map((peak) => peak.intensity), 0)
  if (!obsMax || !libMax) return null
  const bucketKey = (mz) => Number(mz).toFixed(3)
  const buckets = new Map()
  const ensure = (key, mz) => {
    if (!buckets.has(key)) buckets.set(key, { key, mz, observed: null, library: null })
    const bucket = buckets.get(key)
    if (mz < bucket.mz) bucket.mz = mz
    return bucket
  }
  for (const pair of m.matched_pairs || []) {
    const bucket = ensure(bucketKey(pair.observed_mz), pair.observed_mz)
    const obsValue = (Number(pair.observed_intensity) / obsMax) * 100
    const libValue = -(Number(pair.library_intensity) / libMax) * 100
    bucket.observed = Math.max(bucket.observed || 0, obsValue)
    bucket.library = Math.min(bucket.library ?? 0, libValue)
  }
  for (const peak of observed) {
    const bucket = ensure(bucketKey(peak.mz), peak.mz)
    const value = (Number(peak.intensity) / obsMax) * 100
    bucket.observed = Math.max(bucket.observed || 0, value)
  }
  for (const peak of library) {
    const bucket = ensure(bucketKey(peak.mz), peak.mz)
    const value = -(Number(peak.intensity) / libMax) * 100
    bucket.library = Math.min(bucket.library ?? 0, value)
  }
  const ordered = [...buckets.values()].sort((a, b) => a.mz - b.mz)
  if (!ordered.length) return null
  const labelInterval = Math.max(1, Math.ceil(ordered.length / 8))
  return {
    animationDuration: 300,
    grid: baseGrid({ top: 32, bottom: 38, left: 12, right: 18 }),
    tooltip: {
      ...tooltip({ trigger: 'axis' }),
      formatter: (items) => {
        const list = Array.isArray(items) ? items : [items]
        if (!list.length) return ''
        const bucket = ordered[list[0].dataIndex]
        if (!bucket) return ''
        const lines = [`m/z ${fmtNum(bucket.mz, 4)}`]
        if (bucket.observed !== null) lines.push(`Observed MS2: ${fmtNum(bucket.observed, 1)}%`)
        if (bucket.library !== null) lines.push(`Library spectrum: ${fmtNum(Math.abs(bucket.library), 1)}%`)
        return lines.join('<br/>')
      },
    },
    legend: legend({ top: 0 }),
    xAxis: categoryAxis({
      data: ordered.map((bucket) => bucket.key),
      axisLabel: {
        color: chartTheme.muted,
        fontSize: 9,
        fontFamily: "'JetBrains Mono Variable', monospace",
        interval: (index) => index % labelInterval === 0,
        formatter: (value) => fmtNum(value, 1),
      },
    }),
    yAxis: valueAxis({
      min: -100,
      max: 100,
      interval: 50,
      axisLabel: {
        color: chartTheme.muted,
        fontSize: 9,
        fontFamily: "'JetBrains Mono Variable', monospace",
        formatter: (value) => `${Math.abs(Math.round(value))}%`,
      },
    }),
    series: [
      {
        name: 'Observed MS2',
        type: 'bar',
        barGap: '-100%',
        barWidth: '68%',
        itemStyle: { color: chartTheme.teal },
        data: ordered.map((bucket) => bucket.observed),
      },
      {
        name: 'Library spectrum',
        type: 'bar',
        barGap: '-100%',
        barWidth: '68%',
        itemStyle: { color: chartTheme.orange },
        data: ordered.map((bucket) => bucket.library),
      },
    ],
  }
})

const detailCandidate = computed(() => detail.value?.candidate || {})
const detailFields = computed(() => {
  const candidate = detailCandidate.value
  const d = detail.value
  if (!d) return []
  const fields = []
  const add = (labelText, value, mono = false) => {
    if (value === undefined || value === null || value === '') return
    fields.push({ label: labelText, value: String(value), mono })
  }
  if (d.candidate_type === 'spectrum') {
    add('Feature index', candidate.feature_index, true)
    add('Compound', candidate.compound_name)
    add('Formula', candidate.formula, true)
    add('InChIKey', candidate.inchikey, true)
    add('Query sample', candidate.query_sample, true)
    add('Query m/z', fmtNum(candidate.query_mz, 4), true)
    add('Query RT', `${fmtNum(candidate.query_rt_seconds, 2)} s`, true)
    add('Library spectrum', candidate.library_spectrum_id, true)
    add('Library adduct', candidate.library_adduct, true)
    add('Precursor error', `${fmtNum(candidate.precursor_error_ppm, 2)} ppm`, true)
    add('Cosine', fmtNum(candidate.cosine, 4), true)
    add('Matched fraction', `${fmtPct(candidate.matched_fraction)} · ${candidate.matched_peaks || 0} peaks`, true)
    add('Decoy cosine', fmtNum(candidate.decoy_cosine, 4), true)
    add('Score margin', fmtNum(candidate.score_margin, 4), true)
    add('MS2 status', candidate.status)
    add('TDC outcome', candidate.tdc_outcome)
    add('FDR q-value', candidate.fdr_qvalue ? fmtQ(candidate.fdr_qvalue) : '')
    add('RT reference', candidate.rt_reference_seconds ? `${fmtNum(candidate.rt_reference_seconds, 2)} s · Δ ${fmtNum(candidate.rt_error_seconds, 2)} s · ±${fmtNum(candidate.rt_tolerance_seconds, 1)} s` : '')
    add('RT status', candidate.rt_status)
    add('C12 / C13 intensity', `${fmtInt(candidate.c12_intensity)} / ${fmtInt(candidate.c13_intensity)}`, true)
    add('QC / max intensity', `${fmtInt(candidate.qc_intensity)} / ${fmtInt(candidate.max_intensity)}`, true)
    add('Library source', candidate.library_source)
    add('Library licence', candidate.library_license)
    add('Flags', candidate.flags, true)
  } else {
    add('Feature index', candidate.feature_index, true)
    add('Compound', candidate.compound_name)
    add('Compound ID', candidate.compound_id, true)
    add('Formula', candidate.formula, true)
    add('Exact mass', `${fmtNum(candidate.exact_mass, 4)} (${candidate.mass_type || 'unknown'})`, true)
    add('InChIKey', candidate.inchikey, true)
    add('KEGG', candidate.kegg_id, true)
    add('PubChem', candidate.pubchem_id, true)
    add('CAS', candidate.cas, true)
    add('Query sample', candidate.query_sample, true)
    add('Query m/z', fmtNum(candidate.query_mz, 4), true)
    add('Query RT', `${fmtNum(candidate.query_rt_seconds, 2)} s`, true)
    add('Adduct', candidate.adduct, true)
    add('Theoretical m/z', fmtNum(candidate.theoretical_mz, 4), true)
    add('m/z error', `${fmtNum(candidate.mz_error_ppm, 2)} ppm`, true)
    add('Status', candidate.status)
    add('RT status', candidate.rt_status)
    add('Source', candidate.source)
    add('Licence', candidate.license)
    add('Flags', candidate.flags, true)
  }
  const review = d.review
  add('Review decision', review?.decision || 'pending')
  add('Reviewer', review?.reviewer)
  add('Review note', review?.note)
  return fields
})

const libraryRows = computed(() => {
  const record = detail.value?.library_spectrum?.record
  if (!record) return []
  return [
    ['Source', record.source],
    ['Source record', record.source_record_id],
    ['Precursor m/z', record.precursor_mz ? `${record.precursor_mz} (${record.precursor_mz_type || 'unknown'})` : ''],
    ['Collision energy', record.collision_energy ? `${record.collision_energy} ${record.collision_energy_unit || ''}`.trim() : ''],
    ['Instrument', record.instrument],
    ['Spectrum type', record.spectrum_type],
  ]
    .filter(([, value]) => value)
    .map(([labelText, value]) => ({ label: labelText, value: String(value) }))
})

const detailWarnings = computed(() => detail.value?.warnings || [])

onBeforeUnmount(() => {
  detailSeq++
  candidatesSeq++
  annotationSeq++
})
</script>

<template>
  <section v-if="run" class="live-annotation" aria-labelledby="live-annotation-title">
    <header class="step-head">
      <div>
        <p class="step-kicker">Live annotation step</p>
        <h3 id="live-annotation-title">Spectral library annotation &amp; MS2 evidence</h3>
        <p>
          Library candidates, TDC calibration and detail evidence for this run. Candidate tables and reviews stay
          backed by the stored <code>library_match</code> artifacts; MS2 mirrors are extracted from the run's mzML and
          the canonical library spectrum on demand.
        </p>
      </div>
      <div class="step-head-actions">
        <label class="polarity-field">
          <span class="field-label">Polarity</span>
          <select v-model="polarity" class="input" :disabled="polarityOptions.length < 2" @change="onPolarityChange">
            <option v-for="option in polarityOptions" :key="option" :value="option">{{ option }}</option>
          </select>
        </label>
        <button class="btn btn-soft" type="button" :disabled="annotationLoading" @click="refresh">
          <PhArrowClockwise :size="14" weight="bold" :class="{ spin: annotationLoading }" aria-hidden="true" />
          Refresh annotation
        </button>
      </div>
    </header>

    <p v-if="annotationError" class="step-error" role="alert">
      <PhWarningCircle :size="15" weight="fill" aria-hidden="true" />
      Could not load annotation data: {{ annotationError }}
    </p>
    <p v-else-if="annotationLoading && !annotation" class="step-empty">Loading annotation summaries…</p>
    <div v-else-if="annotation && !annotationAvailable" class="step-empty">
      <PhChartBar :size="18" weight="bold" aria-hidden="true" />
      <div>
        <strong>No library annotation available for {{ polarity }}.</strong>
        <p>{{ annotation.reason }}</p>
      </div>
    </div>
    <template v-else-if="annotation && annotationAvailable">
      <div v-if="annotationWarnings.length" class="step-warnings">
        <strong>Annotation warnings</strong>
        <ul>
          <li v-for="warning in annotationWarnings" :key="warning">{{ warning }}</li>
        </ul>
      </div>

      <div class="annotation-stats">
        <article v-for="card in statCards" :key="card.label" class="annotation-stat" :class="'tone-' + card.tone">
          <span class="stat-label">{{ card.label }}</span>
          <strong class="mono">{{ card.value }}</strong>
          <small>{{ card.detail }}</small>
        </article>
      </div>

      <div class="annotation-charts">
        <ChartCard
          v-if="calibrationOption"
          title="TDC calibration curve"
          subtitle="Empirical target-decoy FDR and running q-value across cosine thresholds (shifted-fragment decoys; decoy wins ties)."
          :option="calibrationOption"
          height="270px"
          chart-aria-label="TDC FDR calibration curve"
        />
        <ChartCard
          v-if="histogramOption"
          title="Spectrum candidate cosine distribution"
          subtitle="All emitted library spectrum candidate rows by cosine bin."
          :option="histogramOption"
          height="270px"
          chart-aria-label="Library candidate cosine histogram"
        />
        <ChartCard
          v-if="topCandidatesOption"
          title="Top spectrum candidates"
          subtitle="Highest cosine candidates; bar color encodes status."
          :option="topCandidatesOption"
          height="270px"
          chart-aria-label="Top spectrum candidates by cosine"
        />
      </div>
      <p v-if="!calibrationOption && !histogramOption && !topCandidatesOption" class="step-empty">
        No annotation charts are available for this job yet.
      </p>

      <article class="annotation-panel" aria-labelledby="annotation-candidates-title">
        <header class="panel-head-row">
          <div>
            <h4 id="annotation-candidates-title">Annotation candidates</h4>
            <p class="panel-muted">
              Job <span class="mono">{{ annotation.job_id }}</span> · {{ polarity }} ·
              {{ candidatesLoading ? 'loading…' : `${total} matching rows` }}
              <template v-if="summary?.features_with_ms2">
                · {{ fmtInt(summary.features_with_ms2) }} features with observed MS2
              </template>
            </p>
          </div>
          <div class="type-tabs" role="tablist" aria-label="Annotation candidate type">
            <button
              class="type-tab"
              type="button"
              role="tab"
              :aria-selected="candidateType === 'spectrum'"
              :class="{ 'is-active': candidateType === 'spectrum' }"
              @click="onCandidateTypeChange('spectrum')"
            >
              MS2 spectrum candidates
            </button>
            <button
              class="type-tab"
              type="button"
              role="tab"
              :aria-selected="candidateType === 'compound'"
              :class="{ 'is-active': candidateType === 'compound' }"
              @click="onCandidateTypeChange('compound')"
            >
              MS1 compound candidates
            </button>
          </div>
        </header>

        <div class="annotation-controls">
          <form class="search-form" role="search" @submit.prevent="applySearch">
            <label class="field">
              <span class="field-label">Search annotation</span>
              <div class="search-row">
                <input
                  v-model="query"
                  class="input"
                  type="search"
                  placeholder="compound, library id, feature # or sample"
                  aria-label="Search annotation candidates"
                />
                <button class="btn btn-soft" type="submit">Search</button>
                <button v-if="appliedQuery" class="btn btn-soft" type="button" @click="clearSearch">Clear</button>
              </div>
            </label>
          </form>
          <label class="field">
            <span class="field-label">Status</span>
            <select v-model="statusFilter" class="input" :disabled="candidateType !== 'spectrum'" @change="onFilterChange">
              <option v-for="option in STATUS_OPTIONS" :key="option.value" :value="option.value">{{ option.label }}</option>
            </select>
          </label>
          <label class="field">
            <span class="field-label">Review decision</span>
            <select v-model="decisionFilter" class="input" @change="onFilterChange">
              <option v-for="option in DECISION_OPTIONS" :key="option.value" :value="option.value">{{ option.label }}</option>
            </select>
          </label>
        </div>

        <p v-if="candidatesError" class="step-error" role="alert">
          <PhWarningCircle :size="15" weight="fill" aria-hidden="true" />
          {{ candidatesError }}
        </p>

        <div class="table-scroll-wrap" :aria-busy="candidatesLoading">
          <table class="annotation-table">
            <thead>
              <tr>
                <th scope="col">Feature</th>
                <th scope="col">Query m/z</th>
                <th scope="col">RT (s)</th>
                <th scope="col">Sample</th>
                <th scope="col">Candidate</th>
                <th scope="col">{{ candidateType === 'spectrum' ? 'Library adduct' : 'Adduct' }}</th>
                <template v-if="candidateType === 'spectrum'">
                  <th scope="col">Cosine</th>
                  <th scope="col">Matched</th>
                  <th scope="col">FDR q</th>
                  <th scope="col">Status</th>
                  <th scope="col">RT</th>
                </template>
                <template v-else>
                  <th scope="col">Δ ppm</th>
                  <th scope="col">Formula</th>
                  <th scope="col">Status</th>
                  <th scope="col">RT</th>
                </template>
                <th scope="col">Decision</th>
                <th scope="col">Evidence</th>
              </tr>
            </thead>
            <tbody v-if="rows.length">
              <tr v-for="row in rows" :key="row.candidate_key" :class="rowTone(row)">
                <td><span class="mono">{{ row.feature_index }}</span></td>
                <td><span class="mono">{{ fmtNum(row.query_mz, 4) }}</span></td>
                <td><span class="mono">{{ fmtNum(row.query_rt_seconds, 1) }}</span></td>
                <td><span class="mono">{{ row.query_sample || '—' }}</span></td>
                <td>
                  <div class="candidate-cell">
                    <strong>{{ row.compound_name || 'Unnamed compound' }}</strong>
                    <span class="mono candidate-id" :title="candidateType === 'spectrum' ? row.library_spectrum_id : row.compound_id">
                      {{ shortId(candidateType === 'spectrum' ? row.library_spectrum_id : row.compound_id) }}
                    </span>
                  </div>
                </td>
                <td><span class="mono">{{ (candidateType === 'spectrum' ? row.library_adduct : row.adduct) || '—' }}</span></td>
                <template v-if="candidateType === 'spectrum'">
                  <td><span class="mono">{{ fmtNum(row.cosine, 3) }}</span></td>
                  <td><span class="mono">{{ fmtPct(row.matched_fraction) }}</span></td>
                  <td>
                    <span class="mono">{{ fmtQ(row.fdr_qvalue) }}</span>
                    <span v-if="row.tdc_outcome" class="tdc-tag">{{ row.tdc_outcome }}</span>
                  </td>
                  <td><span class="state-pill" :class="'tone-' + statusTone(row.status)">{{ label(row.status) }}</span></td>
                </template>
                <template v-else>
                  <td><span class="mono">{{ fmtNum(row.mz_error_ppm, 2) }}</span></td>
                  <td><span class="mono">{{ row.formula || '—' }}</span></td>
                  <td><span class="state-pill" :class="'tone-' + statusTone(row.status)">{{ label(row.status) }}</span></td>
                </template>
                <td>
                  <span class="state-pill" :class="'tone-' + rtTone(row.rt_status)">{{ label(row.rt_status) }}</span>
                </td>
                <td>
                  <span class="state-pill" :class="'tone-' + decisionTone(row.decision)">{{ row.decision || 'pending' }}</span>
                </td>
                <td>
                  <button class="btn btn-soft view-btn" type="button" :aria-pressed="selectedKey === row.candidate_key" @click="openCandidate(row)">
                    {{ selectedKey === row.candidate_key ? 'Hide' : 'View' }}
                  </button>
                </td>
              </tr>
            </tbody>
          </table>
          <p v-if="candidatesLoading && !candidates" class="panel-empty">Loading annotation candidates…</p>
          <p v-else-if="!candidatesLoading && candidates && !rows.length" class="panel-empty">
            No candidates match these filters.
          </p>
        </div>

        <footer class="annotation-pager">
          <span class="pager-meta">
            {{ total ? `${offset + 1}–${offset + rows.length} of ${total}` : '0 rows' }}
            <span v-if="candidatesLoading"> · loading…</span>
          </span>
          <div class="pager-actions">
            <button class="btn btn-soft pager-btn" type="button" :disabled="!hasPrev || candidatesLoading" @click="goPage(-1)">Previous</button>
            <button class="btn btn-soft pager-btn" type="button" :disabled="!hasNext || candidatesLoading" @click="goPage(1)">Next</button>
          </div>
        </footer>
      </article>

      <article v-if="detailLoading || detail || detailError" class="annotation-panel detail-panel" aria-live="polite">
        <p v-if="detailLoading" class="panel-empty">Extracting MS2 scan and library spectrum evidence…</p>
        <p v-else-if="detailError" class="step-error" role="alert">
          <PhWarningCircle :size="15" weight="fill" aria-hidden="true" />
          Could not load candidate evidence: {{ detailError }}
        </p>
        <template v-else-if="detail">
          <header class="detail-head">
            <div>
              <p class="step-kicker">Candidate evidence</p>
              <h4>{{ detailCandidate.compound_name || 'Unnamed compound' }}</h4>
              <p class="mono detail-key">{{ detail.candidate_key }}</p>
            </div>
            <div class="detail-head-actions">
              <span v-if="detail.candidate_type === 'spectrum'" class="state-pill" :class="'tone-' + statusTone(detailCandidate.status)">{{ label(detailCandidate.status) }}</span>
              <span class="state-pill" :class="'tone-' + decisionTone(detail.review?.decision || 'pending')">{{ detail.review?.decision || 'pending' }}</span>
              <button class="icon-btn" type="button" aria-label="Close candidate evidence" @click="closeDetail">
                <PhX :size="14" weight="bold" aria-hidden="true" />
              </button>
            </div>
          </header>

          <div v-if="detailWarnings.length" class="step-warnings">
            <strong>Evidence notes</strong>
            <ul>
              <li v-for="warning in detailWarnings" :key="warning">{{ warning }}</li>
            </ul>
          </div>

          <div class="detail-layout">
            <div class="detail-info">
              <dl class="field-grid">
                <div v-for="field in detailFields" :key="field.label">
                  <dt>{{ field.label }}</dt>
                  <dd :class="{ mono: field.mono }">{{ field.value }}</dd>
                </div>
              </dl>
              <template v-if="libraryRows.length">
                <h5>Library spectrum record</h5>
                <dl class="field-grid field-grid--compact">
                  <div v-for="field in libraryRows" :key="field.label">
                    <dt>{{ field.label }}</dt>
                    <dd>{{ field.value }}</dd>
                  </div>
                </dl>
              </template>
            </div>

            <div v-if="detail.candidate_type === 'spectrum'" class="detail-mirror">
              <ChartCard
                v-if="mirrorOption"
                title="MS2 mirror — observed vs library"
                :subtitle="`${mirror.sample} · scan ${mirror.scan_index} · cosine ${fmtNum(mirror.cosine, 4)} · ${mirror.matched_peaks} matched peaks (${fmtPct(mirror.matched_fraction)})`"
                :option="mirrorOption"
                height="300px"
                :zoomable="false"
                chart-aria-label="Observed MS2 versus library mirror spectrum"
                footnote="Observed peaks are extracted from the run mzML with the same top-peak limit as library matching; library peaks come from the canonical spectrum. Intentional mirror: observed above, library below."
              />
              <div v-else class="empty-inline">
                <strong>MS2 mirror unavailable.</strong>
                <p>No usable observed MS2 scan or library peak list could be extracted for this candidate; see evidence notes.</p>
              </div>
              <div v-if="detail.observed_scans?.length" class="scan-list">
                <h5>Assigned MS2 scans for this feature</h5>
                <ul>
                  <li v-for="scan in detail.observed_scans" :key="scan.scan_index" :class="{ 'is-best': scan.selected }">
                    <span class="mono">scan {{ scan.scan_index }}</span>
                    <span class="mono">MS2 RT {{ fmtNum(scan.ms2_rt_seconds, 1) }} s</span>
                    <span v-if="scan.usable" class="mono">cosine {{ fmtNum(scan.cosine, 3) }} · {{ scan.matched_peaks }} peaks</span>
                    <span v-else class="scan-note">{{ scan.note || 'not usable' }}</span>
                    <span v-if="scan.selected" class="state-pill tone-ok">best mirror</span>
                  </li>
                </ul>
              </div>
            </div>
          </div>
        </template>
      </article>
    </template>
  </section>
</template>

<style scoped>
.live-annotation {
  margin-top: 14px;
  padding: 14px;
  border: 1px solid var(--line);
  border-radius: 10px;
  background: var(--surface);
}

.step-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
}

.step-kicker {
  color: var(--teal-deep);
  font-family: var(--font-mono);
  font-size: 9.5px;
  font-weight: 600;
  letter-spacing: 0.06em;
  text-transform: uppercase;
}

.step-head h3 {
  margin-top: 2px;
  color: var(--ink-strong);
  font-size: 14px;
  font-weight: 650;
  letter-spacing: -0.015em;
}

.step-head p:last-child {
  max-width: 96ch;
  margin-top: 3px;
  color: var(--muted);
  font-size: 11px;
  line-height: 1.5;
}

.step-head-actions {
  display: flex;
  align-items: flex-end;
  flex: none;
  gap: 8px;
}

.polarity-field {
  display: flex;
  flex-direction: column;
  gap: 4px;
  width: 84px;
}

.step-head-actions .btn {
  min-height: 31px;
  font-size: 10.5px;
}

.input {
  width: 100%;
  min-height: 31px;
  padding: 5px 8px;
  border: 1px solid var(--line-strong);
  border-radius: 7px;
  background: #ffffff;
  color: var(--ink);
  font-size: 11px;
  line-height: 1.4;
}

.input:focus {
  outline: none;
  border-color: var(--color-secondary);
  box-shadow: 0 0 0 3px rgba(59, 130, 246, 0.15);
}

.input:disabled {
  background: var(--surface-sunken);
  color: var(--muted);
}

.field {
  display: flex;
  flex-direction: column;
  gap: 4px;
  min-width: 0;
}

.field-label {
  color: var(--ink-soft);
  font-size: 10px;
  font-weight: 600;
  line-height: 1.35;
}

.step-error {
  display: flex;
  align-items: flex-start;
  gap: 6px;
  margin-top: 10px;
  padding: 7px 9px;
  border: 1px solid #fecaca;
  border-radius: 7px;
  background: var(--danger-soft);
  color: var(--danger);
  font-size: 11px;
  line-height: 1.45;
}

.step-empty {
  display: flex;
  align-items: center;
  gap: 9px;
  margin-top: 12px;
  padding: 18px 12px;
  border: 1px dashed var(--line-strong);
  border-radius: 8px;
  background: var(--surface-muted);
  color: var(--muted);
  font-size: 11px;
  line-height: 1.5;
}

.step-empty strong {
  display: block;
  color: var(--ink-soft);
}

.step-empty p {
  margin-top: 2px;
}

.step-warnings {
  margin-top: 10px;
  padding: 8px 10px;
  border: 1px solid #fde68a;
  border-radius: 7px;
  background: var(--warning-soft);
  color: var(--warning);
  font-size: 10.5px;
  line-height: 1.5;
}

.step-warnings ul {
  margin: 4px 0 0;
  padding-left: 16px;
}

.annotation-stats {
  display: grid;
  grid-template-columns: repeat(5, minmax(0, 1fr));
  gap: 8px;
  margin-top: 12px;
}

.annotation-stat {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
  padding: 9px 10px;
  border: 1px solid var(--line);
  border-radius: 8px;
  background: var(--surface-muted);
  border-top-width: 2px;
}

.annotation-stat.tone-ok {
  border-top-color: var(--success);
}

.annotation-stat.tone-busy {
  border-top-color: var(--color-secondary);
}

.annotation-stat.tone-violet {
  border-top-color: #7c3aed;
}

.annotation-stat.tone-amber {
  border-top-color: var(--warning);
}

.annotation-stat .stat-label {
  color: var(--muted);
  font-size: 9.5px;
  font-weight: 600;
  letter-spacing: 0.03em;
  text-transform: uppercase;
}

.annotation-stat strong {
  color: var(--ink-strong);
  font-size: 17px;
  font-weight: 650;
  line-height: 1.2;
}

.annotation-stat small {
  color: var(--faint);
  font-size: 9.5px;
  line-height: 1.4;
}

.annotation-charts {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 10px;
  margin-top: 12px;
}

.annotation-charts > :first-child {
  grid-column: 1 / -1;
}

.annotation-panel {
  margin-top: 12px;
  padding: 12px;
  border: 1px solid var(--line);
  border-radius: 9px;
  background: var(--surface-muted);
}

.panel-head-row {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 10px;
  flex-wrap: wrap;
}

.panel-head-row h4,
.detail-head h4 {
  color: var(--ink-strong);
  font-size: 12.5px;
  font-weight: 650;
  letter-spacing: -0.01em;
}

.panel-muted {
  margin-top: 2px;
  color: var(--faint);
  font-size: 10.5px;
  line-height: 1.45;
}

.type-tabs {
  display: inline-flex;
  padding: 2px;
  border: 1px solid var(--line);
  border-radius: 8px;
  background: var(--surface);
}

.type-tab {
  padding: 5px 9px;
  border: 0;
  border-radius: 6px;
  background: transparent;
  color: var(--muted);
  font-size: 10.5px;
  font-weight: 600;
  cursor: pointer;
  white-space: nowrap;
}

.type-tab.is-active {
  background: var(--ink-strong);
  color: #ffffff;
}

.annotation-controls {
  display: grid;
  grid-template-columns: minmax(220px, 1fr) 170px 170px;
  gap: 8px;
  margin-top: 10px;
}

.search-row {
  display: flex;
  gap: 6px;
}

.search-row .btn {
  flex: none;
  min-height: 31px;
  padding: 0 9px;
  font-size: 10px;
}

.table-scroll-wrap {
  position: relative;
  max-width: 100%;
  max-height: 400px;
  margin-top: 10px;
  overflow: auto;
  border: 1px solid var(--line);
  border-radius: 8px;
  background: var(--surface);
}

.annotation-table {
  width: 100%;
  min-width: max-content;
  border-collapse: collapse;
  font-size: 10.5px;
}

.annotation-table th {
  position: sticky;
  top: 0;
  z-index: 1;
  padding: 7px 8px;
  border-bottom: 1px solid var(--line);
  background: var(--surface-muted);
  color: var(--muted);
  font-family: var(--font-mono);
  font-size: 9px;
  font-weight: 600;
  letter-spacing: 0.04em;
  text-align: left;
  text-transform: uppercase;
  white-space: nowrap;
}

.annotation-table td {
  padding: 6px 8px;
  border-bottom: 1px solid var(--line);
  color: var(--ink-soft);
  white-space: nowrap;
}

.annotation-table tbody tr:last-child td {
  border-bottom: 0;
}

.annotation-table tbody tr:hover td {
  background: #f8fbff;
}

.annotation-table tbody tr.is-selected td {
  background: #eff6ff;
}

.candidate-cell {
  display: flex;
  flex-direction: column;
  gap: 2px;
  max-width: 250px;
}

.candidate-cell strong {
  overflow: hidden;
  color: var(--ink-strong);
  font-size: 10.5px;
  font-weight: 600;
  text-overflow: ellipsis;
}

.candidate-id {
  overflow: hidden;
  color: var(--faint);
  font-size: 9px;
  text-overflow: ellipsis;
}

.tdc-tag {
  margin-left: 4px;
  padding: 1px 4px;
  border-radius: 4px;
  background: var(--surface-sunken);
  color: var(--muted);
  font-family: var(--font-mono);
  font-size: 8px;
  line-height: 1.4;
  text-transform: uppercase;
}

.state-pill {
  display: inline-flex;
  align-items: center;
  padding: 2px 6px;
  border-radius: 999px;
  font-family: var(--font-mono);
  font-size: 9px;
  font-weight: 600;
  line-height: 1.4;
  white-space: nowrap;
}

.state-pill.tone-ok {
  background: var(--success-soft);
  color: var(--success);
}

.state-pill.tone-warn {
  background: var(--warning-soft);
  color: var(--warning);
}

.state-pill.tone-bad {
  background: var(--danger-soft);
  color: var(--danger);
}

.state-pill.tone-muted {
  background: var(--surface-sunken);
  color: var(--muted);
}

.view-btn {
  min-height: 25px;
  padding: 0 8px;
  font-size: 9.5px;
}

.panel-empty {
  padding: 18px 12px;
  color: var(--muted);
  font-size: 11px;
  text-align: center;
}

.annotation-pager {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  margin-top: 9px;
}

.pager-meta {
  color: var(--muted);
  font-family: var(--font-mono);
  font-size: 9.5px;
}

.pager-actions {
  display: flex;
  gap: 6px;
}

.pager-btn {
  min-height: 27px;
  padding: 0 9px;
  font-size: 10px;
}

.detail-panel {
  background: var(--surface);
}

.detail-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 10px;
}

.detail-key {
  margin-top: 2px;
  color: var(--faint);
  font-size: 9.5px;
  overflow-wrap: anywhere;
}

.detail-head-actions {
  display: flex;
  align-items: center;
  gap: 6px;
  flex: none;
}

.detail-layout {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 1.05fr);
  gap: 14px;
  margin-top: 10px;
}

.field-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 6px 10px;
  margin: 0;
}

.field-grid > div {
  min-width: 0;
  padding: 6px 7px;
  border: 1px solid var(--line);
  border-radius: 6px;
  background: var(--surface-muted);
}

.field-grid dt {
  color: var(--faint);
  font-size: 9px;
  font-weight: 600;
  letter-spacing: 0.03em;
  text-transform: uppercase;
}

.field-grid dd {
  margin: 2px 0 0;
  color: var(--ink-soft);
  font-size: 10px;
  line-height: 1.4;
  overflow-wrap: anywhere;
}

.field-grid dd.mono {
  font-size: 9.5px;
}

.field-grid--compact {
  grid-template-columns: repeat(2, minmax(0, 1fr));
}

.detail-info h5,
.scan-list h5 {
  margin: 10px 0 5px;
  color: var(--ink-soft);
  font-size: 10px;
  font-weight: 600;
  letter-spacing: 0.03em;
  text-transform: uppercase;
}

.detail-mirror {
  min-width: 0;
}

.empty-inline {
  padding: 14px;
  border: 1px dashed var(--line-strong);
  border-radius: 8px;
  background: var(--surface-muted);
  color: var(--muted);
  font-size: 11px;
  line-height: 1.5;
}

.empty-inline strong {
  color: var(--ink-soft);
}

.scan-list ul {
  margin: 0;
  padding: 0;
  list-style: none;
}

.scan-list li {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px 10px;
  padding: 6px 8px;
  border: 1px solid var(--line);
  border-radius: 6px;
  background: var(--surface-muted);
  color: var(--ink-soft);
  font-size: 10px;
}

.scan-list li + li {
  margin-top: 5px;
}

.scan-list li.is-best {
  border-color: #bbf7d0;
  background: #f4fdf7;
}

.scan-note {
  color: var(--warning);
  font-size: 9.5px;
}

.spin {
  animation: annotation-spin 0.9s linear infinite;
}

@keyframes annotation-spin {
  to {
    transform: rotate(360deg);
  }
}

@media (max-width: 1280px) {
  .annotation-charts {
    grid-template-columns: minmax(0, 1fr);
  }

  .annotation-charts > :first-child {
    grid-column: auto;
  }
}

@media (max-width: 1100px) {
  .annotation-stats {
    grid-template-columns: repeat(3, minmax(0, 1fr));
  }

  .detail-layout {
    grid-template-columns: minmax(0, 1fr);
  }
}

@media (max-width: 720px) {
  .step-head {
    flex-direction: column;
  }

  .step-head-actions {
    align-items: stretch;
    width: 100%;
  }

  .annotation-stats {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .annotation-controls {
    grid-template-columns: minmax(0, 1fr);
  }

  .field-grid {
    grid-template-columns: minmax(0, 1fr);
  }

  .detail-head {
    flex-direction: column;
  }
}
</style>
