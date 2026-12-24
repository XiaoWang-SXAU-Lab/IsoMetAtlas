<script setup>
import { computed, nextTick, ref, watch } from 'vue'
import {
  PhArrowClockwise,
  PhArrowRight,
  PhArrowsLeftRight,
  PhCaretRight,
  PhCheck,
  PhDownloadSimple,
  PhFlask,
  PhFolderOpen,
  PhGraph,
  PhHeartbeat,
  PhList,
  PhLockKey,
  PhPath,
  PhPlay,
  PhSlidersHorizontal,
  PhSpinnerGap,
  PhTreeStructure,
  PhUploadSimple,
  PhWaveform,
  PhX,
} from '@phosphor-icons/vue'
import {
  activeStepMeta,
  exportReviewPack,
  isDirty,
  isStale,
  isUnlocked,
  nextStepId,
  runStep,
  selectStep,
  stepSummary,
  workspace,
} from '../store/workspace'
import { STEPS, getStep, stepIndex } from '../data/steps'
import RealStepConfig from './sidebar/RealStepConfig.vue'

const tab = ref('data')
const configScroll = ref()
const activeId = computed(() => workspace.activeStep)
const step = computed(() => activeStepMeta())
const index = computed(() => stepIndex(activeId.value))
const nextId = computed(() => nextStepId(activeId.value))
const nextMeta = computed(() => (nextId.value ? getStep(nextId.value) : null))
const isRunning = computed(() => workspace.running?.id === activeId.value)
const isComplete = computed(() => Boolean(workspace.completed[activeId.value]))
const dirty = computed(() => isDirty(activeId.value))
const stale = computed(() => isStale(activeId.value))
const completedCount = computed(() => STEPS.filter((entry) => workspace.completed[entry.id]).length)
const canStart = computed(() => !(activeId.value === 'project' && workspace.samples.length === 0))

const configComponent = computed(() => RealStepConfig)

const stepIcons = {
  folder: PhFolderOpen,
  waveform: PhWaveform,
  pulse: PhHeartbeat,
  pair: PhArrowsLeftRight,
  network: PhGraph,
  flask: PhFlask,
  pathway: PhPath,
}

function iconFor(id) {
  return stepIcons[getStep(id).icon] || PhTreeStructure
}

function stateFor(entry) {
  if (workspace.running?.id === entry.id) return 'running'
  if (!isUnlocked(entry.id)) return 'locked'
  if (isDirty(entry.id)) return 'dirty'
  if (workspace.completed[entry.id]) return isStale(entry.id) ? 'stale' : 'done'
  return 'ready'
}

function stateLabel(state) {
  return (
    {
      running: 'Running…',
      locked: 'Locked',
      dirty: 'Modified',
      stale: 'Needs refresh',
      done: stepSummary(activeId.value),
      ready: 'Ready to run',
    }[state] || ''
  )
}

function stepSubline(entry) {
  const state = stateFor(entry)
  if (state === 'running') return 'Loading stored evidence…'
  if (state === 'locked') return 'Complete the previous step'
  if (state === 'dirty') return 'Parameters modified — re-run'
  if (state === 'stale') return 'Upstream changed — re-run'
  if (state === 'done') return entry.summary
  return 'Not loaded yet'
}

const primaryMode = computed(() => {
  if (isRunning.value) return 'running'
  if (!isComplete.value || dirty.value || stale.value) return 'run'
  if (nextId.value) return 'continue'
  return 'export'
})

const primaryLabel = computed(() => {
  if (primaryMode.value === 'running') return step.value.actioning + '…'
  if (primaryMode.value === 'run') {
    if (!isComplete.value) return step.value.action
    if (dirty.value) return 'Apply & re-run step'
    if (stale.value) return 'Refresh results'
  }
  if (primaryMode.value === 'continue' && nextMeta.value) return `Continue to ${nextMeta.value.nav}`
  return 'Export review pack'
})

const primaryIcon = computed(() => {
  if (primaryMode.value === 'running') return PhSpinnerGap
  if (primaryMode.value === 'run') return PhPlay
  if (primaryMode.value === 'continue') return PhArrowRight
  return PhDownloadSimple
})

const primaryDisabled = computed(() => isRunning.value || (primaryMode.value === 'run' && !canStart.value))

