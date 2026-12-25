<script setup>
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { PhSpinnerGap } from '@phosphor-icons/vue'

const props = defineProps({
  step: { type: Object, default: null },
})

const now = ref(Date.now())
let baseElapsed = 0
let baseAt = Date.now()
let timer = null

watch(
  () => [props.step?.step_key, props.step?.progress?.elapsed_seconds],
  () => {
    baseElapsed = Number(props.step?.progress?.elapsed_seconds || 0)
    baseAt = Date.now()
    now.value = baseAt
  },
  { immediate: true },
)

onMounted(() => {
  timer = setInterval(() => {
    now.value = Date.now()
  }, 100)
})

onBeforeUnmount(() => {
  if (timer) clearInterval(timer)
})

const progress = computed(() => props.step?.progress || {
  percent: 1,
  indeterminate: true,
  stage: '',
  label: 'Starting step',
  detail: 'Preparing background job',
  elapsed_seconds: 0,
})
const elapsed = computed(() => {
  const seconds = Math.max(baseElapsed + (now.value - baseAt) / 1000, 0)
  if (seconds < 60) return `${seconds.toFixed(1)} s`
  const minutes = Math.floor(seconds / 60)
  const rest = Math.floor(seconds % 60)
  return `${minutes}m ${String(rest).padStart(2, '0')}s`
})
const stageLabel = computed(() => {
  const stages = {
    feature_detection: 'Feature detection',
    consensus: 'Consensus',
    association: 'Association',
    isotope_pairing: 'Isotope pairing',
    ms2_mirror: 'MS2 mirror',
    network: 'Network',
    annotation: 'Library matching',
    qc_assessment: 'QC assessment',
    finalizing: 'Finalizing',
  }
  return stages[progress.value.stage] || String(progress.value.stage || '').replace(/_/g, ' ')
})
const percentText = computed(() => (progress.value.indeterminate ? 'Working…' : `${progress.value.percent ?? 1}%`))
const unitsText = computed(() => {
  if (!progress.value.total_units) return ''
  return `${progress.value.completed_units || 0} / ${progress.value.total_units} units`
})
</script>

<template>
  <section
    v-if="step"
    class="wb-progress"
    :class="{ 'is-indeterminate': progress.indeterminate }"
    role="status"
    aria-live="polite"
    :aria-label="`Step ${step.position} running: ${progress.label}`"
  >
    <div class="prog-head">
      <div class="prog-title">
        <span class="prog-spinner" aria-hidden="true"><PhSpinnerGap :size="16" weight="bold" /></span>
        <div>
          <p class="prog-kicker">Step {{ step.position }} of 7 · running live</p>
          <strong>{{ progress.label }}</strong>
        </div>
        <span v-if="stageLabel" class="prog-stage">{{ stageLabel }}</span>
      </div>
      <div class="prog-numbers">
        <strong>{{ percentText }}</strong>
        <span>{{ elapsed }}</span>
      </div>
    </div>
    <div class="prog-track" :class="{ 'is-indeterminate': progress.indeterminate }">
      <span class="prog-fill" :style="{ width: progress.indeterminate ? '36%' : `${progress.percent ?? 1}%` }"></span>
    </div>
    <div class="prog-meta">
      <span>{{ progress.detail || 'Running the approved step job' }}</span>
      <span class="prog-meta-right">
        <span v-if="unitsText">{{ unitsText }}</span>
        <span v-if="progress.active_job_kind" class="mono">{{ progress.active_job_kind }}</span>
      </span>
    </div>
  </section>
</template>

<style scoped>
.wb-progress { display: flex; flex-direction: column; gap: 8px; padding: 12px 14px; border: 1px solid #bfdbfe; border-radius: 11px; background: linear-gradient(180deg, #f8fbff 0%, #eff6ff 100%); box-shadow: 0 8px 24px -20px rgba(30, 64, 175, 0.5); }
.prog-head { display: flex; align-items: flex-start; justify-content: space-between; gap: 12px; }
.prog-title { display: flex; align-items: flex-start; gap: 9px; min-width: 0; }
.prog-spinner { display: inline-flex; align-items: center; justify-content: center; flex: none; width: 28px; height: 28px; border-radius: 8px; background: #dbeafe; color: var(--color-primary); }
.prog-spinner svg { animation: prog-spin 1.05s linear infinite; }
.prog-kicker { color: var(--teal-deep); font-family: var(--font-mono); font-size: 8.5px; font-weight: 650; letter-spacing: 0.07em; text-transform: uppercase; }
.prog-title strong { display: block; margin-top: 1px; color: var(--ink-strong); font-size: 13px; font-weight: 680; letter-spacing: -0.015em; line-height: 1.35; }
.prog-stage { flex: none; align-self: center; margin-left: 4px; padding: 2px 7px; border: 1px solid rgba(37, 99, 235, 0.18); border-radius: 999px; background: #fff; color: var(--color-primary); font-family: var(--font-mono); font-size: 8.5px; font-weight: 600; white-space: nowrap; }
.prog-numbers { display: flex; flex-direction: column; align-items: flex-end; flex: none; line-height: 1.2; }
.prog-numbers strong { color: var(--color-primary); font-family: var(--font-mono); font-size: 18px; font-weight: 650; letter-spacing: -0.03em; }
.prog-numbers span { color: var(--muted); font-family: var(--font-mono); font-size: 9px; }
.prog-track { position: relative; height: 10px; overflow: hidden; border: 1px solid #bfdbfe; border-radius: 999px; background: #dbeafe; }
.prog-fill { position: relative; display: block; height: 100%; border-radius: inherit; background: linear-gradient(90deg, #1e40af 0%, #2563eb 55%, #60a5fa 100%); transition: width 650ms cubic-bezier(0.22, 1, 0.36, 1); will-change: width; }
.prog-fill::after { content: ''; position: absolute; inset: 0; border-radius: inherit; background: repeating-linear-gradient(115deg, rgba(255, 255, 255, 0.3) 0 9px, rgba(255, 255, 255, 0) 9px 18px); background-size: 24px 100%; animation: prog-stripes 0.85s linear infinite; }
.prog-track.is-indeterminate .prog-fill { animation: prog-slide 1.35s ease-in-out infinite; transition: none; }
.prog-meta { display: flex; align-items: center; justify-content: space-between; gap: 8px 12px; flex-wrap: wrap; color: var(--ink-soft); font-size: 10px; line-height: 1.45; }
.prog-meta-right { display: inline-flex; align-items: center; gap: 8px; color: var(--muted); font-size: 9.5px; }
.prog-meta-right .mono { font-family: var(--font-mono); font-size: 8.5px; }
@keyframes prog-spin { to { transform: rotate(360deg); } }
@keyframes prog-stripes { from { background-position: 0 0; } to { background-position: 24px 0; } }
@keyframes prog-slide { 0% { transform: translateX(-110%); } 100% { transform: translateX(310%); } }
@media (prefers-reduced-motion: reduce) {
  .prog-spinner svg, .prog-fill, .prog-fill::after { animation: none !important; }
}
@media (max-width: 620px) {
  .prog-head { flex-wrap: wrap; }
  .prog-numbers { flex-direction: row; align-items: baseline; gap: 6px; }
  .prog-title { flex-wrap: wrap; }
}
</style>
