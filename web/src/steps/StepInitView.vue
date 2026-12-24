<script setup>
import { computed } from 'vue'
import {
  PhCheckCircle,
  PhInfo,
  PhShieldCheck,
  PhSparkle,
  PhWarningCircle,
} from '@phosphor-icons/vue'
import ChartCard from '../components/charts/ChartCard.vue'
import MetricStrip from '../components/MetricStrip.vue'
import DataTable from '../components/DataTable.vue'
import { workspace } from '../store/workspace'
import { axisZoom } from '../charts/zoom'
import {
  baseGrid,
  chartColors,
  chartTheme,
  fontMono,
  fontSans,
  hexToRgba,
  legend,
  tooltip,
  valueAxis,
} from '../charts/theme'
import { GROUP_COLORS, GROUP_LABELS, GROUP_ORDER, GROUP_SHORT } from '../charts/groups'
import { fmtInt, fmtNum } from '../utils/format'

const samples = computed(() => workspace.samples)
const validation = computed(() => workspace.validation || { checks: [], advisories: [], score: 0 })
const checks = computed(() => validation.value.checks || [])
const advisories = computed(() => validation.value.advisories || [])
const passCount = computed(() => checks.value.filter((check) => check.status === 'pass').length)
const warnCount = computed(() => checks.value.filter((check) => check.status === 'warn' || check.status === 'warning').length)
const failedCount = computed(() => checks.value.filter((check) => check.status === 'fail' || check.status === 'failed').length)
const validationScore = computed(() => Math.round(Number(validation.value.score) || 0))

const totalGB = computed(() => samples.value.reduce((sum, sample) => sum + (Number(sample.sizeMB) || 0), 0) / 1024)
const groupCounts = computed(() => {
  const counts = {}
  for (const sample of samples.value) counts[sample.group] = (counts[sample.group] || 0) + 1
  return counts
})
const groupCaption = computed(() => {
  const c = groupCounts.value
  return `${c.QC || 0} QC · ${c.Blank || 0} blank · ${c.IS || 0} IS · ${(c.C12 || 0) + (c.C13 || 0)} labeled`
})
const preflightNote = computed(() =>
  failedCount.value
    ? `${failedCount.value} check${failedCount.value === 1 ? '' : 's'} need attention`
    : warnCount.value
      ? `${warnCount.value} advisory${warnCount.value === 1 ? '' : 's'} · 0 failed`
      : 'All checks clear · 0 failed',
)

const metrics = computed(() => [
  {
    label: 'Raw files',
    value: samples.value.length,
    unit: 'mzML',
    icon: 'file',
    tone: 'teal',
    caption: `${fmtNum(totalGB.value, 2)} GB · centroided DDA batch`,
  },
  {
    label: 'Samples mapped',
    value: samples.value.length,
    unit: 'samples',
    icon: 'users',
    tone: 'orange',
    caption: groupCaption.value,
  },
  {
    label: 'Validation checks',
    value: `${passCount.value} / ${checks.value.length}`,
    icon: 'shield',
    tone: warnCount.value ? 'gold' : 'teal',
    trend: failedCount.value ? 'Review' : warnCount.value ? 'Advisory' : 'Passed',
    trendTone: failedCount.value ? 'bad' : warnCount.value ? 'warn' : 'good',
    caption: preflightNote.value,
  },
  {
    label: 'Readiness score',
    value: validationScore.value,
    unit: '%',
    icon: 'sparkle',
    tone: 'gold',
    caption: 'Input package ready for peak picking',
    trend: 'Ready',
    trendTone: 'good',
  },
])

