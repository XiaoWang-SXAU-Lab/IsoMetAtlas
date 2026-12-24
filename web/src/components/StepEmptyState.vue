<script setup>
import { computed } from 'vue'
import {
  PhArrowLeft,
  PhCheckCircle,
  PhClock,
  PhFolderOpen,
  PhShieldCheck,
  PhSlidersHorizontal,
  PhSparkle,
} from '@phosphor-icons/vue'
import { activeStepMeta, loadReferenceDataset, previousStepId, workspace } from '../store/workspace'
import { getStep } from '../data/steps'

const step = computed(() => activeStepMeta())
const awaitsFiles = computed(() => step.value.id === 'project' && workspace.samples.length === 0)
const needsValidation = computed(() => step.value.id === 'project' && workspace.samples.length > 0)
const prev = computed(() => (previousStepId() ? getStep(previousStepId()) : null))
const prevDone = computed(() => (previousStepId() ? Boolean(workspace.completed[previousStepId()]) : true))

const outputPreview = computed(
  () =>
    ({
      project: ['Raw validation report', 'Sample design chart', 'Sample manifest table'],
      peak: ['Tuning profile sensitivity', 'Feature landscape · RT × m/z', 'Top detected features'],
      qc: ['Sample correlation matrix', 'Detection completeness', 'Sample QC summary'],
      pairing: ['Selected-pair EIC', 'Apex MS1 spectra', 'Candidate pairs'],
      network: ['Focus cluster graph', 'Mock EIC overlay', 'A/B MS1 relation spectra'],
      annotation: ['Observed vs library MS2 mirror', 'Library contribution', 'Annotation candidates'],
      pathway: ['KEGG-gmx pathway enrichment', 'Pathway functional categories', 'Category → pathway flows'],
    })[step.value.id] || [],
)
</script>

<template>
  <section class="empty-panel surface-card">
    <div class="empty-art" aria-hidden="true">
      <div class="art-orbit art-orbit-1"></div>
      <div class="art-orbit art-orbit-2"></div>
      <div class="art-icon">
        <component :is="awaitsFiles ? PhFolderOpen : needsValidation ? PhShieldCheck : PhSparkle" :size="30" weight="duotone" />
      </div>
      <span class="art-dot art-dot-1"></span>
      <span class="art-dot art-dot-2"></span>
      <span class="art-dot art-dot-3"></span>
    </div>

    <p class="empty-eyebrow">{{ awaitsFiles ? 'Inputs first' : needsValidation ? 'Ready to validate' : 'Step ready' }}</p>
    <h2>{{ awaitsFiles ? 'Your results canvas is ready for data' : needsValidation ? 'Validate your inputs to unlock results' : `Run ${step.nav.toLowerCase()} to populate this stage` }}</h2>
    <p class="empty-copy">
      <template v-if="awaitsFiles">
        Add centroided mzML files and a sample sheet in <strong>Data input</strong>, or load the real 4-run reference dataset. Validation checks run before this workspace opens the peak-picking step.
      </template>
      <template v-else-if="needsValidation">
        {{ workspace.samples.length }} mzML run{{ workspace.samples.length === 1 ? '' : 's' }} and the sample metadata are loaded. Press <strong>{{ step.action }}</strong> in the sidebar to check roles, metadata and acquisition coverage; the validation report, charts and sample manifest will appear here.
      </template>
      <template v-else>
        Review the real inputs and stored parameters in the sidebar, then press <strong>{{ step.action }}</strong>. The stored real evidence appears here as interactive charts and fixed-height tables.
      </template>
    </p>

    <div v-if="awaitsFiles" class="empty-actions">
      <button class="btn btn-soft empty-demo-btn" type="button" @click="loadReferenceDataset">
        <PhSparkle :size="14" weight="fill" aria-hidden="true" />
        Load the real 4-run reference dataset
      </button>
      <span class="empty-actions-note">Real legacy evidence export · local inputs can be added in Data input.</span>
    </div>

    <div class="empty-hints">
      <div class="empty-hint">
        <PhArrowLeft :size="15" weight="bold" aria-hidden="true" />
        <span>Configuration lives in the sidebar</span>
      </div>
      <div v-if="prev" class="empty-hint">
        <component :is="prevDone ? PhCheckCircle : PhClock" :size="15" :weight="prevDone ? 'fill' : 'bold'" :class="{ ok: prevDone }" aria-hidden="true" />
        <span>{{ prev.nav }} {{ prevDone ? 'complete' : 'pending' }}</span>
      </div>
      <div class="empty-hint">
        <PhSlidersHorizontal :size="15" weight="bold" aria-hidden="true" />
        <span>Every run is recorded step by step</span>
      </div>
    </div>

    <div v-if="outputPreview.length" class="empty-preview">
      <span class="preview-label">You will unlock</span>
      <ul>
        <li v-for="item in outputPreview" :key="item">{{ item }}</li>
      </ul>
    </div>
  </section>
