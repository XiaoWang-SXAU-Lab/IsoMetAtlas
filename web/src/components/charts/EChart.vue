<script setup>
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import * as echarts from 'echarts'
import { snapshotOption } from '../../composables/useFigureViewer'

const props = defineProps({
  option: { type: Object, required: true },
  height: { type: String, default: '340px' },
  ariaLabel: { type: String, default: '' },
  autoResize: { type: Boolean, default: true },
})

const emit = defineEmits(['chart-click', 'ready'])

const el = ref(null)
const prefersReducedMotion = ref(false)

let chart = null
let resizeObserver = null
let resizeFrame = 0
let readyTimer = 0
let motionQuery = null
let disposed = false
let readyEmitted = false

const resolvedAriaLabel = computed(() => props.ariaLabel || 'Interactive chart')

function readReducedMotion() {
  return typeof window !== 'undefined' && typeof window.matchMedia === 'function'
    ? window.matchMedia('(prefers-reduced-motion: reduce)').matches
    : false
}

// The option handed to ECharts is always a plain-data snapshot. When the user
// prefers reduced motion we switch every animation off, both globally and
// per-series (some views set series-level durations).
function buildOption() {
  const source = props.option
  if (!source || typeof source !== 'object') return null
  const option = snapshotOption(source)
  if (!prefersReducedMotion.value) return option

  const still = {
    ...option,
    animation: false,
    animationDuration: 0,
    animationDurationUpdate: 0,
    animationEasing: 'linear',
    animationEasingUpdate: 'linear',
    animationDelay: 0,
    animationDelayUpdate: 0,
  }
  const withoutMotion = (series) =>
    series && typeof series === 'object' ? { ...series, animation: false } : series
  if (Array.isArray(still.series)) {
    still.series = still.series.map(withoutMotion)
  } else if (still.series && typeof still.series === 'object') {
    still.series = withoutMotion(still.series)
  }
  const stateAnimation =
    still.stateAnimation && typeof still.stateAnimation === 'object' ? still.stateAnimation : {}
  still.stateAnimation = { ...stateAnimation, duration: 0 }
  return still
}

function applyOption() {
  if (!chart || disposed) return
  const option = buildOption()
  if (!option) return
  try {
    chart.setOption(option, { notMerge: true, lazyUpdate: false })
  } catch (error) {
    console.error('[EChart] Could not apply chart option.', error)
  }
}

function handleChartClick(params) {
  emit('chart-click', params)
}

function markReady() {
  if (readyEmitted) return
  readyEmitted = true
  if (readyTimer) {
    clearTimeout(readyTimer)
    readyTimer = 0
  }
  emit('ready')
}

function handleFinished() {
  markReady()
}

function handleMotionPreference(event) {
  const next = typeof event?.matches === 'boolean' ? event.matches : readReducedMotion()
  if (next === prefersReducedMotion.value) return
  prefersReducedMotion.value = next
  applyOption()
}

// ---------------------------------------------------------------------------
// Resize
// ---------------------------------------------------------------------------
function scheduleResize() {
  if (disposed || !chart || resizeFrame) return
  resizeFrame = window.requestAnimationFrame(() => {
    resizeFrame = 0
    if (disposed || !chart) return
    try {
      chart.resize()
    } catch (error) {
      console.warn('[EChart] Resize failed.', error)
    }
  })
}

function attachResize() {
  if (!props.autoResize || !el.value) return
  if (!resizeObserver && typeof ResizeObserver !== 'undefined') {
    resizeObserver = new ResizeObserver(scheduleResize)
    resizeObserver.observe(el.value)
  }
  window.addEventListener('resize', scheduleResize)
}

function detachResize() {
  if (resizeObserver) {
    resizeObserver.disconnect()
    resizeObserver = null
  }
  window.removeEventListener('resize', scheduleResize)
  if (resizeFrame) {
    window.cancelAnimationFrame(resizeFrame)
    resizeFrame = 0
  }
}