const footerHint = computed(() => {
  if (isRunning.value) return workspace.running?.phase || 'Working…'
  if (!canStart.value) return 'Add at least one raw file to validate.'
  if (dirty.value) return 'Changes are applied on the next run.'
  if (stale.value) return 'Upstream results changed since this run.'
  if (!isComplete.value) return 'Charts and tables appear after the run.'
  if (primaryMode.value === 'continue') return `Saved locally · ${completedCount.value} of 7 steps complete`
  return 'Real reference evidence loaded · JSON review pack ready'
})

// Real evidence is stored and read-only; there is nothing to recompute here.
const showRerun = computed(() => false)

async function handlePrimary() {
  if (primaryDisabled.value) return
  if (primaryMode.value === 'run') {
    await runStep(activeId.value)
    return
  }
  if (primaryMode.value === 'continue') {
    selectStep(nextId.value)
    return
  }
  if (primaryMode.value === 'export') exportReviewPack()
}

async function handleRerun() {
  if (isRunning.value) return
  await runStep(activeId.value)
}

function setTab(value) {
  tab.value = value
  if (configScroll.value) configScroll.value.scrollTop = 0
}

watch(
  activeId,
  async (id) => {
    tab.value = id === 'project' ? 'data' : 'params'
    await nextTick()
    if (configScroll.value) configScroll.value.scrollTop = 0
  },
  { immediate: true },
)
</script>

<template>
  <aside class="sidebar" :class="{ 'is-open': workspace.sidebarOpen }" aria-label="Workflow and step configuration">
    <div class="side-brand">
      <div class="brand-lockup">
        <img class="brand-img" src="/isometatlas-icon.png" alt="IsoMetAtlas" width="36" height="36" />
        <div class="brand-copy">
          <strong>IsoMetAtlas</strong>
          <span>Metabolite library workbench</span>
        </div>
      </div>
      <button class="side-close" type="button" aria-label="Close workflow sidebar" @click="workspace.sidebarOpen = false">
        <PhX :size="17" weight="bold" aria-hidden="true" />
      </button>
    </div>

    <section class="side-project" aria-label="Current project">
      <div class="project-kicker">
        <span>Current project</span>
        <span class="project-tag">{{ workspace.datasetSource === 'reference' ? 'Real reference run' : 'Local draft' }}</span>
      </div>
      <div class="project-row">
        <span class="project-glyph" aria-hidden="true"><PhFlask :size="17" weight="duotone" /></span>
        <div class="project-copy">
          <strong>{{ workspace.project.name }}</strong>
          <span>{{ workspace.project.code }} · {{ workspace.samples.length }} samples · {{ workspace.project.polarity }}</span>
        </div>
      </div>
      <div class="project-path mono" :title="workspace.project.path">
        <PhFolderOpen :size="12" aria-hidden="true" />
        <span>{{ workspace.project.path }}</span>
      </div>
    </section>

    <nav class="workflow" aria-label="Analysis workflow">
      <div class="workflow-head">
        <span>Workflow</span>
        <span class="workflow-progress"><b>{{ completedCount }}</b> / {{ STEPS.length }} complete</span>
      </div>
      <ol class="workflow-list">
        <li v-for="entry in STEPS" :key="entry.id">
          <button
            class="workflow-item"
            :class="['is-' + stateFor(entry), { 'is-active': entry.id === activeId }]"
            type="button"
            :disabled="!isUnlocked(entry.id) || Boolean(workspace.running)"
            :aria-current="entry.id === activeId ? 'step' : undefined"
            :title="entry.title"
            @click="selectStep(entry.id)"
          >
            <span class="step-bullet" aria-hidden="true">
              <PhCheck v-if="stateFor(entry) === 'done'" :size="12" weight="bold" />
              <PhLockKey v-else-if="stateFor(entry) === 'locked'" :size="11" weight="bold" />
              <PhSpinnerGap v-else-if="stateFor(entry) === 'running'" :size="13" weight="bold" class="spin" />
              <PhArrowClockwise v-else-if="stateFor(entry) === 'stale' || stateFor(entry) === 'dirty'" :size="12" weight="bold" />
              <span v-else class="bullet-number">{{ entry.number }}</span>
            </span>
            <span class="step-copy">
              <span class="step-title">{{ entry.nav }}</span>
              <span class="step-sub">{{ stepSubline(entry) }}</span>
            </span>
            <PhCaretRight v-if="entry.id === activeId" class="step-active-arrow" :size="12" weight="bold" aria-hidden="true" />
          </button>
        </li>
      </ol>
    </nav>

    <section class="config-panel" aria-label="Step configuration">
      <header class="config-head">
        <div class="config-head-copy">
          <span class="config-kicker"><span>Step {{ step.number }}</span><span class="config-sep">/</span> configure</span>
          <h2>{{ step.nav }}</h2>
        </div>
        <span class="config-icon" aria-hidden="true">
          <component :is="iconFor(step.id)" :size="16" weight="duotone" />
        </span>
      </header>

      <div class="config-tabs" role="tablist" aria-label="Step configuration sections">
        <button
          id="tab-data"
          class="config-tab"
          :class="{ 'is-active': tab === 'data' }"
          type="button"
          role="tab"
          :aria-selected="tab === 'data'"
          aria-controls="config-panel"
          @click="setTab('data')"
        >
          <PhUploadSimple :size="14" weight="bold" aria-hidden="true" />
          Data input
        </button>
        <button
          id="tab-params"
          class="config-tab"
          :class="{ 'is-active': tab === 'params' }"
          type="button"
          role="tab"
          :aria-selected="tab === 'params'"
          aria-controls="config-panel"
          @click="setTab('params')"
        >
          <PhSlidersHorizontal :size="14" weight="bold" aria-hidden="true" />
          Parameters
          <span v-if="dirty" class="tab-dirty" title="Parameters have changed"></span>
        </button>
      </div>

      <div id="config-panel" ref="configScroll" class="config-scroll" role="tabpanel" :aria-labelledby="'tab-' + tab">
        <fieldset class="config-fieldset" :disabled="isRunning">
          <component :is="configComponent" :tab="tab" />
        </fieldset>
      </div>

      <footer class="side-footer">
        <div v-if="isRunning" class="side-run">
          <div class="side-run-copy">
            <span>{{ workspace.running?.phase }}</span>
            <span class="mono">{{ workspace.running?.percent }}%</span>
          </div>
          <div class="sb-progress-mini"><span :style="{ width: (workspace.running?.percent || 0) + '%' }"></span></div>
        </div>
        <button
          class="side-cta"
          :class="'mode-' + primaryMode"
          type="button"
          :disabled="primaryDisabled"
          @click="handlePrimary"
        >
          <component :is="primaryIcon" :size="16" :weight="primaryMode === 'run' ? 'fill' : 'bold'" :class="{ spin: primaryMode === 'running' }" aria-hidden="true" />
          <span>{{ primaryLabel }}</span>
        </button>
        <div class="footer-meta">
          <span class="footer-hint">{{ footerHint }}</span>
          <button v-if="showRerun" class="rerun-link" type="button" @click="handleRerun">
            <PhArrowClockwise :size="12" weight="bold" aria-hidden="true" />
            Re-run step
          </button>
        </div>
      </footer>
    </section>
  </aside>
