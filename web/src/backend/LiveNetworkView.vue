<script setup>
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { PhArrowClockwise, PhChartBar, PhWarningCircle } from '@phosphor-icons/vue'
import ChartCard from '../components/charts/ChartCard.vue'
import { api } from '../api'
import {
  baseGrid,
  categoryAxis,
  chartTheme,
  tooltip,
  valueAxis,
} from '../charts/theme'

const props = defineProps({
  run: { type: Object, default: null },
})

const PAGE = 50

const runId = computed(() => props.run?.id || '')
const polarityOptions = computed(() => {
  const config = String(props.run?.config?.polarity || '').toLowerCase()
  if (config === 'both') return ['neg', 'pos']
  if (config === 'neg' || config === 'pos') return [config]
  return ['neg', 'pos']
})
const EDGE_KINDS = ['adduct', 'isf', 'isotope', 'recurrent']
const EDGE_STATUSES = ['strong', 'candidate', 'unresolved', 'recurrent']

const polarity = ref('neg')
const data = ref(null)
const loading = ref(false)
const error = ref('')

const selectedComponentId = ref('')
const selectedNodeIndex = ref('')
const edgeKind = ref('all')
const edgeStatus = ref('all')
const offset = ref(0)

let requestSeq = 0

function initialPolarity() {
  const config = String(props.run?.config?.polarity || '').toLowerCase()
  return config === 'pos' ? 'pos' : 'neg'
}

function asNum(value) {
  const n = Number(value)
  return Number.isFinite(n) ? n : NaN
}

function fmtInt(value) {
  const n = asNum(value)
  return Number.isFinite(n) ? new Intl.NumberFormat('en-US').format(n) : '—'
}

function fmtNum(value, digits = 2) {
  const n = asNum(value)
  return Number.isFinite(n) ? n.toFixed(digits) : '—'
}

function fmtPct(value) {
  const n = asNum(value)
  return Number.isFinite(n) ? `${Math.round(n * 100)}%` : '—'
}

function compactNumber(value) {
  const n = Number(value)
  if (!Number.isFinite(n)) return ''
  if (Math.abs(n) >= 1_000_000) return `${(n / 1_000_000).toFixed(n % 1_000_000 === 0 ? 0 : 1)}M`
  if (Math.abs(n) >= 1000) return `${(n / 1000).toFixed(n % 1000 === 0 ? 0 : 1)}k`
  return String(Math.round(n))
}

function shortId(value, limit = 18) {
  const text = String(value ?? '')
  return text.length > limit ? `${text.slice(0, limit - 1)}…` : text
}

function label(value) {
  return String(value || '').replace(/_/g, ' ')
}

function kindColor(kind) {
  switch (kind) {
    case 'adduct':
      return chartTheme.teal
    case 'isf':
      return chartTheme.orange
    case 'isotope':
      return chartTheme.violet
    case 'recurrent':
      return chartTheme.slate
    default:
      return chartTheme.sky
  }
}

async function loadNetwork() {
  if (!runId.value) return
  const seq = ++requestSeq
  loading.value = true
  error.value = ''
  try {
    const response = await api.getRunNetwork(runId.value, {
      polarity: polarity.value,
      component_id: selectedComponentId.value || undefined,
      edge_kind: edgeKind.value === 'all' ? undefined : edgeKind.value,
      edge_status: edgeStatus.value === 'all' ? undefined : edgeStatus.value,
      offset: offset.value,
      limit: PAGE,
    })
    if (seq !== requestSeq) return
    data.value = response
    if (response.available) {
      selectedComponentId.value = response.selected_component_id || ''
      const nodes = response.component_nodes || []
      if (!nodes.some((node) => node.feature_index === selectedNodeIndex.value)) {
        const preferred = nodes.find((node) => node.representative === 'true') || nodes[0]
        selectedNodeIndex.value = preferred?.feature_index || ''
      }
    }
  } catch (err) {
    if (seq !== requestSeq) return
    data.value = null
    error.value = String(err?.message || err)
  } finally {
    if (seq === requestSeq) loading.value = false
  }
}

function refresh() {
  loadNetwork()
}

async function onPolarityChange() {
  selectedComponentId.value = ''
  selectedNodeIndex.value = ''
  edgeKind.value = 'all'
  edgeStatus.value = 'all'
  offset.value = 0
  await loadNetwork()
}

async function onComponentChange() {
  offset.value = 0
  selectedNodeIndex.value = ''
  await loadNetwork()
}

async function onEdgeFilterChange() {
  offset.value = 0
  await loadNetwork()
}