const compositionOption = computed(() => {
  const total = samples.value.length
  const data = GROUP_ORDER.map((group) => ({
    name: GROUP_LABELS[group],
    value: groupCounts.value[group] || 0,
    itemStyle: { color: GROUP_COLORS[group] },
  })).filter((entry) => entry.value > 0)
  return {
    animation: true,
    animationDuration: 900,
    animationEasing: 'cubicOut',
    animationDelay: (index) => index * 70,
    tooltip: tooltip({
      trigger: 'item',
      formatter: (params) => {
        const pct = total ? ((params.value / total) * 100).toFixed(1) : '0.0'
        return `<div style="font-weight:700;margin-bottom:3px">${params.marker} ${params.name}</div><div style="font-family:${fontMono};font-size:11px;color:#e2e8f0">${params.value} injections · ${pct}%</div>`
      },
    }),
    title: {
      text: String(total),
      subtext: 'mzML files',
      left: 'center',
      top: '36%',
      textAlign: 'center',
      textStyle: {
        color: chartTheme.ink,
        fontFamily: fontSans,
        fontSize: 37,
        fontWeight: 700,
        letterSpacing: -1.5,
      },
      subtextStyle: {
        color: chartTheme.muted,
        fontFamily: fontSans,
        fontSize: 10,
        fontWeight: 600,
      },
    },
    series: [
      {
        name: 'Sample composition',
        type: 'pie',
        radius: ['62%', '83%'],
        center: ['50%', '48%'],
        startAngle: 220,
        minAngle: 4,
        avoidLabelOverlap: true,
        padAngle: 2,
        itemStyle: {
          borderColor: chartTheme.surface,
          borderWidth: 3,
          borderRadius: 6,
          shadowBlur: 9,
          shadowColor: 'rgba(15, 27, 51, .10)',
        },
        label: { show: false },
        labelLine: { show: false },
        emphasis: {
          scale: true,
          scaleSize: 6,
          label: {
            show: true,
            formatter: '{b}\n{c}',
            color: chartTheme.ink,
            fontSize: 11,
            fontWeight: 650,
            lineHeight: 16,
          },
        },
        data,
        animationType: 'scale',
        animationEasing: 'cubicOut',
      },
    ],
  }
})

const scatterOption = computed(() => {
  const groups = GROUP_ORDER.filter((group) => samples.value.some((sample) => sample.group === group))
  const series = groups.map((group) => ({
    name: GROUP_LABELS[group],
    type: 'scatter',
    symbol: 'circle',
    symbolSize: (value) => 7 + Math.max(0, Math.min(9, ((Number(value?.[2]) || 140) - 138) * 0.3)),
    itemStyle: {
      color: GROUP_COLORS[group],
      opacity: 0.86,
      borderColor: chartTheme.surface,
      borderWidth: 1.6,
      shadowBlur: 10,
      shadowColor: hexToRgba(GROUP_COLORS[group], 0.28),
    },
    emphasis: { scale: 1.35, focus: 'series' },
    data: samples.value
      .filter((sample) => sample.group === group)
      .map((sample) => ({
        name: sample.id,
        value: [sample.ms1Scans, sample.ms2Scans, sample.sizeMB],
        sample,
      })),
    animationDuration: 800,
    animationEasing: 'cubicOut',
  }))
  return {
    animation: true,
    animationDuration: 900,
    animationEasing: 'cubicOut',
    color: groups.map((group) => GROUP_COLORS[group]),
    tooltip: tooltip({
      trigger: 'item',
      formatter: (params) => {
        const sample = params.data?.sample
        if (!sample) return ''
        return `<div style="font-weight:700;margin-bottom:4px">${params.marker} ${sample.id}</div>
          <div style="font-family:${fontMono};font-size:10.5px;line-height:1.75;color:#e2e8f0">
          ${GROUP_LABELS[sample.group] || sample.group} · ${sample.tissue}<br/>
          MS1 ${fmtInt(sample.ms1Scans)} scans · MS2 ${fmtInt(sample.ms2Scans)} scans<br/>
          ${fmtNum(sample.sizeMB, 1)} MB · injection ${sample.injection}
          </div>`
      },
    }),
    legend: legend({
      top: 0,
      right: 0,
      itemGap: 10,
      textStyle: { color: chartTheme.inkSoft, fontSize: 10, fontFamily: fontSans },
    }),
    grid: baseGrid({ left: 6, right: 42, top: 36, bottom: 42 }),
    xAxis: valueAxis({
      scale: true,
      name: '',
      axisLabel: { color: chartTheme.muted, fontSize: 9.5, fontFamily: fontMono, formatter: (value) => fmtInt(value) },
    }),
    yAxis: valueAxis({
      scale: true,
      name: '',
      axisLabel: { color: chartTheme.muted, fontSize: 9.5, fontFamily: fontMono, formatter: (value) => fmtInt(value) },
    }),
    dataZoom: axisZoom({ x: true, y: true }),
    series,
  }
})

