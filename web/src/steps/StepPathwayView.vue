<script setup>
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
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
  tooltip,
  valueAxis,
} from '../charts/theme'
import { fmtInt, fmtNum, fmtSci } from '../utils/format'

/* ------------------------------------------------------------------------- */
/* Data — every value is read from the workspace result, never mutated.      */
/* ------------------------------------------------------------------------- */
const data = computed(() => workspace.results.pathway || {})
const metrics = computed(() => data.value.metrics || {})
const enrichment = computed(() => data.value.enrichment || [])
const classes = computed(() => data.value.classes || [])
const sankey = computed(() => data.value.sankey || { nodes: [], links: [] })
const annotationMetrics = computed(() => workspace.results.annotation?.metrics || {})

const annotatedTotal = computed(
  () => Number(metrics.value.annotatedMetabolites ?? annotationMetrics.value.annotatedComponents ?? 0),
)
const mappedCount = computed(() => Number(metrics.value.pathwayMapped ?? 0))
const mappedPct = computed(() =>
  annotatedTotal.value ? (mappedCount.value / annotatedTotal.value) * 100 : 0,
)
const significantCount = computed(
  () => enrichment.value.filter((row) => Number(row.fdr) < 0.05).length,
)
const topRow = computed(() => {
  const name = metrics.value.topPathway
  return (
    enrichment.value.find((row) => row.pathway === name) ||
    enrichment.value[0] ||
    {}
  )
})

// Narrow viewports need lower axis-label density and a squarer treemap so the
// small-class tiles stay wide enough to carry their names.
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
  const top = topRow.value
  const total = enrichment.value.length
  return [
    {
      label: 'Annotated metabolites',
      value: fmtInt(annotatedTotal.value),
      unit: 'metabolites',
      icon: 'flask',
      tone: 'teal',
      trend: `${fmtNum(mappedPct.value, 1)}%`,
      trendTone: 'teal',
      caption: `${fmtInt(mappedCount.value)} mapped to KEGG pathways`,
    },
    {
      label: 'Significant pathways',
      value: fmtInt(significantCount.value || metrics.value.significantPathways || 0),
      unit: 'pathways',
      icon: 'sparkle',
      tone: 'orange',
      caption: `BH FDR < 0.05 · ${total} pathways tested`,
    },
    {
      label: 'Metabolite classes',
      value: fmtInt(metrics.value.classCount ?? classes.value.length),
      unit: 'classes',
      icon: 'tree',
      tone: 'gold',
      caption: `ClassyFire taxonomy · ${fmtInt(annotatedTotal.value)} metabolites assigned`,
    },
    {
      label: 'Top enriched pathway',
      value: top.hits != null ? fmtInt(top.hits) : '—',
      unit: 'hits',
      icon: 'path',
      tone: 'violet',
      trend: top.fdr != null ? `FDR ${fmtSci(top.fdr, 1)}` : '',
      trendTone: 'good',
      caption: top.pathway
        ? `${top.pathway} · RF ${fmtNum(top.richFactor, 3)}`
        : 'No enriched pathway available',
    },
  ]
})

/* ------------------------------------------------------------------------- */
/* Class colour system — shared by the treemap, Sankey and legends            */
/* ------------------------------------------------------------------------- */
const CLASS_SOFT = [
  '#93c5fd',
  '#e2e8f0',
  '#e2e8f0',
  '#e2e8f0',
  '#dbeafe',
  '#ffe4e6',
  '#e2e8f0',
  '#e2e8f0',
  '#e2e8f0',
  '#e2e8f0',
  '#e2e8f0',
]
const CLASS_STRONG = [
  '#2563eb',
  '#d97706',
  '#b45309',
  '#60a5fa',
  '#3b82f6',
  '#dc2626',
  '#059669',
  '#d97706',
  '#2563eb',
  '#7c3aed',
  '#3b82f6',
]
const PATHWAY_NODE_COLORS = [
  '#1e3a6b',
  '#1e3a6b',
  '#2563eb',
  '#3b82f6',
  '#3b82f6',
  '#3b82f6',
  '#3b82f6',
  '#60a5fa',
]