async function goPage(delta) {
  const next = offset.value + delta * PAGE
  if (next < 0) return
  offset.value = next
  await loadNetwork()
}

function resetForRun() {
  polarity.value = initialPolarity()
  data.value = null
  error.value = ''
  selectedComponentId.value = ''
  selectedNodeIndex.value = ''
  edgeKind.value = 'all'
  edgeStatus.value = 'all'
  offset.value = 0
  loadNetwork()
}

watch(
  () => props.run?.id,
  (id) => {
    if (id) resetForRun()
  },
)

onMounted(() => {
  if (runId.value) resetForRun()
})

onBeforeUnmount(() => {
  requestSeq++
})

const available = computed(() => Boolean(data.value?.available))
const summary = computed(() => data.value?.summary || {})
const components = computed(() => data.value?.components || [])
const component = computed(() => data.value?.component || null)
const componentNodes = computed(() => data.value?.component_nodes || [])
const componentEdges = computed(() => data.value?.component_edges || [])
const selectedNode = computed(
  () => componentNodes.value.find((node) => node.feature_index === selectedNodeIndex.value) || null,
)
const nodeByIndex = computed(() => {
  const map = {}
  for (const node of componentNodes.value) map[node.feature_index] = node
  return map
})

const edgeTable = computed(() => data.value?.edge_table || null)
const edgeRows = computed(() => edgeTable.value?.rows || [])
const edgeTotal = computed(() => edgeTable.value?.total || 0)
const edgeHasPrev = computed(() => offset.value > 0)
const edgeHasNext = computed(() => offset.value + edgeRows.value.length < edgeTotal.value)
const edgeKindCounts = computed(() => data.value?.edge_kind_counts || {})
const edgeStatusCounts = computed(() => data.value?.edge_status_counts || {})

const statCards = computed(() => {
  if (!available.value) return []
  const s = summary.value
  return [
    { label: 'Network features', value: fmtInt(s.features), detail: `${fmtInt(s.recurrent_features)} in recurrent clusters`, tone: 'ok' },
    { label: 'Network edges', value: fmtInt(s.edges), detail: `${fmtInt(s.core_edges)} core · ${fmtInt(s.strong_edges)} strong · ${fmtInt(s.candidate_edges)} candidate`, tone: 'busy' },
    { label: 'Components', value: fmtInt(s.components), detail: `${fmtInt(s.multi_feature_components)} multi-feature · ${fmtInt(s.dedup_groups)} dedup groups`, tone: 'violet' },
    { label: 'Recurrent clusters', value: fmtInt(s.recurrent_clusters), detail: `${fmtInt(s.recurrent_edges)} recurrent edges`, tone: 'amber' },
    { label: 'Selected component', value: component.value ? `${component.value.member_count} nodes` : '—', detail: component.value ? `${component.value.component_id} · ${component.value.edge_types || '—'}` : 'No components', tone: 'ok' },
  ]
})

const edgeKindOption = computed(() => {
  if (!available.value) return null
  const counts = edgeKindCounts.value || {}
  const kinds = EDGE_KINDS.filter((kind) => counts[kind] !== undefined)
  const extra = Object.keys(counts).filter((kind) => !EDGE_KINDS.includes(kind))
  const all = [...kinds, ...extra]
  if (!all.length) return null
  return {
    animationDuration: 500,
    grid: baseGrid({ top: 18, bottom: 34, left: 12, right: 30 }),
    tooltip: tooltip({ trigger: 'axis', axisPointer: { type: 'shadow' } }),
    xAxis: valueAxis({
      name: 'Edges',
      nameTextStyle: { color: chartTheme.muted, fontSize: 10 },
      splitNumber: 3,
      axisLabel: { color: chartTheme.muted, fontSize: 9, fontFamily: "'JetBrains Mono Variable', monospace", formatter: compactNumber },
    }),
    yAxis: categoryAxis({
      data: all,
      axisLabel: { color: chartTheme.inkSoft, fontSize: 10.5 },
    }),
    series: [
      {
        name: 'Edges',
        type: 'bar',
        barMaxWidth: 18,
        data: all.map((kind) => ({
          value: counts[kind] || 0,
          itemStyle: { color: kindColor(kind), borderRadius: [0, 3, 3, 0] },
        })),
        label: { show: true, position: 'right', color: chartTheme.muted, fontSize: 9, fontFamily: "'JetBrains Mono Variable', monospace" },
      },
    ],
  }
})

