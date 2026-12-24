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
  tooltip,
  valueAxis,
} from '../charts/theme'
import { ROLE_COLORS, ROLE_LABELS } from '../charts/groups'
import { fmtInt, fmtNum } from '../utils/format'

const data = computed(() => workspace.results.network || {})
const metrics = computed(() => data.value.metrics || {})
const graph = computed(() => data.value.graph || { nodes: [], links: [] })
const evidence = computed(() => data.value.evidence || [])
const sizeDist = computed(() => data.value.sizeDist || [])
const atlas = computed(() => data.value.atlas || [])
const rows = computed(() => data.value.table || [])
const selectedComponent = computed(() => rows.value[0]?.component || 'C-019')
const selectedRow = computed(() => rows.value.find((row) => row.component === selectedComponent.value) || rows.value[0] || {})

const ROLE_ORDER = ['seed', 'isotope', 'adduct', 'isf', 'recurrent']
const ROLE_SHORT = { seed: 'Seed', isotope: 'Isotope', adduct: 'Adduct', isf: 'ISF', recurrent: 'Recurrent' }
const EDGE_COLORS = {
  isotope: ROLE_COLORS.isotope,
  adduct: ROLE_COLORS.adduct,
  isf: ROLE_COLORS.isf,
  recurrent: ROLE_COLORS.recurrent,
}
const EVIDENCE_COLORS = {
  Isotope: ROLE_COLORS.isotope,
  Adduct: ROLE_COLORS.adduct,
  ISF: ROLE_COLORS.isf,
  'Recurrent ion': ROLE_COLORS.recurrent,
}

const metricCards = computed(() => [
  {
    label: 'Network components',
    value: fmtInt(metrics.value.components ?? 917),
    unit: 'components',
    icon: 'network',
    tone: 'teal',
    caption: `${fmtInt(metrics.value.features ?? 2096)} features retained in the co-elution network`,
  },
  {
    label: 'Core edges',
    value: fmtInt(metrics.value.coreEdges ?? 3412),
    unit: 'edges',
    icon: 'graph',
    tone: 'orange',
    caption: 'isotope · adduct · ISF · recurrent layers kept explicit',
  },
  {
    label: 'Largest component',
    value: metrics.value.largestComponent ?? 14,
    unit: 'features',
    icon: 'target',
    tone: 'violet',
    caption: 'one co-eluting cluster across the full network',
  },
  {
    label: 'Recurrent ions separated',
    value: fmtNum(metrics.value.recurrentIonsSeparated ?? 61.8, 1),
    unit: '%',
    icon: 'sparkle',
    tone: 'gold',
    caption: 'kept as a distinct layer — never merged into adducts',
  },
])

const graphLayout = computed(() => {
  const nodes = graph.value.nodes || []
  const groups = new Map()
  for (const node of nodes) {
    const component = node.component || 'unassigned'
    if (!groups.has(component)) groups.set(component, [])
    groups.get(component).push(node)
  }
  const selected = selectedComponent.value
  const orderedComponents = [...groups.keys()].sort((a, b) => {
    if (a === selected) return -1
    if (b === selected) return 1
    return (groups.get(b)?.length || 0) - (groups.get(a)?.length || 0)
  })
  const selectedCenter = [500, 280]
  const others = [
    [112, 126],
    [888, 126],
    [112, 420],
    [888, 420],
    [500, 66],
    [305, 74],
    [695, 74],
    [305, 486],
    [695, 486],
  ]
  const positions = new Map()
  orderedComponents.forEach((component, orderIndex) => {
    const groupNodes = groups.get(component) || []
    const isSelected = component === selected
    const center = isSelected ? selectedCenter : others[Math.min(orderIndex - 1, others.length - 1)] || [500, 280]
    const seed = groupNodes.find((node) => node.role === 'seed') || groupNodes[0]
    const ringNodes = groupNodes.filter((node) => node !== seed)
    if (seed) positions.set(seed.id, { x: center[0], y: center[1] })
    const radius = isSelected ? 95 : Math.min(74, 34 + groupNodes.length * 4.2)
    ringNodes.forEach((node, index) => {
      const angle = -Math.PI / 2 + (index * Math.PI * 2) / Math.max(1, ringNodes.length) + (isSelected ? 0.26 : 0)
      positions.set(node.id, {
        x: center[0] + Math.cos(angle) * radius,
        y: center[1] + Math.sin(angle) * radius,
      })
    })
  })
  return { positions, selected }
})

