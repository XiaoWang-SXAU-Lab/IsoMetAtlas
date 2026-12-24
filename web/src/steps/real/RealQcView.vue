<script setup>
import { computed } from 'vue'
import { PhInfo, PhShieldCheck, PhWarningCircle } from '@phosphor-icons/vue'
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
  tooltip,
  valueAxis,
} from '../../charts/theme'
import { GROUP_LABELS } from '../../charts/groups'
import { fmtInt, fmtNum } from '../../utils/format'

const data = computed(() => workspace.results.qc || {})
const metrics = computed(() => data.value.metrics || {})
const correlation = computed(() => data.value.correlation || {})
const completeness = computed(() => (Array.isArray(data.value.completeness) ? data.value.completeness : []))
const blankQc = computed(() => data.value.blankQc || {})
const rows = computed(() => (Array.isArray(data.value.table) ? data.value.table : []))
const limitations = computed(() =>
  (Array.isArray(data.value.limitations) ? data.value.limitations : []).filter(
    (line) => typeof line === 'string' && line.trim(),
  ),
)

const ROLE_GROUP = { blank: 'Blank', qc: 'QC', mock: 'C12', label: 'C13' }
const ROLE_LABEL = { blank: 'Blank', qc: 'Pooled QC', mock: '¹²C leaf', label: '¹³C leaf' }
function groupOf(row) {
  return row?.group || ROLE_GROUP[row?.role] || 'Unassigned'
}