</template>

<style scoped>
.sidebar {
  position: fixed;
  inset: 0 auto 0 0;
  z-index: 60;
  display: flex;
  flex-direction: column;
  width: var(--sidebar-width);
  height: 100vh;
  overflow: hidden;
  border-right: 1px solid rgba(191, 219, 254, 0.08);
  background-color: var(--navy);
  background-image:
    radial-gradient(circle at 8% -4%, rgba(96, 165, 250, 0.14), transparent 30%),
    radial-gradient(circle at 102% 1%, rgba(217, 119, 6, 0.09), transparent 27%),
    linear-gradient(180deg, #102143 0%, #102143 48%, #0b1730 100%);
  color: var(--side-ink);
  box-shadow: var(--shadow-side);
  transition: transform 280ms var(--ease-out), visibility 280ms;
}

.side-brand {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex: none;
  min-height: 60px;
  padding: 11px 16px 9px;
}

.brand-lockup {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
}

.brand-img {
  flex: none;
  border: 1px solid rgba(191, 219, 254, 0.18);
  border-radius: 10px;
  box-shadow: 0 6px 18px -10px rgba(15, 27, 51, 0.6);
}

.brand-copy {
  display: flex;
  flex-direction: column;
  gap: 1px;
  min-width: 0;
}

.brand-copy strong {
  color: #f8fafc;
  font-size: 17px;
  font-weight: 730;
  letter-spacing: -0.035em;
  line-height: 1.2;
}

.brand-copy span {
  color: var(--side-muted);
  font-size: 8px;
  font-weight: 680;
  letter-spacing: 0.12em;
  text-transform: uppercase;
  white-space: nowrap;
}

.side-close {
  display: none;
  align-items: center;
  justify-content: center;
  flex: none;
  width: 31px;
  height: 31px;
  border: 1px solid var(--side-line);
  border-radius: 9px;
  color: var(--side-soft);
}

.side-project {
  flex: none;
  margin: 0 12px 9px;
  padding: 10px 11px 9px;
  border: 1px solid var(--side-line);
  border-radius: 12px;
  background: linear-gradient(150deg, rgba(255, 255, 255, 0.065), rgba(255, 255, 255, 0.018));
}

.project-kicker {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  color: var(--side-muted);
  font-size: 8.5px;
  font-weight: 720;
  letter-spacing: 0.1em;
  text-transform: uppercase;
}

.project-tag {
  border-radius: 99px;
  padding: 2px 6px;
  background: rgba(96, 165, 250, 0.1);
  color: #93c5fd;
  font-size: 8px;
  letter-spacing: 0.04em;
  text-transform: none;
}

.project-row {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-top: 7px;
}

.project-glyph {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex: none;
  width: 30px;
  height: 30px;
  border: 1px solid rgba(96, 165, 250, 0.24);
  border-radius: 9px;
  background: rgba(96, 165, 250, 0.1);
  color: var(--teal-bright);
}

.project-copy {
  display: flex;
  flex-direction: column;
  gap: 1px;
  min-width: 0;
}

.project-copy strong {
  overflow: hidden;
  color: #f8fafc;
  font-size: 12.5px;
  font-weight: 680;
  letter-spacing: -0.015em;
  line-height: 1.25;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.project-copy span {
  overflow: hidden;
  color: var(--side-muted);
  font-size: 9.5px;
  line-height: 1.35;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.project-path {
  display: flex;
  align-items: center;
  gap: 5px;
  margin-top: 6px;
  color: #3b82f6;
  font-size: 8.8px;
  line-height: 1.35;
  white-space: nowrap;
}

.project-path svg {
  flex: none;
}

.project-path span {
  overflow: hidden;
  text-overflow: ellipsis;
}

/* Workflow ---------------------------------------------------------------- */
.workflow {
  flex: none;
  padding: 0 10px 6px;
}

.workflow-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding: 3px 8px 4px;
  color: var(--side-muted);
  font-size: 8.7px;
  font-weight: 720;
  letter-spacing: 0.11em;
  text-transform: uppercase;
}

.workflow-progress {
  color: #60a5fa;
  font-family: var(--font-mono);
  font-size: 8.5px;
  font-weight: 500;
  letter-spacing: 0;
  text-transform: none;
}

.workflow-progress b {
  color: #93c5fd;
  font-weight: 600;
}

.workflow-list {
  position: relative;
  display: flex;
  flex-direction: column;
  gap: 1px;
}

.workflow-list::before {
  content: '';
  position: absolute;
  top: 20px;
  bottom: 20px;
  left: 21px;
  width: 1px;
  background: linear-gradient(var(--side-line), rgba(191, 219, 254, 0.05));
  pointer-events: none;
}

.workflow-item {
  position: relative;
  z-index: 1;
  display: flex;
  align-items: center;
  gap: 8px;
  width: 100%;
  min-height: 37px;
  border: 1px solid transparent;
  border-radius: 9px;
  padding: 4px 7px;
  text-align: left;
  color: var(--side-soft);
  transition:
    background-color 140ms ease,
    border-color 140ms ease,
    color 140ms ease;
}

.workflow-item:hover:not(:disabled) {
  background: rgba(255, 255, 255, 0.045);
}

.workflow-item:focus-visible {
  outline: 2px solid var(--teal-bright);
  outline-offset: -1px;
}

.workflow-item:disabled {
  cursor: default;
}

.workflow-item.is-locked {
  opacity: 0.54;
}

.workflow-item.is-active {
  border-color: rgba(96, 165, 250, 0.23);
  background: linear-gradient(90deg, rgba(96, 165, 250, 0.16), rgba(96, 165, 250, 0.035));
  box-shadow: inset 2px 0 0 var(--teal-bright);
}

.step-bullet {
  position: relative;
  z-index: 2;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex: none;
  width: 22px;
  height: 22px;
  border: 1px solid var(--side-line-strong);
  border-radius: 50%;
  background: #102143;
  color: #60a5fa;
}

.bullet-number {
  font-family: var(--font-mono);
  font-size: 8.5px;
  font-weight: 500;
  letter-spacing: -0.02em;
}

.workflow-item.is-ready .step-bullet {
  color: #93c5fd;
}

.workflow-item.is-done .step-bullet {
  border-color: rgba(96, 165, 250, 0.24);
  background: rgba(96, 165, 250, 0.13);
  color: #60a5fa;
}

.workflow-item.is-active .step-bullet {
  border-color: var(--teal-bright);
  background: var(--teal-bright);
  color: #1e40af;
  box-shadow: 0 0 0 3px rgba(96, 165, 250, 0.13);
}

.workflow-item.is-active.is-done .step-bullet {
  background: var(--teal-bright);
  color: #1e40af;
}

.workflow-item.is-stale .step-bullet,
.workflow-item.is-dirty .step-bullet {
  border-color: rgba(245, 158, 11, 0.42);
  background: rgba(245, 158, 11, 0.14);
  color: #fbbf24;
}

.workflow-item.is-locked .step-bullet {
  border-color: var(--side-line);
  background: transparent;
}

.workflow-item.is-running .step-bullet {
  border-color: transparent;
  background: transparent;
  color: var(--teal-bright);
}

.step-copy {
  display: flex;
  flex-direction: column;
  gap: 1px;
  min-width: 0;
  flex: 1;
}

.step-title {
  color: #f1f5f9;
  font-size: 11.2px;
  font-weight: 620;
  letter-spacing: -0.005em;
  line-height: 1.3;
}

.workflow-item.is-active .step-title {
  color: #f8fafc;
  font-weight: 690;
}

.step-sub {
  overflow: hidden;
  color: #60a5fa;
  font-size: 8.9px;
  line-height: 1.4;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.workflow-item.is-active .step-sub {
  color: #93c5fd;
}

.workflow-item.is-stale .step-sub,
.workflow-item.is-dirty .step-sub {
  color: #f59e0b;
}

.step-active-arrow {
  flex: none;
  color: var(--teal-bright);
  opacity: 0.8;
}

.spin {
  animation: spin 0.9s linear infinite;
}

/* Configuration shell ----------------------------------------------------- */
.config-panel {
  display: flex;
  flex: 1;
  flex-direction: column;
  min-height: 0;
  border-top: 1px solid var(--side-line);
  background: linear-gradient(180deg, rgba(9, 18, 38, 0.12), rgba(10, 20, 42, 0.32));
}

.config-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  flex: none;
  padding: 10px 16px 5px;
}

.config-head-copy {
  min-width: 0;
}

.config-kicker {
  display: flex;
  align-items: center;
  gap: 5px;
  color: var(--side-muted);
  font-size: 8.3px;
  font-weight: 720;
  letter-spacing: 0.1em;
  text-transform: uppercase;
}

.config-kicker span:first-child {
  color: #93c5fd;
}

.config-sep {
  color: #3b82f6;
}

.config-head h2 {
  margin-top: 2px;
  color: #f8fafc;
  font-size: 13.5px;
  font-weight: 680;
  letter-spacing: -0.02em;
  line-height: 1.3;
}

.config-icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex: none;
  width: 29px;
  height: 29px;
  border: 1px solid var(--side-line);
  border-radius: 9px;
  background: rgba(255, 255, 255, 0.035);
  color: #93c5fd;
}

.config-tabs {
  display: flex;
  align-items: center;
  gap: 3px;
  flex: none;
  margin: 2px 14px 0;
  padding: 3px;
  border: 1px solid var(--side-line);
  border-radius: 10px;
  background: rgba(10, 20, 42, 0.42);
}

.config-tab {
  position: relative;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 6px;
  flex: 1;
  min-height: 30px;
  border-radius: 7px;
  color: #60a5fa;
  font-size: 10.5px;
  font-weight: 620;
  transition:
    background-color 140ms ease,
    color 140ms ease,
    box-shadow 140ms ease;
}

.config-tab:hover {
  color: #f1f5f9;
}

.config-tab.is-active {
  background: rgba(96, 165, 250, 0.13);
  color: #f8fafc;
  box-shadow: inset 0 0 0 1px rgba(96, 165, 250, 0.22);
}

.config-tab:focus-visible {
  outline: none;
  box-shadow: var(--focus-ring);
}

.tab-dirty {
  width: 5px;
  height: 5px;
  border-radius: 50%;
  background: #fbbf24;
}

.config-scroll {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  overscroll-behavior: contain;
  padding: 11px 16px 14px;
  scrollbar-width: thin;
  scrollbar-color: rgba(148, 163, 184, 0.33) transparent;
}

.config-scroll::-webkit-scrollbar {
  width: 8px;
}

.config-scroll::-webkit-scrollbar-thumb {
  border: 2px solid transparent;
  border-radius: 99px;
  background: rgba(148, 163, 184, 0.35);
  background-clip: padding-box;
}

.config-fieldset {
  min-width: 0;
  margin: 0;
  padding: 0;
  border: 0;
}

.config-fieldset:disabled {
  opacity: 0.66;
}

/* Footer ------------------------------------------------------------------ */
.side-footer {
  flex: none;
  border-top: 1px solid var(--side-line);
  padding: 10px 16px 12px;
  background: rgba(11, 23, 48, 0.5);
}

.side-run {
  margin-bottom: 8px;
}

.side-run-copy {
  display: flex;
  justify-content: space-between;
  gap: 8px;
  margin-bottom: 5px;
  color: #93c5fd;
  font-size: 9.5px;
  line-height: 1.4;
}

.side-run-copy span:last-child {
  color: #60a5fa;
  font-size: 9px;
}

.side-cta {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 7px;
  width: 100%;
  min-height: 41px;
  border-radius: 11px;
  background: linear-gradient(135deg, #60a5fa, #3b82f6);
  color: #1e40af;
  font-size: 12px;
  font-weight: 760;
  letter-spacing: -0.005em;
  box-shadow: 0 10px 22px -12px rgba(96, 165, 250, 0.65), inset 0 1px 0 rgba(255, 255, 255, 0.3);
  transition:
    transform 130ms var(--ease-out),
    filter 140ms ease,
    opacity 140ms ease;
}

.side-cta:hover:not(:disabled) {
  filter: brightness(1.06);
}

.side-cta:active:not(:disabled) {
  transform: scale(0.985);
}

.side-cta:focus-visible {
  outline: 2px solid #dbeafe;
  outline-offset: 2px;
}

.side-cta.mode-export {
  background: linear-gradient(135deg, #fbbf24, #f59e0b);
  color: #92400e;
  box-shadow: 0 10px 22px -12px rgba(217, 119, 6, 0.55), inset 0 1px 0 rgba(255, 255, 255, 0.35);
}

.side-cta:disabled {
  opacity: 0.56;
  filter: saturate(0.75);
}

.footer-meta {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 8px;
  margin-top: 6px;
  min-height: 15px;
  color: #3b82f6;
  font-size: 8.9px;
  line-height: 1.45;
}

.footer-hint {
  flex: 1;
  min-width: 0;
}

.rerun-link {
  display: inline-flex;
  align-items: center;
  gap: 3px;
  flex: none;
  color: #93c5fd;
  font-size: 9px;
  font-weight: 620;
  white-space: nowrap;
  text-decoration: underline;
  text-decoration-color: rgba(147, 197, 253, 0.4);
  text-underline-offset: 3px;
}

.rerun-link:hover {
  color: #dbeafe;
}

@media (max-width: 1120px) {
  .sidebar {
    z-index: 60;
    width: min(366px, 93vw);
    transform: translateX(-104%);
    visibility: hidden;
    transition:
      transform 280ms var(--ease-out),
      visibility 280ms;
  }

  .sidebar.is-open {
    transform: translateX(0);
    visibility: visible;
  }

  .side-close {
    display: inline-flex;
  }
}

@media (max-height: 830px) and (min-width: 1121px) {
  .side-project {
    margin-bottom: 6px;
    padding: 8px 10px;
  }

  .project-path {
    display: none;
  }

  .workflow-item {
    min-height: 34px;
  }

  .workflow-list::before {
    top: 18px;
    bottom: 18px;
  }

  .config-head {
    padding-top: 7px;
  }
}

@media (max-height: 740px) {
  .workflow-list::before {
    display: none;
  }

  .workflow-item {
    min-height: 32px;
  }

  .step-sub {
    display: none;
  }

  .workflow {
    padding-bottom: 2px;
  }
}

@keyframes spin {
  to {
    transform: rotate(360deg);
  }
}
</style>