const classColorIndex = computed(() => {
  const map = new Map()
  classes.value.forEach((entry, index) => map.set(entry.name, index))
  return map
})

function classSoft(name) {
  const index = classColorIndex.value.get(name)
  return index == null ? '#e2e8f0' : CLASS_SOFT[index % CLASS_SOFT.length]
}

function classStrong(name) {
  const index = classColorIndex.value.get(name)
  return index == null ? chartColors.slate : CLASS_STRONG[index % CLASS_STRONG.length]
}

const topClasses = computed(() => classes.value.slice(0, 3))

const treemapInsight = computed(() => {
  const list = classes.value
  const total = list.reduce((sum, entry) => sum + (Number(entry.count) || 0), 0)
  if (!list.length || !total) return ''
  const top = list.slice(0, 3)
  const covered = top.reduce((sum, entry) => sum + (Number(entry.count) || 0), 0)
  return `${top.map((entry) => entry.name).join(', ')} cover ${fmtInt(covered)} of ${fmtInt(total)} metabolites (${fmtNum((covered / total) * 100, 1)}%).`
})

/* ------------------------------------------------------------------------- */
/* KEGG pathway enrichment — bubble dot plot                                  */
/* ------------------------------------------------------------------------- */
const FDR_MIN_LOG = 1
const FDR_MAX_LOG = 9
const FDR_STOPS = ['#f1f5f9', '#93c5fd', '#3b82f6', '#2563eb', '#d97706']

const fdrLog = (value) => -Math.log10(Math.max(Number(value) || 1e-300, 1e-300))

const bubbleRows = computed(() =>
  enrichment.value.map((row, index) => ({
    ...row,
    index,
    logFdr: fdrLog(row.fdr),
    significant: Number(row.fdr) < 0.05,
  })),
)

const bubbleNames = computed(() => bubbleRows.value.map((row) => row.pathway))
const nsNames = computed(
  () => new Set(bubbleRows.value.filter((row) => !row.significant).map((row) => row.pathway)),
)
const fdrRange = computed(() => {
  const values = enrichment.value.map((row) => Number(row.fdr)).filter(Number.isFinite)
  if (!values.length) return { min: 0, max: 1 }
  return { min: Math.min(...values), max: Math.max(...values) }
})
const hitRange = computed(() => {
  const values = enrichment.value.map((row) => Number(row.hits)).filter(Number.isFinite)
  if (!values.length) return { min: 0, max: 1 }
  return { min: Math.min(...values), max: Math.max(...values) }
})

const bubbleInsight = computed(() => {
  const top = topRow.value
  if (!top.pathway) return ''
  return `${top.pathway} leads (RF ${fmtNum(top.richFactor, 3)} · ${fmtInt(top.hits)} hits · FDR ${fmtSci(top.fdr, 1)}); ${significantCount.value} of ${enrichment.value.length} pathways clear BH FDR < 0.05.`
})

