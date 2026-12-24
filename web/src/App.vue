<script setup>
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import AppTopbar from './components/AppTopbar.vue'
import WorkflowSidebar from './components/WorkflowSidebar.vue'
import StageHeader from './components/StageHeader.vue'
import StepEmptyState from './components/StepEmptyState.vue'
import StepRunning from './components/StepRunning.vue'
import NewProjectDialog from './components/NewProjectDialog.vue'
import ToastStack from './components/ToastStack.vue'
import FigureViewer from './components/charts/FigureViewer.vue'
import HomeView from './home/HomeView.vue'
import AuthGate from './components/AuthGate.vue'
import LiveWorkbench from './workbench/LiveWorkbench.vue'
import RealInitView from './steps/real/RealInitView.vue'
import RealPeakView from './steps/real/RealPeakView.vue'
import RealQcView from './steps/real/RealQcView.vue'
import RealPairingView from './steps/real/RealPairingView.vue'
import RealNetworkView from './steps/real/RealNetworkView.vue'
import RealAnnotationView from './steps/real/RealAnnotationView.vue'
import RealPathwayView from './steps/real/RealPathwayView.vue'
import { STEPS, STEP_IDS } from './data/steps'
import {
  activeStepMeta,
  isUnlocked,
  workspace,
} from './store/workspace'

const views = {
  project: RealInitView,
  peak: RealPeakView,
  qc: RealQcView,
  pairing: RealPairingView,
  network: RealNetworkView,
  annotation: RealAnnotationView,
  pathway: RealPathwayView,
}

const newProjectOpen = ref(false)
// The homepage is the entry point (`#/`); deep links to `#/step/:id` still
// open the workbench directly. The workbench's active step is preserved in
// the store/localStorage, so "Open workbench" resumes where the reviewer left.
// Derive the initial route synchronously so deep links don't flash the homepage
// for one frame before onMounted() runs syncFromHash().
const initialHash = typeof window !== 'undefined' ? window.location.hash || '' : ''
const initialRoute = /^#\/step\//.test(initialHash)
  ? 'demo'
  : /^#\/(workbench|backend|live|projects)(?:$|[/?])/.test(initialHash)
    ? 'live'
    : 'home'
const route = ref(initialRoute)
const currentView = computed(() => views[workspace.activeStep] || RealInitView)
const isRunning = computed(() => workspace.running?.id === workspace.activeStep)
const showResults = computed(
  () =>
    Boolean(workspace.completed[workspace.activeStep]) ||
    (workspace.activeStep === 'project' && Boolean(workspace.validation)),
)

function syncFromHash() {
  if (typeof window === 'undefined') return
  const raw = window.location.hash || ''

  // Homepage: empty hash, `#/` or `#/home`.
  if (raw === '' || raw === '#' || raw === '#/' || raw === '#/home') {
    const changed = route.value !== 'home'
    route.value = 'home'
    if (!raw || raw === '#') window.history.replaceState(null, '', '#/')
    if (changed) window.scrollTo({ top: 0 })
    return
  }

  // Unified Live Workbench (aliases redirect to the canonical hash).
  if (/^#\/(workbench|backend|live|projects)(?:$|[/?])/.test(raw)) {
    const changed = route.value !== 'live'
    route.value = 'live'
    if (!raw.startsWith('#/workbench')) window.history.replaceState(null, '', '#/workbench')
    if (changed) window.scrollTo({ top: 0 })
    return
  }

  const match = raw.match(/^#\/step\/([\w-]+)/)
  if (match) {
    const id = match[1]
    if (STEPS.some((entry) => entry.id === id) && isUnlocked(id)) {
      const changed = route.value !== 'workbench' || workspace.activeStep !== id
      route.value = 'demo'
      if (workspace.activeStep !== id && !workspace.running) {
        workspace.activeStep = id
      }
      if (changed) window.scrollTo({ top: 0 })
      return
    }

    // A locked or unknown step hash falls back to the current workspace step.
    if (STEPS.some((entry) => entry.id === id)) {
      route.value = 'demo'
      window.history.replaceState(null, '', `#/step/${workspace.activeStep}`)
      return
    }
  }

  // Any other hash (e.g. an old saved link) returns to the homepage.
  window.history.replaceState(null, '', '#/')
  route.value = 'home'
}

function openStep(id) {
  if (!STEP_IDS.includes(id) || !isUnlocked(id) || workspace.running) return
  workspace.activeStep = id
  route.value = 'demo'
  const target = `#/step/${id}`
  if (window.location.hash !== target) window.location.hash = target
  window.scrollTo({ top: 0 })
}

function openWorkbench() {
  openStep(workspace.activeStep)
}

watch(
  () => [workspace.project.name, workspace.activeStep, route.value],
  () => {
    if (typeof document === 'undefined') return
    if (route.value === 'home') {
      document.title = 'IsoMetAtlas — Live Workbench for 13C metabolomics'
    } else if (route.value === 'live') {
      document.title = 'Live Workbench · IsoMetAtlas'
    } else {
      const step = activeStepMeta()
      document.title = `${step.nav} · Legacy demo · IsoMetAtlas`
    }
  },
  { immediate: true },
)

onMounted(() => {
  syncFromHash()
  window.addEventListener('hashchange', syncFromHash)
})

onBeforeUnmount(() => {
  window.removeEventListener('hashchange', syncFromHash)
})
</script>

<template>
  <HomeView
    v-if="route === 'home'"
    @open-step="openStep"
    @open-workbench="openWorkbench"
  />

  <AuthGate v-else-if="route === 'live'">
    <LiveWorkbench />
  </AuthGate>

  <div v-else class="app-frame">
      <a class="skip-link" href="#main-content">Skip to results</a>
      <WorkflowSidebar />
      <div
        v-if="workspace.sidebarOpen"
        class="sidebar-scrim"
        aria-hidden="true"
        @click="workspace.sidebarOpen = false"
      ></div>

      <div class="main-shell">
        <AppTopbar @new-project="newProjectOpen = true" />
        <main id="main-content" class="page-frame" tabindex="-1">
          <div class="stage-stack">
            <aside class="legacy-demo-banner" role="note">
              <strong>Legacy precomputed demo — read only.</strong>
              This fixture shows the old four-run reference export; it is not your live data and cannot run analyses.
              <a href="#/workbench">Open Live Workbench</a>
            </aside>
            <StageHeader />

            <StepRunning v-if="isRunning" />
            <template v-else-if="showResults">
              <component :is="currentView" :key="workspace.activeStep" />
            </template>
            <StepEmptyState v-else />

            <footer class="page-footer">
              <span>
                <span class="mono">IsoMetAtlas</span> · real reference view v1 · 4-run legacy evidence subset of the C18 negative-mode study
              </span>
              <span>
                Stored real outputs · annotations putative, no standards/FDR · not recomputed in the browser
              </span>
            </footer>
          </div>
        </main>
      </div>

      <FigureViewer />
      <NewProjectDialog v-model:open="newProjectOpen" />
    </div>

  <ToastStack />
</template>

<style scoped>
.legacy-demo-banner {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 5px 8px;
  margin-bottom: 12px;
  padding: 8px 11px;
  border: 1px solid #fde68a;
  border-radius: 8px;
  background: #fffbeb;
  color: #92400e;
  font-size: 11px;
  line-height: 1.45;
}
.legacy-demo-banner strong {
  color: #78350f;
}
.legacy-demo-banner a {
  color: var(--color-secondary);
  font-weight: 600;
}
</style>
