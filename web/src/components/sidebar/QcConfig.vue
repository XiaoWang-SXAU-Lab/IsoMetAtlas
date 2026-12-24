<script setup>
import { computed } from 'vue'
import {
  PhCheckCircle,
  PhInfo,
  PhPulse,
  PhShieldCheck,
  PhTable,
} from '@phosphor-icons/vue'
import { workspace } from '../../store/workspace'
import { fmtInt, rangeFill } from '../../utils/format'

defineProps({ tab: { type: String, default: 'data' } })

const p = workspace.params.qc
const groups = ['Blank', 'IS', 'QC', 'C12', 'C13']
const groupTone = { Blank: '#94a3b8', IS: '#60a5fa', QC: '#254a8c', C12: '#2563eb', C13: '#f59e0b' }
const groupCounts = computed(() => {
  const counts = {}
  for (const s of workspace.samples) counts[s.group] = (counts[s.group] || 0) + 1
  return counts
})
const peakMetrics = computed(() => workspace.results.peak?.metrics || {})
const qcMetrics = computed(() => workspace.results.qc?.metrics || {})

function isOn(group) {
  return p.groups.includes(group)
}

function toggleGroup(group) {
  if (isOn(group)) {
    if (p.groups.length <= 1) return
    p.groups = p.groups.filter((g) => g !== group)
  } else {
    p.groups = [...p.groups, group]
  }
}
</script>