const componentTypeOption = computed(() => {
  if (!available.value) return null
  const counts = {}
  for (const entry of components.value) {
    const type = String(entry.edge_types || '').trim() || 'none'
    counts[type] = (counts[type] || 0) + 1
  }
  const labels = Object.keys(counts).sort((a, b) => counts[b] - counts[a])
  if (!labels.length) return null
  return {
    animationDuration: 500,
    grid: baseGrid({ top: 18, bottom: 36, left: 12, right: 20 }),
    tooltip: tooltip({ trigger: 'axis' }),
    xAxis: categoryAxis({ data: labels }),
    yAxis: valueAxis({ name: 'Components', nameTextStyle: { color: chartTheme.muted, fontSize: 10 }, minInterval: 1, splitNumber: 3 }),
    series: [
      {
        name: 'Components',
        type: 'bar',
        barMaxWidth: 26,
        itemStyle: { color: chartTheme.teal, borderRadius: [3, 3, 0, 0] },
        label: { show: true, position: 'top', color: chartTheme.muted, fontSize: 9, fontFamily: "'JetBrains Mono Variable', monospace" },
        data: labels.map((key) => counts[key]),
      },
    ],
  }
})

const edgeStatusOption = computed(() => {
  if (!available.value) return null
  const counts = edgeStatusCounts.value || {}
  const statuses = EDGE_STATUSES.filter((status) => counts[status] !== undefined)
  const extra = Object.keys(counts).filter((status) => !EDGE_STATUSES.includes(status))
  const all = [...statuses, ...extra]
  if (!all.length) return null
  const colors = { strong: chartTheme.teal, candidate: chartTheme.golden, unresolved: chartTheme.rose, recurrent: chartTheme.slate }
  return {
    animationDuration: 450,
    grid: baseGrid({ top: 18, bottom: 30, left: 12, right: 30 }),
    tooltip: tooltip({ trigger: 'axis', axisPointer: { type: 'shadow' } }),
    xAxis: valueAxis({
      name: 'Edges',
      nameTextStyle: { color: chartTheme.muted, fontSize: 10 },
      splitNumber: 3,
      axisLabel: { color: chartTheme.muted, fontSize: 9, fontFamily: "'JetBrains Mono Variable', monospace", formatter: compactNumber },
    }),
    yAxis: categoryAxis({
      data: all,
      axisLabel: { color: chartTheme.inkSoft, fontSize: 10.5 },
    }),
    series: [
      {
        name: 'Edges',
        type: 'bar',
        barMaxWidth: 18,
        data: all.map((status) => ({
          value: counts[status] || 0,
          itemStyle: { color: colors[status] || chartTheme.sky, borderRadius: [0, 3, 3, 0] },
        })),
        label: { show: true, position: 'right', color: chartTheme.muted, fontSize: 9, fontFamily: "'JetBrains Mono Variable', monospace" },
      },
    ],
  }
})

const graphLinks = computed(() => {
  const merged = new Map()
  for (const edge of componentEdges.value) {
    const from = String(edge.from)
    const to = String(edge.to)
    const pair = [from, to].sort()
    const key = pair.join('|')
    let item = merged.get(key)
    if (!item) {
      item = {
        source: pair[0],
        target: pair[1],
        kinds: new Set(),
        annotations: new Set(),
        statuses: new Set(),
        correlations: [],
        ppm: [],
      }
      merged.set(key, item)
    }
    if (edge.kind) item.kinds.add(edge.kind)
    if (edge.annotation) item.annotations.add(edge.annotation)
    if (edge.status) item.statuses.add(edge.status)
    const corr = asNum(edge.correlation)
    if (Number.isFinite(corr)) item.correlations.push(corr)
    const ppm = asNum(edge.mz_error_ppm)
    if (Number.isFinite(ppm)) item.ppm.push(ppm)
  }
  return [...merged.values()].map((item) => {
    const kind = [...item.kinds][0] || ''
    return {
      source: item.source,
      target: item.target,
      kind,
      annotation: [...item.annotations].join(' / '),
      status: [...item.statuses].join(' / '),
      correlation: item.correlations.length ? Math.max(...item.correlations) : null,
      mz_error_ppm: item.ppm.length ? item.ppm[0] : null,
      lineStyle: { color: kindColor(kind), width: 1.8, curveness: 0.12, opacity: 0.85 },
    }
  })
})

