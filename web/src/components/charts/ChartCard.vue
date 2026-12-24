<script setup>
import { computed, ref, useId } from 'vue'
import {
  PhArrowCounterClockwise,
  PhArrowsOutCardinal,
  PhChartLine,
  PhCornersOut,
  PhMouseSimple,
} from '@phosphor-icons/vue'
import EChart from './EChart.vue'
import { openFigureViewer } from '../../composables/useFigureViewer'

const props = defineProps({
  title: { type: String, required: true },
  subtitle: { type: String, default: '' },
  option: { type: Object, required: true },
  height: { type: String, default: '340px' },
  zoomable: { type: Boolean, default: true },
  footnote: { type: String, default: '' },
  chartAriaLabel: { type: String, default: '' },
  badge: { type: String, default: '' },
  dense: { type: Boolean, default: false },
})

const emit = defineEmits(['chart-click', 'ready'])

const headingId = useId()
const chartRef = ref(null)
const expandButtonEl = ref(null)

const hasOption = computed(() => Boolean(props.option) && typeof props.option === 'object')
const chartLabel = computed(
  () => props.chartAriaLabel || `${props.title} — interactive chart`
)
// Axis zoom charts get "Reset axes"; roam / layout charts (e.g. the network
// graph, which has no dataZoom) restore their view via re-applying the option.
const hasDataZoom = computed(() => {
  const zoom = props.option?.dataZoom
  return Array.isArray(zoom) ? zoom.length > 0 : Boolean(zoom)
})
const resetLabel = computed(() => (hasDataZoom.value ? 'Reset axes' : 'Reset view'))
const zoomHint = computed(() =>
  hasDataZoom.value ? 'Wheel / drag to zoom both axes' : 'Scroll to zoom · drag to pan'
)

function handleReset() {
  chartRef.value?.resetZoom()
}

function handleReplay() {
  chartRef.value?.replay()
}

function handleExpand() {
  if (!hasOption.value) return
  openFigureViewer({
    title: props.title,
    subtitle: props.subtitle || '',
    option: props.option,
    zoomable: props.zoomable,
    origin: expandButtonEl.value,
  })
}

defineExpose({
  getChart: () => chartRef.value?.getChart?.() ?? null,
  resetZoom: handleReset,
  replay: handleReplay,
})
</script>

<template>
  <article
    class="chart-card"
    :class="{ 'chart-card--dense': dense }"
    :aria-labelledby="headingId"
  >
    <header class="card-head">
      <div class="head-lead">
        <span class="figure-glyph" aria-hidden="true">
          <PhChartLine :size="17" weight="bold" />
        </span>
        <div class="head-copy">
          <div class="title-line">
            <h3 :id="headingId" class="card-title">{{ title }}</h3>
            <span v-if="badge" class="card-badge">
              <span class="badge-dot" aria-hidden="true"></span>{{ badge }}
            </span>
          </div>
          <p v-if="subtitle" class="card-subtitle">{{ subtitle }}</p>
        </div>
      </div>

      <div class="head-actions" role="group" aria-label="Chart controls">
        <button
          v-if="zoomable"
          type="button"
          class="action-btn"
          :title="resetLabel"
          :aria-label="resetLabel"
          @click="handleReset"
        >
          <PhArrowsOutCardinal :size="16" aria-hidden="true" />
        </button>
        <button
          type="button"
          class="action-btn"
          title="Replay animation"
          aria-label="Replay animation"
          @click="handleReplay"
        >
          <PhArrowCounterClockwise :size="16" aria-hidden="true" />
        </button>
        <span class="action-sep" aria-hidden="true"></span>
        <button
          ref="expandButtonEl"
          type="button"
          class="action-btn action-btn--expand"
          title="Expand to full screen"
          aria-label="Expand to full screen"
          aria-haspopup="dialog"
          @click="handleExpand"
        >
          <PhCornersOut :size="17" weight="bold" aria-hidden="true" />
        </button>
      </div>
    </header>

    <div v-if="$slots.legend" class="card-legend">
      <slot name="legend" />
    </div>

    <div class="chart-wrap">
      <EChart
        v-if="hasOption"
        ref="chartRef"
        :option="option"
        :height="height"
        :aria-label="chartLabel"
        @chart-click="emit('chart-click', $event)"
        @ready="emit('ready')"
      />
      <div v-else class="chart-placeholder" :style="{ height }">
        <PhChartLine :size="22" aria-hidden="true" />
        <span>No chart data available</span>
      </div>
    </div>

    <footer v-if="footnote || zoomable || $slots.footer" class="card-foot">
      <div v-if="footnote || $slots.footer" class="foot-meta">
        <p v-if="footnote" class="footnote">{{ footnote }}</p>
        <slot name="footer" />
      </div>
      <p v-if="zoomable && !$slots.footer" class="zoom-hint">
        <PhMouseSimple :size="13" aria-hidden="true" />
        <span>{{ zoomHint }}</span>
      </p>
    </footer>
  </article>
