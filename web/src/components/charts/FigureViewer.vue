<script setup>
import { computed, nextTick, onBeforeUnmount, onMounted, ref, useId, watch } from 'vue'
import { PhArrowsOutCardinal, PhChartLine, PhX } from '@phosphor-icons/vue'
import EChart from './EChart.vue'
import { closeFigureViewer, figureViewer } from '../../composables/useFigureViewer'

const dialogEl = ref(null)
const closeButtonEl = ref(null)
const chartRef = ref(null)

const uid = useId()
const titleId = `${uid}-figure-title`
const hintId = `${uid}-figure-hint`

const isOpen = computed(() => Boolean(figureViewer.open && figureViewer.option))
const chartLabel = computed(
  () => `${figureViewer.title || 'Figure'} — full-screen interactive chart`
)
// Axis charts expose two independent dataZoom sliders; roam charts (network
// graph) only zoom/pan, so the footer hint must not promise sliders there.
const hasAxisZoom = computed(() => {
  const zoom = figureViewer.option?.dataZoom
  return Array.isArray(zoom) ? zoom.length > 0 : Boolean(zoom)
})

let active = false
let savedFocus = null
let previousBodyOverflow = ''
let previousHtmlOverflow = ''
let previousBodyPaddingRight = ''
let inertApp = null

// ---------------------------------------------------------------------------
// Scroll lock, inert background and focus restoration
// ---------------------------------------------------------------------------
function rememberFocus() {
  const focused = typeof document !== 'undefined' ? document.activeElement : null
  savedFocus = focused && focused !== document.body ? focused : null
}

function lockScroll() {
  if (typeof document === 'undefined') return
  const body = document.body
  const root = document.documentElement

  previousBodyOverflow = body.style.overflow
  previousHtmlOverflow = root.style.overflow
  previousBodyPaddingRight = body.style.paddingRight

  // Compensate for the disappearing scrollbar so the workbench does not jump.
  const scrollbar = window.innerWidth - root.clientWidth
  if (scrollbar > 0) {
    const current = Number.parseFloat(window.getComputedStyle(body).paddingRight) || 0
    body.style.paddingRight = `${current + scrollbar}px`
  }

  body.style.overflow = 'hidden'
  root.style.overflow = 'hidden'

  // The overlay is teleported to <body>, outside #app. Marking #app inert
  // keeps Tab, pointer and assistive tech from reaching the workbench behind.
  const app = document.getElementById('app')
  if (app && !app.hasAttribute('inert')) {
    app.setAttribute('inert', '')
    inertApp = app
  }
}

function unlockScroll() {
  if (typeof document === 'undefined') return
  document.body.style.overflow = previousBodyOverflow
  document.documentElement.style.overflow = previousHtmlOverflow
  document.body.style.paddingRight = previousBodyPaddingRight
  previousBodyOverflow = ''
  previousHtmlOverflow = ''
  previousBodyPaddingRight = ''
  if (inertApp) {
    inertApp.removeAttribute('inert')
    inertApp = null
  }
}

function restoreFocus() {
  const origin = figureViewer.origin
  const target =
    origin && typeof origin.focus === 'function' && origin.isConnected
      ? origin
      : savedFocus && typeof savedFocus.focus === 'function' && savedFocus.isConnected
        ? savedFocus
        : null
  savedFocus = null
  nextTick(() => {
    if (target && target.isConnected) target.focus({ preventScroll: true })
  })
}

// ---------------------------------------------------------------------------
// Keyboard: Escape closes; Tab / Shift+Tab cycle inside the dialog.
// ---------------------------------------------------------------------------
function getFocusable() {
  const root = dialogEl.value
  if (!root) return []
  return Array.from(
    root.querySelectorAll(
      'button:not([disabled]), a[href], input:not([disabled]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])'
    )
  ).filter((node) => node.getClientRects().length > 0)
}

function onKeydown(event) {
  if (!isOpen.value) return
  if (event.isComposing) return

  if (event.key === 'Escape' || event.key === 'Esc') {
    event.preventDefault()
    event.stopPropagation()
    closeFigureViewer()
    return
  }

  if (event.key !== 'Tab') return
  const focusables = getFocusable()
  if (!focusables.length) {
    event.preventDefault()
    dialogEl.value?.focus({ preventScroll: true })
    return
  }

  const first = focusables[0]
  const last = focusables[focusables.length - 1]
  const current = document.activeElement
  const inside = Boolean(dialogEl.value && dialogEl.value.contains(current))

  if (event.shiftKey) {
    if (!inside || current === first || current === dialogEl.value) {
      event.preventDefault()
      last.focus()
    }
  } else if (!inside || current === last) {
    event.preventDefault()
    first.focus()
  }
}