const graphOption = computed(() => {
  if (!available.value || !componentNodes.value.length) return null
  return {
    animationDuration: 500,
    tooltip: {
      ...tooltip({ trigger: 'item' }),
      formatter: (params) => {
        if (params.dataType === 'edge') {
          const edge = params.data || {}
          const parts = [`${edge.kind || 'edge'} · ${edge.status || ''}`, edge.annotation || '', `${edge.source} → ${edge.target}`]
          if (edge.correlation !== null && edge.correlation !== undefined) parts.push(`r = ${fmtNum(edge.correlation, 3)}`)
          return parts.filter(Boolean).join('<br/>')
        }
        const node = nodeByIndex.value[params.name]
        if (!node) return `Feature ${params.name}`
        return [
          `Feature ${node.feature_index}`,
          `m/z ${fmtNum(node.mz, 4)} · RT ${fmtNum(node.rt_seconds, 1)} s`,
          `charge ${node.charge ?? '—'} · median ${fmtInt(node.median_intensity)}`,
          node.representative === 'true' ? `representative (${node.representative_reason || '—'})` : 'component member',
        ].join('<br/>')
      },
    },
    series: [
      {
        type: 'graph',
        layout: 'circular',
        roam: true,
        circular: { rotateLabel: false },
        symbol: 'circle',
        edgeSymbol: ['none', 'none'],
        label: {
          show: true,
          position: 'bottom',
          color: chartTheme.inkSoft,
          fontSize: 10,
          fontFamily: "'JetBrains Mono Variable', monospace",
        },
        lineStyle: { color: '#94a3b8', width: 1.5, curveness: 0.12 },
        emphasis: { focus: 'adjacency', lineStyle: { width: 3 } },
        data: componentNodes.value.map((node) => {
          const isRepresentative = node.representative === 'true'
          return {
            name: String(node.feature_index),
            symbolSize: isRepresentative ? 40 : 30,
            itemStyle: {
              color: isRepresentative ? chartTheme.orange : chartTheme.teal,
              borderColor: '#ffffff',
              borderWidth: 2,
            },
            label: {
              color: chartTheme.inkStrong || chartTheme.ink,
              fontWeight: node.feature_index === selectedNodeIndex.value ? 700 : 500,
            },
          }
        }),
        links: graphLinks.value,
      },
    ],
  }
})

function onGraphClick(params) {
  if (params?.dataType === 'node') selectedNodeIndex.value = String(params.name)
}

const nodeFields = computed(() => {
  const node = selectedNode.value
  if (!node) return []
  const fields = [
    ['Feature index', node.feature_index],
    ['m/z', fmtNum(node.mz, 4)],
    ['RT', `${fmtNum(node.rt_seconds, 2)} s`],
    ['Charge', node.charge || '0'],
    ['C12 / C13 fraction', `${fmtPct(node.c12_fraction)} / ${fmtPct(node.c13_fraction)}`],
    ['Median intensity', fmtInt(node.median_intensity)],
    ['Component', `${node.component_id || '—'} (size ${node.component_size || '—'})`],
    ['Representative', node.representative === 'true' ? `yes · ${node.representative_reason || '—'}` : 'no'],
    ['Isotope chain', `${node.isotope_chain_start === 'true' ? 'start' : 'member'} · ${node.isotope_relationship_evidence || '—'}`],
    ['Isotope parent', node.isotope_parent_index || '—'],
    ['Recurrent cluster', node.recurrent_cluster_id ? `${node.recurrent_cluster_id} · ${node.recurrent_member_count || '—'} members` : '—'],
    ['Recurrent RT span', node.recurrent_rt_span ? `${fmtNum(node.recurrent_rt_span, 1)} s` : '—'],
  ]
  return fields.map(([labelText, value]) => ({ label: labelText, value: String(value) }))
})

const componentFields = computed(() => {
  const c = component.value
  if (!c) return []
  const fields = [
    ['Component', c.component_id],
    ['Members', c.member_count],
    ['Edge types', c.edge_types || '—'],
    ['Representative', `${c.representative_index || '—'} · m/z ${fmtNum(c.representative_mz, 4)} · RT ${fmtNum(c.representative_rt_seconds, 1)} s`],
    ['Representative reason', c.representative_reason || '—'],
    ['RT range', `${fmtNum(c.rt_min, 2)} – ${fmtNum(c.rt_max, 2)} s`],
    ['m/z range', `${fmtNum(c.mz_min, 4)} – ${fmtNum(c.mz_max, 4)}`],
  ]
  return fields.map(([labelText, value]) => ({ label: labelText, value: String(value) }))
})
</script>