<template>
  <div v-if="tab === 'data'" class="sb-pane">
    <div class="sb-group">
      <div class="sb-group-title">Feature table</div>
      <div class="sb-summary">
        <div class="sb-summary-head">
          <span class="sb-summary-title"><PhTable :size="14" weight="bold" aria-hidden="true" /> Peak matrix · post Step 02</span>
          <span class="sb-summary-tag">negative mode</span>
        </div>
        <div class="sb-summary-grid">
          <div class="sb-summary-cell"><span>Consensus features</span><strong>{{ fmtInt(peakMetrics.features || 31482) }}</strong></div>
          <div class="sb-summary-cell"><span>Samples</span><strong>{{ workspace.samples.length }} · {{ p.groups.length }} groups</strong></div>
        </div>
      </div>
    </div>

    <div class="sb-group">
      <div class="sb-group-title">Sample groups in QC</div>
      <div class="sb-options">
        <button
          v-for="group in groups"
          :key="group"
          type="button"
          role="checkbox"
          :aria-checked="isOn(group)"
          class="sb-option"
          :class="{ 'is-on': isOn(group) }"
          @click="toggleGroup(group)"
        >
          <span class="sb-option-box" aria-hidden="true">
            <PhCheckCircle v-if="isOn(group)" :size="14" weight="fill" />
          </span>
          <span class="sb-option-copy">
            <strong>{{ { Blank: 'Process blank', IS: 'Internal standard', QC: 'Pooled QC', C12: '¹²C light', C13: '¹³C heavy' }[group] }}</strong>
            <small>{{ groupCounts[group] || 0 }} injections</small>
          </span>
          <span class="swatch" :style="{ background: groupTone[group] }" aria-hidden="true"></span>
        </button>
      </div>
      <div class="sb-hint">Blanks stay in the feature table as a background layer but are never used as alignment anchors.</div>
    </div>

    <div class="sb-group">
      <div class="sb-group-title">QC anchor runs</div>
      <div class="sb-summary">
        <div class="sb-readonly-row"><span>Pooled QC</span><strong class="mono">QC_01 – QC_07</strong></div>
        <div class="sb-readonly-row"><span>Blank series</span><strong class="mono">BK_01 – BK_03</strong></div>
        <div class="sb-readonly-row"><span>Internal standard</span><strong class="mono">ISNEG</strong></div>
        <div class="sb-readonly-row"><span>Excluded samples</span><strong>none</strong></div>
      </div>
      <div class="sb-info">
        <PhShieldCheck :size="14" weight="fill" aria-hidden="true" />
        <span>QC gates look for <strong>reproducibility</strong> (QC–QC correlation, feature CV), <strong>carryover</strong> (blank / QC ratio) and <strong>drift</strong> (injection order).</span>
      </div>
    </div>

    <div class="sb-info">
      <PhCheckCircle :size="14" weight="fill" aria-hidden="true" />
      <span>Only features that pass the QC gate are eligible for isotope pairing. Flagged samples stay in the report for review.</span>
    </div>
  </div>

  <div v-else class="sb-pane">
    <div class="sb-group">
      <div class="sb-group-title">Assessment</div>
      <div class="sb-field">
        <span class="sb-label">QC scope</span>
        <div class="sb-segmented sb-segmented-wide" role="group" aria-label="QC scope">
          <button type="button" :class="{ 'is-active': p.qcMode === 'qc' }" @click="p.qcMode = 'qc'">QC-anchored</button>
          <button type="button" :class="{ 'is-active': p.qcMode === 'global' }" @click="p.qcMode = 'global'">All samples</button>
        </div>
        <span class="sb-hint">QC-anchored compares each biological run to pooled QC; all-sample mode adds between-group variance.</span>
      </div>
      <label class="sb-field">
        <span class="sb-label">Normalisation</span>
        <select v-model="p.normalization" class="sb-select" aria-label="Normalisation method">
          <option value="none">None · raw peak area</option>
          <option value="pqn">Probabilistic quotient (PQN)</option>
          <option value="median">Median normalisation</option>
          <option value="tic">Total ion current</option>
        </select>
      </label>
    </div>

    <div class="sb-group">
      <div class="sb-group-title">QC gates</div>
      <div class="sb-field">
        <div class="sb-range-head">
          <span class="sb-label">Max feature RSD</span>
          <span class="sb-range-value">{{ p.rsdThreshold }} <small>%</small></span>
        </div>
        <input v-model.number="p.rsdThreshold" class="sb-range" :style="rangeFill(p.rsdThreshold, 5, 40)" type="range" min="5" max="40" step="1" aria-label="Maximum feature relative standard deviation" />
        <div class="sb-range-scale"><span>5%</span><span>40%</span></div>
      </div>

      <div class="sb-field">
        <div class="sb-range-head">
          <span class="sb-label">Max blank / QC ratio</span>
          <span class="sb-range-value">{{ Math.round(p.blankRatio * 100) }} <small>%</small></span>
        </div>
        <input v-model.number="p.blankRatio" class="sb-range" :style="rangeFill(p.blankRatio, 0.05, 0.5)" type="range" min="0.05" max="0.5" step="0.01" aria-label="Maximum blank to QC ratio" />
        <div class="sb-range-scale"><span>5%</span><span>50%</span></div>
      </div>

      <div class="sb-field">
        <div class="sb-range-head">
          <span class="sb-label">Minimum intensity</span>
          <span class="sb-range-value">{{ fmtInt(p.minIntensity) }} <small>counts</small></span>
        </div>
        <input v-model.number="p.minIntensity" class="sb-range" :style="rangeFill(p.minIntensity, 1000, 50000)" type="range" min="1000" max="50000" step="1000" aria-label="Minimum feature intensity" />
        <div class="sb-range-scale"><span>1,000</span><span>50,000</span></div>
      </div>

      <div class="sb-field">
        <div class="sb-range-head">
          <span class="sb-label">Outlier z-score</span>
          <span class="sb-range-value">{{ p.outlierZ }} <small>σ</small></span>
        </div>
        <input v-model.number="p.outlierZ" class="sb-range" :style="rangeFill(p.outlierZ, 2, 5)" type="range" min="2" max="5" step="0.5" aria-label="Outlier z-score threshold" />
        <div class="sb-range-scale"><span>2σ</span><span>5σ</span></div>
      </div>
    </div>

    <div class="sb-group">
      <div class="sb-group-title">Current thresholds</div>
      <div class="sb-summary">
        <div class="sb-readonly-row"><span>Feature RSD gate</span><strong class="mono">≤ {{ p.rsdThreshold }}%</strong></div>
        <div class="sb-readonly-row"><span>Blank carryover</span><strong class="mono">≤ {{ Math.round(p.blankRatio * 100) }}%</strong></div>
        <div class="sb-readonly-row"><span>QC drift band</span><strong class="mono">±10%</strong></div>
        <div class="sb-readonly-row"><span>Median QC corr.</span><strong class="mono">≥ 0.900</strong></div>
      </div>
      <div class="sb-info">
        <PhPulse :size="14" weight="bold" aria-hidden="true" />
        <span>Reported QC summary: median CV {{ qcMetrics.medianCv || 11.8 }}%, {{ qcMetrics.featuresPassingPct || 88.6 }}% features passing, {{ qcMetrics.outlierCount ?? 1 }} outlier sample flagged.</span>
      </div>
      <div class="sb-info">
        <PhInfo :size="14" weight="fill" aria-hidden="true" />
        <span>Re-running QC will refresh every downstream step; the previous results remain visible until you do.</span>
      </div>
    </div>
  </div>
</template>
