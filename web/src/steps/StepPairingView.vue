<script setup>
import { computed } from 'vue'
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
  legend,
  lineGradient,
  tooltip,
  valueAxis,
} from '../charts/theme'
import { fmtInt, fmtNum, fmtSigned } from '../utils/format'

const data = computed(() => workspace.results.pairing || {})
const metrics = computed(() => data.value.metrics || {})
const selected = computed(() => data.value.selected || {})
const scatter = computed(() => data.value.scatter || [])
const incorporation = computed(() => data.value.incorporation || [])
const rows = computed(() => data.value.table || [])
const fragments = computed(() => [...(selected.value.fragments || [])].sort((a, b) => a.lightMz - b.lightMz))
const eic = computed(() => selected.value.eic || { rt: [], light: [], heavy: [] })
const isSelected = (pairId) => pairId && pairId === selected.value.pairId

function apex(rt, intensity) {
  if (!rt?.length || !intensity?.length) return { rt: null, value: 0 }
  let index = 0
  for (let i = 1; i < intensity.length; i += 1) if (intensity[i] > intensity[index]) index = i
  return { rt: rt[index], value: intensity[index] }
}
const lightApex = computed(() => apex(eic.value.rt, eic.value.light))
const heavyApex = computed(() => apex(eic.value.rt, eic.value.heavy))
const sub = (value) => String(value ?? '').split('').map((digit) => '₀₁₂₃₄₅₆₇₈₉'[Number(digit)] ?? digit).join('')
const selectedPairLabel = computed(() => selected.value.pairId || 'P-0142')
const selectedLabelFormula = computed(() => `¹³C${sub(selected.value.n13C ?? 12)}`)

const metricCards = computed(() => [
  {
    label: 'Candidate pairs',
    value: fmtInt(metrics.value.candidatePairs ?? 1842),
    unit: 'pairs',
    icon: 'pair',
    tone: 'teal',
    caption: 'post-QC features · mass, RT & enrichment gates',
  },
  {
    label: 'High-confidence pairs',
    value: fmtInt(metrics.value.highConfidence ?? 1106),
    unit: 'pairs',
    icon: 'sparkle',
    tone: 'orange',
    trend: `${fmtNum(((metrics.value.highConfidence ?? 1106) / (metrics.value.candidatePairs ?? 1842)) * 100, 0)}%`,
    trendTone: 'teal',
    caption: 'supported by mass shift, co-elution and MS2 mirror',
  },
  {
    label: 'MS2-supported',
    value: fmtNum(metrics.value.ms2SupportedPct ?? 71.8, 1),
    unit: '%',
    icon: 'target',
    tone: 'violet',
    caption: 'candidates with a matched fragment mirror',
  },
  {
    label: 'Median cosine',
    value: fmtNum(metrics.value.medianCosine ?? 0.91, 2),
    icon: 'waveform',
    tone: 'gold',
    caption: `median apex ΔRT ${fmtNum(metrics.value.medianRtDelta ?? 0.7, 1)} s · MS2 gate ≥ 0.85`,
  },
])

