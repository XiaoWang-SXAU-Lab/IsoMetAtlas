<script setup>
import { computed } from 'vue'
import {
  PhCheckCircle,
  PhGraph,
  PhInfo,
  PhTable,
} from '@phosphor-icons/vue'
import { workspace } from '../../store/workspace'
import { fmtInt, fmtNum, rangeFill } from '../../utils/format'

defineProps({ tab: { type: String, default: 'data' } })

const p = workspace.params.network
const layers = [
  { id: 'Isotope', label: 'Isotope relationships', detail: '¹²C / ¹³C pairs from Step 04' },
  { id: 'Adduct', label: 'Adduct & neutral-mass links', detail: '[M−H]⁻, [M+Cl]⁻, [M+FA−H]⁻, [2M−H]⁻ …' },
  { id: 'ISF', label: 'In-source fragments', detail: 'Co-eluting ions that share a plausible parent' },
  { id: 'Recurrent ion', label: 'Recurrent ions', detail: 'Keep as a separate layer — never merged' },
]
const pairingMetrics = computed(() => workspace.results.pairing?.metrics || {})
const peakMetrics = computed(() => workspace.results.peak?.metrics || {})

function isLayerOn(id) {
  return p.layers.includes(id)
}

function toggleLayer(id) {
  if (isLayerOn(id)) {
    if (id === 'Recurrent ion') p.includeRecurrent = false
    p.layers = p.layers.filter((entry) => entry !== id)
  } else {
    p.layers = [...p.layers, id]
    if (id === 'Recurrent ion') p.includeRecurrent = true
  }
}
</script>

