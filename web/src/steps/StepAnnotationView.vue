<script setup>
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import {
  PhCheckCircle,
  PhFlask,
  PhInfo,
  PhPath,
  PhWarningCircle,
  PhXCircle,
} from '@phosphor-icons/vue'
import ChartCard from '../components/charts/ChartCard.vue'
import MetricStrip from '../components/MetricStrip.vue'
import DataTable from '../components/DataTable.vue'
import { workspace } from '../store/workspace'
import { axisZoom } from '../charts/zoom'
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
} from '../charts/theme'
import { confidenceTone, fmtInt, fmtNum, fmtSigned } from '../utils/format'

/* ------------------------------------------------------------------------- */
/* Data — every value is read from the workspace result, never mutated.      */
/* ------------------------------------------------------------------------- */
const data = computed(() => workspace.results.annotation || {})
const metrics = computed(() => data.value.metrics || {})
const selected = computed(() => data.value.selected || {})
const mirror = computed(() => selected.value.mirror || [])
const scatter = computed(() => data.value.scatter || [])
const sources = computed(() => data.value.sources || [])
const rows = computed(() => data.value.table || [])
const networkMetrics = computed(() => workspace.results.network?.metrics || {})

const selectedName = computed(() => selected.value.metabolite || 'Selected candidate')
const selectedSource = computed(() => selected.value.source || 'Reference')
const annotatedCount = computed(() => Number(metrics.value.annotatedComponents ?? 324))
const highCount = computed(() => Number(metrics.value.highConfidence ?? 118))

const CONFIDENCE_ORDER = ['High', 'Medium', 'Low']
const CONFIDENCE_COLORS = {
  High: chartColors.teal,
  Medium: chartColors.golden,
  Low: chartColors.rose,
}
const CONFIDENCE_TOOLTIP_COLORS = {
  High: '#60a5fa',
  Medium: '#fbbf24',
  Low: '#fee2e2',
}
const EVIDENCE_ICONS = {
  pass: PhCheckCircle,
  warn: PhWarningCircle,
  fail: PhXCircle,
  info: PhInfo,
}

const HIGH_TOLERANCE_PPM = 5
const COSINE_GATE = 0.7

// Narrow viewports get adaptive label density so 11 peak labels never collide
// on a phone-sized chart. Everything stays ECharts-option driven.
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

