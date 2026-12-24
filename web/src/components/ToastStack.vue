<script setup>
import { PhCheckCircle, PhInfo, PhWarning, PhX } from '@phosphor-icons/vue'
import { dismissToast, workspace } from '../store/workspace'

function iconFor(tone) {
  if (tone === 'success') return PhCheckCircle
  if (tone === 'warning') return PhWarning
  return PhInfo
}
</script>

<template>
  <Teleport to="body">
    <div class="toast-region" aria-live="polite" aria-atomic="false">
      <TransitionGroup name="toast">
        <div v-for="toast in workspace.toasts" :key="toast.id" class="toast" :class="'is-' + toast.tone" role="status">
          <span class="toast-icon" aria-hidden="true">
            <component :is="iconFor(toast.tone)" :size="18" weight="fill" />
          </span>
          <div class="toast-copy">
            <strong>{{ toast.title }}</strong>
            <p v-if="toast.message">{{ toast.message }}</p>
          </div>
          <button class="toast-close" type="button" aria-label="Dismiss notification" @click="dismissToast(toast.id)">
            <PhX :size="14" weight="bold" aria-hidden="true" />
          </button>
        </div>
      </TransitionGroup>
    </div>
  </Teleport>
</template>

<style scoped>
.toast-region {
  position: fixed;
  right: 20px;
  bottom: 20px;
  z-index: 4200;
  display: flex;
  flex-direction: column;
  align-items: flex-end;
  gap: 8px;
  width: min(370px, calc(100vw - 24px));
  pointer-events: none;
}

.toast {
  display: flex;
  align-items: flex-start;
  gap: 10px;
  width: 100%;
  border: 1px solid rgba(255, 255, 255, 0.13);
  border-radius: 13px;
  background: #102143;
  box-shadow: 0 22px 46px -18px rgba(10, 20, 42, 0.55);
  padding: 11px 11px 11px 12px;
  color: var(--side-ink);
  pointer-events: auto;
}

.toast-icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex: none;
  width: 28px;
  height: 28px;
  border-radius: 9px;
  background: rgba(96, 165, 250, 0.14);
  color: var(--teal-bright);
}

.toast.is-success .toast-icon {
  background: rgba(96, 165, 250, 0.16);
  color: #60a5fa;
}

.toast.is-warning .toast-icon {
  background: rgba(245, 158, 11, 0.15);
  color: #fbbf24;
}

.toast-copy {
  flex: 1;
  min-width: 0;
  padding-top: 1px;
}

.toast-copy strong {
  display: block;
  font-size: 12px;
  font-weight: 680;
  line-height: 1.35;
}

.toast-copy p {
  margin-top: 2px;
  color: #cbd5e1;
  font-size: 10.5px;
  line-height: 1.5;
}

.toast-close {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex: none;
  width: 26px;
  height: 26px;
  border-radius: 8px;
  color: #60a5fa;
  transition:
    color 140ms ease,
    background-color 140ms ease;
}

.toast-close:hover {
  background: rgba(255, 255, 255, 0.08);
  color: #f1f5f9;
}

.toast-close:focus-visible {
  outline: 2px solid var(--teal-bright);
  outline-offset: 1px;
}

.toast-enter-active,
.toast-leave-active {
  transition:
    opacity 220ms ease,
    transform 260ms var(--ease-out);
}

.toast-enter-from,
.toast-leave-to {
  opacity: 0;
  transform: translateY(10px) scale(0.97);
}

@media (max-width: 640px) {
  .toast-region {
    right: 12px;
    bottom: 12px;
    width: calc(100vw - 24px);
  }
}
</style>