const graphOption = computed(() => {
  const nodes = graph.value.nodes || []
  const links = graph.value.links || []
  const { positions, selected } = graphLayout.value
  const roleBase = { seed: 25, isotope: 20, adduct: 17, isf: 14, recurrent: 12 }
  const categories = ROLE_ORDER.map((role) => ({
    name: ROLE_SHORT[role],
    itemStyle: { color: ROLE_COLORS[role] },
  }))
  const roleIndex = Object.fromEntries(ROLE_ORDER.map((role, index) => [role, index]))
  const graphNodes = nodes.map((node) => {
    const isFocus = node.component === selected
    const base = roleBase[node.role] || 14
    const pos = positions.get(node.id) || { x: 500, y: 280 }
    return {
      name: node.id,
      id: node.id,
      x: Number(pos.x.toFixed(1)),
      y: Number(pos.y.toFixed(1)),
      category: roleIndex[node.role] ?? 0,
      symbolSize: base + (isFocus ? 3 : 0) + Math.max(0, Math.min(4, ((Number(node.score) || 0.8) - 0.7) * 10)),
      itemStyle: {
        color: ROLE_COLORS[node.role] || chartColors.slate,
        borderColor: chartTheme.surface,
        borderWidth: isFocus ? 2 : 1.5,
        shadowBlur: isFocus ? 16 : 8,
        shadowColor: hexToRgba(ROLE_COLORS[node.role] || chartColors.slate, isFocus ? 0.34 : 0.18),
        opacity: isFocus ? 1 : 0.86,
      },
      label: {
        show: isFocus,
        position: 'bottom',
        distance: 5,
        formatter: node.id,
        color: chartTheme.inkSoft,
        fontFamily: fontMono,
        fontSize: 8.2,
        fontWeight: 500,
        backgroundColor: 'rgba(255, 255, 255, .78)',
        borderRadius: 3,
        padding: [1, 2],
      },
      emphasis: {
        scale: 1.3,
        label: {
          show: true,
          position: 'top',
          distance: 7,
          formatter: node.id,
          color: chartTheme.ink,
          fontFamily: fontMono,
          fontSize: 9,
          fontWeight: 600,
          backgroundColor: 'rgba(255, 255, 255, .95)',
          borderRadius: 5,
          padding: [3, 5],
        },
        itemStyle: { borderColor: chartTheme.ink, borderWidth: 2 },
      },
      node,
      component: node.component,
      role: node.role,
    }
  })
  const graphLinks = links.map((link) => {
    const color = EDGE_COLORS[String(link.type || '').toLowerCase()] || chartColors.slate
    const score = Number(link.score) || 0.75
    return {
      source: link.source,
      target: link.target,
      type: link.type,
      score: link.score,
      lineStyle: {
        color: hexToRgba(color, 0.7),
        width: 1 + score * 1.25,
        opacity: 0.82,
        curveness: 0.09,
      },
      emphasis: { lineStyle: { width: 3, opacity: 1 } },
    }
  })
  return {
    animation: true,
    animationDuration: 950,
    animationEasing: 'cubicOut',
    tooltip: tooltip({
      trigger: 'item',
      formatter: (params) => {
        if (params.dataType === 'edge') {
          const link = params.data || {}
          return `<div style="font-weight:700;margin-bottom:4px">${link.type || 'edge'} relation</div>
            <div style="font-family:${fontMono};font-size:10.5px;line-height:1.75;color:#e2e8f0">${link.source} → ${link.target}<br/>score ${fmtNum(link.score, 2)}</div>`
        }
        const node = params.data?.node
        if (!node) return ''
        return `<div style="font-weight:700;margin-bottom:4px">${params.marker} ${node.id}</div>
          <div style="font-family:${fontMono};font-size:10.5px;line-height:1.75;color:#e2e8f0">
          ${node.component} · ${ROLE_LABELS[node.role] || node.role}<br/>
          m/z ${fmtNum(node.mz, 4)} · RT ${fmtNum(node.rt, 2)} s<br/>
          relation score ${fmtNum(node.score, 2)}
          </div>`
      },
    }),
    series: [
      {
        type: 'graph',
        layout: 'none',
        roam: true,
        draggable: true,
        zoom: 0.9,
        scaleLimit: { min: 0.5, max: 4 },
        left: 6,
        right: 6,
        top: 6,
        bottom: 6,
        categories,
        data: graphNodes,
        links: graphLinks,
        edgeSymbol: ['none', 'none'],
        lineStyle: { color: 'source', opacity: 0.75 },
        label: { show: false },
        emphasis: {
          focus: 'adjacency',
          lineStyle: { width: 3, opacity: 1 },
          blurScope: 'coordinateSystem',
          itemStyle: { opacity: 1 },
        },
        blur: {
          itemStyle: { opacity: 0.24 },
          lineStyle: { opacity: 0.12 },
          label: { show: false },
        },
        animationDuration: 950,
        animationEasing: 'cubicOut',
      },
    ],
  }
})