/* ------------------------------------------------------------------------- */
/* Small formatting helpers (also used inside ECharts tooltip HTML)           */
/* ------------------------------------------------------------------------- */
function escapeHtml(value) {
  return String(value ?? '').replace(/[&<>"']/g, (char) => {
    return { '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[char]
  })
}

// Signed fixed-point number with an ASCII minus so numeric table sorting works.
function signedFixed(value, digits = 1) {
  return fmtSigned(value, digits).replace('\u2212', '-')
}

function tipRow(label, value, valueColor = '#f1f5f9') {
  return `<div style="display:flex;justify-content:space-between;gap:22px;line-height:1.78;font-size:11.5px"><span style="color:#60a5fa">${escapeHtml(label)}</span><span style="font-family:${fontMono};color:${valueColor};white-space:nowrap">${value}</span></div>`
}

function tipDot(color) {
  return `<span style="display:inline-block;width:6px;height:6px;border-radius:50%;background:${color};margin-right:6px"></span>`
}

/* ------------------------------------------------------------------------- */
/* KPI strip                                                                  */
/* ------------------------------------------------------------------------- */
const metricCards = computed(() => {
  const m = metrics.value
  const annotated = annotatedCount.value
  const high = highCount.value
  const coverage = Number(m.featureCoveragePct ?? 0)
  const features = Number(networkMetrics.value.features ?? 2096)
  const components = Number(networkMetrics.value.components ?? 917)
  const covered = Math.round((coverage / 100) * features)
  const networkShare = components ? (annotated / components) * 100 : 0
  const highShare = annotated ? (high / annotated) * 100 : 0

  return [
    {
      label: 'Annotated components',
      value: fmtInt(annotated),
      unit: 'components',
      icon: 'flask',
      tone: 'teal',
      trend: `${fmtNum(networkShare, 1)}%`,
      trendTone: 'teal',
      caption: `of ${fmtInt(components)} network components`,
    },
    {
      label: 'High-confidence',
      value: fmtInt(high),
      unit: 'components',
      icon: 'shield',
      tone: 'orange',
      trend: `${fmtNum(highShare, 1)}%`,
      trendTone: 'neutral',
      caption: 'of annotated components · High confidence tier',
    },
    {
      label: 'Feature coverage',
      value: fmtNum(coverage, 1),
      unit: '%',
      icon: 'target',
      tone: 'gold',
      caption: `${fmtInt(covered)} of ${fmtInt(features)} network features covered`,
    },
    {
      label: 'Median match score',
      value: fmtNum(m.medianScore ?? 0.84, 2),
      icon: 'sparkle',
      tone: 'violet',
      caption: 'composite library score · 0–1 scale',
    },
  ]
})

/* ------------------------------------------------------------------------- */
/* Selected compound evidence — score ring + evidence rows                    */
/* ------------------------------------------------------------------------- */
const ringRadius = 30
const ringCircumference = 2 * Math.PI * ringRadius
const scoreValue = computed(() => {
  const value = Number(selected.value.score)
  return Number.isFinite(value) ? Math.min(1, Math.max(0, value)) : 0
})
const ringOffset = computed(() => ringCircumference * (1 - scoreValue.value))
const ringStyle = computed(() => ({
  '--ring-circ': `${ringCircumference.toFixed(2)}px`,
  '--ring-offset': `${ringOffset.value.toFixed(2)}px`,
}))

const evidence = computed(() => selected.value.evidence || [])
const evidencePassCount = computed(() => evidence.value.filter((item) => item.status === 'pass').length)
const evidenceIcon = (status) => EVIDENCE_ICONS[status] || PhInfo

const accuracyCells = computed(() => {
  const s = selected.value
  return [
    { label: 'Observed m/z', value: fmtNum(s.observedMz, 4) },
    { label: 'Theoretical m/z', value: fmtNum(s.theoreticalMz, 4) },
    { label: 'Mass error', value: `${fmtSigned(s.ppm, 1)} ppm` },
    { label: 'Retention time', value: `${fmtNum(s.rt, 1)} s` },
    { label: 'Matched ions', value: `${fmtInt(s.matchedFragments)} / ${fmtInt(s.totalFragments)}` },
    { label: 'Library', value: s.source || '—' },
  ]
})

const alternatives = computed(() => selected.value.alternatives || [])

/* ------------------------------------------------------------------------- */
/* MS2 mirror — observed (up) vs reference (mirrored down)                    */
/* ------------------------------------------------------------------------- */
const mirrorInsight = computed(() => {
  const s = selected.value
  const matched = s.matchedFragments
  const total = s.totalFragments
  if (matched == null || total == null) return ''
  return `${matched} / ${total} curated fragments matched · mirror cosine ${fmtNum(s.score, 2)} · precursor Δ ${fmtSigned(s.ppm, 1)} ppm.`
})

const mirrorLegendNote = computed(() => `${mirror.value.length} peaks plotted`)

const mirrorOption = computed(() => {
  const peaks = mirror.value
  const categories = peaks.map((peak) => String(peak.mz))
  const precursorMz = Number(selected.value.theoreticalMz)
  let precursorKey = null
  if (Number.isFinite(precursorMz)) {
    const hit = peaks.find((peak) => Math.abs(Number(peak.mz) - precursorMz) <= 0.01)
    if (hit) precursorKey = String(hit.mz)
  }

  const tealFill = {
    type: 'linear',
    x: 0,
    y: 0,
    x2: 0,
    y2: 1,
    colorStops: [
      { offset: 0, color: '#3b82f6' },
      { offset: 1, color: chartColors.teal },
    ],
  }
  const orangeFill = {
    type: 'linear',
    x: 0,
    y: 0,
    x2: 0,
    y2: 1,
    colorStops: [
      { offset: 0, color: '#fbbf24' },
      { offset: 1, color: '#d97706' },
    ],
  }
  const greyFill = {
    type: 'linear',
    x: 0,
    y: 0,
    x2: 0,
    y2: 1,
    colorStops: [
      { offset: 0, color: '#cbd5e1' },
      { offset: 1, color: '#cbd5e1' },
    ],
  }

  const observedData = peaks.map((peak) => {
    const isPrecursor = precursorKey !== null && String(peak.mz) === precursorKey
    return {
      value: Math.max(0, Number(peak.observed) || 0),
      itemStyle: {
        color: peak.matched ? tealFill : greyFill,
        borderRadius: [3, 3, 0, 0],
      },
      ...(isPrecursor
        ? {
            label: {
              show: true,
              position: 'top',
              distance: 4,
              formatter: 'precursor',
              color: '#b45309',
              fontSize: 8.5,
              fontWeight: 600,
              fontFamily: fontSans,
            },
          }
        : {}),
    }
  })

  const referenceData = peaks.map((peak) => ({
    value: -Math.max(0, Number(peak.reference) || 0),
    itemStyle: {
      color: peak.matched ? orangeFill : greyFill,
      borderRadius: [0, 0, 3, 3],
    },
  }))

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
        const list = Array.isArray(params) ? params : [params]
        const index = list[0]?.dataIndex
        const peak = peaks[index]
        if (!peak) return ''
        const isPrecursor = precursorKey !== null && String(peak.mz) === precursorKey
        let matchNote = 'Matched in both spectra'
        if (!peak.matched) {
          if (peak.observed > 0 && peak.reference > 0) matchNote = 'Unmatched peak pair'
          else if (peak.observed > 0) matchNote = 'Observed only · not in reference'
          else matchNote = 'Reference only · not observed'
        }
        return [
          '<div style="min-width:178px">',
          '<div style="display:flex;align-items:baseline;gap:7px;margin-bottom:4px">',
          `<span style="font-weight:700;font-size:12.5px;color:#f8fafc">m/z ${fmtNum(peak.mz, 4)}</span>`,
          isPrecursor
            ? '<span style="font-size:8.5px;letter-spacing:.06em;text-transform:uppercase;color:#fbbf24">precursor</span>'
            : '',
          '</div>',
          tipRow('Observed intensity', `${fmtNum(peak.observed, 0)}%`, '#60a5fa'),
          tipRow('Reference intensity', `${fmtNum(peak.reference, 0)}%`, '#fbbf24'),
          `<div style="margin-top:5px;padding-top:5px;border-top:1px solid rgba(226, 232, 240, .14);font-size:10px;line-height:1.5;font-weight:600;color:${peak.matched ? '#93c5fd' : '#fbbf24'}">${matchNote}</div>`,
          '</div>',
        ].join('')
      },
    }),
    grid: baseGrid({ left: 34, right: 46, top: 24, bottom: 58 }),
    xAxis: categoryAxis({
      data: categories,
      axisLabel: {
        color: chartTheme.muted,
        fontSize: 9.5,
        fontFamily: fontMono,
        margin: 10,
        interval: compactWidth.value ? 'auto' : 0,
        hideOverlap: compactWidth.value,
        formatter: (value) => fmtNum(Number(value), 2),
      },
      axisLine: { lineStyle: { color: chartTheme.axis } },
      name: 'm/z',
      nameLocation: 'middle',
      nameGap: 34,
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
        name: 'Observed',
        type: 'bar',
        stack: 'mirror',
        barWidth: '54%',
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
      },
      {
        name: `${selectedSource.value} reference`,
        type: 'bar',
        stack: 'mirror',
        barWidth: '54%',
        z: 2,
        data: referenceData,
        emphasis: {
          focus: 'series',
          itemStyle: { shadowBlur: 10, shadowColor: hexToRgba(chartColors.orange, 0.4) },
        },
      },
    ],
  }
})

