<script setup>
import { computed, ref, watch } from 'vue'
import { PhArrowClockwise, PhChartBar, PhWarningCircle } from '@phosphor-icons/vue'
import ChartCard from '../components/charts/ChartCard.vue'
import { api } from '../api'
import { baseGrid, categoryAxis, chartTheme, tooltip, valueAxis } from '../charts/theme'

const props = defineProps({
  run: { type: Object, default: null },
  refreshKey: { type: Number, default: 0 },
})

const PAGE_SIZE = 20

const loading = ref(false)
const error = ref('')
const data = ref(null)
const polarity = ref('')
const query = ref('')
const sigOnly = ref(false)
const page = ref(0)
let requestSeq = 0

const polarityOptions = computed(() => {
  const configured = props.run?.config?.polarity
  if (configured === 'neg' || configured === 'pos') return [configured]
  return ['neg', 'pos']
})
const available = computed(() => Boolean(data.value?.available))
const summary = computed(() => data.value?.summary || {})
const enrichment = computed(() => (Array.isArray(data.value?.enrichment) ? data.value.enrichment : []))
const foreground = computed(() => (Array.isArray(data.value?.foreground) ? data.value.foreground : []))
const warnings = computed(() => (Array.isArray(data.value?.warnings) ? data.value.warnings : []))
const boundaries = computed(() => (Array.isArray(data.value?.boundaries) ? data.value.boundaries : []))

const filtered = computed(() => {
  const q = query.value.trim().toLowerCase()
  return enrichment.value.filter((row) => {
    if (sigOnly.value && !(Number(row.fdr) < 0.05)) return false
    if (!q) return true
    if (String(row.pathway_name || '').toLowerCase().includes(q)) return true
    if (String(row.pathway_id || '').toLowerCase().includes(q)) return true
    if ((row.hit_kegg_ids || []).some((id) => String(id).toLowerCase().includes(q))) return true
    return (row.hit_compounds || []).some((hit) => String(hit.compound_name || '').toLowerCase().includes(q))
  })
})
const totalPages = computed(() => Math.max(1, Math.ceil(filtered.value.length / PAGE_SIZE)))
const currentPage = computed(() => Math.min(page.value, totalPages.value - 1))
const pagedRows = computed(() => filtered.value.slice(currentPage.value * PAGE_SIZE, (currentPage.value + 1) * PAGE_SIZE))

const chartRows = computed(() => enrichment.value.filter((row) => Number(row.hits) > 0).slice(0, 10))
const chartOption = computed(() => {
  const rows = [...chartRows.value].reverse()
  if (!rows.length) return null
  return {
    animationDuration: 400,
    grid: baseGrid({ top: 10, bottom: 28, left: 132, right: 46 }),
    tooltip: tooltip({
      trigger: 'axis',
      axisPointer: { type: 'shadow' },
      formatter: (params) => {
        const row = rows[params?.[0]?.dataIndex]
        if (!row) return ''
        const p = Number(row.p_value)
        const fdr = Number(row.fdr)
        return `${escapeHtml(row.pathway_name)}<br/>hits ${row.hits} / ${row.pathway_size} · fold ${fmt(row.fold_enrichment, 2)}<br/>p ${fmtSci(p)} · FDR ${fmtSci(fdr)}`
      },
    }),
    xAxis: valueAxis({
      name: '-log10(FDR)',
      nameTextStyle: { color: chartTheme.muted, fontSize: 9 },
      axisLabel: { color: chartTheme.muted, fontSize: 9, fontFamily: 'monospace' },
    }),
    yAxis: categoryAxis({
      data: rows.map((row) => row.pathway_name),
      axisLabel: { color: chartTheme.inkSoft, fontSize: 10, width: 120, overflow: 'truncate' },
    }),
    series: [
      {
        name: '-log10(FDR)',
        type: 'bar',
        barMaxWidth: 16,
        data: rows.map((row) => {
          const fdr = Math.max(Number(row.fdr) || 0, 1e-300)
          return {
            value: -Math.log10(fdr),
            itemStyle: {
              color: Number(row.fdr) < 0.05 ? chartTheme.orange : chartTheme.teal,
              borderRadius: [0, 3, 3, 0],
            },
          }
        }),
        label: {
          show: true,
          position: 'right',
          color: chartTheme.muted,
          fontSize: 9,
          formatter: (params) => {
            const row = rows[params.dataIndex]
            return row ? `${row.hits}/${row.pathway_size}` : ''
          },
        },
      },
    ],
  }
})