const sampleRows = computed(() => samples.value)
const sampleColumns = [
  { key: 'id', label: 'Sample', width: 148, sortable: true },
  { key: 'group', label: 'Group', width: 82, badge: true, dot: true, badgeTone: (value) => ({
    C12: 'teal', C13: 'orange', QC: 'navy', Blank: 'muted', IS: 'violet', Unassigned: 'warning',
  }[value] || 'neutral') },
  { key: 'tissue', label: 'Tissue', width: 72, sortable: true },
  { key: 'replicate', label: 'Rep', width: 48, align: 'right', format: (value) => (value == null ? '—' : value), sortType: 'number' },
  { key: 'injection', label: 'Inj.', width: 58, align: 'right', sortType: 'number' },
  { key: 'fileName', label: 'File', width: 182, mono: true },
  { key: 'sizeMB', label: 'Size (MB)', width: 86, align: 'right', mono: true, sortType: 'number', format: (value) => fmtNum(value, 1) },
  { key: 'ms1Scans', label: 'MS1 scans', width: 92, align: 'right', mono: true, sortType: 'number', format: (value) => fmtInt(value) },
  { key: 'ms2Scans', label: 'MS2 scans', width: 92, align: 'right', mono: true, sortType: 'number', format: (value) => fmtInt(value) },
  { key: 'polarity', label: 'Polarity', width: 76 },
  {
    key: 'status',
    label: 'Preflight',
    width: 92,
    badge: true,
    badgeTone: (value) => (value === 'valid' ? 'success' : value === 'advisory' ? 'warning' : 'danger'),
    format: (value) => (value === 'valid' ? 'Valid' : value === 'advisory' ? 'Advisory' : 'Review'),
  },
]
</script>

<template>
  <div class="stage-stack">
    <MetricStrip :items="metrics" label="Project input summary" />

    <div class="chart-grid">
      <ChartCard
        class="col-span-5"
        title="Sample design"
        subtitle="Injections by sample role · composition of the raw file set"
        :option="compositionOption"
        height="318px"
        :zoomable="false"
        footnote="7 pooled QC, 3 process blanks, 1 internal standard and balanced ¹²C / ¹³C groups anchor the run."
        chart-aria-label="Donut chart of sample role composition: 9 carbon-12, 9 carbon-13, 7 QC, 3 blank and 1 internal standard samples"
      >
        <template #legend>
          <div class="sample-legend">
            <span v-for="group in GROUP_ORDER.filter((g) => groupCounts[g])" :key="group" class="legend-item">
              <i :style="{ background: GROUP_COLORS[group] }" aria-hidden="true"></i>
              {{ GROUP_SHORT[group] }}
              <b>{{ groupCounts[group] }}</b>
            </span>
          </div>
        </template>
      </ChartCard>

      <ChartCard
        class="col-span-7"
        title="Acquisition fingerprint"
        subtitle="MS1 × MS2 scan depth for every raw run · bubble size = file size"
        :option="scatterOption"
        height="354px"
        footnote="All 29 files report consistent acquisition depth and non-zero size. Hover a point to inspect its metadata."
        chart-aria-label="Scatter plot of MS1 scan count versus MS2 scan count for 29 samples, coloured by sample group and sized by file size"
      />
    </div>

    <section class="validation-card surface-card" aria-labelledby="validation-title">
      <header class="validation-head">
        <div class="validation-title">
          <span class="validation-glyph" aria-hidden="true"><PhShieldCheck :size="18" weight="duotone" /></span>
          <div>
            <h2 id="validation-title">Raw data validation report</h2>
            <p>Package checks completed before peak picking. Full mzML parsing runs with OpenMS in Step 02.</p>
          </div>
        </div>
        <span class="badge" :class="failedCount ? 'tone-danger' : warnCount ? 'tone-warning' : 'tone-success'">
          <PhCheckCircle v-if="!failedCount" :size="12" weight="fill" aria-hidden="true" />
          <PhWarningCircle v-else :size="12" weight="fill" aria-hidden="true" />
          {{ failedCount ? 'Needs attention' : warnCount ? `Passed · ${warnCount} advisory` : 'All checks passed' }}
        </span>
      </header>

      <div class="validation-body">
        <div class="check-grid">
          <article
            v-for="check in checks"
            :key="check.id || check.title"
            class="check-item"
            :class="'is-' + (check.status === 'pass' ? 'pass' : 'warn')"
          >
            <span class="check-symbol" aria-hidden="true">
              <PhCheckCircle v-if="check.status === 'pass'" :size="16" weight="fill" />
              <PhWarningCircle v-else :size="16" weight="fill" />
            </span>
            <div class="check-copy">
              <div class="check-title-row">
                <strong>{{ check.title }}</strong>
                <span class="check-value">{{ check.value }}</span>
              </div>
              <p>{{ check.detail }}</p>
            </div>
          </article>
        </div>

        <aside class="validation-aside">
          <div class="readiness-box">
            <div class="score-ring" :style="{ background: `conic-gradient(var(--teal) ${validationScore * 3.6}deg, #f1f5f9 0deg)` }" aria-hidden="true">
              <div class="score-ring-inner">
                <strong>{{ validationScore }}</strong>
                <span>/100</span>
              </div>
            </div>
            <div class="readiness-copy">
              <span class="readiness-eyebrow">Input readiness</span>
              <strong>{{ failedCount ? 'Review required' : 'Ready to pick peaks' }}</strong>
              <p>{{ passCount }} checks cleared · {{ warnCount }} advisory{{ warnCount === 1 ? '' : 's' }}</p>
            </div>
          </div>

          <div class="advisory-list">
            <h3>Advisories</h3>
            <div v-for="(advisory, index) in advisories" :key="index" class="advisory-item">
              <span class="advisory-dot" :class="'is-' + (advisory.level || 'info')" aria-hidden="true"></span>
              <div>
                <strong>{{ advisory.title }}</strong>
                <p>{{ advisory.detail }}</p>
              </div>
            </div>
            <div v-if="!advisories.length" class="advisory-empty">
              <PhInfo :size="14" aria-hidden="true" /> No advisories for this input package.
            </div>
          </div>
        </aside>
      </div>
    </section>

    <DataTable
      title="Sample manifest"
      :subtitle="`${samples.length} records · sample roles, injection order and acquisition depth from the validated input package`"
      :columns="sampleColumns"
      :rows="sampleRows"
      row-key="id"
      :height="388"
      :min-width="1160"
      export-name="isometatlas-sample-manifest"
      :initial-sort="{ key: 'injection', direction: 'asc' }"
      footnote="Groups map to analysis roles; blanks and QC remain explicit in every downstream chart."
    />
  </div>