const eicOption = computed(() => {
  const rt = eic.value.rt || []
  const light = eic.value.light || []
  const heavy = eic.value.heavy || []
  const lightColor = chartColors.teal
  const heavyColor = chartColors.orange
  return {
    animation: true,
    animationDuration: 1000,
    animationEasing: 'cubicOut',
    tooltip: tooltip({
      trigger: 'axis',
      formatter: (params) => {
        const index = params[0]?.dataIndex
        if (index == null) return ''
        return `<div style="font-weight:700;margin-bottom:4px">RT ${fmtNum(rt[index], 2)} s</div>
          <div style="font-family:${fontMono};font-size:10.5px;line-height:1.75;color:#e2e8f0">
          ${params.map((p) => `${p.marker} ${p.seriesName}: ${fmtInt(p.value)}`).join('<br/>')}
          </div>`
      },
    }),
    legend: legend({
      top: 0,
      right: 0,
      itemGap: 14,
      textStyle: { color: chartTheme.inkSoft, fontSize: 10.5, fontFamily: fontSans },
    }),
    grid: baseGrid({ left: 8, right: 42, top: 34, bottom: 42 }),
    xAxis: valueAxis({
      scale: true,
      axisLabel: { color: chartTheme.muted, fontSize: 9.5, fontFamily: fontMono, formatter: (value) => `${fmtNum(value, 0)} s` },
    }),
    yAxis: valueAxis({
      min: 0,
      axisLabel: { color: chartTheme.muted, fontSize: 9.5, fontFamily: fontMono, formatter: (value) => fmtCompactInt(value) },
    }),
    dataZoom: axisZoom({ x: true, y: true }),
    series: [
      {
        name: '¹²C light',
        type: 'line',
        smooth: 0.35,
        showSymbol: false,
        symbol: 'circle',
        symbolSize: 6,
        lineStyle: { color: lightColor, width: 2.6, shadowBlur: 12, shadowColor: hexToRgba(lightColor, 0.25) },
        itemStyle: { color: lightColor },
        areaStyle: { color: lineGradient(lightColor, 0.19, 0) },
        emphasis: { focus: 'series' },
        data: rt.map((value, index) => [value, Number(light[index] || 0)]),
        animationDuration: 1050,
        animationEasing: 'cubicOut',
      },
      {
        name: '¹³C heavy',
        type: 'line',
        smooth: 0.35,
        showSymbol: false,
        symbol: 'circle',
        symbolSize: 6,
        lineStyle: { color: heavyColor, width: 2.3, shadowBlur: 10, shadowColor: hexToRgba(heavyColor, 0.22) },
        itemStyle: { color: heavyColor },
        areaStyle: { color: lineGradient(heavyColor, 0.12, 0) },
        emphasis: { focus: 'series' },
        data: rt.map((value, index) => [value, Number(heavy[index] || 0)]),
        animationDuration: 1050,
        animationEasing: 'cubicOut',
      },
    ],
  }
})

function fmtCompactInt(value) {
  const number = Number(value)
  if (!Number.isFinite(number)) return '0'
  if (Math.abs(number) >= 1_000_000) return `${(number / 1_000_000).toFixed(1)}M`
  if (Math.abs(number) >= 10_000) return `${(number / 1_000).toFixed(0)}k`
  if (Math.abs(number) >= 1_000) return `${(number / 1_000).toFixed(1)}k`
  return String(Math.round(number))
}

