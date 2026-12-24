<script setup>
import { computed, onMounted, reactive, ref } from 'vue'
import {
  PhArrowClockwise,
  PhCheckCircle,
  PhFileCsv,
  PhPlay,
  PhWarningCircle,
} from '@phosphor-icons/vue'
import { api } from '../api'

const emit = defineEmits(['updated'])

const releases = ref([])
const sources = ref([])
const loading = ref(false)
const creating = ref(false)
const error = ref('')
const notice = ref('')
const selectedRunIds = ref([])

const form = reactive({
  name: '',
  version: '',
  created_by: 'local',
  min_rt_model_observations: 2,
})

const selectedSources = computed(() =>
  sources.value.filter((source) => selectedRunIds.value.includes(source.run_id)),
)
const totalAccepted = computed(() =>
  selectedSources.value.reduce((sum, source) => sum + (source.accepted_reviews || 0), 0),
)
const allSelected = computed(
  () => sources.value.length > 0 && sources.value.every((source) => selectedRunIds.value.includes(source.run_id)),
)
const canCreate = computed(
  () => !creating.value && !loading.value && selectedRunIds.value.length > 0 && totalAccepted.value > 0,
)

function toggleAll() {
  selectedRunIds.value = allSelected.value ? [] : sources.value.map((source) => source.run_id)
}

function polaritySummary(source) {
  const counts = source.accepted_by_polarity || {}
  const parts = Object.entries(counts).map(([polarity, count]) => `${polarity}: ${count}`)
  return parts.length ? parts.join(' / ') : '—'
}

function fmtTime(value) {
  if (!value) return '—'
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return value
  return date.toLocaleString()
}

function shortSha(value) {
  return value ? `${String(value).slice(0, 12)}…` : '—'
}

function fileUrl(releaseId, kind) {
  return api.libraryReleaseFileUrl(releaseId, kind)
}

async function loadReleases() {
  const data = await api.listLibraryReleases()
  releases.value = data.releases || []
}

async function loadSources() {
  const data = await api.listLibraryReleaseSources()
  sources.value = data.sources || []
  const valid = new Set(sources.value.map((source) => source.run_id))
  const kept = selectedRunIds.value.filter((id) => valid.has(id))
  selectedRunIds.value = kept.length ? kept : sources.value.map((source) => source.run_id)
}

async function refresh() {
  loading.value = true
  error.value = ''
  try {
    await Promise.all([loadReleases(), loadSources()])
  } catch (err) {
    error.value = String(err?.message || err)
  } finally {
    loading.value = false
  }
}

async function createRelease() {
  if (!canCreate.value) return
  creating.value = true
  error.value = ''
  notice.value = ''
  try {
    const created = await api.createLibraryRelease({
      run_ids: [...selectedRunIds.value].sort(),
      name: form.name.trim(),
      version: form.version.trim(),
      created_by: form.created_by.trim() || 'local',
      min_rt_model_observations: Number(form.min_rt_model_observations) || 2,
    })
    notice.value = `Published release ${created.version} (${created.entries_count} merged entries, ${created.rt_model_entries} RT model rows).`
    form.name = ''
    form.version = ''
    await Promise.all([loadReleases(), loadSources()])
    emit('updated', created)
  } catch (err) {
    error.value = String(err?.message || err)
  } finally {
    creating.value = false
  }
}

onMounted(refresh)
</script>