function groupTone(group) {
  return { C12: 'teal', C13: 'orange', QC: 'navy', Blank: 'muted' }[group] || 'neutral'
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

function fmtBigOrDash(value) {
  return value === null || value === undefined || value === '' ? '—' : fmtBig(value)
}

function median(values) {
  const finite = values.filter((value) => Number.isFinite(value)).sort((a, b) => a - b)
  if (!finite.length) return null
  const middle = Math.floor(finite.length / 2)
  return finite.length % 2 ? finite[middle] : (finite[middle - 1] + finite[middle]) / 2
}

// --- correlation matrix --------------------------------------------------------
const corrSamples = computed(() => (Array.isArray(correlation.value.samples) ? correlation.value.samples : []))
const corrLabels = computed(() => {
  const labels = correlation.value.labels
  return Array.isArray(labels) && labels.length === corrSamples.value.length ? labels : corrSamples.value
})
const corrValues = computed(() => (Array.isArray(correlation.value.values) ? correlation.value.values : []))
const corrCounts = computed(() => (Array.isArray(correlation.value.pairCounts) ? correlation.value.pairCounts : []))
const corrCountRange = computed(() => {
  const counts = []
  for (let i = 0; i < corrCounts.value.length; i += 1) {
    for (let j = i + 1; j < (corrCounts.value[i] || []).length; j += 1) {
      const n = Number(corrCounts.value[i][j])
      if (Number.isFinite(n) && n > 0) counts.push(n)
    }
  }
  if (!counts.length) return null
  return { min: Math.min(...counts), max: Math.max(...counts) }
})
const corrPairs = computed(() => {
  const values = corrValues.value
  const pairs = []
  for (let i = 0; i < values.length; i += 1) {
    const row = values[i] || []
    for (let j = i + 1; j < row.length; j += 1) {
      const r = Number(row[j])
      if (Number.isFinite(r)) pairs.push({ i, j, r })
    }
  }
  return pairs
})
const medianCorrelation = computed(() => {
  const computedMedian = median(corrPairs.value.map((pair) => pair.r))
  if (computedMedian !== null) return computedMedian
  const fallback = Number(metrics.value.medianPairwiseCorrelation)
  return Number.isFinite(fallback) ? fallback : null
})
const corrExtent = computed(() => {
  const flat = corrValues.value.flat().map(Number).filter(Number.isFinite)
  if (!flat.length) return { min: 0, max: 1 }
  const lowest = Math.min(...flat)
  const flow = Math.max(0, Math.floor(lowest * 100) / 100)
  return { min: flow, max: 1 }
})

function sampleIndex(pattern) {
  return corrSamples.value.findIndex((sample) => new RegExp(pattern, 'i').test(String(sample)))
}

function corrBetween(a, b) {
  const values = corrValues.value
  const i = sampleIndex(a)
  const j = sampleIndex(b)
  if (i < 0 || j < 0) return null
  const first = Number(values[i]?.[j])
  const second = Number(values[j]?.[i])
  return Number.isFinite(first) ? first : Number.isFinite(second) ? second : null
}

const c12QcCorrelation = computed(() => corrBetween('C12', 'QC') ?? Number(metrics.value.c12QcCorrelation))
const c13QcCorrelation = computed(() => corrBetween('C13', 'QC') ?? Number(metrics.value.c13QcCorrelation))

const correlationOption = computed(() => {
  const labels = corrLabels.value
  const values = corrValues.value
  const samples = corrSamples.value
  const heat = []
  for (let yi = 0; yi < labels.length; yi += 1) {
    for (let xi = 0; xi < labels.length; xi += 1) {
      const value = Number(values[yi]?.[xi])
      if (Number.isFinite(value)) heat.push([xi, yi, value])
    }
  }
  return {
    animation: true,
    animationDuration: 850,
    animationEasing: 'cubicOut',
    tooltip: tooltip({
      trigger: 'item',
      formatter: (params) => {
        const [xi, yi, value] = params.value || []
        const n = Number(corrCounts.value[xi]?.[yi] ?? corrCounts.value[yi]?.[xi])
        const nText = Number.isFinite(n) && n > 0 ? `<br/>n = ${fmtInt(n)} features detected in both` : ''
        return `<div style="font-weight:700;margin-bottom:3px">${samples[xi] || labels[xi]} × ${samples[yi] || labels[yi]}</div>
          <div style="font-family:${fontMono};font-size:11px;line-height:1.7;color:#e2e8f0">
          ${labels[xi]} × ${labels[yi]}<br/>Pearson r = ${fmtNum(value, 3)}${nText}
          </div>`
      },
    }),
    visualMap: {
      min: corrExtent.value.min,
      max: corrExtent.value.max,
      calculable: false,
      orient: 'horizontal',
      left: 'center',
      top: 2,
      itemWidth: 9,
      itemHeight: 88,
      text: [corrExtent.value.max.toFixed(2), corrExtent.value.min.toFixed(2)],
      textGap: 5,
      textStyle: { color: chartTheme.muted, fontFamily: fontMono, fontSize: 8 },
      inRange: { color: ['#f1f5f9', '#e2e8f0', '#e2e8f0', '#93c5fd', '#60a5fa', '#2563eb'] },
      borderColor: 'transparent',
    },
    grid: baseGrid({ left: 8, right: 48, top: 46, bottom: 42 }),
    xAxis: categoryAxis({
      data: labels,
      axisLine: { show: false },
      axisLabel: {
        color: chartTheme.inkSoft,
        fontFamily: fontSans,
        fontSize: 10,
        fontWeight: 600,
        margin: 9,
        interval: 0,
      },
      splitArea: { show: false },
    }),
    yAxis: categoryAxis({
      data: labels,
      inverse: true,
      axisLine: { show: false },
      axisLabel: {
        color: chartTheme.inkSoft,
        fontFamily: fontSans,
        fontSize: 10,
        fontWeight: 600,
        margin: 9,
        interval: 0,
      },
      splitArea: { show: false },
    }),
    dataZoom: axisZoom({ x: true, y: true }),
    series: [
      {
        name: 'Pearson r',
        type: 'heatmap',
        data: heat,
        label: {
          show: true,
          formatter: (params) => fmtNum(params.value?.[2], 3),
          color: '#102143',
          fontFamily: fontMono,
          fontSize: 11.5,
          fontWeight: 600,
        },
        itemStyle: {
          borderColor: chartTheme.surface,
          borderWidth: 2.5,
          borderRadius: 6,
        },
        emphasis: {
          itemStyle: {
            borderColor: chartColors.orange,
            borderWidth: 2,
            shadowBlur: 12,
            shadowColor: 'rgba(217, 119, 6, .35)',
          },
        },
        animationDuration: 750,
      },
    ],
  }
})

const corrFootnote = computed(() => {
  if (!corrValues.value.length) return 'No pairwise correlation matrix was available in this export.'
  const c12 = Number.isFinite(c12QcCorrelation.value) ? fmtNum(c12QcCorrelation.value, 3) : '—'
  const c13 = Number.isFinite(c13QcCorrelation.value) ? fmtNum(c13QcCorrelation.value, 3) : '—'
  const med = fmtNum(medianCorrelation.value, 3)
  const method = correlation.value.method || 'Pearson r on log10 intensity for features detected (>0) in both runs.'
  const range = corrCountRange.value
  const nText = range ? ` (n = ${fmtInt(range.min)}–${fmtInt(range.max)} per pair)` : ''
  return `${method} · ${corrPairs.value.length} run-pairs, each with its own pairwise-complete feature set${nText}. Median r = ${med}; ¹²C–QC ${c12}, ¹³C–QC ${c13}. Blank pairs are expected to be low and are not a reproducibility estimate.`
})

// --- detection completeness ---------------------------------------------------
const completenessRows = computed(() => {
  const list = completeness.value
    .map((row) => ({
      detectedIn: Number(row.detectedIn) || 0,
      count: Number(row.count) || 0,
    }))
    .filter((row) => row.detectedIn > 0)
    .sort((a, b) => a.detectedIn - b.detectedIn)
  const total = list.reduce((sum, row) => sum + row.count, 0)
  return list.map((row) => ({
    ...row,
    share: total > 0 ? (row.count / total) * 100 : 0,
  }))
})
const completenessTotal = computed(
  () => completenessRows.value.reduce((sum, row) => sum + row.count, 0) || Number(metrics.value.features) || 0,
)
const completenessAll = computed(() => {
  const all = completenessRows.value.find((row) => row.detectedIn === 4)
  return all?.count ?? Number(metrics.value.completeAll) ?? 0
})

const completenessOption = computed(() => {
  const items = completenessRows.value
  const colors = ['#cbd5e1', '#60a5fa', '#3b82f6', '#2563eb', '#2563eb', '#1e40af']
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
        const totalRuns = Math.max(...items.map((item) => item.detectedIn), 4)
        return `<div style="font-weight:700;margin-bottom:4px">${params[0]?.marker || ''} Detected in ${row.detectedIn} of ${totalRuns} runs</div>
          <div style="font-family:${fontMono};font-size:10.5px;line-height:1.75;color:#e2e8f0">
          ${fmtInt(row.count)} features · ${fmtNum(row.share, 2)}% of ${fmtInt(completenessTotal.value)}
          </div>`
      },
    }),
    grid: baseGrid({ left: 8, right: 22, top: 30, bottom: 42 }),
    xAxis: categoryAxis({
      data: items.map((row) => `${row.detectedIn} run${row.detectedIn === 1 ? '' : 's'}`),
      axisLabel: {
        color: chartTheme.inkSoft,
        fontSize: 10.5,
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
        formatter: (value) => fmtInt(value),
      },
    }),
    dataZoom: axisZoom({ x: true, y: true }),
    series: [
      {
        name: 'Features detected',
        type: 'bar',
        barMaxWidth: 46,
        itemStyle: {
          borderRadius: [8, 8, 3, 3],
          color: (params) => {
            const index = items[params.dataIndex]?.detectedIn - 1
            return colors[Math.max(0, Math.min(colors.length - 1, index))]
          },
          shadowBlur: 10,
          shadowColor: 'rgba(15, 27, 51, .12)',
        },
        emphasis: { focus: 'series' },
        label: {
          show: true,
          position: 'top',
          distance: 5,
          formatter: (params) => fmtInt(params.value),
          color: chartTheme.inkSoft,
          fontFamily: fontMono,
          fontSize: 9,
        },
        data: items.map((row) => row.count),
        animationDelay: (index) => index * 65,
      },
    ],
  }
})

