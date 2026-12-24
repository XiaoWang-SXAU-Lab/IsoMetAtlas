<script setup>
import { computed } from 'vue'
import { PhInfo, PhSlidersHorizontal, PhSparkle } from '@phosphor-icons/vue'
import ChartCard from '../../components/charts/ChartCard.vue'
import MetricStrip from '../../components/MetricStrip.vue'
import DataTable from '../../components/DataTable.vue'
import { workspace } from '../../store/workspace'
import { axisZoom } from '../../charts/zoom'
import {
  baseGrid,
  categoryAxis,
  chartColors,
  chartTheme,
  fontMono,
  fontSans,
  hexToRgba,
  legend,
  tooltip,
  valueAxis,
} from '../../charts/theme'
import { GROUP_COLORS, GROUP_LABELS } from '../../charts/groups'
import { fmtCompact, fmtInt, fmtNum } from '../../utils/format'

const data = computed(() => workspace.results.peak || {})
const metrics = computed(() => data.value.metrics || {})
const tuning = computed(() => (Array.isArray(data.value.tuning) ? data.value.tuning : []))
const bySample = computed(() => (Array.isArray(data.value.bySample) ? data.value.bySample : []))
const density = computed(() => data.value.density || {})
const rows = computed(() => (Array.isArray(data.value.table) ? data.value.table : []))
const decision = computed(() => data.value.decision || '')
const retainedId = computed(() => metrics.value.retainedProfile || 'baseline')
const baseline = computed(
  () =>
    tuning.value.find((item) => item.id === retainedId.value) ||
    tuning.value.find((item) => /baseline/i.test(String(item.label || item.id || ''))) ||
    tuning.value[0] ||
    {},
)

const ROLE_GROUP = { blank: 'Blank', qc: 'QC', mock: 'C12', label: 'C13' }
const GROUP_ORDER = ['C12', 'C13', 'QC', 'Blank', 'IS', 'Unassigned']
const PROFILE_LABEL = {
  baseline: 'Baseline',
  ppm8: 'ppm 8',
  width3_20: 'Width 3–20 s',
  sn5: 'S/N 5',
}
const PARAM_LABEL = {
  ppm: 'mass tolerance',
  peakwidth: 'peak width',
  snthresh: 'S/N threshold',
  noise: 'noise',
  prefilter: 'prefilter',
  integrate: 'integrate',
  mzdiff: 'm/z diff',
}

function groupOf(row) {
  return row?.group || ROLE_GROUP[row?.role] || 'Unassigned'
}

function profileLabel(profile) {
  return PROFILE_LABEL[profile?.id] || profile?.label || profile?.id || '—'
}

function fmtBig(value) {
  const number = Number(value)
  if (!Number.isFinite(number)) return '—'
  const abs = Math.abs(number)
  if (abs >= 1e9) return `${(number / 1e9).toFixed(2)}B`
  if (abs >= 1e6) return `${(number / 1e6).toFixed(1)}M`
  if (abs >= 1e3) return `${(number / 1e3).toFixed(1)}k`
  return fmtInt(number)
}

function fmtIntensity(value) {
  return value === null || value === undefined || value === '' ? '—' : fmtBig(value)
}

// The tuning table carries counts only; this helper keeps every "bio" and
// "flag" derivation in one place so the charts and captions cannot drift.
const tuningRows = computed(() =>
  tuning.value.map((item) => {
    const biological = Number(item.biologicalPeaks) || 0
    const blank = Number(item.blankPeaks) || 0
    const warnings = Number(item.edgeWarnings) || 0
    const unmatched = Number(item.baselineUnmatched) || 0
    return {
      ...item,
      label: profileLabel(item),
      biological,
      blank,
      warnings,
      unmatched,
      warningRate: biological > 0 ? (warnings / biological) * 100 : 0,
      unmatchedRate: biological > 0 ? (unmatched / biological) * 100 : 0,
      retained: item.id === retainedId.value,
    }
  }),
)

const baselineBio = computed(
  () => Number(baseline.value.biologicalPeaks ?? metrics.value.biologicalPeaks) || 0,
)
const baselineBlank = computed(() => Number(baseline.value.blankPeaks ?? metrics.value.blankPeaks) || 0)
const baselineWarnings = computed(() => Number(baseline.value.edgeWarnings ?? metrics.value.edgeWarnings) || 0)
const baselineUnmatched = computed(
  () => Number(baseline.value.baselineUnmatched ?? metrics.value.baselineUnmatched) || 0,
)

