<script setup>
import { computed } from 'vue'
import {
  PhCloudCheck,
  PhDownloadSimple,
  PhHouse,
  PhList,
  PhPlus,
  PhSpinnerGap,
  PhWarningCircle,
} from '@phosphor-icons/vue'
import {
  activeStepMeta,
  exportReviewPack,
  workspace,
} from '../store/workspace'

const emit = defineEmits(['new-project'])
const step = computed(() => activeStepMeta())
const saveLabel = computed(
  () =>
    ({
      saved: 'Saved locally',
      saving: 'Saving…',
      error: 'Local save failed',
    })[workspace.saveState] || 'Saved locally',
)
</script>

<template>
  <header class="topbar">
    <div class="topbar-left">
      <button
        class="topbar-menu"
        type="button"
        aria-label="Open workflow and configuration sidebar"
        :aria-expanded="workspace.sidebarOpen"
        @click="workspace.sidebarOpen = !workspace.sidebarOpen"
      >
        <PhList :size="19" weight="bold" aria-hidden="true" />
      </button>
      <a class="topbar-mobile-brand" href="#/" aria-label="IsoMetAtlas overview">
        <img src="/isometatlas-icon.png" alt="" width="26" height="26" />
        <span>IsoMetAtlas</span>
      </a>
      <a class="topbar-home" href="#/" title="IsoMetAtlas overview" aria-label="IsoMetAtlas overview">
        <PhHouse :size="15" weight="bold" aria-hidden="true" />
      </a>
      <div class="crumb">
        <span class="crumb-root">Workspace</span>
        <span class="crumb-sep" aria-hidden="true">/</span>
        <span class="crumb-project" :title="workspace.project.path">{{ workspace.project.name }}</span>
        <span class="crumb-sep crumb-step-sep" aria-hidden="true">/</span>
        <span class="crumb-step">{{ step.nav }}</span>
      </div>
      <span class="mode-chip is-custom" title="Real legacy IsoMetAtlas evidence export — 4-run negative-mode subset; stored outputs, not recomputed in the browser">
        <span class="mode-dot"></span>
        Real reference run
      </span>
      <a class="topbar-live" href="#/backend" title="Open live backend projects and runs">Live projects</a>
    </div>

    <div class="topbar-right">
      <span class="save-state" :class="'is-' + workspace.saveState" role="status">
        <PhSpinnerGap v-if="workspace.saveState === 'saving'" :size="14" class="spin" aria-hidden="true" />
        <PhWarningCircle v-else-if="workspace.saveState === 'error'" :size="14" weight="fill" aria-hidden="true" />
        <PhCloudCheck v-else :size="15" weight="fill" aria-hidden="true" />
        <span>{{ saveLabel }}</span>
      </span>
      <span class="topbar-divider" aria-hidden="true"></span>
      <button class="btn btn-soft topbar-export" type="button" title="Download a JSON review pack of this workflow" @click="exportReviewPack">
        <PhDownloadSimple :size="15" weight="bold" aria-hidden="true" />
        <span>Export review</span>
      </button>
      <button class="btn btn-primary topbar-new" type="button" @click="emit('new-project')">
        <PhPlus :size="15" weight="bold" aria-hidden="true" />
        <span>New project</span>
      </button>
    </div>
  </header>
</template>

<style scoped>
.topbar {
  position: sticky;
  top: 0;
  z-index: 35;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 14px;
  min-height: var(--topbar-height);
  padding: 0 30px;
  border-bottom: 1px solid rgba(194, 210, 230, 0.72);
  background: rgba(241, 245, 249, 0.86);
  backdrop-filter: blur(18px) saturate(135%);
  -webkit-backdrop-filter: blur(18px) saturate(135%);
}

.topbar-left {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
}

.topbar-menu,
.topbar-mobile-brand {
  display: none;
}

.topbar-home {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex: none;
  width: 30px;
  height: 30px;
  margin-left: -5px;
  border-radius: 8px;
  color: var(--ink-soft);
  text-decoration: none;
  transition: background-color 150ms ease, color 150ms ease;
}

