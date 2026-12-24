<script setup>
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { PhArrowClockwise, PhChartBar, PhWarningCircle, PhX } from '@phosphor-icons/vue'
import { api } from '../api'

const props = defineProps({
  run: { type: Object, default: null },
})

const PAGE = 50
const PRESETS = [
  { value: '', label: 'All features' },
  { value: 'ms2', label: 'Has MS2 scans' },
  { value: 'spectrum', label: 'Has library spectrum candidate' },
  { value: 'compound', label: 'Has compound candidate' },
  { value: 'annotated', label: 'Annotated (any library candidate)' },
  { value: 'unannotated', label: 'No annotation evidence' },
  { value: 'clean_pair', label: 'Has clean isotope pair' },
  { value: 'pair', label: 'Has any isotope pair' },
  { value: 'unpaired', label: 'No isotope pair' },
  { value: 'mirror_supported', label: 'Mirror-supported pair' },
  { value: 'network_component', label: 'In network component' },
  { value: 'network_edge', label: 'Has network edge' },
  { value: 'curated', label: 'Has curation review' },
  { value: 'accepted', label: 'Curated accepted' },
  { value: 'rejected', label: 'Curated rejected' },
]
const SORTS = [
  { value: 'index', label: 'Feature index' },
  { value: 'mz', label: 'm/z' },
  { value: 'rt', label: 'RT' },
  { value: 'intensity', label: 'Intensity (high → low)' },
  { value: 'detected', label: 'Detected samples (high → low)' },
  { value: 'ms2', label: 'MS2 scans (high → low)' },
  { value: 'annotation', label: 'Best cosine (high → low)' },
]

const runId = computed(() => props.run?.id || '')
const polarityOptions = computed(() => {
  const config = String(props.run?.config?.polarity || '').toLowerCase()
  if (config === 'both') return ['neg', 'pos']
  if (config === 'neg' || config === 'pos') return [config]
  return ['neg', 'pos']
})

const polarity = ref('neg')
const q = ref('')
const preset = ref('')
const sort = ref('index')
const minDetected = ref('')
const offset = ref(0)

const data = ref(null)
const loading = ref(false)
const error = ref('')

const selectedIndex = ref(null)
const detail = ref(null)
const detailPanel = ref(null)
const detailLoading = ref(false)
const detailError = ref('')

let listSeq = 0
let detailSeq = 0
let searchTimer = null

function initialPolarity() {
  return String(props.run?.config?.polarity || '').toLowerCase() === 'pos' ? 'pos' : 'neg'
}

function asNum(value) {
  const n = Number(value)
  return Number.isFinite(n) ? n : NaN
}

function fmtInt(value) {
  const n = asNum(value)
  return Number.isFinite(n) ? new Intl.NumberFormat('en-US').format(n) : '—'
}

function fmtNum(value, digits = 4) {
  const n = asNum(value)
  return Number.isFinite(n) ? n.toFixed(digits) : '—'
}

function fmtPct(value, digits = 1) {
  const n = asNum(value)
  return Number.isFinite(n) ? `${(n * 100).toFixed(digits)}%` : '—'
}

function compactIntensity(value) {
  const n = asNum(value)
  if (!Number.isFinite(n) || n <= 0) return '—'
  if (n >= 1e9) return `${(n / 1e9).toFixed(2)}B`
  if (n >= 1e6) return `${(n / 1e6).toFixed(1)}M`
  if (n >= 1e3) return `${(n / 1e3).toFixed(1)}K`
  return n.toFixed(0)
}

function shortText(value, limit = 34) {
  const text = String(value ?? '')
  return text.length > limit ? `${text.slice(0, limit - 1)}…` : text
}

function label(value) {
  return String(value || '').replace(/_/g, ' ')
}

function pillTone(value) {
  const text = String(value || '').toLowerCase()
  if (!text) return 'muted'
  if (text === 'supported' || text === 'ms2_supported' || text === 'accepted' || text === 'clean' || text === 'strong' || text === 'ms1_exact_mass' || text === 'rt_consistent') return 'ok'
  if (text.includes('ambiguous') || text === 'ms2_weak' || text === 'weak' || text === 'deferred' || text === 'candidate') return 'warn'
  if (text === 'rejected' || text === 'ms2_rejected' || text === 'outlier' || text === 'rt_outlier') return 'bad'
  return 'muted'
}

const available = computed(() => Boolean(data.value?.available))
const summary = computed(() => data.value?.summary || {})
const artifacts = computed(() => data.value?.artifacts || {})
const warnings = computed(() => data.value?.warnings || [])
const table = computed(() => data.value?.table || null)
const rows = computed(() => table.value?.rows || [])
const totalFiltered = computed(() => table.value?.total || 0)
const totalAll = computed(() => table.value?.all_total || 0)
const hasPrev = computed(() => offset.value > 0)
const hasNext = computed(() => offset.value + rows.value.length < totalFiltered.value)
const filter = computed(() => data.value?.filter || {})