const metricCards = computed(() => [
  {
    label: 'Detected features',
    value: fmtInt(metrics.value.features),
    unit: 'features',
    icon: 'waveform',
    tone: 'teal',
    caption: 'legacy xcms CentWave profile · 4-run real subset',
  },
  {
    label: 'Detected in all 4 runs',
    value: fmtInt(metrics.value.completeAcrossAll ?? metrics.value.completeAll),
    unit: 'features',
    icon: 'target',
    tone: 'sky',
    caption: 'present in blank, QC, ¹²C and ¹³C runs',
  },
  {
    label: 'Tuning profiles',
    value: fmtInt(metrics.value.profiles ?? tuningRows.value.length),
    unit: 'profiles',
    icon: 'sliders',
    tone: 'violet',
    trend: 'Baseline retained',
    trendTone: 'teal',
    caption: 'one-factor pilot · no profile applied automatically',
  },
  {
    label: 'Biological peaks',
    value: fmtInt(baselineBio.value),
    unit: 'baseline',
    icon: 'sparkle',
    tone: 'orange',
    caption: `baseline · ${fmtInt(baselineBlank.value)} blank peaks · ${fmtInt(baselineWarnings.value)} boundary warnings`,
  },
])

const baselineParams = computed(() => {
  const params = baseline.value?.parameters
  if (!params || typeof params !== 'object') return []
  return Object.entries(params).map(([key, value]) => {
    let text = value === null || value === undefined ? '—' : String(value)
    if (key === 'ppm' && Number.isFinite(Number(value))) text = `${value} ppm`
    return { key, label: PARAM_LABEL[key] || key, value: text }
  })
})

const baselineParamSummary = computed(() =>
  baselineParams.value.map((param) => `${param.value}`).join(' · '),
)

const yieldOption = computed(() => {
  const items = tuningRows.value
  const seriesData = (key) => items.map((item) => item[key])
  return {
    animation: true,
    animationDuration: 850,
    animationEasing: 'cubicOut',
    tooltip: tooltip({
      trigger: 'axis',
      axisPointer: { type: 'shadow', shadowStyle: { color: 'rgba(15, 27, 51, .035)' } },
      formatter: (params) => {
        const index = params[0]?.dataIndex
        const item = items[index]
        if (!item) return ''
        return `<div style="font-weight:700;margin-bottom:4px">${item.label}${item.retained ? ' · retained baseline' : ''}</div>
          <div style="font-family:${fontMono};font-size:10.5px;line-height:1.75;color:#e2e8f0">
          biological peaks ${fmtInt(item.biological)} · blank peaks ${fmtInt(item.blank)}<br/>
          boundary warnings ${fmtInt(item.warnings)} · baseline-unmatched ${fmtInt(item.unmatched)}
          </div>`
      },
    }),
    legend: legend({
      top: 0,
      right: 0,
      itemGap: 14,
      textStyle: { color: chartTheme.inkSoft, fontSize: 10.5, fontFamily: fontSans },
    }),
    grid: baseGrid({ left: 8, right: 20, top: 34, bottom: 42 }),
    xAxis: categoryAxis({
      data: items.map((item) => item.label),
      axisLabel: {
        color: chartTheme.inkSoft,
        fontSize: 10,
        fontFamily: fontSans,
        fontWeight: 600,
        margin: 10,
        interval: 0,
        formatter: (value, index) => (items[index]?.retained ? `${value} · retained` : value),
      },
    }),
    yAxis: valueAxis({
      axisLabel: {
        color: chartTheme.muted,
        fontSize: 9.5,
        fontFamily: fontMono,
        formatter: (value) => fmtInt(value),
      },
    }),
    dataZoom: axisZoom({ x: true, y: true }),
    series: [
      {
        name: 'Biological peaks',
        type: 'bar',
        barMaxWidth: 25,
        barGap: '18%',
        itemStyle: {
          color: (params) =>
            params.dataIndex === items.findIndex((item) => item.retained)
              ? chartColors.teal
              : hexToRgba(chartColors.teal, 0.78),
          borderRadius: [6, 6, 2, 2],
          shadowBlur: 10,
          shadowColor: 'rgba(15, 27, 51, .12)',
        },
        emphasis: { focus: 'series' },
        label: {
          show: true,
          position: 'top',
          distance: 4,
          formatter: (params) => fmtCompact(params.value),
          color: chartTheme.inkSoft,
          fontFamily: fontMono,
          fontSize: 8.5,
        },
        data: seriesData('biological'),
        animationDelay: (index) => index * 60,
      },
      {
        name: 'Blank peaks',
        type: 'bar',
        barMaxWidth: 25,
        itemStyle: {
          color: (params) =>
            params.dataIndex === items.findIndex((item) => item.retained)
              ? chartColors.slate
              : hexToRgba(chartColors.slate, 0.72),
          borderRadius: [6, 6, 2, 2],
        },
        emphasis: { focus: 'series' },
        label: {
          show: true,
          position: 'top',
          distance: 4,
          formatter: (params) => fmtCompact(params.value),
          color: chartTheme.muted,
          fontFamily: fontMono,
          fontSize: 8.5,
        },
        data: seriesData('blank'),
        animationDelay: (index) => index * 60 + 80,
      },
    ],
  }
})

