<script setup>
import { computed } from 'vue'
import {
  PhCheckCircle,
  PhShieldCheck,
  PhWarningCircle,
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
  legend,
  tooltip,
  valueAxis,
} from '../charts/theme'
import { GROUP_COLORS, GROUP_LABELS, GROUP_ORDER } from '../charts/groups'
import { fmtInt, fmtNum, fmtSigned } from '../utils/format'

const data = computed(() => workspace.results.qc || {})
const metrics = computed(() => data.value.metrics || {})
const pca = computed(() => data.value.pca || { points: [] })
const pcaPoints = computed(() => pca.value.points || [])
const correlation = computed(() => data.value.correlation || { samples: [], values: [] })
const cvBins = computed(() => data.value.cvBins || [])
const drift = computed(() => data.value.drift || [])
const criteria = computed(() => data.value.criteria || [])
const rows = computed(() => data.value.table || [])
const peakMetrics = computed(() => workspace.results.peak?.metrics || {})
const outlierSamples = computed(() => pcaPoints.value.filter((point) => point.outlier).map((point) => point.sample))

const passingFeatures = computed(() =>
  Math.round((peakMetrics.value.features || 31482) * ((metrics.value.featuresPassingPct || 88.6) / 100)),
)

const metricCards = computed(() => [
  {
    label: 'QC–QC correlation',
    value: fmtNum(metrics.value.qcCorrelation ?? 0.982, 3),
    unit: 'median r',
    icon: 'shield',
    tone: 'teal',
    trend: 'Pass',
    trendTone: 'good',
    caption: '7 pooled QC injections · gate ≥ 0.90',
  },
  {
    label: 'Median QC CV',
    value: fmtNum(metrics.value.medianCv ?? 11.8, 1),
    unit: '%',
    icon: 'pulse',
    tone: 'orange',
    trend: 'Pass',
    trendTone: 'good',
    caption: 'feature CV across pooled QC · gate ≤ 20%',
  },
  {
    label: 'Features passing QC',
    value: fmtNum(metrics.value.featuresPassingPct ?? 88.6, 1),
    unit: '%',
    icon: 'target',
    tone: 'teal',
    caption: `${fmtInt(passingFeatures.value)} of ${fmtInt(peakMetrics.value.features || 31482)} features move forward`,
  },
  {
    label: 'Outlier samples',
    value: metrics.value.outlierCount ?? outlierSamples.value.length,
    unit: 'flagged',
    icon: 'users',
    tone: 'gold',
    trend: 'Review',
    trendTone: 'warn',
    caption: outlierSamples.value.length ? `${outlierSamples.value.join(' · ')} flagged by the outlier gate` : 'no sample crosses the outlier gate',
  },
])

