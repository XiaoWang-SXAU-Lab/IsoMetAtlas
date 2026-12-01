<script setup>
import { onMounted, onUnmounted, reactive, ref } from 'vue'
import { api } from './api'

const health = ref(null)
const jobs = ref([])
const selectedId = ref('')
const selectedJob = ref(null)
const logText = ref('')
const artifacts = ref([])
const error = ref('')
const busy = ref(false)
let timer = null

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

async function refresh() {
  try {
    const [h, list] = await Promise.all([api.health(), api.listJobs()])
    health.value = h
    jobs.value = list.jobs || []
    error.value = ''
  } catch (e) {
    health.value = null
    error.value = String(e.message || e)
  }
  if (!selectedId.value) return
  try {
    selectedJob.value = await api.getJob(selectedId.value)
    try {
      logText.value = await api.log(selectedId.value)
    } catch {
      logText.value = ''
    }
    try {
      artifacts.value = (await api.artifacts(selectedId.value)).artifacts || []
    } catch {
      artifacts.value = []
    }
  } catch (e) {
    error.value = String(e.message || e)
  }
}

async function createJob() {
  busy.value = true
  error.value = ''
  try {
    const job = await api.createJob(payload())
    selectedId.value = job.id
    selectedJob.value = job
    await refresh()
  } catch (e) {
    error.value = String(e.message || e)
  } finally {
    busy.value = false
  }
}

async function selectJob(id) {
  selectedId.value = id
  await refresh()
}

async function cancelJob() {
  if (!selectedId.value) return
  try {
    await api.cancelJob(selectedId.value)
    await refresh()
  } catch (e) {
    error.value = String(e.message || e)
  }
}

onMounted(async () => {
  await refresh()
  timer = setInterval(refresh, 2000)
})

onUnmounted(() => {
  if (timer) clearInterval(timer)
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
          <span class="hint">OpenMS feature detection or Rust MS1–MS2 association</span>
        </div>

        <label>
          Job kind
          <select v-model="form.kind">
            <option value="associate_batch">Rust: associate batch</option>
            <option value="openms_featurefinder">OpenMS: FeatureFinderMetabo</option>
          </select>
        </label>

        <label>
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

        <template v-else>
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

        <div class="row">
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

      <h3>Log</h3>
      <pre class="log">{{ logText || 'Waiting for log…' }}</pre>
    </section>
  </main>
</template>
