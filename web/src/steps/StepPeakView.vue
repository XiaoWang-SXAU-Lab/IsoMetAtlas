<script setup>
import { computed } from 'vue'
import {
  PhCaretDown,
  PhCaretUp,
  PhCheckCircle,
  PhMinus,
  PhSparkle,
  PhSlidersHorizontal,
  PhTarget,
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
  lineGradient,
  tooltip,
  valueAxis,
} from '../charts/theme'
import { fmtCompact, fmtInt, fmtNum, fmtSigned } from '../utils/format'
import { GROUP_COLORS, GROUP_LABELS } from '../charts/groups'

const data = computed(() => workspace.results.peak || {})
const landscape = computed(() => data.value.landscape || [])
const sensitivity = computed(() => data.value.sensitivity || [])
const yieldByGroup = computed(() => data.value.yieldByGroup || [])
const rows = computed(() => data.value.table || [])
const metrics = computed(() => data.value.metrics || {})
const recommended = computed(
  () => landscape.value.find((item) => item.recommended) || landscape.value.find((item) => item.pareto) || landscape.value[0] || {},
)
const baseline = computed(
  () =>
    landscape.value.find((item) => item.id === metrics.value.baselineConfig) ||
    landscape.value.find((item) => item.id === 'cfg-011') ||
    landscape.value.find((item) => item.id === 'cfg-001') ||
    landscape.value.find((item) => item.label?.toLowerCase().includes('baseline')) ||
    landscape.value.find((item) => !item.pareto && !item.recommended) ||
    landscape.value[0] ||
    {},
)

const metricCards = computed(() => [
  {
    label: 'Recommended preset',
    value: `N${recommended.value.noise ?? '—'}`,
    unit: 'auto-tuned',
    icon: 'sliders',
    tone: 'teal',
    trend: recommended.value.id ? String(recommended.value.id).toUpperCase() : 'Selected',
    trendTone: 'teal',
    caption: `${recommended.value.ppm ?? '—'} ppm · ${fmtNum(recommended.value.fwhm, 1)} s FWHM · SNR ${fmtNum(recommended.value.snr, 1)}`,
  },
  {
    label: 'Consensus features',
    value: fmtInt(metrics.value.features ?? recommended.value.features),
    unit: 'features',
    icon: 'waveform',
    tone: 'teal',
    trend: metrics.value.deltaFeatures != null ? `+${fmtInt(metrics.value.deltaFeatures)}` : undefined,
    trendTone: 'good',
    caption: `across ${workspace.samples.length} runs · ${workspace.project.polarity} mode`,
  },
  {
    label: 'QC median CV',
    value: fmtNum(metrics.value.qcMedianCv ?? recommended.value.qcCv, 1),
    unit: '%',
    icon: 'pulse',
    tone: 'orange',
    trend: metrics.value.deltaCv != null ? `${fmtSigned(metrics.value.deltaCv, 1)} pp` : undefined,
    trendTone: 'good',
    caption: 'held-out pooled QC · target ≤ 20%',
  },
  {
    label: 'Parameter sweep',
    value: metrics.value.configsTested ?? landscape.value.length,
    unit: 'configs',
    icon: 'clock',
    tone: 'violet',
    caption: `${fmtNum(metrics.value.runtimeMinutes, 1)} min total tuning runtime`,
    trend: 'Pareto',
    trendTone: 'neutral',
  },
])