const mirrorOption = computed(() => {
  const items = fragments.value
  const maxIntensity = Math.max(100, ...items.flatMap((f) => [Number(f.lightInt) || 0, Number(f.heavyInt) || 0]))
  return {
    animation: true,
    animationDuration: 900,
    animationEasing: 'cubicOut',
    tooltip: tooltip({
      trigger: 'item',
      formatter: (params) => {
        const item = params.data?.fragment
        if (!item) return ''
        return `<div style="font-weight:700;margin-bottom:4px">${params.marker} ${params.seriesName}</div>
          <div style="font-family:${fontMono};font-size:10.5px;line-height:1.75;color:#e2e8f0">
          light m/z ${fmtNum(item.lightMz, 4)} · ${fmtNum(item.lightInt, 1)}%<br/>
          heavy m/z ${fmtNum(item.heavyMz, 4)} · ${fmtNum(item.heavyInt, 1)}%<br/>
          ${item.carbons} ¹³C · ${item.matched ? 'mirror matched' : 'unmatched'}
          </div>`
      },
    }),
    legend: legend({
      top: 0,
      right: 0,
      itemGap: 12,
      textStyle: { color: chartTheme.inkSoft, fontSize: 10, fontFamily: fontSans },
    }),
    grid: baseGrid({ left: 8, right: 42, top: 34, bottom: 42 }),
    xAxis: valueAxis({
      scale: true,
      axisLabel: { color: chartTheme.muted, fontSize: 9.2, fontFamily: fontMono, formatter: (value) => fmtNum(value, 0) },
    }),
    yAxis: valueAxis({
      min: -100,
      max: 100,
      interval: 20,
      axisLabel: {
        color: chartTheme.muted,
        fontSize: 9.2,
        fontFamily: fontMono,
        formatter: (value) => `${Math.abs(value)}%`,
      },
    }),
    dataZoom: axisZoom({ x: true, y: true }),
    series: [
      {
        name: '¹²C light fragments',
        type: 'bar',
        barWidth: 3.5,
        barMinHeight: 1,
        itemStyle: { color: chartColors.teal, borderRadius: [2, 2, 0, 0] },
        emphasis: { itemStyle: { color: chartColors.tealDeep } },
        data: items.map((fragment) => ({ value: [fragment.lightMz, fragment.lightInt], fragment })),
        animationDuration: 850,
        animationEasing: 'cubicOut',
      },
      {
        name: '¹³C heavy fragments',
        type: 'bar',
        barWidth: 3.5,
        barMinHeight: 1,
        itemStyle: { color: chartColors.orange, borderRadius: [0, 0, 2, 2] },
        emphasis: { itemStyle: { color: chartColors.orangeDeep || '#d97706' } },
        data: items.map((fragment) => ({ value: [fragment.heavyMz, -Number(fragment.heavyInt)], fragment })),
        animationDuration: 850,
        animationEasing: 'cubicOut',
        animationDelay: 80,
      },
    ],
  }
})

const scatterGates = computed(() => {
  const points = scatter.value
  const high = points.filter((p) => p.evidence === 'High confidence')
  const maxHighRt = high.length ? Math.max(...high.map((p) => p.rtDelta)) : 1.8
  return { rt: Math.max(1, Math.ceil(maxHighRt * 10) / 10), cosine: 0.85 }
})