function bubbleTooltip(params) {
  const row = params.data || {}
  if (!row.pathway) return ''
  const significant = row.significant
  const lead = Array.isArray(row.metabolites) ? row.metabolites : []
  const shown = lead.slice(0, 4)
  const more = lead.length - shown.length
  const fdrColor = significant ? '#fbbf24' : '#e2e8f0'
  return [
    `<div style="min-width:236px;max-width:326px;white-space:normal">`,
    `<div style="font-weight:700;font-size:12.5px;color:#f8fafc;line-height:1.4">${escapeHtml(row.pathway)}</div>`,
    `<div style="font-size:9.5px;color:#60a5fa;margin-bottom:5px">${escapeHtml(row.id)} · ${escapeHtml(row.category)}</div>`,
    tipRow('Hits / pathway size', `${fmtInt(row.hits)} / ${fmtInt(row.pathwaySize)}`, '#f1f5f9'),
    tipRow('Rich factor', fmtNum(row.richFactor, 3), '#f1f5f9'),
    tipRow('p-value', fmtSci(row.pValue, 2), '#f1f5f9'),
    tipRow('BH FDR', fmtSci(row.fdr, 2), fdrColor),
    tipRow('Dominant class', escapeHtml(row.metaboliteClass || '—'), '#f1f5f9'),
    `<div style="margin-top:5px;padding-top:5px;border-top:1px solid rgba(226, 232, 240, .14);font-size:10px;line-height:1.55;color:#e2e8f0">${tipDot(fdrColor)}<strong style="color:${fdrColor};font-weight:700">${significant ? 'Significant' : 'Not significant'}</strong> · FDR ${significant ? '< 0.05' : '≥ 0.05'}</div>`,
    shown.length
      ? `<div style="margin-top:3px;font-size:10px;line-height:1.55;color:#93c5fd">Leading metabolites: ${escapeHtml(shown.join(', '))}${more > 0 ? ` <span style="color:#60a5fa">+${more} more</span>` : ''}</div>`
      : '',
    `</div>`,
  ].join('')
}

const bubbleOption = computed(() => {
  const rows = bubbleRows.value
  const hitSize = (value) => 6 + Math.sqrt(Math.max(0, Number(value[2]) || 0)) * 1.72

  const toItem = (row) => ({
    name: row.pathway,
    value: [Number(row.richFactor) || 0, row.pathway, Number(row.hits) || 0, row.logFdr],
    id: row.id,
    pathway: row.pathway,
    category: row.category,
    metaboliteClass: row.metaboliteClass,
    hits: row.hits,
    pathwaySize: row.pathwaySize,
    richFactor: row.richFactor,
    pValue: row.pValue,
    fdr: row.fdr,
    metabolites: row.metabolites,
    significant: row.significant,
  })

  const significantSeries = {
    name: 'FDR < 0.05',
    type: 'scatter',
    symbol: 'circle',
    z: 5,
    symbolSize: hitSize,
    itemStyle: { borderColor: '#ffffff', borderWidth: 1.25, opacity: 0.95 },
    emphasis: {
      scale: 1.32,
      itemStyle: {
        borderColor: '#ffffff',
        borderWidth: 2,
        shadowBlur: 16,
        shadowColor: 'rgba(15, 27, 51, 0.24)',
      },
    },
    data: rows.filter((row) => row.significant).map(toItem),
    animationDuration: 900,
    animationEasing: 'cubicOut',
  }

  const notSignificantSeries = {
    name: 'FDR ≥ 0.05',
    type: 'scatter',
    symbol: 'circle',
    z: 4,
    symbolSize: hitSize,
    itemStyle: { borderColor: '#94a3b8', borderWidth: 1.2, opacity: 0.66 },
    emphasis: {
      scale: 1.32,
      itemStyle: {
        borderColor: '#3b82f6',
        borderWidth: 1.6,
        opacity: 0.95,
        shadowBlur: 12,
        shadowColor: 'rgba(15, 27, 51, 0.18)',
      },
    },
    data: rows.filter((row) => !row.significant).map(toItem),
    animationDuration: 900,
    animationEasing: 'cubicOut',
  }

  return {
    animation: true,
    animationDuration: 900,
    animationEasing: 'cubicOut',
    tooltip: tooltip({ trigger: 'item', formatter: bubbleTooltip }),
    // Colour encodes -log10(BH FDR); the legend slot shows the mapping in HTML.
    visualMap: {
      show: false,
      type: 'continuous',
      seriesIndex: [0, 1],
      dimension: 3,
      min: FDR_MIN_LOG,
      max: FDR_MAX_LOG,
      hoverLink: false,
      inRange: { color: FDR_STOPS },
      outOfRange: { color: [FDR_STOPS[0]] },
    },
    grid: baseGrid({ left: 10, right: 44, top: 18, bottom: 66 }),
    xAxis: valueAxis({
      min: 0,
      max: 0.5,
      interval: compactWidth.value ? 0.2 : 0.1,
      axisLabel: {
        color: chartTheme.muted,
        fontSize: 9.5,
        fontFamily: fontMono,
        margin: 8,
        hideOverlap: true,
        formatter: (value) => Number(value).toFixed(2),
      },
      name: 'Rich factor (hits / pathway size)',
      nameLocation: 'middle',
      nameGap: 30,
      nameTextStyle: { color: chartTheme.muted, fontSize: 9.5, fontFamily: fontSans, fontWeight: 600 },
    }),
    yAxis: categoryAxis({
      data: bubbleNames.value,
      inverse: true,
      axisLabel: {
        color: chartTheme.inkSoft,
        fontSize: 10,
        fontFamily: fontSans,
        fontWeight: 500,
        margin: 9,
        interval: 0,
        hideOverlap: false,
        formatter: (value) => (nsNames.value.has(value) ? `${value} {ns|ns}` : value),
        rich: {
          ns: {
            color: chartTheme.faint,
            fontSize: 8,
            fontFamily: fontMono,
            fontWeight: 600,
            padding: [0, 0, 0, 5],
          },
        },
      },
      axisLine: { lineStyle: { color: chartTheme.axis } },
    }),
    dataZoom: axisZoom({ x: true, y: true }),
    series: [significantSeries, notSignificantSeries],
  }
})