const tradeoffOption = computed(() => {
  const items = tuningRows.value
  return {
    animation: true,
    animationDuration: 850,
    animationEasing: 'cubicOut',
    tooltip: tooltip({
      trigger: 'axis',
      axisPointer: { type: 'shadow', shadowStyle: { color: 'rgba(15, 27, 51, .035)' } },
      formatter: (params) => {
        const index = params[0]?.dataIndex
        const item = items[index]
        if (!item) return ''
        const pct = (value) => `${fmtNum(value, 2)}% of ${fmtInt(item.biological)} biological peaks`
        return `<div style="font-weight:700;margin-bottom:4px">${item.label}${item.retained ? ' · retained baseline' : ''}</div>
          <div style="font-family:${fontMono};font-size:10.5px;line-height:1.75;color:#e2e8f0">
          boundary warnings ${fmtInt(item.warnings)} · ${pct(item.warningRate)}<br/>
          baseline-unmatched ${fmtInt(item.unmatched)} · ${pct(item.unmatchedRate)}<br/>
          blank peaks ${fmtInt(item.blank)} · biological peaks ${fmtInt(item.biological)}
          </div>`
      },
    }),
    legend: legend({
      top: 0,
      right: 0,
      itemGap: 14,
      textStyle: { color: chartTheme.inkSoft, fontSize: 10.5, fontFamily: fontSans },
    }),
    grid: baseGrid({ left: 8, right: 22, top: 34, bottom: 42 }),
    xAxis: categoryAxis({
      data: items.map((item) => item.label),
      axisLabel: {
        color: chartTheme.inkSoft,
        fontSize: 10,
        fontFamily: fontSans,
        fontWeight: 600,
        margin: 10,
        interval: 0,
        formatter: (value, index) => (items[index]?.retained ? `${value} · retained` : value),
      },
    }),
    yAxis: valueAxis({
      axisLabel: {
        color: chartTheme.muted,
        fontSize: 9.5,
        fontFamily: fontMono,
        formatter: (value) => `${fmtNum(value, 0)}%`,
      },
    }),
    dataZoom: axisZoom({ x: true, y: true }),
    series: [
      {
        name: 'Boundary warnings',
        type: 'bar',
        barMaxWidth: 22,
        barGap: '18%',
        itemStyle: {
          color: (params) =>
            params.dataIndex === items.findIndex((item) => item.retained)
              ? chartColors.golden
              : hexToRgba(chartColors.golden, 0.68),
          borderRadius: [5, 5, 2, 2],
        },
        emphasis: { focus: 'series' },
        label: {
          show: true,
          position: 'top',
          distance: 4,
          formatter: (params) => `${fmtNum(params.value, 1)}%`,
          color: '#b45309',
          fontFamily: fontMono,
          fontSize: 8.2,
        },
        data: items.map((item) => Number(item.warningRate.toFixed(3))),
        animationDelay: (index) => index * 55,
      },
      {
        name: 'Baseline-unmatched',
        type: 'bar',
        barMaxWidth: 22,
        itemStyle: {
          color: (params) =>
            params.dataIndex === items.findIndex((item) => item.retained)
              ? chartColors.rose
              : hexToRgba(chartColors.rose, 0.66),
          borderRadius: [5, 5, 2, 2],
        },
        emphasis: { focus: 'series' },
        label: {
          show: true,
          position: 'top',
          distance: 4,
          formatter: (params) => `${fmtNum(params.value, 1)}%`,
          color: '#be123c',
          fontFamily: fontMono,
          fontSize: 8.2,
        },
        data: items.map((item) => Number(item.unmatchedRate.toFixed(3))),
        animationDelay: (index) => index * 55 + 70,
      },
    ],
  }
})

// --- RT × m/z feature landscape ------------------------------------------------
function binNumber(bin) {
  if (Array.isArray(bin)) {
    const lo = Number(bin[0])
    const hi = Number(bin[bin.length - 1])
    return Number.isFinite(lo) && Number.isFinite(hi) ? (lo + hi) / 2 : Number(bin[0])
  }
  if (bin && typeof bin === 'object') {
    const direct = bin.center ?? bin.centre ?? bin.mid ?? bin.value ?? bin.label
    if (direct !== undefined && Number.isFinite(Number(direct))) return Number(direct)
    if (bin.min !== undefined && bin.max !== undefined) return (Number(bin.min) + Number(bin.max)) / 2
  }
  return Number(bin)
}

