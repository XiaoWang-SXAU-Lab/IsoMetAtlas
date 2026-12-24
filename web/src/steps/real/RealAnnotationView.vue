<script setup>
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import {
  PhCheckCircle,
  PhFlask,
  PhInfo,
  PhShieldCheck,
  PhWarningCircle,
  PhXCircle,
} from '@phosphor-icons/vue'
import ChartCard from '../../components/charts/ChartCard.vue'
import MetricStrip from '../../components/MetricStrip.vue'
import DataTable from '../../components/DataTable.vue'
import { workspace } from '../../store/workspace'
import { realTraces } from '../../data/realTraces.js'
import { axisZoom } from '../../charts/zoom'
import {
  baseGrid,
  categoryAxis,
  chartColors,
  chartTheme,
  fontMono,
  fontSans,
  hexToRgba,
  tooltip,
  valueAxis,
} from '../../charts/theme'
import { fmtInt, fmtNum, fmtSigned } from '../../utils/format'

/* ------------------------------------------------------------------------- */
/* Real data — accepted legacy annotations + the observed CP26086 MS2 trace.  */
/* Nothing here is synthetic; no value is imported from demo.js.              */
/* ------------------------------------------------------------------------- */
const data = computed(() => workspace.results.annotation || {})
const metrics = computed(() => data.value.metrics || {})
const selected = computed(() => data.value.selected || {})
const scatter = computed(() => data.value.scatter || [])
const sources = computed(() => data.value.sources || [])
const rows = computed(() => data.value.table || [])
const limitations = computed(() => {
  const list = data.value.limitations
  return Array.isArray(list) && list.length ? list : []
})
const trace = computed(() => realTraces?.annotation || {})
const observed = computed(() => trace.value.observedMs2 || null)
const mirrorLibrary = computed(() => selected.value.mirrorLibrary || [])

const MS2_MATCH_PPM = 10
const MS2_DISPLAY_PPM = 30

const STATUS_ORDER = ['MS2-level', 'MS1-only', 'MS2 C-conflict', 'MS1 C-conflict', 'Unannotated']
const STATUS_LABEL = {
  ms2_hit: 'MS2-level',
  ms1_only_hit: 'MS1-only',
  ms2_carbon_conflict: 'MS2 C-conflict',
  ms1_carbon_conflict: 'MS1 C-conflict',
  none: 'Unannotated',
}
const STATUS_COLORS = {
  'MS2-level': chartColors.teal,
  'MS1-only': chartColors.golden,
  'MS2 C-conflict': chartColors.orange,
  'MS1 C-conflict': chartColors.rose,
  Unannotated: chartColors.slate,
}
const STATUS_TONE = {
  'MS2-level': 'teal',
  'MS1-only': 'gold',
  'MS2 C-conflict': 'orange',
  'MS1 C-conflict': 'rose',
  Unannotated: 'muted',
}
const STATUS_TIP_COLORS = {
  'MS2-level': '#60a5fa',
  'MS1-only': '#fbbf24',
  'MS2 C-conflict': '#fbbf24',
  'MS1 C-conflict': '#fee2e2',
  Unannotated: '#cbd5e1',
}
const EVIDENCE_ICONS = {
  pass: PhCheckCircle,
  warn: PhWarningCircle,
  fail: PhXCircle,
  info: PhInfo,
}

function statusLabel(value) {
  return STATUS_LABEL[value] || value || 'Unannotated'
}
function statusTone(value) {
  return STATUS_TONE[statusLabel(value)] || 'neutral'
}
function hasNumber(value) {
  return value !== null && value !== undefined && value !== '' && Number.isFinite(Number(value))
}
function median(values) {
  const list = values.map(Number).filter(Number.isFinite).sort((a, b) => a - b)
  if (!list.length) return null
  const mid = Math.floor(list.length / 2)
  return list.length % 2 ? list[mid] : (list[mid - 1] + list[mid]) / 2
}

const shortNodeId = computed(() => String(selected.value.nodeId || '').split(':').pop() || selected.value.component || '—')
const selectedName = computed(
  () => selected.value.metabolite || selected.value.compound || 'Selected annotation',
)
const selectedSource = computed(() => selected.value.source || selected.value.library || 'Library')
const selectedStatus = computed(
  () => statusLabel(selected.value.annotationStatus || selected.value.status || selected.value.confidence),
)
const selectedScore = computed(() => (hasNumber(selected.value.score) ? Number(selected.value.score) : null))
const selectedMassError = computed(() => {
  if (hasNumber(selected.value.mzError)) return Number(selected.value.mzError)
  if (hasNumber(selected.value.ppmError)) return Number(selected.value.ppmError)
  if (hasNumber(selected.value.observedMz) && hasNumber(selected.value.theoreticalMz)) {
    const theo = Number(selected.value.theoreticalMz)
    return theo ? ((Number(selected.value.observedMz) - theo) / theo) * 1e6 : null
  }
  return null
})
const selectedTheoreticalMz = computed(() =>
  hasNumber(selected.value.theoreticalMz) ? Number(selected.value.theoreticalMz) : null,
)

/* ------------------------------------------------------------------------- */
/* KPI strip                                                                  */
/* ------------------------------------------------------------------------- */
const candidateCount = computed(() => {
  if (hasNumber(metrics.value.candidates)) return Number(metrics.value.candidates)
  return scatter.value.length
})
const acceptedCount = computed(() => {
  if (hasNumber(metrics.value.accepted)) return Number(metrics.value.accepted)
  return scatter.value.filter((point) => hasNumber(point.score) && hasNumber(point.ppmError)).length
})
const ms2LevelCount = computed(() => {
  if (hasNumber(metrics.value.ms2Level)) return Number(metrics.value.ms2Level)
  return scatter.value.filter((point) => ['MS2-level', 'MS2 C-conflict'].includes(statusLabel(point.status))).length
})
const ms1OnlyCount = computed(() => {
  if (hasNumber(metrics.value.ms1Only)) return Number(metrics.value.ms1Only)
  return scatter.value.filter((point) => statusLabel(point.status) === 'MS1-only').length
})
const ms1ConflictCount = computed(() => {
  if (hasNumber(metrics.value.ms1CarbonConflicts)) return Number(metrics.value.ms1CarbonConflicts)
  return scatter.value.filter((point) => statusLabel(point.status) === 'MS1 C-conflict').length
})
const unannotatedCount = computed(() => {
  if (hasNumber(metrics.value.unannotated)) return Number(metrics.value.unannotated)
  return scatter.value.filter((point) => statusLabel(point.status) === 'Unannotated').length
})
const libraryCount = computed(() => {
  if (hasNumber(metrics.value.libraries)) return Number(metrics.value.libraries)
  return sources.value.length
})

const scoreValues = computed(() =>
  scatter.value
    .filter((point) => hasNumber(point.score) && hasNumber(point.ppmError))
    .map((point) => Number(point.score)),
)
const scoreRange = computed(() => {
  const list = scoreValues.value
  if (!list.length) return { min: null, max: null }
  return { min: Math.min(...list), max: Math.max(...list) }
})
const ms2MedianScore = computed(() =>
  median(
    scatter.value
      .filter(
        (point) =>
          hasNumber(point.score) &&
          ['MS2-level', 'MS2 C-conflict'].includes(statusLabel(point.status)),
      )
      .map((point) => point.score),
  ),
)
const ms1MedianScore = computed(() =>
  median(
    scatter.value
      .filter((point) => hasNumber(point.score) && statusLabel(point.status) === 'MS1-only')
      .map((point) => point.score),
  ),
)
const medianScoreValue = computed(() => {
  if (hasNumber(metrics.value.medianScore)) return Number(metrics.value.medianScore)
  return median(scoreValues.value)
})

const acceptedShare = computed(() =>
  candidateCount.value ? (acceptedCount.value / candidateCount.value) * 100 : 0,
)
const ms2Share = computed(() =>
  acceptedCount.value ? (ms2LevelCount.value / acceptedCount.value) * 100 : 0,
)
const ms1Share = computed(() =>
  acceptedCount.value ? (ms1OnlyCount.value / acceptedCount.value) * 100 : 0,
)
const notAcceptedCount = computed(() => {
  const value = candidateCount.value - acceptedCount.value
  return value > 0 ? value : unannotatedCount.value + ms1ConflictCount.value
})