const completenessFootnote = computed(() => {
  const items = completenessRows.value
  if (!items.length) return 'No completeness distribution was available in this export.'
  const total = completenessTotal.value || 1
  const one = items.find((row) => row.detectedIn === 1)
  const all = items.find((row) => row.detectedIn === 4)
  const share = (row) => (row ? fmtNum((row.count / total) * 100, 1) : '—')
  if (one || all) {
    return `${one ? `${fmtInt(one.count)} features (${share(one)}%) are detected in only one run` : 'No single-run bin'}${all ? `; ${fmtInt(all.count)} (${share(all)}%) are complete across all four runs` : ''}. Detection completeness is a row-level property of this 4-run legacy feature table — not a QC gate.`
  }
  return `${fmtInt(total)} features across the completeness bins; row-level diagnostic of this legacy feature table, not a QC gate.`
})

// --- blank / QC intensity ratio ------------------------------------------------
const blankBins = computed(() => {
  const bins = Array.isArray(blankQc.value.bins) ? blankQc.value.bins : []
  return bins.map((bin) => ({
    bin: String(bin.bin ?? bin.label ?? '—'),
    count: Number(bin.count) || 0,
  }))
})
const blankPaired = computed(() => {
  const fromData = Number(blankQc.value.pairedFeatureCount)
  if (Number.isFinite(fromData) && fromData > 0) return fromData
  return blankBins.value.reduce((sum, bin) => sum + bin.count, 0) || Number(metrics.value.pairedFeatureCount) || 0
})
const blankMedianRatio = computed(() => {
  const fromData = Number(blankQc.value.medianRatio ?? metrics.value.blankQcMedianRatio)
  return Number.isFinite(fromData) ? fromData : null
})
const blankLowShare = computed(() => {
  const fromData = Number(blankQc.value.lowSharePct ?? metrics.value.blankQcLowPct)
  return Number.isFinite(fromData) ? fromData : null
})
const blankLowCount = computed(() => blankBins.value[0]?.count ?? null)