const bubbleOption = computed(() => {
  const rows = enrichment.value.filter((row) => Number(row.hits) > 0).slice(0, 40)
  if (!rows.length) return null
  return {
    animationDuration: 400,
    grid: baseGrid({ top: 16, bottom: 42, left: 58, right: 22 }),
    tooltip: tooltip({
      trigger: 'item',
      formatter: (params) => {
        const value = params.value || []
        return `${escapeHtml(value[5])}<br/>fold ${fmt(value[0], 2)}× · hits ${value[2]} / ${value[6]}<br/>−log10(FDR) ${fmt(value[1], 2)} · p ${fmtSci(value[3])} · FDR ${fmtSci(value[4])}`
      },
    }),
    xAxis: { ...valueAxis({ name: 'Fold enrichment (log scale)', nameTextStyle: { color: chartTheme.muted, fontSize: 9 }, axisLabel: { color: chartTheme.muted, fontSize: 8.5, fontFamily: 'monospace', formatter: (value) => `${Number(value)}×` } }), type: 'log', min: 0.001 },
    yAxis: valueAxis({ name: '−log10(FDR)', nameTextStyle: { color: chartTheme.muted, fontSize: 9 }, axisLabel: { color: chartTheme.muted, fontSize: 8.5, fontFamily: 'monospace' } }),
    series: [
      {
        name: 'Pathway enrichment',
        type: 'scatter',
        data: rows.map((row) => {
          const fdr = Math.max(Number(row.fdr) || 0, 1e-300)
          const fold = Math.max(Number(row.fold_enrichment) || 0, 0.01)
          const hits = Number(row.hits) || 0
          return {
            value: [fold, -Math.log10(fdr), hits, Number(row.p_value) || 0, Number(row.fdr) || 0, String(row.pathway_name || ''), Number(row.pathway_size) || 0],
            symbolSize: Math.min(34, 10 + Math.sqrt(hits) * 5),
            itemStyle: {
              color: Number(row.fdr) < 0.05 ? chartTheme.orange : chartTheme.teal,
              opacity: 0.78,
              borderColor: '#fff',
              borderWidth: 1,
            },
          }
        }),
      },
    ],
  }
})

const coverageOption = computed(() => {
  const rows = [...foreground.value].sort((a, b) => Number(b.pathway_count) - Number(a.pathway_count)).slice(0, 12)
  if (!rows.length) return null
  return {
    animationDuration: 400,
    grid: baseGrid({ top: 8, bottom: 28, left: 116, right: 42 }),
    tooltip: tooltip({
      trigger: 'axis',
      axisPointer: { type: 'shadow' },
      formatter: (params) => {
        const row = rows[params?.[0]?.dataIndex]
        if (!row) return ''
        const names = (row.pathways || []).slice(0, 6).map((pathway) => pathway.pathway_name).join(' · ')
        return `${row.kegg_id} · ${escapeHtml(row.compound_name)}<br/>${row.pathway_count} pathway${row.pathway_count === 1 ? '' : 's'}: ${escapeHtml(names)}${row.pathway_count > 6 ? ' …' : ''}`
      },
    }),
    xAxis: valueAxis({ name: 'mapped pathways', nameTextStyle: { color: chartTheme.muted, fontSize: 9 }, minInterval: 1 }),
    yAxis: categoryAxis({
      data: rows.map((row) => `${row.kegg_id} ${row.compound_name || ''}`.trim()),
      inverse: true,
      axisLabel: { color: chartTheme.inkSoft, fontSize: 9, width: 104, overflow: 'truncate' },
    }),
    series: [
      {
        name: 'Mapped pathways',
        type: 'bar',
        barMaxWidth: 16,
        data: rows.map((row) => ({ value: Number(row.pathway_count) || 0, itemStyle: { color: chartTheme.teal, borderRadius: [0, 3, 3, 0] } })),
        label: { show: true, position: 'right', color: chartTheme.muted, fontSize: 8.5, formatter: (params) => String(params.value) },
      },
    ],
  }
})

async function loadPathway() {
  if (!props.run?.id) return
  const seq = ++requestSeq
  loading.value = true
  error.value = ''
  try {
    const result = await api.getRunPathway(props.run.id, { polarity: polarity.value || undefined })
    if (seq !== requestSeq) return
    data.value = result
  } catch (err) {
    if (seq !== requestSeq) return
    error.value = String(err?.message || err)
    data.value = null
  } finally {
    if (seq === requestSeq) loading.value = false
  }
}