const evidenceOption = computed(() => {
  const items = evidence.value
  const colors = items.map((item) => EVIDENCE_COLORS[item.type] || chartColors.slate)
  return {
    animation: true,
    animationDuration: 900,
    animationEasing: 'cubicOut',
    tooltip: tooltip({
      trigger: 'axis',
      axisPointer: { type: 'shadow', shadowStyle: { color: 'rgba(15, 27, 51, .035)' } },
      formatter: (params) => {
        const row = items[params[0]?.dataIndex]
        if (!row) return ''
        const total = items.reduce((sum, item) => sum + Number(item.count || 0), 0)
        return `<div style="font-weight:700;margin-bottom:4px">${params[0].marker} ${row.type}</div>
          <div style="font-family:${fontMono};font-size:10.5px;line-height:1.75;color:#e2e8f0">${fmtInt(row.count)} edges · ${fmtNum((row.count / Math.max(1, total)) * 100, 1)}%<br/>mean relation score ${fmtNum(row.meanScore, 2)}</div>`
      },
    }),
    grid: baseGrid({ left: 8, right: 52, top: 24, bottom: 42 }),
    xAxis: valueAxis({
      axisLabel: { color: chartTheme.muted, fontSize: 9.5, fontFamily: fontMono, formatter: (value) => fmtInt(value) },
      splitLine: { lineStyle: { color: chartTheme.grid, type: 'dashed' } },
    }),
    yAxis: categoryAxis({
      data: items.map((item) => item.type),
      inverse: true,
      axisLine: { show: false },
      axisLabel: { color: chartTheme.inkSoft, fontSize: 10.5, fontFamily: fontSans, fontWeight: 600, margin: 10 },
    }),
    dataZoom: axisZoom({ x: true, y: true }),
    series: [
      {
        name: 'Edges',
        type: 'bar',
        barMaxWidth: 20,
        itemStyle: {
          color: (params) => colors[params.dataIndex],
          borderRadius: [0, 7, 7, 0],
          shadowBlur: 9,
          shadowColor: 'rgba(15, 27, 51, .12)',
        },
        label: {
          show: true,
          position: 'right',
          distance: 6,
          formatter: (params) => fmtInt(params.value),
          color: chartTheme.inkSoft,
          fontFamily: fontMono,
          fontSize: 9,
        },
        emphasis: { itemStyle: { shadowBlur: 16, shadowColor: 'rgba(15, 27, 51, .24)' } },
        data: items.map((item) => Number(item.count)),
        animationDelay: (index) => index * 65,
      },
    ],
  }
})

const sizeOption = computed(() => {
  const items = sizeDist.value
  return {
    animation: true,
    animationDuration: 900,
    animationEasing: 'cubicOut',
    tooltip: tooltip({
      trigger: 'axis',
      axisPointer: { type: 'shadow', shadowStyle: { color: 'rgba(15, 27, 51, .035)' } },
      formatter: (params) => {
        const row = items[params[0]?.dataIndex]
        if (!row) return ''
        return `<div style="font-weight:700;margin-bottom:4px">${params[0].marker} ${row.size} feature${String(row.size) === '1' ? '' : 's'} per component</div>
          <div style="font-family:${fontMono};font-size:10.5px;color:#e2e8f0">${fmtInt(row.count)} components</div>`
      },
    }),
    grid: baseGrid({ left: 8, right: 20, top: 28, bottom: 42 }),
    xAxis: categoryAxis({
      data: items.map((row) => String(row.size)),
      axisLabel: { color: chartTheme.muted, fontFamily: fontMono, fontSize: 9.4, margin: 10 },
    }),
    yAxis: valueAxis({
      axisLabel: { color: chartTheme.muted, fontSize: 9.4, fontFamily: fontMono, formatter: (value) => fmtInt(value) },
    }),
    dataZoom: axisZoom({ x: true, y: true }),
    series: [
      {
        name: 'Components',
        type: 'bar',
        barMaxWidth: 26,
        itemStyle: {
          borderRadius: [6, 6, 3, 3],
          color: (params) => {
            const size = String(items[params.dataIndex]?.size || '')
            return size === '10+' || size === '9' || size === '8'
              ? chartColors.orange
              : {
                  type: 'linear',
                  x: 0,
                  y: 0,
                  x2: 0,
                  y2: 1,
                  colorStops: [
                    { offset: 0, color: hexToRgba(chartColors.teal, 0.94) },
                    { offset: 1, color: hexToRgba(chartColors.teal, 0.5) },
                  ],
                }
          },
        },
        label: {
          show: true,
          position: 'top',
          distance: 4,
          formatter: (params) => fmtInt(params.value),
          color: chartTheme.inkSoft,
          fontFamily: fontMono,
          fontSize: 8.5,
        },
        emphasis: { itemStyle: { shadowBlur: 14, shadowColor: 'rgba(15, 27, 51, .2)' } },
        data: items.map((row) => Number(row.count)),
        animationDelay: (index) => index * 45,
      },
    ],
  }
})