function binBounds(label) {
  const text = String(label ?? '')
    .trim()
    .replace(/−/g, '-')
  const nums = (text.match(/\d+(?:\.\d+)?/g) || []).map(Number)
  if (!nums.length) return null
  if (/^[<≤]/.test(text)) return [0, nums[0]]
  if (/^(≥|>=|>)/.test(text)) return [nums[0], Infinity]
  if (nums.length >= 2) return [Math.min(nums[0], nums[1]), Math.max(nums[0], nums[1])]
  return [nums[0], Infinity]
}

function ratioBinColor(label) {
  const bounds = binBounds(label)
  if (!bounds) return chartColors.slate
  if (bounds[0] < 0.05) return chartColors.teal
  if (bounds[0] < 0.2) return '#3b82f6'
  if (bounds[0] < 0.5) return chartColors.sky
  if (bounds[0] < 1) return chartColors.golden
  if (bounds[0] < 2) return '#f59e0b'
  if (bounds[0] < 5) return chartColors.orange
  return '#d97706'
}

const blankHighCount = computed(() => {
  const total = blankBins.value.reduce((sum, bin) => {
    const bounds = binBounds(bin.bin)
    return sum + (bounds && bounds[0] >= 1 ? bin.count : 0)
  }, 0)
  return total > 0 ? total : null
})

const blankQcOption = computed(() => {
  const items = blankBins.value
  const paired = blankPaired.value || 1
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
        return `<div style="font-weight:700;margin-bottom:4px">${params[0]?.marker || ''} Blank / QC ratio ${row.bin}</div>
          <div style="font-family:${fontMono};font-size:10.5px;line-height:1.75;color:#e2e8f0">
          ${fmtInt(row.count)} features · ${fmtNum((row.count / paired) * 100, 1)}% of ${fmtInt(blankPaired.value)} paired features
          </div>`
      },
    }),
    grid: baseGrid({ left: 8, right: 22, top: 30, bottom: 42 }),
    xAxis: categoryAxis({
      data: items.map((row) => row.bin),
      axisLabel: {
        color: chartTheme.muted,
        fontSize: 9.5,
        fontFamily: fontMono,
        margin: 10,
        interval: 0,
        hideOverlap: true,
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
        name: 'Paired features',
        type: 'bar',
        barMaxWidth: 48,
        itemStyle: {
          borderRadius: [7, 7, 2, 2],
          color: (params) => ratioBinColor(items[params.dataIndex]?.bin),
          shadowBlur: 9,
          shadowColor: 'rgba(15, 27, 51, .12)',
        },
        emphasis: { focus: 'series' },
        label: {
          show: true,
          position: 'top',
          distance: 5,
          formatter: (params) => fmtInt(params.value),
          color: chartTheme.inkSoft,
          fontFamily: fontMono,
          fontSize: 9,
        },
        data: items.map((row) => row.count),
        animationDelay: (index) => index * 65,
      },
    ],
  }
})