<template>
  <section v-if="run" class="live-network" aria-labelledby="live-network-title">
    <header class="step-head">
      <div>
        <p class="step-kicker">Live network step</p>
        <h3 id="live-network-title">Feature network, components &amp; relation edges</h3>
        <p>
          Co-elution network built from this run's OpenMS consensus features: isotope, adduct, in-source-fragment and
          recurrent-ion hypotheses. Edges are MS1 relation evidence, not compound identities.
        </p>
      </div>
      <div class="step-head-actions">
        <label class="polarity-field">
          <span class="field-label">Polarity</span>
          <select v-model="polarity" class="input" :disabled="polarityOptions.length < 2" @change="onPolarityChange">
            <option v-for="option in polarityOptions" :key="option" :value="option">{{ option }}</option>
          </select>
        </label>
        <button class="btn btn-soft" type="button" :disabled="loading" @click="refresh">
          <PhArrowClockwise :size="14" weight="bold" :class="{ spin: loading }" aria-hidden="true" />
          Refresh network
        </button>
      </div>
    </header>

    <p v-if="error" class="step-error" role="alert">
      <PhWarningCircle :size="15" weight="fill" aria-hidden="true" />
      Could not load the feature network: {{ error }}
    </p>
    <p v-else-if="loading && !data" class="step-empty">Loading feature network…</p>
    <div v-else-if="data && !available" class="step-empty">
      <PhChartBar :size="18" weight="bold" aria-hidden="true" />
      <div>
        <strong>No feature network is available for {{ polarity }}.</strong>
        <p>{{ data.reason }}</p>
      </div>
    </div>
    <template v-else-if="data && available">
      <div class="network-stats">
        <article v-for="card in statCards" :key="card.label" class="network-stat" :class="'tone-' + card.tone">
          <span class="stat-label">{{ card.label }}</span>
          <strong class="mono">{{ card.value }}</strong>
          <small>{{ card.detail }}</small>
        </article>
      </div>

      <div class="network-charts">
        <ChartCard
          v-if="edgeKindOption"
          title="Edge relations by kind"
          subtitle="Stored network edge counts per relation kind from this run."
          :option="edgeKindOption"
          height="235px"
          chart-aria-label="Feature network edges by relation kind"
        />
        <ChartCard
          v-if="componentTypeOption"
          title="Component edge types"
          subtitle="Number of connected components by their constituent relation kinds."
          :option="componentTypeOption"
          height="235px"
          chart-aria-label="Component counts by edge type"
        />
        <ChartCard
          v-if="edgeStatusOption"
          title="Edge status mix"
          subtitle="Stored edge support status counts: strong, candidate, unresolved and recurrent."
          :option="edgeStatusOption"
          height="235px"
          chart-aria-label="Feature network edge counts by support status"
        />
      </div>

      <div class="component-grid">
        <article class="network-panel graph-panel" aria-labelledby="network-component-graph-title">
          <header class="panel-head-row">
            <div>
              <h4 id="network-component-graph-title">Component graph</h4>
              <p class="panel-muted">
                {{ component ? `${component.component_id} · ${component.member_count} features · ${componentEdges.length} directed edges` : 'No component available' }}
              </p>
            </div>
            <label class="component-select">
              <span class="field-label">Component</span>
              <select v-model="selectedComponentId" class="input" @change="onComponentChange">
                <option v-for="entry in components" :key="entry.component_id" :value="entry.component_id">
                  {{ entry.component_id }} · {{ entry.member_count }} features · {{ entry.edge_types || '—' }}
                </option>
              </select>
            </label>
          </header>
          <ChartCard
            v-if="graphOption"
            title="Selected component graph"
            subtitle="Node size/color marks the representative feature; click a node to inspect its stored attributes."
            :option="graphOption"
            height="300px"
            :zoomable="false"
            chart-aria-label="Selected feature network component graph"
            @chart-click="onGraphClick"
          />
          <div v-else class="empty-inline">Select a component with nodes to view the graph.</div>
        </article>

        <article class="network-panel" aria-labelledby="network-component-detail-title">
          <header class="panel-head-row">
            <div>
              <h4 id="network-component-detail-title">Component &amp; node details</h4>
              <p class="panel-muted">Node values are read directly from the network node table.</p>
            </div>
          </header>
          <dl class="field-grid component-fields">
            <div v-for="field in componentFields" :key="field.label">
              <dt>{{ field.label }}</dt>
              <dd>{{ field.value }}</dd>
            </div>
          </dl>

          <div class="node-list-wrap">
            <table class="node-table">
              <thead>
                <tr>
                  <th scope="col">Feature</th>
                  <th scope="col">m/z</th>
                  <th scope="col">RT (s)</th>
                  <th scope="col">Charge</th>
                  <th scope="col">Role</th>
                </tr>
              </thead>
              <tbody>
                <tr
                  v-for="node in componentNodes"
                  :key="node.feature_index"
                  :class="{ 'is-selected': node.feature_index === selectedNodeIndex }"
                  tabindex="0"
                  @click="selectedNodeIndex = node.feature_index"
                  @keyup.enter="selectedNodeIndex = node.feature_index"
                >
                  <td><span class="mono">{{ node.feature_index }}</span></td>
                  <td><span class="mono">{{ fmtNum(node.mz, 4) }}</span></td>
                  <td><span class="mono">{{ fmtNum(node.rt_seconds, 1) }}</span></td>
                  <td><span class="mono">{{ node.charge }}</span></td>
                  <td>
                    <span class="state-pill" :class="node.representative === 'true' ? 'tone-warn' : 'tone-muted'">
                      {{ node.representative === 'true' ? 'representative' : 'member' }}
                    </span>
                  </td>
                </tr>
              </tbody>
            </table>
          </div>

          <template v-if="selectedNode">
            <h5>Node {{ selectedNode.feature_index }}</h5>
            <dl class="field-grid node-fields">
              <div v-for="field in nodeFields" :key="field.label">
                <dt>{{ field.label }}</dt>
                <dd>{{ field.value }}</dd>
              </div>
            </dl>
          </template>
        </article>
      </div>

      <article class="network-panel edge-panel" aria-labelledby="network-edge-table-title">
        <header class="panel-head-row">
          <div>
            <h4 id="network-edge-table-title">Edge table</h4>
            <p class="panel-muted">
              {{ edgeTotal ? `${offset + 1}–${offset + edgeRows.length} of ${edgeTotal} matching edges` : '0 matching edges' }}
              <template v-if="edgeTable?.all_total"> · {{ fmtInt(edgeTable.all_total) }} total in this polarity</template>
              · core/strong edges sorted first
            </p>
          </div>
          <div class="edge-filters">
            <label class="field">
              <span class="field-label">Relation kind</span>
              <select v-model="edgeKind" class="input" @change="onEdgeFilterChange">
                <option value="all">All kinds</option>
                <option v-for="kind in EDGE_KINDS" :key="kind" :value="kind">
                  {{ kind }} ({{ edgeKindCounts[kind] || 0 }})
                </option>
              </select>
            </label>
            <label class="field">
              <span class="field-label">Edge status</span>
              <select v-model="edgeStatus" class="input" @change="onEdgeFilterChange">
                <option value="all">All statuses</option>
                <option v-for="status in EDGE_STATUSES" :key="status" :value="status">
                  {{ status }} ({{ edgeStatusCounts[status] || 0 }})
                </option>
              </select>
            </label>
          </div>
        </header>

        <div class="table-scroll-wrap" :aria-busy="loading">
          <table class="edge-table">
            <thead>
              <tr>
                <th v-for="column in edgeTable?.columns || []" :key="column" scope="col">{{ column }}</th>
              </tr>
            </thead>
            <tbody v-if="edgeRows.length">
              <tr v-for="(row, rowIndex) in edgeRows" :key="`${offset}-${rowIndex}`" :class="{ 'is-core': row.core_edge === 'true' }">
                <td v-for="column in edgeTable?.columns || []" :key="column" :title="row[column]">
                  <span class="mono">{{ column === 'annotation' ? shortId(row[column], 34) : shortId(row[column], 22) || '—' }}</span>
                </td>
              </tr>
            </tbody>
          </table>
          <p v-if="loading && !edgeTable" class="panel-empty">Loading edges…</p>
          <p v-else-if="edgeTable && !edgeRows.length" class="panel-empty">No edges match these filters.</p>
        </div>

        <footer class="network-pager">
          <div class="pager-actions">
            <button class="btn btn-soft pager-btn" type="button" :disabled="!edgeHasPrev || loading" @click="goPage(-1)">Previous</button>
            <button class="btn btn-soft pager-btn" type="button" :disabled="!edgeHasNext || loading" @click="goPage(1)">Next</button>
          </div>
          <span class="pager-meta">Page {{ Math.floor(offset / 50) + 1 }}</span>
        </footer>
      </article>
    </template>
  </section>