const metricCards = computed(() => [
  {
    label: 'Accepted annotations',
    value: fmtInt(acceptedCount.value),
    unit: 'annotations',
    icon: 'flask',
    tone: 'teal',
    trend: `${fmtNum(acceptedShare.value, 1)}%`,
    trendTone: 'teal',
    caption: `of ${fmtInt(candidateCount.value)} uniform candidates · ${fmtInt(notAcceptedCount.value)} remain unannotated or flagged`,
  },
  {
    label: 'MS2-level hits',
    value: fmtInt(ms2LevelCount.value),
    unit: 'annotations',
    icon: 'waveform',
    tone: 'orange',
    trend: `${fmtNum(ms2Share.value, 1)}%`,
    trendTone: 'neutral',
    caption: `of accepted · includes 1 MS2 carbon conflict, kept explicit`,
  },
  {
    label: 'MS1-only hits',
    value: fmtInt(ms1OnlyCount.value),
    unit: 'annotations',
    icon: 'target',
    tone: 'gold',
    trend: `${fmtNum(ms1Share.value, 1)}%`,
    trendTone: 'neutral',
    caption: 'of accepted · library m/z match only, no MS2 spectrum',
  },
  {
    label: 'Median library score',
    value: fmtNum(medianScoreValue.value, 3),
    icon: 'sparkle',
    tone: 'violet',
      caption: `across ${fmtInt(acceptedCount.value)} accepted · MS2-level median ${fmtNum(ms2MedianScore.value, 3)} vs MS1-only ${fmtNum(ms1MedianScore.value, 3)}`,
  },
])

const scopeLine = computed(() => {
  const base = workspace.project?.scopeNote
  if (base) return base
  return '4 of 29 negative-mode runs. The full C18 manifest includes ISNEG; this legacy evidence export does not.'
})

