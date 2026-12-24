<script setup>
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { PhInfo } from '@phosphor-icons/vue'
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
import { fmtInt, fmtNum, fmtSci } from '../../utils/format'

/* ------------------------------------------------------------------------- */
/* Real pathway ORA data (KEGG-gmx mapping of the 522 accepted annotations).  */
/* No synthetic classes: ClassyFire was not run in the legacy pipeline.       */
/* ------------------------------------------------------------------------- */
const data = computed(() => workspace.results.pathway || {})
const metrics = computed(() => data.value.metrics || {})
const enrichment = computed(() => data.value.enrichment || [])
const classes = computed(() => data.value.classes || [])
const sankey = computed(() => data.value.sankey || { nodes: [], links: [] })
const tableRows = computed(() =>
  Array.isArray(data.value.table) && data.value.table.length
    ? data.value.table
    : [...enrichment.value].sort(sortByFdr).slice(0, 14),
)
const limitations = computed(() => (Array.isArray(data.value.limitations) ? data.value.limitations : []))

const annotatedTotal = computed(() => {
  const value = metrics.value.annotatedMetabolites
  return Number.isFinite(Number(value)) ? Number(value) : 522
})
const mappedCount = computed(() => {
  const value = metrics.value.mappedMetabolites
  return Number.isFinite(Number(value)) ? Number(value) : 0
})
const mappedKeggIds = computed(() => {
  const value = metrics.value.mappedKeggIds
  return Number.isFinite(Number(value)) ? Number(value) : null
})
const backgroundSize = computed(() => {
  const value = metrics.value.backgroundSize ?? data.value.backgroundSize
  return Number.isFinite(Number(value)) ? Number(value) : 1308
})
const catalogueCount = computed(() => {
  const value = metrics.value.pathwayCount ?? data.value.pathwayCount
  return Number.isFinite(Number(value)) ? Number(value) : 106
})
const testedCount = computed(() => {
  const value = metrics.value.pathwaysTested ?? metrics.value.pathwayCount
  return Number.isFinite(Number(value)) ? Number(value) : enrichment.value.length
})
const categoryCount = computed(() => {
  const value = metrics.value.categoryCount
  return Number.isFinite(Number(value)) ? Number(value) : classes.value.length
})

function sortByFdr(a, b) {
  const af = Number(a?.fdr)
  const bf = Number(b?.fdr)
  const fdrDiff = (Number.isFinite(af) ? af : 1) - (Number.isFinite(bf) ? bf : 1)
  if (Math.abs(fdrDiff) > 1e-15) return fdrDiff
  return (Number(b?.richFactor) || 0) - (Number(a?.richFactor) || 0)
}

function isSignificant(row) {
  if (row && row.significant !== undefined && row.significant !== null) return Boolean(row.significant)
  return Number(row?.fdr) < 0.05
}

const sortedRows = computed(() => [...enrichment.value].sort(sortByFdr))

const topRow = computed(() => {
  const name = metrics.value.topPathway
  return (
    enrichment.value.find((row) => row.pathway === name) ||
    sortedRows.value[0] ||
    {}
  )
})

const significantCount = computed(() => {
  const actual = enrichment.value.filter(isSignificant).length
  if (enrichment.value.length) return actual
  return Number(metrics.value.significantPathways) || 0
})

const mappedPct = computed(() =>
  annotatedTotal.value ? (mappedCount.value / annotatedTotal.value) * 100 : 0,
)

const methodLine = computed(() => {
  if (data.value.method) return data.value.method
  return `Hypergeometric over-representation on real accepted annotations mapped to the KEGG-gmx pathway catalogue; background = ${fmtInt(backgroundSize.value)} pathway-mapped compounds; BH FDR across tested pathways.`
})

const classNote = computed(() => {
  if (data.value.classNote) return data.value.classNote
  return 'ClassyFire was not run in the legacy pipeline; classes shown here are KEGG pathway functional groups.'
})

const scopeMeta = computed(
  () =>
    `KEGG-gmx ORA: ${fmtInt(annotatedTotal.value)} accepted → ${fmtInt(mappedCount.value)} mapped rows${mappedKeggIds.value != null ? ` / ${fmtInt(mappedKeggIds.value)} unique KEGG IDs` : ''} · background ${fmtInt(backgroundSize.value)} compounds · ${fmtInt(testedCount.value)} pathways tested · BH FDR.`,
)