</template>

<style scoped>
.chart-card {
  --card-pad-x: 20px;
  position: relative;
  display: flex;
  flex-direction: column;
  min-width: 0;
  color: var(--ink);
  background: var(--surface);
  border: 1px solid var(--line);
  border-radius: 12px;
  box-shadow: var(--shadow-card);
  overflow: hidden;
  isolation: isolate;
  transition:
    border-color 180ms var(--ease-standard),
    box-shadow 220ms var(--ease-out);
}

/* Fine instrument-style top hairline: teal fading into warm paper. */
.chart-card::before {
  content: '';
  position: absolute;
  inset: 0 0 auto 0;
  height: 2px;
  z-index: 2;
  pointer-events: none;
  background: linear-gradient(
    90deg,
    var(--teal-deep) 0%,
    var(--teal) 10%,
    var(--teal-bright) 30%,
    rgba(96, 165, 250, 0.18) 58%,
    rgba(96, 165, 250, 0) 100%
  );
}

.chart-card:hover {
  border-color: var(--line-strong);
  box-shadow:
    0 1px 2px rgba(15, 27, 51, 0.05),
    0 22px 44px -28px rgba(15, 27, 51, 0.34);
}

/* --------------------------------------------------------------------------
   Header
-------------------------------------------------------------------------- */
.card-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 10px 14px;
  padding: 16px 14px 10px var(--card-pad-x);
}

.head-lead {
  display: flex;
  align-items: flex-start;
  gap: 11px;
  min-width: 0;
  flex: 1 1 auto;
}