const summaryCards = computed(() => {
  if (!available.value) return []
  const s = summary.value
  return [
    {
      label: 'Consensus features',
      value: fmtInt(s.total_features),
      detail: `${formatCount(artifacts.value.assignment_files)} assignment files · ${fmtInt(artifacts.value.assignment_rows_used)} scan links`,
      tone: 'ok',
    },
    {
      label: 'With MS2 evidence',
      value: fmtInt(s.with_ms2),
      detail: `${fmtInt(s.with_spectrum_candidates)} library spectrum candidates`,
      tone: 'busy',
    },
    {
      label: 'Isotope pairs',
      value: fmtInt(s.clean_pair),
      detail: `clean-pair features · ${fmtInt(s.with_pair)} with any pair`,
      tone: 'violet',
    },
    {
      label: 'Mirror supported',
      value: fmtInt(s.with_mirror_supported),
      detail: `${fmtInt(artifacts.value.mirror_pairs)} mirror pair rows`,
      tone: 'ok',
    },
    {
      label: 'Network evidence',
      value: fmtInt(s.with_network_edge),
      detail: `features with edges · ${fmtInt(s.in_component)} in components`,
      tone: 'amber',
    },
    {
      label: 'Library annotation',
      value: fmtInt(s.with_spectrum_candidates),
      detail: `${fmtInt(s.with_compound_candidates)} compound candidates · ${fmtInt(s.with_curation)} curated`,
      tone: 'busy',
    },
  ]
})

function formatCount(value) {
  return value === undefined || value === null ? '—' : fmtInt(value)
}

const detailFeature = computed(() => detail.value?.feature || null)
const detailPairs = computed(() => {
  const pairs = detailFeature.value?.pairs
  if (!pairs) return []
  return [...(pairs.as_light || []), ...(pairs.as_heavy || [])]
})
const detailScans = computed(() => detailFeature.value?.ms2?.scans || [])
const detailEdges = computed(() => detailFeature.value?.network?.edges || [])
const detailSpectrumCandidates = computed(() => detailFeature.value?.annotation?.spectrum_candidates || [])
const detailCompoundCandidates = computed(() => detailFeature.value?.annotation?.compound_candidates || [])
const detailReviews = computed(() => detailFeature.value?.annotation?.reviews || [])
const detailNetwork = computed(() => detailFeature.value?.network || null)
const detailSamples = computed(() => detailFeature.value?.samples || [])

function visibleRangeText() {
  if (!totalFiltered.value) return '0 matching features'
  const start = offset.value + 1
  const end = Math.min(offset.value + rows.value.length, totalFiltered.value)
  return `${start}–${end} of ${fmtInt(totalFiltered.value)} matching features · ${fmtInt(totalAll.value)} total in ${polarity.value}`
}

async function loadFeatures() {
  if (!runId.value) return
  const seq = ++listSeq
  loading.value = true
  error.value = ''
  try {
    const response = await api.getRunFeatures(runId.value, {
      polarity: polarity.value,
      q: q.value.trim() || undefined,
      preset: preset.value || undefined,
      sort: sort.value || undefined,
      min_detected: minDetected.value === '' ? undefined : Number(minDetected.value),
      offset: offset.value,
      limit: PAGE,
    })
    if (seq !== listSeq) return
    data.value = response
  } catch (err) {
    if (seq !== listSeq) return
    data.value = null
    error.value = String(err?.message || err)
  } finally {
    if (seq === listSeq) loading.value = false
  }
}

async function loadDetail(index) {
  if (!runId.value || index === null || index === undefined) return
  const seq = ++detailSeq
  detailLoading.value = true
  detailError.value = ''
  try {
    const response = await api.getRunFeatureDetail(runId.value, index, { polarity: polarity.value })
    if (seq !== detailSeq) return
    detail.value = response
  } catch (err) {
    if (seq !== detailSeq) return
    detail.value = null
    detailError.value = String(err?.message || err)
  } finally {
    if (seq === detailSeq) detailLoading.value = false
  }
}

function refresh() {
  loadFeatures()
  if (selectedIndex.value !== null) loadDetail(selectedIndex.value)
}

function applyFilters() {
  offset.value = 0
  loadFeatures()
}

function onSearchInput() {
  if (searchTimer) clearTimeout(searchTimer)
  searchTimer = setTimeout(applyFilters, 250)
}

function onSearchSubmit() {
  if (searchTimer) clearTimeout(searchTimer)
  applyFilters()
}

function resetFilters() {
  q.value = ''
  preset.value = ''
  sort.value = 'index'
  minDetected.value = ''
  offset.value = 0
  loadFeatures()
}

async function onPolarityChange() {
  selectedIndex.value = null
  detail.value = null
  detailError.value = ''
  offset.value = 0
  await loadFeatures()
}

async function goPage(delta) {
  const next = offset.value + delta * PAGE
  if (next < 0) return
  offset.value = next
  await loadFeatures()
}

async function selectFeature(row) {
  selectedIndex.value = row.feature_index
  await loadDetail(row.feature_index)
  await nextTick()
  detailPanel.value?.scrollIntoView({ behavior: 'smooth', block: 'nearest' })
}

function closeDetail() {
  detailSeq++
  selectedIndex.value = null
  detail.value = null
  detailError.value = ''
  detailLoading.value = false
}

function resetForRun() {
  polarity.value = initialPolarity()
  q.value = ''
  preset.value = ''
  sort.value = 'index'
  minDetected.value = ''
  offset.value = 0
  data.value = null
  error.value = ''
  selectedIndex.value = null
  detail.value = null
  detailError.value = ''
  loadFeatures()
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
  listSeq++
  detailSeq++
  if (searchTimer) clearTimeout(searchTimer)
})
</script>