/* ------------------------------------------------------------------------- */
/* Metabolite class composition — treemap                                     */
/* ------------------------------------------------------------------------- */
const treemapOption = computed(() => {
  const list = classes.value
  const total = list.reduce((sum, entry) => sum + (Number(entry.count) || 0), 0) || 1
  const treemapData = list.map((entry, index) => ({
    name: entry.name,
    value: Number(entry.count) || 0,
    count: Number(entry.count) || 0,
    itemStyle: { color: CLASS_SOFT[index % CLASS_SOFT.length] },
  }))

  return {
    animation: true,
    animationDuration: 900,
    animationEasing: 'cubicOut',
    tooltip: tooltip({
      trigger: 'item',
      formatter: (params) => {
        const value = Number(params.value) || 0
        const pct = total ? ((value / total) * 100).toFixed(1) : '0.0'
        return [
          '<div style="min-width:186px">',
          `<div style="font-weight:700;font-size:12.5px;color:#f8fafc">${escapeHtml(params.name)}</div>`,
          '<div style="font-size:10px;color:#60a5fa;margin-bottom:4px">ClassyFire chemical class</div>',
          tipRow('Annotated metabolites', fmtInt(value), '#f1f5f9'),
          tipRow('Share of annotated set', `${pct}%`, '#f1f5f9'),
          '</div>',
        ].join('')
      },
    }),
    series: [
      {
        name: 'Metabolite classes',
        type: 'treemap',
        roam: false,
        nodeClick: false,
        breadcrumb: { show: false },
        left: 2,
        right: 2,
        top: 2,
        bottom: 2,
        squareRatio: compactWidth.value ? 1.0 : 1.9,
        itemStyle: {
          borderColor: '#ffffff',
          borderWidth: 2.5,
          gapWidth: 2,
          borderRadius: 6,
        },
        label: {
          show: true,
          position: 'insideTopLeft',
          padding: [6, 5, 3, 5],
          overflow: 'truncate',
          formatter: (params) => {
            const pct = total ? ((Number(params.value) / total) * 100).toFixed(1) : '0.0'
            return `{name|${params.name}}\n{meta|${fmtInt(params.value)}}{unit|  ·  ${pct}%}`
          },
          rich: {
            name: {
              color: '#0f1b33',
              fontSize: 9.6,
              fontWeight: 680,
              fontFamily: fontSans,
              lineHeight: 13,
            },
            meta: {
              color: '#0f1b33',
              fontSize: 9.6,
              fontWeight: 720,
              fontFamily: fontMono,
              lineHeight: 13,
            },
            unit: {
              color: '#1e3a6b',
              fontSize: 8,
              fontWeight: 600,
              fontFamily: fontMono,
              lineHeight: 13,
            },
          },
        },
        emphasis: {
          itemStyle: {
            shadowBlur: 14,
            shadowColor: 'rgba(15, 27, 51, 0.2)',
            borderColor: '#ffffff',
          },
        },
        data: treemapData,
        animationDuration: 900,
        animationEasing: 'cubicOut',
      },
    ],
  }
})