const atlasOption = computed(() => {
  const points = atlas.value
  const roleSize = { seed: 15, isotope: 11, adduct: 9, isf: 8, recurrent: 7 }
  const series = ROLE_ORDER.map((role) => {
    const rolePoints = points.filter((point) => point.role === role)
    if (!rolePoints.length) return null
    return {
      name: ROLE_SHORT[role],
      type: 'scatter',
      symbol: 'circle',
      symbolSize: (value, params) => {
        const point = params?.data?.point
        return point?.selected ? (roleSize[role] || 8) + 4 : roleSize[role] || 8
      },
      itemStyle: {
        color: hexToRgba(ROLE_COLORS[role], 0.82),
        borderColor: chartTheme.surface,
        borderWidth: 1.1,
        shadowBlur: 7,
        shadowColor: hexToRgba(ROLE_COLORS[role], 0.24),
      },
      emphasis: { scale: 1.4, focus: 'series' },
      data: rolePoints.map((point) => ({ name: point.component, value: [point.rt, point.mz], point })),
      animationDuration: 850,
      animationEasing: 'cubicOut',
    }
  }).filter(Boolean)
  return {
    animation: true,
    animationDuration: 900,
    animationEasing: 'cubicOut',
    color: ROLE_ORDER.map((role) => ROLE_COLORS[role]),
    tooltip: tooltip({
      trigger: 'item',
      formatter: (params) => {
        const point = params.data?.point
        if (!point) return ''
        return `<div style="font-weight:700;margin-bottom:4px">${params.marker} ${point.component} · ${ROLE_LABELS[point.role] || point.role}${point.selected ? ' · selected' : ''}</div>
          <div style="font-family:${fontMono};font-size:10.5px;line-height:1.75;color:#e2e8f0">RT ${fmtNum(point.rt, 2)} s · m/z ${fmtNum(point.mz, 4)}</div>`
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
      axisLabel: { color: chartTheme.muted, fontSize: 9.3, fontFamily: fontMono, formatter: (value) => `${fmtNum(value, 0)} s` },
    }),
    yAxis: valueAxis({
      scale: true,
      axisLabel: { color: chartTheme.muted, fontSize: 9.3, fontFamily: fontMono, formatter: (value) => fmtNum(value, 0) },
    }),
    dataZoom: axisZoom({ x: true, y: true }),
    series,
  }
})

const evidenceInsight = computed(() => {
  const items = evidence.value
  if (!items.length) return ''
  const largest = items.reduce((best, item) => (Number(item.count) > Number(best.count) ? item : best), items[0])
  const strongest = items.reduce((best, item) => (Number(item.meanScore) > Number(best.meanScore) ? item : best), items[0])
  return `${largest.type} edges contribute the most links (${fmtInt(largest.count)}), while ${String(strongest.type).toLowerCase()} edges carry the highest mean relation score (${fmtNum(strongest.meanScore, 2)}).`
})
const sizeInsight = computed(() => {
  const items = sizeDist.value
  if (!items.length) return ''
  const large = items.filter((item) => ['8', '9', '10+'].includes(String(item.size)))
  const largeCount = large.reduce((sum, item) => sum + Number(item.count || 0), 0)
  return `${fmtInt(items.reduce((sum, item) => sum + Number(item.count || 0), 0))} components in total; ${fmtInt(largeCount)} sit in the 8+ feature tail.`
})
const atlasInsight = computed(() => `${selectedComponent.value} is the highlighted cluster; larger, fully opaque points belong to it. Hover any node to inspect its component, m/z and retention time.`)

const networkColumns = [
  { key: 'rank', label: '#', width: 42, align: 'right', sortType: 'number' },
  { key: 'component', label: 'Component', width: 84, mono: true },
  { key: 'seed', label: 'Seed feature', width: 110, mono: true },
  { key: 'nodes', label: 'Nodes', width: 58, align: 'right', sortType: 'number' },
  { key: 'edges', label: 'Edges', width: 58, align: 'right', sortType: 'number' },
  { key: 'evidence', label: 'Evidence mix', width: 260 },
  { key: 'mzRange', label: 'm/z range', width: 152, mono: true },
  { key: 'rtWindow', label: 'RT window', width: 118, mono: true },
  { key: 'score', label: 'Score', width: 62, align: 'right', mono: true, sortType: 'number', format: (value) => fmtNum(value, 2) },
  {
    key: 'annotation',
    label: 'Annotation',
    width: 136,
    badge: true,
    badgeTone: (value) => {
      const text = String(value || '').toLowerCase()
      if (text.includes('unresolved') || text.includes('unknown') || text === '—' || text === '') return 'muted'
      if (text.includes('candidate')) return 'gold'
      return 'teal'
    },
  },
]
</script>

<template>
  <div class="stage-stack">
    <MetricStrip :items="metricCards" label="Feature network summary" />

    <div class="chart-grid">
      <ChartCard
        class="col-span-8"
        title="Co-elution network"
        subtitle="Representative components shown · node colour = evidence role · C-019 in focus"
        :option="graphOption"
        height="386px"
        chart-aria-label="Force-directed style network of six representative feature components, with the selected sucrose component C-019 highlighted and labelled"
      >
        <template #legend>
          <div class="network-legend">
            <span v-for="role in ROLE_ORDER" :key="role" class="legend-chip">
              <i :style="{ background: ROLE_COLORS[role] }" aria-hidden="true"></i>
              {{ ROLE_LABELS[role] }}
            </span>
            <span class="legend-note">Edges inherit their relation colour</span>
          </div>
        </template>
        <template #footer>
          <p class="graph-hint">Scroll to zoom · drag to pan · drag nodes to arrange · hover for m/z, RT and score · reset restores the layout.</p>
        </template>
      </ChartCard>

      <ChartCard
        class="col-span-4"
        title="Evidence mix"
        subtitle="Core edges by relation type · full network"
        :option="evidenceOption"
        height="386px"
        :footnote="evidenceInsight"
        chart-aria-label="Horizontal bar chart of core network edge counts by evidence type: isotope, adduct, in-source fragment and recurrent ion"
      />
    </div>

    <div class="chart-grid">
      <ChartCard
        class="col-span-5"
        title="Component sizes"
        subtitle="Components by feature count · full 917-component network"
        :option="sizeOption"
        height="322px"
        :footnote="sizeInsight"
        chart-aria-label="Bar chart of component counts by number of features per component, showing a long tail of large components"
      />
      <ChartCard
        class="col-span-7"
        title="Feature atlas · RT × m/z"
        subtitle="Network nodes mapped into retention time and mass space · colour = evidence role"
        :option="atlasOption"
        height="322px"
        :footnote="atlasInsight"
        chart-aria-label="Scatter plot of network features in retention time and m/z space, coloured by evidence role and highlighting nodes from the selected component"
      />
    </div>

    <DataTable
      title="Network components"
      subtitle="Top 14 components · 917 components and 2,096 features in the full network"
      :columns="networkColumns"
      :rows="rows"
      row-key="component"
      :highlight-key="selectedComponent"
      :height="388"
      :min-width="1120"
      export-name="isometatlas-network-components"
      :initial-sort="{ key: 'rank', direction: 'asc' }"
      :footnote="`${selectedComponent} (${selectedRow.seed || 'seed'}) is the highlighted component carried into metabolite annotation.`"
    />
  </div>
</template>

<style scoped>
.network-legend {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 5px 12px;
  color: var(--muted);
  font-size: 9.8px;
}

.legend-chip {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  white-space: nowrap;
}

.legend-chip i {
  width: 7px;
  height: 7px;
  border-radius: 50%;
}

.legend-note {
  margin-left: auto;
  color: var(--faint);
  font-size: 9px;
}

.graph-hint {
  color: var(--faint);
  font-size: 9.5px;
  line-height: 1.5;
}
</style>