const blankQcFootnote = computed(() => {
  if (!blankBins.value.length) return 'No blank/QC ratio bins were available in this export.'
  const paired = fmtInt(blankPaired.value)
  const medianText = blankMedianRatio.value === null ? '—' : fmtNum(blankMedianRatio.value, 3)
  const lowText = blankLowShare.value === null ? '—' : fmtNum(blankLowShare.value, 1)
  const highText = blankHighCount.value === null ? '' : ` and ${fmtNum((blankHighCount.value / (blankPaired.value || 1)) * 100, 1)}% have blank ≥ QC`
  const blankDetected = Number(blankQc.value.blankDetected)
  const blankOnly = Number(blankQc.value.blankOnly)
  const blankText = Number.isFinite(blankDetected) && blankDetected > 0
    ? ` In total ${fmtInt(blankDetected)} features are detected in BK_05${Number.isFinite(blankOnly) ? ` (${fmtInt(blankOnly)} not detected in QC)` : ''}.`
    : ''
  return `Paired features are detected (>0) in both Blank (BK_05) and QC (QC_01): ${paired} of ${fmtInt(completenessTotal.value)} rows. Median blank/QC ratio ${medianText}; ${lowText}% fall below 0.05${highText}.${blankText} A diagnostic of this legacy feature table — not a pass/fail gate; blank-positive features are common in it.`
})

// --- limitations card ----------------------------------------------------------
const essentialLimitations = [
  {
    match: /one (pooled )?qc|single[^.]*qc|qc[^.]*injection/i,
    text: 'Only one pooled QC injection (QC_01) is present in this 4-run export — QC–QC reproducibility and injection drift are not estimable; no synthetic QC metrics are shown.',
  },
  {
    match: /ISNEG/i,
    text: 'The legacy evidence export contains no ISNEG run; these sample-level diagnostics cover only the 4-run negative-mode subset.',
  },
  {
    match: /pass\/fail|gate|threshold/i,
    text: 'No pass/fail threshold was applied: the values above describe this legacy feature table and are not a QC gate decision.',
  },
]

const limitItems = computed(() => {
  const items = [...limitations.value]
  const joined = items.join(' ')
  for (const essential of essentialLimitations) {
    if (!essential.match.test(joined)) items.push(essential.text)
  }
  return items
})

// --- sample summary rows -------------------------------------------------------
const sampleTableRows = computed(() =>
  rows.value.map((row) => {
    const group = groupOf(row)
    return {
      ...row,
      features: row.features ?? row.quantified ?? null,
      groupKey: group,
      roleLabel: row.label || GROUP_LABELS[group] || ROLE_LABEL[row.role] || row.role || '—',
    }
  }),
)
const sampleTableTotal = computed(
  () => sampleTableRows.value.reduce((sum, row) => sum + (Number(row.features) || 0), 0) || null,
)

const qcColumns = [
  { key: 'sample', label: 'Sample', width: 170 },
  {
    key: 'roleLabel',
    label: 'Role',
    width: 108,
    badge: true,
    dot: true,
    badgeTone: (value, row) => groupTone(row.groupKey),
  },
  {
    key: 'features',
    label: 'Features quantified',
    width: 142,
    align: 'right',
    mono: true,
    sortType: 'number',
    format: (value) => fmtInt(value),
  },
  {
    key: 'missingPct',
    label: 'Missing %',
    width: 92,
    align: 'right',
    mono: true,
    sortType: 'number',
    format: (value) => fmtNum(value, 1),
  },
  {
    key: 'totalIntensity',
    label: 'Total intensity',
    width: 126,
    align: 'right',
    mono: true,
    sortType: 'number',
    format: fmtBigOrDash,
  },
  {
    key: 'medianIntensity',
    label: 'Median intensity',
    width: 128,
    align: 'right',
    mono: true,
    sortType: 'number',
    format: fmtBigOrDash,
  },
]

