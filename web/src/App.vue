<script setup>
import { onMounted, onUnmounted, reactive, ref } from 'vue'
import { api } from './api'
import { createRefreshGate } from './refreshGate'

const health = ref(null)
const jobs = ref([])
const selectedId = ref('')
const selectedJob = ref(null)
const logText = ref('')
const artifacts = ref([])
const tables = ref([])
const tablesJob = ref('')
const tablesStatus = ref('')
const tablePath = ref('')
const tableData = ref(null)
const tableOffset = ref(0)
const tableLimit = ref(100)
const filterCol = ref('')
const filterValue = ref('')
const tableError = ref('')
const error = ref('')
const busy = ref(false)
const gate = createRefreshGate()
let timer = null
let disposed = false
// Incremented whenever the user changes the visible selection. A create
// response only takes over the selection if the user has not already moved on.
let selectionStamp = 0

const form = reactive({
  kind: 'associate_batch',
  manifest: 'work/full-c18/dataset-manifest.json',
  featuresRoot: 'work/full-c18/baseline/baseline-both-002',
  outDir: 'work/full-c18/engine-batch-ui-001',
  workRoot: 'work/full-c18',
  outputRel: 'baseline/ui-run-001',
  image: 'quay.io/biocontainers/openms:3.6.0--hc52dbad_0',
  polarity: 'both',
  workers: 8,
  threads: 2,
  noise: 500,
  ppm: 10,
  fwhm: 5,
  snr: 3,
  consensus: 'work/full-c18/consensus/consensus-neg-002/neg.tsv',
  pairs: 'work/full-c18/isotope-pairing/neg-002/light-heavy-pairs.csv',
  assignmentsDir: 'work/full-c18/engine-batch-baseline-001/assignments',
  isotopeOutDir: 'work/full-c18/isotope-pairing/ui-neg-001',
  mirrorOutDir: 'work/full-c18/ms2-mirror/ui-neg-001',
  minEnrichment: 1.5,
  minCosine: 0.5,
})

function payload() {
  if (form.kind === 'associate_batch') {
    return {
      kind: form.kind,
      manifest: form.manifest,
      features_root: form.featuresRoot,
      out_dir: form.outDir,
      polarity: form.polarity,
      workers: Number(form.workers),
      parquet: true,
    }
  }
  if (form.kind === 'isotope_pairing') {
    return {
      kind: form.kind,
      consensus: form.consensus,
      out_dir: form.isotopeOutDir,
      min_enrichment: Number(form.minEnrichment),
    }
  }
  if (form.kind === 'ms2_mirror') {
    return {
      kind: form.kind,
      pairs: form.pairs,
      consensus: form.consensus,
      assignments_dir: form.assignmentsDir,
      work_root: form.workRoot,
      out_dir: form.mirrorOutDir,
      min_cosine: Number(form.minCosine),
    }
  }
  return {
    kind: form.kind,
    manifest: form.manifest,
    work_root: form.workRoot,
    output_rel: form.outputRel,
    image: form.image,
    polarity: form.polarity,
    workers: Number(form.workers),
    threads: Number(form.threads),
    params: {
      noise_threshold_int: Number(form.noise),
      mass_error_ppm: Number(form.ppm),
      chrom_fwhm: Number(form.fwhm),
      chrom_peak_snr: Number(form.snr),
    },
  }
}

function errorText(e) {
  return String(e?.message || e)
}

function clearDetail() {
  selectedJob.value = null
  logText.value = ''
  artifacts.value = []
  tables.value = []
  tablesJob.value = ''
  tablesStatus.value = ''
  tablePath.value = ''
  tableData.value = null
  tableError.value = ''
  tableOffset.value = 0
  filterCol.value = ''
  filterValue.value = ''
}