function binRange(bin) {
  if (Array.isArray(bin) && bin.length >= 2) return [Number(bin[0]), Number(bin[bin.length - 1])]
  if (bin && typeof bin === 'object' && bin.min !== undefined && bin.max !== undefined) {
    return [Number(bin.min), Number(bin.max)]
  }
  return null
}

function binLabel(bin, digits = 0) {
  const number = binNumber(bin)
  if (Number.isFinite(number)) return fmtNum(number, digits)
  return String(bin?.label ?? bin ?? '—')
}

const landscape = computed(() => {
  const rtBins = Array.isArray(density.value.rtBins) ? density.value.rtBins : []
  const mzBins = Array.isArray(density.value.mzBins) ? density.value.mzBins : []
  const rawCells = Array.isArray(density.value.cells) ? density.value.cells : []
  const cells = []
  let maxCount = 0
  let total = 0
  for (const cell of rawCells) {
    if (!Array.isArray(cell) || cell.length < 3) continue
    const x = Number(cell[0])
    const y = Number(cell[1])
    const count = Number(cell[2])
    if (!Number.isFinite(x) || !Number.isFinite(y) || !Number.isFinite(count)) continue
    if (x < 0 || y < 0 || x >= rtBins.length || y >= mzBins.length) continue
    cells.push([x, y, count])
    maxCount = Math.max(maxCount, count)
    total += count
  }
  const rtRange = Array.isArray(density.value.rtRange) ? density.value.rtRange.map(Number) : null
  const mzRange = Array.isArray(density.value.mzRange) ? density.value.mzRange.map(Number) : null
  const rtWidth = Number(density.value.rtBinWidthSec) || null
  const mzWidth = Number(density.value.mzBinWidth) || null
  return {
    rtBins,
    mzBins,
    cells,
    maxCount: Math.max(1, maxCount),
    total,
    rtRange,
    mzRange,
    rtWidth,
    mzWidth,
  }
})

const landscapeOption = computed(() => {
  const { rtBins, mzBins, cells, maxCount } = landscape.value
  const xLabels = rtBins.map((bin) => binLabel(bin, 0))
  const yLabels = mzBins.map((bin) => binLabel(bin, 0))
  const xInterval = Math.max(0, Math.ceil(rtBins.length / 7) - 1)
  const yInterval = Math.max(0, Math.ceil(mzBins.length / 6) - 1)
  return {
    animation: true,
    animationDuration: 900,
    animationEasing: 'cubicOut',
    tooltip: tooltip({
      trigger: 'item',
      formatter: (params) => {
        const [xi, yi, count] = params.value || []
        const xBin = rtBins[xi]
        const yBin = mzBins[yi]
        if (xBin === undefined || yBin === undefined) return ''
        const rtRange = landscape.value.rtRange
        const mzRange = landscape.value.mzRange
        const rtWidth = landscape.value.rtWidth
        const mzWidth = landscape.value.mzWidth
        const xRange =
          binRange(xBin) ||
          (rtRange && rtWidth ? [rtRange[0] + xi * rtWidth, rtRange[0] + (xi + 1) * rtWidth] : null)
        const yRange =
          binRange(yBin) ||
          (mzRange && mzWidth ? [mzRange[0] + yi * mzWidth, mzRange[0] + (yi + 1) * mzWidth] : null)
        const xText = xRange
          ? `RT ${fmtNum(xRange[0], 1)}–${fmtNum(xRange[1], 1)} s`
          : `RT ${fmtNum(binNumber(xBin), 1)} s`
        const yText = yRange
          ? `m/z ${fmtNum(yRange[0], 2)}–${fmtNum(yRange[1], 2)}`
          : `m/z ${fmtNum(binNumber(yBin), 2)}`
        return `<div style="font-weight:700;margin-bottom:4px">${params.marker} Feature density</div>
          <div style="font-family:${fontMono};font-size:10.5px;line-height:1.75;color:#e2e8f0">
          ${xText}<br/>${yText}<br/>
          <b>${fmtInt(count)}</b> legacy feature rows in this bin
          </div>`
      },
    }),
    visualMap: {
      min: 0,
      max: maxCount,
      calculable: false,
      orient: 'horizontal',
      left: 'center',
      top: 2,
      itemWidth: 9,
      itemHeight: 96,
      text: [fmtInt(maxCount), '0'],
      textGap: 6,
      textStyle: { color: chartTheme.muted, fontFamily: fontMono, fontSize: 8.5 },
      inRange: { color: ['#f1f5f9', '#f1f5f9', '#93c5fd', '#60a5fa', '#3b82f6', '#2563eb'] },
      borderColor: 'transparent',
    },
    grid: baseGrid({ left: 10, right: 46, top: 48, bottom: 52 }),
    xAxis: categoryAxis({
      data: xLabels,
      name: 'RT (s)',
      nameLocation: 'end',
      nameGap: 7,
      nameTextStyle: { color: chartTheme.faint, fontSize: 9, padding: [0, 0, 0, 4] },
      axisLine: { show: false },
      axisLabel: {
        color: chartTheme.muted,
        fontFamily: fontMono,
        fontSize: 8.8,
        margin: 9,
        interval: xInterval,
        hideOverlap: true,
      },
      splitArea: { show: false },
    }),
    yAxis: categoryAxis({
      data: yLabels,
      name: 'm/z',
      nameLocation: 'end',
      nameGap: 8,
      nameTextStyle: { color: chartTheme.faint, fontSize: 9, padding: [0, 4, 0, 0] },
      axisLine: { show: false },
      axisLabel: {
        color: chartTheme.muted,
        fontFamily: fontMono,
        fontSize: 8.8,
        margin: 8,
        interval: yInterval,
        hideOverlap: true,
      },
      splitArea: { show: false },
    }),
    dataZoom: axisZoom({ x: true, y: true }),
    series: [
      {
        name: 'Features per bin',
        type: 'heatmap',
        data: cells,
        progressive: 0,
        itemStyle: {
          borderColor: chartTheme.surface,
          borderWidth: 0.8,
          borderRadius: 1.5,
        },
        emphasis: {
          itemStyle: {
            borderColor: chartColors.orange,
            borderWidth: 1.6,
            shadowBlur: 8,
            shadowColor: 'rgba(217, 119, 6, .4)',
          },
        },
        animationDuration: 700,
      },
    ],
  }
})