/* ------------------------------------------------------------------------- */
/* Class → pathway Sankey                                                     */
/* ------------------------------------------------------------------------- */
const sankeyClassNodes = computed(
  () => (sankey.value.nodes || []).filter((node) => node.kind === 'class'),
)
const sankeyPathwayNodes = computed(
  () => (sankey.value.nodes || []).filter((node) => node.kind === 'pathway'),
)
const sankeyOption = computed(() => {
  const raw = sankey.value || {}
  const nodes = raw.nodes || []
  const links = raw.links || []
  const classNames = sankeyClassNodes.value.map((node) => node.name)
  const pathwayNames = sankeyPathwayNodes.value.map((node) => node.name)

  const flowForNode = (name, isClass) => {
    if (isClass) {
      return links.filter((link) => link.source === name).reduce((sum, link) => sum + (Number(link.value) || 0), 0)
    }
    return links.filter((link) => link.target === name).reduce((sum, link) => sum + (Number(link.value) || 0), 0)
  }

  const graphNodes = nodes.map((node) => {
    const isClass = node.kind === 'class'
    const classIndex = classNames.indexOf(node.name)
    const pathwayIndex = pathwayNames.indexOf(node.name)
    const color = isClass
      ? classStrong(node.name)
      : PATHWAY_NODE_COLORS[(pathwayIndex >= 0 ? pathwayIndex : 0) % PATHWAY_NODE_COLORS.length]
    return {
      name: node.name,
      kind: node.kind,
      depth: isClass ? 0 : 1,
      itemStyle: { color, borderWidth: 0 },
      label: {
        show: true,
        position: isClass ? 'left' : 'right',
        align: isClass ? 'right' : 'left',
        distance: 10,
        color: isClass ? chartTheme.ink : chartTheme.inkSoft,
        fontSize: 10.5,
        fontFamily: fontSans,
        fontWeight: isClass ? 650 : 500,
        lineHeight: 13,
        width: isClass ? 104 : 224,
        overflow: 'truncate',
      },
      emphasis: {
        label: { fontWeight: 700, color: chartTheme.ink },
      },
      _className: isClass ? node.name : undefined,
    }
  })

  const graphLinks = links.map((link) => ({
    source: link.source,
    target: link.target,
    value: Number(link.value) || 0,
  }))

  return {
    animation: true,
    animationDuration: 1000,
    animationEasing: 'cubicOut',
    tooltip: tooltip({
      trigger: 'item',
      formatter: (params) => {
        if (params.dataType === 'edge') {
          const edge = params.data || {}
          return [
            '<div style="min-width:204px">',
            `<div style="font-weight:700;font-size:12px;color:#f8fafc;line-height:1.45">${escapeHtml(edge.source)} <span style="color:#60a5fa">→</span> ${escapeHtml(edge.target)}</div>`,
            '<div style="font-size:10px;color:#60a5fa;margin-bottom:4px">Dominant class → KEGG pathway</div>',
            tipRow('Mapped flow', `${fmtInt(edge.value)} metabolites`, '#f1f5f9'),
            '</div>',
          ].join('')
        }
        const name = params.name || params.data?.name || ''
        const node = nodes.find((entry) => entry.name === name) || {}
        const isClass = node.kind === 'class'
        const flow = flowForNode(name, isClass)
        const connected = isClass
          ? new Set(links.filter((link) => link.source === name).map((link) => link.target)).size
          : new Set(links.filter((link) => link.target === name).map((link) => link.source)).size
        const detail = isClass
          ? tipRow('Pathways reached', `${connected} of ${pathwayNames.length}`, '#f1f5f9')
          : tipRow('Classes feeding', `${connected} of ${classNames.length}`, '#f1f5f9')
        return [
          '<div style="min-width:190px;max-width:280px;white-space:normal">',
          `<div style="font-weight:700;font-size:12.5px;color:#f8fafc;line-height:1.4">${escapeHtml(name)}</div>`,
          `<div style="font-size:10px;color:#60a5fa;margin-bottom:4px">${isClass ? 'Dominant chemical class' : 'KEGG pathway'}</div>`,
          tipRow('Mapped flow', `${fmtInt(flow)} metabolites`, '#f1f5f9'),
          detail,
          '</div>',
        ].join('')
      },
    }),
    series: [
      {
        name: 'Class → pathway flows',
        type: 'sankey',
        left: 132,
        right: 244,
        top: 14,
        bottom: 12,
        nodeWidth: 12,
        nodeGap: 13,
        nodeAlign: 'justify',
        layoutIterations: 12,
        orient: 'horizontal',
        draggable: false,
        emphasis: {
          focus: 'adjacency',
          lineStyle: { opacity: 0.5 },
        },
        lineStyle: {
          color: 'gradient',
          curveness: 0.5,
          opacity: 0.26,
        },
        label: {
          show: true,
          color: chartTheme.inkSoft,
          fontSize: 10.5,
          fontFamily: fontSans,
        },
        data: graphNodes,
        links: graphLinks,
        animationDuration: 1000,
        animationEasing: 'cubicOut',
      },
    ],
  }
})