</template>

<style scoped>
.live-network {
  margin-top: 14px;
  padding: 14px;
  border: 1px solid var(--line);
  border-radius: 10px;
  background: var(--surface);
}

.step-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
}

.step-kicker {
  color: var(--teal-deep);
  font-family: var(--font-mono);
  font-size: 9.5px;
  font-weight: 600;
  letter-spacing: 0.06em;
  text-transform: uppercase;
}

.step-head h3 {
  margin-top: 2px;
  color: var(--ink-strong);
  font-size: 14px;
  font-weight: 650;
  letter-spacing: -0.015em;
}

.step-head p:last-child {
  max-width: 96ch;
  margin-top: 3px;
  color: var(--muted);
  font-size: 11px;
  line-height: 1.5;
}

.step-head-actions {
  display: flex;
  align-items: flex-end;
  flex: none;
  gap: 8px;
}

.polarity-field {
  display: flex;
  flex-direction: column;
  gap: 4px;
  width: 84px;
}

.step-head-actions .btn {
  min-height: 31px;
  font-size: 10.5px;
}

.input {
  width: 100%;
  min-height: 31px;
  padding: 5px 8px;
  border: 1px solid var(--line-strong);
  border-radius: 7px;
  background: #ffffff;
  color: var(--ink);
  font-size: 11px;
  line-height: 1.4;
}