const scatterOption = computed(() => {
  const points = scatter.value
  const classes = ['High confidence', 'Medium confidence', 'Weak evidence']
  const colors = {
    'High confidence': chartColors.teal,
    'Medium confidence': chartColors.golden,
    'Weak evidence': chartColors.rose,
  }
  const series = classes
    .map((evidence) => ({
      name: evidence.replace(' confidence', '').replace(' evidence', ''),
      type: 'scatter',
      symbol: 'circle',
      symbolSize: (value) => (isSelected(value?.[2]) ? 12 : 6 + Math.min(5, (Number(value?.[3]) || 1) * 0.38)),
      itemStyle: {
        color: hexToRgba(colors[evidence], 0.78),
        borderColor: chartTheme.surface,
        borderWidth: 1.2,
      },
      emphasis: { scale: 1.4, focus: 'series' },
      data: points
        .filter((point) => point.evidence === evidence)
        .map((point) => ({ name: point.pairId, value: [point.rtDelta, point.cosine, point.pairId, point.n13C], point })),
      animationDuration: 850,
      animationEasing: 'cubicOut',
    }))
    .filter((item) => item.data.length)
  const highlighted = points.find((point) => point.selected || isSelected(point.pairId))
  if (highlighted) {
    series.push({
      name: 'Selected pair',
      type: 'scatter',
      symbol: 'circle',
      symbolSize: 19,
      silent: true,
      z: 10,
      itemStyle: {
        color: 'rgba(255, 255, 255, 0)',
        borderColor: chartColors.orange,
        borderWidth: 2,
        shadowBlur: 14,
        shadowColor: 'rgba(217, 119, 6, .4)',
      },
      label: {
        show: true,
        position: 'top',
        distance: 7,
        formatter: `${highlighted.pairId} · ${selected.value.name || 'candidate'}`,
        color: '#b45309',
        fontFamily: fontMono,
        fontSize: 9,
        backgroundColor: 'rgba(255, 255, 255, .92)',
        borderRadius: 5,
        padding: [3, 5],
      },
      data: [{ name: highlighted.pairId, value: [highlighted.rtDelta, highlighted.cosine, highlighted.pairId, highlighted.n13C], point: highlighted }],
      animationDuration: 850,
    })
  }
  return {
    animation: true,
    animationDuration: 900,
    animationEasing: 'cubicOut',
    color: classes.map((evidence) => colors[evidence]),
    tooltip: tooltip({
      trigger: 'item',
      formatter: (params) => {
        const point = params.data?.point
        if (!point) return ''
        return `<div style="font-weight:700;margin-bottom:4px">${params.marker} ${point.pairId}${point.selected ? ' · selected' : ''}</div>
          <div style="font-family:${fontMono};font-size:10.5px;line-height:1.75;color:#e2e8f0">
          ${point.evidence}<br/>
          ΔRT ${fmtNum(point.rtDelta, 2)} s · cosine ${fmtNum(point.cosine, 2)} · ${point.n13C} ¹³C<br/>
          mass error ${fmtSigned(point.ppm, 1)} ppm
          </div>`
      },
    }),
    legend: legend({
      top: 0,
      right: 0,
      itemGap: 11,
      textStyle: { color: chartTheme.inkSoft, fontSize: 10, fontFamily: fontSans },
    }),
    grid: baseGrid({ left: 8, right: 42, top: 34, bottom: 42 }),
    xAxis: valueAxis({
      scale: true,
      axisLabel: { color: chartTheme.muted, fontSize: 9.5, fontFamily: fontMono, formatter: (value) => `${fmtNum(value, 1)} s` },
    }),
    yAxis: valueAxis({
      scale: true,
      axisLabel: { color: chartTheme.muted, fontSize: 9.5, fontFamily: fontMono, formatter: (value) => fmtNum(value, 2) },
    }),
    dataZoom: axisZoom({ x: true, y: true }),
    series: series.map((entry, index) => {
      if (index !== 0) return entry
      return {
        ...entry,
        markLine: {
          silent: true,
          symbol: 'none',
          lineStyle: { color: 'rgba(37, 74, 140, .45)', type: 'dashed', width: 1 },
          label: {
            show: true,
            position: 'insideEndTop',
            rotate: 0,
            distance: 4,
            color: '#3b82f6',
            fontFamily: fontSans,
            fontSize: 8.5,
            backgroundColor: 'rgba(255, 255, 255, .86)',
            padding: [2, 3],
          },
          data: [
            { xAxis: scatterGates.value.rt, label: { formatter: `high-conf RT ≤ ${fmtNum(scatterGates.value.rt, 1)} s` } },
            { yAxis: scatterGates.value.cosine, label: { formatter: 'cosine ≥ 0.85' } },
          ],
        },
      }
    }),
  }
})