<template>
  <section class="library-release" aria-labelledby="library-release-title">
    <header class="release-head">
      <div>
        <p class="release-kicker">Versioned library release</p>
        <h2 id="library-release-title">Multi-run merge &amp; immutable ¹³C library versions</h2>
        <p>
          Merge accepted library candidates across runs, aggregate evidence scores and observed RT, emit a per-entry
          RT model when repeated-run support exists, and publish an immutable version with hashed downloads.
        </p>
      </div>
      <button class="btn btn-soft" type="button" :disabled="loading" @click="refresh">
        <PhArrowClockwise :size="14" weight="bold" :class="{ spin: loading }" aria-hidden="true" />
        Refresh releases
      </button>
    </header>

    <p v-if="error" class="release-error" role="alert">
      <PhWarningCircle :size="15" weight="fill" aria-hidden="true" />
      {{ error }}
    </p>
    <p v-if="notice" class="release-notice" role="status">
      <PhCheckCircle :size="15" weight="fill" aria-hidden="true" />
      {{ notice }}
    </p>

    <div class="release-grid">
      <article class="release-panel" aria-labelledby="release-builder-title">
        <header class="panel-title-row">
          <div>
            <h3 id="release-builder-title">Publish a new version</h3>
            <p>Select runs that contain accepted candidates. Rejected and deferred reviews are never included.</p>
          </div>
          <PhFileCsv :size="17" weight="bold" aria-hidden="true" />
        </header>

        <div v-if="!sources.length" class="release-empty">
          <strong>No runs with accepted candidates yet.</strong>
          <p>
            Open a run, accept at least one candidate in the Library curation review queue above, then refresh this
            panel to publish the first release.
          </p>
        </div>
        <template v-else>
          <div class="source-head">
            <span class="field-label">Source runs</span>
            <button class="btn btn-soft tiny-btn" type="button" @click="toggleAll">
              {{ allSelected ? 'Clear all' : 'Select all' }}
            </button>
          </div>
          <div class="source-list">
            <label v-for="source in sources" :key="source.run_id" class="source-row">
              <input v-model="selectedRunIds" type="checkbox" :value="source.run_id" />
              <span class="source-main">
                <strong>{{ source.project_name || source.project_id }}</strong>
                <span class="mono source-run">{{ source.run_id }}</span>
              </span>
              <span class="source-meta">
                <span class="state-pill tone-ok">{{ source.accepted_reviews }} accepted</span>
                <span class="mono">{{ polaritySummary(source) }}</span>
              </span>
            </label>
          </div>

          <form class="release-form" @submit.prevent="createRelease">
            <div class="release-fields">
              <label class="field">
                <span class="field-label">Release name <em>optional</em></span>
                <input v-model="form.name" class="input" type="text" placeholder="e.g. Soybean 13C library 2026.12" maxlength="120" />
              </label>
              <label class="field">
                <span class="field-label">Version <em>optional · auto vN</em></span>
                <input v-model="form.version" class="input mono" type="text" placeholder="v1" maxlength="64" />
              </label>
              <label class="field">
                <span class="field-label">Created by</span>
                <input v-model="form.created_by" class="input" type="text" placeholder="local" maxlength="100" />
              </label>
              <label class="field">
                <span class="field-label">Min runs for RT model</span>
                <input v-model.number="form.min_rt_model_observations" class="input" type="number" min="1" max="100" step="1" />
              </label>
            </div>

            <div class="publish-row">
              <p class="publish-summary">
                <strong>{{ selectedSources.length }}</strong> run{{ selectedSources.length === 1 ? '' : 's' }} ·
                <strong>{{ totalAccepted }}</strong> accepted review{{ totalAccepted === 1 ? '' : 's' }}
              </p>
              <button class="btn btn-primary" type="submit" :disabled="!canCreate">
                <PhPlay v-if="!creating" :size="13" weight="fill" aria-hidden="true" />
                <PhArrowClockwise v-else :size="13" weight="bold" class="spin" aria-hidden="true" />
                {{ creating ? 'Publishing…' : 'Publish release' }}
              </button>
            </div>
          </form>

          <p class="release-hint">
            Merge identity: spectrum = polarity + library spectrum id; compound = polarity + compound id + adduct.
            RT model rows use per-run median RT, then median/MAD across runs; tolerance = max(30 s, 3 × 1.4826 ×
            MAD). Existing releases are never modified.
          </p>
        </template>
      </article>

      <article class="release-panel" aria-labelledby="release-history-title">
        <header class="panel-title-row">
          <div>
            <h3 id="release-history-title">Published versions</h3>
            <p>Immutable snapshots with entries TSV, RT model TSV and a SHA-256 manifest.</p>
          </div>
          <span class="state-pill tone-muted">{{ releases.length }} release{{ releases.length === 1 ? '' : 's' }}</span>
        </header>

        <p v-if="loading && !releases.length" class="release-empty">Loading releases…</p>
        <div v-else-if="!releases.length" class="release-empty">
          <strong>No releases published yet.</strong>
          <p>Accept candidates, select runs and publish the first version.</p>
        </div>
        <div v-else class="release-list">
          <article v-for="release in releases" :key="release.id" class="release-card">
            <header class="release-card-head">
              <div class="release-title">
                <span class="version-badge">{{ release.version }}</span>
                <div>
                  <strong>{{ release.name }}</strong>
                  <span class="mono release-meta">{{ release.id }} · {{ fmtTime(release.created_at) }} · by {{ release.created_by }}</span>
                </div>
              </div>
            </header>

            <div class="release-counts">
              <span class="count-chip"><strong>{{ release.entries_count }}</strong> entries</span>
              <span class="count-chip"><strong>{{ release.spectrum_entries }}</strong> MS2</span>
              <span class="count-chip"><strong>{{ release.compound_entries }}</strong> MS1</span>
              <span class="count-chip"><strong>{{ release.runs_count }}</strong> runs</span>
              <span class="count-chip"><strong>{{ release.accepted_reviews }}</strong> accepted</span>
              <span class="count-chip" :class="{ 'is-muted': !release.rt_model_entries }"><strong>{{ release.rt_model_entries }}</strong> RT model rows</span>
            </div>

            <p class="release-runs">
              Runs: <span class="mono">{{ (release.source_run_ids || []).join(', ') || '—' }}</span>
            </p>
            <p class="release-hash">
              Entries SHA-256 <span class="mono" :title="release.entries_sha256">{{ shortSha(release.entries_sha256) }}</span>
              · Manifest <span class="mono" :title="release.manifest_sha256">{{ shortSha(release.manifest_sha256) }}</span>
            </p>

            <div class="release-downloads">
              <a class="btn btn-soft download-btn" :href="fileUrl(release.id, 'entries')" download>
                <PhFileCsv :size="13" weight="bold" aria-hidden="true" />
                Entries TSV
              </a>
              <a class="btn btn-soft download-btn" :href="fileUrl(release.id, 'rt-model')" download>
                <PhFileCsv :size="13" weight="bold" aria-hidden="true" />
                RT model TSV
              </a>
              <a class="btn btn-soft download-btn" :href="fileUrl(release.id, 'manifest')" download>
                <PhFileCsv :size="13" weight="bold" aria-hidden="true" />
                Manifest JSON
              </a>
            </div>
            <p v-if="!release.rt_model_entries" class="release-no-rt">
              No RT model rows in this version: every entry has fewer than the configured number of independent runs
              (or lacks observed RT). The RT model TSV still contains its header.
            </p>
          </article>
        </div>
      </article>
    </div>
  </section>