</template>

<style scoped>
.sample-legend {
  display: flex;
  flex-wrap: wrap;
  gap: 5px 12px;
  color: var(--muted);
  font-size: 10px;
}

.legend-item {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  white-space: nowrap;
}

.legend-item i {
  width: 7px;
  height: 7px;
  border-radius: 50%;
}

.legend-item b {
  color: var(--ink-soft);
  font-family: var(--font-mono);
  font-size: 9.5px;
  font-weight: 500;
}

/* Validation report ------------------------------------------------------- */
.validation-card {
  overflow: hidden;
}

.validation-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 14px;
  padding: 15px 18px 13px;
  border-bottom: 1px solid var(--line);
}

.validation-title {
  display: flex;
  align-items: flex-start;
  gap: 10px;
  min-width: 0;
}

.validation-glyph {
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

.validation-title h2 {
  color: var(--ink-strong);
  font-size: 14px;
  font-weight: 720;
  letter-spacing: -0.02em;
  line-height: 1.3;
}

.validation-title p {
  margin-top: 3px;
  color: var(--muted);
  font-size: 11px;
  line-height: 1.45;
}

.validation-body {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 254px;
  gap: 0;
  align-items: stretch;
}

.check-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 0;
  padding: 4px 8px 4px 4px;
}

.check-item {
  display: flex;
  align-items: flex-start;
  gap: 9px;
  min-height: 70px;
  padding: 12px 11px;
  border-radius: 10px;
  transition: background-color 140ms ease;
}

.check-item:hover {
  background: var(--surface-muted);
}

.check-symbol {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex: none;
  width: 22px;
  height: 22px;
  margin-top: 1px;
  border-radius: 7px;
}

.check-item.is-pass .check-symbol {
  background: var(--success-soft);
  color: var(--success);
}

.check-item.is-warn .check-symbol {
  background: var(--warning-soft);
  color: var(--warning);
}