const incorporationOption = computed(() => {
  const rows = [...incorporation.value].sort((a, b) => Number(a.n13C) - Number(b.n13C))
  const total = (row) => Number(row.high || 0) + Number(row.medium || 0) + Number(row.weak || 0)
  return {
    animation: true,
    animationDuration: 900,
    animationEasing: 'cubicOut',
    tooltip: tooltip({
      trigger: 'axis',
      axisPointer: { type: 'shadow', shadowStyle: { color: 'rgba(15, 27, 51, .035)' } },
      formatter: (params) => {
        const index = params[0]?.dataIndex
        const row = rows[index]
        if (!row) return ''
        return `<div style="font-weight:700;margin-bottom:4px">¹³C${row.n13C} incorporation · ${fmtInt(total(row))} pairs</div>
          <div style="font-family:${fontMono};font-size:10.5px;line-height:1.75;color:#e2e8f0">${params.map((p) => `${p.marker} ${p.seriesName}: ${fmtInt(p.value)}`).join('<br/>')}</div>`
      },
    }),
    legend: legend({
      top: 0,
      right: 0,
      itemGap: 12,
      textStyle: { color: chartTheme.inkSoft, fontSize: 10, fontFamily: fontSans },
    }),
    grid: baseGrid({ left: 8, right: 18, top: 34, bottom: 42 }),
    xAxis: categoryAxis({
      data: rows.map((row) => `${row.n13C}`),
      name: '¹³C',
      nameGap: 7,
      nameTextStyle: { color: chartTheme.faint, fontSize: 8.5, padding: [0, 0, 0, -10] },
      axisLabel: { color: chartTheme.muted, fontFamily: fontMono, fontSize: 9.2, margin: 9 },
    }),
    yAxis: valueAxis({
      axisLabel: { color: chartTheme.muted, fontSize: 9.2, fontFamily: fontMono, formatter: (value) => fmtInt(value) },
    }),
    dataZoom: axisZoom({ x: true, y: true }),
    series: [
      {
        name: 'High confidence',
        type: 'bar',
        stack: 'pairs',
        barMaxWidth: 25,
        itemStyle: { color: chartColors.teal, borderRadius: [0, 0, 2, 2] },
        emphasis: { focus: 'series' },
        data: rows.map((row) => Number(row.high || 0)),
        animationDelay: (index) => index * 40,
      },
      {
        name: 'Medium confidence',
        type: 'bar',
        stack: 'pairs',
        barMaxWidth: 25,
        itemStyle: { color: chartColors.golden },
        emphasis: { focus: 'series' },
        data: rows.map((row) => Number(row.medium || 0)),
      },
      {
        name: 'Weak evidence',
        type: 'bar',
        stack: 'pairs',
        barMaxWidth: 25,
        itemStyle: { color: chartColors.rose, borderRadius: [5, 5, 0, 0] },
        emphasis: { focus: 'series' },
        data: rows.map((row) => Number(row.weak || 0)),
      },
    ],
  }
})

const incorporationPeak = computed(() => {
  const rows = incorporation.value
  if (!rows.length) return null
  return rows.reduce((best, row) => {
    const total = Number(row.high || 0) + Number(row.medium || 0) + Number(row.weak || 0)
    return !best || total > best.total ? { ...row, total } : best
  }, null)
})

const pairingColumns = [
  { key: 'rank', label: '#', width: 42, align: 'right', sortType: 'number' },
  { key: 'pairId', label: 'Pair', width: 80, mono: true },
  { key: 'lightFeature', label: 'Light feature', width: 104, mono: true },
  { key: 'heavyFeature', label: 'Heavy feature', width: 104, mono: true },
  { key: 'formula', label: 'Neutral formula', width: 118, mono: true },
  { key: 'lightMz', label: 'Light m/z', width: 96, align: 'right', mono: true, sortType: 'number', format: (value) => fmtNum(value, 4) },
  { key: 'heavyMz', label: 'Heavy m/z', width: 96, align: 'right', mono: true, sortType: 'number', format: (value) => fmtNum(value, 4) },
  { key: 'n13C', label: '¹³C', width: 48, align: 'right', sortType: 'number' },
  { key: 'rtLight', label: 'RT (s)', width: 76, align: 'right', mono: true, sortType: 'number', format: (value) => fmtNum(value, 2) },
  { key: 'rtDelta', label: 'ΔRT (s)', width: 78, align: 'right', mono: true, sortType: 'number', format: (value) => fmtNum(value, 2) },
  { key: 'ppm', label: 'Δppm', width: 68, align: 'right', mono: true, sortType: 'number', format: (value) => fmtSigned(value, 1) },
  { key: 'cosine', label: 'Cosine', width: 76, align: 'right', mono: true, sortType: 'number', format: (value) => fmtNum(value, 2) },
  {
    key: 'evidence',
    label: 'Evidence class',
    width: 148,
    badge: true,
    badgeTone: { 'High confidence': 'teal', 'Medium confidence': 'gold', 'Weak evidence': 'rose' },
  },
]
</script>