<template>
  <section v-if="run" class="feature-explorer" aria-labelledby="feature-explorer-title">
    <header class="fx-head">
      <div>
        <p class="fx-kicker">Feature evidence</p>
        <h3 id="feature-explorer-title">Feature Explorer</h3>
        <p>
          One row per consensus feature joined to MS2 assignment scans, isotope pairing and mirror evidence,
          feature-network edges, library annotations and curation decisions. Values are read from this run's
          immutable artifacts; no feature is dropped and no identity is inferred.
        </p>
      </div>
      <div class="fx-head-actions">
        <label class="field">
          <span class="field-label">Polarity</span>
          <select v-model="polarity" class="input" :disabled="polarityOptions.length < 2" @change="onPolarityChange">
            <option v-for="option in polarityOptions" :key="option" :value="option">{{ option }}</option>
          </select>
        </label>
        <button class="btn btn-soft" type="button" :disabled="loading" @click="refresh">
          <PhArrowClockwise :size="14" weight="bold" :class="{ spin: loading }" aria-hidden="true" />
          Refresh features
        </button>
      </div>
    </header>

    <p v-if="error" class="fx-error" role="alert">
      <PhWarningCircle :size="15" weight="fill" aria-hidden="true" />
      Could not load feature evidence: {{ error }}
    </p>
    <p v-else-if="loading && !data" class="fx-empty">Loading feature evidence…</p>
    <div v-else-if="data && !available" class="fx-empty">
      <PhChartBar :size="18" weight="bold" aria-hidden="true" />
      <div>
        <strong>No consensus features are available for {{ polarity }} yet.</strong>
        <p>{{ data.reason || 'Run the features/consensus step first.' }}</p>
      </div>
    </div>

    <template v-else-if="data && available">
      <div class="fx-stats">
        <article v-for="card in summaryCards" :key="card.label" class="fx-stat" :class="'tone-' + card.tone">
          <span>{{ card.label }}</span>
          <strong class="mono">{{ card.value }}</strong>
          <small>{{ card.detail }}</small>
        </article>
      </div>

      <details v-if="warnings.length" class="fx-warnings">
        <summary>{{ warnings.length }} evidence note{{ warnings.length === 1 ? '' : 's' }} for this view</summary>
        <ul>
          <li v-for="warning in warnings" :key="warning">{{ warning }}</li>
        </ul>
      </details>

      <form class="fx-toolbar" @submit.prevent="onSearchSubmit">
        <label class="fx-search field">
          <span class="field-label">Search</span>
          <input
            v-model="q"
            class="input"
            type="search"
            placeholder="feature index, m/z, RT, compound, formula, adduct, component…"
            aria-label="Search features"
            @input="onSearchInput"
          />
        </label>
        <label class="field">
          <span class="field-label">Evidence filter</span>
          <select v-model="preset" class="input" @change="applyFilters">
            <option v-for="option in PRESETS" :key="option.value" :value="option.value">{{ option.label }}</option>
          </select>
        </label>
        <label class="field">
          <span class="field-label">Sort</span>
          <select v-model="sort" class="input" @change="applyFilters">
            <option v-for="option in SORTS" :key="option.value" :value="option.value">{{ option.label }}</option>
          </select>
        </label>
        <label class="field fx-min-detected">
          <span class="field-label">Min detected samples</span>
          <input v-model="minDetected" class="input" type="number" min="0" step="1" placeholder="any" @change="applyFilters" />
        </label>
        <button class="btn btn-soft fx-reset" type="button" @click="resetFilters">Reset</button>
      </form>

      <article class="fx-panel" aria-labelledby="fx-table-title">
        <header class="fx-panel-head">
          <div>
            <h4 id="fx-table-title">Feature evidence table</h4>
            <p>{{ visibleRangeText() }} · click a row to inspect joined evidence</p>
          </div>
        </header>

        <div class="fx-table-wrap">
          <table class="fx-table">
            <thead>
              <tr>
                <th scope="col">Feature</th>
                <th scope="col">m/z</th>
                <th scope="col">RT (s)</th>
                <th scope="col">Intensity</th>
                <th scope="col">Detected</th>
                <th scope="col">Isotope pair</th>
                <th scope="col">MS2 / mirror</th>
                <th scope="col">Network</th>
                <th scope="col">Annotation</th>
                <th scope="col">Review</th>
              </tr>
            </thead>
            <tbody>
              <tr
                v-for="row in rows"
                :key="row.feature_index"
                :class="{ 'is-selected': row.feature_index === selectedIndex }"
                tabindex="0"
                @click="selectFeature(row)"
                @keyup.enter="selectFeature(row)"
              >
                <td><span class="mono fx-strong">{{ row.feature_index }}</span></td>
                <td><span class="mono">{{ fmtNum(row.mz, 4) }}</span></td>
                <td><span class="mono">{{ fmtNum(row.rt_seconds, 1) }}</span></td>
                <td><span class="mono">{{ compactIntensity(row.intensity_cf) }}</span></td>
                <td><span class="mono">{{ row.samples_detected }}/{{ row.samples_total }}</span></td>
                <td>
                  <template v-if="row.pair_count">
                    <span class="fx-pill" :class="row.clean_pair_count ? 'is-ok' : 'is-muted'">
                      {{ row.pair_role }} · {{ row.clean_pair_count }} clean / {{ row.pair_count }}
                    </span>
                  </template>
                  <span v-else class="muted">—</span>
                </td>
                <td>
                  <span class="fx-scan-count mono">{{ row.ms2_scan_count }} scan{{ row.ms2_scan_count === 1 ? '' : 's' }}</span>
                  <span v-if="row.best_mirror_status" class="fx-pill" :class="'is-' + pillTone(row.best_mirror_status)">
                    {{ label(row.best_mirror_status) }}
                  </span>
                </td>
                <td>
                  <template v-if="row.network_edge_count || row.network_component_id">
                    <span class="mono">{{ row.network_edge_count }} edge{{ row.network_edge_count === 1 ? '' : 's' }}</span>
                    <span v-if="row.network_component_id" class="fx-pill is-info">{{ row.network_component_id }}</span>
                  </template>
                  <span v-else class="muted">—</span>
                </td>
                <td>
                  <template v-if="row.best_annotation_status || row.best_compound_candidate_name">
                    <span v-if="row.best_annotation_status" class="fx-pill" :class="'is-' + pillTone(row.best_annotation_status)">
                      {{ label(row.best_annotation_status) }}
                    </span>
                    <span v-if="row.best_compound_name" class="fx-cell-note">
                      {{ shortText(row.best_compound_name, 26) }} · cos {{ fmtNum(row.best_cosine, 2) }}
                    </span>
                    <span v-else-if="row.best_compound_candidate_name" class="fx-cell-note">
                      {{ shortText(row.best_compound_candidate_name, 26) }} · {{ row.compound_candidate_count }} compound
                    </span>
                  </template>
                  <span v-else class="muted">—</span>
                </td>
                <td>
                  <template v-if="row.review_count">
                    <span class="fx-pill is-ok">{{ row.review_accepted }} acc</span>
                    <span v-if="row.review_rejected" class="fx-pill is-bad">{{ row.review_rejected }} rej</span>
                    <span v-if="row.review_deferred" class="fx-pill is-warn">{{ row.review_deferred }} def</span>
                  </template>
                  <span v-else class="muted">—</span>
                </td>
              </tr>
              <tr v-if="!rows.length">
                <td colspan="10" class="fx-table-empty">No features match the current search and evidence filters.</td>
              </tr>
            </tbody>
          </table>
        </div>

        <footer class="fx-pager">
          <span>{{ visibleRangeText() }}</span>
          <div class="fx-pager-actions">
            <button class="btn btn-soft" type="button" :disabled="!hasPrev || loading" @click="goPage(-1)">Previous</button>
            <button class="btn btn-soft" type="button" :disabled="!hasNext || loading" @click="goPage(1)">Next</button>
          </div>
        </footer>
      </article>

      <article v-if="selectedIndex !== null" ref="detailPanel" class="fx-panel fx-detail" aria-labelledby="fx-detail-title">
        <header class="fx-panel-head">
          <div>
            <h4 id="fx-detail-title">Feature {{ selectedIndex }} evidence</h4>
            <p>Joined consensus, assignment, isotope, network, annotation and curation records for this feature.</p>
          </div>
          <button class="btn btn-soft" type="button" aria-label="Close feature detail" @click="closeDetail">
            <PhX :size="13" weight="bold" aria-hidden="true" /> Close
          </button>
        </header>

        <p v-if="detailError" class="fx-error" role="alert">
          <PhWarningCircle :size="15" weight="fill" aria-hidden="true" />
          Could not load feature {{ selectedIndex }}: {{ detailError }}
        </p>
        <p v-else-if="detailLoading && !detailFeature" class="fx-empty">Loading feature {{ selectedIndex }} evidence…</p>
        <p v-else-if="detail && detail.available === false" class="fx-empty">{{ detail.reason }}</p>
        <template v-else-if="detailFeature">
          <dl class="fx-field-grid">
            <div><dt>Feature index</dt><dd class="mono">{{ detailFeature.feature_index }}</dd></div>
            <div><dt>Consensus m/z</dt><dd class="mono">{{ fmtNum(detailFeature.mz, 5) }}</dd></div>
            <div><dt>RT</dt><dd class="mono">{{ fmtNum(detailFeature.rt_seconds, 2) }} s</dd></div>
            <div><dt>Charge</dt><dd class="mono">{{ detailFeature.charge }}</dd></div>
            <div><dt>Consensus intensity</dt><dd class="mono">{{ fmtInt(detailFeature.intensity_cf) }}</dd></div>
            <div><dt>Detected</dt><dd class="mono">{{ detailFeature.samples_detected }} / {{ detailFeature.samples_total }} samples</dd></div>
            <div><dt>Quality cf</dt><dd class="mono">{{ detailFeature.quality_cf || '—' }}</dd></div>
            <div><dt>Monoisotopic status</dt><dd>{{ detailFeature.isotope?.monoisotopic_status || '—' }}</dd></div>
            <div><dt>Isotope chain</dt><dd>{{ detailFeature.isotope?.record?.chain_id ? `#${detailFeature.isotope.record.chain_id}${detailFeature.isotope.record.isotope_index !== undefined ? ` · index ${detailFeature.isotope.record.isotope_index}` : ''} · ${detailFeature.isotope.record.relationship_evidence || '—'}` : '—' }}</dd></div>
            <div><dt>Recurrent cluster</dt><dd>{{ detailNetwork?.node?.recurrent_cluster_id ? `${detailNetwork.node.recurrent_cluster_id} · ${detailNetwork.node.recurrent_member_count} members · span ${fmtNum(detailNetwork.node.recurrent_rt_span, 1)} s` : '—' }}</dd></div>
          </dl>

          <h5>Consensus per-sample evidence</h5>
          <div class="fx-subtable-wrap">
            <table class="fx-table fx-compact">
              <thead>
                <tr><th scope="col">Sample</th><th scope="col">Role</th><th scope="col">Group</th><th scope="col">Intensity</th><th scope="col">m/z</th><th scope="col">RT (s)</th><th scope="col">Charge</th></tr>
              </thead>
              <tbody>
                <tr v-for="sample in detailSamples" :key="sample.sample">
                  <td><span class="mono">{{ sample.sample }}</span></td>
                  <td><span class="fx-pill" :class="'is-' + pillTone(sample.role)">{{ sample.role }}</span></td>
                  <td>{{ sample.group || '—' }}</td>
                  <td><span class="mono">{{ fmtInt(sample.intensity) }}</span></td>
                  <td><span class="mono">{{ fmtNum(sample.mz, 4) }}</span></td>
                  <td><span class="mono">{{ fmtNum(sample.rt_seconds, 2) }}</span></td>
                  <td><span class="mono">{{ sample.charge || '—' }}</span></td>
                </tr>
              </tbody>
            </table>
          </div>

          <h5>Isotope pairing &amp; MS2 mirror evidence <small>({{ detailFeature.pairs?.pair_count || 0 }} pair{{ (detailFeature.pairs?.pair_count || 0) === 1 ? '' : 's' }} · {{ detailFeature.pairs?.clean_pair_count || 0 }} clean)</small></h5>
          <div v-if="detailPairs.length" class="fx-subtable-wrap">
            <table class="fx-table fx-compact">
              <thead>
                <tr>
                  <th scope="col">Direction</th><th scope="col">Partner</th><th scope="col">n ¹³C</th><th scope="col">Evidence class</th><th scope="col">Pair status</th>
                  <th scope="col">Mirror status</th><th scope="col">Mirror cosine</th><th scope="col">Matched fraction</th><th scope="col">Shift charge</th><th scope="col">Flags</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="item in detailPairs" :key="`${item.direction}-${item.partner_feature_index}-${item.pair.n_13c}`">
                  <td>{{ item.direction }}</td>
                  <td><button class="fx-link mono" type="button" @click="selectFeature({ feature_index: item.partner_feature_index })">{{ item.partner_feature_index }}</button></td>
                  <td><span class="mono">{{ item.pair.n_13c }}</span></td>
                  <td><span class="fx-pill" :class="'is-' + pillTone(item.pair.evidence_class)">{{ item.pair.evidence_class || '—' }}</span></td>
                  <td>{{ item.pair.status || '—' }}</td>
                  <td><span class="fx-pill" :class="'is-' + pillTone(item.pair.mirror_status)">{{ label(item.pair.mirror_status || 'no mirror') }}</span></td>
                  <td><span class="mono">{{ item.pair.mirror_cosine ? fmtNum(item.pair.mirror_cosine, 3) : '—' }}</span></td>
                  <td><span class="mono">{{ item.pair.mirror_matched_fraction ? fmtPct(item.pair.mirror_matched_fraction) : '—' }}</span></td>
                  <td><span class="mono">{{ item.pair.mirror_shift_charge || '—' }}</span></td>
                  <td class="fx-wrap-cell">{{ item.pair.flags || '—' }}</td>
                </tr>
              </tbody>
            </table>
          </div>
          <p v-else class="fx-muted-line">No isotope pair evidence for this feature.</p>

          <h5>MS2 assignment evidence <small>({{ detailFeature.ms2?.scan_count || 0 }} matched scan{{ (detailFeature.ms2?.scan_count || 0) === 1 ? '' : 's' }} · {{ detailFeature.ms2?.sample_count || 0 }} sample{{ (detailFeature.ms2?.sample_count || 0) === 1 ? '' : 's' }})</small></h5>
          <p class="fx-note">{{ detailFeature.ms2?.note }}</p>
          <div v-if="detailScans.length" class="fx-subtable-wrap">
            <table class="fx-table fx-compact">
              <thead>
                <tr>
                  <th scope="col">Sample</th><th scope="col">MS2 scan</th><th scope="col">MS2 RT (s)</th><th scope="col">Precursor m/z</th>
                  <th scope="col">Feature m/z</th><th scope="col">m/z error (ppm)</th><th scope="col">RT error (s)</th><th scope="col">Quality</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="scan in detailScans" :key="`${scan.sample}-${scan.ms2_scan_index}`">
                  <td><span class="mono">{{ scan.sample }}</span></td>
                  <td><span class="mono">{{ scan.ms2_scan_index }}</span></td>
                  <td><span class="mono">{{ fmtNum(scan.ms2_rt_seconds, 2) }}</span></td>
                  <td><span class="mono">{{ fmtNum(scan.precursor_mz, 4) }}</span></td>
                  <td><span class="mono">{{ fmtNum(scan.feature_mz, 4) }}</span></td>
                  <td><span class="mono">{{ fmtNum(scan.mz_error_ppm, 2) }}</span></td>
                  <td><span class="mono">{{ fmtNum(scan.rt_error_seconds, 2) }}</span></td>
                  <td>{{ scan.assignment_quality || '—' }}</td>
                </tr>
              </tbody>
            </table>
          </div>
          <p v-else class="fx-muted-line">No best-owner assignment scans matched this feature within 10 ppm / 5 s.</p>

          <h5>Feature network evidence <small>({{ detailNetwork?.edge_count || 0 }} edge{{ (detailNetwork?.edge_count || 0) === 1 ? '' : 's' }} · {{ detailNetwork?.core_edge_count || 0 }} core)</small></h5>
          <dl v-if="detailNetwork?.node" class="fx-field-grid">
            <div><dt>Network component</dt><dd>{{ detailNetwork.node.component_id ? `${detailNetwork.node.component_id} · size ${detailNetwork.node.component_size}${detailNetwork.node.representative ? ' · representative' : ''}` : '—' }}</dd></div>
            <div><dt>Component edges</dt><dd>{{ detailNetwork.component?.edge_types || '—' }}</dd></div>
            <div><dt>C12 / C13 fraction</dt><dd class="mono">{{ fmtPct(detailNetwork.node.c12_fraction) }} / {{ fmtPct(detailNetwork.node.c13_fraction) }}</dd></div>
            <div><dt>Network median intensity</dt><dd class="mono">{{ fmtInt(detailNetwork.node.median_intensity) }}</dd></div>
            <div><dt>Isotope chain start</dt><dd>{{ detailNetwork.node.isotope_chain_start || '—' }} · {{ detailNetwork.node.isotope_relationship_evidence || '—' }}</dd></div>
            <div><dt>Representative reason</dt><dd>{{ detailNetwork.node.representative_reason || '—' }}</dd></div>
          </dl>
          <div v-if="detailEdges.length" class="fx-subtable-wrap">
            <table class="fx-table fx-compact">
              <thead>
                <tr>
                  <th scope="col">Other feature</th><th scope="col">Kind</th><th scope="col">Annotation</th><th scope="col">Status</th><th scope="col">Core</th>
                  <th scope="col">Correlation</th><th scope="col">Shared samples</th><th scope="col">m/z error (ppm)</th><th scope="col">RT diff (s)</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="edge in detailEdges" :key="`${edge.from}-${edge.to}-${edge.kind}-${edge.annotation}`">
                  <td><button class="fx-link mono" type="button" @click="selectFeature({ feature_index: edge.other_feature_index })">{{ edge.other_feature_index }}</button></td>
                  <td>{{ edge.kind }}</td>
                  <td class="fx-wrap-cell">{{ edge.annotation || '—' }}</td>
                  <td><span class="fx-pill" :class="'is-' + pillTone(edge.status)">{{ edge.status }}</span></td>
                  <td>{{ edge.core_edge ? 'yes' : 'no' }}</td>
                  <td><span class="mono">{{ fmtNum(edge.correlation, 3) }}</span></td>
                  <td><span class="mono">{{ edge.shared_samples }}</span></td>
                  <td><span class="mono">{{ fmtNum(edge.mz_error_ppm, 2) }}</span></td>
                  <td><span class="mono">{{ fmtNum(edge.rt_diff_seconds, 2) }}</span></td>
                </tr>
              </tbody>
            </table>
          </div>
          <p v-else class="fx-muted-line">No network edges are attached to this feature.</p>

          <h5>Library annotation &amp; curation <small>({{ detailSpectrumCandidates.length }} spectrum candidate{{ detailSpectrumCandidates.length === 1 ? '' : 's' }} · {{ detailCompoundCandidates.length }} compound candidate{{ detailCompoundCandidates.length === 1 ? '' : 's' }})</small></h5>
          <p class="fx-note">All library matches are putative candidate evidence, not identity/FDR-validated admissions.</p>
          <div v-if="detailSpectrumCandidates.length" class="fx-subtable-wrap">
            <table class="fx-table fx-compact">
              <thead>
                <tr>
                  <th scope="col">Compound</th><th scope="col">Adduct</th><th scope="col">Status</th><th scope="col">Cosine</th><th scope="col">Matched fraction</th>
                  <th scope="col">Observed scans</th><th scope="col">TDC / q</th><th scope="col">RT status</th><th scope="col">Flags</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="candidate in detailSpectrumCandidates" :key="candidate.library_spectrum_id">
                  <td>
                    <strong>{{ candidate.compound_name || '—' }}</strong>
                    <div class="fx-cell-note mono">{{ candidate.formula || '' }} {{ candidate.library_adduct || '' }}</div>
                  </td>
                  <td>{{ candidate.library_adduct || '—' }}</td>
                  <td><span class="fx-pill" :class="'is-' + pillTone(candidate.status)">{{ label(candidate.status) }}</span></td>
                  <td><span class="mono">{{ fmtNum(candidate.cosine, 3) }}</span></td>
                  <td><span class="mono">{{ fmtPct(candidate.matched_fraction) }}</span></td>
                  <td><span class="mono">{{ candidate.observed_scans || '—' }}</span></td>
                  <td><span class="mono">{{ candidate.tdc_outcome || '—' }}{{ candidate.fdr_qvalue !== undefined ? ` / ${fmtNum(candidate.fdr_qvalue, 3)}` : '' }}</span></td>
                  <td>{{ label(candidate.rt_status || '—') }}</td>
                  <td class="fx-wrap-cell">{{ candidate.flags || '—' }}</td>
                </tr>
              </tbody>
            </table>
          </div>
          <div v-if="detailCompoundCandidates.length" class="fx-subtable-wrap">
            <table class="fx-table fx-compact">
              <thead>
                <tr><th scope="col">MS1 compound candidate</th><th scope="col">Formula</th><th scope="col">Adduct</th><th scope="col">m/z error (ppm)</th><th scope="col">Status</th><th scope="col">RT status</th><th scope="col">Flags</th></tr>
              </thead>
              <tbody>
                <tr v-for="candidate in detailCompoundCandidates" :key="`${candidate.compound_id}-${candidate.adduct}`">
                  <td><strong>{{ candidate.compound_name || '—' }}</strong></td>
                  <td>{{ candidate.formula || '—' }}</td>
                  <td>{{ candidate.adduct || '—' }}</td>
                  <td><span class="mono">{{ fmtNum(candidate.mz_error_ppm, 2) }}</span></td>
                  <td><span class="fx-pill" :class="'is-' + pillTone(candidate.status)">{{ label(candidate.status) }}</span></td>
                  <td>{{ label(candidate.rt_status || '—') }}</td>
                  <td class="fx-wrap-cell">{{ candidate.flags || '—' }}</td>
                </tr>
              </tbody>
            </table>
          </div>
          <p v-if="!detailSpectrumCandidates.length && !detailCompoundCandidates.length" class="fx-muted-line">No library spectrum or compound candidates for this feature.</p>
          <div v-if="detailReviews.length" class="fx-subtable-wrap">
            <table class="fx-table fx-compact">
              <thead>
                <tr><th scope="col">Curation decision</th><th scope="col">Type</th><th scope="col">Candidate key</th><th scope="col">Reviewer</th><th scope="col">Note</th><th scope="col">Updated</th></tr>
              </thead>
              <tbody>
                <tr v-for="review in detailReviews" :key="review.candidate_key">
                  <td><span class="fx-pill" :class="'is-' + pillTone(review.decision)">{{ review.decision }}</span></td>
                  <td>{{ review.candidate_type }}</td>
                  <td class="mono fx-wrap-cell">{{ review.candidate_key }}</td>
                  <td>{{ review.reviewer || '—' }}</td>
                  <td class="fx-wrap-cell">{{ review.note || '—' }}</td>
                  <td><span class="mono">{{ review.updated_at || '—' }}</span></td>
                </tr>
              </tbody>
            </table>
          </div>
          <p v-else class="fx-muted-line">No curation review recorded for this feature.</p>
        </template>
      </article>
    </template>
  </section>