// ---------------------------------------------------------------------------
// Open / close choreography
// ---------------------------------------------------------------------------
function focusCloseButton(attempt = 0) {
  nextTick(() => {
    const button = closeButtonEl.value
    if (button) {
      button.focus({ preventScroll: true })
    } else if (attempt < 3) {
      window.requestAnimationFrame(() => focusCloseButton(attempt + 1))
    }
  })
}

function syncChartSize() {
  nextTick(() => {
    window.requestAnimationFrame(() => {
      const chart = chartRef.value?.getChart?.()
      if (chart && !chart.isDisposed?.()) chart.resize()
    })
  })
}

function activate() {
  if (active || typeof window === 'undefined') return
  active = true
  rememberFocus()
  lockScroll()
  window.addEventListener('keydown', onKeydown, true)
  focusCloseButton()
  syncChartSize()
}

function deactivate() {
  if (!active) return
  active = false
  window.removeEventListener('keydown', onKeydown, true)
  unlockScroll()
  restoreFocus()
}

function handleReset() {
  chartRef.value?.resetZoom()
}

function handleClose() {
  closeFigureViewer()
}

watch(isOpen, (open) => {
  if (open) activate()
  else deactivate()
})

onMounted(() => {
  if (isOpen.value) activate()
})

onBeforeUnmount(() => {
  window.removeEventListener('keydown', onKeydown, true)
  if (figureViewer.open) closeFigureViewer()
  deactivate()
})
</script>

<template>
  <Teleport to="body">
    <Transition name="figure-viewer">
      <div v-if="isOpen" class="figure-viewer">
        <div
          ref="dialogEl"
          class="viewer-shell"
          role="dialog"
          aria-modal="true"
          :aria-labelledby="titleId"
          :aria-describedby="hintId"
          tabindex="-1"
        >
          <header class="viewer-head">
            <div class="viewer-heading">
              <span class="viewer-mark" aria-hidden="true">
                <PhChartLine :size="20" weight="bold" />
              </span>
              <div class="viewer-heading-copy">
                <div class="viewer-title-row">
                  <h2 :id="titleId" class="viewer-title">
                    {{ figureViewer.title || 'Figure' }}
                  </h2>
                  <span class="viewer-live">
                    <span class="live-dot" aria-hidden="true"></span>Interactive ECharts
                  </span>
                </div>
                <p v-if="figureViewer.subtitle" class="viewer-subtitle">
                  {{ figureViewer.subtitle }}
                </p>
              </div>
            </div>

            <div class="viewer-actions">
              <button
                v-if="figureViewer.zoomable"
                type="button"
                class="viewer-reset"
                title="Reset view"
                aria-label="Reset view"
                @click="handleReset"
              >
                <PhArrowsOutCardinal :size="16" aria-hidden="true" />
                <span class="viewer-reset-text">Reset view</span>
              </button>
              <button
                ref="closeButtonEl"
                type="button"
                class="viewer-close"
                title="Close full-screen chart (Esc)"
                aria-label="Close full-screen chart"
                @click="handleClose"
              >
                <PhX :size="20" weight="bold" aria-hidden="true" />
              </button>
            </div>
          </header>

          <div class="viewer-body">
            <div class="viewer-stage">
              <div class="viewer-canvas">
                <EChart
                  ref="chartRef"
                  class="viewer-chart"
                  :option="figureViewer.option"
                  height="100%"
                  :aria-label="chartLabel"
                />
              </div>
            </div>
          </div>

          <footer class="viewer-foot">
            <p :id="hintId" class="viewer-hint">
              <span class="hint-live">
                <span class="hint-dot" aria-hidden="true"></span>Live ECharts
              </span>
              <template v-if="figureViewer.zoomable">
                <span class="hint-item">Scroll / pinch to zoom</span>
                <span class="hint-item">Drag to pan</span>
                <span v-if="hasAxisZoom" class="hint-item hint-axes">
                  Drag the x / y sliders for independent axes
                </span>
              </template>
              <span v-else class="hint-item">Hover for details</span>
            </p>
            <p class="viewer-esc">
              <kbd>Esc</kbd>
              <span>to close</span>
            </p>
          </footer>
        </div>
      </div>
    </Transition>
  </Teleport>