const pcaOption = computed(() => {
  const points = pcaPoints.value
  const groups = GROUP_ORDER.filter((group) => points.some((point) => point.group === group))
  const symbols = { C12: 'circle', C13: 'diamond', QC: 'roundRect', Blank: 'triangle', IS: 'pin' }
  const series = groups.map((group) => ({
    name: GROUP_LABELS[group],
    type: 'scatter',
    symbol: symbols[group] || 'circle',
    symbolSize: group === 'QC' ? 11 : group === 'IS' ? 14 : 10,
    itemStyle: {
      color: GROUP_COLORS[group],
      opacity: 0.9,
      borderColor: chartTheme.surface,
      borderWidth: 1.5,
      shadowBlur: 9,
      shadowColor: hexToRgba(GROUP_COLORS[group], 0.28),
    },
    emphasis: { scale: 1.35, focus: 'series' },
    data: points
      .filter((point) => point.group === group)
      .map((point) => ({ name: point.sample, value: [point.x, point.y], point })),
    animationDuration: 850,
    animationEasing: 'cubicOut',
  }))
  const outliers = points.filter((point) => point.outlier)
  if (outliers.length) {
    series.push({
      name: 'Flagged sample',
      type: 'scatter',
      symbol: 'circle',
      symbolSize: 22,
      silent: true,
      z: 9,
      itemStyle: { color: 'rgba(255, 255, 255, 0)', borderColor: chartColors.orange, borderWidth: 2, shadowBlur: 12, shadowColor: 'rgba(217, 119, 6, .35)' },
      label: {
        show: true,
        position: 'right',
        distance: 7,
        formatter: (params) => params.data?.name || '',
        color: '#b45309',
        fontFamily: fontMono,
        fontSize: 9.5,
        backgroundColor: 'rgba(255, 255, 255, .9)',
        borderRadius: 5,
        padding: [3, 5],
      },
      data: outliers.map((point) => ({ name: point.sample, value: [point.x, point.y], point })),
      animationDuration: 850,
    })
  }
  return {
    animation: true,
    animationDuration: 900,
    animationEasing: 'cubicOut',
    color: groups.map((group) => GROUP_COLORS[group]),
    tooltip: tooltip({
      trigger: 'item',
      formatter: (params) => {
        const point = params.data?.point
        if (!point) return ''
        return `<div style="font-weight:700;margin-bottom:4px">${params.marker} ${point.sample}${point.outlier ? ' · flagged' : ''}</div>
          <div style="font-family:${fontMono};font-size:10.5px;line-height:1.75;color:#e2e8f0">
          ${GROUP_LABELS[point.group] || point.group} · ${point.tissue}${point.replicate ? ' · rep ' + point.replicate : ''}<br/>
          PC1 ${fmtNum(point.x, 2)} · PC2 ${fmtNum(point.y, 2)}
          </div>`
      },
    }),
    legend: legend({
      top: 0,
      right: 0,
      itemGap: 11,
      textStyle: { color: chartTheme.inkSoft, fontSize: 10, fontFamily: fontSans },
    }),
    grid: baseGrid({ left: 8, right: 42, top: 36, bottom: 42 }),
    xAxis: valueAxis({
      scale: true,
      axisLabel: { color: chartTheme.muted, fontSize: 9.5, fontFamily: fontMono },
    }),
    yAxis: valueAxis({
      scale: true,
      axisLabel: { color: chartTheme.muted, fontSize: 9.5, fontFamily: fontMono },
    }),
    dataZoom: axisZoom({ x: true, y: true }),
    series,
  }
})

const correlationOption = computed(() => {
  const samples = correlation.value.samples || []
  const values = correlation.value.values || []
  const all = values.flat().map(Number).filter(Number.isFinite)
  const min = all.length ? Math.min(...all) : 0.95
  const flow = Math.floor(min * 100) / 100
  const heatData = []
  for (let yi = 0; yi < samples.length; yi += 1) {
    for (let xi = 0; xi < samples.length; xi += 1) {
      heatData.push([xi, yi, Number(values[yi]?.[xi] ?? 0)])
    }
  }
  return {
    animation: true,
    animationDuration: 900,
    animationEasing: 'cubicOut',
    tooltip: tooltip({
      trigger: 'item',
      formatter: (params) => {
        const [xi, yi, value] = params.value
        return `<div style="font-weight:700;margin-bottom:3px">${samples[xi]} × ${samples[yi]}</div>
          <div style="font-family:${fontMono};font-size:11px;color:#e2e8f0">Pearson r = ${fmtNum(value, 3)}</div>`
      },
    }),
    visualMap: {
      min: flow,
      max: 1,
      calculable: false,
      orient: 'horizontal',
      left: 'center',
      top: 2,
      itemWidth: 9,
      itemHeight: 82,
      text: ['1.000', flow.toFixed(3)],
      textGap: 5,
      textStyle: { color: chartTheme.muted, fontFamily: fontMono, fontSize: 8 },
      inRange: { color: ['#f1f5f9', '#f1f5f9', '#93c5fd', '#60a5fa', '#3b82f6'] },
      borderColor: 'transparent',
    },
    grid: baseGrid({ left: 6, right: 42, top: 44, bottom: 42 }),
    xAxis: categoryAxis({
      type: 'category',
      data: samples,
      axisLine: { show: false },
      axisLabel: { color: chartTheme.muted, fontFamily: fontMono, fontSize: 8.8, margin: 8, interval: 0 },
      splitArea: { show: false },
    }),
    yAxis: categoryAxis({
      type: 'category',
      data: samples,
      inverse: true,
      axisLine: { show: false },
      axisLabel: { color: chartTheme.muted, fontFamily: fontMono, fontSize: 8.8, margin: 8, interval: 0 },
      splitArea: { show: false },
    }),
    dataZoom: axisZoom({ x: true, y: true, yStart: 0, yEnd: 100 }),
    series: [
      {
        name: 'QC correlation',
        type: 'heatmap',
        data: heatData,
        label: {
          show: true,
          formatter: (params) => fmtNum(params.value?.[2], 3),
          color: '#102143',
          fontFamily: fontMono,
          fontSize: 8.6,
          fontWeight: 500,
        },
        itemStyle: {
          borderColor: chartTheme.surface,
          borderWidth: 2,
          borderRadius: 4,
        },
        emphasis: {
          itemStyle: { borderColor: chartColors.orange, borderWidth: 2, shadowBlur: 12, shadowColor: 'rgba(217, 119, 6, .35)' },
        },
        animationDuration: 800,
      },
    ],
  }
})