</template>

<style scoped>
.feature-explorer {
  display: flex;
  flex-direction: column;
  gap: 12px;
  min-width: 0;
  color: var(--ink);
}

.fx-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
}

.fx-head > div:first-child { min-width: 0; flex: 1 1 420px; }
.fx-kicker { color: var(--teal-deep); font-family: var(--font-mono); font-size: 9px; font-weight: 600; letter-spacing: 0.06em; text-transform: uppercase; }
.fx-head h3 { margin: 2px 0 4px; color: var(--ink-strong); font-size: 15px; font-weight: 650; }
.fx-head p:last-child { margin: 0; color: var(--muted); font-size: 10.5px; line-height: 1.45; max-width: 78ch; }
.fx-head-actions { display: flex; align-items: flex-end; gap: 8px; flex-wrap: wrap; }
.fx-head-actions .field { display: flex; flex-direction: column; gap: 3px; min-width: 92px; }
.fx-head-actions .input { min-height: 30px; font-size: 11px; }
.fx-head-actions .btn { min-height: 30px; font-size: 10px; }

.fx-error {
  display: flex;
  align-items: flex-start;
  gap: 6px;
  margin: 0;
  padding: 8px 10px;
  border: 1px solid #fecaca;
  border-radius: 8px;
  background: var(--danger-soft);
  color: var(--danger);
  font-size: 11px;
}