/* ------------------------------------------------------------------------- */
/* Mass accuracy vs library score scatter                                     */
/* ------------------------------------------------------------------------- */
const selectedPoint = computed(() => {
  const name = selected.value.metabolite
  const confidence = selected.value.confidence
  const list = scatter.value
  if (!name) return null
  return (
    list.find((point) => point.name === name && point.confidence === confidence) ||
    list.find((point) => point.name === name) ||
    null
  )
})

const scatterCounts = computed(() => {
  const counts = { High: 0, Medium: 0, Low: 0 }
  for (const point of scatter.value) {
    if (counts[point.confidence] != null) counts[point.confidence] += 1
  }
  return counts
})

const gateStats = computed(() => {
  const list = scatter.value
  const inGate = (point) =>
    Math.abs(Number(point.ppm) || 0) <= HIGH_TOLERANCE_PPM && (Number(point.score) || 0) >= COSINE_GATE
  const inside = list.filter(inGate)
  const high = list.filter((point) => point.confidence === 'High')
  return {
    total: list.length,
    inside: inside.length,
    high: high.length,
    highInside: high.filter(inGate).length,
  }
})

const scatterInsight = computed(() => {
  const stats = gateStats.value
  if (!stats.total) return ''
  const highClause =
    stats.high > 0 && stats.highInside === stats.high
      ? ` All ${stats.high} High-confidence candidates do.`
      : ''
  return `${stats.inside} of ${stats.total} shown candidates clear both gates (|Δppm| ≤ 5, cosine ≥ 0.70).${highClause}`
})

