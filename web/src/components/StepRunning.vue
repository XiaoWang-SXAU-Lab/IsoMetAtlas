<script setup>
import { computed } from 'vue'
import { PhCheck, PhSpinnerGap } from '@phosphor-icons/vue'
import { activeStepMeta, workspace } from '../store/workspace'
import { stepIndex } from '../data/steps'

const step = computed(() => activeStepMeta())
const running = computed(() => workspace.running || { percent: 0, phaseIndex: 0, phase: '' })
const phases = computed(() => step.value.phases || [])

function phaseState(index) {
  if (index < running.value.phaseIndex) return 'done'
  if (index === running.value.phaseIndex) return 'active'
  return 'upcoming'
}
</script>

<template>
  <section class="run-panel surface-card" aria-live="polite" aria-busy="true">
    <div class="run-top">
      <div class="run-orb" :style="{ '--progress': running.percent + '%' }" aria-hidden="true">
        <div class="run-orb-inner">
          <span class="run-percent">{{ running.percent }}<small>%</small></span>
        </div>
      </div>
      <div class="run-copy">
        <p class="run-eyebrow"><span class="run-ping"></span> Loading stored real evidence</p>
        <h2>{{ step.actioning }}…</h2>
        <p class="run-phase">{{ running.phase || step.kicker }}</p>
        <div class="run-bar" role="progressbar" :aria-valuenow="running.percent" aria-valuemin="0" aria-valuemax="100" :aria-label="`${step.nav} progress`">
          <span :style="{ width: running.percent + '%' }"></span>
        </div>
        <div class="run-foot">
          <span>Step {{ step.number }} · {{ step.nav }}</span>
          <span class="mono">{{ running.percent }} / 100</span>
        </div>
      </div>
    </div>

    <ol class="run-phases">
      <li v-for="(phase, index) in phases" :key="phase" class="run-phase-item" :class="phaseState(index)">
        <span class="phase-mark" aria-hidden="true">
          <PhCheck v-if="phaseState(index) === 'done'" :size="12" weight="bold" />
          <PhSpinnerGap v-else-if="phaseState(index) === 'active'" :size="13" weight="bold" />
          <span v-else class="phase-number">{{ index + 1 }}</span>
        </span>
        <span class="phase-label">{{ phase }}</span>
      </li>
    </ol>

    <p class="run-note">
      This front-end preview replays the stored real reference evidence (4-run legacy export). The real charts and tables replace this panel as soon as the step finishes loading.
    </p>
  </section>
</template>

<style scoped>
.run-panel {
  padding: 28px 30px 24px;
  overflow: hidden;
  background-image: radial-gradient(rgba(15, 27, 51, 0.055) 0.7px, transparent 0.8px), linear-gradient(180deg, #ffffff, #f8fafc);
  background-size: 22px 22px, 100% 100%;
}

.run-top {
  display: flex;
  align-items: center;
  gap: 28px;
}

.run-orb {
  --progress: 0%;
  position: relative;
  flex: none;
  width: 128px;
  height: 128px;
  border-radius: 50%;
  background: conic-gradient(var(--teal) 0 var(--progress), #f1f5f9 var(--progress) 100%);
  padding: 8px;
  box-shadow: 0 18px 36px -24px rgba(37, 99, 235, 0.45);
}

.run-orb::after {
  content: '';
  position: absolute;
  inset: -9px;
  border: 1px dashed var(--line-strong);
  border-radius: 50%;
  animation: slow-spin 28s linear infinite;
}

.run-orb-inner {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 100%;
  height: 100%;
  border-radius: 50%;
  background: var(--surface);
  box-shadow: inset 0 0 0 1px rgba(15, 27, 51, 0.05);
}

.run-percent {
  color: var(--ink-strong);
  font-family: var(--font-mono);
  font-size: 26px;
  font-weight: 600;
  letter-spacing: -0.05em;
  font-variant-numeric: tabular-nums;
}

.run-percent small {
  margin-left: 1px;
  color: var(--muted);
  font-size: 11px;
  font-weight: 500;
}

.run-copy {
  flex: 1;
  min-width: 0;
}

.run-eyebrow {
  display: flex;
  align-items: center;
  gap: 7px;
  color: var(--teal-deep);
  font-size: 10px;
  font-weight: 740;
  letter-spacing: 0.1em;
  text-transform: uppercase;
}

.run-ping {
  position: relative;
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: var(--teal);
}

.run-ping::after {
  content: '';
  position: absolute;
  inset: -3px;
  border: 1px solid rgba(37, 99, 235, 0.4);
  border-radius: 50%;
  animation: ping 1.6s ease-out infinite;
}

.run-copy h2 {
  margin-top: 7px;
  color: var(--ink-strong);
  font-size: 25px;
  font-weight: 680;
  letter-spacing: -0.035em;
  line-height: 1.2;
}

.run-phase {
  margin-top: 6px;
  color: var(--muted);
  font-size: 12.5px;
}

.run-bar {
  height: 6px;
  margin-top: 15px;
  overflow: hidden;
  border-radius: 99px;
  background: #f1f5f9;
}

.run-bar span {
  display: block;
  height: 100%;
  border-radius: inherit;
  background: linear-gradient(90deg, var(--teal), var(--teal-bright));
  box-shadow: 0 0 16px rgba(96, 165, 250, 0.35);
  transition: width 140ms linear;
}

.run-foot {
  display: flex;
  justify-content: space-between;
  gap: 12px;
  margin-top: 7px;
  color: var(--faint);
  font-size: 9.5px;
}

.run-phases {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 10px;
  margin-top: 26px;
  padding-top: 20px;
  border-top: 1px solid var(--line);
}

.run-phase-item {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  color: var(--faint);
  font-size: 10.5px;
  line-height: 1.45;
}

.phase-mark {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex: none;
  width: 20px;
  height: 20px;
  border: 1px solid var(--line);
  border-radius: 50%;
  background: var(--surface);
  color: var(--faint);
}

.phase-number {
  font-family: var(--font-mono);
  font-size: 8.5px;
}

.run-phase-item.done {
  color: var(--ink-soft);
}

.run-phase-item.done .phase-mark {
  border-color: var(--teal-soft);
  background: var(--teal-wash);
  color: var(--teal-deep);
}

.run-phase-item.active {
  color: var(--ink);
  font-weight: 650;
}

.run-phase-item.active .phase-mark {
  border-color: rgba(37, 99, 235, 0.3);
  background: var(--teal-soft);
  color: var(--teal-deep);
}

.run-phase-item.active .phase-mark svg {
  animation: spin 0.9s linear infinite;
}

.run-note {
  margin-top: 19px;
  color: var(--faint);
  font-size: 10px;
  line-height: 1.6;
}

@keyframes slow-spin {
  to {
    transform: rotate(360deg);
  }
}

@keyframes spin {
  to {
    transform: rotate(360deg);
  }
}

@keyframes ping {
  0% {
    transform: scale(0.8);
    opacity: 0.8;
  }
  100% {
    transform: scale(2.2);
    opacity: 0;
  }
}

@media (prefers-reduced-motion: reduce) {
  .run-orb::after,
  .run-ping::after,
  .run-phase-item.active .phase-mark svg {
    animation: none;
  }
}

@media (max-width: 760px) {
  .run-panel {
    padding: 20px 18px;
  }

  .run-top {
    flex-direction: column;
    align-items: flex-start;
    gap: 18px;
  }

  .run-orb {
    width: 96px;
    height: 96px;
  }

  .run-percent {
    font-size: 20px;
  }

  .run-phases {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}
</style>