.figure-glyph {
  display: grid;
  place-items: center;
  flex: none;
  width: 34px;
  height: 34px;
  margin-top: 1px;
  color: var(--teal-deep);
  background: linear-gradient(160deg, #ffffff 0%, var(--teal-soft) 100%);
  border: 1px solid rgba(37, 99, 235, 0.18);
  border-radius: 8px;
  box-shadow: none;
}

.head-copy {
  display: flex;
  flex-direction: column;
  gap: 3px;
  min-width: 0;
}

.title-line {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 5px 9px;
  min-width: 0;
}

.card-title {
  margin: 0;
  color: var(--ink-strong);
  font-size: 15.5px;
  font-weight: 740;
  letter-spacing: -0.018em;
  line-height: 1.32;
  overflow-wrap: anywhere;
}

.card-badge {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  height: 21px;
  padding: 0 8px;
  color: var(--teal-deep);
  background: var(--teal-wash);
  border: 1px solid rgba(37, 99, 235, 0.16);
  border-radius: var(--radius-pill);
  font-family: var(--font-mono);
  font-size: 9px;
  font-weight: 600;
  letter-spacing: 0.07em;
  line-height: 1;
  text-transform: uppercase;
  white-space: nowrap;
}

.badge-dot {
  width: 4px;
  height: 4px;
  flex: none;
  border-radius: 50%;
  background: var(--teal);
}

.card-subtitle {
  margin: 0;
  max-width: 78ch;
  color: var(--muted);
  font-size: 12px;
  font-weight: 500;
  line-height: 1.5;
  letter-spacing: 0.002em;
  overflow-wrap: anywhere;
}

/* --------------------------------------------------------------------------
   Header controls — reset / replay stay quiet until hover; expand is the
   rightmost, always-visible teal affordance.
-------------------------------------------------------------------------- */
.head-actions {
  display: flex;
  align-items: center;
  flex: none;
  gap: 3px;
  margin-right: -2px;
}

.action-btn {
  display: inline-grid;
  place-items: center;
  flex: none;
  width: 34px;
  height: 34px;
  padding: 0;
  color: var(--muted);
  background: transparent;
  border: 1px solid transparent;
  border-radius: 10px;
  cursor: pointer;
  appearance: none;
  -webkit-tap-highlight-color: transparent;
  transition:
    background-color 140ms var(--ease-standard),
    border-color 140ms var(--ease-standard),
    color 140ms var(--ease-standard),
    box-shadow 160ms var(--ease-standard),
    transform 110ms var(--ease-out);
}

.action-btn:hover {
  color: var(--ink-strong);
  background: var(--surface-muted);
  border-color: var(--line);
}

.action-btn:active {
  transform: scale(0.96);
}

.action-btn:focus-visible {
  outline: none;
  color: var(--ink-strong);
  background: var(--surface);
  border-color: var(--teal);
  box-shadow: var(--focus-ring);
}

.action-btn--expand {
  margin-left: 2px;
  color: var(--teal-deep);
  background: var(--teal-soft);
  border-color: rgba(37, 99, 235, 0.2);
  box-shadow: inset 0 1px 0 rgba(255, 255, 255, 0.55);
}

.action-btn--expand:hover {
  color: #ffffff;
  background: var(--teal);
  border-color: var(--teal-deep);
  box-shadow:
    0 8px 16px -8px rgba(37, 99, 235, 0.6),
    inset 0 1px 0 rgba(255, 255, 255, 0.18);
}

.action-btn--expand:focus-visible {
  color: #ffffff;
  background: var(--teal);
  border-color: var(--teal-deep);
  box-shadow: 0 0 0 3px rgba(96, 165, 250, 0.42);
}

.action-sep {
  flex: none;
  width: 1px;
  height: 18px;
  margin: 0 3px 0 2px;
  background: var(--line);
}

/* --------------------------------------------------------------------------
   Legend slot + chart
-------------------------------------------------------------------------- */
.card-legend {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px 14px;
  padding: 0 var(--card-pad-x) 8px;
  color: var(--ink-soft);
  font-size: 11.5px;
  line-height: 1.4;
}

.chart-wrap {
  position: relative;
  min-width: 0;
  padding: 0 8px 2px;
}

.chart-placeholder {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 8px;
  color: var(--faint);
  font-size: 12px;
  background: repeating-linear-gradient(
    -45deg,
    rgba(15, 27, 51, 0.022) 0 8px,
    transparent 8px 16px
  );
  border-radius: 12px;
}

/* --------------------------------------------------------------------------
   Footer — insight note on the left, quiet interaction hint on the right.
-------------------------------------------------------------------------- */
.card-foot {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 6px 18px;
  margin-top: auto;
  padding: 9px var(--card-pad-x) 11px;
  background: linear-gradient(180deg, rgba(241, 245, 249, 0.25), rgba(241, 245, 249, 0.68));
  border-top: 1px solid var(--line);
}

.foot-meta {
  display: flex;
  flex-direction: column;
  gap: 4px;
  flex: 1 1 220px;
  min-width: 0;
}

.footnote {
  position: relative;
  margin: 0;
  padding-left: 11px;
  color: var(--ink-soft);
  font-size: 11.5px;
  line-height: 1.5;
  overflow-wrap: anywhere;
}

.footnote::before {
  content: '';
  position: absolute;
  top: 5px;
  left: 0;
  width: 5px;
  height: 5px;
  background: var(--teal);
  border-radius: 1.5px;
  opacity: 0.9;
  transform: rotate(45deg);
}

.zoom-hint {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  margin: 0 0 0 auto;
  color: var(--faint);
  font-size: 10.5px;
  font-weight: 600;
  line-height: 1.4;
  letter-spacing: 0.008em;
  white-space: nowrap;
  transition: color 160ms var(--ease-standard);
}

.zoom-hint svg {
  flex: none;
  opacity: 0.9;
}

.chart-card:hover .zoom-hint {
  color: var(--muted);
}

/* --------------------------------------------------------------------------
   Dense header variant
-------------------------------------------------------------------------- */
.chart-card--dense .card-head {
  padding: 11px 12px 7px 16px;
  gap: 8px 10px;
}

.chart-card--dense .head-lead {
  gap: 9px;
}

.chart-card--dense .figure-glyph {
  width: 28px;
  height: 28px;
  border-radius: 8px;
}

.chart-card--dense .card-title {
  font-size: 14px;
}

.chart-card--dense .card-subtitle {
  font-size: 11.5px;
}

.chart-card--dense .card-legend {
  padding-right: 16px;
  padding-left: 16px;
}

.chart-card--dense .card-foot {
  padding: 7px 16px 8px;
}

/* --------------------------------------------------------------------------
   Small screens + reduced motion
-------------------------------------------------------------------------- */
@media (max-width: 560px) {
  .chart-card {
    --card-pad-x: 15px;
    border-radius: 12px;
  }

  .card-head {
    gap: 6px 8px;
    padding: 13px 12px 9px var(--card-pad-x);
  }

  .head-lead {
    gap: 8px;
  }

  .figure-glyph {
    width: 28px;
    height: 28px;
    border-radius: 8px;
  }

  .head-actions {
    gap: 1px;
  }

  .action-btn {
    width: 32px;
    height: 32px;
    border-radius: 9px;
  }

  .action-sep {
    margin: 0 2px;
  }

  .card-title {
    font-size: 14px;
  }

  .card-subtitle {
    font-size: 11.5px;
  }

  .zoom-hint {
    white-space: normal;
  }
}

@media (prefers-reduced-motion: reduce) {
  .chart-card,
  .action-btn,
  .zoom-hint {
    transition: none;
  }
}
</style>