const metricCards = computed(() => {
  const total = completenessTotal.value || Number(metrics.value.features) || 1
  const completeAll = Number(metrics.value.completeAll ?? completenessAll.value) || 0
  const paired = Number(blankQc.value.pairedFeatureCount ?? metrics.value.pairedFeatureCount) || 0
  const lowShare = blankLowShare.value
  const lowCount = blankLowCount.value
  return [
    {
      label: 'Complete across all 4 runs',
      value: fmtInt(completeAll),
      unit: 'features',
      icon: 'target',
      tone: 'teal',
      caption: `${fmtNum((completeAll / total) * 100, 1)}% of ${fmtInt(total)} rows · non-NA in blank, QC, ¹²C and ¹³C`,
    },
    {
      label: 'Median pairwise r',
      value: medianCorrelation.value === null ? '—' : fmtNum(medianCorrelation.value, 3),
      unit: 'Pearson r',
      icon: 'graph',
      tone: 'sky',
      caption: `${corrPairs.value.length || 6} run-pairs · log10 intensity · includes blank and QC`,
    },
    {
      label: 'Median blank / QC ratio',
      value: blankMedianRatio.value === null ? '—' : fmtNum(blankMedianRatio.value, 3),
      unit: 'ratio',
      icon: 'flask',
      tone: 'orange',
      caption: `Blank ÷ QC intensity · ${fmtInt(paired)} features with both > 0`,
    },
    {
      label: 'Blank/QC < 0.05',
      value: lowShare === null ? '—' : fmtNum(lowShare, 1),
      unit: '%',
      icon: 'shield',
      tone: 'gold',
      caption: `${lowCount === null ? '—' : fmtInt(lowCount)} of ${fmtInt(paired)} paired features · low blank signal`,
    },
  ]
})
</script>

<template>
  <div class="stage-stack">
    <MetricStrip :items="metricCards" label="Real sample-level QC summary" />

    <div class="chart-grid">
      <ChartCard
        class="col-span-5"
        title="Sample correlation matrix"
        subtitle="Pairwise Pearson r on log10 intensity across the 4 real runs · labels show sample roles"
        :option="correlationOption"
        height="346px"
        :footnote="corrFootnote"
        chart-aria-label="Heatmap of pairwise Pearson correlations between the carbon-12 leaf, carbon-13 leaf, pooled QC and blank runs; carbon-12 versus QC is 0.688 and carbon-13 versus QC is 0.634"
      />
      <ChartCard
        class="col-span-7"
        title="Feature detection completeness"
        :subtitle="`Features by number of runs with a detected intensity · ${fmtInt(completenessTotal || metrics.features)} legacy feature rows, 4 runs`"
        :option="completenessOption"
        height="346px"
        :footnote="completenessFootnote"
        chart-aria-label="Bar chart of feature detection completeness: how many legacy features are detected in one, two, three or four of the real runs"
      />
    </div>

    <div class="chart-grid stretch">
      <ChartCard
        class="col-span-7"
        title="Blank / QC intensity ratio"
        subtitle="Distribution across paired features detected in both BK_05 (blank) and QC_01 (pooled QC) · teal = low blank signal, orange = blank at or above QC"
        :option="blankQcOption"
        height="338px"
        :footnote="blankQcFootnote"
        chart-aria-label="Histogram of blank to QC intensity ratios across 1,107 paired features, binned from below 0.05 to at or above 1"
      />

      <section class="limits-card surface-card col-span-5" aria-labelledby="qc-limits-title">
        <header class="limits-head">
          <span class="limits-glyph" aria-hidden="true">
            <PhShieldCheck :size="17" weight="duotone" />
          </span>
          <div class="limits-heading">
            <p class="limits-eyebrow">Scope &amp; limitations</p>
            <h2 id="qc-limits-title">Read these as sample-level diagnostics</h2>
          </div>
          <span class="badge tone-gold limits-badge">No QC gate applied</span>
        </header>
        <ul class="limits-list">
          <li v-for="(line, index) in limitItems" :key="index" class="limit-item">
            <span class="limit-mark" aria-hidden="true">
              <PhWarningCircle v-if="index === 0" :size="15" weight="fill" />
              <PhInfo v-else :size="15" weight="fill" />
            </span>
            <p>{{ line }}</p>
          </li>
        </ul>
        <footer class="limits-foot">
          <span class="limits-chip">
            <PhWarningCircle :size="12" weight="fill" aria-hidden="true" />
            {{ metrics.singleQc === false ? 'QC replicate count not stated' : 'Single pooled QC injection' }}
          </span>
          <span class="limits-chip">
            <PhInfo :size="12" weight="fill" aria-hidden="true" />
            No ISNEG in this legacy export
          </span>
          <span class="limits-chip">
            <PhShieldCheck :size="12" weight="fill" aria-hidden="true" />
            Real values only · no synthetic QC metrics
          </span>
        </footer>
      </section>
    </div>

    <DataTable
      title="Sample QC summary"
      :subtitle="`Per-run detection and intensity summaries · ${sampleTableRows.length} real runs from the 4-run negative-mode subset · no ISNEG`"
      :columns="qcColumns"
      :rows="sampleTableRows"
      row-key="sample"
      :height="214"
      :min-width="900"
      export-name="isometatlas-real-sample-qc"
      :footnote="`Features quantified = non-NA intensity rows out of ${fmtInt(completenessTotal || metrics.features)}; missing % is the complement. Total and median intensity are over detected rows and shown in compact notation (k = 10³, M = 10⁶, B = 10⁹). Roles: BK_05 = blank · QC_01 = pooled QC · soybean-C12-leaf-1 = ¹²C mock · soybean-C13-leaf-1 = ¹³C label. Single QC injection; no pass/fail gate applied.`"
    />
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