const sampleRows = computed(() => {
  const orderIndex = (row) => {
    const index = GROUP_ORDER.indexOf(groupOf(row))
    return index < 0 ? GROUP_ORDER.length : index
  }
  return [...bySample.value].sort((a, b) => orderIndex(a) - orderIndex(b))
})

const bySampleOption = computed(() => {
  const items = sampleRows.value
  const values = items.map((row) => Number(row.quantified) || 0)
  return {
    animation: true,
    animationDuration: 850,
    animationEasing: 'cubicOut',
    tooltip: tooltip({
      trigger: 'axis',
      axisPointer: { type: 'shadow', shadowStyle: { color: 'rgba(15, 27, 51, .035)' } },
      formatter: (params) => {
        const index = params[0]?.dataIndex
        const row = items[index]
        if (!row) return ''
        const group = groupOf(row)
        return `<div style="font-weight:700;margin-bottom:4px">${params[0]?.marker || ''} ${row.sample || row.label || '—'} · ${GROUP_LABELS[group] || group}</div>
          <div style="font-family:${fontMono};font-size:10.5px;line-height:1.75;color:#e2e8f0">
          quantified ${fmtInt(row.quantified)} features · missing ${fmtNum(row.missingPct, 1)}%<br/>
          total intensity ${fmtBig(row.totalIntensity)}<br/>
          median intensity ${fmtBig(row.medianIntensity)}
          </div>`
      },
    }),
    grid: baseGrid({ left: 8, right: 22, top: 28, bottom: 42 }),
    xAxis: categoryAxis({
      data: items.map((row) => GROUP_LABELS[groupOf(row)] || groupOf(row)),
      axisLabel: {
        color: chartTheme.inkSoft,
        fontSize: 10,
        fontFamily: fontSans,
        fontWeight: 600,
        margin: 10,
        interval: 0,
      },
    }),
    yAxis: valueAxis({
      axisLabel: {
        color: chartTheme.muted,
        fontSize: 9.5,
        fontFamily: fontMono,
        formatter: (value) => fmtCompact(value),
      },
    }),
    dataZoom: axisZoom({ x: true, y: true }),
    series: [
      {
        name: 'Quantified features',
        type: 'bar',
        barMaxWidth: 38,
        itemStyle: {
          borderRadius: [8, 8, 3, 3],
          color: (params) => {
            const group = groupOf(items[params.dataIndex])
            const base = GROUP_COLORS[group] || chartColors.teal
            return {
              type: 'linear',
              x: 0,
              y: 0,
              x2: 0,
              y2: 1,
              colorStops: [
                { offset: 0, color: hexToRgba(base, 0.95) },
                { offset: 1, color: hexToRgba(base, 0.6) },
              ],
            }
          },
          shadowBlur: 10,
          shadowColor: 'rgba(15, 27, 51, .12)',
        },
        label: {
          show: true,
          position: 'top',
          distance: 5,
          formatter: (params) => fmtInt(params.value),
          color: chartTheme.inkSoft,
          fontFamily: fontMono,
          fontSize: 9,
        },
        emphasis: { itemStyle: { shadowBlur: 18, shadowColor: 'rgba(15, 27, 51, .22)' } },
        data: values,
        animationDelay: (index) => index * 60,
      },
    ],
  }
})