<template>
  <div v-if="tab === 'data'" class="sb-pane">
    <div class="sb-group">
      <div class="sb-group-title">Input evidence</div>
      <div class="sb-summary">
        <div class="sb-summary-head">
          <span class="sb-summary-title"><PhTable :size="14" weight="bold" aria-hidden="true" /> Consensus features + pairs</span>
          <span class="sb-summary-tag">Steps 02–04</span>
        </div>
        <div class="sb-summary-grid">
          <div class="sb-summary-cell"><span>Consensus features</span><strong>{{ fmtInt(peakMetrics.features || 31482) }}</strong></div>
          <div class="sb-summary-cell"><span>High-confidence pairs</span><strong>{{ fmtInt(pairingMetrics.highConfidence || 1106) }}</strong></div>
        </div>
      </div>
    </div>

    <div class="sb-group">
      <div class="sb-group-title">Evidence layers</div>
      <div class="sb-options">
        <button
          v-for="layer in layers"
          :key="layer.id"
          type="button"
          role="checkbox"
          :aria-checked="isLayerOn(layer.id)"
          class="sb-option"
          :class="{ 'is-on': isLayerOn(layer.id) }"
          @click="toggleLayer(layer.id)"
        >
          <span class="sb-option-box" aria-hidden="true">
            <PhCheckCircle v-if="isLayerOn(layer.id)" :size="14" weight="fill" />
          </span>
          <span class="sb-option-copy">
            <strong>{{ layer.label }}</strong>
            <small>{{ layer.detail }}</small>
          </span>
        </button>
      </div>
      <div class="sb-hint">All pair-compatible adduct components are built without collapsing related ions; ISF and recurrent ions stay labelled.</div>
    </div>

    <div class="sb-group">
      <div class="sb-group-title">Sample matrix for co-elution</div>
      <div class="sb-summary">
        <div class="sb-readonly-row"><span>Biological runs</span><strong class="mono">18 · C12 / C13</strong></div>
        <div class="sb-readonly-row"><span>QC reference runs</span><strong class="mono">7 pooled QC</strong></div>
        <div class="sb-readonly-row"><span>Blank runs</span><strong class="mono">3 · excluded from r</strong></div>
        <div class="sb-readonly-row"><span>Correlation basis</span><strong>log₂ peak areas</strong></div>
      </div>
      <div class="sb-info">
        <PhGraph :size="14" weight="bold" aria-hidden="true" />
        <span>Edges need shared sample support, RT proximity and a plausible neutral-mass relationship. Recurrent ions stay separate even when they co-elute.</span>
      </div>
    </div>

    <div class="sb-info">
      <PhCheckCircle :size="14" weight="fill" aria-hidden="true" />
      <span>Every network node keeps its source feature id, m/z and RT so components can be traced back to Step 04 evidence.</span>
    </div>
  </div>

  <div v-else class="sb-pane">
    <div class="sb-group">
      <div class="sb-group-title">Co-elution gates</div>
      <div class="sb-field">
        <div class="sb-range-head">
          <span class="sb-label">RT tolerance</span>
          <span class="sb-range-value">{{ fmtNum(p.rtTolerance, 1) }} <small>s</small></span>
        </div>
        <input v-model.number="p.rtTolerance" class="sb-range" :style="rangeFill(p.rtTolerance, 1, 10)" type="range" min="1" max="10" step="0.5" aria-label="Retention time tolerance in seconds" />
        <div class="sb-range-scale"><span>1 s</span><span>10 s</span></div>
      </div>
      <div class="sb-field">
        <div class="sb-range-head">
          <span class="sb-label">Minimum correlation</span>
          <span class="sb-range-value">{{ fmtNum(p.correlation, 2) }}</span>
        </div>
        <input v-model.number="p.correlation" class="sb-range" :style="rangeFill(p.correlation, 0.7, 0.99)" type="range" min="0.7" max="0.99" step="0.01" aria-label="Minimum co-elution correlation" />
        <div class="sb-range-scale"><span>0.70</span><span>0.99</span></div>
      </div>
      <div class="sb-field">
        <div class="sb-range-head">
          <span class="sb-label">Minimum shared samples</span>
          <span class="sb-range-value">{{ p.minShared }} <small>runs</small></span>
        </div>
        <input v-model.number="p.minShared" class="sb-range" :style="rangeFill(p.minShared, 3, 18)" type="range" min="3" max="18" step="1" aria-label="Minimum shared samples for a correlation edge" />
        <div class="sb-range-scale"><span>3</span><span>18</span></div>
      </div>
    </div>

    <div class="sb-group">
      <div class="sb-group-title">Neutral mass compatibility</div>
      <div class="sb-field">
        <div class="sb-range-head">
          <span class="sb-label">Neutral mass tolerance</span>
          <span class="sb-range-value">{{ p.neutralMassPpm }} <small>ppm</small></span>
        </div>
        <input v-model.number="p.neutralMassPpm" class="sb-range" :style="rangeFill(p.neutralMassPpm, 3, 20)" type="range" min="3" max="20" step="1" aria-label="Neutral mass tolerance in ppm" />
        <div class="sb-range-scale"><span>3 ppm</span><span>20 ppm</span></div>
      </div>
      <div class="sb-grid-2">
        <label class="sb-field">
          <span class="sb-label">Min component size</span>
          <select v-model.number="p.minComponent" class="sb-select" aria-label="Minimum component size">
            <option :value="2">2 features</option>
            <option :value="3">3 features</option>
            <option :value="4">4 features</option>
            <option :value="5">5 features</option>
          </select>
        </label>
        <label class="sb-field">
          <span class="sb-label">Max nodes / component</span>
          <select v-model.number="p.maxNodes" class="sb-select" aria-label="Maximum nodes per component">
            <option :value="20">20</option>
            <option :value="40">40</option>
            <option :value="60">60</option>
            <option :value="80">80</option>
          </select>
        </label>
      </div>
    </div>

    <div class="sb-group">
      <div class="sb-group-title">Network layers</div>
      <div class="sb-toggle-row">
        <span class="sb-toggle-copy"><strong>Keep recurrent ions separate</strong><small>Do not merge them into adduct or isotope components.</small></span>
        <button class="sb-switch" :class="{ 'is-on': p.includeRecurrent }" type="button" role="switch" :aria-checked="p.includeRecurrent" aria-label="Include recurrent ions" @click="p.includeRecurrent = !p.includeRecurrent"></button>
      </div>
      <div class="sb-summary">
        <div class="sb-readonly-row"><span>RT gate</span><strong class="mono">± {{ fmtNum(p.rtTolerance, 1) }} s</strong></div>
        <div class="sb-readonly-row"><span>Correlation gate</span><strong class="mono">r ≥ {{ fmtNum(p.correlation, 2) }}</strong></div>
        <div class="sb-readonly-row"><span>Shared support</span><strong class="mono">≥ {{ p.minShared }} runs</strong></div>
        <div class="sb-readonly-row"><span>Mass gate</span><strong class="mono">± {{ p.neutralMassPpm }} ppm</strong></div>
      </div>
      <div class="sb-info">
        <PhInfo :size="14" weight="fill" aria-hidden="true" />
        <span>Components are descriptive groupings of related ions, not metabolite identities. A component can contain several co-eluting candidates.</span>
      </div>
    </div>
  </div>
</template>