.input:focus {
  outline: none;
  border-color: var(--color-secondary);
  box-shadow: 0 0 0 3px rgba(59, 130, 246, 0.15);
}

.input:disabled {
  background: var(--surface-sunken);
  color: var(--muted);
}

.field {
  display: flex;
  flex-direction: column;
  gap: 4px;
  min-width: 0;
}

.field-label {
  color: var(--ink-soft);
  font-size: 10px;
  font-weight: 600;
  line-height: 1.35;
}

.step-error {
  display: flex;
  align-items: flex-start;
  gap: 6px;
  margin-top: 10px;
  padding: 7px 9px;
  border: 1px solid #fecaca;
  border-radius: 7px;
  background: var(--danger-soft);
  color: var(--danger);
  font-size: 11px;
  line-height: 1.45;
}

.step-empty {
  display: flex;
  align-items: center;
  gap: 9px;
  margin-top: 12px;
  padding: 18px 12px;
  border: 1px dashed var(--line-strong);
  border-radius: 8px;
  background: var(--surface-muted);
  color: var(--muted);
  font-size: 11px;
  line-height: 1.5;
}

.step-empty strong {
  display: block;
  color: var(--ink-soft);
}

.step-empty p {
  margin-top: 2px;
}

.network-stats {
  display: grid;
  grid-template-columns: repeat(5, minmax(0, 1fr));
  gap: 8px;
  margin-top: 12px;
}

.network-stat {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
  padding: 9px 10px;
  border: 1px solid var(--line);
  border-radius: 8px;
  background: var(--surface-muted);
  border-top-width: 2px;
}

.network-stat.tone-ok {
  border-top-color: var(--success);
}

.network-stat.tone-busy {
  border-top-color: var(--color-secondary);
}

.network-stat.tone-violet {
  border-top-color: #7c3aed;
}

.network-stat.tone-amber {
  border-top-color: var(--warning);
}

.stat-label {
  color: var(--muted);
  font-size: 9.5px;
  font-weight: 600;
  letter-spacing: 0.03em;
  text-transform: uppercase;
}

.network-stat strong {
  color: var(--ink-strong);
  font-size: 17px;
  font-weight: 650;
  line-height: 1.2;
}

.network-stat small {
  color: var(--faint);
  font-size: 9.5px;
  line-height: 1.4;
}

.network-charts {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 10px;
  margin-top: 12px;
}

.component-grid {
  display: grid;
  grid-template-columns: minmax(0, 1.05fr) minmax(0, 1fr);
  gap: 12px;
  margin-top: 12px;
}

.network-panel {
  min-width: 0;
  padding: 12px;
  border: 1px solid var(--line);
  border-radius: 9px;
  background: var(--surface-muted);
}

.panel-head-row {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 10px;
  flex-wrap: wrap;
}

.panel-head-row h4 {
  color: var(--ink-strong);
  font-size: 12.5px;
  font-weight: 650;
  letter-spacing: -0.01em;
}

.panel-muted {
  margin-top: 2px;
  color: var(--faint);
  font-size: 10.5px;
  line-height: 1.45;
}

.component-select {
  display: flex;
  flex-direction: column;
  gap: 4px;
  width: min(270px, 100%);
}

.graph-panel :deep(.chart-card) {
  margin-top: 10px;
}

.empty-inline {
  margin-top: 10px;
  padding: 14px;
  border: 1px dashed var(--line-strong);
  border-radius: 8px;
  background: var(--surface);
  color: var(--muted);
  font-size: 11px;
}

.field-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 6px;
  margin: 10px 0 0;
}

.field-grid > div {
  min-width: 0;
  padding: 6px 7px;
  border: 1px solid var(--line);
  border-radius: 6px;
  background: var(--surface);
}

.field-grid dt {
  color: var(--faint);
  font-size: 9px;
  font-weight: 600;
  letter-spacing: 0.03em;
  text-transform: uppercase;
}