const sankeyInsight = computed(() => {
  const links = sankey.value.links || []
  if (!links.length) return ''
  const total = links.reduce((sum, link) => sum + (Number(link.value) || 0), 0)
  const byTarget = new Map()
  const bySource = new Map()
  for (const link of links) {
    const value = Number(link.value) || 0
    byTarget.set(link.target, (byTarget.get(link.target) || 0) + value)
    bySource.set(link.source, (bySource.get(link.source) || 0) + value)
  }
  const [topTarget, topTargetValue] = [...byTarget.entries()].sort((a, b) => b[1] - a[1])[0] || []
  const [topSource] = [...bySource.entries()].sort((a, b) => b[1] - a[1])[0] || []
  if (!topTarget || !topSource) return ''
  const topSourceTargets = new Set(
    links.filter((link) => link.source === topSource).map((link) => link.target),
  ).size
  return `${topTarget} is the widest sink (${fmtInt(topTargetValue)} of ${fmtInt(total)} flow units); ${topSource} feeds ${topSourceTargets} of the ${byTarget.size} pathways shown.`
})

/* ------------------------------------------------------------------------- */
/* Evidence table                                                             */
/* ------------------------------------------------------------------------- */
const leadingMetabolites = (value) => {
  const list = Array.isArray(value) ? value : []
  if (!list.length) return '—'
  const shown = list.slice(0, 4).join(', ')
  return list.length > 4 ? `${shown}  +${list.length - 4}` : shown
}

const pathwayColumns = [
  { key: 'id', label: 'Map ID', width: 88, mono: true, sortable: false },
  { key: 'pathway', label: 'Pathway', width: 250 },
  { key: 'metaboliteClass', label: 'Dominant class', width: 132 },
  { key: 'hits', label: 'Hits', width: 60, align: 'right', mono: true, sortType: 'number' },
  { key: 'pathwaySize', label: 'Pathway size', width: 100, align: 'right', mono: true, sortType: 'number' },
  {
    key: 'richFactor',
    label: 'Rich factor',
    width: 92,
    align: 'right',
    mono: true,
    sortType: 'number',
    format: (value) => fmtNum(value, 3),
  },
  {
    key: 'pValue',
    label: 'p-value',
    width: 96,
    align: 'right',
    mono: true,
    sortType: 'number',
    format: (value) => fmtSci(value, 2),
  },
  {
    key: 'fdr',
    label: 'FDR',
    width: 104,
    align: 'right',
    mono: true,
    badge: true,
    badgeTone: (value) => (Number(value) < 0.05 ? 'success' : 'muted'),
    format: (value) => fmtSci(value, 2),
    sortType: 'number',
  },
  {
    key: 'metabolites',
    label: 'Leading metabolites',
    width: 320,
    sortable: false,
    format: leadingMetabolites,
  },
]

