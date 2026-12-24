<script setup>
// Real-data feature-network view (IsoMetAtlas real-data v1).
//
// Every number and trace below comes from the stored real legacy evidence
// (`workspace.results.network`, populated from src/data/real.js) and the real
// native-mzML trace extraction (`src/data/realTraces.js`). Nothing is sampled
// from the demo fixture. Scope and annotation caveats stay visible:
//   * focused graph = CL0007 (8 features) + M503T312_NEG (ISF context node)
//   * 4-run negative-mode subset of the full-C18 legacy study
//   * library annotations are putative (no standards, FDR or validation)
//   * EIC / MS1 are native-RT scans from the mock 12C run, not summed spectra
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { PhCrosshair } from '@phosphor-icons/vue'
import ChartCard from '../../components/charts/ChartCard.vue'
import MetricStrip from '../../components/MetricStrip.vue'
import DataTable from '../../components/DataTable.vue'
import { workspace } from '../../store/workspace'
import { realTraces } from '../../data/realTraces.js'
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
  lineGradient,
  tooltip,
  valueAxis,
} from '../../charts/theme'
import { fmtInt, fmtNum, fmtSigned } from '../../utils/format'

// ---------------------------------------------------------------------------
// Trace bundle (static extraction, keyed by node id)
// ---------------------------------------------------------------------------
const traceNetwork = realTraces?.network || {}
const traceMeta = realTraces?.meta || {}
const traceSample = String(traceNetwork.sample || 'soybean-C12-leaf-1')
const traceEic = computed(() => (Array.isArray(traceNetwork.eic) ? traceNetwork.eic : []))
const traceMs1 = computed(() => (Array.isArray(traceNetwork.ms1) ? traceNetwork.ms1 : []))
const traceParams = computed(() => {
  const p = traceMeta?.parameters || {}
  return {
    ppm: toNumber(p.ppm) ?? 8,
    rtWindow: toNumber(p.rtWindowSec) ?? toNumber(p.rtWindow) ?? 30,
    mzWindow: toNumber(p.ms1MzWindowNetwork) ?? toNumber(p.mzWindow) ?? 300,
    topPeaks: toNumber(p.ms1TopPeaks) ?? 500,
    scans: toNumber(traceMeta?.eic?.ms1ScansPerTrace) ?? 72,
  }
})

// ---------------------------------------------------------------------------
// Result data
// ---------------------------------------------------------------------------
const network = computed(() => workspace.results?.network || {})
const metrics = computed(() => network.value.metrics || {})
const selected = computed(() => network.value.selected || {})
const clusterId = computed(() => String(selected.value.clusterId || network.value.clusterId || 'CL0007'))

const STATUS_META = {
  ms2: { key: 'ms2', label: 'MS2-level', color: chartColors.teal },
  ms2_conflict: { key: 'ms2_conflict', label: 'MS2 C-conflict', color: chartColors.orange },
  ms1: { key: 'ms1', label: 'MS1-only', color: chartColors.golden },
  conflict: { key: 'conflict', label: 'MS1 C-conflict', color: chartColors.orange },
  none: { key: 'none', label: 'Unannotated', color: chartColors.slate },
}
const STATUS_ORDER = ['ms2', 'ms2_conflict', 'ms1', 'conflict', 'none']

const EDGE_META = {
  isotope: { key: 'isotope', label: 'Isotope', color: chartColors.teal },
  adduct: { key: 'adduct', label: 'Adduct', color: chartColors.orange },
  isf: { key: 'isf', label: 'ISF', color: chartColors.violet },
}
const EDGE_ORDER = ['isotope', 'adduct', 'isf']
const EDGE_TYPE_RANK = { adduct: 0, isotope: 1, isf: 2 }

// Hand-tuned layout for the 9-node focus graph (CL0007 + M503T312_NEG).
// Coordinates live in an arbitrary 0..1000 x 0..520 plane; ECharts fits them to
// the view. The layout preserves the real topology: the three adduct forms
// (M415 = [M-H]-, M451 = [M+Cl]-, M461 = [M+FA-H]-) with their +1 isotopes, the
// M461 -> M462 -> M463 -> M464 isotope chain, the +1 adduct "triangle" context
// edges, and the Acetyl ISF partner M503.
const GRAPH_LAYOUT = {
  M415T312_NEG: { x: 150, y: 195, labelPos: 'left' },
  M416T312_NEG: { x: 255, y: 62, labelPos: 'top' },
  M451T312_NEG: { x: 315, y: 330, labelPos: 'left' },
  M452T312_NEG: { x: 405, y: 455, labelPos: 'bottom' },
  M461T312_3_NEG: { x: 520, y: 258, labelPos: 'bottom' },
  M462T312_NEG: { x: 725, y: 250, labelPos: 'top' },
  M463T312_NEG: { x: 855, y: 352, labelPos: 'bottom' },
  M464T312_NEG: { x: 935, y: 255, labelPos: 'top' },
  M503T312_NEG: { x: 660, y: 80, labelPos: 'top' },
}
const GRAPH_FALLBACK = [
  [520, 258],
  [300, 100],
  [700, 100],
  [300, 420],
  [700, 420],
  [150, 250],
  [860, 250],
  [520, 80],
  [520, 450],
]