</template>

<style scoped>
.library-release {
  margin-top: 18px;
  padding: 16px;
  border: 1px solid var(--line);
  border-radius: 10px;
  background: var(--surface);
}

.release-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
}

.release-kicker {
  color: var(--teal-deep);
  font-family: var(--font-mono);
  font-size: 9.5px;
  font-weight: 600;
  letter-spacing: 0.06em;
  text-transform: uppercase;
}

.release-head h2 {
  margin-top: 2px;
  color: var(--ink-strong);
  font-size: 15px;
  font-weight: 650;
  letter-spacing: -0.015em;
}

.release-head p:last-child {
  max-width: 96ch;
  margin-top: 3px;
  color: var(--muted);
  font-size: 11px;
  line-height: 1.5;
}

.release-head .btn {
  flex: none;
  min-height: 30px;
  font-size: 10.5px;
}

.release-error,
.release-notice {
  display: flex;
  align-items: flex-start;
  gap: 6px;
  margin-top: 10px;
  padding: 7px 9px;
  border-radius: 7px;
  font-size: 11px;
  line-height: 1.45;
}

.release-error {
  border: 1px solid #fecaca;
  background: var(--danger-soft);
  color: var(--danger);
}

.release-notice {
  border: 1px solid #bbf7d0;
  background: var(--success-soft);
  color: var(--success);
}

.release-grid {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 1.08fr);
  gap: 12px;
  margin-top: 12px;
}

.release-panel {
  min-width: 0;
  padding: 12px;
  border: 1px solid var(--line);
  border-radius: 9px;
  background: var(--surface-muted);
}

.panel-title-row {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 10px;
}

.panel-title-row h3 {
  color: var(--ink-strong);
  font-size: 12.5px;
  font-weight: 650;
  letter-spacing: -0.01em;
}

.panel-title-row p {
  margin-top: 2px;
  color: var(--faint);
  font-size: 10.5px;
  line-height: 1.45;
}

.panel-title-row > svg {
  flex: none;
  margin-top: 1px;
  color: var(--color-secondary);
}

.release-empty {
  margin-top: 10px;
  padding: 14px 10px;
  border: 1px dashed var(--line-strong);
  border-radius: 8px;
  background: var(--surface);
  color: var(--muted);
  font-size: 11px;
  line-height: 1.5;
  text-align: center;
}

.release-empty strong {
  display: block;
  margin-bottom: 2px;
  color: var(--ink-soft);
}

.source-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-top: 10px;
}

.tiny-btn {
  min-height: 24px;
  padding: 0 8px;
  font-size: 9.5px;
}

.source-list {
  display: flex;
  flex-direction: column;
  gap: 6px;
  max-height: 190px;
  margin-top: 6px;
  overflow: auto;
}