async function refresh() {
  if (disposed) return
  // Capture both the request generation and the selection before the first
  // await. Every later commit re-checks both; stale A responses are dropped.
  const token = gate.begin()
  const id = selectedId.value

  try {
    const [h, list] = await Promise.all([api.health(), api.listJobs()])
    if (!gate.isCurrent(token)) return
    health.value = h
    jobs.value = list.jobs || []
    error.value = ''
  } catch (e) {
    if (!gate.isCurrent(token)) return
    health.value = null
    error.value = errorText(e)
  }

  if (!gate.isCurrent(token)) return
  if (!id) {
    clearDetail()
    return
  }

  let job
  try {
    job = await api.getJob(id)
  } catch (e) {
    if (!gate.isCurrent(token) || selectedId.value !== id) return
    clearDetail()
    error.value = errorText(e)
    return
  }
  if (!gate.isCurrent(token) || selectedId.value !== id) return
  selectedJob.value = job

  // Log and artifacts belong to the same captured job id. Missing files are
  // expected while a job is queued, so failures only clear that panel.
  const [logResult, artifactsResult] = await Promise.allSettled([
    api.log(id),
    api.artifacts(id),
  ])
  if (!gate.isCurrent(token) || selectedId.value !== id) return
  logText.value = logResult.status === 'fulfilled' ? logResult.value : ''
  artifacts.value =
    artifactsResult.status === 'fulfilled' ? artifactsResult.value.artifacts || [] : []
  if (tablesJob.value !== id || tablesStatus.value !== job.status) {
    await loadTables(id, job.status)
  }
}

async function loadTables(id, status) {
  try {
    const result = await api.tables(id)
    if (selectedId.value !== id) return
    tables.value = result.tables || []
    tablesJob.value = id
    tablesStatus.value = status
    tableError.value = ''
  } catch (e) {
    if (selectedId.value !== id) return
    tables.value = []
    tablesJob.value = id
    tablesStatus.value = status
    tableError.value = errorText(e)
  }
}

async function fetchTable(reset = false) {
  if (!selectedId.value || !tablePath.value) return
  if (reset) tableOffset.value = 0
  const id = selectedId.value
  const path = tablePath.value
  try {
    const result = await api.table(id, {
      path,
      offset: tableOffset.value,
      limit: tableLimit.value,
      filter_col: filterCol.value,
      filter_value: filterValue.value,
    })
    if (selectedId.value !== id || tablePath.value !== path) return
    tableData.value = result
    tableError.value = ''
  } catch (e) {
    if (selectedId.value !== id || tablePath.value !== path) return
    tableError.value = errorText(e)
  }
}

async function openTable(path) {
  tablePath.value = path
  filterCol.value = ''
  filterValue.value = ''
  tableData.value = null
  await fetchTable(true)
}

function applyTableFilter() {
  fetchTable(true)
}

function previousTablePage() {
  tableOffset.value = Math.max(0, tableOffset.value - tableLimit.value)
  fetchTable()
}

function nextTablePage() {
  tableOffset.value += tableLimit.value
  fetchTable()
}

async function createJob() {
  busy.value = true
  error.value = ''
  const stamp = selectionStamp
  try {
    const job = await api.createJob(payload())
    if (disposed) return
    // Do not steal the selection if the user picked another job while the
    // create request was in flight.
    if (selectionStamp === stamp) {
      selectedId.value = job.id
      selectionStamp += 1
      selectedJob.value = job
      logText.value = ''
      artifacts.value = []
      tables.value = []
      tablesJob.value = ''
      tablesStatus.value = ''
      tablePath.value = ''
      tableData.value = null
      tableError.value = ''
      tableOffset.value = 0
      filterCol.value = ''
      filterValue.value = ''
    }
    await refresh()
  } catch (e) {
    if (!disposed) error.value = errorText(e)
  } finally {
    if (!disposed) busy.value = false
  }
}

async function selectJob(id) {
  selectedId.value = id
  selectionStamp += 1
  clearDetail()
  await refresh()
}

async function cancelJob() {
  // Cancel the job the user is currently looking at, even if the selection
  // changes while the request is in flight.
  const id = selectedId.value
  if (!id) return
  try {
    await api.cancelJob(id)
  } catch (e) {
    error.value = errorText(e)
  }
  await refresh()
}

onMounted(async () => {
  await refresh()
  if (disposed) return
  timer = setInterval(() => {
    refresh().catch((e) => {
      if (!disposed) error.value = errorText(e)
    })
  }, 2000)
})

onUnmounted(() => {
  disposed = true
  gate.invalidate()
  if (timer) {
    clearInterval(timer)
    timer = null
  }
})
</script>