/* ------------------------------------------------------------------------- */
/* Small formatting helpers (also used inside ECharts tooltip HTML)           */
/* ------------------------------------------------------------------------- */
function escapeHtml(value) {
  return String(value ?? '').replace(/[&<>"']/g, (char) => {
    return { '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[char]
  })
}

function tipRow(label, value, valueColor = '#f1f5f9') {
  return `<div style="display:flex;justify-content:space-between;gap:22px;line-height:1.78;font-size:11.5px"><span style="color:#60a5fa">${escapeHtml(label)}</span><span style="font-family:${fontMono};color:${valueColor};white-space:nowrap">${value}</span></div>`
}

function tipDot(color) {
  return `<span style="display:inline-block;width:6px;height:6px;border-radius:50%;background:${color};margin-right:6px"></span>`
}

function pickPeak(list, x) {
  let best = null
  for (const peak of list) {
    const ppm = Math.abs(peak.mz - x) / x * 1e6
    if (!best || ppm < best.ppm) best = { ...peak, ppm }
  }
  return best
}

/* Normalise peak lists to 100% relative intensity (each spectrum to its own
   base peak) so observed and library mirrors share the same y scale. */
function normalisePeaks(points) {
  const list = (points || [])
    .map((point) => {
      if (Array.isArray(point)) return { mz: Number(point[0]), intensity: Number(point[1]) }
      return { mz: Number(point.mz), intensity: Number(point.intensity) }
    })
    .filter((point) => Number.isFinite(point.mz) && Number.isFinite(point.intensity) && point.intensity > 0)
  const max = Math.max(1, ...list.map((point) => point.intensity))
  return list
    .map((point) => ({ ...point, rel: (point.intensity / max) * 100 }))
    .sort((a, b) => a.mz - b.mz)
}

const observedPeaks = computed(() => normalisePeaks(observed.value?.peaks || []))
const libraryPeaks = computed(() => normalisePeaks(mirrorLibrary.value))

const mirrorMatch = computed(() => {
  const observedList = observedPeaks.value
  const libraryList = libraryPeaks.value
  const rowsMatch = libraryList.map((lib) => {
    let best = null
    for (const obs of observedList) {
      const ppm = Math.abs(obs.mz - lib.mz) / lib.mz * 1e6
      if (ppm <= MS2_MATCH_PPM && (!best || ppm < best.ppm)) best = { ...obs, ppm }
    }
    return { lib, obs: best, matched: Boolean(best), ppm: best ? best.ppm : null }
  })
  return {
    rows: rowsMatch,
    matched: rowsMatch.filter((row) => row.matched).length,
    total: libraryList.length,
  }
})

const basePeak = computed(() => {
  const list = observedPeaks.value
  if (!list.length) return null
  return list.reduce((best, peak) => (peak.intensity > best.intensity ? peak : best), list[0])
})

const matchPpmValue = computed(() => {
  const m = mirrorMatch.value
  return m.total ? m.matched / m.total : 0
})

/* ------------------------------------------------------------------------- */
/* Selected compound evidence — score ring, evidence rows, accuracy, provenance */
/* ------------------------------------------------------------------------- */
const ringRadius = 30
const ringCircumference = 2 * Math.PI * ringRadius
const scoreValue = computed(() => {
  const value = selectedScore.value
  return value == null ? 0 : Math.min(1, Math.max(0, value))
})
const ringOffset = computed(() => ringCircumference * (1 - scoreValue.value))
const ringStyle = computed(() => ({
  '--ring-circ': `${ringCircumference.toFixed(2)}px`,
  '--ring-offset': `${ringOffset.value.toFixed(2)}px`,
}))

const mirrorEvidence = computed(() => {
  const obs = observed.value
  const m = mirrorMatch.value
  if (!obs || !m.total) return null
  return {
    label: 'Observed MS2 comparison',
    value: `${m.matched} / ${m.total} peaks`,
    detail: `annotation_status ms2_hit at level 2 · observed MS2 scan ${obs.scanIndex} (${obs.role || obs.sample}, RT ${fmtNum(obs.rt, 2)} s, CE ${obs.collisionEnergy}) matches ${m.matched} of ${m.total} library peaks within ±${MS2_MATCH_PPM} ppm. Descriptive only — no cosine was recomputed.`,
    status: 'pass',
  }
})

const evidenceRows = computed(() => {
  // The fixture's own "MS2-level evidence" row is superseded by the live
  // observed-vs-library comparison above, so the two are not shown twice.
  const base = (Array.isArray(selected.value.evidence) ? selected.value.evidence : []).filter(
    (item) => !/ms2[- ]level|observed ms2/i.test(String(item.label || '')),
  )
  const rowsList = []
  if (mirrorEvidence.value) rowsList.push(mirrorEvidence.value)
  rowsList.push(...base)
  if (rowsList.length) return rowsList
  // Fallback if a fixture omitted the evidence list — only real observations.
  return [
    {
      label: 'Library score',
      value: selectedScore.value == null ? '—' : fmtNum(selectedScore.value, 4),
      detail: `${selectedSource.value} legacy library score; no cosine is recomputed from the mirror.`,
      status: 'pass',
    },
    {
      label: 'Carbon consistency',
      value: `${selected.value.modelCarbon ?? selected.value.carbons ?? '—'} = ${selected.value.selectedCarbon ?? '—'}`,
      detail: 'Model carbon count from the 13C envelope and the library annotation carbon count agree.',
      status: 'pass',
    },
  ]
})
const evidencePassCount = computed(() => evidenceRows.value.filter((item) => item.status === 'pass').length)
const evidenceIcon = (status) => EVIDENCE_ICONS[status] || PhInfo

const accuracyCells = computed(() => {
  const s = selected.value
  const cells = []
  if (hasNumber(s.observedMz)) cells.push({ label: 'Observed m/z', value: fmtNum(s.observedMz, 4) })
  if (selectedTheoreticalMz.value != null) cells.push({ label: 'Theoretical m/z', value: fmtNum(selectedTheoreticalMz.value, 4) })
  if (selectedMassError.value != null) cells.push({ label: 'Mass error', value: `${fmtSigned(selectedMassError.value, 2)} ppm` })
  if (hasNumber(s.rt)) cells.push({ label: 'Retention time', value: `${fmtNum(s.rt, 1)} s` })
  if (hasNumber(s.modelCarbon) || hasNumber(s.selectedCarbon)) {
    cells.push({
      label: 'Carbons (model / anno.)',
      value: `${s.modelCarbon ?? s.carbons ?? '—'} / ${s.selectedCarbon ?? '—'}`,
    })
  }
  cells.push({ label: 'Library', value: selectedSource.value })
  if (hasNumber(s.labelP)) cells.push({ label: 'Label probability', value: fmtNum(s.labelP, 3) })
  if (mirrorLibrary.value.length) cells.push({ label: 'Mirror peaks', value: `${mirrorLibrary.value.length} library` })
  if (observed.value) cells.push({ label: 'Observed peaks', value: `${observedPeaks.value.length} MS2` })
  return cells
})

const provenanceRows = computed(() => {
  const s = selected.value
  const list = []
  if (s.libraryId || s.labId) {
    list.push({
      label: 'Library record',
      value: [s.libraryId, s.labId].filter(Boolean).join(' · '),
    })
  }
  if (s.ce) list.push({ label: 'Collision energy', value: String(s.ce) })
  if (s.keggId || s.hmdbId || s.cas) {
    list.push({
      label: 'Cross-reference',
      value: [s.keggId && `KEGG ${s.keggId}`, s.hmdbId && `HMDB ${s.hmdbId}`, s.cas && `CAS ${s.cas}`]
        .filter(Boolean)
        .join(' · '),
    })
  } else {
    list.push({ label: 'Cross-reference', value: 'No KEGG / HMDB / CAS identifier in this legacy record' })
  }
  return list
})

/* ------------------------------------------------------------------------- */
/* MS2 mirror — observed mock MS2 (up) vs 12-peak library mirror (down)       */
/* ------------------------------------------------------------------------- */
function mirrorTooltip(params) {
  const list = Array.isArray(params) ? params : [params]
  const first = list[0]
  let x = Number(first?.axisValue)
  if (!Number.isFinite(x)) x = Number(first?.value?.[0])
  if (!Number.isFinite(x)) return ''

  const obsNear = pickPeak(observedPeaks.value, x)
  const libNear = pickPeak(libraryPeaks.value, x)
  const obsShow = obsNear && obsNear.ppm <= MS2_DISPLAY_PPM ? obsNear : null
  const libShow = libNear && libNear.ppm <= MS2_DISPLAY_PPM ? libNear : null
  if (!obsShow && !libShow) return ''

  const titleMz = obsShow?.mz ?? libShow?.mz ?? x
  const precursorMz = Number(observed.value?.precursorMz)
  const isPrecursor = Number.isFinite(precursorMz) && Math.abs(titleMz - precursorMz) / precursorMz * 1e6 <= 20
  let statusLine = ''
  let statusColor = '#e2e8f0'
  if (obsShow && libShow) {
    const gap = Math.abs(obsShow.mz - libShow.mz) / libShow.mz * 1e6
    if (gap <= MS2_MATCH_PPM) {
      statusLine = `Matched peak · Δ ${fmtNum(gap, 1)} ppm`
      statusColor = '#93c5fd'
    } else {
      statusLine = `Not matched · Δ ${fmtNum(gap, 1)} ppm (rule ±${MS2_MATCH_PPM} ppm)`
      statusColor = '#fbbf24'
    }
  } else if (obsShow) {
    statusLine = `Observed peak · no library peak within ${MS2_MATCH_PPM} ppm`
    statusColor = '#93c5fd'
  } else {
    statusLine = `Library peak · no observed peak within ${MS2_MATCH_PPM} ppm`
    statusColor = '#fbbf24'
  }

  return [
    '<div style="min-width:200px;max-width:300px;white-space:normal">',
    '<div style="display:flex;align-items:baseline;gap:7px;margin-bottom:4px">',
    `<span style="font-weight:700;font-size:12.5px;color:#f8fafc">m/z ${fmtNum(titleMz, 4)}</span>`,
    isPrecursor ? '<span style="font-size:8.5px;letter-spacing:.06em;text-transform:uppercase;color:#fbbf24">precursor</span>' : '',
    '</div>',
    tipRow('Observed MS2', obsShow ? `${fmtNum(obsShow.rel, 1)}%` : '—', '#60a5fa'),
    tipRow('Library mirror', libShow ? `${fmtNum(libShow.rel, 1)}%` : '—', '#fbbf24'),
    obsShow ? tipRow('Observed m/z', fmtNum(obsShow.mz, 4), '#f1f5f9') : '',
    libShow ? tipRow('Library m/z', fmtNum(libShow.mz, 4), '#f1f5f9') : '',
    `<div style="margin-top:5px;padding-top:5px;border-top:1px solid rgba(226, 232, 240, .14);font-size:10px;line-height:1.5;font-weight:600;color:${statusColor}">${statusLine}</div>`,
    libShow && libShow.mz > 460 && Number.isFinite(precursorMz)
      ? '<div style="margin-top:2px;font-size:9.5px;line-height:1.5;color:#60a5fa">Precursor / isotope region — the isolated precursor is absent from the observed MS2 scan.</div>'
      : '',
    '</div>',
  ].join('')
}

const mirrorInsight = computed(() => {
  const m = mirrorMatch.value
  const obs = observed.value
  if (!m.total) return ''
  const parts = []
  parts.push(`${m.matched} of ${m.total} library peaks match within ±${MS2_MATCH_PPM} ppm (${observedPeaks.value.length} observed peaks)`)
  if (basePeak.value) parts.push(`base peak m/z ${fmtNum(basePeak.value.mz, 4)}`)
  if (selectedScore.value != null) parts.push(`legacy library score ${fmtNum(selectedScore.value, 4)} — no cosine recomputed`)
  if (!obs) parts.push('no observed MS2 trace available')
  return `${parts.join(' · ')}.`
})

const mirrorOption = computed(() => {
  const observedList = observedPeaks.value
  const match = mirrorMatch.value
  const precursorMz = Number(observed.value?.precursorMz)
  const tealFill = {
    type: 'linear', x: 0, y: 0, x2: 0, y2: 1,
    colorStops: [{ offset: 0, color: '#3b82f6' }, { offset: 1, color: chartColors.teal }],
  }
  const orangeFill = {
    type: 'linear', x: 0, y: 0, x2: 0, y2: 1,
    colorStops: [{ offset: 0, color: '#fbbf24' }, { offset: 1, color: '#d97706' }],
  }
  const greyFill = {
    type: 'linear', x: 0, y: 0, x2: 0, y2: 1,
    colorStops: [{ offset: 0, color: '#cbd5e1' }, { offset: 1, color: '#cbd5e1' }],
  }

  const observedData = observedList.map((peak) => ({
    value: [peak.mz, Math.min(100, peak.rel)],
    itemStyle: { color: tealFill, borderRadius: [2, 2, 0, 0] },
  }))
  const libraryData = match.rows.map((row) => ({
    value: [row.lib.mz, -Math.min(100, row.lib.rel)],
    itemStyle: {
      color: row.matched ? orangeFill : greyFill,
      borderRadius: [0, 0, 2, 2],
    },
  }))

  return {
    animation: true,
    animationDuration: 900,
    animationEasing: 'cubicOut',
    tooltip: tooltip({
      trigger: 'axis',
      axisPointer: {
        type: 'line',
        lineStyle: { color: 'rgba(37, 99, 235, .5)', width: 1, type: 'dashed' },
      },
      formatter: mirrorTooltip,
    }),
    grid: baseGrid({ left: 34, right: 46, top: 22, bottom: 58 }),
    xAxis: valueAxis({
      min: 50,
      max: 500,
      interval: 50,
      axisLabel: {
        color: chartTheme.muted,
        fontSize: 9.5,
        fontFamily: fontMono,
        margin: 8,
        hideOverlap: true,
        formatter: (value) => fmtNum(value, 0),
      },
      name: 'm/z',
      nameLocation: 'middle',
      nameGap: 32,
      nameTextStyle: { color: chartTheme.muted, fontSize: 9.5, fontFamily: fontSans, fontWeight: 600 },
    }),
    yAxis: valueAxis({
      min: -100,
      max: 100,
      interval: 50,
      axisLabel: { color: chartTheme.muted, fontSize: 9.5, fontFamily: fontMono, margin: 8 },
      name: 'Relative intensity (%)',
      nameLocation: 'middle',
      nameRotate: 90,
      nameGap: 46,
      nameTextStyle: { color: chartTheme.muted, fontSize: 9.5, fontFamily: fontSans, fontWeight: 600 },
    }),
    dataZoom: axisZoom({ x: true, y: true }),
    series: [
      {
        name: 'Observed MS2',
        type: 'bar',
        barWidth: 1.7,
        barMinHeight: 1,
        z: 3,
        data: observedData,
        emphasis: {
          focus: 'series',
          itemStyle: { shadowBlur: 10, shadowColor: hexToRgba(chartColors.teal, 0.4) },
        },
        markLine: {
          silent: true,
          symbol: ['none', 'none'],
          animation: false,
          lineStyle: { color: chartTheme.axis, width: 1, type: 'solid' },
          label: { show: false },
          data: [{ yAxis: 0 }],
        },
        animationDuration: 850,
        animationEasing: 'cubicOut',
      },
      {
        name: `${selectedSource.value} library mirror`,
        type: 'bar',
        barWidth: 2.4,
        barMinHeight: 1,
        z: 2,
        data: libraryData,
        emphasis: {
          focus: 'series',
          itemStyle: { shadowBlur: 10, shadowColor: hexToRgba(chartColors.orange, 0.4) },
        },
        animationDuration: 850,
        animationEasing: 'cubicOut',
      },
    ],
  }
})

/* ------------------------------------------------------------------------- */
/* Accepted-annotation scatter — library score vs mass error                 */
/* ------------------------------------------------------------------------- */
const scatterRows = computed(() =>
  scatter.value.map((point, index) => ({
    ...point,
    _index: index,
    _status: statusLabel(point.status),
    _name: point.name || point.compound || 'Unnamed candidate',
  })),
)

const plotted = computed(() =>
  scatterRows.value.filter((point) => hasNumber(point.score) && hasNumber(point.ppmError)),
)

const scatterCounts = computed(() => {
  const counts = {}
  for (const point of plotted.value) {
    counts[point._status] = (counts[point._status] || 0) + 1
  }
  return counts
})
const plottedStatuses = computed(() => STATUS_ORDER.filter((level) => (scatterCounts.value[level] || 0) > 0))

const selectedPoint = computed(() => {
  const list = plotted.value
  if (!list.length) return null
  const flagged = list.find((point) => point.selected === true)
  if (flagged) return flagged
  const name = selectedName.value.toLowerCase()
  return (
    list.find(
      (point) =>
        point._name.toLowerCase() === name &&
        (point._status === selectedStatus.value ||
          Math.abs(Number(point.score) - (selectedScore.value ?? -1)) < 0.01),
    ) ||
    list.find((point) => point._name.toLowerCase() === name) ||
    null
  )
})

const scatterMedians = computed(() => {
  const list = plotted.value
  const scoreOf = (points) => median(points.map((point) => point.score))
  const ppmOf = (points) => median(points.map((point) => point.ppmError))
  return {
    score: scoreOf(list),
    ppm: ppmOf(list),
    ms2Score: scoreOf(list.filter((point) => ['MS2-level', 'MS2 C-conflict'].includes(point._status))),
    ms1Score: scoreOf(list.filter((point) => point._status === 'MS1-only')),
  }
})

const ms1Correlation = computed(() => {
  const list = plotted.value.filter((point) => point._status === 'MS1-only')
  if (list.length < 3) return null
  const xs = list.map((point) => Number(point.ppmError))
  const ys = list.map((point) => Number(point.score))
  const mx = xs.reduce((a, b) => a + b, 0) / xs.length
  const my = ys.reduce((a, b) => a + b, 0) / ys.length
  let num = 0
  let dx = 0
  let dy = 0
  for (let i = 0; i < xs.length; i += 1) {
    const xd = xs[i] - mx
    const yd = ys[i] - my
    num += xd * yd
    dx += xd * xd
    dy += yd * yd
  }
  return dx && dy ? num / Math.sqrt(dx * dy) : null
})

const ms1CorrelationText = computed(() =>
  ms1Correlation.value == null ? '' : fmtNum(ms1Correlation.value, 2).replace('-', '−'),
)

const scatterInsight = computed(() => {
  const m = scatterMedians.value
  if (m.score == null) return ''
  const tier =
    m.ms2Score != null && m.ms1Score != null
      ? ` MS2-level ${fmtNum(m.ms2Score, 3)} vs MS1-only ${fmtNum(m.ms1Score, 3)}.`
      : ''
  const corr =
    ms1Correlation.value != null
      ? ` MS1-only score tracks mass error (r = ${ms1CorrelationText.value}), not MS2 evidence.`
      : ''
  return `Median score ${fmtNum(m.score, 3)} ·${tier}${corr}`
})

const scatterOption = computed(() => {
  const points = plotted.value
  const focus = selectedPoint.value

  const series = plottedStatuses.value.map((level) => {
    const group = points.filter((point) => point._status === level)
    const ordered = [...group].sort((a, b) => (a === focus ? 1 : 0) - (b === focus ? 1 : 0))
    return {
      name: level,
      type: 'scatter',
      symbol: 'circle',
      symbolSize: 7.6,
      z: level === 'MS2-level' ? 4 : 3,
      itemStyle: {
        color: STATUS_COLORS[level],
        opacity: 0.82,
        borderColor: '#ffffff',
        borderWidth: 0.7,
      },
      emphasis: {
        scale: 1.45,
        itemStyle: {
          opacity: 1,
          borderColor: '#ffffff',
          borderWidth: 1.5,
          shadowBlur: 14,
          shadowColor: hexToRgba(STATUS_COLORS[level], 0.42),
        },
      },
      data: ordered.map((point) => {
        const isFocus = point === focus
        return {
          name: point._name,
          value: [Number(point.ppmError), Number(point.score)],
          status: point._status,
          source: point.source || '',
          selected: isFocus,
          symbolSize: isFocus ? 12.5 : 7.6,
          itemStyle: isFocus
            ? {
                color: STATUS_COLORS[level],
                opacity: 1,
                borderColor: chartColors.orange,
                borderWidth: 2.3,
                shadowBlur: 16,
                shadowColor: hexToRgba(chartColors.orange, 0.55),
              }
            : undefined,
          label: isFocus
            ? {
                show: true,
                position: 'right',
                distance: 8,
                formatter: `${selectedName.value} · selected`,
                color: '#b45309',
                backgroundColor: 'rgba(254, 243, 199, 0.96)',
                borderColor: 'rgba(217, 119, 6, 0.42)',
                borderWidth: 1,
                borderRadius: 20,
                padding: [3, 7],
                fontSize: 9.8,
                fontWeight: 650,
                fontFamily: fontSans,
              }
            : undefined,
        }
      }),
      animationDuration: 900,
      animationEasing: 'cubicOut',
    }
  })

  // Two separate silent helper series: one vertical x-median line, one
  // horizontal y-median line. Putting both entries in one markLine data array
  // makes ECharts pair them into a diagonal line, so they must stay apart.
  const guideLine = {
    silent: true,
    symbol: ['none', 'none'],
    animation: false,
    lineStyle: { color: 'rgba(15, 27, 51, 0.28)', width: 1, type: 'dashed' },
  }
  const guideLabel = {
    color: chartTheme.muted,
    fontSize: 9,
    fontWeight: 600,
    fontFamily: fontSans,
    backgroundColor: 'rgba(255, 255, 255, 0.9)',
    padding: [2, 4],
    borderRadius: 3,
  }
  const guideScaffold = {
    type: 'scatter',
    data: [],
    silent: true,
    z: 1,
    tooltip: { show: false },
    animation: false,
  }
  const xGuideSeries = {
    ...guideScaffold,
    name: 'Median x guide',
    markLine: {
      ...guideLine,
      label: guideLabel,
      data: [
        {
          xAxis: scatterMedians.value.ppm,
          label: { ...guideLabel, formatter: `median ${fmtNum(scatterMedians.value.ppm, 2)} ppm`, position: 'end' },
        },
      ],
    },
  }
  const yGuideSeries = {
    ...guideScaffold,
    name: 'Median y guide',
    markLine: {
      ...guideLine,
      label: guideLabel,
      data: [
        {
          yAxis: scatterMedians.value.score,
          label: {
            ...guideLabel,
            formatter: `median score ${fmtNum(scatterMedians.value.score, 3)}`,
            position: 'insideEndTop',
          },
        },
      ],
    },
  }

  return {
    animation: true,
    animationDuration: 900,
    animationEasing: 'cubicOut',
    tooltip: tooltip({
      trigger: 'item',
      formatter: (params) => {
        const point = params.data || {}
        if (point.name == null) return ''
        const level = point.status || 'MS1-only'
        const levelColor = STATUS_TIP_COLORS[level] || '#60a5fa'
        return [
          '<div style="min-width:210px;max-width:296px;white-space:normal">',
          '<div style="display:flex;align-items:center;flex-wrap:wrap;gap:4px 7px;margin-bottom:2px">',
          `<span style="font-weight:700;font-size:12.5px;color:#f8fafc">${escapeHtml(point.name)}</span>`,
          point.selected
            ? '<span style="font-size:8.5px;font-weight:700;letter-spacing:.06em;text-transform:uppercase;color:#fbbf24;border:1px solid rgba(217, 119, 6, .5);border-radius:99px;padding:1px 6px">selected</span>'
            : '',
          '</div>',
          `<div style="font-size:10px;color:#60a5fa;margin-bottom:4px">${escapeHtml(point.source || 'Legacy library')} · accepted annotation</div>`,
          tipRow('Mass error', `${fmtSigned(point.value[0], 2)} ppm`, '#f1f5f9'),
          tipRow('Legacy library score', fmtNum(point.value[1], 3), '#f1f5f9'),
          `<div style="display:flex;justify-content:space-between;gap:22px;line-height:1.78;font-size:11.5px"><span style="color:#60a5fa">Evidence status</span><span style="font-family:${fontMono};color:${levelColor}">${tipDot(levelColor)}${escapeHtml(level)}</span></div>`,
          '</div>',
        ].join('')
      },
    }),
    grid: baseGrid({ left: 34, right: 44, top: 22, bottom: 60 }),
    xAxis: valueAxis({
      min: 0,
      max: 5.5,
      interval: 1,
      axisLabel: { color: chartTheme.muted, fontSize: 9.5, fontFamily: fontMono, margin: 8 },
      name: 'Mass error (ppm)',
      nameLocation: 'middle',
      nameGap: 30,
      nameTextStyle: { color: chartTheme.muted, fontSize: 9.5, fontFamily: fontSans, fontWeight: 600 },
    }),
    yAxis: valueAxis({
      min: 0.5,
      max: 1,
      interval: 0.1,
      axisLabel: {
        color: chartTheme.muted,
        fontSize: 9.5,
        fontFamily: fontMono,
        margin: 8,
        formatter: (value) => Number(value).toFixed(1),
      },
      name: 'Legacy library score',
      nameLocation: 'middle',
      nameRotate: 90,
      nameGap: 42,
      nameTextStyle: { color: chartTheme.muted, fontSize: 9.5, fontFamily: fontSans, fontWeight: 600 },
    }),
    dataZoom: axisZoom({ x: true, y: true }),
    series: [...series, xGuideSeries, yGuideSeries],
  }
})

/* ------------------------------------------------------------------------- */
/* Library provenance — accepted annotations stacked MS2-level / MS1-only     */
/* ------------------------------------------------------------------------- */
const sourceRows = computed(() =>
  [...sources.value]
    .map((source) => ({
      source: source.source || 'Unknown',
      ms2: Number(source.ms2) || 0,
      ms1Only: Number(source.ms1Only) || 0,
      total: hasNumber(source.total) ? Number(source.total) : (Number(source.ms2) || 0) + (Number(source.ms1Only) || 0),
    }))
    .sort((a, b) => b.total - a.total),
)

const sourceTotals = computed(() =>
  sourceRows.value.reduce(
    (acc, row) => {
      acc.ms2 += row.ms2
      acc.ms1Only += row.ms1Only
      acc.total += row.total
      return acc
    },
    { ms2: 0, ms1Only: 0, total: 0 },
  ),
)

const libraryInsight = computed(() => {
  const list = sourceRows.value
  if (!list.length) return ''
  const largest = [...list].sort((a, b) => b.total - a.total)[0]
  const mostMs2 = [...list].sort((a, b) => b.ms2 - a.ms2)[0]
  if (!largest || !mostMs2) return ''
  return `${largest.source} contributes the most accepted annotations (${fmtInt(largest.total)}); ${mostMs2.source} carries the most MS2-level evidence (${fmtInt(mostMs2.ms2)} of ${fmtInt(sourceTotals.value.ms2)}).`
})

const libraryOption = computed(() => {
  const list = sourceRows.value
  const totals = list.map((row) => row.total)
  const maxTotal = Math.max(...totals, 1)
  const yMax = Math.max(60, Math.ceil((maxTotal * 1.12) / 60) * 60)
  const yInterval = 60

  const series = [
    {
      name: 'MS2-level',
      type: 'bar',
      stack: 'library',
      barWidth: '44%',
      z: 3,
      data: list.map((row) => ({
        value: row.ms2,
        label:
          row.ms2 >= 12
            ? {
                show: true,
                position: 'inside',
                formatter: String(row.ms2),
                color: '#ffffff',
                fontSize: 9.5,
                fontWeight: 700,
                fontFamily: fontMono,
              }
            : undefined,
        itemStyle: { color: STATUS_COLORS['MS2-level'], borderRadius: [0, 0, 0, 0] },
      })),
      emphasis: { focus: 'series' },
      animationDuration: 900,
      animationEasing: 'cubicOut',
    },
    {
      name: 'MS1-only',
      type: 'bar',
      stack: 'library',
      barWidth: '44%',
      z: 2,
      data: list.map((row, index) => ({
        value: row.ms1Only,
        label: {
          show: true,
          position: 'top',
          distance: 6,
          formatter: fmtInt(totals[index]),
          color: chartTheme.ink,
          fontSize: 10,
          fontWeight: 650,
          fontFamily: fontMono,
        },
        itemStyle: { color: STATUS_COLORS['MS1-only'], borderRadius: [5, 5, 0, 0] },
      })),
      emphasis: { focus: 'series' },
      animationDuration: 900,
      animationEasing: 'cubicOut',
    },
  ]

  return {
    animation: true,
    animationDuration: 900,
    animationEasing: 'cubicOut',
    tooltip: tooltip({
      trigger: 'axis',
      axisPointer: {
        type: 'shadow',
        shadowStyle: { color: 'rgba(15, 27, 51, 0.05)' },
      },
      formatter: (params) => {
        const listParams = Array.isArray(params) ? params : [params]
        const index = listParams[0]?.dataIndex
        const row = list[index]
        if (!row) return ''
        const total = row.total || 1
        const share = (value) => `${Math.round((value / total) * 100)}%`
        return [
          '<div style="min-width:200px">',
          `<div style="font-weight:700;font-size:12.5px;color:#f8fafc">${escapeHtml(row.source)}</div>`,
          `<div style="font-size:10px;color:#60a5fa;margin-bottom:4px">${fmtInt(row.total)} accepted annotations · library source</div>`,
          `<div style="display:flex;justify-content:space-between;gap:24px;line-height:1.8;font-size:11.5px"><span style="color:#e2e8f0">${tipDot(STATUS_TIP_COLORS['MS2-level'])}MS2-level</span><span style="font-family:${fontMono};color:#f1f5f9">${fmtInt(row.ms2)} <span style="color:#60a5fa">· ${share(row.ms2)}</span></span></div>`,
          `<div style="display:flex;justify-content:space-between;gap:24px;line-height:1.8;font-size:11.5px"><span style="color:#e2e8f0">${tipDot(STATUS_TIP_COLORS['MS1-only'])}MS1-only</span><span style="font-family:${fontMono};color:#f1f5f9">${fmtInt(row.ms1Only)} <span style="color:#60a5fa">· ${share(row.ms1Only)}</span></span></div>`,
          `<div style="display:flex;justify-content:space-between;gap:24px;margin-top:5px;padding-top:5px;border-top:1px solid rgba(226, 232, 240, .14);line-height:1.7;font-size:11.5px"><span style="color:#e2e8f0">Accepted total</span><span style="font-family:${fontMono};color:#f8fafc;font-weight:600">${fmtInt(row.total)} annotations</span></div>`,
          '</div>',
        ].join('')
      },
    }),
    grid: baseGrid({ left: 34, right: 44, top: 30, bottom: 68 }),
    xAxis: categoryAxis({
      data: list.map((row) => row.source),
      axisLabel: {
        color: chartTheme.inkSoft,
        fontSize: 9.4,
        fontFamily: fontMono,
        fontWeight: 500,
        margin: 10,
        rotate: 22,
        interval: 0,
        hideOverlap: false,
      },
      axisLine: { lineStyle: { color: chartTheme.axis } },
    }),
    yAxis: valueAxis({
      min: 0,
      max: yMax,
      interval: yInterval,
      axisLabel: {
        color: chartTheme.muted,
        fontSize: 9.5,
        fontFamily: fontMono,
        margin: 8,
        formatter: (value) => fmtInt(value),
      },
      name: 'Accepted annotations',
      nameLocation: 'middle',
      nameRotate: 90,
      nameGap: 46,
      nameTextStyle: { color: chartTheme.muted, fontSize: 9.5, fontFamily: fontSans, fontWeight: 600 },
    }),
    dataZoom: axisZoom({ x: true, y: true }),
    series,
  }
})

/* ------------------------------------------------------------------------- */
/* Accepted-annotation table                                                  */
/* ------------------------------------------------------------------------- */
const annotationColumns = [
  { key: 'rank', label: 'Rank', width: 60, align: 'right', sortType: 'number' },
  { key: 'compound', label: 'Compound', width: 220 },
  { key: 'formula', label: 'Formula', width: 110, mono: true, sortable: false },
  { key: 'carbons', label: 'Carbons', width: 76, align: 'right', sortType: 'number' },
  { key: 'library', label: 'Library', width: 112 },
  { key: 'adduct', label: 'Adduct', width: 96, mono: true, sortable: false },
  {
    key: 'mz',
    label: 'Observed m/z',
    width: 116,
    align: 'right',
    mono: true,
    sortType: 'number',
    format: (value) => fmtNum(value, 4),
  },
  {
    key: 'rt',
    label: 'RT (s)',
    width: 72,
    align: 'right',
    mono: true,
    sortType: 'number',
    format: (value) => fmtNum(value, 1),
  },
  {
    key: 'score',
    label: 'Score',
    width: 66,
    align: 'right',
    mono: true,
    sortType: 'number',
    format: (value) => fmtNum(value, 3),
  },
  {
    key: 'mzError',
    label: 'Mass error (ppm)',
    width: 112,
    align: 'right',
    mono: true,
    sortType: 'number',
    format: (value) => (hasNumber(value) ? fmtSigned(value, 2) : '—'),
  },
  {
    key: 'status',
    label: 'Status',
    width: 118,
    badge: true,
    dot: true,
    badgeTone: (value) => statusTone(value),
    format: (value) => statusLabel(value),
  },
]

const highlightRank = computed(() => {
  const match = rows.value.find((row) => row.selected === true)
  return match && hasNumber(match.rank) ? Number(match.rank) : 1
})

const tableSubtitle = computed(() => {
  const ms2InTable = rows.value.filter((row) => statusLabel(row.status) !== 'MS1-only').length
  const ms1InTable = rows.value.filter((row) => statusLabel(row.status) === 'MS1-only').length
  return `Selected ${selectedName.value} + ${Math.max(0, ms2InTable - 1)} further MS2-level and ${ms1InTable} MS1-only candidates · ${fmtInt(acceptedCount.value)} accepted of ${fmtInt(candidateCount.value)} uniform candidates`
})

const tableFootnote = computed(
  () =>
    'Legacy library score and mass error are reported as stored · identities are putative (no standards, FDR or independent validation) · status follows annotation_status.',
)

/* ------------------------------------------------------------------------- */
/* Evidence boundaries                                                        */
/* ------------------------------------------------------------------------- */
const fallbackLimitations = [
  'Library annotations are putative: there are no authentic standards, no FDR and no independent validation in this legacy export.',
  'A high legacy library score is not an MS2 evidence tier — MS2-level hits (64) include one MS2 carbon conflict kept explicit.',
  'ClassyFire and chemical taxonomy were not run in the legacy pipeline; functional groups appear only on the pathway step.',
  'Scope is a 4-run negative-mode subset (BK_05, QC_01, soybean-C12-leaf-1, soybean-C13-leaf-1); ISNEG is not in this export.',
]
const limits = computed(() => (limitations.value.length ? limitations.value : fallbackLimitations))

const compactWidth = ref(
  typeof window !== 'undefined' && typeof window.matchMedia === 'function'
    ? window.matchMedia('(max-width: 640px)').matches
    : false,
)
let compactQuery = null
function handleCompactChange(event) {
  compactWidth.value = Boolean(event?.matches)
}
onMounted(() => {
  if (typeof window === 'undefined' || typeof window.matchMedia !== 'function') return
  compactQuery = window.matchMedia('(max-width: 640px)')
  handleCompactChange(compactQuery)
  if (typeof compactQuery.addEventListener === 'function') compactQuery.addEventListener('change', handleCompactChange)
  else if (typeof compactQuery.addListener === 'function') compactQuery.addListener(handleCompactChange)
})
onBeforeUnmount(() => {
  if (!compactQuery) return
  if (typeof compactQuery.removeEventListener === 'function') compactQuery.removeEventListener('change', handleCompactChange)
  else if (typeof compactQuery.removeListener === 'function') compactQuery.removeListener(handleCompactChange)
  compactQuery = null
})
</script>

<template>
  <div class="stage-stack annotation-view">
    <MetricStrip :items="metricCards" label="Real metabolite annotation summary" />

    <aside class="scope-band" role="note" aria-label="Evidence scope and caveats">
      <span class="scope-icon" aria-hidden="true"><PhInfo :size="16" weight="fill" /></span>
      <div class="scope-copy">
        <p>
          <strong>Putative library annotations.</strong> No authentic standards, false-discovery control or independent
          validation; library scores and mass errors are stored legacy values. A high score is not an MS2 evidence tier.
        </p>
        <p class="scope-meta">{{ scopeLine }}</p>
      </div>
    </aside>

    <!-- Row 1 — observed-vs-library MS2 mirror + selected daidzin evidence --- -->
    <div class="chart-grid">
      <ChartCard
        class="col-span-7"
        :title="`MS2 mirror · ${selectedName}`"
        :subtitle="observed
          ? `Observed MS2 · ${observed.sample} · RT ${fmtNum(observed.rt, 2)} s · scan ${observed.scanIndex} · CE ${observed.collisionEnergy} · precursor ${fmtNum(observed.precursorMz, 4)}`
          : `Library mirror only · no observed MS2 scan available for ${shortNodeId}`"
        :option="mirrorOption"
        height="470px"
        :badge="observed ? `${mirrorMatch.matched} / ${mirrorMatch.total} matched` : 'Library only'"
        :footnote="mirrorInsight"
        :chart-aria-label="`Mirrored MS2 spectrum for daidzin: observed MS2 peaks from the mock run above the baseline in teal and the ${selectedSource} library mirror below in orange, unmatched library peaks in grey; ${mirrorMatch.matched} of ${mirrorMatch.total} library peaks matched within 10 ppm.`"
      >
        <template #legend>
          <div class="ann-legend">
            <span class="ann-legend-item">
              <i class="ann-swatch" style="background: #2563eb" aria-hidden="true"></i>Observed MS2
              <span class="ann-legend-count">{{ observedPeaks.length }}</span>
            </span>
            <span class="ann-legend-item">
              <i class="ann-swatch" style="background: #d97706" aria-hidden="true"></i>Library matched
              <span class="ann-legend-count">{{ mirrorMatch.matched }}</span>
            </span>
            <span class="ann-legend-item">
              <i class="ann-swatch" style="background: #cbd5e1" aria-hidden="true"></i>Library unmatched
              <span class="ann-legend-count">{{ mirrorMatch.total - mirrorMatch.matched }}</span>
            </span>
            <span class="ann-legend-note">±10 ppm descriptive match · no cosine recomputed</span>
          </div>
        </template>
      </ChartCard>

      <article class="compound-card surface-card col-span-5" aria-labelledby="compound-name">
        <header class="compound-head">
          <div class="compound-topline">
            <span class="compound-eyebrow">
              <i class="compound-pip" aria-hidden="true"></i>Selected annotation
            </span>
            <span class="compound-id mono">{{ shortNodeId }} · {{ selected.pairId || '—' }}</span>
          </div>
          <div class="compound-headline">
            <div class="compound-identity">
              <h3 id="compound-name" class="compound-name">{{ selectedName }}</h3>
              <div class="compound-chips">
                <span class="compound-chip mono">{{ selected.formula || '—' }}</span>
                <span class="compound-chip mono">{{ selected.adduct || '—' }}</span>
                <span class="badge" :class="`tone-${statusTone(selectedStatus)}`">
                  <span class="dot" aria-hidden="true"></span>{{ selectedStatus }}
                </span>
              </div>
            </div>
            <div
              class="score-ring"
              role="img"
              :aria-label="`Legacy ${selectedSource} library score ${fmtNum(selectedScore, 3)} out of 1.00 for ${selectedName}`"
            >
              <svg viewBox="0 0 72 72" aria-hidden="true">
                <defs>
                  <linearGradient id="real-compound-score-arc" x1="0" y1="0" x2="1" y2="1">
                    <stop offset="0%" stop-color="#60a5fa" />
                    <stop offset="100%" stop-color="#2563eb" />
                  </linearGradient>
                </defs>
                <circle class="ring-track" cx="36" cy="36" :r="ringRadius" />
                <circle
                  class="ring-value"
                  cx="36"
                  cy="36"
                  :r="ringRadius"
                  transform="rotate(-90 36 36)"
                  :stroke-dasharray="ringCircumference"
                  :stroke-dashoffset="ringOffset"
                  :style="ringStyle"
                />
              </svg>
              <span class="score-copy">
                <strong class="score-number">{{ fmtNum(selectedScore, 3) }}</strong>
                <small class="score-caption">library score</small>
              </span>
            </div>
          </div>
        </header>

        <div class="compound-body">
          <section class="compound-section" aria-label="Evidence trail">
            <div class="compound-section-head">
              <h4 class="compound-section-title">Evidence trail</h4>
              <span class="compound-section-meta">{{ evidencePassCount }} / {{ evidenceRows.length }} observations pass</span>
            </div>
            <ul class="evidence-list">
              <li
                v-for="item in evidenceRows"
                :key="item.label"
                class="evidence-row"
                :class="`is-${item.status || 'info'}`"
              >
                <span class="evidence-icon" aria-hidden="true">
                  <component :is="evidenceIcon(item.status)" :size="15" :weight="item.status === 'pass' ? 'fill' : 'bold'" />
                </span>
                <div class="evidence-copy">
                  <div class="evidence-line">
                    <strong class="evidence-label">{{ item.label }}</strong>
                    <span class="evidence-value mono">{{ item.value }}</span>
                  </div>
                  <p class="evidence-detail">{{ item.detail }}</p>
                </div>
              </li>
            </ul>
          </section>

          <section class="compound-section" aria-label="Mass accuracy and support">
            <div class="compound-section-head">
              <h4 class="compound-section-title">Mass accuracy &amp; support</h4>
              <span class="compound-section-meta">{{ observed ? `MS2 scan ${observed.scanIndex}` : 'MS1 only' }}</span>
            </div>
            <dl class="accuracy-grid">
              <div v-for="cell in accuracyCells" :key="cell.label" class="accuracy-cell">
                <dt>{{ cell.label }}</dt>
                <dd class="mono">{{ cell.value }}</dd>
              </div>
            </dl>
          </section>

          <section class="compound-section" aria-label="Library provenance">
            <div class="compound-section-head">
              <h4 class="compound-section-title">Library provenance</h4>
              <span class="compound-section-meta">{{ selectedSource }}</span>
            </div>
            <dl class="prov-list">
              <div v-for="row in provenanceRows" :key="row.label" class="prov-row">
                <dt>{{ row.label }}</dt>
                <dd class="mono">{{ row.value }}</dd>
              </div>
            </dl>
          </section>
        </div>

        <footer class="compound-foot">
          <div class="compound-tags">
            <span class="compound-tag">
              <PhFlask :size="12" weight="bold" aria-hidden="true" />{{ selected.component || 'Unclustered' }}
            </span>
            <span class="compound-tag">
              <PhShieldCheck :size="12" weight="bold" aria-hidden="true" />{{ selectedSource }}
            </span>
            <span class="compound-tag compound-tag--warn">
              <PhWarningCircle :size="12" weight="bold" aria-hidden="true" />Putative · not confirmed
            </span>
          </div>
          <div class="inchikey-row">
            <span class="inchikey-label">InChIKey</span>
            <code class="inchikey-value mono">{{ selected.inchikey || 'not recorded' }}</code>
          </div>
        </footer>
      </article>
    </div>

    <!-- Row 2 — accepted annotation scatter + library provenance ------------ -->
    <div class="chart-grid">
      <ChartCard
        class="col-span-7"
        title="Library score vs mass error"
        :subtitle="`${fmtInt(plotted.length)} accepted annotations · MS1-only score follows mass error (r = ${ms1CorrelationText}) · dashed = medians`"
        :option="scatterOption"
        height="364px"
        :footnote="scatterInsight"
        chart-aria-label="Scatter plot of 522 accepted real library annotations by mass error in ppm and legacy library score, coloured by annotation status: MS2-level, MS1-only and one MS2 carbon conflict. Daidzin is highlighted in orange and median guides are dashed."
      >
        <template #legend>
          <div class="ann-legend">
            <span v-for="level in plottedStatuses" :key="level" class="ann-legend-item">
              <i class="ann-swatch ann-swatch--dot" :style="{ background: STATUS_COLORS[level] }" aria-hidden="true"></i>
              {{ level }} <span class="ann-legend-count">{{ scatterCounts[level] }}</span>
            </span>
            <span class="ann-legend-item">
              <i class="ann-ring-swatch" aria-hidden="true"></i>Selected · {{ selectedName }}
            </span>
            <span class="ann-legend-note">
              {{ fmtInt(plotted.length) }} plotted · {{ fmtInt(scatter.length - plotted.length) }} rows without a score
            </span>
          </div>
        </template>
      </ChartCard>

      <ChartCard
        class="col-span-5"
        title="Library provenance"
        subtitle="Accepted annotations by source library · MS2-level vs MS1-only"
        :option="libraryOption"
        height="364px"
        :footnote="libraryInsight"
        chart-aria-label="Stacked bar chart of accepted annotations by library source: MassBank, PlantCyc-gma, KEGG-gmx, HMDB and MoNA, split into MS2-level and MS1-only evidence."
      >
        <template #legend>
          <div class="ann-legend">
            <span class="ann-legend-item">
              <i class="ann-swatch ann-swatch--dot" :style="{ background: STATUS_COLORS['MS2-level'] }" aria-hidden="true"></i>
              MS2-level <span class="ann-legend-count">{{ sourceTotals.ms2 }}</span>
            </span>
            <span class="ann-legend-item">
              <i class="ann-swatch ann-swatch--dot" :style="{ background: STATUS_COLORS['MS1-only'] }" aria-hidden="true"></i>
              MS1-only <span class="ann-legend-count">{{ sourceTotals.ms1Only }}</span>
            </span>
            <span class="ann-legend-note">n = {{ fmtInt(sourceTotals.total) }} accepted · {{ libraryCount }} libraries</span>
          </div>
        </template>
      </ChartCard>
    </div>

    <!-- Row 3 — accepted annotations table ------------------------------------ -->
    <DataTable
      title="Accepted library annotations"
      :subtitle="tableSubtitle"
      :columns="annotationColumns"
      :rows="rows"
      row-key="rank"
      :highlight-key="highlightRank"
      :height="400"
      :min-width="1240"
      export-name="isometatlas-real-accepted-annotations"
      :initial-sort="{ key: 'rank', direction: 'asc' }"
      :footnote="tableFootnote"
    />

    <!-- Row 4 — evidence boundaries ------------------------------------------- -->
    <section class="limits-card surface-card" aria-labelledby="ann-limits-title">
      <header class="limits-head">
        <span class="limits-icon" aria-hidden="true"><PhInfo :size="15" weight="bold" /></span>
        <div>
          <h2 id="ann-limits-title">Evidence boundaries</h2>
          <p>What this legacy annotation export does and does not support.</p>
        </div>
      </header>
      <ul class="limits-list">
        <li v-for="(item, index) in limits" :key="index">{{ item }}</li>
      </ul>
    </section>
  </div>
</template>

<style scoped>
.annotation-view {
  min-width: 0;
}

/* Real compound names can be very long; let the Compound column wrap inside
   its configured width instead of forcing the whole table far past minWidth. */
.annotation-view :deep(.data-table tbody td:nth-child(2)) {
  padding-top: 6px;
  padding-bottom: 6px;
  line-height: 1.35;
  white-space: normal;
  overflow-wrap: anywhere;
}

/* --------------------------------------------------------------------------
   Scope + caveat band
-------------------------------------------------------------------------- */
.scope-band {
  display: flex;
  align-items: flex-start;
  gap: 10px;
  padding: 10px 14px 11px;
  border: 1px solid var(--line);
  border-left: 3px solid var(--gold);
  border-radius: 12px;
  background: linear-gradient(180deg, #f8fafc 0%, #f8fafc 100%);
  color: var(--ink-soft);
}

.scope-icon {
  display: inline-flex;
  flex: none;
  margin-top: 1px;
  color: var(--warning);
}

.scope-copy {
  min-width: 0;
}

.scope-copy p {
  margin: 0;
  font-size: 11px;
  line-height: 1.55;
}

.scope-copy strong {
  color: var(--ink);
  font-weight: 720;
}

.scope-meta {
  margin-top: 2px !important;
  color: var(--muted);
  font-size: 10px !important;
}

/* --------------------------------------------------------------------------
   HTML legends (ChartCard legend slot)
-------------------------------------------------------------------------- */
.ann-legend {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 5px 14px;
  width: 100%;
  color: var(--muted);
  font-size: 10px;
  line-height: 1.4;
}

.ann-legend-item {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  white-space: nowrap;
}

.ann-swatch {
  display: inline-block;
  flex: none;
  width: 8px;
  height: 8px;
  border-radius: 2px;
}

.ann-swatch--dot {
  border-radius: 50%;
}

.ann-legend-count {
  color: var(--ink-soft);
  font-family: var(--font-mono);
  font-size: 9.5px;
  font-variant-numeric: tabular-nums;
}

.ann-legend-note {
  margin-left: auto;
  color: var(--faint);
  font-size: 9px;
  letter-spacing: 0.015em;
  white-space: nowrap;
}

.ann-ring-swatch {
  display: inline-block;
  flex: none;
  width: 10px;
  height: 10px;
  border: 2px solid var(--orange);
  border-radius: 50%;
  background: var(--teal);
}

/* --------------------------------------------------------------------------
   Selected compound evidence card
-------------------------------------------------------------------------- */
.compound-card {
  position: relative;
  display: flex;
  flex-direction: column;
  align-self: stretch;
  min-width: 0;
  overflow: hidden;
  border-radius: 12px;
  background: linear-gradient(180deg, #ffffff 0%, var(--surface) 55%, #ffffff 100%);
  isolation: isolate;
}

.compound-card::before {
  content: '';
  position: absolute;
  inset: 0 0 auto 0;
  height: 2px;
  z-index: 2;
  pointer-events: none;
  background: linear-gradient(
    90deg,
    var(--teal-deep) 0%,
    var(--teal) 11%,
    var(--teal-bright) 27%,
    rgba(96, 165, 250, 0.14) 52%,
    rgba(217, 119, 6, 0.32) 100%
  );
}

.compound-head {
  padding: 13px 20px 8px;
}

.compound-topline {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  min-height: 16px;
}

.compound-eyebrow {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  color: var(--teal-deep);
  font-size: 8.8px;
  font-weight: 760;
  letter-spacing: 0.1em;
  line-height: 1.3;
  text-transform: uppercase;
}

.compound-pip {
  width: 5px;
  height: 5px;
  border-radius: 1.5px;
  background: linear-gradient(135deg, var(--teal), var(--orange));
  transform: rotate(45deg);
}

.compound-id {
  color: var(--muted);
  font-size: 9px;
  letter-spacing: 0.04em;
}

.compound-headline {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 10px;
  margin-top: 4px;
}

.compound-identity {
  min-width: 0;
  padding-top: 1px;
}

.compound-name {
  color: var(--ink-strong);
  font-size: 27px;
  font-weight: 720;
  letter-spacing: -0.032em;
  line-height: 1.12;
  overflow-wrap: anywhere;
}

.compound-chips {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 5px;
  margin-top: 8px;
}

.compound-chip {
  display: inline-flex;
  align-items: center;
  min-height: 21px;
  padding: 2px 7px;
  color: var(--ink-soft);
  background: var(--surface-muted);
  border: 1px solid var(--line);
  border-radius: 6px;
  font-size: 9.5px;
  font-weight: 500;
  letter-spacing: -0.01em;
  line-height: 1.3;
  white-space: nowrap;
}

.compound-chips .badge {
  min-height: 21px;
  font-size: 9.5px;
}

.compound-chips .badge .dot {
  width: 5px;
  height: 5px;
}

.score-ring {
  position: relative;
  flex: none;
  width: 64px;
  height: 64px;
  margin: 2px 0 0 4px;
}

.score-ring svg {
  display: block;
  width: 100%;
  height: 100%;
  overflow: visible;
}

.ring-track {
  fill: none;
  stroke: #f1f5f9;
  stroke-width: 5.5;
}

.ring-value {
  fill: none;
  stroke: url(#real-compound-score-arc);
  stroke-width: 5.5;
  stroke-linecap: round;
  animation: compound-ring-draw 1000ms var(--ease-out) both;
}

@keyframes compound-ring-draw {
  from {
    stroke-dashoffset: var(--ring-circ);
  }
  to {
    stroke-dashoffset: var(--ring-offset);
  }
}

.score-copy {
  position: absolute;
  inset: 0;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 0;
  pointer-events: none;
}

.score-number {
  color: var(--ink-strong);
  font-family: var(--font-mono);
  font-size: 14.5px;
  font-weight: 700;
  font-variant-numeric: tabular-nums;
  letter-spacing: -0.04em;
  line-height: 1.1;
}

.score-caption {
  margin-top: 1px;
  color: var(--faint);
  font-size: 6.6px;
  font-weight: 700;
  letter-spacing: 0.08em;
  line-height: 1;
  text-transform: uppercase;
}

/* Card body ----------------------------------------------------------------- */
.compound-body {
  display: flex;
  flex: 1 1 auto;
  flex-direction: column;
  gap: 8px;
  padding: 0 20px 4px;
}

.compound-section-head {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 10px;
  margin-bottom: 3px;
}

.compound-section-title {
  color: var(--ink);
  font-size: 10px;
  font-weight: 760;
  letter-spacing: 0.075em;
  line-height: 1.4;
  text-transform: uppercase;
}

.compound-section-meta {
  color: var(--faint);
  font-size: 9px;
  font-weight: 500;
  line-height: 1.4;
  text-align: right;
}

/* Evidence rows ------------------------------------------------------------- */
.evidence-list {
  display: flex;
  flex-direction: column;
}

.evidence-row {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  padding: 4px 0;
  border-top: 1px dashed var(--line);
}

.evidence-row:first-child {
  border-top: 0;
  padding-top: 1px;
}

.evidence-icon {
  display: inline-flex;
  flex: none;
  margin-top: 2px;
  color: var(--teal);
}

.evidence-row.is-warn .evidence-icon {
  color: var(--gold);
}

.evidence-row.is-fail .evidence-icon {
  color: var(--rose);
}

.evidence-row.is-info .evidence-icon {
  color: var(--sky);
}

.evidence-copy {
  min-width: 0;
  flex: 1 1 auto;
}

.evidence-line {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 8px;
}

.evidence-label {
  color: var(--ink);
  font-size: 11.2px;
  font-weight: 660;
  letter-spacing: -0.005em;
  line-height: 1.35;
}

.evidence-value {
  flex: none;
  color: var(--ink-soft);
  font-size: 9.8px;
  font-weight: 500;
  line-height: 1.4;
  white-space: nowrap;
}

.evidence-detail {
  margin-top: 1px;
  color: var(--muted);
  font-size: 9.6px;
  line-height: 1.42;
  letter-spacing: 0.002em;
}

/* Accuracy grid ------------------------------------------------------------- */
.accuracy-grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 1px;
  overflow: hidden;
  border: 1px solid var(--line);
  border-radius: 11px;
  background: var(--line);
}

.accuracy-cell {
  min-width: 0;
  padding: 5px 9px 6px;
  background: #f8fafc;
}

.accuracy-cell dt {
  color: var(--faint);
  font-size: 7.8px;
  font-weight: 720;
  letter-spacing: 0.07em;
  line-height: 1.4;
  text-transform: uppercase;
  white-space: nowrap;
}

.accuracy-cell dd {
  margin-top: 1px;
  overflow: hidden;
  color: var(--ink);
  font-size: 10.4px;
  font-weight: 550;
  line-height: 1.4;
  letter-spacing: -0.02em;
  text-overflow: ellipsis;
  white-space: nowrap;
}

/* Provenance rows ----------------------------------------------------------- */
.prov-list {
  display: flex;
  flex-direction: column;
  gap: 3px;
}

.prov-row {
  display: flex;
  align-items: baseline;
  gap: 9px;
  min-width: 0;
  line-height: 1.45;
}

.prov-row dt {
  flex: none;
  width: 92px;
  color: var(--faint);
  font-size: 8.2px;
  font-weight: 720;
  letter-spacing: 0.06em;
  text-transform: uppercase;
}

.prov-row dd {
  min-width: 0;
  flex: 1 1 auto;
  color: var(--ink-soft);
  font-size: 8.8px;
  letter-spacing: -0.015em;
  overflow-wrap: anywhere;
  word-break: break-word;
}

/* Card footer --------------------------------------------------------------- */
.compound-foot {
  margin-top: auto;
  padding: 7px 20px 8px;
  border-top: 1px solid var(--line);
  background: linear-gradient(180deg, rgba(241, 245, 249, 0.25), rgba(241, 245, 249, 0.68));
}

.compound-tags {
  display: flex;
  flex-wrap: wrap;
  gap: 5px;
}

.compound-tag {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  min-height: 21px;
  padding: 2px 7px;
  border: 1px solid var(--line);
  border-radius: 6px;
  background: var(--surface);
  color: var(--ink-soft);
  font-size: 9.2px;
  font-weight: 560;
  line-height: 1.3;
}

.compound-tag svg {
  flex: none;
  color: var(--teal-deep);
}

.compound-tag--warn {
  border-color: rgba(217, 119, 6, 0.28);
  background: var(--gold-soft);
  color: #b45309;
}

.compound-tag--warn svg {
  color: #b45309;
}

.inchikey-row {
  display: flex;
  align-items: baseline;
  gap: 7px;
  margin-top: 5px;
  line-height: 1.4;
}

.inchikey-label {
  flex: none;
  color: var(--faint);
  font-size: 8.2px;
  font-weight: 720;
  letter-spacing: 0.065em;
  text-transform: uppercase;
}

.inchikey-value {
  min-width: 0;
  color: var(--ink-soft);
  font-size: 8.9px;
  letter-spacing: -0.01em;
  overflow-wrap: anywhere;
  word-break: break-all;
}

/* --------------------------------------------------------------------------
   Evidence boundaries card
-------------------------------------------------------------------------- */
.limits-card {
  padding: 13px 18px 14px;
}

.limits-head {
  display: flex;
  align-items: flex-start;
  gap: 9px;
  margin-bottom: 8px;
}

.limits-icon {
  display: inline-flex;
  flex: none;
  align-items: center;
  justify-content: center;
  width: 28px;
  height: 28px;
  border: 1px solid var(--line);
  border-radius: 9px;
  background: var(--surface-muted);
  color: var(--teal-deep);
}

.limits-head h2 {
  color: var(--ink-strong);
  font-size: 13px;
  font-weight: 720;
  letter-spacing: -0.015em;
  line-height: 1.3;
}

.limits-head p {
  margin-top: 2px;
  color: var(--muted);
  font-size: 10.5px;
  line-height: 1.45;
}

.limits-list {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 5px 22px;
}

.limits-list li {
  position: relative;
  padding-left: 12px;
  color: var(--ink-soft);
  font-size: 10.5px;
  line-height: 1.55;
}

.limits-list li::before {
  content: '';
  position: absolute;
  top: 6px;
  left: 0;
  width: 5px;
  height: 5px;
  border-radius: 1.5px;
  background: var(--gold);
  transform: rotate(45deg);
}

/* --------------------------------------------------------------------------
   Responsive — 7/5 pairs stack below the wide desktop column
-------------------------------------------------------------------------- */
@media (max-width: 1420px) {
  .chart-grid > .col-span-7,
  .chart-grid > .col-span-5 {
    grid-column: 1 / -1;
  }
}

@media (max-width: 700px) {
  .limits-list {
    grid-template-columns: 1fr;
  }
}

@media (max-width: 560px) {
  .compound-head {
    padding: 13px 15px 8px;
  }

  .compound-body {
    padding: 0 15px 4px;
  }

  .compound-foot {
    padding: 7px 15px 8px;
  }

  .compound-name {
    font-size: 24px;
  }
}

@media (prefers-reduced-motion: reduce) {
  .ring-value {
    animation: none;
  }
}
</style>