const cvOption = computed(() => {
  const bins = cvBins.value
  return {
    animation: true,
    animationDuration: 900,
    animationEasing: 'cubicOut',
    tooltip: tooltip({
      trigger: 'axis',
      axisPointer: { type: 'shadow', shadowStyle: { color: 'rgba(15, 27, 51, .035)' } },
      formatter: (params) => {
        const index = params[0]?.dataIndex
        const row = bins[index]
        if (!row) return ''
        return `<div style="font-weight:700;margin-bottom:4px">CV ${row.bin}%</div>
          <div style="font-family:${fontMono};font-size:10.5px;line-height:1.75;color:#e2e8f0">${params.map((p) => `${p.marker} ${p.seriesName}: ${fmtNum(p.value, 1)}%`).join('<br/>')}</div>`
      },
    }),
    legend: legend({
      top: 0,
      right: 0,
      itemGap: 14,
      textStyle: { color: chartTheme.inkSoft, fontSize: 10, fontFamily: fontSans },
    }),
    grid: baseGrid({ left: 8, right: 22, top: 34, bottom: 42 }),
    xAxis: categoryAxis({
      data: bins.map((bin) => bin.bin),
      axisLabel: { color: chartTheme.muted, fontFamily: fontMono, fontSize: 9.5, margin: 10 },
    }),
    yAxis: valueAxis({
      axisLabel: { color: chartTheme.muted, fontSize: 9.5, fontFamily: fontMono, formatter: (value) => `${value}%` },
    }),
    dataZoom: axisZoom({ x: true, y: true }),
    series: [
      {
        name: 'Pooled QC',
        type: 'bar',
        barMaxWidth: 17,
        barGap: '18%',
        itemStyle: { color: chartColors.navy, borderRadius: [5, 5, 2, 2] },
        emphasis: { focus: 'series' },
        label: { show: true, position: 'top', color: chartTheme.inkSoft, fontFamily: fontMono, fontSize: 8, formatter: (p) => (p.value >= 6 ? `${fmtNum(p.value, 0)}%` : '') },
        data: bins.map((bin) => Number(bin.qc)),
      },
      {
        name: 'Biological',
        type: 'bar',
        barMaxWidth: 17,
        itemStyle: { color: chartColors.orange, borderRadius: [5, 5, 2, 2] },
        emphasis: { focus: 'series' },
        data: bins.map((bin) => Number(bin.bio)),
      },
    ],
  }
})