.fx-empty {
  display: flex;
  align-items: center;
  gap: 8px;
  margin: 0;
  padding: 24px 14px;
  border: 1px dashed var(--line-strong);
  border-radius: 10px;
  background: var(--surface);
  color: var(--muted);
  font-size: 11px;
}
.fx-empty strong { display: block; color: var(--ink-soft); }
.fx-empty p { margin: 3px 0 0; }

.fx-stats { display: grid; grid-template-columns: repeat(6, minmax(0, 1fr)); gap: 8px; }
.fx-stat { display: flex; flex-direction: column; gap: 2px; min-width: 0; padding: 10px 11px; border: 1px solid var(--line); border-radius: 9px; background: var(--surface); }
.fx-stat > span { color: var(--muted); font-family: var(--font-mono); font-size: 8.5px; font-weight: 600; letter-spacing: 0.04em; text-transform: uppercase; }
.fx-stat strong { color: var(--ink-strong); font-size: 17px; line-height: 1.15; }
.fx-stat small { color: var(--muted); font-size: 9px; line-height: 1.35; overflow-wrap: anywhere; }
.fx-stat.tone-ok { border-top: 2px solid var(--teal); }
.fx-stat.tone-busy { border-top: 2px solid #3b82f6; }
.fx-stat.tone-violet { border-top: 2px solid #7c3aed; }
.fx-stat.tone-amber { border-top: 2px solid #d97706; }

.fx-warnings { padding: 8px 10px; border: 1px solid #fde68a; border-radius: 8px; background: #fffbeb; color: #92400e; font-size: 10.5px; }
.fx-warnings summary { cursor: pointer; font-weight: 600; }
.fx-warnings ul { margin: 6px 0 0; padding-left: 18px; display: flex; flex-direction: column; gap: 2px; }

.fx-toolbar { display: grid; grid-template-columns: minmax(220px, 1.8fr) repeat(3, minmax(140px, 0.8fr)) auto; gap: 8px; align-items: end; padding: 10px; border: 1px solid var(--line); border-radius: 9px; background: var(--surface); }
.fx-toolbar .field { display: flex; flex-direction: column; gap: 3px; min-width: 0; }
.fx-toolbar .input { width: 100%; min-height: 30px; font-size: 11px; box-sizing: border-box; }
.fx-reset { min-height: 30px; font-size: 10px; }

.fx-panel { min-width: 0; padding: 12px; border: 1px solid var(--line); border-radius: 10px; background: var(--surface); }
.fx-panel-head { display: flex; align-items: flex-start; justify-content: space-between; gap: 10px; margin-bottom: 8px; }
.fx-panel-head h4 { margin: 0; color: var(--ink-strong); font-size: 12px; font-weight: 650; }
.fx-panel-head p { margin: 2px 0 0; color: var(--muted); font-size: 10px; line-height: 1.4; }
.fx-panel-head .btn { min-height: 28px; font-size: 10px; }

.fx-table-wrap, .fx-subtable-wrap { max-width: 100%; overflow: auto; border: 1px solid var(--line); border-radius: 8px; }
.fx-table-wrap { max-height: 520px; }
.fx-subtable-wrap { max-height: 340px; margin-top: 6px; margin-bottom: 10px; }
.fx-table { width: 100%; min-width: 1080px; border-collapse: collapse; font-size: 10.5px; color: var(--ink-soft); }
.fx-compact { min-width: 720px; font-size: 10px; }
.fx-table th { position: sticky; top: 0; z-index: 1; padding: 7px 8px; border-bottom: 1px solid var(--line-strong); background: var(--surface-muted); color: var(--muted); font-size: 8.5px; font-weight: 650; letter-spacing: 0.04em; text-align: left; text-transform: uppercase; white-space: nowrap; }
.fx-table td { padding: 6px 8px; border-bottom: 1px solid var(--line); vertical-align: top; white-space: nowrap; }
.fx-table tbody tr { cursor: pointer; }
.fx-table tbody tr:hover, .fx-table tbody tr:focus-visible { background: color-mix(in srgb, var(--teal) 7%, transparent); }
.fx-table tbody tr.is-selected { background: color-mix(in srgb, var(--teal) 12%, transparent); }
.fx-table tbody tr:last-child td { border-bottom: 0; }
.fx-strong { color: var(--ink-strong); font-weight: 650; }
.fx-table-empty { padding: 18px 10px !important; color: var(--muted); text-align: center; cursor: default; }
.fx-wrap-cell { max-width: 260px; white-space: normal !important; overflow-wrap: anywhere; }
.fx-cell-note { display: block; margin-top: 2px; color: var(--muted); font-size: 9px; line-height: 1.35; }
.fx-scan-count { margin-right: 4px; }

.fx-pill { display: inline-flex; align-items: center; margin: 1px 3px 1px 0; padding: 1px 6px; border: 1px solid var(--line); border-radius: 999px; background: var(--surface-muted); color: var(--muted); font-size: 8.5px; font-weight: 600; line-height: 1.5; white-space: nowrap; }
.fx-pill.is-ok { border-color: #99f6e4; background: #f0fdfa; color: #115e59; }
.fx-pill.is-warn { border-color: #fde68a; background: #fffbeb; color: #92400e; }
.fx-pill.is-bad { border-color: #fecaca; background: #fef2f2; color: #991b1b; }
.fx-pill.is-info { border-color: #bfdbfe; background: #eff6ff; color: #1d4ed8; }
.fx-pill.is-muted { color: var(--muted); }

.fx-pager { display: flex; align-items: center; justify-content: space-between; gap: 10px; flex-wrap: wrap; margin-top: 8px; color: var(--muted); font-size: 10px; }
.fx-pager-actions { display: flex; gap: 6px; }
.fx-pager .btn { min-height: 28px; font-size: 10px; }

.fx-detail h5 { margin: 12px 0 4px; color: var(--ink-strong); font-size: 11px; font-weight: 650; }
.fx-detail h5 small { color: var(--muted); font-size: 9.5px; font-weight: 500; }
.fx-field-grid { display: grid; grid-template-columns: repeat(5, minmax(0, 1fr)); gap: 1px; margin: 0; overflow: hidden; border: 1px solid var(--line); border-radius: 8px; background: var(--line); }
.fx-field-grid > div { min-width: 0; padding: 7px 8px; background: var(--surface); }
.fx-field-grid dt { color: var(--muted); font-size: 8px; font-weight: 600; letter-spacing: 0.04em; text-transform: uppercase; }
.fx-field-grid dd { margin: 2px 0 0; color: var(--ink-soft); font-size: 10px; line-height: 1.4; overflow-wrap: anywhere; }
.fx-note { margin: 2px 0 4px; color: var(--muted); font-size: 9.5px; line-height: 1.45; }
.fx-muted-line { margin: 4px 0 10px; color: var(--muted); font-size: 10px; }
.fx-link { padding: 0; border: 0; background: none; color: var(--teal-deep); font-size: inherit; text-decoration: underline; cursor: pointer; }
.fx-link:hover { color: var(--ink-strong); }
.fx-compact tbody tr { cursor: default; }
.fx-compact tbody tr .fx-link { cursor: pointer; }
.muted { color: var(--muted); }
.spin { animation: fx-spin 0.9s linear infinite; }
@keyframes fx-spin { to { transform: rotate(360deg); } }

@media (max-width: 1280px) {
  .fx-stats { grid-template-columns: repeat(3, minmax(0, 1fr)); }
  .fx-field-grid { grid-template-columns: repeat(3, minmax(0, 1fr)); }
}
@media (max-width: 900px) {
  .fx-toolbar { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .fx-search { grid-column: 1 / -1; }
  .fx-reset { align-self: end; }
}
@media (max-width: 620px) {
  .fx-stats { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .fx-toolbar { grid-template-columns: minmax(0, 1fr); }
  .fx-field-grid { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .fx-head-actions { width: 100%; }
  .fx-head-actions .field { flex: 1 1 90px; }
  .fx-head-actions .btn { flex: 1 1 auto; }
}
</style>