.field-grid dd {
  margin: 2px 0 0;
  color: var(--ink-soft);
  font-size: 10px;
  line-height: 1.4;
  overflow-wrap: anywhere;
}

.node-list-wrap {
  max-width: 100%;
  margin-top: 10px;
  overflow: auto;
  border: 1px solid var(--line);
  border-radius: 7px;
  background: var(--surface);
}

.node-table {
  width: 100%;
  border-collapse: collapse;
  font-size: 10.5px;
}

.node-table th {
  padding: 6px 8px;
  border-bottom: 1px solid var(--line);
  background: var(--surface-muted);
  color: var(--muted);
  font-family: var(--font-mono);
  font-size: 9px;
  font-weight: 600;
  letter-spacing: 0.04em;
  text-align: left;
  text-transform: uppercase;
  white-space: nowrap;
}

.node-table td {
  padding: 6px 8px;
  border-bottom: 1px solid var(--line);
  color: var(--ink-soft);
  white-space: nowrap;
}

.node-table tbody tr {
  cursor: pointer;
}

.node-table tbody tr:last-child td {
  border-bottom: 0;
}

.node-table tbody tr:hover td {
  background: #f8fbff;
}

.node-table tbody tr.is-selected td {
  background: #eff6ff;
}

.field-grid + .field-grid {
  margin-top: 8px;
}

h5 {
  margin: 10px 0 5px;
  color: var(--ink-soft);
  font-size: 10px;
  font-weight: 600;
  letter-spacing: 0.03em;
  text-transform: uppercase;
}

.state-pill {
  display: inline-flex;
  align-items: center;
  padding: 2px 6px;
  border-radius: 999px;
  font-family: var(--font-mono);
  font-size: 9px;
  font-weight: 600;
  line-height: 1.4;
  white-space: nowrap;
}

.state-pill.tone-warn {
  background: var(--warning-soft);
  color: var(--warning);
}

.state-pill.tone-muted {
  background: var(--surface-sunken);
  color: var(--muted);
}

.edge-panel {
  margin-top: 12px;
}

.edge-filters {
  display: flex;
  gap: 8px;
}

.edge-filters .field {
  width: 140px;
}

.table-scroll-wrap {
  position: relative;
  max-width: 100%;
  max-height: 380px;
  margin-top: 10px;
  overflow: auto;
  border: 1px solid var(--line);
  border-radius: 8px;
  background: var(--surface);
}

.edge-table {
  width: 100%;
  min-width: max-content;
  border-collapse: collapse;
  font-size: 10.5px;
}

.edge-table th {
  position: sticky;
  top: 0;
  z-index: 1;
  padding: 7px 8px;
  border-bottom: 1px solid var(--line);
  background: var(--surface-muted);
  color: var(--muted);
  font-family: var(--font-mono);
  font-size: 9px;
  font-weight: 600;
  letter-spacing: 0.04em;
  text-align: left;
  text-transform: uppercase;
  white-space: nowrap;
}

.edge-table td {
  padding: 6px 8px;
  border-bottom: 1px solid var(--line);
  color: var(--ink-soft);
  white-space: nowrap;
}

.edge-table tbody tr:last-child td {
  border-bottom: 0;
}

.edge-table tbody tr:hover td {
  background: #f8fbff;
}

.edge-table tbody tr.is-core td {
  background: #f4fdf7;
}

.edge-table td .mono {
  font-size: 9.5px;
}

.panel-empty {
  padding: 18px 12px;
  color: var(--muted);
  font-size: 11px;
  text-align: center;
}

.network-pager {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  margin-top: 9px;
}

.pager-actions {
  display: flex;
  gap: 6px;
}

.pager-btn {
  min-height: 27px;
  padding: 0 9px;
  font-size: 10px;
}

.pager-meta {
  color: var(--muted);
  font-family: var(--font-mono);
  font-size: 9.5px;
}

.spin {
  animation: network-spin 0.9s linear infinite;
}

@keyframes network-spin {
  to {
    transform: rotate(360deg);
  }
}

@media (max-width: 1100px) {
  .network-stats {
    grid-template-columns: repeat(3, minmax(0, 1fr));
  }

  .component-grid {
    grid-template-columns: minmax(0, 1fr);
  }
}

@media (max-width: 720px) {
  .step-head {
    flex-direction: column;
  }

  .step-head-actions {
    align-items: stretch;
    width: 100%;
  }

  .network-stats {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .network-charts {
    grid-template-columns: minmax(0, 1fr);
  }

  .edge-filters {
    width: 100%;
  }

  .edge-filters .field {
    flex: 1;
    width: auto;
  }

  .field-grid {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
