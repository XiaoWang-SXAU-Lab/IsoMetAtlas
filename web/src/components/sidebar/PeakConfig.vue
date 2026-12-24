<script setup>
import { computed } from 'vue'
import {
  PhCheckCircle,
  PhClock,
  PhFiles,
  PhInfo,
  PhSparkle,
  PhWaveform,
} from '@phosphor-icons/vue'
import { workspace } from '../../store/workspace'
import { fmtNum, rangeFill } from '../../utils/format'

defineProps({ tab: { type: String, default: 'data' } })

const p = workspace.params.peak
const samples = computed(() => workspace.samples)
const totalSizeGB = computed(() => samples.value.reduce((sum, s) => sum + (Number(s.sizeMB) || 0), 0) / 1024)
const qcCount = computed(() => samples.value.filter((s) => s.group === 'QC').length)
const blankCount = computed(() => samples.value.filter((s) => s.group === 'Blank').length)
const bioCount = computed(() => samples.value.filter((s) => ['C12', 'C13'].includes(s.group)).length)
</script>

<template>
  <div v-if="tab === 'data'" class="sb-pane">
    <div class="sb-group">
      <div class="sb-group-title">Input dataset</div>
      <div class="sb-summary">
        <div class="sb-summary-head">
          <span class="sb-summary-title"><PhFiles :size="14" weight="bold" aria-hidden="true" /> Raw dataset</span>
          <span class="sb-summary-tag">{{ workspace.project.polarity }}</span>
        </div>
        <div class="sb-summary-grid">
          <div class="sb-summary-cell">
            <span>mzML files</span>
            <strong>{{ samples.length }} files · {{ fmtNum(totalSizeGB, 2) }} GB</strong>
          </div>
          <div class="sb-summary-cell">
            <span>Sample roles</span>
            <strong>QC {{ qcCount }} · Blank {{ blankCount }} · Bio {{ bioCount }}</strong>
          </div>
        </div>
      </div>
      <div class="sb-info">
        <PhCheckCircle :size="14" weight="fill" aria-hidden="true" />
        <span>Inputs were validated in Step 01. The full 29-file set is queued for feature detection; tuning uses a representative subset only.</span>
      </div>
    </div>

    <div class="sb-group">
      <div class="sb-group-title">Detector & engine</div>
      <div class="sb-summary">
        <div class="sb-readonly-row"><span>Feature finder</span><strong>OpenMS FeatureFinderMetabo</strong></div>
        <div class="sb-readonly-row"><span>Engine</span><strong class="mono">3.6.0 · native arm64</strong></div>
        <div class="sb-readonly-row"><span>Alignment</span><strong>Pose Clustering → Linker</strong></div>
        <div class="sb-readonly-row"><span>Consensus scope</span><strong>Both label groups</strong></div>
      </div>
    </div>

    <div class="sb-group">
      <div class="sb-group-title">Tuning subset</div>
      <div class="sb-summary">
        <div class="sb-summary-head">
          <span class="sb-summary-title"><PhWaveform :size="14" weight="bold" aria-hidden="true" /> Representative runs</span>
          <span class="sb-summary-tag">{{ qcCount + blankCount + 3 }} files</span>
        </div>
        <div class="sb-options">
          <div class="sb-readonly-row"><span>QC reproducibility set</span><strong>QC_01 – QC_07</strong></div>
          <div class="sb-readonly-row"><span>Blank specificity set</span><strong>BK_01 – BK_03</strong></div>
          <div class="sb-readonly-row"><span>Biological coverage</span><strong>3 runs · leaf / root / stem</strong></div>
        </div>
      </div>
      <div class="sb-hint">Held-out QC runs are scored after tuning so the selected preset is not judged on its own training samples.</div>
    </div>

    <div class="sb-info">
      <PhInfo :size="14" weight="fill" aria-hidden="true" />
      <span>The selected preset is written to the run manifest, so this step can be replayed exactly.</span>
    </div>
  </div>

  <div v-else class="sb-pane">
    <div class="sb-group">
      <div class="sb-group-title">Strategy</div>
      <div class="sb-field">
        <span class="sb-label">Parameter selection</span>
        <div class="sb-segmented sb-segmented-wide" role="group" aria-label="Parameter selection mode">
          <button type="button" :class="{ 'is-active': p.tuningMode === 'auto' }" @click="p.tuningMode = 'auto'">Auto-optimize</button>
          <button type="button" :class="{ 'is-active': p.tuningMode === 'preset' }" @click="p.tuningMode = 'preset'">Use a preset</button>
        </div>
      </div>

      <div v-if="p.tuningMode === 'auto'" class="sb-field">
        <span class="sb-label">Objective <small>composite score</small></span>
        <select v-model="p.objective" class="sb-select" aria-label="Optimization objective">
          <option value="balanced">Balanced · QC + coverage + blank</option>
          <option value="reproducibility">QC reproducibility first</option>
          <option value="specificity">Blank specificity first</option>
          <option value="coverage">Feature coverage first</option>
        </select>
        <span class="sb-hint">Higher weight on QC CV for reproducible isotope pairs; blank ratio still guards against background peaks.</span>
      </div>

      <div v-else class="sb-field">
        <span class="sb-label">Preset</span>
        <select class="sb-select" aria-label="Parameter preset">
          <option>Tuned · neg-017 · N500 / 10 ppm / 5 s</option>
          <option>Baseline · neg-001 · N500 / 10 ppm / 5 s</option>
          <option>High-sensitivity · N300 / 8 ppm / 4 s</option>
        </select>
        <span class="sb-hint">Presets are immutable and recorded in the run manifest.</span>
      </div>
    </div>

    <div class="sb-group">
      <div class="sb-group-title">Search space</div>
      <div class="sb-grid-2">
        <label class="sb-field">
          <span class="sb-label">Noise min <small>counts</small></span>
          <input v-model.number="p.noiseMin" class="sb-input" type="number" min="100" max="1200" step="50" />
        </label>
        <label class="sb-field">
          <span class="sb-label">Noise max <small>counts</small></span>
          <input v-model.number="p.noiseMax" class="sb-input" type="number" min="200" max="2000" step="50" />
        </label>
      </div>
      <div class="sb-hint">Sweep the minimum intensity threshold from {{ p.noiseMin }} to {{ p.noiseMax }} counts across {{ p.budget }} candidate configurations.</div>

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
          <span class="sb-label">Chromatographic FWHM</span>
          <span class="sb-range-value">{{ fmtNum(p.fwhm, 1) }} <small>s</small></span>
        </div>
        <input v-model.number="p.fwhm" class="sb-range" :style="rangeFill(p.fwhm, 3, 10)" type="range" min="3" max="10" step="0.5" aria-label="Chromatographic peak width FWHM in seconds" />
        <div class="sb-range-scale"><span>3 s</span><span>10 s</span></div>
      </div>

      <div class="sb-field">
        <div class="sb-range-head">
          <span class="sb-label">Minimum peak SNR</span>
          <span class="sb-range-value">{{ fmtNum(p.snr, 1) }} <small>×</small></span>
        </div>
        <input v-model.number="p.snr" class="sb-range" :style="rangeFill(p.snr, 2, 10)" type="range" min="2" max="10" step="0.5" aria-label="Minimum peak signal-to-noise ratio" />
        <div class="sb-range-scale"><span>2.0</span><span>10.0</span></div>
      </div>

      <div class="sb-field">
        <div class="sb-range-head">
          <span class="sb-label">Tuning budget</span>
          <span class="sb-range-value">{{ p.budget }} <small>configs</small></span>
        </div>
        <input v-model.number="p.budget" class="sb-range" :style="rangeFill(p.budget, 12, 36)" type="range" min="12" max="36" step="2" aria-label="Number of candidate configurations" />
        <div class="sb-range-scale"><span>12</span><span>36</span></div>
      </div>
    </div>

    <div class="sb-group">
      <div class="sb-group-title">Selected configuration</div>
      <div class="sb-summary">
        <div class="sb-summary-head">
          <span class="sb-summary-title"><PhSparkle :size="14" weight="fill" aria-hidden="true" /> cfg-017 · tuned</span>
          <span class="sb-summary-tag">best score</span>
        </div>
        <div class="sb-summary-grid">
          <div class="sb-summary-cell"><span>Noise threshold</span><strong>500 counts</strong></div>
          <div class="sb-summary-cell"><span>Mass tolerance</span><strong>10 ppm</strong></div>
          <div class="sb-summary-cell"><span>FWHM / SNR</span><strong>5 s / 3.5×</strong></div>
          <div class="sb-summary-cell"><span>Runtime</span><strong>6.7 min · 29 files</strong></div>
        </div>
      </div>
      <div class="sb-info">
        <PhClock :size="14" weight="fill" aria-hidden="true" />
        <span>The sweep runs {{ p.budget }} configs before the recommendation is locked. Re-running with new values refreshes downstream steps.</span>
      </div>
    </div>
  </div>
</template>
