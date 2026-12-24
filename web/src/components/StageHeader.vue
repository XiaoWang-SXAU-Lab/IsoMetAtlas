<script setup>
import { computed } from 'vue'
import {
  PhArrowClockwise,
  PhCheckCircle,
  PhClock,
  PhPencilSimple,
  PhSpinnerGap,
  PhWarningCircle,
} from '@phosphor-icons/vue'
import { activeStepMeta, isDirty, isStale, staleReason, workspace } from '../store/workspace'
import { STEPS, stepIndex } from '../data/steps'

const step = computed(() => activeStepMeta())
const index = computed(() => stepIndex(step.value.id))

const status = computed(() => {
  if (workspace.running?.id === step.value.id) return 'running'
  if (!workspace.completed[step.value.id]) {
    return step.value.id === 'project' && !workspace.samples.length ? 'waiting' : 'ready'
  }
  if (isStale(step.value.id)) return 'stale'
  if (isDirty(step.value.id)) return 'modified'
  return 'complete'
})

const statusLabel = computed(
  () =>
    ({
      running: 'Running',
      waiting: 'Waiting for data',
      ready: 'Ready to run',
      stale: 'Needs refresh',
      modified: 'Modified',
      complete: 'Complete',
    })[status.value],
)

const statusIcon = computed(
  () =>
    ({
      running: PhSpinnerGap,
      waiting: PhClock,
      ready: PhClock,
      stale: PhWarningCircle,
      modified: PhPencilSimple,
      complete: PhCheckCircle,
    })[status.value],
)

const notice = computed(() => {
  if (status.value === 'stale') return staleReason(step.value.id)
  if (status.value === 'modified') return 'Parameters changed since the last run. Re-run this step from the sidebar to apply them.'
  return ''
})
</script>

<template>
  <header class="stage-header">
    <div class="stage-copy">
      <div class="stage-meta-line">
        <span class="step-counter">
          <span class="counter-dot"></span>
          Step {{ step.number }} of {{ String(STEPS.length).padStart(2, '0') }}
        </span>
        <span class="meta-divider" aria-hidden="true"></span>
        <span class="stage-kicker">{{ step.kicker }}</span>
      </div>
      <h1>{{ step.title }}</h1>
      <p class="stage-description">{{ step.description }}</p>
    </div>
    <div class="stage-status">
      <span class="status-pill" :class="'is-' + status">
        <component :is="statusIcon" :size="14" :weight="status === 'complete' ? 'fill' : 'bold'" aria-hidden="true" />
        {{ statusLabel }}
      </span>
      <span class="run-time">
        <PhClock :size="13" aria-hidden="true" />
        {{ workspace.runAt[step.id] || 'Not run yet' }}
      </span>
    </div>
    <div v-if="notice" class="stage-notice" role="status">
      <PhWarningCircle :size="16" weight="fill" aria-hidden="true" />
      <span>{{ notice }}</span>
    </div>
  </header>
</template>

<style scoped>
.stage-header {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  align-items: start;
  gap: 10px 24px;
  padding: 2px 2px 0;
}

.stage-copy {
  min-width: 0;
}

.stage-meta-line {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px;
  margin-bottom: 7px;
  color: var(--muted);
  font-size: 10.5px;
  font-weight: 700;
  letter-spacing: 0.08em;
  text-transform: uppercase;
}

.step-counter {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  color: var(--teal-deep);
}

.counter-dot {
  width: 6px;
  height: 6px;
  border-radius: 99px;
  background: var(--orange);
  box-shadow: 0 0 0 3px rgba(217, 119, 6, 0.14);
}

.meta-divider {
  width: 1px;
  height: 10px;
  background: var(--line-strong);
}

.stage-kicker {
  color: var(--muted);
  font-weight: 620;
  letter-spacing: 0.06em;
}

h1 {
  margin: 0;
  max-width: 760px;
  color: var(--ink-strong);
  font-size: clamp(28px, 2.5vw, 36px);
  font-weight: 690;
  letter-spacing: -0.04em;
  line-height: 1.12;
}

.stage-description {
  max-width: 760px;
  margin-top: 9px;
  color: var(--muted);
  font-size: 12.5px;
  line-height: 1.62;
}

.stage-status {
  display: flex;
  flex-direction: column;
  align-items: flex-end;
  gap: 7px;
  padding-top: 3px;
}

.status-pill {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  border: 1px solid transparent;
  border-radius: var(--radius-pill);
  padding: 5px 10px;
  font-size: 10.5px;
  font-weight: 720;
  letter-spacing: 0.01em;
  white-space: nowrap;
}

.status-pill.is-complete {
  border-color: rgba(4, 120, 87, 0.15);
  background: var(--success-soft);
  color: var(--success);
}

.status-pill.is-running {
  border-color: rgba(37, 99, 235, 0.2);
  background: var(--teal-soft);
  color: var(--teal-deep);
}

.status-pill.is-running svg {
  animation: spin 0.9s linear infinite;
}

.status-pill.is-ready,
.status-pill.is-waiting {
  border-color: var(--line);
  background: var(--surface);
  color: var(--ink-soft);
}

.status-pill.is-stale,
.status-pill.is-modified {
  border-color: rgba(180, 83, 9, 0.18);
  background: var(--warning-soft);
  color: var(--warning);
}

.run-time {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  color: var(--faint);
  font-family: var(--font-mono);
  font-size: 9.5px;
  white-space: nowrap;
}

.stage-notice {
  grid-column: 1 / -1;
  display: flex;
  align-items: flex-start;
  gap: 8px;
  border: 1px solid rgba(180, 83, 9, 0.18);
  border-radius: 11px;
  background: rgba(254, 243, 199, 0.72);
  padding: 8px 11px;
  color: #b45309;
  font-size: 11.5px;
  line-height: 1.5;
}

.stage-notice svg {
  flex: none;
  margin-top: 1px;
  color: var(--warning);
}

@keyframes spin {
  to {
    transform: rotate(360deg);
  }
}

@media (max-width: 760px) {
  .stage-header {
    grid-template-columns: 1fr;
  }

  .stage-status {
    flex-direction: row;
    align-items: center;
    flex-wrap: wrap;
    padding-top: 0;
  }

  h1 {
    font-size: 27px;
  }
}
</style>