const yieldFootnote = computed(() => {
  const base = baseline.value
  if (!base || !base.id) return 'Real tuning-pilot peak counts; no profile was applied automatically.'
  return `Baseline retained: ${fmtInt(baselineBio.value)} biological peaks and ${fmtInt(baselineBlank.value)} blank peaks. Counts merge the three core RT windows (Mock + Label for biological; BK_05 for blank). A one-factor sensitivity pilot, not a search for a global optimum.`
})

const tradeoffFootnote = computed(() => {
  const items = tuningRows.value
  const base = items.find((item) => item.retained)
  const top = [...items].sort((a, b) => b.biological - a.biological)[0]
  if (!base || !top) return 'Quality flags share the same biological-peak denominator; absolute counts are in the tooltips.'
  if (top.id === base.id) {
    return `Baseline also reports the highest biological yield (${fmtInt(base.biological)}). Absolute flag counts are in the tooltips; the pilot does not establish a global optimum. Baseline retained — no profile was applied automatically.`
  }
  const delta = top.biological - base.biological
  return `${top.label} adds ${fmtInt(delta)} biological peaks over baseline but also ${fmtInt(top.blank)} blank peaks and ${fmtInt(top.warnings)} boundary warnings. Rates use each profile's biological-peak count; absolute counts are in the tooltips. Baseline retained — one-factor pilot, not a global optimum.`
})

const landscapeFootnote = computed(() => {
  const { rtBins, mzBins, cells, total } = landscape.value
  if (!rtBins.length || !mzBins.length || !cells.length) {
    return 'No density bins were available in this export.'
  }
  const { rtRange, mzRange, rtWidth, mzWidth } = landscape.value
  const extent =
    rtRange && mzRange
      ? ` over RT ${fmtNum(rtRange[0], 0)}–${fmtNum(rtRange[1], 0)} s and m/z ${fmtNum(mzRange[0], 0)}–${fmtNum(mzRange[1], 0)}`
      : ''
  const cell =
    rtWidth && mzWidth
      ? ` Each cell spans ${fmtNum(rtWidth, 1)} s × ${fmtNum(mzWidth, 2)} m/z.`
      : ''
  return `2D histogram of the real legacy feature table (rtmed × mzmed): ${fmtInt(total)} rows fall into ${fmtInt(cells.length)} populated bins on a ${rtBins.length} × ${mzBins.length} grid${extent}.${cell} Cell colour is the raw feature count per bin; axis zoom isolates dense regions. Counts are feature rows, not metabolites.`
})

const bySampleFootnote = computed(() => {
  const items = sampleRows.value
  if (!items.length) return 'Per-run non-NA counts from the legacy Peak_table.csv.'
  const ordered = [...items].sort((a, b) => (Number(a.quantified) || 0) - (Number(b.quantified) || 0))
  const low = ordered[0]
  const high = ordered[ordered.length - 1]
  return `Non-NA feature rows per run: ${low.sample || GROUP_LABELS[groupOf(low)]} quantifies ${fmtInt(low.quantified)} and ${high.sample || GROUP_LABELS[groupOf(high)]} quantifies ${fmtInt(high.quantified)}. Missingness is high because the 34,551-row legacy table is sparse across all four runs.`
})

const peakTableFootnote = computed(() => {
  const summed = Number(metrics.value.peaks)
  const legacy = Number(metrics.value.legacySummaryPeaks)
  const delta = Number(metrics.value.legacySummaryDelta)
  const sumText =
    Number.isFinite(summed) && Number.isFinite(legacy) && Number.isFinite(delta)
      ? ` Summed npeaks = ${fmtInt(summed)} vs ${fmtInt(legacy)} in the legacy summary (Δ${fmtInt(delta)}, left as reported).`
      : ''
  return `Intensities are raw Peak_table values in compact notation (k = 10³, M = 10⁶, B = 10⁹); '—' = not detected (NA). npeaks = raw peaks supporting the row.${sumText} Legacy xcms CentWave feature table; 4-run negative-mode subset; baseline retained; the pilot did not select a new profile.`
})

