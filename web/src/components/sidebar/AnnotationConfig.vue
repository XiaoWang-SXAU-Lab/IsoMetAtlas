<script setup>
import { computed } from 'vue'
import {
  PhBookOpen,
  PhCheckCircle,
  PhFlask,
  PhGraph,
  PhInfo,
  PhWarningCircle,
} from '@phosphor-icons/vue'
import { workspace } from '../../store/workspace'
import { LIBRARIES } from '../../data/steps'
import { fmtInt, fmtNum, rangeFill } from '../../utils/format'

defineProps({ tab: { type: String, default: 'data' } })

const p = workspace.params.annotation
const networkMetrics = computed(() => workspace.results.network?.metrics || {})
const annotationMetrics = computed(() => workspace.results.annotation?.metrics || {})

function isLibraryOn(id) {
  return p.libraries.includes(id)
}

function toggleLibrary(id) {
  if (isLibraryOn(id)) {
    if (p.libraries.length <= 1) return
    p.libraries = p.libraries.filter((entry) => entry !== id)
  } else {
    p.libraries = [...p.libraries, id]
  }
}
</script>

<template>
  <div v-if="tab === 'data'" class="sb-pane">
    <div class="sb-group">
      <div class="sb-group-title">Input components</div>
      <div class="sb-summary">
        <div class="sb-summary-head">
          <span class="sb-summary-title"><PhGraph :size="14" weight="bold" aria-hidden="true" /> Feature network · Step 05</span>
          <span class="sb-summary-tag">selected component: C-019</span>
        </div>
        <div class="sb-summary-grid">
          <div class="sb-summary-cell"><span>Components</span><strong>{{ fmtInt(networkMetrics.components || 917) }}</strong></div>
          <div class="sb-summary-cell"><span>Network features</span><strong>{{ fmtInt(networkMetrics.features || 2096) }}</strong></div>
        </div>
      </div>
    </div>

    <div class="sb-group">
      <div class="sb-group-title">Spectral libraries</div>
      <div class="sb-options">
        <button
          v-for="library in LIBRARIES"
          :key="library.id"
          type="button"
          role="checkbox"
          :aria-checked="isLibraryOn(library.id)"
          class="sb-option"
          :class="{ 'is-on': isLibraryOn(library.id) }"
          @click="toggleLibrary(library.id)"
        >
          <span class="sb-option-box" aria-hidden="true">
            <PhCheckCircle v-if="isLibraryOn(library.id)" :size="14" weight="fill" />
          </span>
          <span class="sb-option-copy">
            <strong>{{ library.name }} <small style="color: var(--side-muted); font-weight: 500">· {{ library.kind }}</small></strong>
            <small>{{ library.detail }}</small>
          </span>
        </button>
      </div>
      <div class="sb-hint">Library provenance is recorded for every candidate. KEGG gmx spectra lack precursor m/z and are treated as MS1-only.</div>
    </div>

    <div class="sb-group">
      <div class="sb-group-title">Compound identifiers</div>
      <div class="sb-summary">
        <div class="sb-readonly-row"><span>Compound database</span><strong>HMDB 5.0 + KEGG</strong></div>
        <div class="sb-readonly-row"><span>Identifier</span><strong>InChIKey</strong></div>
        <div class="sb-readonly-row"><span>Taxonomy</span><strong>ClassyFire</strong></div>
        <div class="sb-readonly-row"><span>Candidate limit</span><strong class="mono">top {{ p.maxCandidates }}</strong></div>
      </div>
      <div v-if="p.requireMs2" class="sb-info">
        <PhCheckCircle :size="14" weight="fill" aria-hidden="true" />
        <span>MS2 mirror evidence is required for high-confidence annotations. MS1-only hits stay explicitly lower confidence.</span>
      </div>
      <div v-else class="sb-warning">
        <PhWarningCircle :size="14" weight="fill" aria-hidden="true" />
        <span>Without required MS2 evidence, candidates are limited to MS1 mass matches and confidence is capped.</span>
      </div>
    </div>

    <div class="sb-info">
      <PhInfo :size="14" weight="fill" aria-hidden="true" />
      <span>Demo annotation values are synthetic and illustrative: {{ annotationMetrics.annotatedComponents || 324 }} annotated components, {{ annotationMetrics.highConfidence || 118 }} high confidence.</span>
    </div>
  </div>

  <div v-else class="sb-pane">
    <div class="sb-group">
      <div class="sb-group-title">Matching strategy</div>
      <div class="sb-field">
        <span class="sb-label">Annotation level</span>
        <div class="sb-segmented sb-segmented-wide" role="group" aria-label="Annotation level">
          <button type="button" :class="{ 'is-active': p.level === 'ms2' }" @click="p.level = 'ms2'">MS2 + MS1</button>
          <button type="button" :class="{ 'is-active': p.level === 'ms2_only' }" @click="p.level = 'ms2_only'">MS2 only</button>
          <button type="button" :class="{ 'is-active': p.level === 'ms1' }" @click="p.level = 'ms1'">MS1 only</button>
        </div>
        <span class="sb-hint">MS2 + MS1 ranks mirror-supported candidates first, then fills with accurate-mass candidates.</span>
      </div>
      <div class="sb-toggle-row">
        <span class="sb-toggle-copy"><strong>Require MS2 evidence</strong><small>Cap MS1-only hits at low confidence.</small></span>
        <button class="sb-switch" :class="{ 'is-on': p.requireMs2 }" type="button" role="switch" :aria-checked="p.requireMs2" aria-label="Require MS2 evidence" @click="p.requireMs2 = !p.requireMs2"></button>
      </div>
    </div>

    <div class="sb-group">
      <div class="sb-group-title">Tolerances</div>
      <div class="sb-field">
        <div class="sb-range-head">
          <span class="sb-label">Precursor tolerance</span>
          <span class="sb-range-value">{{ p.precursorPpm }} <small>ppm</small></span>
        </div>
        <input v-model.number="p.precursorPpm" class="sb-range" :style="rangeFill(p.precursorPpm, 1, 10)" type="range" min="1" max="10" step="0.5" aria-label="Precursor mass tolerance in ppm" />
        <div class="sb-range-scale"><span>1 ppm</span><span>10 ppm</span></div>
      </div>
      <div class="sb-field">
        <div class="sb-range-head">
          <span class="sb-label">Fragment tolerance</span>
          <span class="sb-range-value">{{ p.fragmentPpm }} <small>ppm</small></span>
        </div>
        <input v-model.number="p.fragmentPpm" class="sb-range" :style="rangeFill(p.fragmentPpm, 3, 20)" type="range" min="3" max="20" step="1" aria-label="Fragment mass tolerance in ppm" />
        <div class="sb-range-scale"><span>3 ppm</span><span>20 ppm</span></div>
      </div>
      <div class="sb-field">
        <div class="sb-range-head">
          <span class="sb-label">Minimum cosine</span>
          <span class="sb-range-value">{{ fmtNum(p.minCosine, 2) }}</span>
        </div>
        <input v-model.number="p.minCosine" class="sb-range" :style="rangeFill(p.minCosine, 0.5, 0.99)" type="range" min="0.5" max="0.99" step="0.01" aria-label="Minimum MS2 library cosine" />
        <div class="sb-range-scale"><span>0.50</span><span>0.99</span></div>
      </div>
      <div class="sb-field">
        <div class="sb-range-head">
          <span class="sb-label">Minimum matched fragments</span>
          <span class="sb-range-value">{{ p.minFragments }} <small>ions</small></span>
        </div>
        <input v-model.number="p.minFragments" class="sb-range" :style="rangeFill(p.minFragments, 1, 8)" type="range" min="1" max="8" step="1" aria-label="Minimum matched fragment ions" />
        <div class="sb-range-scale"><span>1</span><span>8</span></div>
      </div>
    </div>

    <div class="sb-group">
      <div class="sb-group-title">Ranking & confidence</div>
      <div class="sb-grid-2">
        <label class="sb-field">
          <span class="sb-label">False discovery rate</span>
          <select v-model.number="p.fdr" class="sb-select" aria-label="Annotation FDR threshold">
            <option :value="0.01">1%</option>
            <option :value="0.05">5%</option>
            <option :value="0.1">10%</option>
          </select>
        </label>
        <label class="sb-field">
          <span class="sb-label">Max candidates / component</span>
          <select v-model.number="p.maxCandidates" class="sb-select" aria-label="Maximum candidates per component">
            <option :value="3">3</option>
            <option :value="5">5</option>
            <option :value="8">8</option>
            <option :value="10">10</option>
          </select>
        </label>
      </div>
      <div class="sb-summary">
        <div class="sb-readonly-row"><span>MS2 cosine gate</span><strong class="mono">≥ {{ fmtNum(p.minCosine, 2) }}</strong></div>
        <div class="sb-readonly-row"><span>Fragments gate</span><strong class="mono">≥ {{ p.minFragments }} ions</strong></div>
        <div class="sb-readonly-row"><span>Precursor gate</span><strong class="mono">± {{ p.precursorPpm }} ppm</strong></div>
        <div class="sb-readonly-row"><span>FDR</span><strong class="mono">{{ Math.round(p.fdr * 100) }}%</strong></div>
      </div>
      <div class="sb-info">
        <PhBookOpen :size="14" weight="bold" aria-hidden="true" />
        <span>Library matches are candidates, not confirmed identities. Inspect the mirror spectrum and alternating candidates before export.</span>
      </div>
    </div>
  </div>
</template>