// ---------------------------------------------------------------------------
// Public controls
// ---------------------------------------------------------------------------
// Reset both dataZoom axes (x and y, inside + slider layers) back to the full
// 0–100 range. Each layer is addressed explicitly by dataZoomIndex; ECharts
// links layers that share an axis, so both the sliders and inside zoom follow.
// Charts without dataZoom (roam graphs, legends, selections) fall back to
// re-applying the option, which also restores their initial view.
function resetZoom() {
  if (!chart || disposed || chart.isDisposed?.()) return false
  const source = props.option
  const zoom = source && source.dataZoom
  const layers = Array.isArray(zoom) ? zoom : zoom ? [zoom] : []

  try {
    if (!layers.length) {
      applyOption()
      return true
    }
    layers.forEach((_, index) => {
      chart.dispatchAction({ type: 'dataZoom', dataZoomIndex: index, start: 0, end: 100 })
    })
    return true
  } catch (error) {
    console.warn('[EChart] dataZoom reset failed; re-applying option instead.', error)
    try {
      chart.setOption(buildOption(), { notMerge: true, lazyUpdate: false })
    } catch (fallbackError) {
      console.error('[EChart] Could not restore chart view.', fallbackError)
    }
    return false
  }
}

// Clear + setOption replays the intro animation from the start. ECharts keeps
// the instance-level `click` / `finished` listeners across clear(), so the
// chart remains interactive and tooltips stay live after a replay.
function replay() {
  if (!chart || disposed || chart.isDisposed?.()) return false
  try {
    chart.clear()
    const option = buildOption()
    if (option) chart.setOption(option, { notMerge: true, lazyUpdate: false })
    return true
  } catch (error) {
    console.error('[EChart] Could not replay chart animation.', error)
    return false
  }
}

defineExpose({
  getChart: () => chart,
  resetZoom,
  replay,
})

// ---------------------------------------------------------------------------
// Lifecycle
// ---------------------------------------------------------------------------
onMounted(() => {
  if (!el.value) return

  prefersReducedMotion.value = readReducedMotion()
  if (typeof window !== 'undefined' && typeof window.matchMedia === 'function') {
    motionQuery = window.matchMedia('(prefers-reduced-motion: reduce)')
    if (typeof motionQuery.addEventListener === 'function') {
      motionQuery.addEventListener('change', handleMotionPreference)
    } else if (typeof motionQuery.addListener === 'function') {
      motionQuery.addListener(handleMotionPreference)
    }
  }

  chart = echarts.init(el.value, null, { renderer: 'canvas' })
  chart.on('click', handleChartClick)
  chart.on('finished', handleFinished)

  applyOption()
  attachResize()
  // Wait one frame so a flex / transitioning container has its final size.
  scheduleResize()
  // `finished` should arrive after the entry animation; a hidden tab or an
  // empty series can swallow it, so never leave consumers waiting forever.
  readyTimer = window.setTimeout(markReady, 2000)
})

watch(
  () => props.option,
  () => {
    applyOption()
  },
  { deep: true }
)

watch(
  () => props.autoResize,
  (enabled) => {
    if (enabled) attachResize()
    else detachResize()
  }
)

onBeforeUnmount(() => {
  disposed = true
  if (resizeFrame) window.cancelAnimationFrame(resizeFrame)
  resizeFrame = 0
  if (readyTimer) clearTimeout(readyTimer)
  readyTimer = 0
  detachResize()
  if (motionQuery) {
    if (typeof motionQuery.removeEventListener === 'function') {
      motionQuery.removeEventListener('change', handleMotionPreference)
    } else if (typeof motionQuery.removeListener === 'function') {
      motionQuery.removeListener(handleMotionPreference)
    }
    motionQuery = null
  }
  if (chart) {
    chart.off('click', handleChartClick)
    chart.off('finished', handleFinished)
    if (!chart.isDisposed?.()) chart.dispose()
    chart = null
  }
})
</script>

<template>
  <div
    ref="el"
    class="echart"
    role="img"
    :aria-label="resolvedAriaLabel"
    :style="{ width: '100%', height }"
  ></div>
</template>

<style scoped>
.echart {
  display: block;
  width: 100%;
  min-width: 0;
  min-height: 0;
  flex: 1 1 auto;
}
</style>