const peakColumns = [
  { key: 'rank', label: '#', width: 44, align: 'right', sortType: 'number' },
  { key: 'peakId', label: 'Feature', width: 132, mono: true },
  { key: 'mz', label: 'm/z', width: 100, align: 'right', mono: true, sortType: 'number', format: (value) => fmtNum(value, 4) },
  { key: 'rt', label: 'RT (s)', width: 80, align: 'right', mono: true, sortType: 'number', format: (value) => fmtNum(value, 2) },
  { key: 'npeaks', label: 'npeaks', width: 70, align: 'right', mono: true, sortType: 'number', format: (value) => fmtInt(value) },
  { key: 'blank', label: 'Blank', width: 92, align: 'right', mono: true, sortType: 'number', format: fmtIntensity },
  { key: 'c12', label: '¹²C leaf', width: 100, align: 'right', mono: true, sortType: 'number', format: fmtIntensity },
  { key: 'c13', label: '¹³C leaf', width: 100, align: 'right', mono: true, sortType: 'number', format: fmtIntensity },
  { key: 'qc', label: 'QC', width: 96, align: 'right', mono: true, sortType: 'number', format: fmtIntensity },
]
</script>

<template>
  <div class="stage-stack">
    <MetricStrip :items="metricCards" label="Real peak detection summary" />

    <section class="decision-card surface-card" aria-labelledby="peak-decision-title">
      <div class="decision-lead">
        <span class="decision-glyph" aria-hidden="true">
          <PhSlidersHorizontal :size="17" weight="duotone" />
        </span>
        <div class="decision-copy-wrap">
          <p class="decision-eyebrow">Tuning decision · real 4-run subset</p>
          <h2 id="peak-decision-title">Baseline retained — no profile applied automatically</h2>
          <p class="decision-copy">
            {{ decision || `Baseline retained. The one-factor pilot did not establish a better global profile; no profile was applied automatically.` }}
          </p>
          <p class="decision-note">
            <PhInfo :size="13" aria-hidden="true" />
            <span>One-factor pilot: ppm, peak width and S/N threshold were varied one at a time. This is not evidence of a global optimum.</span>
          </p>
        </div>
      </div>
      <div v-if="baselineParams.length" class="decision-params" aria-label="Retained baseline CentWave parameters">
        <span class="params-label">Retained baseline parameters</span>
        <div class="param-chips">
          <span v-for="param in baselineParams" :key="param.key" class="param-chip">
            <small>{{ param.label }}</small>
            <b>{{ param.value }}</b>
          </span>
        </div>
      </div>
    </section>

    <div class="chart-grid">
      <ChartCard
        class="col-span-7"
        title="Peak yield by tuning profile"
        subtitle="Biological peaks (Mock + Label) vs blank peaks (BK_05) across the four one-factor CentWave profiles"
        :option="yieldOption"
        height="360px"
        :footnote="yieldFootnote"
        chart-aria-label="Grouped bar chart of real biological and blank peak counts for the baseline, ppm 8, width 3 to 20 seconds and signal-to-noise 5 tuning profiles"
      />
      <ChartCard
        class="col-span-5"
        title="Profile trade-offs"
        subtitle="Boundary warnings and baseline-unmatched peaks as a share of each profile's biological peaks"
        :option="tradeoffOption"
        height="360px"
        :footnote="tradeoffFootnote"
        chart-aria-label="Grouped bar chart of boundary-warning and baseline-unmatched rates for the four tuning profiles; short labels give percentage of biological peaks"
      />
    </div>

    <div class="chart-grid">
      <ChartCard
        class="col-span-7"
        title="Feature landscape · RT × m/z"
        :subtitle="`2D histogram of legacy feature rows · RT (s) on x, m/z on y · ${landscape.rtBins.length} × ${landscape.mzBins.length} bins, colour = feature count`"
        :option="landscapeOption"
        height="376px"
        :footnote="landscapeFootnote"
        chart-aria-label="Heatmap of real feature density across retention time and mass-to-charge ratio, with brighter teal showing more legacy feature rows per bin"
      />
      <ChartCard
        class="col-span-5"
        title="Quantified features by sample"
        subtitle="Non-NA feature rows per real run · bar colour encodes the sample role"
        :option="bySampleOption"
        height="376px"
        :footnote="bySampleFootnote"
        chart-aria-label="Bar chart of quantified feature counts for the real runs: carbon-12 leaf, carbon-13 leaf, pooled QC and blank"
      />
    </div>

    <DataTable
      title="Top detected features"
      :subtitle="`Top ${rows.length} of ${fmtInt(metrics.features)} legacy feature rows by maximum intensity · 4-run real subset (BK_05, QC_01, ¹²C leaf, ¹³C leaf)`"
      :columns="peakColumns"
      :rows="rows"
      row-key="peakId"
      :height="388"
      :min-width="1120"
      export-name="isometatlas-real-detected-features"
      :footnote="peakTableFootnote"
    />

    <p class="scope-line">
      <PhSparkle :size="13" weight="duotone" aria-hidden="true" />
      <span>Real legacy evidence export · 4-run negative-mode subset of the full C18 study (no ISNEG in this slice) · xcms CentWave feature table · no profile automatically applied.</span>
    </p>
  </div>
