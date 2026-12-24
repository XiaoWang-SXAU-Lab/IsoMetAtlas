<script setup>
import { computed } from 'vue'
import {
  PhCheckCircle,
  PhInfo,
  PhShieldCheck,
  PhSparkle,
  PhWarningCircle,
} from '@phosphor-icons/vue'
import ChartCard from '../../components/charts/ChartCard.vue'
import MetricStrip from '../../components/MetricStrip.vue'
import DataTable from '../../components/DataTable.vue'
import { workspace } from '../../store/workspace'
import { axisZoom } from '../../charts/zoom'
import {
  baseGrid,
  categoryAxis,
  chartTheme,
  fontMono,
  fontSans,
  hexToRgba,
  legend,
  tooltip,
  valueAxis,
} from '../../charts/theme'
import { GROUP_COLORS, GROUP_LABELS, GROUP_ORDER, GROUP_SHORT } from '../../charts/groups'
import { fmtCompact, fmtInt, fmtNum } from '../../utils/format'

const samples = computed(() => workspace.samples)
const validation = computed(() => workspace.validation || { checks: [], advisories: [], score: 0 })
const checks = computed(() => validation.value.checks || [])
const advisories = computed(() => validation.value.advisories || [])
const passCount = computed(() => checks.value.filter((check) => check.status === 'pass').length)
const warnCount = computed(() => checks.value.filter((check) => check.status === 'warn' || check.status === 'warning').length)
const failedCount = computed(() => checks.value.filter((check) => check.status === 'fail' || check.status === 'failed').length)
const validationScore = computed(() => Math.round(Number(validation.value.score) || 0))