.topbar-home:hover {
  background: var(--surface-muted);
  color: var(--ink);
}

.crumb {
  display: flex;
  align-items: center;
  gap: 7px;
  min-width: 0;
  color: var(--muted);
  font-size: 11.5px;
  white-space: nowrap;
}

.crumb-root {
  color: var(--faint);
  font-weight: 600;
}

.crumb-sep {
  color: var(--line-strong);
  font-size: 12px;
}

.crumb-project {
  overflow: hidden;
  max-width: 210px;
  color: var(--ink-soft);
  font-weight: 640;
  text-overflow: ellipsis;
}

.crumb-step {
  color: var(--ink);
  font-weight: 680;
}

.mode-chip {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  flex: none;
  border: 1px solid rgba(217, 119, 6, 0.24);
  border-radius: var(--radius-pill);
  background: rgba(254, 243, 199, 0.74);
  padding: 3px 8px;
  color: #b45309;
  font-size: 9.5px;
  font-weight: 720;
  letter-spacing: 0.01em;
  white-space: nowrap;
}

.mode-chip.is-custom {
  border-color: rgba(37, 99, 235, 0.2);
  background: rgba(219, 234, 254, 0.8);
  color: var(--teal-deep);
}

.mode-dot {
  width: 5px;
  height: 5px;
  border-radius: 50%;
  background: var(--gold);
}

.mode-chip.is-custom .mode-dot {
  background: var(--teal);
}

.topbar-live {
  flex: none;
  padding: 4px 9px;
  border: 1px solid var(--line-strong);
  border-radius: 7px;
  background: var(--surface);
  color: var(--color-primary);
  font-size: 10.5px;
  font-weight: 600;
  text-decoration: none;
  white-space: nowrap;
  transition: border-color 140ms ease, background-color 140ms ease;
}

.topbar-live:hover {
  border-color: var(--color-secondary);
  background: var(--teal-wash);
}

.topbar-right {
  display: flex;
  align-items: center;
  gap: 8px;
  flex: none;
}

.save-state {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  color: var(--muted);
  font-size: 10.5px;
  white-space: nowrap;
}

.save-state svg {
  color: var(--teal);
}

.save-state.is-saving svg {
  color: var(--muted);
}

.save-state.is-error {
  color: var(--danger);
}

.save-state.is-error svg {
  color: var(--danger);
}

.save-state .spin {
  animation: spin 0.9s linear infinite;
}

.topbar-divider {
  width: 1px;
  height: 18px;
  margin: 0 2px;
  background: var(--line-strong);
}

.topbar-export,
.topbar-new {
  min-height: 34px;
  font-size: 11.5px;
}

@keyframes spin {
  to {
    transform: rotate(360deg);
  }
}

@media (max-width: 1120px) {
  .topbar {
    padding: 0 20px;
  }

  .topbar-menu {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    flex: none;
    width: 35px;
    height: 35px;
    border: 1px solid var(--line);
    border-radius: 10px;
    background: var(--surface);
    color: var(--ink);
  }

  .topbar-home {
    display: none;
  }

  .topbar-mobile-brand {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    color: var(--ink-strong);
    font-size: 13px;
    font-weight: 700;
    letter-spacing: -0.02em;
    text-decoration: none;
  }

  .topbar-mobile-brand img {
    border-radius: 6px;
  }

  .crumb-root,
  .crumb-root + .crumb-sep,
  .crumb-step-sep,
  .crumb-step {
    display: none;
  }
}

@media (max-width: 880px) {
  .mode-chip,
  .topbar-live {
    display: none;
  }

  .save-state {
    display: none;
  }

  .topbar-divider {
    display: none;
  }
}

@media (max-width: 680px) {
  .topbar {
    padding: 0 13px;
    gap: 8px;
    min-height: 56px;
  }

  .topbar-mobile-brand span {
    display: none;
  }

  .crumb-project {
    max-width: 130px;
    font-size: 11px;
  }

  .topbar-export span,
  .topbar-new span {
    display: none;
  }

  .topbar-export,
  .topbar-new {
    width: 34px;
    padding: 0;
  }
}
</style>