.limits-card {
  display: flex;
  flex-direction: column;
  min-width: 0;
  overflow: hidden;
  background: linear-gradient(160deg, #ffffff 0%, var(--surface) 46%, #ffffff 100%);
}

.limits-head {
  display: flex;
  align-items: flex-start;
  gap: 10px;
  padding: 15px 16px 12px;
  border-bottom: 1px solid var(--line);
}

.limits-glyph {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex: none;
  width: 32px;
  height: 32px;
  color: var(--teal-deep);
  background: linear-gradient(160deg, #ffffff 0%, var(--teal-soft) 100%);
  border: 1px solid rgba(37, 99, 235, 0.18);
  border-radius: 9px;
}

.limits-heading {
  flex: 1 1 auto;
  min-width: 0;
}

.limits-eyebrow {
  color: var(--teal-deep);
  font-size: 8.6px;
  font-weight: 740;
  letter-spacing: 0.095em;
  line-height: 1.4;
  text-transform: uppercase;
}

.limits-heading h2 {
  margin-top: 2px;
  color: var(--ink-strong);
  font-size: 14.5px;
  font-weight: 730;
  letter-spacing: -0.018em;
  line-height: 1.34;
}

.limits-badge {
  flex: none;
  margin-top: 2px;
}

.limits-list {
  display: flex;
  flex-direction: column;
  gap: 11px;
  flex: 1 1 auto;
  padding: 13px 16px 12px;
  margin: 0;
  list-style: none;
}

.limit-item {
  display: flex;
  align-items: flex-start;
  gap: 8px;
}

.limit-mark {
  display: inline-flex;
  flex: none;
  margin-top: 1px;
  color: var(--gold);
}

.limit-item:not(:first-child) .limit-mark {
  color: var(--teal);
}

.limit-item p {
  color: var(--ink-soft);
  font-size: 11.5px;
  line-height: 1.58;
  overflow-wrap: anywhere;
}

.limits-foot {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  padding: 10px 16px 12px;
  border-top: 1px solid var(--line);
  background: linear-gradient(180deg, rgba(241, 245, 249, 0.25), rgba(241, 245, 249, 0.66));
}

.limits-chip {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 3px 7px;
  color: var(--ink-soft);
  background: var(--surface);
  border: 1px solid var(--line);
  border-radius: var(--radius-pill);
  font-size: 9.5px;
  font-weight: 600;
  line-height: 1.45;
  white-space: nowrap;
}

.limits-chip svg {
  flex: none;
  color: var(--teal);
}

.limits-chip:first-child svg {
  color: var(--gold);
}

@media (max-width: 1260px) {
  .limits-card {
    min-height: 0;
  }
}

@media (max-width: 560px) {
  .limits-head {
    flex-wrap: wrap;
    padding: 13px 14px 10px;
  }

  .limits-badge {
    order: 3;
    margin-left: 42px;
  }

  .limits-list {
    padding: 11px 14px 10px;
  }

  .limits-foot {
    padding: 9px 14px 10px;
  }

  .limits-chip {
    white-space: normal;
  }
}
</style>