</template>

<style scoped>
.empty-panel {
  position: relative;
  display: flex;
  flex-direction: column;
  align-items: center;
  min-height: 430px;
  padding: 50px 28px 40px;
  overflow: hidden;
  text-align: center;
  background-image:
    radial-gradient(rgba(15, 27, 51, 0.06) 0.7px, transparent 0.8px),
    linear-gradient(180deg, rgba(255, 255, 255, 0.85), var(--surface));
  background-size: 21px 21px, 100% 100%;
}

.empty-art {
  position: relative;
  width: 128px;
  height: 128px;
  margin-bottom: 20px;
  display: flex;
  align-items: center;
  justify-content: center;
}

.art-orbit {
  position: absolute;
  border: 1px solid var(--line-strong);
  border-radius: 50%;
}

.art-orbit-1 {
  inset: 8px;
  border-style: dashed;
  animation: orbit 40s linear infinite;
}

.art-orbit-2 {
  inset: 25px;
  border-color: rgba(37, 99, 235, 0.24);
}

.art-icon {
  position: relative;
  z-index: 1;
  display: flex;
  align-items: center;
  justify-content: center;
  width: 62px;
  height: 62px;
  border: 1px solid rgba(37, 99, 235, 0.25);
  border-radius: 14px;
  background: linear-gradient(145deg, #f8fafc, var(--teal-soft));
  box-shadow: 0 18px 34px -18px rgba(37, 99, 235, 0.45);
  color: var(--teal-deep);
}

.art-dot {
  position: absolute;
  border-radius: 50%;
}

.art-dot-1 {
  top: 13px;
  right: 24px;
  width: 8px;
  height: 8px;
  background: var(--orange);
}

.art-dot-2 {
  left: 11px;
  bottom: 31px;
  width: 6px;
  height: 6px;
  background: var(--teal);
}

.art-dot-3 {
  right: 13px;
  bottom: 25px;
  width: 4px;
  height: 4px;
  background: var(--gold);
}

.empty-eyebrow {
  color: var(--teal-deep);
  font-size: 10px;
  font-weight: 760;
  letter-spacing: 0.12em;
  text-transform: uppercase;
}

h2 {
  max-width: 510px;
  margin-top: 7px;
  color: var(--ink-strong);
  font-size: 22px;
  font-weight: 680;
  letter-spacing: -0.035em;
  line-height: 1.25;
}

.empty-copy {
  max-width: 540px;
  margin-top: 10px;
  color: var(--muted);
  font-size: 12.5px;
  line-height: 1.65;
}

.empty-copy strong {
  color: var(--ink-soft);
  font-weight: 680;
}

.empty-actions {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 7px;
  margin-top: 19px;
}

.empty-demo-btn {
  min-height: 38px;
  padding: 0 15px;
  border-color: rgba(37, 99, 235, 0.3);
  background: var(--teal-wash);
  color: var(--teal-deep);
}

.empty-demo-btn svg {
  color: var(--gold);
}

.empty-demo-btn:hover {
  background: var(--teal-soft);
  border-color: rgba(37, 99, 235, 0.45);
}

.empty-actions-note {
  color: var(--faint);
  font-size: 9.5px;
}

.empty-hints {
  display: flex;
  flex-wrap: wrap;
  justify-content: center;
  gap: 8px;
  margin-top: 16px;
}

.empty-hint {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  border: 1px solid var(--line);
  border-radius: var(--radius-pill);
  background: rgba(255, 255, 255, 0.78);
  padding: 5px 9px;
  color: var(--ink-soft);
  font-size: 10px;
  line-height: 1.4;
}

.empty-hint svg {
  color: var(--muted);
}

.empty-hint svg.ok {
  color: var(--success);
}

.empty-preview {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 8px;
  margin-top: 24px;
  padding-top: 17px;
  border-top: 1px solid var(--line);
}

.preview-label {
  color: var(--faint);
  font-size: 9px;
  font-weight: 720;
  letter-spacing: 0.08em;
  text-transform: uppercase;
}

.empty-preview ul {
  display: flex;
  flex-wrap: wrap;
  justify-content: center;
  gap: 6px;
}

.empty-preview li {
  border-radius: 7px;
  background: var(--surface-muted);
  padding: 4px 8px;
  color: var(--ink-soft);
  font-size: 10px;
}

@keyframes orbit {
  to {
    transform: rotate(360deg);
  }
}

@media (prefers-reduced-motion: reduce) {
  .art-orbit-1 {
    animation: none;
  }
}

@media (max-width: 560px) {
  .empty-panel {
    min-height: 360px;
    padding: 34px 18px 28px;
  }

  h2 {
    font-size: 20px;
  }
}
</style>