const totalGB = computed(() => samples.value.reduce((sum, sample) => sum + (Number(sample.sizeMB) || 0), 0) / 1024)
const totalMs1 = computed(() => samples.value.reduce((sum, sample) => sum + (Number(sample.ms1Scans) || 0), 0))
const totalMs2 = computed(() => samples.value.reduce((sum, sample) => sum + (Number(sample.ms2Scans) || 0), 0))
const groupCounts = computed(() => {
  const counts = {}
  for (const sample of samples.value) counts[sample.group] = (counts[sample.group] || 0) + 1
  return counts
})
const groupCaption = computed(() => {
  const c = groupCounts.value
  const parts = []
  if (c.QC) parts.push(`${c.QC} QC`)
  if (c.Blank) parts.push(`${c.Blank} blank`)
  if (c.IS) parts.push(`${c.IS} IS`)
  if ((c.C12 || 0) + (c.C13 || 0)) parts.push(`${(c.C12 || 0) + (c.C13 || 0)} labeled`)
  return parts.join(' · ')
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
    label: 'Real mzML runs',
    value: samples.value.length,
    unit: 'mzML',
    icon: 'file',
    tone: 'teal',
    caption: `${fmtNum(totalGB.value, 2)} GB · ${fmtInt(totalMs1.value)} MS1 / ${fmtInt(totalMs2.value)} MS2 scans`,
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
    caption: '4-run real subset ready for evidence review',
    trend: 'Real data',
    trendTone: 'teal',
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
        return `<div style="font-weight:700;margin-bottom:3px">${params.marker} ${params.name}</div><div style="font-family:${fontMono};font-size:11px;color:#e2e8f0">${params.value} real run${params.value === 1 ? '' : 's'} · ${pct}%</div>`
      },
    }),
    title: {
      text: String(total),
      subtext: 'real mzML runs',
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
        name: 'Real sample roles',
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

function sampleShort(sample) {
  if (sample.group === 'C12') return '¹²C leaf'
  if (sample.group === 'C13') return '¹³C leaf'
  if (sample.group === 'QC') return 'QC_01'
  if (sample.group === 'Blank') return 'BK_05'
  return sample.id
}

const acquisitionOption = computed(() => {
  const rows = samples.value
  return {
    animation: true,
    animationDuration: 900,
    animationEasing: 'cubicOut',
    tooltip: tooltip({
      trigger: 'axis',
      axisPointer: { type: 'shadow', shadowStyle: { color: 'rgba(15, 27, 51, .035)' } },
      formatter: (params) => {
        const index = params[0]?.dataIndex
        const sample = rows[index]
        if (!sample) return ''
        return `<div style="font-weight:700;margin-bottom:4px">${sample.id} · ${sample.group}</div>
          <div style="font-family:${fontMono};font-size:10.5px;line-height:1.75;color:#e2e8f0">
          MS1 ${fmtInt(sample.ms1Scans)} scans · MS2 ${fmtInt(sample.ms2Scans)} scans<br/>
          ${fmtNum(sample.sizeMB, 1)} MB · ${sample.fileName}
          </div>`
      },
    }),
    legend: legend({
      top: 0,
      right: 0,
      itemGap: 14,
      textStyle: { color: chartTheme.inkSoft, fontSize: 10, fontFamily: fontSans },
    }),
    grid: baseGrid({ left: 8, right: 42, top: 36, bottom: 42 }),
    xAxis: categoryAxis({
      data: rows.map((sample) => sampleShort(sample)),
      axisLabel: { color: chartTheme.inkSoft, fontSize: 10, fontFamily: fontSans, fontWeight: 600, margin: 10, interval: 0 },
    }),
    yAxis: valueAxis({
      axisLabel: { color: chartTheme.muted, fontSize: 9.5, fontFamily: fontMono, formatter: (value) => fmtCompact(value) },
    }),
    dataZoom: axisZoom({ x: true, y: true }),
    series: [
      {
        name: 'MS1 scans',
        type: 'bar',
        barMaxWidth: 24,
        barGap: '18%',
        itemStyle: {
          borderRadius: [6, 6, 2, 2],
          color: (params) => ({
            type: 'linear',
            x: 0,
            y: 0,
            x2: 0,
            y2: 1,
            colorStops: [
              { offset: 0, color: hexToRgba(GROUP_COLORS[rows[params.dataIndex]?.group] || chartTheme.ink, 0.94) },
              { offset: 1, color: hexToRgba(GROUP_COLORS[rows[params.dataIndex]?.group] || chartTheme.ink, 0.55) },
            ],
          }),
        },
        label: {
          show: true,
          position: 'top',
          distance: 4,
          formatter: (params) => fmtCompact(params.value),
          color: chartTheme.inkSoft,
          fontFamily: fontMono,
          fontSize: 8.5,
        },
        emphasis: { focus: 'series' },
        data: rows.map((sample) => Number(sample.ms1Scans) || 0),
      },
      {
        name: 'MS2 scans',
        type: 'bar',
        barMaxWidth: 24,
        itemStyle: { color: chartTheme.inkSoft, borderRadius: [6, 6, 2, 2], opacity: 0.72 },
        emphasis: { focus: 'series' },
        data: rows.map((sample) => Number(sample.ms2Scans) || 0),
      },
    ],
  }
})

const sampleRows = computed(() => samples.value)
const sampleColumns = [
  { key: 'id', label: 'Sample', width: 154, sortable: true },
  {
    key: 'group',
    label: 'Group',
    width: 82,
    badge: true,
    dot: true,
    badgeTone: (value) => ({
      C12: 'teal', C13: 'orange', QC: 'navy', Blank: 'muted', IS: 'violet', Unassigned: 'warning',
    }[value] || 'neutral'),
  },
  { key: 'tissue', label: 'Tissue', width: 72, sortable: true },
  { key: 'replicate', label: 'Rep', width: 48, align: 'right', format: (value) => (value == null ? '—' : value), sortType: 'number' },
  { key: 'injection', label: 'Inj.', width: 58, align: 'right', sortType: 'number' },
  { key: 'fileName', label: 'File', width: 184, mono: true },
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
    <div class="real-scope-banner" role="note">
      <span class="scope-badge">Real legacy export</span>
      <span>
        <strong>4-run negative-mode subset</strong> of the full-C18 study: BK_05, QC_01, soybean-C12-leaf-1, soybean-C13-leaf-1.
        The full 29-run manifest includes <code>ISNEG</code>; it is not part of this evidence export. All charts below show stored real results.
      </span>
    </div>

    <MetricStrip :items="metrics" label="Real project input summary" />

    <div class="chart-grid">
      <ChartCard
        class="col-span-5"
        title="Sample design"
        subtitle="Real sample roles in the 4-run legacy evidence subset"
        :option="compositionOption"
        height="318px"
        :zoomable="false"
        footnote="One pooled QC, one process blank and a single ¹²C / ¹³C leaf pair — the real legacy evidence subset."
        chart-aria-label="Donut chart of the real four-run sample design: one carbon-12 leaf, one carbon-13 leaf, one pooled QC and one blank sample"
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
        title="Acquisition depth"
        subtitle="Real MS1 / MS2 scan counts parsed from the four mzML runs"
        :option="acquisitionOption"
        height="354px"
        :footnote="`${fmtInt(totalMs1)} MS1 and ${fmtInt(totalMs2)} MS2 scans · ${fmtNum(totalGB, 2)} GB across the four real mzML files.`"
        chart-aria-label="Grouped bar chart of real MS1 and MS2 scan counts for the four samples: BK_05, QC_01, soybean-C12-leaf-1 and soybean-C13-leaf-1"
      />
    </div>

    <section class="validation-card surface-card" aria-labelledby="validation-title">
      <header class="validation-head">
        <div class="validation-title">
          <span class="validation-glyph" aria-hidden="true"><PhShieldCheck :size="18" weight="duotone" /></span>
          <div>
            <h2 id="validation-title">Real input validation report</h2>
            <p>File, role and scope checks computed for this real legacy export. Scan counts come from the actual mzML files.</p>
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
              <strong>{{ failedCount ? 'Review required' : 'Ready for evidence review' }}</strong>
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
      title="Real sample manifest"
      :subtitle="`${samples.length} real runs · legacy roles, native scan depth and mzML files from the evidence export`"
      :columns="sampleColumns"
      :rows="sampleRows"
      row-key="id"
      :height="280"
      :min-width="1110"
      export-name="isometatlas-real-sample-manifest"
      :initial-sort="{ key: 'injection', direction: 'asc' }"
      footnote="4-run real subset of the 29-run negative-mode C18 manifest; ISNEG and the remaining runs are outside this legacy evidence export."
    />
  </div>
</template>

<style scoped>
.real-scope-banner {
  display: flex;
  align-items: flex-start;
  gap: 10px;
  border: 1px solid rgba(37, 99, 235, 0.22);
  border-radius: 12px;
  background: linear-gradient(90deg, rgba(219, 234, 254, 0.78), rgba(255, 255, 255, 0.55));
  padding: 10px 13px;
  color: var(--ink-soft);
  font-size: 11px;
  line-height: 1.58;
}

.real-scope-banner code {
  border-radius: 4px;
  background: rgba(15, 27, 51, 0.06);
  padding: 1px 4px;
  font-family: var(--font-mono);
  font-size: 9.5px;
  color: var(--ink);
}

.real-scope-banner strong {
  color: var(--ink);
  font-weight: 680;
}

.scope-badge {
  flex: none;
  border-radius: var(--radius-pill);
  background: var(--teal-deep);
  padding: 3px 8px;
  color: #ffffff;
  font-size: 8.5px;
  font-weight: 750;
  letter-spacing: 0.06em;
  line-height: 1.5;
  text-transform: uppercase;
  white-space: nowrap;
}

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
  min-height: 68px;
  padding: 11px 11px;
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

  .real-scope-banner {
    flex-direction: column;
    gap: 6px;
  }
}
</style>