const tableSubtitle = computed(
  () => `Hypergeometric over-representation · BH-adjusted · ${fmtInt(mappedCount.value)} mapped metabolites`,
)
const highlightPathwayId = computed(() => enrichment.value[0]?.id || null)
</script>

<template>
  <div class="stage-stack pathway-view">
    <MetricStrip :items="metricCards" label="Functional and pathway annotation summary" />

    <!-- Row 1 — enrichment bubble plot + chemical class treemap ---------- -->
    <div class="chart-grid">
      <ChartCard
        class="col-span-7"
        title="KEGG pathway enrichment"
        subtitle="Over-representation analysis · bubble size = hits · colour = BH FDR"
        :option="bubbleOption"
        height="420px"
        :badge="`${enrichment.length} pathways`"
        :footnote="bubbleInsight"
        chart-aria-label="Bubble dot plot of KEGG pathway over-representation: pathways on the vertical axis, rich factor on the horizontal axis, bubble size proportional to hits and colour mapped to Benjamini-Hochberg FDR from pale teal to orange. Flavonoid biosynthesis is the most significant pathway."
      >
        <template #legend>
          <div class="pw-legend">
            <span
              class="pw-legend-scale"
              title="Colour maps −log10(BH FDR); orange indicates stronger enrichment"
            >
              <span class="pw-legend-label">BH FDR</span>
              <span class="pw-legend-tick">{{ fmtSci(fdrRange.max, 1) }}</span>
              <span class="pw-legend-gradient" aria-hidden="true"></span>
              <span class="pw-legend-tick">{{ fmtSci(fdrRange.min, 1) }}</span>
            </span>
            <span class="pw-legend-sep" aria-hidden="true"></span>
            <span class="pw-legend-size">
              <span class="pw-legend-label">Hits</span>
              <span class="pw-size-dots" aria-hidden="true">
                <i style="width: 7px; height: 7px"></i>
                <i style="width: 11px; height: 11px"></i>
                <i style="width: 16px; height: 16px"></i>
              </span>
              <span class="pw-legend-tick">{{ hitRange.min }}–{{ hitRange.max }}</span>
            </span>
            <span class="pw-legend-note">ns = FDR ≥ 0.05</span>
          </div>
        </template>
      </ChartCard>

      <ChartCard
        class="col-span-5"
        title="Metabolite class composition"
        subtitle="ClassyFire classes · area = metabolites"
        :option="treemapOption"
        height="420px"
        :footnote="treemapInsight"
        :zoomable="false"
        chart-aria-label="Treemap of annotated metabolites by ClassyFire chemical class: Flavonoids, Phenolic acids and Amino acids are the largest tiles, with counts and percentages labelled inside each tile."
      >
        <template #legend>
          <div class="pw-legend">
            <span v-for="entry in topClasses" :key="entry.name" class="pw-legend-item">
              <i class="pw-swatch" :style="{ background: classSoft(entry.name) }" aria-hidden="true"></i>{{ entry.name }}
              <b>{{ fmtInt(entry.count) }}</b>
            </span>
          </div>
        </template>
      </ChartCard>
    </div>

    <!-- Row 2 — class → pathway connections ------------------------------- -->
    <div class="chart-grid">
      <ChartCard
        class="col-span-12"
        title="Class → pathway connections"
        subtitle="Top 5 dominant chemical classes → 8 enriched KEGG pathways · ribbon width = mapped metabolite flow"
        :option="sankeyOption"
        height="400px"
        :badge="`${sankeyClassNodes.length} classes · ${sankeyPathwayNodes.length} pathways`"
        :footnote="sankeyInsight"
        :zoomable="false"
        chart-aria-label="Sankey diagram linking the top five dominant chemical classes on the left to the top eight enriched KEGG pathways on the right; ribbon width shows mapped metabolite flow, with Flavonoids and Biosynthesis of secondary metabolites as the largest nodes."
      >
        <template #legend>
          <div class="pw-legend">
            <span class="pw-legend-label">Dominant class</span>
            <span v-for="node in sankeyClassNodes" :key="node.name" class="pw-legend-item">
              <i class="pw-swatch pw-swatch--round" :style="{ background: classStrong(node.name) }" aria-hidden="true"></i>{{ node.name }}
            </span>
            <span class="pw-legend-note">pathway nodes in ink · hover a ribbon for its flow</span>
          </div>
        </template>
      </ChartCard>
    </div>

    <!-- Row 3 — full over-representation table ---------------------------- -->
    <DataTable
      title="KEGG pathway enrichment"
      :subtitle="tableSubtitle"
      :columns="pathwayColumns"
      :rows="enrichment"
      row-key="id"
      :highlight-key="highlightPathwayId"
      :height="400"
      :min-width="1280"
      export-name="isometatlas-kegg-pathway-enrichment"
      footnote="FDR = Benjamini–Hochberg adjusted p-value · rich factor = hits ÷ pathway size · highlighted row is the top enriched pathway."
    />
  </div>