const driftOption = computed(() => {
  const points = [...drift.value].sort((a, b) => a.injection - b.injection)
  const first = points[0] || { lower: 0.9, upper: 1.1 }
  const lower = Number(first.lower ?? 0.9)
  const upper = Number(first.upper ?? 1.1)
  return {
    animation: true,
    animationDuration: 950,
    animationEasing: 'cubicOut',
    tooltip: tooltip({
      trigger: 'axis',
      formatter: (params) => {
        const index = params[0]?.dataIndex
        const point = points[index]
        if (!point) return ''
        return `<div style="font-weight:700;margin-bottom:4px">${point.sample} · injection ${point.injection}</div>
          <div style="font-family:${fontMono};font-size:10.5px;line-height:1.75;color:#e2e8f0">normalised QC signal ${fmtNum(point.value, 3)}<br/>band ${fmtNum(lower, 2)} – ${fmtNum(upper, 2)}</div>`
      },
    }),
    grid: baseGrid({ left: 8, right: 20, top: 26, bottom: 42 }),
    xAxis: valueAxis({
      min: 0,
      max: 30,
      interval: 5,
      axisLabel: { color: chartTheme.muted, fontSize: 9.5, fontFamily: fontMono, formatter: (value) => `${value}` },
    }),
    yAxis: valueAxis({
      min: 0.8,
      max: 1.2,
      interval: 0.05,
      axisLabel: { color: chartTheme.muted, fontSize: 9.5, fontFamily: fontMono, formatter: (value) => `${Math.round(value * 100)}%` },
    }),
    dataZoom: axisZoom({ x: true, y: true }),
    series: [
      {
        name: 'QC normalised signal',
        type: 'line',
        smooth: 0.2,
        symbol: 'circle',
        symbolSize: 8,
        showSymbol: true,
        lineStyle: { color: chartColors.teal, width: 2.3, shadowBlur: 10, shadowColor: 'rgba(37, 99, 235, .22)' },
        itemStyle: { color: chartColors.teal, borderColor: chartTheme.surface, borderWidth: 2 },
        areaStyle: {
          color: {
            type: 'linear',
            x: 0,
            y: 0,
            x2: 0,
            y2: 1,
            colorStops: [
              { offset: 0, color: hexToRgba(chartColors.teal, 0.16) },
              { offset: 1, color: hexToRgba(chartColors.teal, 0) },
            ],
          },
        },
        data: points.map((point) => [point.injection, point.value]),
        markArea: {
          silent: true,
          itemStyle: { color: 'rgba(37, 99, 235, 0.065)' },
          label: {
            show: true,
            position: 'insideTopRight',
            formatter: '±10% drift band',
            color: '#3b82f6',
            fontSize: 8.5,
            fontFamily: fontSans,
            padding: [2, 4],
          },
          data: [[{ yAxis: lower }, { yAxis: upper }]],
        },
        markLine: {
          silent: true,
          symbol: 'none',
          lineStyle: { color: chartColors.slate, type: 'dashed', width: 1, opacity: 0.65 },
          label: { show: false },
          data: [{ yAxis: 1 }],
        },
        animationDuration: 1000,
        animationEasing: 'cubicOut',
      },
    ],
  }
})

const cvUnder15 = computed(() => {
  const bins = cvBins.value
  return bins.slice(0, 3).reduce((sum, bin) => sum + Number(bin.qc || 0), 0)
})
const minPairwise = computed(() => {
  const values = correlation.value.values || []
  let min = Infinity
  for (let i = 0; i < values.length; i += 1) {
    for (let j = 0; j < values[i].length; j += 1) {
      if (i !== j) min = Math.min(min, Number(values[i][j]))
    }
  }
  return Number.isFinite(min) ? min : 0
})
const maxDriftDeviation = computed(() => {
  if (!drift.value.length) return 0
  return Math.max(...drift.value.map((point) => Math.abs(Number(point.value) - 1))) * 100
})

