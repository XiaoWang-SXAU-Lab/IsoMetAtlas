<script setup>
import { computed } from 'vue'
import {
  PhArrowsLeftRight,
  PhCheckCircle,
  PhInfo,
  PhTable,
} from '@phosphor-icons/vue'
import { workspace } from '../../store/workspace'
import { fmtInt, fmtNum, rangeFill } from '../../utils/format'

defineProps({ tab: { type: String, default: 'data' } })

const p = workspace.params.pairing
const peakMetrics = computed(() => workspace.results.peak?.metrics || {})
const qcMetrics = computed(() => workspace.results.qc?.metrics || {})
const passingFeatures = computed(() =>
  Math.round((peakMetrics.value.features || 31482) * ((qcMetrics.value.featuresPassingPct || 88.6) / 100)),
)
</script>

<template>
  <div v-if="tab === 'data'" class="sb-pane">
    <div class="sb-group">
      <div class="sb-group-title">Input features</div>
      <div class="sb-summary">
        <div class="sb-summary-head">
          <span class="sb-summary-title"><PhTable :size="14" weight="bold" aria-hidden="true" /> Post-QC feature table</span>
          <span class="sb-summary-tag">Step 03 output</span>
        </div>
        <div class="sb-summary-grid">
          <div class="sb-summary-cell"><span>Features passing QC</span><strong>{{ fmtInt(passingFeatures) }}</strong></div>
          <div class="sb-summary-cell"><span>Sample groups</span><strong>QC {{ workspace.samples.filter((s) => s.group === 'QC').length }} · C12 / C13</strong></div>
        </div>
      </div>
    </div>

    <div class="sb-group">
      <div class="sb-group-title">Labeling design</div>
      <div class="sb-summary">
        <div class="sb-summary-head">
          <span class="sb-summary-title"><PhArrowsLeftRight :size="14" weight="bold" aria-hidden="true" /> Isotope pair</span>
          <span class="sb-summary-tag">¹²C → ¹³C</span>
        </div>
        <div class="sb-readonly-row"><span>Light partner</span><strong>¹²C natural abundance</strong></div>
        <div class="sb-readonly-row"><span>Heavy partner</span><strong>¹³C uniform labeling</strong></div>
        <div class="sb-readonly-row"><span>Mass shift</span><strong class="mono">1.003355 Da × n</strong></div>
        <div class="sb-readonly-row"><span>Charge state</span><strong class="mono">z = 1</strong></div>
      </div>
      <div class="sb-info">
        <PhCheckCircle :size="14" weight="fill" aria-hidden="true" />
        <span>Each heavy feature is indexed at its predicted m/z for each label count. Only features that survived QC are eligible.</span>
      </div>
    </div>

    <div class="sb-group">
      <div class="sb-group-title">Evidence required</div>
      <div class="sb-options">
        <div class="sb-option is-on"><span class="sb-option-box" aria-hidden="true"><PhCheckCircle :size="14" weight="fill" /></span><span class="sb-option-copy"><strong>Exact mass shift</strong><small>Δm/z within {{ p.ppm }} ppm of n × 1.003355 Da</small></span></div>
        <div class="sb-option is-on"><span class="sb-option-box" aria-hidden="true"><PhCheckCircle :size="14" weight="fill" /></span><span class="sb-option-copy"><strong>Chromatographic co-elution</strong><small>Light / heavy apex within {{ p.rtWindow }} s</small></span></div>
        <div class="sb-option is-on"><span class="sb-option-box" aria-hidden="true"><PhCheckCircle :size="14" weight="fill" /></span><span class="sb-option-copy"><strong>MS2 mirror support</strong><small>Fragment-level cosine ≥ {{ fmtNum(p.minCosine, 2) }}</small></span></div>
      </div>
      <div class="sb-hint">Candidates failing a gate are kept in the table as explicit weaker classes — they are not silently discarded.</div>
    </div>

    <div class="sb-info">
      <PhInfo :size="14" weight="fill" aria-hidden="true" />
      <span>Selected example pair: <strong>P-0142</strong> — sucrose · light m/z 341.1089 / heavy 353.1492 · ¹³C₁₂.</span>
    </div>
  </div>

  <div v-else class="sb-pane">
    <div class="sb-group">
      <div class="sb-group-title">Labeling chemistry</div>
      <div class="sb-grid-2">
        <label class="sb-field">
          <span class="sb-label">Light label</span>
          <select v-model="p.lightLabel" class="sb-select" aria-label="Light label">
            <option>¹²C natural abundance</option>
          </select>
        </label>
        <label class="sb-field">
          <span class="sb-label">Heavy label</span>
          <select v-model="p.heavyLabel" class="sb-select" aria-label="Heavy label">
            <option>¹³C uniform labeling</option>
          </select>
        </label>
      </div>
      <div class="sb-field">
        <span class="sb-label">Expected heavy mass increment <small>per ¹³C</small></span>
        <input v-model.number="p.deltaMass" class="sb-input is-mono" type="number" step="0.000001" aria-label="Mass increment per heavy isotope" />
        <span class="sb-hint">The ¹³C – ¹²C mass difference used to build the heavy index.</span>
      </div>
      <div class="sb-grid-2">
        <label class="sb-field">
          <span class="sb-label">Charge state</span>
          <select v-model="p.charge" class="sb-select" aria-label="Charge state">
            <option>1+</option>
            <option>2+</option>
            <option>1+ & 2+</option>
          </select>
        </label>
        <label class="sb-field">
          <span class="sb-label">Max ¹³C labels</span>
          <select v-model.number="p.maxLabels" class="sb-select" aria-label="Maximum label count">
            <option :value="6">6</option>
            <option :value="9">9</option>
            <option :value="12">12</option>
            <option :value="15">15</option>
          </select>
        </label>
      </div>
    </div>

    <div class="sb-group">
      <div class="sb-group-title">Matching tolerances</div>
      <div class="sb-field">
        <div class="sb-range-head">
          <span class="sb-label">Mass tolerance</span>
          <span class="sb-range-value">{{ p.ppm }} <small>ppm</small></span>
        </div>
        <input v-model.number="p.ppm" class="sb-range" :style="rangeFill(p.ppm, 5, 20)" type="range" min="5" max="20" step="1" aria-label="Mass tolerance in ppm" />
        <div class="sb-range-scale"><span>5 ppm</span><span>20 ppm</span></div>
      </div>
      <div class="sb-field">
        <div class="sb-range-head">
          <span class="sb-label">RT window (apex Δ)</span>
          <span class="sb-range-value">{{ fmtNum(p.rtWindow, 1) }} <small>s</small></span>
        </div>
        <input v-model.number="p.rtWindow" class="sb-range" :style="rangeFill(p.rtWindow, 1, 12)" type="range" min="1" max="12" step="0.5" aria-label="Retention time window in seconds" />
        <div class="sb-range-scale"><span>1 s</span><span>12 s</span></div>
      </div>
      <div class="sb-field">
        <div class="sb-range-head">
          <span class="sb-label">Minimum enrichment</span>
          <span class="sb-range-value">{{ fmtNum(p.minEnrichment, 1) }} <small>×</small></span>
        </div>
        <input v-model.number="p.minEnrichment" class="sb-range" :style="rangeFill(p.minEnrichment, 1.1, 5)" type="range" min="1.1" max="5" step="0.1" aria-label="Minimum heavy to light enrichment" />
        <div class="sb-range-scale"><span>1.1×</span><span>5.0×</span></div>
      </div>
      <div class="sb-field">
        <div class="sb-range-head">
          <span class="sb-label">Minimum MS2 cosine</span>
          <span class="sb-range-value">{{ fmtNum(p.minCosine, 2) }}</span>
        </div>
        <input v-model.number="p.minCosine" class="sb-range" :style="rangeFill(p.minCosine, 0.5, 0.99)" type="range" min="0.5" max="0.99" step="0.01" aria-label="Minimum MS2 cosine similarity" />
        <div class="sb-range-scale"><span>0.50</span><span>0.99</span></div>
      </div>
    </div>

    <div class="sb-group">
      <div class="sb-group-title">Assignment rules</div>
      <label class="sb-field">
        <span class="sb-label">Pairing strategy</span>
        <select v-model="p.strategy" class="sb-select" aria-label="Pairing strategy">
          <option value="greedy">Greedy one-to-one · best cosine</option>
          <option value="all">All compatible pairs</option>
          <option value="hungarian">Optimal assignment (Hungarian)</option>
        </select>
        <span class="sb-hint">One-to-one prevents a single heavy feature from supporting several light candidates.</span>
      </label>
      <div class="sb-summary">
        <div class="sb-readonly-row"><span>Charge check</span><strong class="mono">{{ p.charge }}</strong></div>
        <div class="sb-readonly-row"><span>RT gate</span><strong class="mono">± {{ fmtNum(p.rtWindow, 1) }} s</strong></div>
        <div class="sb-readonly-row"><span>MS2 gate</span><strong class="mono">cos ≥ {{ fmtNum(p.minCosine, 2) }}</strong></div>
        <div class="sb-readonly-row"><span>Max labels</span><strong class="mono">{{ p.maxLabels }} ¹³C</strong></div>
      </div>
      <div class="sb-info">
        <PhArrowsLeftRight :size="14" weight="bold" aria-hidden="true" />
        <span>Evidence classes: high-confidence requires mass, RT and MS2 support; weaker candidates remain inspectable with their limiting gate.</span>
      </div>
    </div>
  </div>
</template>