</template>

<style scoped>
.pathway-view {
  min-width: 0;
}

/* --------------------------------------------------------------------------
   HTML legends for ChartCard's legend slot
-------------------------------------------------------------------------- */
.pw-legend {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 5px 13px;
  width: 100%;
  color: var(--muted);
  font-size: 10px;
  line-height: 1.4;
}

.pw-legend-label {
  color: var(--faint);
  font-size: 8.6px;
  font-weight: 760;
  letter-spacing: 0.085em;
  text-transform: uppercase;
  white-space: nowrap;
}

.pw-legend-item {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  white-space: nowrap;
}

.pw-legend-item b {
  color: var(--ink-soft);
  font-family: var(--font-mono);
  font-size: 9.5px;
  font-weight: 600;
  font-variant-numeric: tabular-nums;
}

.pw-legend-note {
  margin-left: auto;
  color: var(--faint);
  font-size: 9px;
  letter-spacing: 0.01em;
  white-space: nowrap;
}

.pw-swatch {
  display: inline-block;
  flex: none;
  width: 8px;
  height: 8px;
  border-radius: 2px;
}

.pw-swatch--round {
  border-radius: 50%;
}

.pw-legend-sep {
  flex: none;
  width: 1px;
  height: 13px;
  background: var(--line-strong);
}

/* Gradient + bubble-size key for the dot plot ------------------------------- */
.pw-legend-scale {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  white-space: nowrap;
}

.pw-legend-gradient {
  display: inline-block;
  width: 84px;
  height: 7px;
  border-radius: 99px;
  background: linear-gradient(
    90deg,
    #f1f5f9 0%,
    #93c5fd 25%,
    #3b82f6 50%,
    #2563eb 72%,
    #d97706 100%
  );
  box-shadow: inset 0 0 0 1px rgba(15, 27, 51, 0.06);
}

.pw-legend-tick {
  color: var(--muted);
  font-family: var(--font-mono);
  font-size: 9px;
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
}

.pw-legend-size {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  white-space: nowrap;
}

.pw-size-dots {
  display: inline-flex;
  align-items: center;
  gap: 2px;
  height: 16px;
}

.pw-size-dots i {
  display: inline-block;
  border-radius: 50%;
  background: rgba(37, 99, 235, 0.22);
  border: 1px solid rgba(37, 99, 235, 0.72);
}

/* Below the wide desktop column the 7/5 split becomes too narrow for the
   bubble labels and treemap tiles, so both charts take the full row. */
@media (max-width: 1420px) {
  .chart-grid > .col-span-7,
  .chart-grid > .col-span-5 {
    grid-column: 1 / -1;
  }
}

@media (max-width: 560px) {
  .pw-legend-note {
    margin-left: 0;
  }
}
</style>