function escapeHtml(value) {
  return String(value ?? '').replace(/[&<>"']/g, (char) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[char])
}

function fmt(value, digits = 2) {
  const n = Number(value)
  return Number.isFinite(n) ? n.toFixed(digits) : '—'
}

function fmtInt(value) {
  const n = Number(value)
  return Number.isFinite(n) ? new Intl.NumberFormat('en-US').format(n) : '—'
}

function fmtSci(value) {
  const n = Number(value)
  if (!Number.isFinite(n)) return '—'
  if (n === 0) return '0'
  if (n < 0.001) return n.toExponential(1)
  return n.toFixed(3)
}

function hitSummary(row) {
  const hits = row.hit_compounds || []
  if (!hits.length) return '—'
  return hits.map((hit) => `${hit.kegg_id}${hit.compound_name ? ` ${hit.compound_name}` : ''}`).join(' · ')
}

function changePage(delta) {
  page.value = Math.min(Math.max(0, currentPage.value + delta), totalPages.value - 1)
}

watch(
  () => [props.run?.id, props.run?.config?.polarity, props.refreshKey],
  () => {
    if (!polarity.value || !polarityOptions.value.includes(polarity.value)) {
      polarity.value = polarityOptions.value[0] || 'neg'
    }
    loadPathway()
  },
  { immediate: true },
)

watch(polarity, () => {
  page.value = 0
  loadPathway()
})

watch([query, sigOnly], () => {
  page.value = 0
})
</script>

<template>
  <section v-if="run" class="pathway-panel" aria-labelledby="pathway-panel-title">
    <header class="pathway-head">
      <div>
        <p class="pathway-kicker">Post-annotation · functional context</p>
        <h3 id="pathway-panel-title">Pathway over-representation (KEGG-gmx ORA)</h3>
        <p>
          Descriptive hypergeometric ORA over <strong>curated accepted</strong> compound annotations, mapped through
          a supplied KEGG-gmx pathway map. Pending, rejected and deferred candidates never enter the foreground.
        </p>
      </div>
      <div class="pathway-head-actions">
        <label v-if="polarityOptions.length > 1" class="field">
          <span class="field-label">Polarity</span>
          <select v-model="polarity" class="input pathway-select">
            <option v-for="option in polarityOptions" :key="option" :value="option">{{ option }}</option>
          </select>
        </label>
        <button class="btn btn-soft" type="button" :disabled="loading" @click="loadPathway">
          <PhArrowClockwise :size="13" weight="bold" :class="{ spin: loading }" aria-hidden="true" />
          Refresh ORA
        </button>
      </div>
    </header>

    <p v-if="error" class="pathway-error" role="alert">
      <PhWarningCircle :size="15" weight="fill" aria-hidden="true" />
      Could not load pathway enrichment: {{ error }}
    </p>
    <p v-else-if="loading && !data" class="pathway-empty">Loading pathway enrichment…</p>
    <div v-else-if="data && !available" class="pathway-empty pathway-empty--left">
      <PhChartBar :size="18" weight="bold" aria-hidden="true" />
      <div>
        <strong>Pathway enrichment is unavailable for {{ data.polarity || polarity }}.</strong>
        <p>{{ data.reason || 'Pathway map or annotation job is missing.' }}</p>
      </div>
    </div>
    <template v-else-if="data && available">
      <div class="pathway-stats">
        <article class="pathway-stat">
          <span>Accepted curated</span>
          <strong class="mono">{{ fmtInt(summary.accepted_entries) }}</strong>
          <small>{{ fmtInt(summary.mapped_entries) }} mapped to map background</small>
        </article>
        <article class="pathway-stat">
          <span>Unique KEGG IDs</span>
          <strong class="mono">{{ fmtInt(summary.unique_kegg_ids) }}</strong>
          <small>foreground compounds in ≥1 pathway</small>
        </article>
        <article class="pathway-stat">
          <span>Background</span>
          <strong class="mono">{{ fmtInt(summary.background_compounds) }}</strong>
          <small>{{ fmtInt(summary.pathway_catalog_count) }} pathways in supplied map</small>
        </article>
        <article class="pathway-stat">
          <span>Significant FDR &lt; 0.05</span>
          <strong class="mono">{{ fmtInt(summary.significant_fdr_0_05) }}</strong>
          <small>{{ fmtInt(summary.pathways_tested) }} pathways tested</small>
        </article>
      </div>

      <p v-if="data.message" class="pathway-notice">{{ data.message }}</p>

      <template v-if="enrichment.length">
        <div class="pathway-grid">
          <ChartCard
            v-if="chartOption"
            title="Top pathways by −log10(FDR)"
            subtitle="Top 10 pathways with at least one foreground hit; orange marks FDR &lt; 0.05."
            :option="chartOption"
            height="300px"
            :zoomable="false"
            chart-aria-label="Pathway enrichment bar chart"
          />
          <article class="pathway-card">
            <header class="pathway-card-head">
              <div>
                <h4>Foreground mapped compounds</h4>
                <p>{{ foreground.length }} unique KEGG compound ID{{ foreground.length === 1 ? '' : 's' }} from accepted curation.</p>
              </div>
            </header>
            <div class="foreground-scroll">
              <div v-for="entry in foreground" :key="entry.kegg_id" class="foreground-row">
                <span class="mono foreground-id">{{ entry.kegg_id }}</span>
                <span class="foreground-name">{{ entry.compound_name }}</span>
                <span class="foreground-meta">{{ entry.accepted_entries }} accepted · {{ entry.pathway_count }} pathway{{ entry.pathway_count === 1 ? '' : 's' }}</span>
              </div>
            </div>
          </article>
        </div>

        <div class="pathway-secondary-grid">
          <ChartCard
            v-if="bubbleOption"
            title="Pathway enrichment bubble"
            subtitle="Fold enrichment vs −log10(FDR) · bubble size = hits · orange = FDR &lt; 0.05; log-scaled x axis."
            :option="bubbleOption"
            height="300px"
            :zoomable="false"
            chart-aria-label="Bubble scatter plot of pathway fold enrichment and FDR"
          />
          <ChartCard
            v-if="coverageOption"
            title="Foreground KEGG compounds by pathway coverage"
            subtitle="How many mapped pathways contain each accepted foreground compound (top 12)."
            :option="coverageOption"
            height="300px"
            :zoomable="false"
            chart-aria-label="Bar chart of mapped pathway count per foreground KEGG compound"
          />
        </div>

        <article class="pathway-card">
          <header class="pathway-card-head pathway-card-head--filters">
            <div>
              <h4>Pathway enrichment table</h4>
              <p>{{ filtered.length }} of {{ enrichment.length }} pathways shown · sorted by p-value.</p>
            </div>
            <div class="pathway-filters">
              <input v-model="query" class="input pathway-search" type="search" placeholder="Search pathway, KEGG ID, compound" aria-label="Search pathways" />
              <label class="pathway-check">
                <input v-model="sigOnly" type="checkbox" />
                <span>FDR &lt; 0.05 only</span>
              </label>
            </div>
          </header>
          <div class="table-scroll">
            <table class="pathway-table">
              <thead>
                <tr>
                  <th scope="col">Pathway</th>
                  <th scope="col">Hits / size</th>
                  <th scope="col">Expected</th>
                  <th scope="col">Fold</th>
                  <th scope="col">p-value</th>
                  <th scope="col">FDR (BH)</th>
                  <th scope="col">Hit compounds</th>
                </tr>
              </thead>
              <tbody v-if="pagedRows.length">
                <tr v-for="row in pagedRows" :key="row.pathway_id" :class="{ 'is-significant': Number(row.fdr) < 0.05 }">
                  <td>
                    <strong>{{ row.pathway_name }}</strong>
                    <span class="mono pathway-id">{{ row.pathway_id }}</span>
                  </td>
                  <td><span class="mono">{{ row.hits }} / {{ row.pathway_size }}</span></td>
                  <td><span class="mono">{{ fmt(row.expected, 2) }}</span></td>
                  <td><span class="mono">{{ fmt(row.fold_enrichment, 2) }}×</span></td>
                  <td><span class="mono">{{ fmtSci(row.p_value) }}</span></td>
                  <td><span class="mono fdr-cell">{{ fmtSci(row.fdr) }}</span></td>
                  <td class="hit-cell">{{ hitSummary(row) }}</td>
                </tr>
              </tbody>
            </table>
            <p v-if="!pagedRows.length" class="pathway-empty">No pathways match the current filters.</p>
          </div>
          <footer v-if="filtered.length > PAGE_SIZE" class="pathway-pager">
            <span class="mono">{{ currentPage * PAGE_SIZE + 1 }}–{{ Math.min((currentPage + 1) * PAGE_SIZE, filtered.length) }} of {{ filtered.length }}</span>
            <div class="pathway-pager-actions">
              <button class="btn btn-soft" type="button" :disabled="currentPage === 0" @click="changePage(-1)">Previous</button>
              <button class="btn btn-soft" type="button" :disabled="currentPage >= totalPages - 1" @click="changePage(1)">Next</button>
            </div>
          </footer>
        </article>
      </template>

      <div v-if="warnings.length" class="pathway-warnings">
        <p v-for="warning in warnings" :key="warning"><PhWarningCircle :size="13" weight="fill" aria-hidden="true" /> {{ warning }}</p>
      </div>

      <details class="pathway-boundaries">
        <summary>Interpretation boundaries &amp; map provenance</summary>
        <p v-if="data.map?.path">Map file: <code>{{ data.map.path }}</code></p>
        <ul>
          <li v-for="item in boundaries" :key="item">{{ item }}</li>
        </ul>
      </details>
    </template>
  </section>
</template>

<style scoped>
.pathway-panel { display: flex; flex-direction: column; gap: 11px; min-width: 0; margin-top: 14px; padding: 13px; border: 1px solid var(--line); border-radius: 11px; background: var(--surface); }
.pathway-head { display: flex; align-items: flex-start; justify-content: space-between; gap: 12px; }
.pathway-head h3 { margin-top: 2px; color: var(--ink-strong); font-size: 14px; font-weight: 650; letter-spacing: -0.01em; }
.pathway-head p { max-width: 82ch; margin-top: 3px; color: var(--muted); font-size: 10.5px; line-height: 1.5; }
.pathway-kicker { color: var(--teal-deep); font-family: var(--font-mono); font-size: 8.5px; font-weight: 600; letter-spacing: 0.06em; text-transform: uppercase; }
.pathway-head-actions { display: flex; align-items: flex-end; gap: 7px; flex: none; }
.pathway-head-actions .btn { min-height: 29px; font-size: 10px; }
.pathway-select { min-width: 72px; min-height: 28px; }
.field { display: flex; flex-direction: column; gap: 2px; }
.field-label { color: var(--ink-soft); font-size: 9px; font-weight: 600; }
.input { min-height: 29px; padding: 4px 7px; border: 1px solid var(--line-strong); border-radius: 6px; background: #fff; color: var(--ink); font-size: 10.5px; }
.input:focus { outline: none; border-color: var(--color-secondary); box-shadow: 0 0 0 3px rgba(59, 130, 246, 0.15); }
.pathway-error { display: flex; align-items: flex-start; gap: 6px; padding: 8px 9px; border: 1px solid #fecaca; border-radius: 7px; background: var(--danger-soft); color: var(--danger); font-size: 10.5px; }
.pathway-empty { padding: 18px 12px; color: var(--muted); font-size: 10.5px; line-height: 1.5; text-align: center; }
.pathway-empty--left { display: flex; align-items: flex-start; gap: 8px; padding: 12px; border: 1px dashed var(--line-strong); border-radius: 9px; background: var(--surface-muted); text-align: left; }
.pathway-empty--left strong { display: block; color: var(--ink-soft); }
.pathway-empty--left p { margin: 2px 0 0; }
.pathway-notice { padding: 8px 9px; border: 1px solid #bfdbfe; border-radius: 7px; background: #eff6ff; color: #1d4ed8; font-size: 10.5px; line-height: 1.45; }
.pathway-stats { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 8px; }
.pathway-stat { display: flex; flex-direction: column; gap: 2px; padding: 9px 10px; border: 1px solid var(--line); border-radius: 8px; background: var(--surface-muted); min-width: 0; }
.pathway-stat span { color: var(--muted); font-size: 8.5px; font-weight: 600; letter-spacing: 0.04em; text-transform: uppercase; }
.pathway-stat strong { color: var(--ink-strong); font-size: 16px; font-weight: 650; line-height: 1.25; }
.pathway-stat small { color: var(--faint); font-size: 9px; line-height: 1.4; }
.pathway-grid { display: grid; grid-template-columns: minmax(0, 1.15fr) minmax(0, 0.85fr); gap: 10px; align-items: stretch; }
.pathway-secondary-grid { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 10px; align-items: start; }
.pathway-card { min-width: 0; padding: 11px; border: 1px solid var(--line); border-radius: 9px; background: var(--surface); }
.pathway-card-head { display: flex; align-items: flex-start; justify-content: space-between; gap: 10px; }
.pathway-card-head h4 { color: var(--ink-strong); font-size: 11.5px; font-weight: 650; }
.pathway-card-head p { margin-top: 2px; color: var(--faint); font-size: 9.5px; line-height: 1.4; }
.pathway-card-head--filters { flex-wrap: wrap; }
.pathway-filters { display: flex; align-items: center; gap: 9px; flex-wrap: wrap; }
.pathway-search { width: 210px; min-height: 28px; }
.pathway-check { display: inline-flex; align-items: center; gap: 4px; color: var(--ink-soft); font-size: 10px; white-space: nowrap; cursor: pointer; }
.foreground-scroll { max-height: 264px; margin-top: 9px; overflow: auto; border: 1px solid var(--line); border-radius: 7px; background: var(--surface); }
.foreground-row { display: grid; grid-template-columns: 58px minmax(0, 1fr) auto; align-items: center; gap: 7px; padding: 6px 8px; border-bottom: 1px solid var(--line); font-size: 10px; }
.foreground-row:last-child { border-bottom: 0; }
.foreground-id { color: var(--teal-deep); font-size: 9px; font-weight: 600; }
.foreground-name { overflow: hidden; color: var(--ink-soft); text-overflow: ellipsis; white-space: nowrap; }
.foreground-meta { color: var(--faint); font-size: 9px; white-space: nowrap; }
.table-scroll { margin-top: 9px; overflow: auto; border: 1px solid var(--line); border-radius: 8px; }
.pathway-table { width: 100%; min-width: 760px; border-collapse: collapse; font-size: 10px; }
.pathway-table th { padding: 6px 8px; border-bottom: 1px solid var(--line); background: var(--surface-muted); color: var(--muted); font-family: var(--font-mono); font-size: 8px; letter-spacing: 0.04em; text-align: left; text-transform: uppercase; white-space: nowrap; }
.pathway-table td { padding: 6px 8px; border-bottom: 1px solid var(--line); color: var(--ink-soft); vertical-align: top; white-space: nowrap; }
.pathway-table tbody tr:last-child td { border-bottom: 0; }
.pathway-table tr.is-significant td { background: rgba(254, 243, 199, 0.35); }
.pathway-table td strong { display: block; color: var(--ink-strong); font-weight: 600; white-space: normal; }
.pathway-id { display: block; margin-top: 1px; color: var(--faint); font-size: 8.5px; }
.pathway-table .fdr-cell { font-weight: 600; }
.pathway-table td.hit-cell { min-width: 220px; color: var(--muted); font-size: 9.5px; white-space: normal; }
.pathway-pager { display: flex; align-items: center; justify-content: space-between; gap: 8px; margin-top: 8px; color: var(--muted); font-size: 9.5px; }
.pathway-pager-actions { display: flex; gap: 6px; }
.pathway-pager-actions .btn { min-height: 26px; font-size: 9.5px; }
.pathway-warnings { display: flex; flex-direction: column; gap: 4px; color: var(--warning); font-size: 10px; }
.pathway-warnings p { display: flex; align-items: flex-start; gap: 5px; line-height: 1.45; }
.pathway-boundaries { padding: 8px 9px; border: 1px solid var(--line); border-radius: 8px; background: var(--surface-muted); color: var(--muted); font-size: 9.5px; line-height: 1.5; }
.pathway-boundaries summary { color: var(--ink-soft); font-weight: 600; cursor: pointer; }
.pathway-boundaries p { margin-top: 6px; overflow-wrap: anywhere; }
.pathway-boundaries code { font-family: var(--font-mono); font-size: 9px; }
.pathway-boundaries ul { margin: 5px 0 0; padding-left: 16px; }
.spin { animation: pathway-spin .9s linear infinite; }
@keyframes pathway-spin { to { transform: rotate(360deg); } }
@media (max-width: 1100px) { .pathway-grid, .pathway-secondary-grid { grid-template-columns: minmax(0, 1fr); } .pathway-stats { grid-template-columns: repeat(2, minmax(0, 1fr)); } }
@media (max-width: 640px) {
  .pathway-head { flex-direction: column; }
  .pathway-head-actions { width: 100%; justify-content: flex-start; }
  .pathway-stats { grid-template-columns: minmax(0, 1fr); }
  .foreground-row { grid-template-columns: 54px minmax(0, 1fr); }
  .foreground-meta { grid-column: 2; white-space: normal; }
  .pathway-search { width: 100%; }
  .pathway-filters { width: 100%; }
}
</style>