// ---------------------------------------------------------------------------
// Small pure helpers
// ---------------------------------------------------------------------------
function escapeHtml(value) {
  return String(value ?? '').replace(/[&<>"']/g, (ch) => (
    { '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[ch]
  ))
}

function toNumber(value) {
  if (value === null || value === undefined || value === '') return null
  const number = Number(value)
  return Number.isFinite(number) ? number : null
}

function fmtValue(value, digits = 2) {
  if (value === null || value === undefined || value === '') return '—'
  const number = Number(value)
  return Number.isFinite(number) ? fmtNum(number, digits) : '—'
}

function signedValue(value, digits = 4) {
  if (value === null || value === undefined || value === '') return '—'
  const number = Number(value)
  return Number.isFinite(number) ? fmtSigned(number, digits) : '—'
}

function compactIntensity(value) {
  const number = Number(value)
  if (!Number.isFinite(number)) return ''
  const abs = Math.abs(number)
  if (abs >= 1e9) return `${(number / 1e9).toFixed(1)}B`
  if (abs >= 1e6) return `${(number / 1e6).toFixed(0)}M`
  if (abs >= 1e3) return `${(number / 1e3).toFixed(0)}k`
  return String(Math.round(number))
}

function prettyFormula(value) {
  const text = String(value ?? '').trim()
  if (!text) return ''
  // Drop explicit "1" subscripts only (C21H24N1O4P1S1 -> C21H24NO4PS); never
  // change any other count.
  return text.replace(/([A-Z][a-z]?)1(?![0-9])/g, '$1')
}

function compactLabel(label) {
  return String(label || '').replace(/_NEG$/, '')
}

function cleanPoints(points) {
  if (!Array.isArray(points)) return []
  const out = []
  for (const point of points) {
    if (!Array.isArray(point) || point.length < 2) continue
    const x = Number(point[0])
    const y = Number(point[1])
    if (Number.isFinite(x) && Number.isFinite(y)) out.push([x, y])
  }
  return out.sort((a, b) => a[0] - b[0])
}

function tipRow(label, value, valueColor = '#f8fafc') {
  return `<div style="display:flex;justify-content:space-between;gap:20px;line-height:1.72;font-size:11px"><span style="color:#60a5fa">${escapeHtml(label)}</span><span style="font-family:${fontMono};color:${valueColor};white-space:nowrap">${value}</span></div>`
}

function emptyChartOption(text) {
  return {
    animation: false,
    graphic: [
      {
        type: 'text',
        left: 'center',
        top: 'middle',
        silent: true,
        style: {
          text,
          fill: chartTheme.muted,
          font: `500 12px ${fontSans}`,
          textAlign: 'center',
          width: 250,
          overflow: 'break',
          lineHeight: 18,
        },
      },
    ],
    series: [],
  }
}

// ---------------------------------------------------------------------------
// Nodes
// ---------------------------------------------------------------------------
function nodeIdOf(node) {
  return String(node?.id ?? node?.nodeId ?? node?.node_id ?? '')
}

function normalizeNode(node) {
  const id = nodeIdOf(node)
  const shortId = String(
    node?.shortId ?? node?.short_id ?? (id.includes(':') ? id.slice(id.lastIndexOf(':') + 1) : id),
  )
  return {
    ...node,
    id,
    shortId,
    label: String(node?.label ?? node?.alias ?? shortId ?? id),
    mz: toNumber(node?.mz),
    rt: toNumber(node?.rt),
    cluster: node?.cluster ?? null,
    clusterSize: toNumber(node?.clusterSize ?? node?.cluster_size),
    annotationStatus: String(node?.annotationStatus ?? node?.annotation_status ?? 'none'),
    compound: node?.compound ?? null,
    library: node?.library ?? null,
    formula: node?.formula ?? null,
    formulaSource: node?.formulaSource ?? node?.formula_source ?? null,
    carbons: toNumber(node?.carbons),
    degree: toNumber(node?.degree) ?? 0,
    isfDegree: toNumber(node?.isfDegree ?? node?.isf_degree) ?? 0,
    isCandidate: Boolean(node?.isCandidate ?? node?.is_candidate),
    isAnnotated: Boolean(node?.isAnnotated ?? node?.is_annotated),
    isContext: Boolean(node?.isContext ?? node?.is_context),
    mockArea: toNumber(node?.mockArea ?? node?.mock_area),
  }
}

function statusInfoOf(nodeOrStatus) {
  const raw = String(
    typeof nodeOrStatus === 'string' ? nodeOrStatus : (nodeOrStatus?.annotationStatus ?? ''),
  ).toLowerCase()
  if (raw === 'ms2' || raw === 'ms2_hit' || raw === 'ms2-level' || raw === 'ms2_level') return STATUS_META.ms2
  if (raw === 'ms2_carbon_conflict' || raw === 'ms2_conflict' || raw === 'ms2-carbon-conflict') return STATUS_META.ms2_conflict
  if (raw === 'ms1_carbon_conflict' || raw === 'ms1_conflict' || raw === 'conflict') return STATUS_META.conflict
  if (raw === 'ms1_only_hit' || raw === 'ms1' || raw === 'ms1-only' || raw === 'ms1_only') return STATUS_META.ms1
  if (raw === 'none' || raw === '') return STATUS_META.none
  return { key: 'none', label: raw.replace(/[_-]+/g, ' '), color: chartColors.slate }
}

const rawNodes = computed(() => (
  Array.isArray(selected.value.nodes) ? selected.value.nodes.map(normalizeNode) : []
))

const clusterNodes = computed(() => {
  const nodes = rawNodes.value
  const inCluster = nodes.filter((node) => node.cluster === clusterId.value)
  const base = inCluster.length ? inCluster : nodes.filter((node) => !node.isContext)
  const seen = new Set()
  return base
    .filter((node) => {
      if (!node.id || seen.has(node.id)) return false
      seen.add(node.id)
      return true
    })
    .sort((a, b) => String(a.label).localeCompare(String(b.label), undefined, { numeric: true }))
})

function edgeSourceOf(edge) {
  return String(edge?.source ?? edge?.from ?? edge?.fromNode ?? edge?.from_node ?? '')
}

function edgeTargetOf(edge) {
  return String(edge?.target ?? edge?.to ?? edge?.toNode ?? edge?.to_node ?? '')
}

function normalizeEdge(edge) {
  return {
    ...edge,
    id: String(edge?.id ?? ''),
    source: edgeSourceOf(edge),
    target: edgeTargetOf(edge),
    fromLabel: String(edge?.fromLabel ?? edge?.from_label ?? ''),
    toLabel: String(edge?.toLabel ?? edge?.to_label ?? ''),
    type: String(edge?.type ?? '').toLowerCase(),
    annotation: String(edge?.annotation ?? ''),
    neutralLoss: String(edge?.neutralLoss ?? edge?.neutral_loss ?? ''),
    deltaMz: toNumber(edge?.deltaMz ?? edge?.delta_mz),
    deltaPpm: toNumber(edge?.deltaPpm ?? edge?.delta_ppm),
    rtDiff: toNumber(edge?.rtDiff ?? edge?.rt_diff),
    coreEdge: Boolean(edge?.coreEdge ?? edge?.core_edge),
  }
}

// `selected.edges` holds the 11 intra-cluster edges; `selected.incidentEdges`
// adds the real ISF context edge E03559 (M503T312_NEG -> CP26086). The union is
// the 12-edge focus view.
const rawEdges = computed(() => {
  const result = []
  if (Array.isArray(selected.value.edges)) result.push(...selected.value.edges)
  if (Array.isArray(selected.value.incidentEdges)) result.push(...selected.value.incidentEdges)
  return result
})

const contextNodes = computed(() => {
  const present = new Set(clusterNodes.value.map((node) => node.id))
  const list = []
  const add = (raw) => {
    const node = normalizeNode(raw)
    if (!node.id || present.has(node.id)) return
    present.add(node.id)
    list.push(node)
  }

  // Preferred: the real context node object supplied by the data module.
  if (Array.isArray(selected.value.contextNodes)) {
    for (const node of selected.value.contextNodes) add(node)
  }
  // Context nodes that were placed inside `selected.nodes` (cluster is null).
  for (const node of rawNodes.value) if (!present.has(node.id)) add(node)

  // Defensive fallback: derive a minimal context node from the incident edge
  // if `contextNodes` is absent (m/z from the edge delta; label from the edge).
  for (const raw of rawEdges.value) {
    const edge = normalizeEdge(raw)
    for (const id of [edge.source, edge.target]) {
      if (!id || present.has(id)) continue
      const otherId = edge.source === id ? edge.target : edge.source
      const other = clusterNodes.value.find((node) => node.id === otherId)
        || list.find((node) => node.id === otherId)
      const sourceIsThis = edge.source === id
      let mz = null
      if (other && edge.deltaMz != null && other.mz != null) {
        mz = sourceIsThis ? other.mz - edge.deltaMz : other.mz + edge.deltaMz
      }
      add({
        id,
        shortId: id.includes(':') ? id.slice(id.lastIndexOf(':') + 1) : id,
        label: (sourceIsThis ? edge.fromLabel : edge.toLabel) || id,
        mz: mz != null ? Number(mz.toFixed(6)) : null,
        rt: other?.rt ?? null,
        cluster: null,
        clusterSize: 1,
        annotationStatus: 'none',
        compound: null,
        library: null,
        formula: null,
        carbons: null,
        degree: 1,
        isfDegree: edge.type === 'isf' ? 1 : 0,
        isCandidate: false,
        isAnnotated: false,
        isContext: true,
      })
    }
  }
  return list
})

const allNodes = computed(() => [...clusterNodes.value, ...contextNodes.value])
const nodeById = computed(() => new Map(allNodes.value.map((node) => [node.id, node])))

const allEdges = computed(() => {
  const nodes = nodeById.value
  const seen = new Set()
  const out = []
  for (const raw of rawEdges.value) {
    const edge = normalizeEdge(raw)
    if (!edge.id || seen.has(edge.id)) continue
    const from = nodes.get(edge.source)
    const to = nodes.get(edge.target)
    if (!from || !to) continue
    if (!edge.fromLabel) edge.fromLabel = from.label || from.shortId || from.id
    if (!edge.toLabel) edge.toLabel = to.label || to.shortId || to.id
    seen.add(edge.id)
    out.push(edge)
  }
  return out
})

const shownDegreeMap = computed(() => {
  const map = new Map()
  for (const node of allNodes.value) map.set(node.id, 0)
  for (const edge of allEdges.value) {
    map.set(edge.source, (map.get(edge.source) || 0) + 1)
    map.set(edge.target, (map.get(edge.target) || 0) + 1)
  }
  return map
})

function shownDegree(id) {
  return shownDegreeMap.value.get(id) || 0
}

// ---------------------------------------------------------------------------
// Edge helpers
// ---------------------------------------------------------------------------
function edgeMeta(type) {
  const key = String(type || '').toLowerCase()
  return EDGE_META[key] || { key, label: key ? key.replace(/_/g, ' ') : 'Edge', color: chartColors.slate }
}

function edgeColor(type) {
  return edgeMeta(type).color
}

function edgeSoft(type) {
  return hexToRgba(edgeColor(type), 0.12)
}

function edgeBorder(type) {
  return hexToRgba(edgeColor(type), 0.42)
}

function edgeTypeName(type) {
  return edgeMeta(type).label
}

function edgeKindText(type) {
  if (type === 'isf') return 'ISF'
  return String(type || 'relation')
}

function edgePreference(edge) {
  const typeRank = EDGE_TYPE_RANK[edge.type] ?? 3
  return (edge.coreEdge ? 0 : 3) + typeRank
}

function edgeCompare(a, b) {
  const diff = edgePreference(a) - edgePreference(b)
  if (diff !== 0) return diff
  return a.id.localeCompare(b.id)
}

function relationHeadline(edge) {
  if (!edge) return ''
  if (edge.type === 'isf') {
    return edge.neutralLoss ? `${edge.neutralLoss} loss` : (edge.annotation || 'In-source fragment')
  }
  return edge.annotation || edgeTypeName(edge.type)
}

function relationArrowLabel(edge) {
  if (!edge) return ''
  if (edge.type === 'isf') {
    const mass = edge.deltaMz != null ? Math.abs(edge.deltaMz) : null
    return `${edge.neutralLoss || 'Neutral loss'}${mass != null ? ` · ${fmtNum(mass, 3)} Da` : ''}`
  }
  if (edge.type === 'isotope') {
    return edge.annotation || (edge.deltaMz != null ? `Δm/z ${fmtNum(edge.deltaMz, 4)}` : 'Isotope relation')
  }
  return edge.annotation || 'Adduct relation'
}

function relationDeltaText(edge) {
  if (!edge) return ''
  return `Δm/z ${signedValue(edge.deltaMz, 4)}`
}

function relationMetaText(edge) {
  if (!edge) return ''
  const bits = []
  if (edge.deltaPpm != null) bits.push(`${fmtNum(edge.deltaPpm, 2)} ppm`)
  bits.push(edge.coreEdge ? 'core edge' : 'context edge')
  return bits.join(' · ')
}

function edgeGraphLabel(edge) {
  if (!edge) return ''
  if (edge.type === 'isf') return relationArrowLabel(edge)
  return edge.annotation || edgeTypeName(edge.type)
}

function preferredIncidentEdge(id) {
  if (!id) return null
  const list = allEdges.value
    .filter((edge) => edge.source === id || edge.target === id)
    .sort(edgeCompare)
  return list[0] || null
}

// ---------------------------------------------------------------------------
// Selection state
// ---------------------------------------------------------------------------
function resolveNodeId(candidate) {
  if (!candidate) return ''
  const text = String(candidate)
  if (nodeById.value.has(text)) return text
  const match = allNodes.value.find((node) => node.label === text || node.shortId === text)
  return match?.id || ''
}

const initialNodeId = resolveNodeId(selected.value.selectedNodeId || traceNetwork.selectedNodeId)
const selectedNodeId = ref(
  initialNodeId || clusterNodes.value[0]?.id || allNodes.value[0]?.id || '',
)
const selectedEdgeId = ref(preferredIncidentEdge(selectedNodeId.value)?.id || '')

const selectedNode = computed(() => nodeById.value.get(selectedNodeId.value) || null)
const selectedEdge = computed(() => allEdges.value.find((edge) => edge.id === selectedEdgeId.value) || null)
const selectedInfo = computed(() => statusInfoOf(selectedNode.value))
const selectedIsContext = computed(() => (
  Boolean(selectedNode.value) && !clusterNodes.value.some((node) => node.id === selectedNode.value.id)
))
const selectedClusterText = computed(() => {
  const node = selectedNode.value
  if (!node) return ''
  if (selectedIsContext.value) return 'ISF context · not clustered'
  const size = node.clusterSize ?? clusterNodes.value.length
  return `${node.cluster || clusterId.value} · ${size} features`
})

const incidentForSelected = computed(() => {
  const id = selectedNodeId.value
  if (!id) return []
  return allEdges.value
    .filter((edge) => edge.source === id || edge.target === id)
    .sort(edgeCompare)
})

function selectNode(id) {
  const next = String(id || '')
  if (!nodeById.value.has(next)) return
  selectedNodeId.value = next
  selectedEdgeId.value = preferredIncidentEdge(next)?.id || ''
}

function selectEdge(id) {
  const edge = allEdges.value.find((item) => item.id === String(id || ''))
  if (!edge) return
  selectedEdgeId.value = edge.id
  const current = selectedNodeId.value
  if (current === edge.source || current === edge.target) return
  // Keep the EIC on a CL0007 feature whenever the clicked relation has a
  // cluster endpoint; for the ISF edge (context -> CP26086) that is the target.
  const clusterIds = new Set(clusterNodes.value.map((node) => node.id))
  selectedNodeId.value = clusterIds.has(edge.source)
    ? edge.source
    : clusterIds.has(edge.target)
      ? edge.target
      : edge.source
}

function onGraphClick(params) {
  if (!params) return
  if (params.dataType === 'node') {
    const node = params.data?.node
    if (node?.id) selectNode(node.id)
  } else if (params.dataType === 'edge') {
    const edge = params.data?.edge
    if (edge?.id) selectEdge(edge.id)
  }
}

const selectedEdgeEnds = computed(() => {
  const edge = selectedEdge.value
  if (!edge) return null
  const a = nodeById.value.get(edge.source) || null
  const b = nodeById.value.get(edge.target) || null
  if (!a || !b) return null
  return { a, b }
})

// ---------------------------------------------------------------------------
// Responsive flag + chart heights
// ---------------------------------------------------------------------------
const compact = ref(false)
let compactMedia = null

function syncCompact() {
  compact.value = typeof window !== 'undefined' && typeof window.matchMedia === 'function'
    ? window.matchMedia('(max-width: 720px)').matches
    : false
}

onMounted(() => {
  syncCompact()
  if (typeof window !== 'undefined' && typeof window.matchMedia === 'function') {
    compactMedia = window.matchMedia('(max-width: 720px)')
    if (typeof compactMedia.addEventListener === 'function') compactMedia.addEventListener('change', syncCompact)
    else if (typeof compactMedia.addListener === 'function') compactMedia.addListener(syncCompact)
  }
})

onBeforeUnmount(() => {
  if (!compactMedia) return
  if (typeof compactMedia.removeEventListener === 'function') compactMedia.removeEventListener('change', syncCompact)
  else if (typeof compactMedia.removeListener === 'function') compactMedia.removeListener(syncCompact)
  compactMedia = null
})

const graphHeight = computed(() => (compact.value ? '352px' : '522px'))
const eicHeight = computed(() => (compact.value ? '306px' : '352px'))
const ms1Height = computed(() => (compact.value ? '326px' : '360px'))
const overviewHeight = computed(() => (compact.value ? '288px' : '318px'))
const sizeHeight = computed(() => (compact.value ? '288px' : '373px'))

// ---------------------------------------------------------------------------
// Graph
// ---------------------------------------------------------------------------
function graphLayoutFor(node) {
  const preset = GRAPH_LAYOUT[node.label] || GRAPH_LAYOUT[node.shortId]
  if (preset) return preset
  const index = Math.max(0, allNodes.value.findIndex((item) => item.id === node.id))
  const slot = GRAPH_FALLBACK[index % GRAPH_FALLBACK.length]
  return { x: slot[0], y: slot[1], labelPos: 'bottom' }
}

const presentStatuses = computed(() => {
  const seen = new Set(allNodes.value.map((node) => statusInfoOf(node).key))
  return STATUS_ORDER.map((key) => STATUS_META[key]).filter((meta) => seen.has(meta.key))
})

const presentEdgeTypes = computed(() => {
  const seen = new Set(allEdges.value.map((edge) => edgeMeta(edge.type).key))
  return EDGE_ORDER.map((key) => EDGE_META[key]).filter((meta) => seen.has(meta.key))
})

const graphSubtitle = computed(() => {
  const bits = [`${clusterNodes.value.length} ${clusterId.value} nodes`]
  if (contextNodes.value.length) bits.push(`+ ${contextNodes.value.length} context node`)
  bits.push('node fill = annotation level', 'edge colour = relation type')
  return bits.join(' · ')
})

const graphFootnote = computed(() => {
  const clusterCount = clusterNodes.value.length
  const contextCount = contextNodes.value.length
  const total = allEdges.value.length
  const core = allEdges.value.filter((edge) => edge.coreEdge).length
  const context = total - core
  const bits = [
    `Focused view: ${clusterCount} ${clusterId.value} nodes${contextCount ? ` + ${contextCount} ISF context node` : ''} · ${total} edges (${core} core · ${context} context).`,
  ]
  // Node `degree` is the full-network degree from the legacy export. Any
  // difference against the shown degree is a further edge outside this view.
  const extraStubs = allNodes.value
    .map((node) => ({ label: node.label, extra: Math.max(0, (toNumber(node.degree) ?? 0) - shownDegree(node.id)) }))
    .filter((item) => item.extra > 0)
  const hidden = extraStubs.reduce((sum, item) => sum + item.extra, 0)
  if (hidden > 0) {
    const fromLabels = extraStubs.map((item) => item.label).join(', ')
    bits.push(`${hidden} further context edge${hidden === 1 ? '' : 's'} touching ${clusterId.value}${fromLabels ? ` (from ${fromLabels})` : ''} ${hidden === 1 ? 'is' : 'are'} not drawn; network degree includes ${hidden === 1 ? 'it' : 'them'}.`)
  }
  bits.push('Annotations are putative.')
  return bits.join(' ')
})

const graphAriaLabel = computed(() => {
  const selectedText = selectedNode.value?.label || 'none'
  const contextText = contextNodes.value.length
    ? ` plus ${contextNodes.value.length} ISF context node (${contextNodes.value.map((node) => node.label).join(', ')})`
    : ''
  return `Interactive graph of focus cluster ${clusterId.value}: ${clusterNodes.value.length} features${contextText}, ${allEdges.value.length} relations. Selected node ${selectedText}${selectedEdge.value ? `; selected relation ${selectedEdge.value.id}` : ''}. Click a node or relation; the inspector lists below offer the same selection by keyboard.`
})

function graphNodeTooltip(params) {
  const node = params?.data?.node
  if (!node) return ''
  const info = statusInfoOf(node)
  const formula = prettyFormula(node.formula)
  const formulaText = formula
    ? `${formula}${node.carbons != null ? ` · ${node.carbons} C` : ''}${node.formulaSource === 'mass_only_tentative' ? ' (tentative)' : ''}`
    : '—'
  const compound = node.compound || (info.key === 'none' ? 'Unannotated feature' : '—')
  const clusterText = node.cluster
    ? `${node.cluster} · ${node.clusterSize ?? clusterNodes.value.length} features`
    : 'Context node · not clustered'
  return `<div style="font-weight:700;font-size:12.5px;color:#f8fafc;line-height:1.4">${params.marker || ''} ${escapeHtml(node.label)}</div>
    <div style="font-size:9.5px;color:#60a5fa;font-family:${fontMono};margin-bottom:5px;overflow-wrap:anywhere">${escapeHtml(node.shortId)}${node.id !== node.shortId ? ` · ${escapeHtml(node.id)}` : ''}</div>
    ${tipRow('Annotation level', `<span style="color:${info.color}">${escapeHtml(info.label)}</span>`)}
    ${tipRow('Compound', escapeHtml(compound))}
    ${tipRow('Formula · C', escapeHtml(formulaText))}
    ${tipRow('m/z', fmtValue(node.mz, 4))}
    ${tipRow('RT', `${fmtValue(node.rt, 2)} s`)}
    ${tipRow('Cluster', escapeHtml(clusterText))}
    ${tipRow('Network degree', `${node.degree}${node.isfDegree ? ` · ${node.isfDegree} ISF` : ''}`)}
    <div style="margin-top:6px;padding-top:5px;border-top:1px solid rgba(226, 232, 240, .14);font-size:9.5px;color:#60a5fa">Click to inspect this feature's mock EIC</div>`
}

function graphEdgeTooltip(params) {
  const edge = params?.data?.edge
  if (!edge) return ''
  const meta = edgeMeta(edge.type)
  const lossText = edge.type === 'isf' && edge.deltaMz != null
    ? ` · ${fmtNum(Math.abs(edge.deltaMz), 3)} Da loss`
    : ''
  return `<div style="font-weight:700;font-size:12px;color:#f8fafc;line-height:1.45">${params.marker || ''} ${escapeHtml(edge.fromLabel)} <span style="color:#60a5fa">→</span> ${escapeHtml(edge.toLabel)}</div>
    <div style="font-size:9.8px;color:#60a5fa;margin:2px 0 5px">${escapeHtml(meta.label)} relation · ${escapeHtml(edge.id)} · ${edge.coreEdge ? 'core' : 'context'} edge</div>
    ${tipRow('Annotation', escapeHtml(relationHeadline(edge)))}
    ${tipRow('Δm/z', `${signedValue(edge.deltaMz, 4)}${escapeHtml(lossText)}`)}
    ${tipRow('Δ ppm', fmtValue(edge.deltaPpm, 2))}
    ${tipRow('RT difference', `${fmtValue(edge.rtDiff ?? 0, 2)} s`)}
    <div style="margin-top:6px;padding-top:5px;border-top:1px solid rgba(226, 232, 240, .14);font-size:9.5px;color:#60a5fa">Click to load this A/B MS1 relation</div>`
}

const graphOption = computed(() => {
  const nodes = allNodes.value
  if (!nodes.length) return emptyChartOption('No focus-cluster nodes are available in the network result.')
  const selectedId = selectedNodeId.value
  const activeEdge = selectedEdge.value
  const endpointIds = new Set(activeEdge ? [activeEdge.source, activeEdge.target] : [])
  const isCompact = compact.value
  const margins = isCompact
    ? { left: 44, right: 34, top: 38, bottom: 34 }
    : { left: 108, right: 60, top: 56, bottom: 68 }

  const graphNodes = nodes.map((node) => {
    const info = statusInfoOf(node)
    const layout = graphLayoutFor(node)
    const isSelected = node.id === selectedId
    const isEndpoint = endpointIds.has(node.id)
    const isContext = !clusterNodes.value.some((item) => item.id === node.id)
    const base = isCompact
      ? 14 + Math.min(10, shownDegree(node.id) * 2.6)
      : 18 + Math.min(14, shownDegree(node.id) * 3.3)
    const size = Math.round((base + (isSelected ? (isCompact ? 6 : 8) : 0)) * 10) / 10
    const ringColor = isSelected
      ? chartTheme.ink
      : isEndpoint
        ? edgeColor(activeEdge.type)
        : chartTheme.surface
    const showLabel = !isCompact || isSelected || info.key !== 'none' || isContext
    const displayLabel = isCompact ? compactLabel(node.label) : node.label
    return {
      id: node.id,
      name: node.id,
      x: layout.x,
      y: layout.y,
      symbol: isContext ? 'diamond' : 'circle',
      symbolSize: size,
      node,
      ...(showLabel
        ? {
            label: {
              show: true,
              position: layout.labelPos || 'bottom',
              distance: isCompact ? 4 : 6,
              formatter: displayLabel,
              color: isSelected ? chartTheme.ink : chartTheme.inkSoft,
              fontFamily: fontMono,
              fontSize: isCompact ? 8.2 : 9.4,
              fontWeight: isSelected ? 700 : 500,
              backgroundColor: 'rgba(255, 255, 255, .86)',
              borderColor: isSelected ? hexToRgba(chartTheme.ink, 0.18) : 'transparent',
              borderWidth: isSelected ? 1 : 0,
              borderRadius: 4,
              padding: [1, 3],
            },
          }
        : { label: { show: false } }),
      itemStyle: {
        color: info.color,
        borderColor: ringColor,
        borderWidth: isSelected ? 3.2 : isEndpoint ? 2.6 : 2,
        borderType: isContext && !isEndpoint && !isSelected ? 'dashed' : 'solid',
        shadowBlur: isSelected ? 22 : 10,
        shadowColor: hexToRgba(info.color, isSelected ? 0.58 : 0.26),
        opacity: 1,
      },
      emphasis: {
        scale: 1.14,
        label: {
          show: true,
          position: layout.labelPos || 'bottom',
          distance: isCompact ? 4 : 6,
          formatter: displayLabel,
          color: chartTheme.inkStrong,
          fontFamily: fontMono,
          fontSize: isCompact ? 8.6 : 10,
          fontWeight: 700,
          backgroundColor: 'rgba(255, 255, 255, .97)',
          borderColor: hexToRgba(chartTheme.ink, 0.16),
          borderWidth: 1,
          borderRadius: 5,
          padding: [3, 6],
        },
        itemStyle: { borderColor: chartTheme.ink, borderWidth: 2.6 },
      },
    }
  })

  const graphLinks = [...allEdges.value]
    .sort((a, b) => Number(a.id === activeEdge?.id) - Number(b.id === activeEdge?.id))
    .map((edge) => {
      const meta = edgeMeta(edge.type)
      const isSelected = edge.id === activeEdge?.id
      const color = meta.color
      return {
        source: edge.source,
        target: edge.target,
        edge,
        lineStyle: {
          color: hexToRgba(color, isSelected ? 1 : edge.coreEdge ? 0.78 : 0.6),
          width: isSelected ? 4 : edge.coreEdge ? 2.3 : 1.5,
          type: edge.coreEdge ? 'solid' : 'dashed',
          opacity: isSelected ? 1 : edge.coreEdge ? 0.9 : 0.82,
          curveness: edge.coreEdge ? 0.05 : 0.14,
          shadowBlur: isSelected ? 12 : 0,
          shadowColor: hexToRgba(color, 0.55),
        },
        emphasis: { lineStyle: { width: isSelected ? 4.4 : 3, opacity: 1 } },
        label: {
          show: isSelected,
          formatter: isSelected ? edgeGraphLabel(edge) : '',
          position: 'middle',
          distance: 4,
          color: chartTheme.inkStrong,
          fontFamily: fontSans,
          fontSize: isCompact ? 9 : 9.8,
          fontWeight: 700,
          backgroundColor: 'rgba(255, 255, 255, .96)',
          borderColor: hexToRgba(color, 0.48),
          borderWidth: 1,
          borderRadius: 5,
          padding: isCompact ? [2, 4] : [3, 6],
        },
      }
    })

  return {
    animation: true,
    animationDuration: 520,
    animationEasing: 'cubicOut',
    tooltip: tooltip({
      trigger: 'item',
      confine: true,
      extraCssText: 'border-radius: 11px; box-shadow: 0 18px 42px -16px rgba(8, 18, 38, .55); max-width: 330px; white-space: normal;',
      formatter: (params) => (
        params?.dataType === 'edge' ? graphEdgeTooltip(params) : graphNodeTooltip(params)
      ),
    }),
    series: [
      {
        type: 'graph',
        layout: 'none',
        left: margins.left,
        right: margins.right,
        top: margins.top,
        bottom: margins.bottom,
        roam: true,
        draggable: false,
        zoom: 1,
        scaleLimit: { min: 0.7, max: 4 },
        edgeSymbol: ['none', 'none'],
        data: graphNodes,
        links: graphLinks,
        label: { show: false },
        lineStyle: { color: 'source', opacity: 0.8 },
        // Hover emphasis deliberately does not dim non-adjacent nodes: the
        // EChart component re-applies the option on selection, and a stale
        // adjacency-focus state would otherwise leave the graph dimmed after a
        // click. Selection is expressed by the explicit ring / edge styling.
        emphasis: {
          lineStyle: { width: 3, opacity: 1 },
        },
        animationDuration: 520,
        animationEasing: 'cubicOut',
      },
    ],
  }
})

// ---------------------------------------------------------------------------
// Mock EIC overlay (selected feature + up to 5 CL0007 members)
// ---------------------------------------------------------------------------
const EIC_LIMIT = 6

const eicById = computed(() => {
  const map = new Map()
  for (const trace of traceEic.value) {
    if (trace && trace.nodeId != null) map.set(String(trace.nodeId), trace)
  }
  return map
})

const eicEntries = computed(() => {
  const byId = eicById.value
  const chosen = []
  const push = (id) => {
    const key = String(id || '')
    if (key && byId.has(key) && !chosen.includes(key)) chosen.push(key)
  }
  // The selected feature always comes first (and is drawn heavier).
  push(selectedNodeId.value)
  const ranked = [...clusterNodes.value].sort((a, b) => (
    shownDegree(b.id) - shownDegree(a.id)
    || (toNumber(b.degree) ?? 0) - (toNumber(a.degree) ?? 0)
    || String(a.label).localeCompare(String(b.label))
  ))
  for (const node of ranked) {
    if (chosen.length >= EIC_LIMIT) break
    push(node.id)
  }
  for (const trace of traceEic.value) {
    if (chosen.length >= EIC_LIMIT) break
    push(trace.nodeId)
  }
  return chosen
    .map((id) => {
      const trace = byId.get(id)
      const node = nodeById.value.get(id) || {
        id,
        shortId: id.includes(':') ? id.slice(id.lastIndexOf(':') + 1) : id,
        label: trace?.label || id,
        annotationStatus: 'none',
      }
      return {
        id,
        node,
        trace,
        label: String(node.label || trace?.label || id),
        color: statusInfoOf(node).color,
        points: cleanPoints(trace?.points),
      }
    })
    .filter((entry) => entry.points.length > 0)
})

const eicSelectedEntry = computed(() => (
  eicEntries.value.find((entry) => entry.id === selectedNodeId.value) || null
))

const eicApex = computed(() => {
  const entry = eicSelectedEntry.value
  if (!entry || !entry.points.length) return null
  let best = entry.points[0]
  for (const point of entry.points) if (point[1] > best[1]) best = point
  const apexRt = toNumber(entry.trace?.apexRt)
  const apexIntensity = toNumber(entry.trace?.apexIntensity)
  return {
    rt: best[0],
    intensity: best[1],
    recordedRt: apexRt,
    recordedIntensity: apexIntensity,
  }
})

const eicSubtitle = computed(() => {
  const count = eicEntries.value.length
  if (!count) return 'No extracted EIC traces are available for the focus cluster'
  const note = eicSelectedEntry.value
    ? 'selected trace emphasised'
    : 'CL0007 traces shown — no EIC for the context node'
  return `Mock ¹²C run · summed MS1 intensity · native mzML RT (s) · ${count} traces · ${note}`
})

const eicFootnote = computed(() => {
  const p = traceParams.value
  const bits = []
  bits.push(`Mock ¹²C run (${traceSample}) · EIC sums MS1 peaks within ±${p.ppm} ppm over ±${p.rtWindow} s (${p.scans} native scans/trace; zeros kept).`)
  if (eicApex.value && eicSelectedEntry.value) {
    const targetRt = toNumber(selectedNode.value?.rt)
    let apexText = `Selected-trace apex ${fmtNum(eicApex.value.rt, 2)} s (highest extracted point`
    if (targetRt != null) {
      const delta = eicApex.value.rt - targetRt
      const relation = delta < 0 ? `${fmtNum(Math.abs(delta), 2)} s before` : delta > 0 ? `${fmtNum(delta, 2)} s after` : 'at'
      apexText += `; ${relation} the ${fmtNum(targetRt, 2)} s feature RT`
    }
    apexText += ').'
    bits.push(apexText)
  } else if (selectedNode.value) {
    bits.push(`No EIC was extracted for ${selectedNode.value.label} (context node, not a CL0007 member); showing CL0007 traces.`)
  }
  if (eicEntries.value.length < traceEic.value.length) {
    if (eicSelectedEntry.value) {
      bits.push(`Showing ${eicEntries.value.length} of ${traceEic.value.length} extracted member EICs (selected + up to five members).`)
    } else {
      bits.push(`Showing ${eicEntries.value.length} of ${traceEic.value.length} extracted member EICs.`)
    }
  }
  bits.push('Lightly smoothed line; extracted values are unsmoothed.')
  return bits.join(' ')
})

const eicAriaLabel = computed(() => {
  const names = eicEntries.value.map((entry) => entry.label).join(', ')
  if (!names) return 'No extracted EIC traces available'
  return `Mock EIC overlay over native retention time in seconds for ${eicEntries.value.length} CL0007 traces: ${names}. Selected trace: ${selectedNode.value?.label || 'none'}.`
})

const eicOption = computed(() => {
  const entries = eicEntries.value
  if (!entries.length) return emptyChartOption('No extracted EIC traces are available for the focus cluster.')
  const selectedName = eicSelectedEntry.value?.label || ''
  const series = entries.map((entry) => {
    const isSelected = entry.id === selectedNodeId.value
    const color = entry.color
    const seriesItem = {
      name: entry.label,
      type: 'line',
      data: entry.points,
      showSymbol: false,
      smooth: 0.18,
      sampling: 'lttb',
      connectNulls: false,
      z: isSelected ? 5 : 2,
      lineStyle: {
        color,
        width: isSelected ? 3 : 1.6,
        opacity: isSelected ? 1 : 0.82,
      },
      itemStyle: { color },
      emphasis: {
        focus: 'series',
        lineStyle: { width: isSelected ? 3.3 : 2.3, opacity: 1 },
      },
    }
    if (isSelected) {
      seriesItem.areaStyle = { color: lineGradient(color, 0.2, 0.015) }
      if (eicApex.value) {
        seriesItem.markLine = {
          silent: true,
          symbol: 'none',
          animation: false,
          lineStyle: { color: hexToRgba(chartTheme.ink, 0.42), width: 1.2, type: 'dashed' },
          label: {
            show: true,
            position: 'end',
            distance: [0, 6],
            align: 'center',
            formatter: `apex ${fmtNum(eicApex.value.rt, 2)} s`,
            color: chartTheme.inkSoft,
            fontFamily: fontMono,
            fontSize: 9,
            fontWeight: 600,
            backgroundColor: 'rgba(255, 255, 255, .92)',
            borderColor: hexToRgba(chartTheme.ink, 0.14),
            borderWidth: 1,
            borderRadius: 4,
            padding: [2, 5],
          },
          data: [{ xAxis: eicApex.value.rt }],
        }
      }
    }
    return seriesItem
  })

  return {
    animation: true,
    animationDuration: 720,
    animationEasing: 'cubicOut',
    animationDurationUpdate: 420,
    color: entries.map((entry) => entry.color),
    tooltip: tooltip({
      trigger: 'axis',
      confine: true,
      formatter: (params) => {
        const list = (Array.isArray(params) ? params : [params]).filter(Boolean)
        if (!list.length) return ''
        const first = list[0]
        const rt = Number(Array.isArray(first.value) ? first.value[0] : first.axisValue)
        if (!Number.isFinite(rt)) return ''
        const rows = list
          .filter((item) => item.value != null)
          .map((item) => {
            const intensity = Number(Array.isArray(item.value) ? item.value[1] : item.value)
            return { name: item.seriesName, marker: item.marker || '', intensity }
          })
          .filter((item) => Number.isFinite(item.intensity))
          .sort((a, b) => {
            const aSelected = a.name === selectedName ? 0 : 1
            const bSelected = b.name === selectedName ? 0 : 1
            if (aSelected !== bSelected) return aSelected - bSelected
            return b.intensity - a.intensity
          })
        if (!rows.length) return ''
        const body = rows.map((row) => (
          `<div style="display:flex;align-items:center;justify-content:space-between;gap:22px;line-height:1.72;font-size:11px"><span style="display:inline-flex;align-items:center;gap:5px;color:#e2e8f0">${row.marker}${escapeHtml(row.name)}</span><span style="font-family:${fontMono};color:#f8fafc;white-space:nowrap">${fmtInt(row.intensity)}</span></div>`
        )).join('')
        return `<div style="font-weight:700;font-size:12px;margin-bottom:1px">RT ${fmtNum(rt, 2)} s</div>
          <div style="font-family:${fontMono};font-size:9px;color:#60a5fa;margin-bottom:5px;letter-spacing:.03em">SUMMED MS1 INTENSITY</div>${body}`
      },
    }),
    legend: legend({
      type: 'scroll',
      top: 0,
      left: 2,
      right: 2,
      itemWidth: 12,
      itemHeight: 8,
      itemGap: 11,
      icon: 'roundRect',
      textStyle: { color: chartTheme.inkSoft, fontSize: 9.5, fontFamily: fontSans },
      pageIconSize: 9,
      pageIconColor: chartTheme.muted,
      pageIconInactiveColor: chartTheme.faint,
      pageTextStyle: { color: chartTheme.muted, fontSize: 9, fontFamily: fontMono },
      formatter: (name) => {
        const short = compactLabel(name)
        return name === selectedName ? `${short} · selected` : short
      },
    }),
    grid: baseGrid({ left: 12, right: 46, top: 44, bottom: 50 }),
    xAxis: valueAxis({
      scale: true,
      name: 'RT (s)',
      nameLocation: 'middle',
      nameGap: 27,
      nameTextStyle: { color: chartTheme.muted, fontFamily: fontSans, fontSize: 10, fontWeight: 600 },
      axisLabel: {
        color: chartTheme.muted,
        fontSize: 9.5,
        fontFamily: fontMono,
        formatter: (value) => fmtNum(value, 0),
      },
      splitLine: { lineStyle: { color: chartTheme.grid, type: 'dashed' } },
    }),
    yAxis: valueAxis({
      name: compact.value ? 'intensity' : 'summed intensity',
      nameLocation: 'end',
      nameGap: 10,
      nameTextStyle: {
        color: chartTheme.muted,
        fontFamily: fontSans,
        fontSize: 9.5,
        fontWeight: 600,
        align: 'left',
      },
      axisLabel: {
        color: chartTheme.muted,
        fontSize: 9.5,
        fontFamily: fontMono,
        formatter: compactIntensity,
      },
      splitLine: { lineStyle: { color: chartTheme.grid, type: 'dashed' } },
    }),
    dataZoom: axisZoom({ x: true, y: true }),
    series,
  }
})

// ---------------------------------------------------------------------------
// A/B MS1 overlay for the selected relation
// ---------------------------------------------------------------------------
const ms1ByNode = computed(() => {
  const map = new Map()
  for (const trace of traceMs1.value) {
    if (trace && trace.nodeId != null) map.set(String(trace.nodeId), trace)
  }
  return map
})

function ms1TraceFor(node) {
  if (!node) return null
  let trace = ms1ByNode.value.get(node.id)
  if (!trace) trace = traceMs1.value.find((item) => String(item.label || '') === String(node.label || ''))
  if (!trace || !Array.isArray(trace.peaks) || !trace.peaks.length) return null
  return trace
}

const ms1TraceA = computed(() => ms1TraceFor(selectedEdgeEnds.value?.a) || null)
const ms1TraceB = computed(() => ms1TraceFor(selectedEdgeEnds.value?.b) || null)
const ms1PeaksA = computed(() => cleanPoints(ms1TraceA.value?.peaks))
const ms1PeaksB = computed(() => cleanPoints(ms1TraceB.value?.peaks))

const ms1Mz = computed(() => {
  const ends = selectedEdgeEnds.value
  if (!ends) return { a: null, b: null }
  return {
    a: toNumber(ms1TraceA.value?.mz) ?? toNumber(ends.a.mz),
    b: toNumber(ms1TraceB.value?.mz) ?? toNumber(ends.b.mz),
  }
})

const ms1MaxIntensity = computed(() => {
  let max = 0
  for (const [, intensity] of ms1PeaksA.value) if (intensity > max) max = intensity
  for (const [, intensity] of ms1PeaksB.value) if (intensity > max) max = intensity
  return Math.max(1, max)
})

const ms1Missing = computed(() => {
  const ends = selectedEdgeEnds.value
  if (!ends) return []
  const missing = []
  if (!ms1PeaksA.value.length) missing.push(`A (${ends.a.label || ends.a.shortId})`)
  if (!ms1PeaksB.value.length) missing.push(`B (${ends.b.label || ends.b.shortId})`)
  return missing
})

const ms1Names = computed(() => {
  const ends = selectedEdgeEnds.value
  if (!ends) return { a: 'A', b: 'B' }
  return {
    a: `A · ${ends.a.label || ends.a.shortId}`,
    b: `B · ${ends.b.label || ends.b.shortId}`,
  }
})

const ms1Subtitle = computed(() => {
  const edge = selectedEdge.value
  const ends = selectedEdgeEnds.value
  if (!edge || !ends) return 'Select an incident relation to inspect its A/B MS1 spectra'
  return `A ${ends.a.label} → B ${ends.b.label} · ${relationHeadline(edge)}`
})

const ms1Footnote = computed(() => {
  const edge = selectedEdge.value
  const ends = selectedEdgeEnds.value
  if (!edge || !ends) return 'Select an incident relation to view its A/B MS1 overlay.'
  const p = traceParams.value
  const bits = []
  let opening = `${edge.id} · ${edge.coreEdge ? 'core' : 'context'} ${edgeKindText(edge.type)} · ${relationHeadline(edge)}`
  if (edge.type === 'isf' && edge.deltaMz != null) opening += ` (${fmtNum(Math.abs(edge.deltaMz), 3)} Da loss)`
  opening += ` · Δm/z ${signedValue(edge.deltaMz, 4)} (${fmtValue(edge.deltaPpm, 2)} ppm).`
  bits.push(opening)

  const aScan = toNumber(ms1TraceA.value?.scanIndex)
  const bScan = toNumber(ms1TraceB.value?.scanIndex)
  if (aScan != null && bScan != null && aScan === bScan) {
    const apex = toNumber(ms1TraceA.value?.apexRt)
    bits.push(`A and B are both read from the same mock MS1 scan (scan ${aScan}${apex != null ? `, apex RT ${fmtNum(apex, 2)} s` : ''}); peaks within ±${p.mzWindow} m/z of each target, top ${p.topPeaks} by intensity.`)
  } else {
    bits.push(`Mock ¹²C run (${traceSample}); MS1 scans nearest each node RT, peaks within ±${p.mzWindow} m/z of each target, top ${p.topPeaks} by intensity.`)
  }
  bits.push('Single-scan spectra, not summed or averaged.')
  if (ms1Missing.value.length) {
    bits.push(`Missing spectrum: ${ms1Missing.value.join(' and ')} — only the available trace is drawn.`)
  }
  return bits.join(' ')
})

const ms1AriaLabel = computed(() => {
  const edge = selectedEdge.value
  const ends = selectedEdgeEnds.value
  if (!edge || !ends) return 'No A/B MS1 relation selected'
  return `A/B MS1 overlay for relation ${edge.id}: A ${ends.a.label} and B ${ends.b.label}; dashed m/z markers at ${fmtValue(ms1Mz.value.a, 4)} and ${fmtValue(ms1Mz.value.b, 4)}; arrow labelled ${relationArrowLabel(edge)}.`
})

const ms1Option = computed(() => {
  const edge = selectedEdge.value
  const ends = selectedEdgeEnds.value
  if (!edge || !ends) {
    return emptyChartOption('Select a relation in the graph or inspector to view its A/B MS1 spectra.')
  }
  const peaksA = ms1PeaksA.value
  const peaksB = ms1PeaksB.value
  if (!peaksA.length && !peaksB.length) {
    return emptyChartOption('No MS1 spectra were extracted for this relation.')
  }

  const aColor = statusInfoOf(ends.a).color
  const bColor = statusInfoOf(ends.b).color
  const aName = ms1Names.value.a
  const bName = ms1Names.value.b
  const maxIntensity = ms1MaxIntensity.value
  const yMax = maxIntensity * 1.1
  const arrowY = maxIntensity * 0.8
  const aMz = ms1Mz.value.a
  const bMz = ms1Mz.value.b
  const hasMzA = aMz != null
  const hasMzB = bMz != null
  const aOnLeft = hasMzA && hasMzB ? aMz <= bMz : true

  const baseLabel = {
    show: true,
    position: 'end',
    distance: [6, 5],
    color: chartTheme.ink,
    fontFamily: fontMono,
    fontSize: 10,
    fontWeight: 700,
    backgroundColor: 'rgba(255, 255, 255, .96)',
    borderWidth: 1,
    borderRadius: 4,
    padding: [1, 4],
  }

  const markerItems = []
  if (hasMzA) {
    markerItems.push({
      xAxis: aMz,
      lineStyle: { color: hexToRgba(aColor, 0.9), width: 1.35, type: 'dashed', opacity: 0.95 },
      label: {
        ...baseLabel,
        formatter: 'A',
        color: aColor,
        borderColor: hexToRgba(aColor, 0.4),
        align: aOnLeft ? 'right' : 'left',
      },
    })
  }
  if (hasMzB) {
    markerItems.push({
      xAxis: bMz,
      lineStyle: { color: hexToRgba(bColor, 0.9), width: 1.35, type: 'dashed', opacity: 0.95 },
      label: {
        ...baseLabel,
        formatter: 'B',
        color: bColor,
        borderColor: hexToRgba(bColor, 0.4),
        align: aOnLeft ? 'left' : 'right',
      },
    })
  }

  const annotationBase = {
    type: 'line',
    data: [],
    silent: true,
    animation: false,
    symbol: 'none',
    lineStyle: { opacity: 0 },
    tooltip: { show: false },
    emphasis: { disabled: true },
    legendHoverLink: false,
    z: 14,
  }

  const series = []
  if (peaksA.length) {
    series.push({
      name: aName,
      type: 'bar',
      data: peaksA,
      barWidth: 1.4,
      itemStyle: { color: hexToRgba(aColor, 0.9) },
      emphasis: { focus: 'series', itemStyle: { color: aColor } },
      animationDuration: 560,
      animationEasing: 'cubicOut',
      z: 4,
    })
  }
  if (peaksB.length) {
    series.push({
      name: bName,
      type: 'bar',
      data: peaksB,
      barWidth: 1.4,
      itemStyle: { color: hexToRgba(bColor, 0.62) },
      emphasis: { focus: 'series', itemStyle: { color: bColor } },
      animationDuration: 560,
      animationEasing: 'cubicOut',
      z: 3,
    })
  }
  if (markerItems.length) {
    series.push({
      ...annotationBase,
      name: '__mz-markers',
      markLine: {
        silent: true,
        animation: false,
        symbol: 'none',
        label: { show: true },
        emphasis: { disabled: true },
        data: markerItems,
      },
    })
  }
  if (hasMzA && hasMzB) {
    series.push({
      ...annotationBase,
      name: '__relation-arrow',
      markLine: {
        silent: true,
        animation: false,
        symbol: ['none', 'arrow'],
        symbolSize: 9,
        lineStyle: { color: chartTheme.ink, width: 1.7, type: 'solid', opacity: 0.86 },
        label: {
          show: true,
          position: 'middle',
          distance: [0, 6],
          formatter: relationArrowLabel(edge),
          color: chartTheme.ink,
          fontFamily: fontSans,
          fontSize: 10.5,
          fontWeight: 700,
          backgroundColor: 'rgba(255, 255, 255, .96)',
          borderColor: hexToRgba(chartTheme.ink, 0.16),
          borderWidth: 1,
          borderRadius: 5,
          padding: [3, 6],
        },
        emphasis: { disabled: true },
        data: [[{ coord: [aMz, arrowY] }, { coord: [bMz, arrowY] }]],
      },
    })
  }

  const legendData = []
  if (peaksA.length) legendData.push({ name: aName, icon: 'circle' })
  if (peaksB.length) legendData.push({ name: bName, icon: 'rect' })

  return {
    animation: true,
    animationDuration: 560,
    animationEasing: 'cubicOut',
    animationDurationUpdate: 360,
    tooltip: tooltip({
      trigger: 'item',
      confine: true,
      formatter: (params) => {
        if (!params || params.seriesName === '__mz-markers' || params.seriesName === '__relation-arrow') return ''
        const value = Array.isArray(params.value) ? params.value : [null, params.value]
        const mz = Number(value[0])
        const intensity = Number(value[1])
        if (!Number.isFinite(mz) || !Number.isFinite(intensity)) return ''
        return `<div style="font-weight:700;font-size:12px;color:#f8fafc;margin-bottom:2px">${params.marker || ''} ${escapeHtml(params.seriesName)}</div>
          <div style="font-family:${fontMono};font-size:10px;color:#60a5fa;margin-bottom:4px">${escapeHtml(edge.id)} · ${escapeHtml(relationHeadline(edge))}</div>
          ${tipRow('m/z', fmtNum(mz, 4))}
          ${tipRow('intensity', fmtInt(intensity))}`
      },
    }),
    legend: legend({
      top: 0,
      left: 2,
      right: 2,
      itemWidth: 12,
      itemHeight: 9,
      itemGap: 14,
      data: legendData,
      textStyle: { color: chartTheme.inkSoft, fontSize: 10, fontFamily: fontSans },
    }),
    grid: baseGrid({ left: 12, right: 46, top: 48, bottom: 50 }),
    xAxis: valueAxis({
      scale: true,
      name: 'm/z',
      nameLocation: 'middle',
      nameGap: 27,
      nameTextStyle: { color: chartTheme.muted, fontFamily: fontSans, fontSize: 10, fontWeight: 600 },
      axisLabel: {
        color: chartTheme.muted,
        fontSize: 9.5,
        fontFamily: fontMono,
        formatter: (value) => fmtNum(value, 0),
      },
      splitLine: { lineStyle: { color: chartTheme.grid, type: 'dashed' } },
    }),
    yAxis: valueAxis({
      min: 0,
      max: yMax,
      name: 'intensity',
      nameLocation: 'end',
      nameGap: 10,
      nameTextStyle: {
        color: chartTheme.muted,
        fontFamily: fontSans,
        fontSize: 9.5,
        fontWeight: 600,
        align: 'left',
      },
      axisLabel: {
        color: chartTheme.muted,
        fontSize: 9.5,
        fontFamily: fontMono,
        formatter: compactIntensity,
      },
      splitLine: { lineStyle: { color: chartTheme.grid, type: 'dashed' } },
    }),
    dataZoom: axisZoom({ x: true, y: true }),
    series,
  }
})

// ---------------------------------------------------------------------------
// Overview charts
// ---------------------------------------------------------------------------
function evidenceKeyOf(type) {
  const text = String(type || '').toLowerCase()
  if (text.startsWith('iso')) return 'isotope'
  if (text.startsWith('addu')) return 'adduct'
  if (text.startsWith('isf') || text.includes('fragment')) return 'isf'
  return text
}

const evidenceRows = computed(() => {
  const raw = Array.isArray(network.value.evidence) ? network.value.evidence : []
  const rows = raw.map((row) => {
    const count = toNumber(row?.count) ?? 0
    let core = toNumber(row?.core ?? row?.coreCount ?? row?.coreEdges)
    let context = toNumber(row?.context ?? row?.contextCount ?? row?.contextEdges)
    if (core == null && context == null) core = count
    if (core == null) core = Math.max(0, count - (context ?? 0))
    if (context == null) context = Math.max(0, count - core)
    const key = evidenceKeyOf(row?.type)
    const meta = EDGE_META[key] || { key, label: String(row?.type || 'Edge'), color: chartColors.slate }
    return {
      ...row,
      key,
      label: meta.label,
      color: meta.color,
      count,
      core,
      context,
      coreCount: core,
      contextCount: context,
    }
  })
  return rows.sort((a, b) => {
    const ia = EDGE_ORDER.indexOf(a.key)
    const ib = EDGE_ORDER.indexOf(b.key)
    return (ia < 0 ? 99 : ia) - (ib < 0 ? 99 : ib)
  })
})

const evidenceTotals = computed(() => evidenceRows.value.reduce((acc, row) => {
  acc.count += row.count
  acc.core += row.core
  acc.context += row.context
  return acc
}, { count: 0, core: 0, context: 0 }))

const evidenceSubtitle = computed(() => {
  if (!evidenceRows.value.length) return 'Edge counts by relation type'
  const totals = evidenceTotals.value
  return `${fmtInt(totals.count)} real edges · ${fmtInt(totals.core)} core + ${fmtInt(totals.context)} context`
})

const evidenceFootnote = computed(() => {
  const rows = evidenceRows.value
  if (!rows.length) return ''
  const totals = evidenceTotals.value
  const bits = []
  const isf = rows.find((row) => row.key === 'isf')
  if (isf && isf.count > 0 && isf.context === isf.count) {
    bits.push(`All ${fmtInt(isf.count)} ISF edges are context-only — in-source fragments do not merge clusters.`)
  }
  const top = [...rows].sort((a, b) => b.count - a.count)[0]
  if (top) {
    bits.push(`${escapeHtml(top.label)} is the largest layer (${fmtInt(top.count)}; ${fmtNum((top.count / Math.max(1, totals.count)) * 100, 1)}% of edges).`)
  }
  bits.push('Clusters are defined by core edges only.')
  return bits.join(' ')
})

const evidenceAriaLabel = computed(() => {
  if (!evidenceRows.value.length) return 'Edge evidence mix chart — no data'
  const parts = evidenceRows.value.map((row) => (
    `${row.label}: ${fmtInt(row.count)} edges (${fmtInt(row.core)} core, ${fmtInt(row.context)} context)`
  ))
  return `Stacked horizontal bar chart of real network edge counts with core and context split. ${parts.join('; ')}.`
})

const evidenceOption = computed(() => {
  const rows = evidenceRows.value
  if (!rows.length) return emptyChartOption('No edge evidence breakdown is available.')
  const totals = evidenceTotals.value
  const labels = rows.map((row) => row.label)
  const barRadius = (row, isContext) => {
    if (isContext) return row.core > 0 ? [0, 7, 7, 0] : [7, 7, 7, 7]
    return [4, 0, 0, 4]
  }
  return {
    animation: true,
    animationDuration: 820,
    animationEasing: 'cubicOut',
    tooltip: tooltip({
      trigger: 'axis',
      axisPointer: { type: 'shadow', shadowStyle: { color: 'rgba(15, 27, 51, .04)' } },
      formatter: (params) => {
        const list = Array.isArray(params) ? params : [params]
        const index = list[0]?.dataIndex
        const row = rows[index]
        if (!row) return ''
        const pct = (value) => fmtNum((value / Math.max(1, totals.count)) * 100, 1)
        return `<div style="font-weight:700;font-size:12px;margin-bottom:3px">${escapeHtml(row.label)} edges · ${fmtInt(row.count)}</div>
          <div style="font-family:${fontMono};font-size:9.5px;color:#60a5fa;margin-bottom:5px">${pct(row.count)}% of all ${fmtInt(totals.count)} real edges</div>
          ${tipRow('Core edges', `${fmtInt(row.core)} · ${pct(row.core)}%`)}
          ${tipRow('Context edges', `${fmtInt(row.context)} · ${pct(row.context)}%`)}
          ${row.key === 'isf' ? '<div style="margin-top:4px;font-size:9.5px;color:#60a5fa">ISF relations are context-only and never merge clusters</div>' : ''}`
      },
    }),
    grid: baseGrid({ left: 8, right: 54, top: 18, bottom: 46 }),
    xAxis: valueAxis({
      min: 0,
      axisLabel: {
        color: chartTheme.muted,
        fontSize: 9.5,
        fontFamily: fontMono,
        formatter: (value) => fmtInt(value),
      },
      splitLine: { lineStyle: { color: chartTheme.grid, type: 'dashed' } },
    }),
    yAxis: categoryAxis({
      data: labels,
      inverse: true,
      axisLine: { show: false },
      axisLabel: {
        color: chartTheme.inkSoft,
        fontSize: 10.5,
        fontFamily: fontSans,
        fontWeight: 650,
        margin: 10,
      },
    }),
    dataZoom: axisZoom({ x: true, y: true }),
    series: [
      {
        name: 'Core edges',
        type: 'bar',
        stack: 'edges',
        barMaxWidth: 26,
        itemStyle: {
          color: (params) => rows[params.dataIndex]?.color || chartColors.slate,
          borderRadius: (params) => barRadius(rows[params.dataIndex] || {}, false),
        },
        label: {
          show: true,
          position: 'insideRight',
          distance: 5,
          formatter: (params) => (Number(params.value) > 0 ? fmtInt(params.value) : ''),
          color: '#ffffff',
          fontFamily: fontMono,
          fontSize: 8.5,
          fontWeight: 700,
        },
        emphasis: { focus: 'series', itemStyle: { shadowBlur: 12, shadowColor: 'rgba(15, 27, 51, .2)' } },
        data: rows.map((row) => row.core),
        animationDelay: (index) => index * 70,
      },
      {
        name: 'Context edges',
        type: 'bar',
        stack: 'edges',
        barMaxWidth: 26,
        itemStyle: {
          color: (params) => hexToRgba(rows[params.dataIndex]?.color || chartColors.slate, 0.3),
          borderRadius: (params) => barRadius(rows[params.dataIndex] || {}, true),
        },
        label: {
          show: true,
          position: 'insideRight',
          distance: 5,
          formatter: (params) => (Number(params.value) > 0 ? fmtInt(params.value) : ''),
          color: chartTheme.ink,
          fontFamily: fontMono,
          fontSize: 8.5,
          fontWeight: 700,
        },
        emphasis: { focus: 'series', itemStyle: { shadowBlur: 12, shadowColor: 'rgba(15, 27, 51, .2)' } },
        data: rows.map((row) => row.context),
        animationDelay: (index) => index * 70 + 70,
      },
    ],
  }
})

const sizeRows = computed(() => {
  const raw = Array.isArray(network.value.sizeDist) ? network.value.sizeDist : []
  return raw
    .map((row) => ({
      size: String(row?.size ?? row?.label ?? ''),
      count: toNumber(row?.count) ?? 0,
    }))
    .filter((row) => row.size !== '')
    .sort((a, b) => {
      const na = Number(a.size)
      const nb = Number(b.size)
      if (Number.isFinite(na) && Number.isFinite(nb)) return na - nb
      return a.size.localeCompare(b.size)
    })
})

const focusSize = computed(() => String(clusterNodes.value.length || selected.value.nodeCount || 8))

const sizeTotals = computed(() => {
  let count = 0
  let features = 0
  let maxSize = 0
  let minSize = null
  for (const row of sizeRows.value) {
    count += row.count
    const size = Number(row.size)
    if (Number.isFinite(size)) {
      features += row.count * size
      if (size > maxSize) maxSize = size
      if (minSize == null || size < minSize) minSize = size
    }
  }
  return { count, features, minSize, maxSize }
})

const focusSizeCount = computed(() => {
  const row = sizeRows.value.find((item) => item.size === focusSize.value)
  return row ? row.count : 0
})

const sizeSubtitle = computed(() => {
  if (!sizeRows.value.length) return 'Clusters by feature count'
  const totals = sizeTotals.value
  return `${fmtInt(totals.count)} clusters · sizes ${totals.minSize ?? '—'}–${totals.maxSize ?? '—'} features · focus size ${focusSize.value} highlighted`
})

const sizeFootnote = computed(() => {
  if (!sizeRows.value.length) return ''
  const totals = sizeTotals.value
  const u = unclusteredMeta.value
  const unclusteredText = u.candidateOnly
    ? `${fmtInt(u.singletons)} singleton nodes and ${fmtInt(u.candidateOnly)} candidate-only nodes`
    : `${fmtInt(u.singletons)} singleton nodes`
  return `Real cluster size distribution over ${fmtInt(totals.count)} clusters of ${totals.minSize ?? '—'}–${totals.maxSize ?? '—'} features; ${unclusteredText} are unclustered and not plotted. ${clusterId.value} (${clusterNodes.value.length} features) is one of ${fmtInt(focusSizeCount.value)} size-${focusSize.value} cluster${focusSizeCount.value === 1 ? '' : 's'}.`
})

const sizeAriaLabel = computed(() => {
  if (!sizeRows.value.length) return 'Cluster size distribution chart — no data'
  return `Bar chart of real cluster counts by number of features: ${sizeRows.value.map((row) => `${row.size} features: ${row.count}`).join('; ')}. The ${focusSize.value}-feature bar is highlighted for ${clusterId.value}.`
})

const sizeOption = computed(() => {
  const rows = sizeRows.value
  if (!rows.length) return emptyChartOption('No cluster size distribution is available.')
  const focus = focusSize.value
  return {
    animation: true,
    animationDuration: 820,
    animationEasing: 'cubicOut',
    tooltip: tooltip({
      trigger: 'axis',
      axisPointer: { type: 'shadow', shadowStyle: { color: 'rgba(15, 27, 51, .04)' } },
      formatter: (params) => {
        const list = Array.isArray(params) ? params : [params]
        const index = list[0]?.dataIndex
        const row = rows[index]
        if (!row) return ''
        const total = Math.max(1, sizeTotals.value.count)
        const isFocus = row.size === focus
        return `<div style="font-weight:700;font-size:12px;margin-bottom:3px">${row.size} features per cluster${isFocus ? ` · ${escapeHtml(clusterId.value)}` : ''}</div>
          <div style="font-family:${fontMono};font-size:10px;color:#e2e8f0">${fmtInt(row.count)} cluster${row.count === 1 ? '' : 's'} · ${fmtNum((row.count / total) * 100, 2)}% of clusters</div>
          ${isFocus ? `<div style="margin-top:4px;font-size:9.5px;color:#60a5fa">Focus cluster ${escapeHtml(clusterId.value)} has ${row.size} features</div>` : ''}`
      },
    }),
    grid: baseGrid({ left: 8, right: 22, top: 28, bottom: 46 }),
    xAxis: categoryAxis({
      data: rows.map((row) => row.size),
      axisLabel: {
        color: chartTheme.muted,
        fontFamily: fontMono,
        fontSize: 9.2,
        margin: 10,
        formatter: (value) => (String(value) === String(focus) ? `{focus|${value}}` : value),
        rich: {
          focus: {
            color: chartColors.orange,
            fontFamily: fontMono,
            fontSize: 9.6,
            fontWeight: 700,
          },
        },
      },
      axisLine: { lineStyle: { color: chartTheme.axis } },
    }),
    yAxis: valueAxis({
      min: 0,
      axisLabel: {
        color: chartTheme.muted,
        fontSize: 9.2,
        fontFamily: fontMono,
        formatter: (value) => fmtInt(value),
      },
      splitLine: { lineStyle: { color: chartTheme.grid, type: 'dashed' } },
    }),
    dataZoom: axisZoom({ x: true, y: true }),
    series: [
      {
        name: 'Clusters',
        type: 'bar',
        barMaxWidth: 26,
        data: rows.map((row) => ({
          value: row.count,
          label: {
            color: row.size === focus ? chartColors.orange : chartTheme.inkSoft,
            fontWeight: row.size === focus ? 700 : 500,
          },
        })),
        itemStyle: {
          borderRadius: [6, 6, 2, 2],
          color: (params) => {
            const size = rows[params.dataIndex]?.size
            if (size === focus) {
              return {
                type: 'linear',
                x: 0,
                y: 0,
                x2: 0,
                y2: 1,
                colorStops: [
                  { offset: 0, color: hexToRgba(chartColors.orange, 0.96) },
                  { offset: 1, color: hexToRgba(chartColors.orange, 0.58) },
                ],
              }
            }
            return {
              type: 'linear',
              x: 0,
              y: 0,
              x2: 0,
              y2: 1,
              colorStops: [
                { offset: 0, color: hexToRgba(chartColors.teal, 0.94) },
                { offset: 1, color: hexToRgba(chartColors.teal, 0.46) },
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
          fontSize: 8.2,
        },
        emphasis: { itemStyle: { shadowBlur: 14, shadowColor: 'rgba(15, 27, 51, .2)' } },
        animationDelay: (index) => index * 38,
      },
    ],
  }
})

// ---------------------------------------------------------------------------
// KPI strip
// ---------------------------------------------------------------------------
const unclusteredMeta = computed(() => {
  const m = metrics.value
  const singletons = toNumber(m.singletons) ?? 0
  const candidateOnly = toNumber(m.unclusteredCandidates) ?? 0
  const unclustered = toNumber(m.unclusteredNodes) ?? (singletons + candidateOnly)
  return { singletons, candidateOnly, unclustered }
})

const metricCards = computed(() => {
  const m = metrics.value
  const totals = sizeTotals.value
  const unclustered = unclusteredMeta.value
  const nodeCaptionBits = [`${fmtInt(m.clusteredNodes ?? 0)} clustered`, `${fmtInt(unclustered.unclustered)} unclustered`]
  if (unclustered.candidateOnly) nodeCaptionBits.push(`incl. ${fmtInt(unclustered.candidateOnly)} candidate-only`)
  return [
    {
      label: 'Network nodes',
      value: fmtInt(m.nodes ?? 0),
      unit: 'features',
      icon: 'tree',
      tone: 'teal',
      caption: nodeCaptionBits.join(' · '),
    },
    {
      label: 'Clusters',
      value: fmtInt(m.clusters ?? 0),
      unit: 'components',
      icon: 'graph',
      tone: 'violet',
      caption: `Sizes ${totals.minSize ?? '—'}–${totals.maxSize ?? '—'} · largest ${fmtInt(m.largestCluster ?? totals.maxSize)} features · ${clusterId.value} in focus`,
    },
    {
      label: 'Core edges',
      value: fmtInt(m.coreEdges ?? 0),
      unit: 'edges',
      icon: 'path',
      tone: 'orange',
      caption: `+ ${fmtInt(m.contextEdges ?? 0)} context edges · ${fmtInt(m.edges ?? 0)} total relations`,
    },
    {
      label: 'Annotated nodes',
      value: fmtInt(m.annotatedNodes ?? 0),
      unit: 'features',
      icon: 'sparkle',
      tone: 'gold',
      caption: `${fmtInt(m.ms2Nodes ?? 0)} MS2-level · ${fmtInt(m.ms1Nodes ?? 0)} MS1-only · putative library matches`,
    },
  ]
})

// ---------------------------------------------------------------------------
// Table
// ---------------------------------------------------------------------------
function rangeText(value, row, loKey, hiKey, digits) {
  if (value != null && value !== '') {
    if (Array.isArray(value) && value.length >= 2) {
      return `${fmtValue(value[0], digits)}–${fmtValue(value[1], digits)}`
    }
    if (typeof value === 'object') {
      const lo = value.min ?? value[0]
      const hi = value.max ?? value[1]
      if (lo != null && hi != null) return `${fmtValue(lo, digits)}–${fmtValue(hi, digits)}`
    }
    if (typeof value === 'string') return value.replace(/\s*[-–—]\s*/g, '–')
    if (typeof value === 'number') {
      if (row && row[loKey] != null && row[hiKey] != null) {
        return `${fmtValue(row[loKey], digits)}–${fmtValue(row[hiKey], digits)}`
      }
      return fmtValue(value, digits)
    }
  }
  if (row && row[loKey] != null && row[hiKey] != null) {
    return `${fmtValue(row[loKey], digits)}–${fmtValue(row[hiKey], digits)}`
  }
  return '—'
}

const tableRows = computed(() => (Array.isArray(network.value.table) ? network.value.table : []))

const clusterColumns = [
  { key: 'rank', label: '#', width: 40, align: 'right', sortType: 'number' },
  { key: 'cluster', label: 'Cluster', width: 84, mono: true },
  { key: 'nodes', label: 'Features', width: 68, align: 'right', sortType: 'number' },
  { key: 'edges', label: 'Edges', width: 58, align: 'right', sortType: 'number' },
  {
    key: 'edgeSplit',
    label: 'Core / context',
    width: 96,
    align: 'right',
    mono: true,
    sortable: false,
    format: (_, row) => `${row.coreEdges ?? '—'} / ${row.contextEdges ?? '—'}`,
  },
  {
    key: 'evidenceMix',
    label: 'Isotope / adduct / ISF',
    width: 140,
    align: 'right',
    mono: true,
    sortable: false,
    format: (_, row) => `${row.isotope ?? 0} / ${row.adduct ?? 0} / ${row.isf ?? 0}`,
  },
  {
    key: 'annotatedNodes',
    label: 'Annotated (MS2)',
    width: 106,
    align: 'right',
    sortType: 'number',
    format: (value, row) => `${value ?? '—'} (${row.ms2Nodes ?? '—'})`,
  },
  { key: 'topCompound', label: 'Top compound', width: 142, format: (value) => (value == null || value === '' ? '—' : String(value)) },
  {
    key: 'mzRange',
    label: 'm/z range',
    width: 122,
    mono: true,
    sortable: false,
    format: (value, row) => rangeText(value, row, 'mzMin', 'mzMax', 2),
  },
  {
    key: 'rtRange',
    label: 'RT range',
    width: 100,
    mono: true,
    sortable: false,
    format: (value, row) => rangeText(value, row, 'rtMin', 'rtMax', 1),
  },
]

const tableSubtitle = computed(() => {
  const total = metrics.value.clusters ?? 0
  return `Top ${tableRows.value.length} of ${fmtInt(total)} real clusters by feature count · ${fmtInt(metrics.value.clusteredNodes ?? 0)} clustered features · annotations putative`
})

const contextEdgeIds = computed(() => {
  const ids = []
  for (const edge of allEdges.value) {
    if (contextNodes.value.some((node) => node.id === edge.source || node.id === edge.target)) ids.push(edge.id)
  }
  return ids
})

const tableFootnote = computed(() => {
  const focusEdgeCount = selected.value.edges?.length ?? 0
  const bits = [
    'Rows are the largest real clusters; edge counts cover intra-cluster relations only.',
    `${clusterId.value} is highlighted${selected.value.focus === false ? '' : ' (focus cluster)'}; its graph adds the context ISF edge ${contextEdgeIds.value.join(', ') || 'E03559'}, giving ${allEdges.value.length} focus-view edges.`,
    'Isotope / adduct / ISF = edge counts by relation type; Annotated (MS2) = library-supported nodes (putative) with MS2-level count in parentheses.',
  ]
  if (focusEdgeCount && selected.value.edges) {
    // keep the focus sentence factual even if the table is filtered/reordered
    bits[1] = `${clusterId.value} is highlighted (focus cluster); the table lists its ${focusEdgeCount} intra-cluster edges, while the graph adds the context ISF edge ${contextEdgeIds.value.join(', ') || 'E03559'} (${allEdges.value.length} focus-view edges).`
  }
  return bits.join(' ')
})

// ---------------------------------------------------------------------------
// Scope note
// ---------------------------------------------------------------------------
const sampleCount = computed(() => (Array.isArray(workspace.samples) ? workspace.samples.length : 0))
const sampleNames = computed(() => (
  Array.isArray(workspace.samples) ? workspace.samples.map((sample) => sample.id).join(', ') : ''
))
const fullRunCount = computed(() => toNumber(workspace.project?.fullManifest?.samples) ?? 29)

const scopeText = computed(() => {
  const n = clusterNodes.value.length
  const c = contextNodes.value.length
  const contextText = c ? ` plus ${c === 1 ? 'one' : c} ISF context node${c === 1 ? '' : 's'}` : ''
  const subset = sampleCount.value
    ? `This ${sampleCount.value}-run negative-mode subset (${sampleNames.value})`
    : 'This negative-mode legacy evidence subset'
  return `The graph shows ${n} ${clusterId.value} features${contextText}; the metrics and overview charts still cover the full ${fmtInt(metrics.value.nodes ?? 0)}-node legacy network (${fmtInt(metrics.value.clusters ?? 0)} clusters). ${subset} is the real legacy evidence export; the ${fullRunCount.value}-run full-C18 manifest includes ISNEG, which is outside this slice. Annotations are putative — no standards, FDR or independent validation. EIC and MS1 traces use native mzML RT from the mock ¹²C run.`
})

// ---------------------------------------------------------------------------
// Detail card helpers
// ---------------------------------------------------------------------------
function secondaryId(node) {
  if (!node) return ''
  return node.shortId && node.shortId !== node.label ? node.shortId : ''
}

const NETWORK_ROLE_TEXT = {
  '单同位素加合物候选': 'Monoisotopic adduct candidate',
  '天然同位素候选': 'Natural isotope candidate',
  '单同位素候选': 'Monoisotopic candidate',
  '天然同位素': 'Natural isotope candidate',
}

function networkRoleText(node) {
  const raw = String(node?.networkRole ?? node?.network_role ?? '').trim()
  if (!raw) return ''
  if (NETWORK_ROLE_TEXT[raw]) return NETWORK_ROLE_TEXT[raw]
  return /[\u4e00-\u9fff]/.test(raw) ? '' : raw
}

const compoundText = computed(() => {
  const node = selectedNode.value
  if (!node) return ''
  const compound = String(node.compound || '').trim()
  if (compound) return compound
  if (selectedInfo.value.key === 'none') return 'Unannotated feature'
  if (selectedInfo.value.key === 'conflict' || selectedInfo.value.key === 'ms2_conflict') return 'Carbon-inconsistent library candidate'
  return selectedInfo.value.key === 'ms2' ? 'MS2-level library hit' : 'MS1-only library hit'
})

const showPutative = computed(() => selectedInfo.value.key === 'ms2' || selectedInfo.value.key === 'ms1')

const formulaText = computed(() => {
  const node = selectedNode.value
  if (!node) return '—'
  const formula = prettyFormula(node.formula)
  const bits = []
  if (formula) bits.push(formula)
  if (node.carbons != null) bits.push(`${node.carbons} C`)
  return bits.length ? bits.join(' · ') : '—'
})

const formulaTentative = computed(() => {
  const source = String(selectedNode.value?.formulaSource || '').toLowerCase()
  return source === 'mass_only_tentative' || source === 'mass_only' || source === 'tentative'
})

const degreeText = computed(() => {
  const node = selectedNode.value
  if (!node) return '—'
  const degree = toNumber(node.degree) ?? 0
  const isf = toNumber(node.isfDegree) ?? 0
  return `${degree}${isf ? ` · ${isf} ISF` : ''}`
})

const statusTitle = computed(() => {
  const role = networkRoleText(selectedNode.value)
  return role ? `${selectedInfo.value.label} · ${role}` : selectedInfo.value.label
})
</script>

<template>
  <div class="stage-stack network-view">
    <MetricStrip :items="metricCards" label="Real feature-network summary" />

    <div class="real-scope-note" role="note">
      <span class="scope-badge">Real legacy export</span>
      <p class="scope-text">
        <strong>Focused feature-network view.</strong>
        {{ scopeText }}
      </p>
    </div>

    <div class="chart-grid focus-row">
      <ChartCard
        class="col-span-8"
        title="Focus cluster · CL0007"
        :subtitle="graphSubtitle"
        :option="graphOption"
        :height="graphHeight"
        :badge="`${allNodes.length} nodes`"
        :footnote="graphFootnote"
        :chart-aria-label="graphAriaLabel"
        @chart-click="onGraphClick"
      >
        <template #legend>
          <div class="graph-legend">
            <div class="legend-group">
              <span class="legend-cap">Node fill</span>
              <span v-for="item in presentStatuses" :key="item.key" class="legend-chip">
                <i class="legend-dot" :style="{ background: item.color }" aria-hidden="true"></i>{{ item.label }}
              </span>
            </div>
            <div class="legend-group">
              <span class="legend-cap">Edge</span>
              <span v-for="item in presentEdgeTypes" :key="item.key" class="legend-chip">
                <i class="legend-line" :style="{ background: item.color }" aria-hidden="true"></i>{{ item.label }}
              </span>
            </div>
            <div class="legend-group legend-group--notes">
              <span class="legend-note"><i class="legend-dash" aria-hidden="true"></i>context edge</span>
              <span class="legend-note"><i class="legend-diamond" aria-hidden="true"></i>context node</span>
            </div>
          </div>
        </template>
        <template #footer>
          <p class="graph-hint">
            Click a node to inspect its mock EIC · click an edge for its A/B MS1 · scroll to zoom · drag to pan · reset restores the current selection.
          </p>
        </template>
      </ChartCard>

      <section class="detail-card surface-card col-span-4" aria-labelledby="selected-feature-heading">
        <header class="detail-head">
          <span class="detail-glyph" aria-hidden="true">
            <PhCrosshair :size="17" weight="bold" />
          </span>
          <div class="detail-head-copy">
            <h3 id="selected-feature-heading" class="detail-title">Selected feature</h3>
            <p class="detail-sub">Inspector · charts follow the selection.</p>
          </div>
        </header>

        <div v-if="selectedNode" class="detail-body">
          <div class="identity">
            <div class="identity-label-row">
              <h4 class="identity-label">{{ selectedNode.label }}</h4>
              <span class="status-badge" :class="`tone-${selectedInfo.key}`" :title="statusTitle">
                <i :style="{ background: selectedInfo.color }" aria-hidden="true"></i>{{ selectedInfo.label }}
              </span>
            </div>
            <div class="identity-ids">
              <span class="id-chip mono" :title="selectedNode.id">{{ selectedNode.shortId }}</span>
              <span class="cluster-chip" :class="{ 'is-context': selectedIsContext }">
                <i class="cluster-dot" aria-hidden="true"></i>{{ selectedClusterText }}
              </span>
            </div>
          </div>

          <div class="compound-row">
            <div class="compound-copy">
              <span class="field-cap">Annotation</span>
              <span class="compound-name" :class="`is-${selectedInfo.key}`">{{ compoundText }}</span>
            </div>
            <div class="compound-tags">
              <span class="lib-chip" :class="{ 'is-empty': !selectedNode.library }">
                <span class="lib-cap">Library</span>{{ selectedNode.library || '—' }}
              </span>
              <span
                v-if="showPutative"
                class="putative-chip"
                title="Library-based annotation only: no standards, no FDR and no independent validation."
              >putative</span>
            </div>
          </div>

          <dl class="facts">
            <div class="fact">
              <dt>m/z</dt>
              <dd class="mono">{{ fmtValue(selectedNode.mz, 4) }}</dd>
            </div>
            <div class="fact">
              <dt>RT</dt>
              <dd class="mono">{{ fmtValue(selectedNode.rt, 2) }}<span class="unit"> s</span></dd>
            </div>
            <div class="fact" title="Degree in the full real network, including context edges outside this focused view.">
              <dt>Network degree</dt>
              <dd class="mono">{{ degreeText }}</dd>
            </div>
            <div class="fact fact--formula">
              <dt>Formula · carbons</dt>
              <dd>
                <span class="mono">{{ formulaText }}</span>
                <span
                  v-if="formulaTentative"
                  class="tentative"
                  title="Mass-only tentative CHNOPS formula from the legacy export — not a library formula."
                >tentative</span>
              </dd>
            </div>
          </dl>

          <div class="incident-block">
            <div class="block-head">
              <h4
                class="block-title"
                title="Relations shown in the focused graph. Network degree may include further context edges outside this view."
              >Incident relations</h4>
              <span class="block-count">{{ incidentForSelected.length }}</span>
              <span class="block-hint">in view · select for A/B MS1</span>
            </div>
            <div v-if="incidentForSelected.length" class="relation-list">
              <button
                v-for="edge in incidentForSelected"
                :key="edge.id"
                type="button"
                class="relation-btn"
                :class="{ 'is-active': edge.id === selectedEdgeId }"
                :aria-pressed="edge.id === selectedEdgeId"
                :style="{
                  '--edge': edgeColor(edge.type),
                  '--edge-soft': edgeSoft(edge.type),
                  '--edge-border': edgeBorder(edge.type),
                }"
                :title="`${edge.id} · ${edge.annotation || edgeTypeName(edge.type)}`"
                @click="selectEdge(edge.id)"
              >
                <span class="rel-top">
                  <span class="rel-type"><i aria-hidden="true"></i>{{ edgeTypeName(edge.type) }}</span>
                  <span class="rel-annot mono">{{ relationHeadline(edge) }}</span>
                  <span class="rel-delta mono">{{ relationDeltaText(edge) }}</span>
                </span>
                <span class="rel-sub">
                  <span class="rel-route mono">
                    {{ edge.fromLabel }} <span class="rel-arrow" aria-hidden="true">→</span> {{ edge.toLabel }}
                  </span>
                  <span class="rel-meta">{{ relationMetaText(edge) }}</span>
                </span>
              </button>
            </div>
            <p v-else class="block-empty">No relation touches this feature in the focused view.</p>
          </div>

          <div class="members-block">
            <div class="block-head">
              <h4 class="block-title">CL0007 members</h4>
              <span class="block-count">{{ clusterNodes.length }}</span>
              <span class="block-hint">select to switch EIC</span>
            </div>
            <div class="member-grid">
              <button
                v-for="node in clusterNodes"
                :key="node.id"
                type="button"
                class="member-btn"
                :class="{ 'is-active': node.id === selectedNodeId }"
                :aria-pressed="node.id === selectedNodeId"
                :title="`${node.label} · ${statusInfoOf(node).label}`"
                @click="selectNode(node.id)"
              >
                <i class="member-dot" :style="{ background: statusInfoOf(node).color }" aria-hidden="true"></i>
                <span class="member-label mono">{{ node.label }}</span>
                <span v-if="secondaryId(node)" class="member-id mono">{{ secondaryId(node) }}</span>
              </button>
            </div>
            <div v-if="contextNodes.length" class="context-row">
              <span class="context-cap">Context</span>
              <button
                v-for="node in contextNodes"
                :key="node.id"
                type="button"
                class="member-btn member-btn--context"
                :class="{ 'is-active': node.id === selectedNodeId }"
                :aria-pressed="node.id === selectedNodeId"
                :title="`${node.label} · ISF context node · ${statusInfoOf(node).label}`"
                @click="selectNode(node.id)"
              >
                <i class="member-diamond" :style="{ background: statusInfoOf(node).color }" aria-hidden="true"></i>
                <span class="member-label mono">{{ node.label }}</span>
                <span class="member-id">ISF partner</span>
              </button>
            </div>
          </div>

          <p class="detail-foot">Legacy export · putative annotations · native mzML RT traces.</p>
        </div>
        <p v-else class="block-empty detail-empty">No feature is selected in the network result.</p>
      </section>
    </div>

    <div class="chart-grid trace-row">
      <ChartCard
        class="col-span-7"
        title="Mock EIC overlay · CL0007"
        :subtitle="eicSubtitle"
        :option="eicOption"
        :height="eicHeight"
        :badge="`${eicEntries.length} traces`"
        :footnote="eicFootnote"
        :chart-aria-label="eicAriaLabel"
      />
      <ChartCard
        class="col-span-5"
        title="Selected relation · A/B MS1 overlay"
        :subtitle="ms1Subtitle"
        :option="ms1Option"
        :height="ms1Height"
        :badge="selectedEdge ? selectedEdge.id : ''"
        :footnote="ms1Footnote"
        :chart-aria-label="ms1AriaLabel"
      />
    </div>

    <div class="chart-grid overview-row">
      <ChartCard
        class="col-span-5"
        title="Edge evidence mix"
        :subtitle="evidenceSubtitle"
        :option="evidenceOption"
        :height="overviewHeight"
        :footnote="evidenceFootnote"
        :chart-aria-label="evidenceAriaLabel"
      >
        <template #legend>
          <div class="mix-legend">
            <span class="mix-chip"><i class="swatch swatch--solid" aria-hidden="true"></i>Core {{ fmtInt(evidenceTotals.core) }}</span>
            <span class="mix-chip"><i class="swatch swatch--tint" aria-hidden="true"></i>Context {{ fmtInt(evidenceTotals.context) }}</span>
            <span class="mix-note">Bar colour = relation type · ISF = in-source fragment</span>
          </div>
        </template>
      </ChartCard>

      <ChartCard
        class="col-span-7"
        title="Cluster size distribution"
        :subtitle="sizeSubtitle"
        :option="sizeOption"
        :height="sizeHeight"
        :footnote="sizeFootnote"
        :chart-aria-label="sizeAriaLabel"
      >
        <template #legend>
          <div class="mix-legend">
            <span class="mix-chip"><i class="swatch swatch--solid" aria-hidden="true"></i>Clusters</span>
            <span class="mix-chip"><i class="swatch swatch--focus" aria-hidden="true"></i>{{ clusterId }} size · {{ focusSize }} features ({{ fmtInt(focusSizeCount) }})</span>
            <span class="mix-note">Singletons excluded — they are not clusters</span>
          </div>
        </template>
      </ChartCard>
    </div>

    <DataTable
      title="Clusters by membership"
      :subtitle="tableSubtitle"
      :columns="clusterColumns"
      :rows="tableRows"
      row-key="cluster"
      :highlight-key="clusterId"
      :height="388"
      :min-width="1040"
      export-name="isometatlas-real-network-clusters"
      :initial-sort="{ key: 'rank', direction: 'asc' }"
      :footnote="tableFootnote"
    />
  </div>
</template>

<style scoped>
.network-view {
  --detail-pad-x: 18px;
}

/* --------------------------------------------------------------------------
   Real-data scope note (mirrors the other real step views)
-------------------------------------------------------------------------- */
.real-scope-note {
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

.scope-text {
  min-width: 0;
  margin: 0;
  overflow-wrap: anywhere;
}

.scope-text strong {
  color: var(--ink);
  font-weight: 680;
}

/* Rows that should share a height so paired cards line up. */
.focus-row,
.trace-row,
.overview-row {
  align-items: stretch;
}

/* --------------------------------------------------------------------------
   Graph legend
-------------------------------------------------------------------------- */
.graph-legend {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 5px 14px;
  width: 100%;
  color: var(--muted);
  font-size: 9.5px;
  line-height: 1.4;
}

.legend-group {
  display: inline-flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 4px 8px;
  min-width: 0;
}

.legend-cap {
  color: var(--faint);
  font-size: 8px;
  font-weight: 740;
  letter-spacing: 0.07em;
  text-transform: uppercase;
}

.legend-chip {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  color: var(--ink-soft);
  font-size: 9.5px;
  white-space: nowrap;
}

.legend-dot {
  flex: none;
  width: 8px;
  height: 8px;
  border-radius: 50%;
}

.legend-line {
  flex: none;
  width: 15px;
  height: 2.5px;
  border-radius: 2px;
}

.legend-group--notes {
  margin-left: auto;
  gap: 4px 10px;
}

.legend-note {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  color: var(--faint);
  font-size: 9px;
  white-space: nowrap;
}

.legend-dash {
  flex: none;
  width: 15px;
  height: 0;
  border-top: 1.5px dashed var(--faint);
}

.legend-diamond {
  flex: none;
  width: 6px;
  height: 6px;
  border-radius: 1px;
  background: #60a5fa;
  transform: rotate(45deg);
}

.graph-hint {
  margin: 0;
  color: var(--faint);
  font-size: 9.5px;
  line-height: 1.5;
}

/* --------------------------------------------------------------------------
   Selected-feature inspector card (surface-card, matches ChartCard language)
-------------------------------------------------------------------------- */
.detail-card {
  position: relative;
  display: flex;
  flex-direction: column;
  min-width: 0;
  overflow: hidden;
  border-radius: 12px;
  background: linear-gradient(180deg, #ffffff 0%, var(--surface) 58%, #ffffff 100%);
  box-shadow: var(--shadow-card);
  isolation: isolate;
}

.detail-card::before {
  content: '';
  position: absolute;
  inset: 0 0 auto 0;
  height: 2px;
  z-index: 2;
  pointer-events: none;
  background: linear-gradient(
    90deg,
    var(--teal-deep) 0%,
    var(--teal) 7%,
    var(--teal-bright) 22%,
    rgba(96, 165, 250, 0.16) 52%,
    rgba(96, 165, 250, 0) 100%
  );
}

.detail-head {
  display: flex;
  align-items: flex-start;
  gap: 11px;
  padding: 16px var(--detail-pad-x) 10px;
}

.detail-glyph {
  display: grid;
  place-items: center;
  flex: none;
  width: 34px;
  height: 34px;
  margin-top: 1px;
  color: var(--teal-deep);
  background: linear-gradient(160deg, #ffffff 0%, var(--teal-soft) 100%);
  border: 1px solid rgba(37, 99, 235, 0.18);
  border-radius: 10px;
  box-shadow:
    inset 0 1px 0 rgba(255, 255, 255, 0.72),
    0 6px 14px -10px rgba(37, 99, 235, 0.55);
}

.detail-head-copy {
  min-width: 0;
}

.detail-title {
  margin: 0;
  color: var(--ink-strong);
  font-size: 15.5px;
  font-weight: 740;
  letter-spacing: -0.018em;
  line-height: 1.32;
}

.detail-sub {
  margin: 2px 0 0;
  color: var(--muted);
  font-size: 11.5px;
  line-height: 1.45;
}

.detail-body {
  display: flex;
  flex: 1 1 auto;
  flex-direction: column;
  gap: 9px;
  min-height: 0;
  padding: 2px var(--detail-pad-x) 12px;
}

/* Identity ---------------------------------------------------------------- */
.identity {
  display: flex;
  flex-direction: column;
  gap: 6px;
  min-width: 0;
}

.identity-label-row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px 8px;
  min-width: 0;
}

.identity-label {
  margin: 0;
  color: var(--ink-strong);
  font-family: var(--font-mono);
  font-size: 21px;
  font-weight: 720;
  letter-spacing: -0.025em;
  line-height: 1.15;
  overflow-wrap: anywhere;
}

.status-badge {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  height: 21px;
  padding: 0 8px;
  border: 1px solid transparent;
  border-radius: var(--radius-pill);
  font-size: 9.5px;
  font-weight: 700;
  line-height: 1;
  white-space: nowrap;
}

.status-badge i {
  flex: none;
  width: 6px;
  height: 6px;
  border-radius: 50%;
}

.status-badge.tone-ms2 {
  color: var(--teal-deep);
  background: var(--teal-wash);
  border-color: rgba(37, 99, 235, 0.22);
}

.status-badge.tone-ms1 {
  color: #b45309;
  background: var(--gold-soft);
  border-color: rgba(217, 119, 6, 0.32);
}

.status-badge.tone-conflict,
.status-badge.tone-ms2_conflict {
  color: var(--orange-deep);
  background: var(--orange-soft);
  border-color: rgba(217, 119, 6, 0.3);
}

.status-badge.tone-none {
  color: var(--muted);
  background: var(--surface-sunken);
  border-color: var(--line);
}

.identity-ids {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 5px 8px;
}

.id-chip {
  padding: 2px 6px;
  border: 1px solid var(--line);
  border-radius: 5px;
  background: var(--surface-sunken);
  color: var(--ink-soft);
  font-size: 9.5px;
  line-height: 1.5;
}

.cluster-chip {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  color: var(--muted);
  font-size: 10px;
  font-weight: 600;
  line-height: 1.4;
}

.cluster-dot {
  flex: none;
  width: 5px;
  height: 5px;
  border-radius: 2px;
  background: var(--teal);
  transform: rotate(45deg);
}

.cluster-chip.is-context {
  color: var(--violet);
}

.cluster-chip.is-context .cluster-dot {
  background: var(--violet);
  border-radius: 1px;
}

.identity-full {
  margin: 0;
  color: var(--faint);
  font-size: 9px;
  line-height: 1.5;
  letter-spacing: 0;
  overflow-wrap: anywhere;
}

/* Compound / library ------------------------------------------------------ */
.compound-row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 6px 10px;
  padding: 8px 10px;
  border: 1px solid var(--line);
  border-radius: 10px;
  background: rgba(241, 245, 249, 0.62);
}

.compound-copy {
  display: flex;
  flex: 1 1 auto;
  flex-direction: column;
  gap: 1px;
  min-width: 0;
}

.field-cap {
  color: var(--muted);
  font-size: 8.5px;
  font-weight: 720;
  letter-spacing: 0.08em;
  line-height: 1.4;
  text-transform: uppercase;
}

.compound-name {
  color: var(--ink-strong);
  font-size: 13.5px;
  font-weight: 700;
  line-height: 1.35;
  overflow-wrap: anywhere;
}

.compound-name.is-none {
  color: var(--muted);
  font-size: 12.5px;
  font-weight: 600;
}

.compound-name.is-conflict,
.compound-name.is-ms2_conflict {
  color: var(--orange-deep);
  font-size: 11.5px;
  font-weight: 650;
  line-height: 1.4;
}

.compound-tags {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 5px;
}

.lib-chip {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 2px 6px;
  border: 1px solid var(--line);
  border-radius: 5px;
  background: var(--surface);
  color: var(--ink-soft);
  font-size: 9px;
  font-weight: 600;
  line-height: 1.5;
  white-space: nowrap;
}

.lib-chip.is-empty {
  color: var(--faint);
  font-weight: 500;
}

.lib-cap {
  color: var(--faint);
  font-size: 7.5px;
  font-weight: 650;
  letter-spacing: 0.05em;
  text-transform: uppercase;
}

.putative-chip {
  padding: 2px 6px;
  border: 1px solid rgba(217, 119, 6, 0.28);
  border-radius: 5px;
  background: var(--gold-soft);
  color: #b45309;
  font-size: 8.5px;
  font-weight: 700;
  letter-spacing: 0.02em;
  line-height: 1.5;
}

/* Facts ------------------------------------------------------------------- */
.facts {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 8px 14px;
  margin: 0;
}

.fact {
  min-width: 0;
}

.fact dt {
  color: var(--muted);
  font-size: 8.5px;
  font-weight: 720;
  letter-spacing: 0.075em;
  line-height: 1.4;
  text-transform: uppercase;
}

.fact dd {
  margin: 1px 0 0;
  color: var(--ink);
  font-size: 11.5px;
  font-weight: 600;
  line-height: 1.45;
  overflow-wrap: anywhere;
}

.fact dd.mono {
  font-size: 11px;
}

.fact--formula {
  grid-column: 1 / -1;
}

.fact--formula dd {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 4px 6px;
}

.unit {
  color: var(--muted);
  font-size: 9.5px;
  font-weight: 500;
}

.tentative {
  padding: 1px 5px;
  border-radius: 4px;
  background: var(--gold-soft);
  color: #b45309;
  font-size: 8px;
  font-weight: 700;
  letter-spacing: 0.02em;
}

/* Blocks ------------------------------------------------------------------ */
.block-head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 4px 7px;
  margin-bottom: 6px;
}

.block-title {
  margin: 0;
  color: var(--ink-soft);
  font-size: 10px;
  font-weight: 740;
  letter-spacing: 0.07em;
  line-height: 1.4;
  text-transform: uppercase;
}

.block-count {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-width: 18px;
  height: 17px;
  padding: 0 5px;
  border-radius: 999px;
  background: var(--surface-sunken);
  color: var(--ink-soft);
  font-family: var(--font-mono);
  font-size: 8.5px;
  font-weight: 700;
  line-height: 1;
}

.block-hint {
  margin-left: auto;
  color: var(--faint);
  font-size: 9px;
  line-height: 1.3;
}

.block-empty {
  padding: 12px;
  border: 1px dashed var(--line-strong);
  border-radius: 9px;
  color: var(--muted);
  font-size: 11px;
  line-height: 1.5;
}

.detail-empty {
  margin: 0 var(--detail-pad-x) 14px;
}

/* Incident relations ------------------------------------------------------ */
.relation-list {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.relation-btn {
  display: flex;
  flex-direction: column;
  gap: 4px;
  width: 100%;
  margin: 0;
  padding: 7px 9px 7px 10px;
  text-align: left;
  color: var(--ink);
  background: var(--surface);
  border: 1px solid var(--line);
  border-left: 3px solid var(--edge, var(--line-strong));
  border-radius: 9px;
  cursor: pointer;
  appearance: none;
  transition:
    background-color 140ms var(--ease-standard),
    border-color 140ms var(--ease-standard),
    box-shadow 160ms var(--ease-standard),
    transform 110ms var(--ease-out);
}

.relation-btn:hover {
  background: var(--surface-muted);
  border-color: var(--line-strong);
  border-left-color: var(--edge, var(--teal));
}

.relation-btn:active {
  transform: scale(0.995);
}

.relation-btn.is-active {
  background: linear-gradient(90deg, var(--edge-soft, var(--teal-wash)), rgba(255, 255, 255, 0.72) 86%);
  border-color: var(--edge-border, var(--line-strong));
  border-left-color: var(--edge, var(--teal));
  box-shadow: 0 8px 18px -15px rgba(15, 27, 51, 0.4);
}

.rel-top {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
  width: 100%;
}

.rel-type {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  flex: none;
  padding: 1px 5px;
  border-radius: 4px;
  background: var(--edge-soft, var(--teal-wash));
  color: var(--edge, var(--teal-deep));
  font-size: 7.8px;
  font-weight: 750;
  letter-spacing: 0.05em;
  line-height: 1.55;
  text-transform: uppercase;
  white-space: nowrap;
}

.rel-type i {
  width: 5px;
  height: 5px;
  border-radius: 50%;
  background: var(--edge, var(--teal));
}

.rel-annot {
  flex: 1 1 auto;
  min-width: 0;
  color: var(--ink);
  font-size: 10px;
  font-weight: 600;
  line-height: 1.5;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.relation-btn.is-active .rel-annot {
  color: var(--ink-strong);
}

.rel-delta {
  flex: none;
  color: var(--ink-soft);
  font-size: 9.5px;
  font-weight: 600;
  line-height: 1.5;
  white-space: nowrap;
}

.rel-sub {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 1px 8px;
  width: 100%;
  min-width: 0;
}

.rel-route {
  min-width: 0;
  color: var(--muted);
  font-size: 8.8px;
  line-height: 1.5;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.rel-arrow {
  color: var(--edge, var(--muted));
  font-weight: 700;
}

.rel-meta {
  margin-left: auto;
  color: var(--faint);
  font-size: 8.8px;
  line-height: 1.5;
  white-space: nowrap;
}

/* Cluster member buttons -------------------------------------------------- */
.member-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 5px 6px;
}

.member-btn {
  display: flex;
  align-items: center;
  gap: 5px;
  width: 100%;
  min-width: 0;
  margin: 0;
  padding: 5px 6px;
  text-align: left;
  color: var(--ink-soft);
  background: rgba(241, 245, 249, 0.55);
  border: 1px solid transparent;
  border-radius: 7px;
  cursor: pointer;
  appearance: none;
  transition:
    background-color 140ms var(--ease-standard),
    border-color 140ms var(--ease-standard),
    color 140ms var(--ease-standard);
}

.member-btn:hover {
  background: var(--surface-muted);
  border-color: var(--line);
}

.member-btn.is-active {
  color: var(--ink-strong);
  background: var(--teal-wash);
  border-color: rgba(37, 99, 235, 0.36);
}

.member-dot {
  flex: none;
  width: 6px;
  height: 6px;
  border-radius: 50%;
}

.member-diamond {
  flex: none;
  width: 6px;
  height: 6px;
  border-radius: 1px;
  transform: rotate(45deg);
}

.member-label {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 8.8px;
  font-weight: 600;
  line-height: 1.5;
}

.member-id {
  flex: none;
  margin-left: auto;
  color: var(--faint);
  font-size: 8px;
  font-weight: 500;
  line-height: 1.5;
}

.member-btn.is-active .member-id {
  color: var(--teal-deep);
}

.context-row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 5px 8px;
  margin-top: 6px;
}

.context-cap {
  color: var(--muted);
  font-size: 8px;
  font-weight: 720;
  letter-spacing: 0.07em;
  line-height: 1.5;
  text-transform: uppercase;
}

.member-btn--context {
  flex: 1 1 auto;
  width: auto;
  background: var(--violet-soft);
  border-color: rgba(124, 58, 237, 0.18);
}

.member-btn--context:hover {
  background: #f1f5f9;
  border-color: rgba(124, 58, 237, 0.34);
}

.member-btn--context.is-active {
  background: var(--violet-soft);
  border-color: rgba(124, 58, 237, 0.55);
}

.member-btn--context.is-active .member-id {
  color: var(--violet);
}

.detail-foot {
  margin: auto 0 0;
  padding-top: 7px;
  border-top: 1px dashed var(--line);
  color: var(--faint);
  font-size: 9px;
  line-height: 1.5;
}

/* --------------------------------------------------------------------------
   Overview chart legends
-------------------------------------------------------------------------- */
.mix-legend {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 5px 12px;
  width: 100%;
  color: var(--muted);
  font-size: 9.8px;
  line-height: 1.4;
}

.mix-chip {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  color: var(--ink-soft);
  font-size: 9.8px;
  white-space: nowrap;
}

.swatch {
  display: inline-block;
  flex: none;
  width: 14px;
  height: 8px;
  border-radius: 2px;
}

.swatch--solid {
  background: var(--teal);
}

.swatch--tint {
  background: rgba(37, 99, 235, 0.32);
}

.swatch--focus {
  background: var(--orange);
}

.mix-note {
  margin-left: auto;
  color: var(--faint);
  font-size: 9px;
  white-space: normal;
}

/* --------------------------------------------------------------------------
   Responsive
-------------------------------------------------------------------------- */
/* Between 981 and 1399 px the inspector sits beside the graph at 7 / 5 so
   neither card becomes too narrow; at 1400+ the 8 / 4 split from the template
   applies. Below 981 px every row becomes one column. */
@media (min-width: 981px) and (max-width: 1399px) {
  .focus-row > .col-span-8 {
    grid-column: span 7;
  }

  .focus-row > .col-span-4 {
    grid-column: span 5;
  }
}

@media (max-width: 980px) {
  .focus-row > .col-span-8,
  .focus-row > .col-span-4,
  .trace-row > .col-span-7,
  .trace-row > .col-span-5,
  .overview-row > .col-span-5,
  .overview-row > .col-span-7 {
    grid-column: 1 / -1;
  }

  .focus-row,
  .trace-row,
  .overview-row {
    align-items: start;
  }
}

@media (max-width: 560px) {
  .network-view {
    --detail-pad-x: 14px;
  }

  .real-scope-note {
    gap: 8px;
    padding: 9px 10px;
    font-size: 10.5px;
    line-height: 1.56;
  }

  .scope-badge {
    padding: 2px 6px;
    font-size: 8px;
  }

  .detail-head {
    gap: 9px;
    padding: 13px 12px 9px var(--detail-pad-x);
  }

  .detail-glyph {
    width: 28px;
    height: 28px;
    border-radius: 8px;
  }

  .detail-title {
    font-size: 14px;
  }

  .detail-sub {
    font-size: 11px;
  }

  .detail-body {
    gap: 10px;
    padding: 2px var(--detail-pad-x) 12px;
  }

  .identity-label {
    font-size: 19px;
  }

  .facts {
    gap: 7px 10px;
  }

  .relation-btn {
    padding: 7px 7px 7px 8px;
  }

  .rel-annot {
    font-size: 9.5px;
  }

  .rel-delta {
    font-size: 9px;
  }

  .rel-route {
    white-space: normal;
    overflow-wrap: anywhere;
  }

  .rel-meta {
    margin-left: 0;
  }

  .graph-hint {
    font-size: 9px;
  }

  .mix-note,
  .legend-group--notes {
    margin-left: 0;
  }
}

@media (prefers-reduced-motion: reduce) {
  .relation-btn,
  .member-btn {
    transition: none;
  }
}
</style>
