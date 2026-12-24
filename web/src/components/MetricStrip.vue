<script setup>
import { computed } from 'vue'
import {
  PhArrowRight,
  PhArrowsLeftRight,
  PhClock,
  PhFile,
  PhFlask,
  PhGraph,
  PhHeartbeat,
  PhPath,
  PhShieldCheck,
  PhSlidersHorizontal,
  PhSparkle,
  PhTarget,
  PhTreeStructure,
  PhUsersThree,
  PhWaveform,
} from '@phosphor-icons/vue'

const props = defineProps({
  items: { type: Array, required: true },
  label: { type: String, default: 'Key results' },
})

const icons = {
  arrow: PhArrowRight,
  clock: PhClock,
  file: PhFile,
  flask: PhFlask,
  graph: PhGraph,
  heartbeat: PhHeartbeat,
  pair: PhArrowsLeftRight,
  path: PhPath,
  pulse: PhHeartbeat,
  shield: PhShieldCheck,
  sliders: PhSlidersHorizontal,
  sparkle: PhSparkle,
  target: PhTarget,
  tree: PhTreeStructure,
  users: PhUsersThree,
  waveform: PhWaveform,
}

const cards = computed(() =>
  props.items.map((item) => ({
    ...item,
    tone: item.tone || 'teal',
    iconComponent: icons[item.icon] || PhSparkle,
  })),
)
</script>

<template>
  <section class="metric-strip" :aria-label="label">
    <article v-for="item in cards" :key="item.label" class="metric-card" :class="'tone-' + item.tone">
      <div class="metric-top">
        <span class="metric-label">{{ item.label }}</span>
        <span class="metric-icon" aria-hidden="true">
          <component :is="item.iconComponent" :size="16" :weight="item.iconWeight || 'bold'" />
        </span>
      </div>
      <div class="metric-value-row">
        <span class="metric-value" :class="{ 'is-text': String(item.value).length > 9 }">{{ item.value }}</span>
        <span v-if="item.unit" class="metric-unit">{{ item.unit }}</span>
        <span v-if="item.trend" class="metric-trend" :class="'trend-' + (item.trendTone || 'neutral')">
          {{ item.trend }}
        </span>
      </div>
      <p v-if="item.caption" class="metric-caption">{{ item.caption }}</p>
    </article>
  </section>
</template>

<style scoped>
.metric-strip {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(198px, 1fr));
  gap: 12px;
}

.metric-card {
  --tone: var(--teal);
  --tone-soft: var(--teal-soft);
  position: relative;
  display: flex;
  flex-direction: column;
  justify-content: space-between;
  min-height: 108px;
  overflow: hidden;
  border: 1px solid var(--line);
  border-radius: 12px;
  background: var(--surface);
  padding: 13px 15px 12px;
  box-shadow: 0 1px 2px rgba(15, 27, 51, 0.04);
  transition:
    border-color 160ms ease,
    box-shadow 160ms ease,
    transform 160ms var(--ease-out);
}

.metric-card::before {
  content: '';
  position: absolute;
  inset: 0 auto 0 0;
  width: 3px;
  background: var(--tone);
  opacity: 0.9;
}

.metric-card:hover {
  border-color: var(--line-strong);
  box-shadow: 0 1px 2px rgba(15, 27, 51, 0.04), 0 18px 32px -24px rgba(15, 27, 51, 0.28);
  transform: translateY(-1px);
}

.metric-card.tone-teal {
  --tone: var(--teal);
  --tone-soft: var(--teal-soft);
}

.metric-card.tone-orange {
  --tone: var(--orange);
  --tone-soft: var(--orange-soft);
}

.metric-card.tone-gold,
.metric-card.tone-warning {
  --tone: var(--gold);
  --tone-soft: var(--gold-soft);
}

.metric-card.tone-violet {
  --tone: var(--violet);
  --tone-soft: var(--violet-soft);
}

.metric-card.tone-sky {
  --tone: var(--sky);
  --tone-soft: var(--sky-soft);
}

.metric-card.tone-rose {
  --tone: var(--rose);
  --tone-soft: var(--rose-soft);
}

.metric-card.tone-green {
  --tone: var(--green);
  --tone-soft: var(--green-soft);
}

.metric-card.tone-navy {
  --tone: var(--ink);
  --tone-soft: #f1f5f9;
}

.metric-top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.metric-label {
  color: var(--muted);
  font-size: 10px;
  font-weight: 720;
  letter-spacing: 0.075em;
  line-height: 1.35;
  text-transform: uppercase;
}

.metric-icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex: none;
  width: 28px;
  height: 28px;
  border-radius: 8px;
  background: var(--tone-soft);
  color: var(--tone);
}

.metric-value-row {
  display: flex;
  align-items: baseline;
  flex-wrap: wrap;
  gap: 4px 6px;
  margin-top: 4px;
}

.metric-value {
  color: var(--ink-strong);
  font-size: 29px;
  font-weight: 680;
  font-variant-numeric: tabular-nums lining-nums;
  letter-spacing: -0.045em;
  line-height: 1.15;
}

.metric-value.is-text {
  font-size: 23px;
  letter-spacing: -0.035em;
}

.metric-unit {
  margin-bottom: 2px;
  color: var(--muted);
  font-size: 10.5px;
  font-weight: 600;
}

.metric-trend {
  align-self: center;
  margin-left: 2px;
  border-radius: var(--radius-pill);
  padding: 2px 6px;
  font-size: 9px;
  font-weight: 720;
  line-height: 1.4;
  letter-spacing: 0.01em;
  white-space: nowrap;
}

.metric-trend.trend-good {
  background: var(--success-soft);
  color: var(--success);
}

.metric-trend.trend-warn {
  background: var(--warning-soft);
  color: var(--warning);
}

.metric-trend.trend-bad {
  background: var(--danger-soft);
  color: var(--danger);
}

.metric-trend.trend-teal {
  background: var(--teal-soft);
  color: var(--teal-deep);
}

.metric-trend.trend-neutral {
  background: var(--surface-sunken);
  color: var(--muted);
}

.metric-caption {
  margin-top: 6px;
  color: var(--muted);
  font-size: 10.5px;
  line-height: 1.48;
}

@media (max-width: 560px) {
  .metric-strip {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 9px;
  }

  .metric-card {
    min-height: 102px;
    padding: 11px 11px 10px;
    border-radius: 13px;
  }

  .metric-value {
    font-size: 24px;
  }

  .metric-label {
    font-size: 9px;
  }

  .metric-icon {
    width: 23px;
    height: 23px;
    border-radius: 7px;
  }

  .metric-caption {
    font-size: 9.5px;
  }
}
</style>