<template>
  <main class="shell">
    <header class="topbar">
      <div class="brand">
        <img class="brand-icon" src="/isometatlas-icon.png" alt="IsoMetAtlas isotope labeling logo" />
        <div>
          <p class="eyebrow">Isotope labeling · Metabolite library</p>
          <h1>IsoMetAtlas</h1>
        </div>
      </div>
      <div class="health" :class="{ ok: health }">
        <span class="dot"></span>
        {{ health ? `${health.service} ${health.version}` : 'API offline' }}
      </div>
    </header>

    <p v-if="error" class="error">{{ error }}</p>

    <section class="grid">
      <article class="panel">
        <div class="panel-head">
          <h2>New job</h2>
          <span class="hint">OpenMS, association and isotope evidence</span>
        </div>

        <label>
          Job kind
          <select v-model="form.kind">
            <option value="associate_batch">Rust: associate batch</option>
            <option value="openms_featurefinder">OpenMS: FeatureFinderMetabo</option>
            <option value="isotope_pairing">Rust: isotope pairing</option>
            <option value="ms2_mirror">Rust: MS2 mirror validation</option>
          </select>
        </label>

        <label v-if="form.kind === 'associate_batch' || form.kind === 'openms_featurefinder'">
          Dataset manifest
          <input v-model="form.manifest" spellcheck="false" />
        </label>

        <template v-if="form.kind === 'associate_batch'">
          <label>
            Feature root
            <input v-model="form.featuresRoot" spellcheck="false" />
          </label>
          <label>
            Output directory
            <input v-model="form.outDir" spellcheck="false" />
          </label>
        </template>

        <template v-else-if="form.kind === 'openms_featurefinder'">
          <label>
            Work root (mounted into the OpenMS container)
            <input v-model="form.workRoot" spellcheck="false" />
          </label>
          <label>
            Output directory, relative to work root
            <input v-model="form.outputRel" spellcheck="false" />
          </label>
          <label>
            OpenMS image
            <input v-model="form.image" spellcheck="false" />
          </label>
          <div class="row">
            <label>
              Noise
              <input v-model.number="form.noise" type="number" step="100" />
            </label>
            <label>
              ppm
              <input v-model.number="form.ppm" type="number" step="1" />
            </label>
            <label>
              FWHM
              <input v-model.number="form.fwhm" type="number" step="0.5" />
            </label>
            <label>
              SNR
              <input v-model.number="form.snr" type="number" step="0.5" />
            </label>
          </div>
        </template>

        <template v-else-if="form.kind === 'isotope_pairing'">
          <label>
            Consensus TSV
            <input v-model="form.consensus" spellcheck="false" />
          </label>
          <label>
            Output directory
            <input v-model="form.isotopeOutDir" spellcheck="false" />
          </label>
          <label>
            Minimum enrichment
            <input v-model.number="form.minEnrichment" type="number" step="0.1" min="0" />
          </label>
        </template>

        <template v-else>
          <label>
            Pair CSV
            <input v-model="form.pairs" spellcheck="false" />
          </label>
          <label>
            Consensus TSV
            <input v-model="form.consensus" spellcheck="false" />
          </label>
          <label>
            Assignments directory
            <input v-model="form.assignmentsDir" spellcheck="false" />
          </label>
          <label>
            Work root
            <input v-model="form.workRoot" spellcheck="false" />
          </label>
          <label>
            Output directory
            <input v-model="form.mirrorOutDir" spellcheck="false" />
          </label>
          <label>
            Minimum cosine
            <input v-model.number="form.minCosine" type="number" step="0.05" min="0" max="1" />
          </label>
        </template>

        <div
          v-if="form.kind === 'associate_batch' || form.kind === 'openms_featurefinder'"
          class="row"
        >
          <label>
            Polarity
            <select v-model="form.polarity">
              <option value="both">both</option>
              <option value="neg">negative</option>
              <option value="pos">positive</option>
            </select>
          </label>
          <label>
            Workers
            <input v-model.number="form.workers" type="number" min="0" />
          </label>
          <label v-if="form.kind === 'openms_featurefinder'">
            Threads
            <input v-model.number="form.threads" type="number" min="1" />
          </label>
        </div>

        <button class="primary" :disabled="busy" @click="createJob">
          {{ busy ? 'Starting…' : 'Start job' }}
        </button>
      </article>

      <article class="panel">
        <div class="panel-head">
          <h2>Jobs</h2>
          <span class="hint">{{ jobs.length }} total</span>
        </div>
        <div v-if="!jobs.length" class="empty">No jobs yet.</div>
        <button
          v-for="job in jobs"
          :key="job.id"
          class="job"
          :class="{ active: job.id === selectedId }"
          @click="selectJob(job.id)"
        >
          <span class="job-main">
            <strong>{{ job.kind }}</strong>
            <small>{{ job.id }}</small>
          </span>
          <span class="badge" :class="job.status">{{ job.status }}</span>
        </button>
      </article>
    </section>

    <section v-if="selectedJob" class="panel detail">
      <div class="panel-head">
        <div>
          <h2>{{ selectedJob.kind }}</h2>
          <span class="hint">{{ selectedJob.id }}</span>
        </div>
        <div class="actions">
          <span class="badge" :class="selectedJob.status">{{ selectedJob.status }}</span>
          <button
            v-if="selectedJob.status === 'running' || selectedJob.status === 'queued'"
            class="ghost"
            @click="cancelJob"
          >
            Cancel
          </button>
        </div>
      </div>

      <dl class="meta">
        <div><dt>Started</dt><dd>{{ selectedJob.started_at || '—' }}</dd></div>
        <div><dt>Finished</dt><dd>{{ selectedJob.finished_at || '—' }}</dd></div>
        <div><dt>Exit code</dt><dd>{{ selectedJob.exit_code ?? '—' }}</dd></div>
        <div><dt>Run directory</dt><dd class="mono">{{ selectedJob.run_dir || '—' }}</dd></div>
      </dl>

      <p v-if="selectedJob.error" class="error">{{ selectedJob.error }}</p>

      <h3>Artifacts</h3>
      <ul class="artifacts">
        <li v-for="a in artifacts" :key="a.path">
          <span class="mono">{{ a.path }}</span>
          <span class="hint">{{ a.is_dir ? 'directory' : `${a.size} bytes` }}</span>
        </li>
        <li v-if="!artifacts.length" class="hint">No artifacts yet.</li>
      </ul>

      <h3>Evidence tables</h3>
      <p v-if="tableError" class="error">{{ tableError }}</p>
      <div v-if="tables.length" class="table-list">
        <button
          v-for="table in tables"
          :key="table.path"
          class="table-choice"
          :class="{ active: table.path === tablePath }"
          @click="openTable(table.path)"
        >
          <span class="mono">{{ table.path }}</span>
          <span class="hint">{{ table.bytes }} bytes</span>
        </button>
      </div>
      <p v-else class="hint">No CSV/TSV tables yet.</p>

      <template v-if="tableData">
        <div class="table-tools">
          <label>
            Filter column
            <select v-model="filterCol">
              <option value="">all columns</option>
              <option v-for="col in tableData.columns" :key="col" :value="col">{{ col }}</option>
            </select>
          </label>
          <label>
            Value
            <input v-model="filterValue" @keyup.enter="applyTableFilter" />
          </label>
          <button class="ghost" @click="applyTableFilter">Apply</button>
          <span class="hint">{{ tableData.total }} matching rows</span>
        </div>
        <div class="table-wrap">
          <table>
            <thead>
              <tr>
                <th v-for="col in tableData.columns" :key="col">{{ col }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="(row, ri) in tableData.rows" :key="ri">
                <td v-for="(cell, ci) in row" :key="ci">{{ cell }}</td>
              </tr>
            </tbody>
          </table>
        </div>
        <div class="pager">
          <button class="ghost" :disabled="tableOffset <= 0" @click="previousTablePage">
            Previous
          </button>
          <span class="hint">
            {{ tableOffset + 1 }}–{{ Math.min(tableOffset + tableLimit, tableData.total) }}
            of {{ tableData.total }}
          </span>
          <button
            class="ghost"
            :disabled="tableOffset + tableLimit >= tableData.total"
            @click="nextTablePage"
          >
            Next
          </button>
        </div>
      </template>
      <p v-else-if="tables.length" class="hint">Select a table to inspect its rows.</p>

      <h3>Log</h3>
      <pre class="log">{{ logText || 'Waiting for log…' }}</pre>
    </section>
  </main>
</template>
