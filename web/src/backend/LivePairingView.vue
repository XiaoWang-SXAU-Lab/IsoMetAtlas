<script setup>
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { PhArrowClockwise, PhChartBar, PhWarningCircle } from '@phosphor-icons/vue'
import { api } from '../api'

const props = defineProps({
  run: { type: Object, default: null },
})

const PAGE = 50
const EVIDENCE_OPTIONS = [
  { value: '', label: 'All evidence classes' },
  { value: 'clean', label: 'clean' },
  { value: 'candidate', label: 'candidate' },
]
const PAIR_STATUS_OPTIONS = [
  { value: '', label: 'All pair statuses' },
  { value: 'best', label: 'best' },
  { value: 'candidate', label: 'candidate' },
  { value: 'ambiguous', label: 'ambiguous' },
]
const MIRROR_OPTIONS = [
  { value: '', label: 'All mirror statuses' },
  { value: 'supported', label: 'supported' },
  { value: 'supported_ambiguous', label: 'supported_ambiguous' },
  { value: 'supported_hypothesis_ambiguous', label: 'supported_hypothesis_ambiguous' },
  { value: 'weak', label: 'weak' },
  { value: 'rejected', label: 'rejected' },
  { value: 'no_ms2', label: 'no_ms2' },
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
const evidenceClass = ref('')
const pairStatus = ref('')
const mirrorStatus = ref('')
const offset = ref(0)

const data = ref(null)
const loading = ref(false)
const error = ref('')
let listSeq = 0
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

function fmtNum(value, digits = 3) {
  const n = asNum(value)
  return Number.isFinite(n) ? n.toFixed(digits) : '—'
}

function fmtPct(value, digits = 1) {
  const n = asNum(value)
  return Number.isFinite(n) ? `${(n * 100).toFixed(digits)}%` : '—'
}

function label(value) {
  return String(value || '').replace(/_/g, ' ')
}

function tone(value) {
  const text = String(value || '').toLowerCase()
  if (!text) return 'muted'
  if (text === 'supported' || text === 'clean' || text === 'best') return 'ok'
  if (text.includes('ambiguous') || text === 'weak' || text === 'candidate') return 'warn'
  if (text === 'rejected') return 'bad'
  return 'muted'
}

const available = computed(() => Boolean(data.value?.available))
const counts = computed(() => data.value?.counts || {})
const mirrorAvailable = computed(() => Boolean(data.value?.mirror_available))
const warnings = computed(() => data.value?.warnings || [])
const table = computed(() => data.value?.table || null)
const rows = computed(() => table.value?.rows || [])
const totalFiltered = computed(() => table.value?.total || 0)
const totalAll = computed(() => table.value?.all_total || 0)
const hasPrev = computed(() => offset.value > 0)
const hasNext = computed(() => offset.value + rows.value.length < totalFiltered.value)

function countOf(group, key) {
  return Number(counts.value?.[group]?.[key] || 0)
}

const statCards = computed(() => {
  if (!available.value) return []
  const evidence = counts.value.evidence_class || {}
  const status = counts.value.pair_status || {}
  const mirror = counts.value.mirror_status || {}
  const supportedExact = Number(mirror.supported || 0)
  const supportedAmbiguous = Number(mirror.supported_ambiguous || 0)
  const hypothesisAmbiguous = Number(mirror.supported_hypothesis_ambiguous || 0)
  const weakRejected = Number(mirror.weak || 0) + Number(mirror.rejected || 0)
  return [
    {
      label: 'Pair candidates',
      value: fmtInt(counts.value.pairs_total || 0),
      detail: `clean ${fmtInt(evidence.clean || 0)} · candidate ${fmtInt(evidence.candidate || 0)}`,
      tone: 'ok',
    },
    {
      label: 'Pair status',
      value: fmtInt(status.best || 0),
      detail: `best · candidate ${fmtInt(status.candidate || 0)} · ambiguous ${fmtInt(status.ambiguous || 0)}`,
      tone: 'busy',
    },
    {
      label: 'Mirror supported',
      value: fmtInt(supportedExact),
      detail: `ambiguous heavy ${fmtInt(supportedAmbiguous)} · hypothesis-ambiguous ${fmtInt(hypothesisAmbiguous)}`,
      tone: 'violet',
    },
    {
      label: 'Weak / rejected',
      value: fmtInt(weakRejected),
      detail: `weak ${fmtInt(mirror.weak || 0)} · rejected ${fmtInt(mirror.rejected || 0)} · no MS2 ${fmtInt(mirror.no_ms2 || 0)}`,
      tone: 'amber',
    },
  ]
})

function rangeText() {
  if (!totalFiltered.value) return '0 matching pair rows'
  const start = offset.value + 1
  const end = Math.min(offset.value + rows.value.length, totalFiltered.value)
  return `${start}–${end} of ${fmtInt(totalFiltered.value)} matching pair rows · ${fmtInt(totalAll.value)} total in ${polarity.value}`
}

async function loadPairing() {
  if (!runId.value) return
  const seq = ++listSeq
  loading.value = true
  error.value = ''
  try {
    const response = await api.getRunPairing(runId.value, {
      polarity: polarity.value,
      q: q.value.trim() || undefined,
      evidence_class: evidenceClass.value || undefined,
      pair_status: pairStatus.value || undefined,
      mirror_status: mirrorStatus.value || undefined,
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

function refresh() {
  loadPairing()
}

function applyFilters() {
  offset.value = 0
  loadPairing()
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
  evidenceClass.value = ''
  pairStatus.value = ''
  mirrorStatus.value = ''
  offset.value = 0
  loadPairing()
}

async function onPolarityChange() {
  q.value = ''
  evidenceClass.value = ''
  pairStatus.value = ''
  mirrorStatus.value = ''
  offset.value = 0
  await loadPairing()
}

async function goPage(delta) {
  const next = offset.value + delta * PAGE
  if (next < 0) return
  offset.value = next
  await loadPairing()
}

function resetForRun() {
  polarity.value = initialPolarity()
  q.value = ''
  evidenceClass.value = ''
  pairStatus.value = ''
  mirrorStatus.value = ''
  offset.value = 0
  data.value = null
  error.value = ''
  loadPairing()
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
  if (searchTimer) clearTimeout(searchTimer)
})
</script>

<template>
  <section v-if="run" class="live-pairing" aria-labelledby="live-pairing-title">
    <header class="lp-head">
      <div>
        <p class="lp-kicker">Live isotope / mirror step</p>
        <h3 id="live-pairing-title">Isotope pairing &amp; MS2 mirror evidence</h3>
        <p>
          Pair candidates and their MS2 mirror status for this run polarity. Rows are candidate evidence,
          not identities or FDR-validated admissions; supported pairs still require review.
        </p>
      </div>
      <div class="lp-head-actions">
        <label class="field">
          <span class="field-label">Polarity</span>
          <select v-model="polarity" class="input" :disabled="polarityOptions.length < 2" @change="onPolarityChange">
            <option v-for="option in polarityOptions" :key="option" :value="option">{{ option }}</option>
          </select>
        </label>
        <button class="btn btn-soft" type="button" :disabled="loading" @click="refresh">
          <PhArrowClockwise :size="14" weight="bold" :class="{ spin: loading }" aria-hidden="true" />
          Refresh pairing
        </button>
      </div>
    </header>

    <p v-if="error" class="lp-error" role="alert">
      <PhWarningCircle :size="15" weight="fill" aria-hidden="true" />
      Could not load isotope pairing evidence: {{ error }}
    </p>
    <p v-else-if="loading && !data" class="lp-empty">Loading isotope pairing evidence…</p>
    <div v-else-if="data && !available" class="lp-empty">
      <PhChartBar :size="18" weight="bold" aria-hidden="true" />
      <div>
        <strong>No isotope pairing artifacts are available for {{ polarity }} yet.</strong>
        <p>{{ data.reason }}</p>
      </div>
    </div>

    <template v-else-if="data && available">
      <div class="lp-stats">
        <article v-for="card in statCards" :key="card.label" class="lp-stat" :class="'tone-' + card.tone">
          <span>{{ card.label }}</span>
          <strong class="mono">{{ card.value }}</strong>
          <small>{{ card.detail }}</small>
        </article>
      </div>

      <details v-if="warnings.length" class="lp-warnings">
        <summary>{{ warnings.length }} note{{ warnings.length === 1 ? '' : 's' }} for this pairing view</summary>
        <ul>
          <li v-for="warning in warnings" :key="warning">{{ warning }}</li>
        </ul>
      </details>

      <article class="lp-panel" aria-labelledby="lp-table-title">
        <header class="lp-panel-head">
          <div>
            <h4 id="lp-table-title">Pair &amp; mirror evidence table</h4>
            <p>{{ rangeText() }} · supported mirror rows sorted first, then clean pairs</p>
          </div>
        </header>

        <form class="lp-toolbar" @submit.prevent="onSearchSubmit">
          <label class="lp-search field">
            <span class="field-label">Search</span>
            <input
              v-model="q"
              class="input"
              type="search"
              placeholder="feature index, m/z, RT, flags, sample…"
              aria-label="Search pairing rows"
              @input="onSearchInput"
            />
          </label>
          <label class="field">
            <span class="field-label">Evidence class</span>
            <select v-model="evidenceClass" class="input" @change="applyFilters">
              <option v-for="option in EVIDENCE_OPTIONS" :key="option.value" :value="option.value">{{ option.label }}</option>
            </select>
          </label>
          <label class="field">
            <span class="field-label">Pair status</span>
            <select v-model="pairStatus" class="input" @change="applyFilters">
              <option v-for="option in PAIR_STATUS_OPTIONS" :key="option.value" :value="option.value">{{ option.label }}</option>
            </select>
          </label>
          <label class="field">
            <span class="field-label">Mirror status</span>
            <select v-model="mirrorStatus" class="input" :disabled="!mirrorAvailable" @change="applyFilters">
              <option v-for="option in MIRROR_OPTIONS" :key="option.value" :value="option.value">{{ option.label }}</option>
            </select>
          </label>
          <button class="btn btn-soft lp-reset" type="button" @click="resetFilters">Reset</button>
        </form>

        <div class="lp-table-wrap">
          <table class="lp-table">
            <thead>
              <tr>
                <th scope="col">Light</th>
                <th scope="col">Heavy</th>
                <th scope="col">n ¹³C</th>
                <th scope="col">Light m/z</th>
                <th scope="col">Heavy m/z</th>
                <th scope="col">RT (s)</th>
                <th scope="col">Evidence class</th>
                <th scope="col">Pair status</th>
                <th scope="col">Mirror status</th>
                <th scope="col">Cosine</th>
                <th scope="col">Matched fraction</th>
                <th scope="col">Shift</th>
                <th scope="col">Mirror samples</th>
                <th scope="col">Flags</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="row in rows" :key="`${row.light_feature_index}-${row.heavy_feature_index}`">
                <td><span class="mono lp-strong">{{ row.light_feature_index }}</span></td>
                <td><span class="mono lp-strong">{{ row.heavy_feature_index }}</span></td>
                <td><span class="mono">{{ row.n_13c }}</span></td>
                <td><span class="mono">{{ fmtNum(row.light_mz, 4) }}</span></td>
                <td><span class="mono">{{ fmtNum(row.heavy_mz, 4) }}</span></td>
                <td><span class="mono">{{ fmtNum(row.light_rt_seconds, 1) }} → {{ fmtNum(row.heavy_rt_seconds, 1) }}</span></td>
                <td><span class="lp-pill" :class="'is-' + tone(row.evidence_class)">{{ row.evidence_class || '—' }}</span></td>
                <td><span class="lp-pill" :class="'is-' + tone(row.pair_status)">{{ row.pair_status || '—' }}</span></td>
                <td>
                  <span v-if="row.mirror_status" class="lp-pill" :class="'is-' + tone(row.mirror_status)">{{ label(row.mirror_status) }}</span>
                  <span v-else class="muted">—</span>
                </td>
                <td><span class="mono">{{ row.mirror_status ? fmtNum(row.mirror_cosine, 3) : '—' }}</span></td>
                <td><span class="mono">{{ row.mirror_status ? fmtPct(row.mirror_matched_fraction) : '—' }}</span></td>
                <td>
                  <span v-if="row.mirror_status" class="mono">
                    z={{ row.mirror_shift_charge || '—' }}{{ row.mirror_shift_mode ? ` · ${row.mirror_shift_mode}` : '' }}
                  </span>
                  <span v-else class="muted">—</span>
                </td>
                <td>
                  <span v-if="row.mirror_light_sample || row.mirror_heavy_sample" class="mono">
                    {{ row.mirror_light_sample || '—' }}({{ row.mirror_light_scan || '—' }}) → {{ row.mirror_heavy_sample || '—' }}({{ row.mirror_heavy_scan || '—' }})
                  </span>
                  <span v-else class="muted">—</span>
                </td>
                <td class="lp-flags">{{ row.flags || '—' }}</td>
              </tr>
              <tr v-if="!rows.length">
                <td colspan="14" class="lp-table-empty">No pair rows match the current search and filters.</td>
              </tr>
            </tbody>
          </table>
        </div>

        <footer class="lp-pager">
          <span>{{ rangeText() }}</span>
          <div class="lp-pager-actions">
            <button class="btn btn-soft" type="button" :disabled="!hasPrev || loading" @click="goPage(-1)">Previous</button>
            <button class="btn btn-soft" type="button" :disabled="!hasNext || loading" @click="goPage(1)">Next</button>
          </div>
        </footer>
      </article>
    </template>
  </section>
</template>

<style scoped>
.live-pairing { display: flex; flex-direction: column; gap: 12px; min-width: 0; color: var(--ink); }
.lp-head { display: flex; align-items: flex-start; justify-content: space-between; gap: 12px; flex-wrap: wrap; }
.lp-head > div:first-child { min-width: 0; flex: 1 1 420px; }
.lp-kicker { color: var(--teal-deep); font-family: var(--font-mono); font-size: 9px; font-weight: 600; letter-spacing: 0.06em; text-transform: uppercase; }
.lp-head h3 { margin: 2px 0 4px; color: var(--ink-strong); font-size: 15px; font-weight: 650; }
.lp-head p:last-child { margin: 0; color: var(--muted); font-size: 10.5px; line-height: 1.45; max-width: 78ch; }
.lp-head-actions { display: flex; align-items: flex-end; gap: 8px; flex-wrap: wrap; }
.lp-head-actions .field { display: flex; flex-direction: column; gap: 3px; min-width: 92px; }
.lp-head-actions .input { min-height: 30px; font-size: 11px; }
.lp-head-actions .btn { min-height: 30px; font-size: 10px; }
.lp-error { display: flex; align-items: flex-start; gap: 6px; margin: 0; padding: 8px 10px; border: 1px solid #fecaca; border-radius: 8px; background: var(--danger-soft); color: var(--danger); font-size: 11px; }
.lp-empty { display: flex; align-items: center; gap: 8px; margin: 0; padding: 24px 14px; border: 1px dashed var(--line-strong); border-radius: 10px; background: var(--surface); color: var(--muted); font-size: 11px; }
.lp-empty strong { display: block; color: var(--ink-soft); }
.lp-empty p { margin: 3px 0 0; }
.lp-stats { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 8px; }
.lp-stat { display: flex; flex-direction: column; gap: 2px; min-width: 0; padding: 10px 11px; border: 1px solid var(--line); border-radius: 9px; background: var(--surface); }
.lp-stat > span { color: var(--muted); font-family: var(--font-mono); font-size: 8.5px; font-weight: 600; letter-spacing: 0.04em; text-transform: uppercase; }
.lp-stat strong { color: var(--ink-strong); font-size: 17px; line-height: 1.15; }
.lp-stat small { color: var(--muted); font-size: 9px; line-height: 1.35; overflow-wrap: anywhere; }
.lp-stat.tone-ok { border-top: 2px solid var(--teal); }
.lp-stat.tone-busy { border-top: 2px solid #3b82f6; }
.lp-stat.tone-violet { border-top: 2px solid #7c3aed; }
.lp-stat.tone-amber { border-top: 2px solid #d97706; }
.lp-warnings { padding: 8px 10px; border: 1px solid #fde68a; border-radius: 8px; background: #fffbeb; color: #92400e; font-size: 10.5px; }
.lp-warnings summary { cursor: pointer; font-weight: 600; }
.lp-warnings ul { margin: 6px 0 0; padding-left: 18px; display: flex; flex-direction: column; gap: 2px; }
.lp-panel { min-width: 0; padding: 12px; border: 1px solid var(--line); border-radius: 10px; background: var(--surface); }
.lp-panel-head { display: flex; align-items: flex-start; justify-content: space-between; gap: 10px; margin-bottom: 8px; }
.lp-panel-head h4 { margin: 0; color: var(--ink-strong); font-size: 12px; font-weight: 650; }
.lp-panel-head p { margin: 2px 0 0; color: var(--muted); font-size: 10px; line-height: 1.4; }
.lp-toolbar { display: grid; grid-template-columns: minmax(200px, 1.6fr) repeat(3, minmax(140px, 0.8fr)) auto; gap: 8px; align-items: end; margin-bottom: 8px; }
.lp-toolbar .field { display: flex; flex-direction: column; gap: 3px; min-width: 0; }
.lp-toolbar .input { width: 100%; min-height: 30px; font-size: 11px; box-sizing: border-box; }
.lp-reset { min-height: 30px; font-size: 10px; }
.lp-table-wrap { max-width: 100%; max-height: 520px; overflow: auto; border: 1px solid var(--line); border-radius: 8px; }
.lp-table { width: 100%; min-width: 1620px; border-collapse: collapse; font-size: 10px; color: var(--ink-soft); }
.lp-table th { position: sticky; top: 0; z-index: 1; padding: 7px 8px; border-bottom: 1px solid var(--line-strong); background: var(--surface-muted); color: var(--muted); font-size: 8.5px; font-weight: 650; letter-spacing: 0.04em; text-align: left; text-transform: uppercase; white-space: nowrap; }
.lp-table td { padding: 6px 8px; border-bottom: 1px solid var(--line); vertical-align: top; white-space: nowrap; }
.lp-table tbody tr:last-child td { border-bottom: 0; }
.lp-strong { color: var(--ink-strong); font-weight: 650; }
.lp-flags { max-width: 240px; white-space: normal !important; overflow-wrap: anywhere; }
.lp-table-empty { padding: 18px 10px !important; color: var(--muted); text-align: center; }
.lp-pill { display: inline-flex; align-items: center; padding: 1px 6px; border: 1px solid var(--line); border-radius: 999px; background: var(--surface-muted); color: var(--muted); font-size: 8.5px; font-weight: 600; line-height: 1.5; white-space: nowrap; }
.lp-pill.is-ok { border-color: #99f6e4; background: #f0fdfa; color: #115e59; }
.lp-pill.is-warn { border-color: #fde68a; background: #fffbeb; color: #92400e; }
.lp-pill.is-bad { border-color: #fecaca; background: #fef2f2; color: #991b1b; }
.lp-pager { display: flex; align-items: center; justify-content: space-between; gap: 10px; flex-wrap: wrap; margin-top: 8px; color: var(--muted); font-size: 10px; }
.lp-pager-actions { display: flex; gap: 6px; }
.lp-pager .btn { min-height: 28px; font-size: 10px; }
.muted { color: var(--muted); }
.spin { animation: lp-spin 0.9s linear infinite; }
@keyframes lp-spin { to { transform: rotate(360deg); } }
@media (max-width: 1100px) {
  .lp-stats { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .lp-toolbar { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .lp-search { grid-column: 1 / -1; }
}
@media (max-width: 620px) {
  .lp-stats { grid-template-columns: minmax(0, 1fr); }
  .lp-toolbar { grid-template-columns: minmax(0, 1fr); }
  .lp-head-actions { width: 100%; }
  .lp-head-actions .field { flex: 1 1 90px; }
  .lp-head-actions .btn { flex: 1 1 auto; }
}
</style>