const qcColumns = [
  { key: 'sample', label: 'Sample', width: 142, sortable: true },
  {
    key: 'group',
    label: 'Group',
    width: 78,
    badge: true,
    dot: true,
    badgeTone: (value) => ({ C12: 'teal', C13: 'orange', QC: 'navy', Blank: 'muted', IS: 'violet' }[value] || 'neutral'),
  },
  { key: 'injection', label: 'Inj.', width: 56, align: 'right', sortType: 'number' },
  { key: 'features', label: 'Features', width: 88, align: 'right', mono: true, sortType: 'number', format: (value) => fmtInt(value) },
  { key: 'medianCv', label: 'Median CV (%)', width: 104, align: 'right', mono: true, sortType: 'number', format: (value) => fmtNum(value, 1) },
  { key: 'qcCorrelation', label: 'QC corr.', width: 86, align: 'right', mono: true, sortType: 'number', format: (value) => fmtNum(value, 3) },
  { key: 'ticDrift', label: 'TIC drift (%)', width: 96, align: 'right', mono: true, sortType: 'number', format: (value) => `${fmtSigned(value, 1)}%` },
  { key: 'missingPct', label: 'Missing (%)', width: 92, align: 'right', mono: true, sortType: 'number', format: (value) => fmtNum(value, 1) },
  {
    key: 'status',
    label: 'QC flag',
    width: 88,
    badge: true,
    badgeTone: (value) => (value === 'pass' ? 'success' : value === 'warn' ? 'warning' : 'danger'),
    format: (value) => (value === 'pass' ? 'Pass' : value === 'warn' ? 'Review' : 'Fail'),
  },
]
</script>

<template>
  <div class="stage-stack">
    <MetricStrip :items="metricCards" label="Data quality summary" />

    <div class="chart-grid">
      <ChartCard
        class="col-span-7"
        title="PCA of QC & biological samples"
        :subtitle="`PC1 ${fmtNum(pca.pc1Variance, 1)}% × PC2 ${fmtNum(pca.pc2Variance, 1)}% · ${pcaPoints.length} injections · marker shape encodes sample group`"
        :option="pcaOption"
        height="360px"
        :footnote="outlierSamples.length ? `${outlierSamples.join(', ')} separates from its stem replicate group and is flagged for review; QC replicates stay tightly clustered.` : 'QC replicates cluster tightly; no sample crosses the outlier gate.'"
        chart-aria-label="PCA score scatter plot of 29 samples, coloured and shaped by sample group, with one flagged carbon-13 stem sample circled"
      />
      <ChartCard
        class="col-span-5"
        title="QC correlation matrix"
        subtitle="Pairwise Pearson r across the 7 pooled QC injections"
        :option="correlationOption"
        height="360px"
        :footnote="`All 21 pairwise QC correlations are above ${fmtNum(minPairwise, 3)} — consistent with a stable pooled QC.`"
        chart-aria-label="Heatmap of pairwise Pearson correlations across seven pooled QC injections, all above 0.95"
      />
    </div>

    <div class="chart-grid">
      <ChartCard
        class="col-span-6"
        title="Feature CV distribution"
        subtitle="Share of features by coefficient of variation · pooled QC compared with biological samples"
        :option="cvOption"
        height="334px"
        :footnote="`${fmtNum(cvUnder15, 1)}% of QC feature measurements fall below 15% CV; biological spread is deliberately kept broader.`"
        chart-aria-label="Grouped bar chart showing the percentage of features in each coefficient of variation bin for pooled QC and biological samples"
      />
      <ChartCard
        class="col-span-6"
        title="Injection-order stability"
        subtitle="Normalised pooled-QC signal across acquisition order · shaded band = ±10%"
        :option="driftOption"
        height="334px"
        :footnote="`All 7 QC injections stay within the drift band; the largest deviation from the mean is ${fmtNum(maxDriftDeviation, 1)}%.`"
        chart-aria-label="Line chart of normalised QC signal across injection order, staying within a plus or minus ten percent band"
      />
    </div>

    <section class="gate-card surface-card" aria-labelledby="qc-gate-title">
      <header class="gate-head">
        <div class="gate-heading">
          <span class="gate-glyph" aria-hidden="true"><PhShieldCheck :size="17" weight="duotone" /></span>
          <div>
            <h2 id="qc-gate-title">QC gate decisions</h2>
            <p>Features and samples are gated on reproducibility, carryover and drift before isotope pairing.</p>
          </div>
        </div>
        <span class="badge tone-success"><PhCheckCircle :size="11" weight="fill" aria-hidden="true" /> {{ criteria.filter((c) => c.status === 'pass').length }} / {{ criteria.length }} gates passed</span>
      </header>
      <div class="gate-grid">
        <article v-for="criterion in criteria" :key="criterion.label" class="gate-item" :class="'is-' + criterion.status">
          <span class="gate-icon" aria-hidden="true">
            <PhCheckCircle v-if="criterion.status === 'pass'" :size="15" weight="fill" />
            <PhWarningCircle v-else :size="15" weight="fill" />
          </span>
          <div class="gate-copy">
            <span class="gate-label">{{ criterion.label }}</span>
            <strong>{{ criterion.value }}</strong>
            <small>{{ criterion.target }}</small>
          </div>
        </article>
      </div>
    </section>

    <DataTable
      title="Sample-level QC summary"
      subtitle="29 injections · per-run reproducibility, drift and missingness used by the QC gate"
      :columns="qcColumns"
      :rows="rows"
      row-key="sample"
      highlight-key="C13-stem-3"
      :height="388"
      :min-width="1120"
      export-name="isometatlas-sample-qc"
      :initial-sort="{ key: 'injection', direction: 'asc' }"
      footnote="The highlighted C13-stem-3 row is the single flagged outlier; blank and QC rows remain visible for audit."
    />
  </div>