/* ------------------------------------------------------------------------- */
/* KPI strip                                                                  */
/* ------------------------------------------------------------------------- */
const metricCards = computed(() => {
  const top = topRow.value
  const topSignificant = isSignificant(top)
  return [
    {
      label: 'Mapped metabolites',
      value: fmtInt(mappedCount.value),
      unit: 'metabolites',
      icon: 'flask',
      tone: 'teal',
      trend: `${fmtNum(mappedPct.value, 1)}%`,
      trendTone: 'teal',
      caption: `of ${fmtInt(annotatedTotal.value)} accepted annotations${mappedKeggIds.value != null ? ` · ${fmtInt(mappedKeggIds.value)} unique KEGG IDs` : ''}`,
    },
    {
      label: 'Pathways tested',
      value: fmtInt(testedCount.value),
      unit: 'pathways',
      icon: 'tree',
      tone: 'gold',
      caption: `tested KEGG-gmx maps · background ${fmtInt(backgroundSize.value)} compounds`,
    },
    {
      label: 'Significant pathways',
      value: fmtInt(significantCount.value),
      unit: significantCount.value === 1 ? 'pathway' : 'pathways',
      icon: 'sparkle',
      tone: 'orange',
      caption: `Benjamini–Hochberg FDR < 0.05 · ${fmtInt(testedCount.value)} pathways tested`,
    },
    {
      label: topSignificant ? 'Top enriched pathway' : 'Top pathway by FDR',
      value: top.hits != null ? fmtInt(top.hits) : '—',
      unit: 'hits',
      icon: 'path',
      tone: 'violet',
      trend: top.fdr != null ? `FDR ${fmtSci(top.fdr, 1)}` : '',
      trendTone: topSignificant ? 'good' : 'neutral',
      caption: top.pathway
        ? `${top.pathway} · RF ${fmtNum(top.richFactor, 3)}`
        : 'No pathway enrichment result available',
    },
  ]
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
/* Display labels — long KEGG names are shortened on the chart axes only.     */
/* Full names remain in tooltips and in the table.                            */
/* ------------------------------------------------------------------------- */
const SHORT_PATHWAY = {
  'Biosynthesis of secondary metabolites': 'Secondary metabolite biosynthesis',
  'Phenylalanine, tyrosine and tryptophan biosynthesis': 'Phe/Tyr/Trp biosynthesis',
  'Glycine, serine and threonine metabolism': 'Gly/Ser/Thr metabolism',
  'Flavone and flavonol biosynthesis': 'Flavone & flavonol biosynthesis',
  'Phenylalanine metabolism': 'Phenylalanine metabolism',
  'Biosynthesis of various plant secondary metabolites': 'Various plant secondary metabolites',
  'Biosynthesis of various alkaloids': 'Various alkaloid biosynthesis',
  'Phenylpropanoid biosynthesis': 'Phenylpropanoid biosynthesis',
  'Aminoacyl-tRNA biosynthesis': 'Aminoacyl-tRNA biosynthesis',
  'Glyoxylate and dicarboxylate metabolism': 'Glyoxylate & dicarboxylate metabolism',
  'Alanine, aspartate and glutamate metabolism': 'Ala/Asp/Glu metabolism',
  'Arginine and proline metabolism': 'Arginine & proline metabolism',
  'Valine, leucine and isoleucine biosynthesis': 'Val/Leu/Ile biosynthesis',
  'Valine, leucine and isoleucine degradation': 'Val/Leu/Ile degradation',
  'Cysteine and methionine metabolism': 'Cysteine & methionine metabolism',
  'Isoquinoline alkaloid biosynthesis': 'Isoquinoline alkaloid biosynthesis',
  'Stilbenoid, diarylheptanoid and gingerol biosynthesis': 'Stilbenoid/gingerol biosynthesis',
  'Tropane, piperidine and pyridine alkaloid biosynthesis': 'Tropane/piperidine alkaloids',
  'Cutin, suberine and wax biosynthesis': 'Cutin, suberine & wax biosynthesis',
  'Starch and sucrose metabolism': 'Starch & sucrose metabolism',
  'Fructose and mannose metabolism': 'Fructose & mannose metabolism',
  'Pentose and glucuronate interconversions': 'Pentose & glucuronate interconversions',
  'Ascorbate and aldarate metabolism': 'Ascorbate & aldarate metabolism',
  'Phenylalanine, tyrosine and tryptophan biosynthesis': 'Phe/Tyr/Trp biosynthesis',
}

function shortPathway(name, maxLen = 34) {
  const text = String(name ?? '')
  if (SHORT_PATHWAY[text]) return SHORT_PATHWAY[text]
  if (text.length <= maxLen) return text
  return `${text.slice(0, maxLen - 1).trimEnd()}…`
}

// Short labels for the KEGG-gmx functional categories used by the treemap,
// Sankey category nodes and legends. Full names stay in tooltips and tables.
const SHORT_CLASS = {
  'Global and overview maps': 'Global & overview maps',
  'Biosynthesis of other secondary metabolites': 'Other secondary',
  'Amino acid metabolism': 'Amino acids',
  'Lipid metabolism': 'Lipids',
  'Carbohydrate metabolism': 'Carbohydrates',
  'Metabolism of cofactors and vitamins': 'Cofactors/vitamins',
  'Metabolism of other amino acids': 'Other amino acids',
  'Metabolism of terpenoids and polyketides': 'Terpenoids',
  Translation: 'Translation',
  'Nucleotide metabolism': 'Nucleotides',
  'Energy metabolism': 'Energy',
  'Glycan biosynthesis and metabolism': 'Glycans',
}
function shortClass(name) {
  const text = String(name ?? '')
  if (SHORT_CLASS[text]) return SHORT_CLASS[text]
  return shortPathway(text, 26)
}
// Extra-short labels used only inside the treemap tiles on narrow viewports.
const COMPACT_CLASS = {
  Carbohydrates: 'Carbs',
  'Cofactors/vitamins': 'Cofactors',
  'Other amino acids': 'Other AAs',
}

/* ------------------------------------------------------------------------- */
/* Bubble dot plot — top pathways by BH FDR                                   */
/* ------------------------------------------------------------------------- */
const FDR_STOPS = ['#f1f5f9', '#93c5fd', '#3b82f6', '#2563eb', '#d97706']

const fdrLog = (value) => -Math.log10(Math.max(Number(value) || 1e-300, 1e-300))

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

const BUBBLE_LIMIT = computed(() => (compactWidth.value ? 10 : 16))

const bubbleRows = computed(() => {
  const limit = BUBBLE_LIMIT.value
  const used = new Map()
  return sortedRows.value.slice(0, limit).map((row) => {
    let label = shortPathway(row.pathway)
    if (used.has(label)) {
      const count = used.get(label) + 1
      used.set(label, count)
      label = `${label} (${count})`
    } else {
      used.set(label, 1)
    }
    const fdr = Number(row.fdr)
    const hits = Number(row.hits) || 0
    const richFactor = Number(row.richFactor) || 0
    return {
      ...row,
      _label: label,
      _hits: hits,
      _rich: richFactor,
      _logFdr: fdrLog(fdr),
      _significant: isSignificant(row),
      _pValue: row.pValue,
      _metabolites: Array.isArray(row.metabolites) ? row.metabolites : [],
    }
  })
})

const bubbleFdr = computed(() => {
  const list = bubbleRows.value.map((row) => Number(row.fdr)).filter(Number.isFinite)
  if (!list.length) return { min: 1, max: 1 }
  return { min: Math.min(...list), max: Math.max(...list) }
})

const bubbleMaxLog = computed(() => {
  const list = bubbleRows.value.map((row) => row._logFdr).filter(Number.isFinite)
  return list.length ? Math.max(...list) : 1
})
const bubbleVisualMax = computed(() => Math.max(0.05, Math.ceil(bubbleMaxLog.value * 10) / 10))

const bubbleHitRange = computed(() => {
  const list = bubbleRows.value.map((row) => row._hits).filter(Number.isFinite)
  if (!list.length) return { min: 0, max: 1 }
  return { min: Math.min(...list), max: Math.max(...list) }
})

const bubbleRfMax = computed(() => {
  const list = bubbleRows.value.map((row) => row._rich).filter(Number.isFinite)
  const max = list.length ? Math.max(...list) : 0.5
  return Math.max(0.3, Math.ceil(max * 10) / 10)
})

const nsNames = computed(
  () => new Set(bubbleRows.value.filter((row) => !row._significant).map((row) => row._label)),
)

const bubbleInsight = computed(() => {
  const top = topRow.value
  if (!top.pathway) return ''
  const sig = significantCount.value
  const tested = testedCount.value || enrichment.value.length
  const sigClause =
    sig > 0
      ? `${sig} of ${fmtInt(tested)} tested pathways clear BH FDR < 0.05`
      : `no pathway clears BH FDR < 0.05 across ${fmtInt(tested)} tested pathways`
  return `${top.pathway} ranks first (${fmtInt(top.hits)} hits · RF ${fmtNum(top.richFactor, 3)} · FDR ${fmtSci(top.fdr, 1)}); ${sigClause}.`
})

function bubbleTooltip(params) {
  const row = params.data || {}
  if (!row._label) return ''
  const lead = row._metabolites || []
  const shown = lead.slice(0, 4)
  const more = lead.length - shown.length
  const significant = row._significant
  const fdrColor = significant ? '#fbbf24' : '#e2e8f0'
  return [
    '<div style="min-width:248px;max-width:340px;white-space:normal">',
    `<div style="font-weight:700;font-size:12.5px;color:#f8fafc;line-height:1.4">${escapeHtml(row.pathway)}</div>`,
    `<div style="font-size:9.5px;color:#60a5fa;margin-bottom:5px">${escapeHtml(row.mapId || row.id || '')} · ${escapeHtml(row.category || 'KEGG functional category')}</div>`,
    tipRow('Hits / pathway size', `${fmtInt(row.hits)} / ${fmtInt(row.pathwaySize)}`, '#f1f5f9'),
    tipRow('Rich factor', fmtNum(row.richFactor, 3), '#f1f5f9'),
    tipRow('p-value', fmtSci(row.pValue, 2), '#f1f5f9'),
    tipRow('BH FDR', fmtSci(row.fdr, 2), fdrColor),
    `<div style="margin-top:5px;padding-top:5px;border-top:1px solid rgba(226, 232, 240, .14);font-size:10px;line-height:1.55;color:#e2e8f0">${tipDot(fdrColor)}<strong style="color:${fdrColor};font-weight:700">${significant ? 'Significant' : 'Not significant'}</strong> · FDR ${significant ? '< 0.05' : '≥ 0.05'}</div>`,
    shown.length
      ? `<div style="margin-top:3px;font-size:10px;line-height:1.55;color:#93c5fd">Leading annotated metabolites: ${escapeHtml(shown.join(', '))}${more > 0 ? ` <span style="color:#60a5fa">+${more} more</span>` : ''}</div>`
      : '',
    '</div>',
  ].join('')
}

const bubbleOption = computed(() => {
  const rows = bubbleRows.value
  const hitSize = (value) => 6 + Math.sqrt(Math.max(0, Number(value[2]) || 0)) * 1.72

  const toItem = (row) => ({
    name: row.pathway,
    value: [row._rich, row._label, row._hits, row._logFdr],
    id: row.id || row.mapId,
    mapId: row.mapId,
    pathway: row.pathway,
    category: row.category,
    metaboliteClass: row.metaboliteClass,
    hits: row.hits,
    pathwaySize: row.pathwaySize,
    richFactor: row.richFactor,
    pValue: row._pValue,
    fdr: row.fdr,
    metabolites: row._metabolites,
    significant: row._significant,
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
    data: rows.filter((row) => row._significant).map(toItem),
    animationDuration: 900,
    animationEasing: 'cubicOut',
  }

  const notSignificantSeries = {
    name: 'FDR ≥ 0.05',
    type: 'scatter',
    symbol: 'circle',
    z: 4,
    symbolSize: hitSize,
    itemStyle: { borderColor: '#94a3b8', borderWidth: 1.2, opacity: 0.68 },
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
    data: rows.filter((row) => !row._significant).map(toItem),
    animationDuration: 900,
    animationEasing: 'cubicOut',
  }

  return {
    animation: true,
    animationDuration: 900,
    animationEasing: 'cubicOut',
    tooltip: tooltip({ trigger: 'item', formatter: bubbleTooltip }),
    visualMap: {
      show: false,
      type: 'continuous',
      seriesIndex: [0, 1],
      dimension: 3,
      min: 0,
      max: bubbleVisualMax.value,
      hoverLink: false,
      inRange: { color: FDR_STOPS },
      outOfRange: { color: [FDR_STOPS[0]] },
    },
    grid: baseGrid({ left: 10, right: 44, top: 18, bottom: 66 }),
    xAxis: valueAxis({
      min: 0,
      max: bubbleRfMax.value,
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
      data: rows.map((row) => row._label),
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
/* Functional-category treemap — KEGG pathway groups, NOT ClassyFire classes  */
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
  '#059669',
  '#d97706',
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
  '#60a5fa',
  '#60a5fa',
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

const classTotal = computed(() =>
  classes.value.reduce((sum, entry) => sum + (Number(entry.count) || 0), 0),
)
const sortedClasses = computed(() =>
  [...classes.value].sort((a, b) => (Number(b.count) || 0) - (Number(a.count) || 0)),
)
const topClasses = computed(() => sortedClasses.value.slice(0, 3))

// The smallest KEGG functional categories carry only 1–3 mapped IDs and would
// be unreadable slivers in a treemap. They are grouped into one honest "Other
// (N)" tile, while the tooltip and legend list every full member name.
const TREEMAP_GROUP_BELOW = 5
const treemapGroups = computed(() => {
  const list = sortedClasses.value
  const main = list.filter((entry) => (Number(entry.count) || 0) >= TREEMAP_GROUP_BELOW)
  const small = list.filter((entry) => (Number(entry.count) || 0) < TREEMAP_GROUP_BELOW)
  const groups = main.map((entry) => ({
    key: entry.name,
    label: entry.name === 'Translation' ? 'Transl.' : shortClass(entry.name),
    compactLabel: COMPACT_CLASS[entry.name === 'Translation' ? 'Translation' : shortClass(entry.name)] || (entry.name === 'Translation' ? 'Transl.' : shortClass(entry.name)),
    fullName: entry.name,
    value: Number(entry.count) || 0,
    isOther: false,
    members: [{ name: entry.name, count: Number(entry.count) || 0 }],
    color: classSoft(entry.name),
  }))
  if (small.length) {
    groups.push({
      key: '__other__',
      label: `Other (${small.length})`,
      compactLabel: `Other (${small.length})`,
      fullName: 'Other KEGG functional categories',
      value: small.reduce((sum, entry) => sum + (Number(entry.count) || 0), 0),
      isOther: true,
      members: small.map((entry) => ({ name: entry.name, count: Number(entry.count) || 0 })),
      color: '#e2e8f0',
    })
  }
  // Keep the grouped "Other" tile last: ECharts squarify uses the incoming
  // order, and this order gives every remaining tile a readable width.
  return groups
})
const otherGroup = computed(() => treemapGroups.value.find((group) => group.isOther) || null)

const treemapInsight = computed(() => {
  const total = classTotal.value
  if (!sortedClasses.value.length || !total) return ''
  const covered = topClasses.value.reduce((sum, entry) => sum + (Number(entry.count) || 0), 0)
  return `Top 3 categories hold ${fmtInt(covered)} of ${fmtInt(total)} mapped category assignments (${fmtNum((covered / total) * 100, 1)}%); a compound can belong to several KEGG categories.`
})

const treemapOption = computed(() => {
  const groups = treemapGroups.value
  const total = classTotal.value || 1
  const treemapData = groups.map((group) => ({
    name: compactWidth.value ? group.compactLabel : group.label,
    fullName: group.fullName,
    value: group.value,
    isOther: group.isOther,
    members: group.members,
    hidePct: group.isOther || group.label === 'Transl.',
    itemStyle: { color: group.color },
  }))

  return {
    animation: true,
    animationDuration: 900,
    animationEasing: 'cubicOut',
    tooltip: tooltip({
      trigger: 'item',
      formatter: (params) => {
        const item = params.data || {}
        const value = Number(params.value) || 0
        const pct = total ? ((value / total) * 100).toFixed(1) : '0.0'
        if (item.isOther) {
          const memberRows = (item.members || [])
            .map((member) => tipRow(member.name, `${fmtInt(member.count)} mapped IDs`, '#f1f5f9'))
            .join('')
          return [
            '<div style="min-width:236px;max-width:320px;white-space:normal">',
            '<div style="font-weight:700;font-size:12.5px;color:#f8fafc;line-height:1.4">Other KEGG functional categories</div>',
            '<div style="font-size:10px;color:#60a5fa;margin-bottom:4px">Smallest categories grouped for legibility (each &lt; 5 mapped IDs)</div>',
            memberRows,
            `<div style="display:flex;justify-content:space-between;gap:22px;margin-top:4px;padding-top:4px;border-top:1px solid rgba(226, 232, 240, .14);line-height:1.7;font-size:11.5px"><span style="color:#60a5fa">Group total</span><span style="font-family:${fontMono};color:#f1f5f9">${fmtInt(value)} mapped IDs · ${pct}%</span></div>`,
            '<div style="margin-top:3px;font-size:9.5px;line-height:1.5;color:#60a5fa">Counts are distinct mapped KEGG IDs; categories can overlap.</div>',
            '</div>',
          ].join('')
        }
        const label = item.fullName || params.name || ''
        return [
          '<div style="min-width:196px">',
          `<div style="font-weight:700;font-size:12.5px;color:#f8fafc;line-height:1.4">${escapeHtml(label)}</div>`,
          '<div style="font-size:10px;color:#60a5fa;margin-bottom:4px">KEGG-gmx pathway functional category</div>',
          tipRow('Mapped annotations', fmtInt(value), '#f1f5f9'),
          tipRow('Share of category assignments', `${pct}%`, '#f1f5f9'),
          '<div style="margin-top:3px;font-size:9.5px;line-height:1.5;color:#60a5fa">Distinct mapped KEGG IDs in this category; a compound can occur in several categories.</div>',
          '</div>',
        ].join('')
      },
    }),
    series: [
      {
        name: 'KEGG functional categories',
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
          padding: compactWidth.value ? [4, 2, 2, 2] : [5, 2, 2, 2],
          overflow: 'truncate',
          formatter: (params) => {
            const pct = total ? ((Number(params.value) / total) * 100).toFixed(1) : '0.0'
            if (params.data?.hidePct) {
              return `{name|${params.name}}\n{meta|${fmtInt(params.value)}}`
            }
            return `{name|${params.name}}\n{meta|${fmtInt(params.value)}}{unit|  ·  ${pct}%}`
          },
          rich: {
            name: {
              color: '#0f1b33',
              fontSize: compactWidth.value ? 8.8 : 9.6,
              fontWeight: 680,
              fontFamily: fontSans,
              lineHeight: compactWidth.value ? 11.5 : 13,
            },
            meta: {
              color: '#0f1b33',
              fontSize: compactWidth.value ? 8.8 : 9.6,
              fontWeight: 720,
              fontFamily: fontMono,
              lineHeight: compactWidth.value ? 11.5 : 13,
            },
            unit: {
              color: '#1e3a6b',
              fontSize: 8,
              fontWeight: 600,
              fontFamily: fontMono,
              lineHeight: compactWidth.value ? 11.5 : 13,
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
/* Functional category → pathway Sankey                                       */
/* ------------------------------------------------------------------------- */
const sankeyNodes = computed(() => sankey.value.nodes || [])
const sankeyLinks = computed(() => sankey.value.links || [])
const sankeyClassNodes = computed(() => sankeyNodes.value.filter((node) => node.kind === 'class'))
const sankeyPathwayNodes = computed(() => sankeyNodes.value.filter((node) => node.kind === 'pathway'))
const sankeyClassName = computed(() => new Map(sankeyClassNodes.value.map((node, index) => [node.name, index])))

const sankeyMargins = computed(() => {
  if (compactWidth.value) return { left: 96, right: 152, classWidth: 82, pathWidth: 128 }
  const classChars = Math.max(0, ...sankeyClassNodes.value.map((node) => shortClass(node.name).length))
  const pathChars = Math.max(0, ...sankeyPathwayNodes.value.map((node) => String(node.name).length))
  const left = Math.min(214, Math.max(96, Math.round(classChars * 5.8 + 22)))
  const right = Math.min(260, Math.max(150, Math.round(pathChars * 5.6 + 22)))
  return {
    left,
    right,
    classWidth: Math.max(70, left - 16),
    pathWidth: Math.max(120, right - 16),
  }
})

const sankeyOption = computed(() => {
  const nodes = sankeyNodes.value
  const links = sankeyLinks.value
  const classNodes = sankeyClassNodes.value
  const pathwayNodes = sankeyPathwayNodes.value
  const pathwayIndex = new Map(pathwayNodes.map((node, index) => [node.name, index]))
  const margins = sankeyMargins.value

  const flowForNode = (name, isClass) => {
    if (isClass) {
      return links.filter((link) => link.source === name).reduce((sum, link) => sum + (Number(link.value) || 0), 0)
    }
    return links.filter((link) => link.target === name).reduce((sum, link) => sum + (Number(link.value) || 0), 0)
  }

  const graphNodes = nodes.map((node) => {
    const isClass = node.kind === 'class'
    const pIndex = pathwayIndex.has(node.name) ? pathwayIndex.get(node.name) : 0
    const color = isClass
      ? classStrong(node.name)
      : PATHWAY_NODE_COLORS[pIndex % PATHWAY_NODE_COLORS.length]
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
        fontSize: compactWidth.value ? 9 : 10.5,
        fontFamily: fontSans,
        fontWeight: isClass ? 650 : 500,
        lineHeight: compactWidth.value ? 11 : 13,
        width: isClass ? margins.classWidth : margins.pathWidth,
        overflow: 'truncate',
        formatter: isClass ? shortClass(node.name) : node.name,
      },
      emphasis: {
        label: { fontWeight: 700, color: chartTheme.ink },
      },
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
            '<div style="min-width:212px">',
            `<div style="font-weight:700;font-size:12px;color:#f8fafc;line-height:1.45">${escapeHtml(edge.source)} <span style="color:#60a5fa">→</span> ${escapeHtml(edge.target)}</div>`,
            '<div style="font-size:10px;color:#60a5fa;margin-bottom:4px">Functional category → KEGG-gmx pathway</div>',
            tipRow('Pathway hits', `${fmtInt(edge.value)} annotations`, '#f1f5f9'),
            '</div>',
          ].join('')
        }
        const name = params.name || params.data?.name || ''
        const node = nodes.find((entry) => entry.name === name) || {}
        const isClass = node.kind === 'class'
        if (!node.kind) return ''
        const flow = flowForNode(name, isClass)
        const connected = isClass
          ? new Set(links.filter((link) => link.source === name).map((link) => link.target)).size
          : new Set(links.filter((link) => link.target === name).map((link) => link.source)).size
        const detail = isClass
          ? tipRow('Pathways reached', `${connected} of ${pathwayNodes.length}`, '#f1f5f9')
          : tipRow('Categories feeding', `${connected} of ${classNodes.length}`, '#f1f5f9')
        const row = isClass ? null : enrichment.value.find((entry) => entry.pathway === name)
        const extra =
          row && row.fdr != null
            ? `${tipRow('Hits / pathway size', `${fmtInt(row.hits)} / ${fmtInt(row.pathwaySize)}`, '#f1f5f9')}${tipRow('BH FDR', fmtSci(row.fdr, 2), '#f1f5f9')}`
            : ''
        return [
          '<div style="min-width:200px;max-width:300px;white-space:normal">',
          `<div style="font-weight:700;font-size:12.5px;color:#f8fafc;line-height:1.4">${escapeHtml(name)}</div>`,
          `<div style="font-size:10px;color:#60a5fa;margin-bottom:4px">${isClass ? 'KEGG functional category' : 'KEGG-gmx pathway'}</div>`,
          tipRow('Shared hits', `${fmtInt(flow)} annotations`, '#f1f5f9'),
          detail,
          extra,
          '</div>',
        ].join('')
      },
    }),
    series: [
      {
        name: 'Functional category → pathway flows',
        type: 'sankey',
        left: margins.left,
        right: margins.right,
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
  const links = sankeyLinks.value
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
  return `${topTarget} is the widest sink (${fmtInt(topTargetValue)} of ${fmtInt(total)} hits); ${topSource} feeds ${topSourceTargets} of the ${byTarget.size} pathways shown.`
})

/* ------------------------------------------------------------------------- */
/* Evidence table                                                             */
/* ------------------------------------------------------------------------- */
function leadingMetabolites(value) {
  const list = Array.isArray(value) ? value : []
  if (!list.length) return '—'
  const shown = list.slice(0, 4).join(', ')
  return list.length > 4 ? `${shown}  +${list.length - 4}` : shown
}

const pathwayColumns = [
  { key: 'mapId', label: 'Map ID', width: 86, mono: true, sortable: false },
  { key: 'pathway', label: 'Pathway', width: 250 },
  { key: 'category', label: 'Functional category', width: 184 },
  { key: 'hits', label: 'Hits', width: 58, align: 'right', mono: true, sortType: 'number' },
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
    label: 'BH FDR',
    width: 100,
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
    width: 300,
    sortable: false,
    format: leadingMetabolites,
  },
]

const highlightId = computed(() => {
  const top = sortedRows.value[0]
  return top ? top.id || top.mapId : null
})

const tableSubtitle = computed(
  () =>
    `Hypergeometric ORA · BH-adjusted · ${fmtInt(mappedCount.value)} mapped metabolites · ${fmtInt(testedCount.value)} pathways tested`,
)

const tableFootnote = computed(
  () =>
    'FDR = Benjamini–Hochberg adjusted p-value · rich factor = hits ÷ pathway size · functional categories are KEGG-gmx pathway groups, not ClassyFire classes.',
)

/* ------------------------------------------------------------------------- */
/* Evidence boundaries                                                        */
/* ------------------------------------------------------------------------- */
const fallbackLimitations = [
  'ClassyFire was not run in the legacy pipeline — functional categories here are KEGG-gmx pathway groups, not chemical taxonomy.',
  'ORA uses accepted library annotations mapped to KEGG-gmx by compound identity; identities are putative and carry no standards or annotation FDR.',
  'Only 4 negative-mode runs (BK_05, QC_01, soybean-C12-leaf-1, soybean-C13-leaf-1) are in scope; ISNEG is not part of this export.',
  'Pathway membership comes from the legacy KEGG-gmx compound map; uncurated or ambiguous names are not mapped and the background is fixed at 1,308 pathway-mapped compounds.',
]
const limits = computed(() => (limitations.value.length ? limitations.value : fallbackLimitations))
</script>

<template>
  <div class="stage-stack pathway-view">
    <MetricStrip :items="metricCards" label="Real pathway annotation summary" />

    <aside class="scope-band" role="note" aria-label="Pathway annotation caveats">
      <span class="scope-icon" aria-hidden="true"><PhInfo :size="16" weight="fill" /></span>
      <div class="scope-copy">
        <p>
          <strong>ClassyFire was not run in this legacy pipeline.</strong> “Categories” on this page are KEGG-gmx pathway
          functional groups, not chemical taxonomy. ORA uses accepted annotations, which remain putative (no standards, no
          annotation FDR).
        </p>
        <p class="scope-meta" :title="`${classNote} — ${methodLine}`">
          {{ scopeMeta }}
        </p>
      </div>
    </aside>

    <!-- Row 1 — ORA bubble dot plot + functional-category treemap ---------- -->
    <div class="chart-grid">
      <ChartCard
        class="col-span-7"
        title="KEGG-gmx pathway enrichment"
        subtitle="Hypergeometric ORA · bubble size = hits · colour = BH FDR · top pathways by FDR"
        :option="bubbleOption"
        height="420px"
        :badge="`${bubbleRows.length} of ${testedCount} tested`"
        :footnote="bubbleInsight"
        chart-aria-label="Bubble dot plot of real KEGG-gmx pathway over-representation: top pathways by FDR on the vertical axis, rich factor on the horizontal axis, bubble size proportional to hits, colour mapped from pale teal to orange by Benjamini-Hochberg FDR, with non-significant pathways marked ns."
      >
        <template #legend>
          <div class="pw-legend">
            <span
              class="pw-legend-scale"
              title="Colour maps −log10(BH FDR); orange indicates stronger enrichment"
            >
              <span class="pw-legend-label">BH FDR</span>
              <span class="pw-legend-tick">{{ fmtSci(bubbleFdr.max, 1) }}</span>
              <span class="pw-legend-gradient" aria-hidden="true"></span>
              <span class="pw-legend-tick">{{ fmtSci(bubbleFdr.min, 1) }}</span>
            </span>
            <span class="pw-legend-sep" aria-hidden="true"></span>
            <span class="pw-legend-size">
              <span class="pw-legend-label">Hits</span>
              <span class="pw-size-dots" aria-hidden="true">
                <i style="width: 7px; height: 7px"></i>
                <i style="width: 11px; height: 11px"></i>
                <i style="width: 16px; height: 16px"></i>
              </span>
              <span class="pw-legend-tick">{{ bubbleHitRange.min }}–{{ bubbleHitRange.max }}</span>
            </span>
            <span class="pw-legend-note">ns = FDR ≥ 0.05 · top {{ bubbleRows.length }} of {{ testedCount }} tested</span>
          </div>
        </template>
      </ChartCard>

      <ChartCard
        class="col-span-5"
        title="KEGG functional categories"
        subtitle="KEGG-gmx pathway groups · area = mapped annotations · not ClassyFire"
        :option="treemapOption"
        height="420px"
        :footnote="treemapInsight"
        :zoomable="false"
        chart-aria-label="Treemap of mapped accepted annotations grouped into KEGG-gmx pathway functional categories. Tile area and labels show the count and percentage of mapped annotations in each category; these are not ClassyFire chemical classes."
      >
        <template #legend>
          <div class="pw-legend">
            <template v-if="otherGroup">
              <span class="pw-legend-item">
                <i class="pw-swatch" :style="{ background: otherGroup.color }" aria-hidden="true"></i>Other ({{ otherGroup.members.length }})
              </span>
              <span class="pw-legend-note pw-legend-note--left">
                = {{ otherGroup.members.map((member) => `${shortClass(member.name)} ${member.count}`).join(' · ') }}
              </span>
            </template>
            <template v-else>
              <span v-for="entry in topClasses" :key="entry.name" class="pw-legend-item">
                <i class="pw-swatch" :style="{ background: classSoft(entry.name) }" aria-hidden="true"></i>{{ shortClass(entry.name) }}
                <b>{{ fmtInt(entry.count) }}</b>
              </span>
            </template>
          </div>
        </template>
      </ChartCard>
    </div>

    <!-- Row 2 — functional category → pathway Sankey ----------------------- -->
    <div v-if="sankeyNodes.length && sankeyLinks.length" class="chart-grid">
      <ChartCard
        class="col-span-12"
        title="Functional category → pathway connections"
        :subtitle="`KEGG-gmx functional categories → top pathways by hits · ribbon width = hits · ${sankeyClassNodes.length} categories, ${sankeyPathwayNodes.length} pathways`"
        :option="sankeyOption"
        height="400px"
        :badge="`${sankeyClassNodes.length} categories · ${sankeyPathwayNodes.length} pathways`"
        :footnote="sankeyInsight"
        :zoomable="false"
        chart-aria-label="Sankey diagram linking KEGG-gmx pathway functional categories on the left to the top enriched pathways on the right; ribbon width shows the number of pathway hits, with functional category nodes in colour and pathway nodes in ink."
      >
        <template #legend>
          <div class="pw-legend">
            <span class="pw-legend-label">Functional category</span>
            <span v-for="node in sankeyClassNodes" :key="node.name" class="pw-legend-item">
              <i class="pw-swatch pw-swatch--round" :style="{ background: classStrong(node.name) }" aria-hidden="true"></i>{{ shortClass(node.name) }}
            </span>
            <span class="pw-legend-note">pathway nodes in ink · hover a ribbon for its hits</span>
          </div>
        </template>
      </ChartCard>
    </div>

    <!-- Row 3 — over-representation table ---------------------------------- -->
    <DataTable
      title="KEGG-gmx pathway enrichment"
      :subtitle="tableSubtitle"
      :columns="pathwayColumns"
      :rows="tableRows"
      row-key="id"
      :highlight-key="highlightId"
      :height="400"
      :min-width="1280"
      export-name="isometatlas-real-kegg-gmx-enrichment"
      :footnote="tableFootnote"
    />

    <!-- Row 4 — evidence boundaries ----------------------------------------- -->
    <section class="limits-card surface-card" aria-labelledby="pw-limits-title">
      <header class="limits-head">
        <span class="limits-icon" aria-hidden="true"><PhInfo :size="15" weight="bold" /></span>
        <div>
          <h2 id="pw-limits-title">Evidence boundaries</h2>
          <p>How to read this real KEGG-gmx over-representation result.</p>
        </div>
      </header>
      <ul class="limits-list">
        <li v-for="(item, index) in limits" :key="index">{{ item }}</li>
      </ul>
    </section>
  </div>
</template>

<style scoped>
.pathway-view {
  min-width: 0;
}

/* Long leading-metabolite lists wrap inside the last column instead of
   pushing the whole ORA table far past its 1,280 px minimum width. */
.pathway-view :deep(.data-table tbody td:last-child) {
  padding-top: 6px;
  padding-bottom: 6px;
  line-height: 1.4;
  white-space: normal;
  overflow-wrap: anywhere;
}

/* Pathway names and KEGG functional-category labels are long in the real
   data; let them wrap inside their configured columns rather than forcing
   the table wider than its 1,280 px minimum. */
.pathway-view :deep(.data-table tbody td:nth-child(2)),
.pathway-view :deep(.data-table tbody td:nth-child(3)) {
  padding-top: 6px;
  padding-bottom: 6px;
  line-height: 1.4;
  white-space: normal;
  overflow-wrap: anywhere;
}

/* --------------------------------------------------------------------------
   Scope + caveat band
-------------------------------------------------------------------------- */
.scope-band {
  display: flex;
  align-items: flex-start;
  gap: 10px;
  padding: 10px 14px 11px;
  border: 1px solid var(--line);
  border-left: 3px solid var(--gold);
  border-radius: 12px;
  background: linear-gradient(180deg, #f8fafc 0%, #f8fafc 100%);
  color: var(--ink-soft);
}

.scope-icon {
  display: inline-flex;
  flex: none;
  margin-top: 1px;
  color: var(--warning);
}

.scope-copy {
  min-width: 0;
}

.scope-copy p {
  margin: 0;
  font-size: 11px;
  line-height: 1.55;
}

.scope-copy strong {
  color: var(--ink);
  font-weight: 720;
}

.scope-meta {
  margin-top: 2px !important;
  color: var(--muted);
  font-size: 10px !important;
  overflow-wrap: anywhere;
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

.pw-legend-note--left {
  margin-left: 0;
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

/* --------------------------------------------------------------------------
   Evidence boundaries card
-------------------------------------------------------------------------- */
.limits-card {
  padding: 13px 18px 14px;
}

.limits-head {
  display: flex;
  align-items: flex-start;
  gap: 9px;
  margin-bottom: 8px;
}

.limits-icon {
  display: inline-flex;
  flex: none;
  align-items: center;
  justify-content: center;
  width: 28px;
  height: 28px;
  border: 1px solid var(--line);
  border-radius: 9px;
  background: var(--surface-muted);
  color: var(--teal-deep);
}

.limits-head h2 {
  color: var(--ink-strong);
  font-size: 13px;
  font-weight: 720;
  letter-spacing: -0.015em;
  line-height: 1.3;
}

.limits-head p {
  margin-top: 2px;
  color: var(--muted);
  font-size: 10.5px;
  line-height: 1.45;
}

.limits-list {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 5px 22px;
}

.limits-list li {
  position: relative;
  padding-left: 12px;
  color: var(--ink-soft);
  font-size: 10.5px;
  line-height: 1.55;
}

.limits-list li::before {
  content: '';
  position: absolute;
  top: 6px;
  left: 0;
  width: 5px;
  height: 5px;
  border-radius: 1.5px;
  background: var(--gold);
  transform: rotate(45deg);
}

@media (max-width: 1420px) {
  .chart-grid > .col-span-7,
  .chart-grid > .col-span-5 {
    grid-column: 1 / -1;
  }
}

@media (max-width: 700px) {
  .limits-list {
    grid-template-columns: 1fr;
  }

  .pw-legend-note {
    margin-left: 0;
  }
}
</style>