.source-row {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 7px 8px;
  border: 1px solid var(--line);
  border-radius: 7px;
  background: var(--surface);
  cursor: pointer;
}

.source-row input[type='checkbox'] {
  flex: none;
  width: 14px;
  height: 14px;
  accent-color: var(--color-secondary);
}

.source-main {
  display: flex;
  flex: 1;
  flex-direction: column;
  gap: 1px;
  min-width: 0;
}

.source-main strong {
  overflow: hidden;
  color: var(--ink-strong);
  font-size: 10.5px;
  font-weight: 600;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.source-run {
  overflow: hidden;
  color: var(--muted);
  font-size: 9.5px;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.source-meta {
  display: flex;
  flex: none;
  flex-direction: column;
  align-items: flex-end;
  gap: 2px;
  color: var(--muted);
  font-size: 9px;
}

.release-form {
  margin-top: 10px;
}

.release-fields {
  display: grid;
  grid-template-columns: minmax(0, 1.4fr) minmax(0, 0.8fr) minmax(0, 0.9fr) minmax(0, 0.8fr);
  gap: 8px;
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

.field-label em {
  color: var(--faint);
  font-style: normal;
  font-weight: 400;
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

.publish-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  margin-top: 10px;
}

.publish-summary {
  color: var(--muted);
  font-size: 10.5px;
}

.publish-summary strong {
  color: var(--ink-strong);
}

.publish-row .btn {
  min-height: 31px;
  font-size: 10.5px;
}

.release-hint {
  margin-top: 9px;
  color: var(--faint);
  font-size: 10px;
  line-height: 1.5;
}

.release-list {
  display: flex;
  flex-direction: column;
  gap: 8px;
  max-height: 440px;
  margin-top: 10px;
  overflow: auto;
}

.release-card {
  padding: 9px;
  border: 1px solid var(--line);
  border-radius: 8px;
  background: var(--surface);
}

.release-title {
  display: flex;
  align-items: flex-start;
  gap: 7px;
  min-width: 0;
}

.version-badge {
  flex: none;
  padding: 2px 7px;
  border-radius: 6px;
  background: var(--ink-strong);
  color: #ffffff;
  font-family: var(--font-mono);
  font-size: 10px;
  font-weight: 600;
  line-height: 1.4;
}

.release-title > div {
  display: flex;
  flex-direction: column;
  gap: 1px;
  min-width: 0;
}

.release-title strong {
  color: var(--ink-strong);
  font-size: 11px;
  font-weight: 600;
}

.release-meta {
  overflow: hidden;
  color: var(--muted);
  font-size: 9px;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.release-counts {
  display: flex;
  flex-wrap: wrap;
  gap: 5px;
  margin-top: 8px;
}

.count-chip {
  padding: 2px 6px;
  border: 1px solid var(--line);
  border-radius: 999px;
  background: var(--surface-muted);
  color: var(--ink-soft);
  font-size: 9.5px;
  white-space: nowrap;
}

.count-chip strong {
  font-family: var(--font-mono);
  font-weight: 600;
}

.count-chip.is-muted {
  color: var(--faint);
}

.release-runs,
.release-hash {
  margin-top: 5px;
  color: var(--muted);
  font-size: 9.5px;
  line-height: 1.45;
  overflow-wrap: anywhere;
}

.release-downloads {
  display: flex;
  flex-wrap: wrap;
  gap: 5px;
  margin-top: 8px;
}

.download-btn {
  min-height: 27px;
  padding: 0 8px;
  font-size: 10px;
  text-decoration: none;
}

.release-no-rt {
  margin-top: 6px;
  color: var(--faint);
  font-size: 9.5px;
  line-height: 1.45;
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

.state-pill.tone-ok {
  background: var(--success-soft);
  color: var(--success);
}

.state-pill.tone-muted {
  background: var(--surface-sunken);
  color: var(--muted);
}

.spin {
  animation: release-spin 0.9s linear infinite;
}

@keyframes release-spin {
  to {
    transform: rotate(360deg);
  }
}

@media (max-width: 1100px) {
  .release-grid {
    grid-template-columns: minmax(0, 1fr);
  }

  .release-fields {
    grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
  }
}

@media (max-width: 620px) {
  .release-head {
    flex-direction: column;
  }

  .release-fields {
    grid-template-columns: minmax(0, 1fr);
  }

  .publish-row {
    align-items: stretch;
    flex-direction: column;
  }

  .source-row {
    align-items: flex-start;
    flex-wrap: wrap;
  }

  .source-meta {
    align-items: flex-start;
    flex-basis: 100%;
    flex-direction: row;
    padding-left: 22px;
  }
}
</style>