</template>

<style scoped>
.gate-card {
  overflow: hidden;
}

.gate-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 14px;
  padding: 15px 18px 13px;
  border-bottom: 1px solid var(--line);
}

.gate-heading {
  display: flex;
  align-items: flex-start;
  gap: 10px;
  min-width: 0;
}

.gate-glyph {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex: none;
  width: 30px;
  height: 30px;
  border: 1px solid rgba(37, 99, 235, 0.2);
  border-radius: 9px;
  background: var(--teal-wash);
  color: var(--teal-deep);
}

.gate-heading h2 {
  color: var(--ink-strong);
  font-size: 14px;
  font-weight: 720;
  letter-spacing: -0.02em;
  line-height: 1.3;
}

.gate-heading p {
  margin-top: 3px;
  color: var(--muted);
  font-size: 11px;
  line-height: 1.45;
}

.gate-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(146px, 1fr));
  gap: 0;
  padding: 5px 8px 7px;
}

.gate-item {
  display: flex;
  align-items: flex-start;
  gap: 9px;
  min-width: 0;
  padding: 11px 10px;
  border-radius: 10px;
}

.gate-item:hover {
  background: var(--surface-muted);
}

.gate-icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex: none;
  width: 22px;
  height: 22px;
  margin-top: 1px;
  border-radius: 7px;
}

.gate-item.is-pass .gate-icon {
  background: var(--success-soft);
  color: var(--success);
}

.gate-item.is-warn .gate-icon {
  background: var(--warning-soft);
  color: var(--warning);
}

.gate-copy {
  display: flex;
  flex-direction: column;
  gap: 1px;
  min-width: 0;
}

.gate-label {
  color: var(--muted);
  font-size: 9px;
  font-weight: 720;
  letter-spacing: 0.065em;
  line-height: 1.4;
  text-transform: uppercase;
}

.gate-copy strong {
  color: var(--ink);
  font-size: 13px;
  font-weight: 680;
  line-height: 1.35;
}

.gate-copy small {
  color: var(--faint);
  font-size: 9.3px;
  line-height: 1.45;
}

@media (max-width: 720px) {
  .gate-head {
    align-items: flex-start;
    flex-direction: column;
    padding: 13px;
  }

  .gate-label {
    font-size: 8.4px;
  }
}
</style>