</template>

<style scoped>
/* --------------------------------------------------------------------------
   Full-viewport warm-paper overlay with fine dot + grain texture
-------------------------------------------------------------------------- */
.figure-viewer {
  position: fixed;
  inset: 0;
  z-index: 4000;
  display: flex;
  overflow: hidden;
  isolation: isolate;
  color: var(--ink);
  font-family: var(--font-sans);
  font-size: 14px;
  line-height: 1.5;
  background:
    radial-gradient(1100px 520px at 6% -14%, rgba(96, 165, 250, 0.17), transparent 62%),
    radial-gradient(940px 500px at 102% -6%, rgba(217, 119, 6, 0.09), transparent 58%),
    radial-gradient(900px 700px at 50% 118%, rgba(217, 119, 6, 0.1), transparent 62%),
    linear-gradient(180deg, #f8fafc 0%, var(--paper) 46%, #f1f5f9 100%);
}

.figure-viewer::before {
  content: '';
  position: absolute;
  inset: 0;
  z-index: 0;
  pointer-events: none;
  background-image: radial-gradient(rgba(15, 27, 51, 0.075) 0.8px, transparent 1px);
  background-size: 22px 22px;
  opacity: 0.55;
}

.figure-viewer::after {
  content: '';
  position: absolute;
  inset: 0;
  z-index: 0;
  pointer-events: none;
  opacity: 0.16;
  mix-blend-mode: multiply;
  background-image: url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='160' height='160'%3E%3Cfilter id='n'%3E%3CfeTurbulence type='fractalNoise' baseFrequency='0.82' numOctaves='2' stitchTiles='stitch'/%3E%3C/filter%3E%3Crect width='160' height='160' filter='url(%23n)' opacity='0.55'/%3E%3C/svg%3E");
  background-size: 160px 160px;
}

.viewer-shell {
  position: relative;
  z-index: 1;
  display: flex;
  flex-direction: column;
  width: 100%;
  height: 100%;
  min-height: 0;
  padding-top: env(safe-area-inset-top, 0px);
  padding-bottom: env(safe-area-inset-bottom, 0px);
  outline: none;
}

/* --------------------------------------------------------------------------
   Header toolbar
-------------------------------------------------------------------------- */
.viewer-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  flex: 0 0 auto;
  min-height: 72px;
  padding: 12px 22px 12px 26px;
  border-bottom: 1px solid rgba(194, 210, 230, 0.78);
  background: linear-gradient(180deg, rgba(255, 255, 255, 0.58), rgba(255, 255, 255, 0.12));
}

.viewer-heading {
  display: flex;
  align-items: center;
  gap: 14px;
  flex: 1 1 auto;
  min-width: 0;
}

.viewer-mark {
  display: grid;
  place-items: center;
  flex: none;
  width: 42px;
  height: 42px;
  color: var(--teal-bright);
  background: linear-gradient(150deg, var(--navy-2) 0%, var(--navy) 78%);
  border: 1px solid rgba(255, 255, 255, 0.14);
  border-radius: 13px;
  box-shadow:
    0 10px 22px -12px rgba(8, 18, 38, 0.55),
    inset 0 1px 0 rgba(255, 255, 255, 0.12);
}

.viewer-heading-copy {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
}

.viewer-title-row {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
}