<template>
  <div class="stage-stack">
    <MetricStrip :items="metricCards" label="Light–heavy pairing summary" />

    <div class="chart-grid">
      <ChartCard
        class="col-span-7"
        :title="`Light–heavy co-elution · ${selected.name || 'selected pair'}`"
        :subtitle="`${selectedPairLabel} · ${selected.formula || ''} · ¹²C vs ${selectedLabelFormula} · EIC around RT ${fmtNum(selected.rtLight, 2)} s`"
        :option="eicOption"
        height="354px"
        :footnote="`Light apex ${fmtNum(lightApex.rt, 2)} s vs heavy apex ${fmtNum(heavyApex.rt, 2)} s → ΔRT ${fmtNum(selected.rtDelta, 2)} s; mass error ${fmtNum(selected.massErrorPpm, 1)} ppm.`"
        chart-aria-label="Extracted ion chromatogram overlay of the carbon-12 light and carbon-13 heavy sucrose features co-eluting around 214.6 seconds"
      />
      <ChartCard
        class="col-span-5"
        :title="`MS2 mirror · ${selectedLabelFormula}`"
        :subtitle="`${selected.name || 'Selected pair'} · light (↑) vs heavy (↓) fragments · ${fragments.filter((f) => f.matched).length} / ${fragments.length} pairs matched`"
        :option="mirrorOption"
        height="354px"
        :footnote="`Every matched fragment carries the expected ¹³C shift; spectral cosine ${fmtNum(selected.cosine, 2)} supports the pairing.`"
        chart-aria-label="Mirrored bar spectrum comparing light carbon-12 fragments above the axis with heavy carbon-13 fragments below the axis"
      />
    </div>

    <div class="chart-grid">
      <ChartCard
        class="col-span-7"
        title="Co-elution vs spectral support"
        subtitle="Each point is a candidate pair · colour = evidence class · circle size = ¹³C label count"
        :option="scatterOption"
        height="346px"
        :footnote="`Selected ${selectedPairLabel} sits at ΔRT ${fmtNum(selected.rtDelta, 2)} s and cosine ${fmtNum(selected.cosine, 2)}. Gate lines show the high-confidence RT and MS2 thresholds.`"
        chart-aria-label="Scatter plot of candidate pairs by retention-time difference and MS2 cosine similarity, coloured by evidence class, with the selected sucrose pair highlighted"
      />
      <ChartCard
        class="col-span-5"
        title="¹³C incorporation profile"
        subtitle="Candidate pairs by number of incorporated ¹³C atoms and evidence class"
        :option="incorporationOption"
        height="346px"
        :footnote="incorporationPeak ? `The candidate set peaks at ¹³C${incorporationPeak.n13C} with ${fmtInt(incorporationPeak.total)} pairs — consistent with the uniform-label design.` : ''"
        chart-aria-label="Stacked bar chart of candidate pair counts for each number of incorporated carbon-13 atoms, split by evidence class"
      />
    </div>

    <DataTable
      title="Ranked light–heavy pairs"
      subtitle="Top 20 candidates by composite evidence score · 1,842 candidate pairs in total"
      :columns="pairingColumns"
      :rows="rows"
      row-key="pairId"
      :highlight-key="selected.pairId || 'P-0142'"
      :height="396"
      :min-width="1290"
      export-name="isometatlas-light-heavy-pairs"
      :initial-sort="{ key: 'rank', direction: 'asc' }"
      :footnote="`${selectedPairLabel} (${selected.name || 'sucrose'}) is highlighted; the same pair seeds component C-019 in the feature network.`"
    />
  </div>
</template>