</template>

<style scoped>
.chart-grid.stretch {
  align-items: stretch;
}

.chart-grid.stretch > * {
  height: 100%;
}

/* Between the project sidebar breakpoints the 7/5 split leaves the 5-column
   card too narrow for its evidence text; drop to a balanced 6/6 there. */
@media (min-width: 861px) and (max-width: 1360px) {
  .chart-grid > .col-span-5,
  .chart-grid > .col-span-7 {
    grid-column: span 6;
  }
}

.decision-card {
  position: relative;
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 14px 26px;
  overflow: hidden;
  padding: 15px 18px 15px 20px;
  background: linear-gradient(118deg, #ffffff 0%, var(--surface) 45%, #ffffff 100%);
}

.decision-card::before {
  content: '';
  position: absolute;
  inset: 0 auto 0 0;
  width: 3px;
  background: linear-gradient(180deg, var(--teal), rgba(37, 99, 235, 0.08));
}

.decision-lead {
  display: flex;
  align-items: flex-start;
  gap: 11px;
  flex: 1 1 460px;
  min-width: 0;
}

.decision-glyph {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex: none;
  width: 34px;
  height: 34px;
  margin-top: 1px;
  color: var(--teal-deep);
  background: linear-gradient(160deg, #ffffff 0%, var(--teal-soft) 100%);
  border: 1px solid rgba(37, 99, 235, 0.18);
  border-radius: 10px;
}

.decision-copy-wrap {
  min-width: 0;
}

.decision-eyebrow {
  color: var(--teal-deep);
  font-size: 8.8px;
  font-weight: 740;
  letter-spacing: 0.1em;
  line-height: 1.4;
  text-transform: uppercase;
}

.decision-copy-wrap h2 {
  margin-top: 2px;
  color: var(--ink-strong);
  font-size: 15px;
  font-weight: 730;
  letter-spacing: -0.02em;
  line-height: 1.3;
}

.decision-copy {
  margin-top: 4px;
  max-width: 88ch;
  color: var(--ink-soft);
  font-size: 11.5px;
  line-height: 1.55;
}

.decision-note {
  display: flex;
  align-items: flex-start;
  gap: 5px;
  margin-top: 6px;
  color: var(--muted);
  font-size: 10.5px;
  line-height: 1.5;
}

.decision-note svg {
  flex: none;
  margin-top: 2px;
  color: var(--gold);
}

.decision-params {
  display: flex;
  flex-direction: column;
  gap: 6px;
  flex: 0 1 auto;
  min-width: 0;
}

.params-label {
  color: var(--muted);
  font-size: 8.6px;
  font-weight: 720;
  letter-spacing: 0.075em;
  text-transform: uppercase;
}

.param-chips {
  display: flex;
  flex-wrap: wrap;
  gap: 5px;
}

.param-chip {
  display: flex;
  align-items: baseline;
  gap: 4px;
  padding: 4px 7px;
  background: var(--surface);
  border: 1px solid var(--line);
  border-radius: 7px;
  white-space: nowrap;
}

.param-chip small {
  color: var(--faint);
  font-size: 8px;
  font-weight: 650;
  letter-spacing: 0.01em;
}

.param-chip b {
  color: var(--ink);
  font-family: var(--font-mono);
  font-size: 9.5px;
  font-weight: 500;
}

.scope-line {
  display: flex;
  align-items: flex-start;
  gap: 6px;
  margin-top: -4px;
  color: var(--faint);
  font-size: 10.5px;
  line-height: 1.55;
}

.scope-line svg {
  flex: none;
  margin-top: 1px;
  color: var(--teal);
}

@media (max-width: 860px) {
  .decision-params {
    flex-basis: 100%;
  }
}

@media (max-width: 560px) {
  .decision-card {
    padding: 13px 14px 13px 16px;
  }

  .decision-lead {
    gap: 9px;
  }

  .decision-glyph {
    width: 30px;
    height: 30px;
  }

  .decision-copy-wrap h2 {
    font-size: 14px;
  }
}
</style>