const landscapeOption = computed(() => {
  const all = landscape.value
  const recommendedItem = recommended.value
  const evaluated = all.filter((item) => !item.pareto && !item.recommended)
  const pareto = all.filter((item) => item.pareto && !item.recommended)
  const mkPoint = (item, extra = {}) => ({
    name: item.id || item.label,
    value: [Number(item.runtimeMin), Number(item.score), Number(item.features)],
    label: String(item.id || '').toUpperCase(),
    config: item,
    ...extra,
  })
  const sizeFor = (value) => {
    const features = Number(value?.[2]) || 0
    return 8 + Math.max(0, Math.min(15, ((features - 15000) / 22000) * 15))
  }
  const series = [
    {
      name: 'Evaluated configs',
      type: 'scatter',
      symbol: 'circle',
      symbolSize: sizeFor,
      itemStyle: {
        color: 'rgba(51, 65, 85, 0.34)',
        borderColor: 'rgba(255, 255, 255, 0.8)',
        borderWidth: 1,
      },
      emphasis: { scale: 1.35, itemStyle: { color: chartColors.slate } },
      data: evaluated.map((item) => mkPoint(item)),
      animationDuration: 800,
      animationEasing: 'cubicOut',
    },
    {
      name: 'Pareto front',
      type: 'scatter',
      symbol: 'circle',
      symbolSize: sizeFor,
      z: 4,
      itemStyle: {
        color: chartColors.teal,
        borderColor: chartTheme.surface,
        borderWidth: 1.6,
        shadowBlur: 12,
        shadowColor: 'rgba(37, 99, 235, .3)',
      },
      emphasis: { scale: 1.4 },
      data: pareto.map((item) => mkPoint(item)),
      animationDuration: 900,
      animationEasing: 'cubicOut',
    },
    {
      name: 'Selected preset',
      type: 'scatter',
      symbol: 'circle',
      symbolSize: (value) => sizeFor(value) + 5,
      z: 8,
      itemStyle: {
        color: chartColors.orange,
        borderColor: chartTheme.surface,
        borderWidth: 2.2,
        shadowBlur: 18,
        shadowColor: 'rgba(217, 119, 6, .42)',
      },
      label: {
        show: true,
        position: 'top',
        distance: 8,
        formatter: (params) => String(params.data?.label || '').toUpperCase(),
        color: '#d97706',
        fontFamily: fontMono,
        fontSize: 9.5,
        fontWeight: 600,
        backgroundColor: 'rgba(255, 255, 255, .88)',
        borderRadius: 5,
        padding: [3, 5],
      },
      data: recommendedItem?.id ? [mkPoint(recommendedItem)] : [],
      animationDuration: 900,
      animationEasing: 'cubicOut',
    },
  ]
  return {
    animation: true,
    animationDuration: 900,
    animationEasing: 'cubicOut',
    color: [chartColors.slate, chartColors.teal, chartColors.orange],
    tooltip: tooltip({
      trigger: 'item',
      formatter: (params) => {
        const cfg = params.data?.config
        if (!cfg) return ''
        return `<div style="font-weight:700;margin-bottom:4px">${params.marker} ${String(cfg.id || '').toUpperCase()} ${cfg.recommended ? '· selected' : cfg.pareto ? '· Pareto' : ''}</div>
          <div style="font-family:${fontMono};font-size:10.5px;line-height:1.75;color:#e2e8f0">
          score ${fmtNum(cfg.score, 1)} · ${fmtInt(cfg.features)} features<br/>
          QC CV ${fmtNum(cfg.qcCv, 1)}% · blank ratio ${fmtNum(cfg.blankRatio, 3)}<br/>
          ${cfg.runtimeMin} min · N${cfg.noise} · ${cfg.ppm} ppm · ${cfg.fwhm} s · SNR ${cfg.snr}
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
      name: '',
      axisLabel: { color: chartTheme.muted, fontSize: 9.5, fontFamily: fontMono, formatter: (value) => `${fmtNum(value, 1)}′` },
    }),
    yAxis: valueAxis({
      scale: true,
      name: '',
      axisLabel: { color: chartTheme.muted, fontSize: 9.5, fontFamily: fontMono },
    }),
    dataZoom: axisZoom({ x: true, y: true }),
    series,
  }
})

const sensitivityOption = computed(() => {
  const points = [...sensitivity.value].sort((a, b) => a.noise - b.noise)
  const best = recommended.value
  const selectedNoise = Number(best.noise) || 500
  return {
    animation: true,
    animationDuration: 900,
    animationEasing: 'cubicOut',
    tooltip: tooltip({
      trigger: 'axis',
      formatter: (params) => {
        const point = points[params[0]?.dataIndex]
        if (!point) return ''
        return `<div style="font-weight:700;margin-bottom:4px">Noise threshold · ${point.noise} counts</div>
          <div style="font-family:${fontMono};font-size:10.5px;line-height:1.75;color:#e2e8f0">
          composite score ${fmtNum(point.score, 1)}<br/>
          ${fmtInt(point.features)} features · QC CV ${fmtNum(point.qcCv, 1)}%<br/>
          blank ratio ${fmtNum(point.blankRatio, 3)}
          </div>`
      },
    }),
    grid: baseGrid({ left: 8, right: 20, top: 30, bottom: 42 }),
    xAxis: valueAxis({
      min: 100,
      max: 1200,
      interval: 200,
      axisLabel: {
        color: chartTheme.muted,
        fontSize: 9.5,
        fontFamily: fontMono,
        formatter: (value) => (value >= 1000 ? `${(value / 1000).toFixed(1)}k` : String(value)),
      },
    }),
    yAxis: valueAxis({
      scale: true,
      axisLabel: { color: chartTheme.muted, fontSize: 9.5, fontFamily: fontMono },
    }),
    dataZoom: axisZoom({ x: true, y: true }),
    series: [
      {
        name: 'Composite score',
        type: 'line',
        smooth: 0.32,
        showSymbol: false,
        symbolSize: 7,
        lineStyle: { color: chartColors.teal, width: 2.4, shadowBlur: 10, shadowColor: 'rgba(37, 99, 235, .25)' },
        itemStyle: { color: chartColors.teal, borderColor: chartTheme.surface, borderWidth: 2 },
        areaStyle: { color: lineGradient(chartColors.teal, 0.22, 0) },
        emphasis: { focus: 'series', scale: 1.4 },
        data: points.map((point) => [point.noise, Number(point.score)]),
        markLine: {
          silent: true,
          symbol: 'none',
          lineStyle: { color: chartColors.orange, width: 1.4, type: 'dashed', opacity: 0.8 },
          label: {
            show: true,
            formatter: `N${selectedNoise}`,
            position: 'insideEndTop',
            rotate: 0,
            distance: 4,
            color: '#b45309',
            fontFamily: fontMono,
            fontSize: 8.5,
            fontWeight: 600,
            backgroundColor: 'rgba(255, 255, 255, .9)',
            borderRadius: 4,
            padding: [2, 4],
          },
          data: [{ xAxis: selectedNoise }],
        },
        animationDuration: 1000,
        animationEasing: 'cubicOut',
      },
    ],
  }
})

const yieldOption = computed(() => {
  const rows = yieldByGroup.value
  return {
    animation: true,
    animationDuration: 850,
    animationEasing: 'cubicOut',
    tooltip: tooltip({
      trigger: 'axis',
      axisPointer: { type: 'shadow', shadowStyle: { color: 'rgba(15, 27, 51, .035)' } },
      formatter: (params) => {
        const point = params[0]
        const row = rows[point.dataIndex]
        if (!row) return ''
        return `<div style="font-weight:700;margin-bottom:4px">${point.marker} ${GROUP_LABELS[row.group] || row.group}</div>
          <div style="font-family:${fontMono};font-size:10.5px;line-height:1.75;color:#e2e8f0">
          mean ${fmtInt(row.meanFeatures)} features · n = ${row.samples}<br/>
          range ${fmtInt(row.minFeatures)} – ${fmtInt(row.maxFeatures)}
          </div>`
      },
    }),
    grid: baseGrid({ left: 8, right: 18, top: 30, bottom: 42 }),
    xAxis: categoryAxis({
      data: rows.map((row) => row.group),
      axisLabel: { color: chartTheme.inkSoft, fontSize: 10.5, fontFamily: fontSans, fontWeight: 600, margin: 10 },
    }),
    yAxis: valueAxis({
      axisLabel: { color: chartTheme.muted, fontSize: 9.5, fontFamily: fontMono, formatter: (value) => fmtCompact(value) },
    }),
    dataZoom: axisZoom({ x: true, y: true }),
    series: [
      {
        name: 'Mean features per sample',
        type: 'bar',
        barMaxWidth: 34,
        itemStyle: {
          borderRadius: [8, 8, 3, 3],
          color: (params) => {
            const group = rows[params.dataIndex]?.group
            return {
              type: 'linear',
              x: 0,
              y: 0,
              x2: 0,
              y2: 1,
              colorStops: [
                { offset: 0, color: hexToRgba(GROUP_COLORS[group] || chartColors.teal, 0.94) },
                { offset: 1, color: hexToRgba(GROUP_COLORS[group] || chartColors.teal, 0.58) },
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
          formatter: (params) => fmtCompact(params.value),
          color: chartTheme.inkSoft,
          fontFamily: fontMono,
          fontSize: 9,
        },
        emphasis: { itemStyle: { shadowBlur: 18, shadowColor: 'rgba(15, 27, 51, .22)' } },
        data: rows.map((row) => Number(row.meanFeatures)),
        animationDelay: (index) => index * 55,
      },
    ],
  }
})

function compare(value, base, { invert = false, digits = 1, suffix = '' } = {}) {
  const a = Number(value)
  const b = Number(base)
  if (!Number.isFinite(a) || !Number.isFinite(b)) return null
  const diff = a - b
  if (Math.abs(diff) < 10 ** -digits / 2) return { text: '0' + suffix, tone: 'neutral', direction: 'flat' }
  const good = invert ? diff < 0 : diff > 0
  return {
    text: `${diff > 0 ? '+' : '−'}${fmtNum(Math.abs(diff), digits)}${suffix}`,
    tone: good ? 'good' : 'bad',
    direction: diff > 0 ? 'up' : 'down',
  }
}

const comparisons = computed(() => {
  const best = recommended.value
  const base = baseline.value
  if (!best || !base) return []
  return [
    {
      label: 'Feature yield',
      value: fmtInt(best.features),
      delta: compare(best.features, base.features, { digits: 0 }),
      hint: 'Consensus features after linkage',
      invertNote: 'higher is better',
    },
    {
      label: 'QC median CV',
      value: `${fmtNum(best.qcCv, 1)}%`,
      delta: compare(best.qcCv, base.qcCv, { invert: true, suffix: ' pp' }),
      hint: 'Held-out pooled QC',
      invertNote: 'lower is better',
    },
    {
      label: 'Blank ratio',
      value: fmtNum(best.blankRatio, 3),
      delta: compare(best.blankRatio, base.blankRatio, { invert: true, digits: 3 }),
      hint: 'Blank / QC median intensity',
      invertNote: 'lower is better',
    },
    {
      label: 'Sweep runtime',
      value: `${fmtNum(best.runtimeMin, 1)} min`,
      delta: compare(best.runtimeMin, base.runtimeMin, { invert: true, suffix: ' min' }),
      hint: 'All 29 runs, including linkage',
      invertNote: 'faster is better',
    },
  ]
})

const peakColumns = [
  { key: 'featureId', label: 'Feature', width: 112, mono: true },
  { key: 'mz', label: 'm/z', width: 100, align: 'right', mono: true, sortType: 'number', format: (value) => fmtNum(value, 4) },
  { key: 'rt', label: 'RT (s)', width: 80, align: 'right', mono: true, sortType: 'number', format: (value) => fmtNum(value, 2) },
  { key: 'adduct', label: 'Adduct', width: 86 },
  { key: 'charge', label: 'z', width: 48, align: 'right', sortType: 'number', format: (value) => String(value).replace('-', '−') },
  { key: 'intensity', label: 'Intensity', width: 100, align: 'right', mono: true, sortType: 'number', format: (value) => fmtCompact(value) },
  { key: 'sampleCount', label: 'Support', width: 78, align: 'right', sortType: 'number', format: (value) => `${value} runs` },
  { key: 'qcCv', label: 'QC CV (%)', width: 90, align: 'right', mono: true, sortType: 'number', format: (value) => fmtNum(value, 1) },
  { key: 'snr', label: 'SNR', width: 72, align: 'right', mono: true, sortType: 'number', format: (value) => fmtNum(value, 0) },
  {
    key: 'quality',
    label: 'Quality',
    width: 88,
    badge: true,
    badgeTone: { High: 'teal', Medium: 'gold', Low: 'rose' },
  },
]
</script>

<template>
  <div class="stage-stack">
    <MetricStrip :items="metricCards" label="Peak picking summary" />

    <div class="chart-grid">
      <ChartCard
        class="col-span-7"
        title="Optimization landscape"
        subtitle="Candidate configurations ranked on QC reproducibility, coverage and blank specificity · bubble size = feature yield"
        :option="landscapeOption"
        height="354px"
        :footnote="`${String(recommended.id || '').toUpperCase()} sits on the Pareto front — ${fmtInt(recommended.features)} features with ${fmtNum(recommended.qcCv, 1)}% QC CV and a ${fmtNum(recommended.blankRatio, 3)} blank ratio.`"
        chart-aria-label="Scatter plot of tuning configurations: runtime versus composite score, with bubble size showing feature count and the selected preset highlighted"
      />
      <ChartCard
        class="col-span-5"
        title="Noise-threshold response"
        subtitle="Composite score as the minimum intensity threshold moves from 150 to 1,200 counts"
        :option="sensitivityOption"
        height="354px"
        footnote="Dashed line marks the selected N500 preset. Hover any point to read feature yield, QC CV and blank ratio."
        chart-aria-label="Line chart showing composite optimization score across noise thresholds, with the selected 500 count preset marked"
      />
    </div>

    <div class="chart-grid">
      <ChartCard
        class="col-span-5"
        title="Feature yield by sample group"
        subtitle="Mean detected features per injection after tuned peak picking"
        :option="yieldOption"
        height="342px"
        footnote="Bars show the group mean; hover for the per-sample range. Blanks carry fewer features, as expected for process controls."
        chart-aria-label="Bar chart of mean consensus feature counts by sample group: blank, internal standard, QC, carbon-12 and carbon-13"
      />

      <section class="winner-card surface-card col-span-7" aria-labelledby="winner-title">
        <header class="winner-head">
          <div class="winner-heading">
            <span class="winner-glyph" aria-hidden="true"><PhTarget :size="17" weight="duotone" /></span>
            <div>
              <p class="winner-eyebrow">Selected configuration</p>
              <h2 id="winner-title">Why <span class="mono">{{ String(recommended.id || 'cfg-017').toUpperCase() }}</span> won</h2>
            </div>
          </div>
          <span class="badge tone-teal"><PhSparkle :size="11" weight="fill" aria-hidden="true" /> Pareto pick</span>
        </header>

        <div class="winner-body">
          <div class="winner-params">
            <span class="params-label">Parameter set</span>
            <div class="param-chips">
              <span class="param-chip"><small>noise</small><b>N{{ recommended.noise }}</b></span>
              <span class="param-chip"><small>mass</small><b>{{ recommended.ppm }} ppm</b></span>
              <span class="param-chip"><small>FWHM</small><b>{{ fmtNum(recommended.fwhm, 1) }} s</b></span>
              <span class="param-chip"><small>min SNR</small><b>{{ fmtNum(recommended.snr, 1) }}×</b></span>
            </div>
            <p class="winner-note">
              Selected by the balanced objective after scoring {{ fmtInt(workspace.results.peak?.metrics?.configsTested || landscape.length) }} candidate configurations, then checked on held-out QC runs.
            </p>
          </div>

          <div class="winner-metrics">
            <article v-for="item in comparisons" :key="item.label" class="winner-metric">
              <span class="wm-label">{{ item.label }}</span>
              <div class="wm-value-row">
                <strong>{{ item.value }}</strong>
                <span v-if="item.delta" class="wm-delta" :class="'is-' + item.delta.tone">
                  <PhCaretUp v-if="item.delta.direction === 'up'" :size="10" weight="bold" aria-hidden="true" />
                  <PhCaretDown v-else-if="item.delta.direction === 'down'" :size="10" weight="bold" aria-hidden="true" />
                  <PhMinus v-else :size="10" weight="bold" aria-hidden="true" />
                  {{ item.delta.text }}
                </span>
              </div>
              <p>{{ item.hint }} · {{ item.invertNote }}</p>
            </article>
          </div>
        </div>

        <footer class="winner-foot">
          <span class="winner-foot-item">
            <PhCheckCircle :size="13" weight="fill" aria-hidden="true" />
            Recommended preset written to the run manifest
          </span>
          <span class="winner-foot-item"><PhSlidersHorizontal :size="13" aria-hidden="true" /> Compared with baseline {{ String(baseline.id || 'cfg-001').toUpperCase() }}</span>
        </footer>
      </section>
    </div>

    <DataTable
      title="Detected peaks"
      subtitle="Inspectable features from the tuned consensus table · QC_01 representative run"
      :columns="peakColumns"
      :rows="rows"
      row-key="featureId"
      highlight-key="F-10284"
      :height="388"
      :min-width="1080"
      export-name="isometatlas-detected-peaks"
      footnote="F-10284 (sucrose, m/z 341.1089, RT 214.62 s) is carried into isotope pairing as the light partner."
    />
  </div>
</template>

<style scoped>
.winner-card {
  display: flex;
  flex-direction: column;
  min-height: 386px;
  overflow: hidden;
}

.winner-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 15px 18px 12px;
  border-bottom: 1px solid var(--line);
}

.winner-heading {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
}

.winner-glyph {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex: none;
  width: 30px;
  height: 30px;
  border: 1px solid rgba(217, 119, 6, 0.2);
  border-radius: 9px;
  background: var(--orange-soft);
  color: var(--orange-deep);
}

.winner-eyebrow {
  color: var(--orange-deep);
  font-size: 8.8px;
  font-weight: 740;
  letter-spacing: 0.1em;
  text-transform: uppercase;
}

.winner-head h2 {
  margin-top: 2px;
  color: var(--ink-strong);
  font-size: 14px;
  font-weight: 720;
  letter-spacing: -0.02em;
  line-height: 1.25;
}

.winner-head h2 .mono {
  font-size: 12px;
  font-weight: 500;
  letter-spacing: -0.02em;
}

.winner-body {
  display: grid;
  grid-template-columns: minmax(0, 0.86fr) minmax(0, 1.14fr);
  gap: 0;
  flex: 1;
}

.winner-params {
  padding: 15px 17px;
  border-right: 1px solid var(--line);
  background: linear-gradient(180deg, rgba(241, 245, 249, 0.7), rgba(255, 255, 255, 0.25));
}

.params-label {
  display: block;
  color: var(--muted);
  font-size: 9px;
  font-weight: 720;
  letter-spacing: 0.08em;
  text-transform: uppercase;
}

.param-chips {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 6px;
  margin-top: 9px;
}

.param-chip {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 4px;
  border: 1px solid var(--line);
  border-radius: 8px;
  background: var(--surface);
  padding: 6px 8px;
}

.param-chip small {
  color: var(--faint);
  font-size: 8.5px;
  font-weight: 600;
}

.param-chip b {
  color: var(--ink);
  font-family: var(--font-mono);
  font-size: 10.5px;
  font-weight: 500;
  white-space: nowrap;
}

.winner-note {
  margin-top: 12px;
  color: var(--muted);
  font-size: 10.5px;
  line-height: 1.6;
}

.winner-metrics {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 0;
}

.winner-metric {
  min-width: 0;
  padding: 13px 15px;
  border-bottom: 1px solid var(--line);
  border-right: 1px solid var(--line);
}

.winner-metric:nth-child(2n) {
  border-right: 0;
}

.winner-metric:nth-last-child(-n + 2) {
  border-bottom: 0;
}

.wm-label {
  display: block;
  color: var(--muted);
  font-size: 9px;
  font-weight: 720;
  letter-spacing: 0.075em;
  text-transform: uppercase;
}

.wm-value-row {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px;
  margin-top: 4px;
}

.wm-value-row strong {
  color: var(--ink-strong);
  font-size: 22px;
  font-weight: 680;
  letter-spacing: -0.04em;
  line-height: 1.15;
  font-variant-numeric: tabular-nums;
}

.wm-delta {
  display: inline-flex;
  align-items: center;
  gap: 2px;
  border-radius: var(--radius-pill);
  padding: 2px 6px;
  font-family: var(--font-mono);
  font-size: 8.5px;
  font-weight: 500;
  white-space: nowrap;
}

.wm-delta.is-good {
  background: var(--success-soft);
  color: var(--success);
}

.wm-delta.is-bad {
  background: var(--warning-soft);
  color: var(--warning);
}

.wm-delta.is-neutral {
  background: var(--surface-sunken);
  color: var(--muted);
}

.winner-metric p {
  margin-top: 4px;
  color: var(--faint);
  font-size: 9.3px;
  line-height: 1.45;
}

.winner-foot {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 5px 14px;
  border-top: 1px solid var(--line);
  padding: 9px 17px;
  color: var(--muted);
  font-size: 9.5px;
}

.winner-foot-item {
  display: inline-flex;
  align-items: center;
  gap: 5px;
}

.winner-foot-item:first-child svg {
  color: var(--teal);
}

@media (max-width: 1260px) {
  .winner-body {
    grid-template-columns: minmax(0, 1fr);
  }

  .winner-params {
    border-right: 0;
    border-bottom: 1px solid var(--line);
  }

  .param-chips {
    grid-template-columns: repeat(4, minmax(0, 1fr));
  }
}

@media (max-width: 760px) {
  .param-chips {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .winner-metrics {
    grid-template-columns: minmax(0, 1fr);
  }

  .winner-metric {
    border-right: 0;
  }

  .winner-metric:nth-last-child(-n + 2) {
    border-bottom: 1px solid var(--line);
  }

  .winner-metric:last-child {
    border-bottom: 0;
  }

  .winner-head {
    align-items: flex-start;
    flex-direction: column;
  }
}
</style>