const scatterOption = computed(() => {
  const points = scatter.value
  const focus = selectedPoint.value
  const sel = selected.value
  const selName = sel.metabolite || 'Selected'
  const selConfidence = sel.confidence || 'High'

  const series = CONFIDENCE_ORDER.map((level) => {
    const levelPoints = points.filter((point) => point.confidence === level)
    // Paint the selected candidate last so its ring and label sit above peers.
    const ordered = [...levelPoints].sort((a, b) => (a === focus ? 1 : 0) - (b === focus ? 1 : 0))
    return {
      name: level,
      type: 'scatter',
      symbol: 'circle',
      symbolSize: 8.6,
      z: level === 'High' ? 4 : 3,
      itemStyle: {
        color: CONFIDENCE_COLORS[level],
        opacity: 0.88,
        borderColor: '#ffffff',
        borderWidth: 0.9,
      },
      emphasis: {
        scale: 1.45,
        itemStyle: {
          opacity: 1,
          borderColor: '#ffffff',
          borderWidth: 1.5,
          shadowBlur: 14,
          shadowColor: hexToRgba(CONFIDENCE_COLORS[level], 0.42),
        },
      },
      data: ordered.map((point) => {
        const isFocus = point === focus
        return {
          name: point.name,
          value: [Math.abs(Number(point.ppm) || 0), Number(point.score) || 0],
          ppm: point.ppm,
          score: point.score,
          confidence: point.confidence,
          source: point.source,
          selected: isFocus,
          symbolSize: isFocus ? 13 : 8.6,
          itemStyle: isFocus
            ? {
                color: CONFIDENCE_COLORS[level],
                opacity: 1,
                borderColor: chartColors.orange,
                borderWidth: 2.4,
                shadowBlur: 16,
                shadowColor: hexToRgba(chartColors.orange, 0.55),
              }
            : undefined,
          label: isFocus
            ? {
                show: true,
                position: 'right',
                distance: 8,
                formatter: `${selName} · selected`,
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

  // A silent, data-less helper series owns the quality-gate guide lines so the
  // gates survive both-axis zooming and never intercept a point's tooltip.
  const gateSeries = {
    name: 'Quality gates',
    type: 'scatter',
    data: [],
    silent: true,
    z: 1,
    tooltip: { show: false },
    animation: false,
    markArea: {
      silent: true,
      label: { show: false },
      itemStyle: { color: 'rgba(37, 99, 235, 0.05)' },
      data: [
        [
          { xAxis: 0, yAxis: COSINE_GATE },
          { xAxis: HIGH_TOLERANCE_PPM, yAxis: 1 },
        ],
      ],
    },
    markLine: {
      silent: true,
      symbol: ['none', 'none'],
      animation: false,
      lineStyle: { color: 'rgba(15, 27, 51, 0.32)', width: 1, type: 'dashed' },
      label: {
        color: chartTheme.muted,
        fontSize: 9,
        fontWeight: 600,
        fontFamily: fontSans,
        backgroundColor: 'rgba(255, 255, 255, 0.9)',
        padding: [2, 4],
        borderRadius: 3,
      },
      data: [
        { xAxis: HIGH_TOLERANCE_PPM, label: { formatter: '5 ppm gate', position: 'end' } },
        { yAxis: COSINE_GATE, label: { formatter: 'cosine 0.70', position: 'insideEndTop' } },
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
        const level = point.confidence || 'High'
        const levelColor = CONFIDENCE_TOOLTIP_COLORS[level] || '#60a5fa'
        return [
          '<div style="min-width:206px;max-width:286px;white-space:normal">',
          '<div style="display:flex;align-items:center;flex-wrap:wrap;gap:4px 7px;margin-bottom:2px">',
          `<span style="font-weight:700;font-size:12.5px;color:#f8fafc">${escapeHtml(point.name)}</span>`,
          point.selected
            ? '<span style="font-size:8.5px;font-weight:700;letter-spacing:.06em;text-transform:uppercase;color:#fbbf24;border:1px solid rgba(217, 119, 6, .5);border-radius:99px;padding:1px 6px">selected</span>'
            : '',
          '</div>',
          `<div style="font-size:10px;color:#60a5fa;margin-bottom:4px">${escapeHtml(point.source || '')} library candidate</div>`,
          tipRow('Mass error', `${fmtSigned(point.ppm, 1)} ppm`, '#f1f5f9'),
          tipRow('Library score', fmtNum(point.score, 2), '#f1f5f9'),
          `<div style="display:flex;justify-content:space-between;gap:22px;line-height:1.78;font-size:11.5px"><span style="color:#60a5fa">Confidence</span><span style="font-family:${fontMono};color:${levelColor}">${tipDot(levelColor)}${escapeHtml(level)}</span></div>`,
          '</div>',
        ].join('')
      },
    }),
    grid: baseGrid({ left: 34, right: 44, top: 22, bottom: 60 }),
    xAxis: valueAxis({
      min: 0,
      max: 7,
      interval: 1,
      axisLabel: { color: chartTheme.muted, fontSize: 9.5, fontFamily: fontMono, margin: 8 },
      name: '|Mass error| (ppm)',
      nameLocation: 'middle',
      nameGap: 30,
      nameTextStyle: { color: chartTheme.muted, fontSize: 9.5, fontFamily: fontSans, fontWeight: 600 },
    }),
    yAxis: valueAxis({
      min: 0.3,
      max: 1,
      interval: 0.1,
      axisLabel: {
        color: chartTheme.muted,
        fontSize: 9.5,
        fontFamily: fontMono,
        margin: 8,
        formatter: (value) => Number(value).toFixed(1),
      },
      name: 'Library score',
      nameLocation: 'middle',
      nameRotate: 90,
      nameGap: 42,
      nameTextStyle: { color: chartTheme.muted, fontSize: 9.5, fontFamily: fontSans, fontWeight: 600 },
    }),
    dataZoom: axisZoom({ x: true, y: true }),
    series: [...series, gateSeries],
  }
})

/* ------------------------------------------------------------------------- */
/* Library contribution — stacked bars over the full 324-component set        */
/* ------------------------------------------------------------------------- */
const libraryTotals = computed(() => {
  const totals = { High: 0, Medium: 0, Low: 0 }
  for (const source of sources.value) {
    totals.High += Number(source.high) || 0
    totals.Medium += Number(source.medium) || 0
    totals.Low += Number(source.low) || 0
  }
  return totals
})

const largestSource = computed(() => {
  const list = sources.value
  if (!list.length) return null
  const totalOf = (item) => Number(item.high || 0) + Number(item.medium || 0) + Number(item.low || 0)
  return [...list].sort((a, b) => totalOf(b) - totalOf(a))[0]
})

const libraryInsight = computed(() => {
  const list = sources.value
  if (!list.length) return ''
  const byName = (name) => list.find((item) => item.source === name)
  const totalOf = (item) => Number(item.high || 0) + Number(item.medium || 0) + Number(item.low || 0)
  const highTotal = list.reduce((sum, item) => sum + (Number(item.high) || 0), 0)
  const largest = [...list].sort((a, b) => totalOf(b) - totalOf(a))[0]
  const hmdb = byName('HMDB')
  const massBank = byName('MassBank')
  if (hmdb && massBank) {
    return `HMDB + MassBank hold ${fmtInt((Number(hmdb.high) || 0) + (Number(massBank.high) || 0))} of ${fmtInt(highTotal)} high-confidence calls.`
  }
  return `${largest.source} is the largest source at ${fmtInt(totalOf(largest))} components; ${fmtInt(highTotal)} High-confidence calls in total.`
})

const libraryOption = computed(() => {
  const list = sources.value
  const totals = list.map(
    (source) => (Number(source.high) || 0) + (Number(source.medium) || 0) + (Number(source.low) || 0),
  )
  const maxTotal = Math.max(...totals, 1)
  const yMax = Math.max(50, Math.ceil(maxTotal / 50) * 50)
  const yInterval = yMax <= 150 ? 50 : Math.ceil(yMax / 4 / 25) * 25

  const series = CONFIDENCE_ORDER.map((level) => {
    const key = level.toLowerCase()
    return {
      name: level,
      type: 'bar',
      stack: 'library',
      barWidth: '46%',
      z: 2,
      data: list.map((source, index) => {
        const value = Number(source[key]) || 0
        let label
        if (level === 'High' && value > 0) {
          label = {
            show: true,
            position: 'inside',
            formatter: String(value),
            color: '#ffffff',
            fontSize: 9.5,
            fontWeight: 700,
            fontFamily: fontMono,
          }
        } else if (level === 'Low') {
          label = {
            show: true,
            position: 'top',
            distance: 6,
            formatter: fmtInt(totals[index]),
            color: chartTheme.ink,
            fontSize: 10,
            fontWeight: 650,
            fontFamily: fontMono,
          }
        }
        return {
          value,
          label,
          itemStyle: {
            color: CONFIDENCE_COLORS[level],
            borderRadius: level === 'Low' ? [5, 5, 0, 0] : [0, 0, 0, 0],
          },
        }
      }),
      emphasis: { focus: 'series' },
      animationDuration: 900,
      animationEasing: 'cubicOut',
    }
  })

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
        const source = list[index]
        if (!source) return ''
        const total = totals[index] || 0
        const row = (label, value, color) => {
          const pct = total ? Math.round((value / total) * 100) : 0
          return `<div style="display:flex;justify-content:space-between;gap:24px;line-height:1.8;font-size:11.5px"><span style="color:#e2e8f0">${tipDot(color)}${label}</span><span style="font-family:${fontMono};color:#f1f5f9">${fmtInt(value)} <span style="color:#60a5fa">· ${pct}%</span></span></div>`
        }
        return [
          '<div style="min-width:196px">',
          `<div style="font-weight:700;font-size:12.5px;color:#f8fafc">${escapeHtml(source.source)}</div>`,
          `<div style="font-size:10px;color:#60a5fa;margin-bottom:4px">${fmtInt(total)} annotated components · library source</div>`,
          row('High confidence', Number(source.high) || 0, '#60a5fa'),
          row('Medium confidence', Number(source.medium) || 0, '#fbbf24'),
          row('Low confidence', Number(source.low) || 0, '#fee2e2'),
          `<div style="display:flex;justify-content:space-between;gap:24px;margin-top:5px;padding-top:5px;border-top:1px solid rgba(226, 232, 240, .14);line-height:1.7;font-size:11.5px"><span style="color:#e2e8f0">Total</span><span style="font-family:${fontMono};color:#f8fafc;font-weight:600">${fmtInt(total)} components</span></div>`,
          '</div>',
        ].join('')
      },
    }),
    grid: baseGrid({ left: 34, right: 44, top: 30, bottom: 50 }),
    xAxis: categoryAxis({
      data: list.map((source) => source.source),
      axisLabel: {
        color: chartTheme.inkSoft,
        fontSize: 10.5,
        fontFamily: fontMono,
        fontWeight: 500,
        margin: 10,
        interval: 0,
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
      name: 'Annotated components',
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
/* Evidence table                                                             */
/* ------------------------------------------------------------------------- */
const selectedRowKey = computed(() => selected.value.metabolite || null)

const annotationColumns = [
  { key: 'rank', label: 'Rank', width: 60, align: 'right', sortType: 'number' },
  { key: 'metabolite', label: 'Metabolite', width: 176 },
  { key: 'formula', label: 'Formula', width: 118, mono: true, sortable: false },
  { key: 'adduct', label: 'Adduct', width: 80, mono: true, sortable: false },
  {
    key: 'theoreticalMz',
    label: 'Theoretical m/z',
    width: 128,
    align: 'right',
    mono: true,
    sortType: 'number',
    format: (value) => fmtNum(value, 4),
  },
  {
    key: 'ppm',
    label: 'Δ ppm',
    width: 68,
    align: 'right',
    mono: true,
    sortType: 'number',
    format: (value) => signedFixed(value, 1),
  },
  {
    key: 'rt',
    label: 'RT (s)',
    width: 70,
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
    format: (value) => fmtNum(value, 2),
  },
  { key: 'matched', label: 'Matched', width: 78, align: 'center', mono: true, sortable: false },
  { key: 'source', label: 'Source', width: 96 },
  {
    key: 'confidence',
    label: 'Confidence',
    width: 104,
    badge: true,
    dot: true,
    badgeTone: (value) => confidenceTone(value),
  },
  { key: 'metaboliteClass', label: 'Class', width: 138 },
]

const tableSubtitle = computed(
  () => `Top ${rows.value.length} by composite score · ${fmtInt(annotatedCount.value)} annotated components in total`,
)

const tableFootnote = computed(() => {
  const focus = selected.value.metabolite
    ? `${selected.value.metabolite}${selected.value.component ? ` (${selected.value.component})` : ''}`
    : 'selected candidate'
  return `Highlighted row: ${focus} · Matched = matched / total MS2 fragments · Δppm = mass error against theoretical m/z.`
})
</script>

<template>
  <div class="stage-stack annotation-view">
    <MetricStrip :items="metricCards" label="Metabolite annotation summary" />

    <!-- Row 1 — hero mirror + selected compound evidence ------------------ -->
    <div class="chart-grid">
      <ChartCard
        class="col-span-7"
        :title="`MS2 mirror · ${selectedName}`"
        :subtitle="`Observed spectrum vs ${selectedSource} reference · ${selected.component || 'component'} · ${selected.adduct || ''}`"
        :option="mirrorOption"
        height="420px"
        :badge="`${selectedSource} reference`"
        :footnote="mirrorInsight"
        :chart-aria-label="`Mirrored MS2 spectrum for ${selectedName}: observed fragments above the baseline in teal and ${selectedSource} reference fragments below in orange; ${selected.matchedFragments} of ${selected.totalFragments} fragments matched, unmatched peaks in grey, precursor ion labelled.`"
      >
        <template #legend>
          <div class="ann-legend">
            <span class="ann-legend-item">
              <i class="ann-swatch" style="background: #2563eb" aria-hidden="true"></i>Observed
              <span class="ann-legend-sub">above</span>
            </span>
            <span class="ann-legend-item">
              <i class="ann-swatch" style="background: #d97706" aria-hidden="true"></i>{{ selectedSource }} reference
              <span class="ann-legend-sub">mirrored</span>
            </span>
            <span class="ann-legend-item">
              <i class="ann-swatch" style="background: #cbd5e1" aria-hidden="true"></i>Unmatched
            </span>
            <span class="ann-legend-note">{{ mirrorLegendNote }}</span>
          </div>
        </template>
      </ChartCard>

      <article class="compound-card surface-card col-span-5" aria-labelledby="compound-name">
        <header class="compound-head">
          <div class="compound-topline">
            <span class="compound-eyebrow">
              <i class="compound-pip" aria-hidden="true"></i>Selected annotation
            </span>
            <span class="compound-id mono">{{ selected.component || '—' }}</span>
          </div>
          <div class="compound-headline">
            <div class="compound-identity">
              <h3 id="compound-name" class="compound-name">{{ selectedName }}</h3>
              <div class="compound-chips">
                <span class="compound-chip mono">{{ selected.formula || '—' }}</span>
                <span class="compound-chip mono">{{ selected.adduct || '—' }}</span>
                <span class="badge" :class="`tone-${confidenceTone(selected.confidence)}`">
                  <span class="dot" aria-hidden="true"></span>{{ selected.confidence || '—' }} confidence
                </span>
              </div>
            </div>
            <div
              class="score-ring"
              role="img"
              :aria-label="`MS2 mirror cosine score ${fmtNum(selected.score, 2)} out of 1.00 for ${selectedName}`"
            >
              <svg viewBox="0 0 72 72" aria-hidden="true">
                <defs>
                  <linearGradient id="compound-score-arc" x1="0" y1="0" x2="1" y2="1">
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
                <strong class="score-number">{{ fmtNum(selected.score, 2) }}</strong>
                <small class="score-caption">cosine</small>
              </span>
            </div>
          </div>
        </header>

        <div class="compound-body">
          <section class="compound-section" aria-label="Evidence trail">
            <div class="compound-section-head">
              <h4 class="compound-section-title">Evidence trail</h4>
              <span class="compound-section-meta">{{ evidencePassCount }} / {{ evidence.length }} checks pass</span>
            </div>
            <ul class="evidence-list">
              <li
                v-for="item in evidence"
                :key="item.label"
                class="evidence-row"
                :class="`is-${item.status || 'info'}`"
              >
                <span class="evidence-icon" aria-hidden="true">
                  <component
                    :is="evidenceIcon(item.status)"
                    :size="15"
                    :weight="item.status === 'pass' ? 'fill' : 'bold'"
                  />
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

          <section class="compound-section" aria-label="Mass accuracy and supporting evidence">
            <div class="compound-section-head">
              <h4 class="compound-section-title">Mass accuracy &amp; support</h4>
              <span class="compound-section-meta">MS1 · Orbitrap</span>
            </div>
            <dl class="accuracy-grid">
              <div v-for="cell in accuracyCells" :key="cell.label" class="accuracy-cell">
                <dt>{{ cell.label }}</dt>
                <dd class="mono">{{ cell.value }}</dd>
              </div>
            </dl>
          </section>

          <section v-if="alternatives.length" class="compound-section" aria-label="Ranked alternative candidates">
            <div class="compound-section-head">
              <h4 class="compound-section-title">Ranked alternatives</h4>
              <span class="compound-section-meta">{{ alternatives.length }} below {{ fmtNum(selected.score, 2) }}</span>
            </div>
            <ul class="alt-list">
              <li v-for="(alt, index) in alternatives" :key="alt.name" class="alt-row">
                <span class="alt-rank mono">{{ String(index + 2).padStart(2, '0') }}</span>
                <div class="alt-main">
                  <strong class="alt-name">{{ alt.name }}</strong>
                  <span class="alt-formula mono">{{ alt.formula }}</span>
                </div>
                <div class="alt-score">
                  <span class="alt-bar" aria-hidden="true">
                    <i :style="{ width: `${Math.max(0, Math.min(1, Number(alt.score) || 0)) * 100}%` }"></i>
                  </span>
                  <span class="alt-score-value mono">{{ fmtNum(alt.score, 2) }}</span>
                </div>
                <span class="alt-ppm mono">{{ fmtSigned(alt.ppm, 1) }} ppm</span>
              </li>
            </ul>
          </section>
        </div>

        <footer class="compound-foot">
          <div class="compound-tags">
            <span class="compound-tag">
              <PhFlask :size="12" weight="bold" aria-hidden="true" />{{ selected.metaboliteClass || 'Unclassified' }}
            </span>
            <span class="compound-tag compound-tag--path">
              <PhPath :size="12" weight="bold" aria-hidden="true" />{{ selected.pathway || 'No pathway mapped' }}
            </span>
          </div>
          <div class="inchikey-row">
            <span class="inchikey-label">InChIKey</span>
            <code class="inchikey-value mono">{{ selected.inchikey || '—' }}</code>
          </div>
        </footer>
      </article>
    </div>

    <!-- Row 2 — accuracy landscape + library provenance -------------------- -->
    <div class="chart-grid">
      <ChartCard
        class="col-span-7"
        title="Mass accuracy vs library score"
        subtitle="Each point is a library candidate · x = |mass error|, y = composite score · colour = confidence"
        :option="scatterOption"
        height="364px"
        :badge="`${scatter.length} candidates`"
        :footnote="scatterInsight"
        chart-aria-label="Scatter plot of 160 library candidates by absolute mass error in ppm against library score, coloured by High, Medium and Low confidence, with dashed 5 ppm and 0.70 cosine quality gates and the selected Sucrose candidate highlighted in orange."
      >
        <template #legend>
          <div class="ann-legend">
            <span v-for="level in CONFIDENCE_ORDER" :key="level" class="ann-legend-item">
              <i class="ann-swatch ann-swatch--dot" :style="{ background: CONFIDENCE_COLORS[level] }" aria-hidden="true"></i>
              {{ level }} <span class="ann-legend-count">{{ scatterCounts[level] }}</span>
            </span>
            <span class="ann-legend-item">
              <i class="ann-ring-swatch" aria-hidden="true"></i>Selected · {{ selectedName }}
            </span>
            <span class="ann-legend-note">gates: |Δppm| 5 · cosine 0.70</span>
          </div>
        </template>
      </ChartCard>

      <ChartCard
        class="col-span-5"
        title="Library contribution"
        subtitle="Annotated components by source library and confidence class"
        :option="libraryOption"
        height="364px"
        :footnote="libraryInsight"
        chart-aria-label="Stacked bar chart of annotated component counts for HMDB, MassBank, MoNA and KEGG MS1, split into High, Medium and Low confidence, with bar totals labelled."
      >
        <template #legend>
          <div class="ann-legend">
            <span v-for="level in CONFIDENCE_ORDER" :key="level" class="ann-legend-item">
              <i class="ann-swatch ann-swatch--dot" :style="{ background: CONFIDENCE_COLORS[level] }" aria-hidden="true"></i>
              {{ level }} <span class="ann-legend-count">{{ libraryTotals[level] }}</span>
            </span>
            <span class="ann-legend-note">n = {{ fmtInt(annotatedCount) }}<template v-if="largestSource"> · {{ largestSource.source }} largest</template></span>
          </div>
        </template>
      </ChartCard>
    </div>

    <!-- Row 3 — full annotation evidence table ----------------------------- -->
    <DataTable
      title="Metabolite annotations"
      :subtitle="tableSubtitle"
      :columns="annotationColumns"
      :rows="rows"
      row-key="metabolite"
      :highlight-key="selectedRowKey"
      :height="400"
      :min-width="1240"
      export-name="isometatlas-metabolite-annotations"
      :initial-sort="{ key: 'rank', direction: 'asc' }"
      :footnote="tableFootnote"
    />
  </div>
</template>

<style scoped>
.annotation-view {
  min-width: 0;
}

/* --------------------------------------------------------------------------
   HTML legends that sit in ChartCard's legend slot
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

.ann-legend-sub {
  color: var(--faint);
  font-size: 9px;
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

/* Score ring ---------------------------------------------------------------- */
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
  stroke: url(#compound-score-arc);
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
  font-size: 15.5px;
  font-weight: 700;
  font-variant-numeric: tabular-nums;
  letter-spacing: -0.04em;
  line-height: 1.1;
}

.score-caption {
  margin-top: 1px;
  color: var(--faint);
  font-size: 7px;
  font-weight: 700;
  letter-spacing: 0.09em;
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

/* Alternatives -------------------------------------------------------------- */
.alt-list {
  display: flex;
  flex-direction: column;
  gap: 3px;
}

.alt-row {
  display: flex;
  align-items: center;
  gap: 7px;
  padding: 3px 7px 3px 6px;
  border-radius: 8px;
  background: rgba(241, 245, 249, 0.75);
}

.alt-rank {
  flex: none;
  color: var(--faint);
  font-size: 8.5px;
  line-height: 1;
}

.alt-main {
  display: flex;
  align-items: baseline;
  gap: 6px;
  flex: 1 1 auto;
  min-width: 0;
}

.alt-name {
  overflow: hidden;
  color: var(--ink);
  font-size: 10.8px;
  font-weight: 630;
  line-height: 1.3;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.alt-formula {
  flex: none;
  color: var(--faint);
  font-size: 8.2px;
  letter-spacing: -0.01em;
  line-height: 1.4;
  white-space: nowrap;
}

.alt-score {
  display: inline-flex;
  flex: none;
  align-items: center;
  gap: 5px;
}

.alt-bar {
  display: block;
  width: 42px;
  height: 4px;
  overflow: hidden;
  border-radius: 99px;
  background: #e2e8f0;
}

.alt-bar i {
  display: block;
  height: 100%;
  border-radius: 99px;
  background: linear-gradient(90deg, #60a5fa, var(--teal));
}

.alt-score-value {
  width: 24px;
  color: var(--ink);
  font-size: 9.6px;
  font-weight: 600;
  text-align: right;
}

.alt-ppm {
  flex: none;
  width: 47px;
  color: var(--muted);
  font-size: 8.5px;
  text-align: right;
  white-space: nowrap;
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

.compound-tag--path {
  border-color: rgba(37, 99, 235, 0.18);
  background: var(--teal-wash);
  color: var(--teal-deep);
}

.compound-tag--path svg {
  color: var(--teal-deep);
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

/* The 7/5 split is only comfortable on a wide main column. Below that the
   pairs stack so the evidence card, scatter and library chart keep legible
   captions and axes instead of collapsing into narrow columns. */
@media (max-width: 1420px) {
  .chart-grid > .col-span-7,
  .chart-grid > .col-span-5 {
    grid-column: 1 / -1;
  }
}

@media (max-width: 560px) {
  .compound-head {
    padding: 13px 15px 9px;
  }

  .compound-body {
    padding: 0 15px 4px;
  }

  .compound-foot {
    padding: 9px 15px 10px;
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