.check-copy {
  min-width: 0;
  flex: 1;
}

.check-title-row {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 8px;
}

.check-title-row strong {
  color: var(--ink);
  font-size: 11.5px;
  font-weight: 680;
  line-height: 1.35;
}

.check-value {
  flex: none;
  color: var(--ink-soft);
  font-family: var(--font-mono);
  font-size: 9.5px;
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
}

.check-copy p {
  margin-top: 3px;
  color: var(--muted);
  font-size: 10.2px;
  line-height: 1.5;
}

.validation-aside {
  display: flex;
  flex-direction: column;
  gap: 15px;
  border-left: 1px solid var(--line);
  background: linear-gradient(180deg, rgba(241, 245, 249, 0.7), rgba(255, 255, 255, 0.2));
  padding: 16px 17px;
}

.readiness-box {
  display: flex;
  align-items: center;
  gap: 12px;
  padding-bottom: 14px;
  border-bottom: 1px solid var(--line);
}

.score-ring {
  display: flex;
  align-items: center;
  justify-content: center;
  flex: none;
  width: 62px;
  height: 62px;
  border-radius: 50%;
}

.score-ring-inner {
  display: flex;
  align-items: baseline;
  justify-content: center;
  width: 48px;
  height: 48px;
  border-radius: 50%;
  background: var(--surface);
  color: var(--ink-strong);
  line-height: 1;
  padding-top: 16px;
}

.score-ring-inner strong {
  font-family: var(--font-mono);
  font-size: 18px;
  font-weight: 600;
  letter-spacing: -0.05em;
}

.score-ring-inner span {
  margin-left: 1px;
  color: var(--faint);
  font-size: 7.5px;
}

.readiness-copy {
  min-width: 0;
}

.readiness-eyebrow {
  display: block;
  color: var(--muted);
  font-size: 9px;
  font-weight: 720;
  letter-spacing: 0.08em;
  text-transform: uppercase;
}

.readiness-copy strong {
  display: block;
  margin-top: 2px;
  color: var(--ink);
  font-size: 12px;
  font-weight: 690;
  line-height: 1.35;
}

.readiness-copy p {
  margin-top: 2px;
  color: var(--muted);
  font-size: 9.5px;
  line-height: 1.45;
}

.advisory-list h3 {
  color: var(--ink-soft);
  font-size: 10px;
  font-weight: 720;
  letter-spacing: 0.075em;
  text-transform: uppercase;
}

.advisory-item {
  display: flex;
  align-items: flex-start;
  gap: 7px;
  margin-top: 9px;
}

.advisory-dot {
  flex: none;
  width: 6px;
  height: 6px;
  margin-top: 5px;
  border-radius: 50%;
  background: var(--sky);
}

.advisory-dot.is-warn {
  background: var(--gold);
}

.advisory-item strong {
  display: block;
  color: var(--ink);
  font-size: 10.8px;
  font-weight: 670;
  line-height: 1.4;
}

.advisory-item p {
  margin-top: 2px;
  color: var(--muted);
  font-size: 10px;
  line-height: 1.52;
}

.advisory-empty {
  display: flex;
  align-items: center;
  gap: 6px;
  margin-top: 8px;
  color: var(--muted);
  font-size: 10.5px;
}

@media (max-width: 1260px) {
  .validation-body {
    grid-template-columns: minmax(0, 1fr);
  }

  .validation-aside {
    flex-direction: row;
    align-items: flex-start;
    border-top: 1px solid var(--line);
    border-left: 0;
  }

  .readiness-box {
    flex: none;
    padding-bottom: 0;
    padding-right: 16px;
    border-right: 1px solid var(--line);
    border-bottom: 0;
    max-width: 230px;
  }

  .advisory-list {
    flex: 1;
    min-width: 0;
  }
}

@media (max-width: 760px) {
  .check-grid {
    grid-template-columns: minmax(0, 1fr);
    padding: 4px;
  }

  .validation-head {
    align-items: flex-start;
    flex-direction: column;
    padding: 13px;
  }

  .validation-aside {
    flex-direction: column;
    padding: 13px;
  }

  .readiness-box {
    padding-right: 0;
    padding-bottom: 12px;
    border-right: 0;
    border-bottom: 1px solid var(--line);
    max-width: none;
  }
}
</style>