.viewer-title {
  margin: 0;
  min-width: 0;
  overflow: hidden;
  color: var(--ink-strong);
  font-size: clamp(17px, 1.55vw, 20px);
  font-weight: 760;
  letter-spacing: -0.02em;
  line-height: 1.22;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.viewer-live {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  flex: none;
  height: 22px;
  padding: 0 9px 0 8px;
  color: var(--ink-soft);
  background: rgba(255, 255, 255, 0.7);
  border: 1px solid var(--line);
  border-radius: var(--radius-pill);
  font-family: var(--font-mono);
  font-size: 8.5px;
  font-weight: 600;
  letter-spacing: 0.085em;
  line-height: 1;
  text-transform: uppercase;
  white-space: nowrap;
}

.live-dot {
  width: 5px;
  height: 5px;
  flex: none;
  border-radius: 50%;
  background: var(--teal);
  box-shadow: 0 0 0 3px rgba(37, 99, 235, 0.13);
  animation: figure-live-pulse 2.6s ease-in-out infinite;
}

@keyframes figure-live-pulse {
  0%,
  100% {
    opacity: 1;
  }
  50% {
    opacity: 0.32;
  }
}

.viewer-subtitle {
  margin: 0;
  min-width: 0;
  overflow: hidden;
  color: var(--muted);
  font-size: 12.5px;
  font-weight: 500;
  line-height: 1.42;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.viewer-actions {
  display: flex;
  align-items: center;
  flex: none;
  gap: 10px;
}

.viewer-reset {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 7px;
  height: 40px;
  padding: 0 14px;
  color: var(--ink);
  background: rgba(255, 255, 255, 0.86);
  border: 1px solid var(--line-strong);
  border-radius: 11px;
  font-family: inherit;
  font-size: 12.5px;
  font-weight: 680;
  letter-spacing: -0.005em;
  line-height: 1;
  white-space: nowrap;
  cursor: pointer;
  appearance: none;
  -webkit-tap-highlight-color: transparent;
  transition:
    background-color 150ms var(--ease-standard),
    border-color 150ms var(--ease-standard),
    color 150ms var(--ease-standard),
    box-shadow 160ms var(--ease-standard),
    transform 110ms var(--ease-out);
}

.viewer-reset:hover {
  color: var(--ink-strong);
  background: var(--surface-raised);
  border-color: #cbd5e1;
  box-shadow: 0 8px 18px -12px rgba(15, 27, 51, 0.35);
}

.viewer-reset:active {
  transform: scale(0.96);
}

.viewer-reset:focus-visible {
  outline: 2px solid var(--teal-deep);
  outline-offset: 2px;
  border-color: var(--teal);
}

.viewer-close {
  display: grid;
  place-items: center;
  flex: none;
  width: 42px;
  height: 42px;
  padding: 0;
  color: #ffffff;
  background: var(--ink);
  border: 1px solid rgba(15, 27, 51, 0.92);
  border-radius: 50%;
  box-shadow:
    0 12px 24px -12px rgba(8, 18, 38, 0.55),
    inset 0 1px 0 rgba(255, 255, 255, 0.16);
  cursor: pointer;
  appearance: none;
  -webkit-tap-highlight-color: transparent;
  transition:
    background-color 150ms var(--ease-standard),
    border-color 150ms var(--ease-standard),
    box-shadow 160ms var(--ease-standard),
    transform 110ms var(--ease-out);
}

.viewer-close:hover {
  background: var(--teal-deep);
  border-color: var(--teal-deep);
  box-shadow:
    0 14px 26px -12px rgba(30, 64, 175, 0.6),
    inset 0 1px 0 rgba(255, 255, 255, 0.18);
}

.viewer-close:active {
  transform: scale(0.94);
}

.viewer-close:focus-visible {
  outline: 2px solid var(--teal-deep);
  outline-offset: 3px;
}

/* --------------------------------------------------------------------------
   Chart stage — the inner surface fills all leftover height
-------------------------------------------------------------------------- */
.viewer-body {
  display: flex;
  flex: 1 1 auto;
  min-height: 0;
  padding: 14px 22px 10px;
}

.viewer-stage {
  position: relative;
  flex: 1 1 auto;
  min-width: 0;
  min-height: 0;
  overflow: hidden;
  background: var(--surface);
  border: 1px solid var(--line);
  border-radius: 14px;
  box-shadow:
    0 1px 2px rgba(15, 27, 51, 0.04),
    0 30px 70px -36px rgba(15, 27, 51, 0.5),
    inset 0 2px 0 rgba(255, 255, 255, 0.72);
}

.viewer-stage::before {
  content: '';
  position: absolute;
  inset: 0 0 auto 0;
  z-index: 2;
  height: 3px;
  pointer-events: none;
  background: linear-gradient(
    90deg,
    var(--teal-deep) 0%,
    var(--teal) 7%,
    var(--teal-bright) 22%,
    rgba(96, 165, 250, 0.16) 52%,
    rgba(96, 165, 250, 0) 100%
  );
}

.viewer-canvas {
  position: absolute;
  inset: 10px 8px 8px;
  min-width: 0;
  min-height: 0;
}

.viewer-chart {
  min-width: 0;
  min-height: 0;
}

/* --------------------------------------------------------------------------
   Footer hint row
-------------------------------------------------------------------------- */
.viewer-foot {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex: 0 0 auto;
  flex-wrap: wrap;
  gap: 6px 20px;
  min-height: 36px;
  padding: 2px 26px 14px;
}

.viewer-hint {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  flex: 1 1 360px;
  gap: 4px 0;
  min-width: 0;
  margin: 0;
  color: var(--muted);
  font-size: 11px;
  line-height: 1.5;
  letter-spacing: 0.004em;
}

.hint-live {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  color: var(--teal-deep);
  font-family: var(--font-mono);
  font-size: 9px;
  font-weight: 600;
  letter-spacing: 0.08em;
  line-height: 1;
  text-transform: uppercase;
  white-space: nowrap;
}

.hint-dot {
  width: 5px;
  height: 5px;
  flex: none;
  border-radius: 50%;
  background: var(--teal);
  box-shadow: 0 0 0 3px rgba(37, 99, 235, 0.12);
}

.hint-item {
  display: inline-flex;
  align-items: center;
  white-space: nowrap;
}

.viewer-hint > .hint-item::before {
  content: '';
  display: inline-block;
  flex: none;
  width: 3px;
  height: 3px;
  margin: 0 9px;
  background: #cbd5e1;
  border-radius: 50%;
}

.viewer-esc {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  flex: none;
  margin: 0;
  color: var(--muted);
  font-size: 11px;
  line-height: 1.4;
  white-space: nowrap;
}

.viewer-esc kbd {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-width: 25px;
  height: 21px;
  padding: 0 6px;
  color: var(--ink-soft);
  background: var(--surface);
  border: 1px solid var(--line-strong);
  border-bottom-width: 2px;
  border-radius: 6px;
  font-family: var(--font-mono);
  font-size: 9.5px;
  font-weight: 600;
  line-height: 1;
}

/* --------------------------------------------------------------------------
   Overlay transition — fade the paper, lift + settle the shell
-------------------------------------------------------------------------- */
.figure-viewer-enter-active,
.figure-viewer-leave-active {
  transition: opacity 220ms cubic-bezier(0.22, 1, 0.36, 1);
  will-change: opacity;
}

.figure-viewer-enter-active .viewer-shell,
.figure-viewer-leave-active .viewer-shell {
  transition:
    transform 220ms cubic-bezier(0.22, 1, 0.36, 1),
    opacity 220ms cubic-bezier(0.22, 1, 0.36, 1);
  will-change: transform, opacity;
}

.figure-viewer-enter-from,
.figure-viewer-leave-to {
  opacity: 0;
}

.figure-viewer-enter-from .viewer-shell,
.figure-viewer-leave-to .viewer-shell {
  opacity: 0;
  transform: translateY(14px) scale(0.988);
}

.figure-viewer-leave-active {
  pointer-events: none;
}

/* --------------------------------------------------------------------------
   Responsive tightening
-------------------------------------------------------------------------- */
@media (max-width: 920px) {
  .viewer-head {
    gap: 10px;
    min-height: 64px;
    padding: 10px 14px 10px 16px;
  }

  .viewer-mark {
    width: 36px;
    height: 36px;
    border-radius: 11px;
  }

  .viewer-live {
    display: none;
  }

  .viewer-body {
    padding: 10px 12px 8px;
  }

  .viewer-stage {
    border-radius: 12px;
  }

  .viewer-foot {
    padding: 2px 16px 10px;
  }

  .viewer-reset {
    width: 40px;
    padding: 0;
  }

  .viewer-reset-text {
    display: none;
  }

  .viewer-close {
    width: 40px;
    height: 40px;
  }

  .hint-axes {
    display: none;
  }
}

@media (max-width: 560px) {
  .viewer-subtitle {
    display: none;
  }

  .viewer-title-row {
    align-items: flex-start;
  }

  .viewer-title {
    overflow: visible;
    font-size: 16px;
    line-height: 1.2;
    text-overflow: clip;
    white-space: normal;
  }

  .viewer-hint {
    flex-basis: 100%;
  }

  .hint-item {
    white-space: normal;
  }
}

/* --------------------------------------------------------------------------
   Reduced motion
-------------------------------------------------------------------------- */
@media (prefers-reduced-motion: reduce) {
  .figure-viewer-enter-active,
  .figure-viewer-leave-active,
  .figure-viewer-enter-active .viewer-shell,
  .figure-viewer-leave-active .viewer-shell {
    transition: none;
  }

  .figure-viewer-enter-from .viewer-shell,
  .figure-viewer-leave-to .viewer-shell {
    transform: none;
  }

  .live-dot {
    animation: none;
  }

  .viewer-reset,
  .viewer-close {
    transition: none;
  }
}
</style>
