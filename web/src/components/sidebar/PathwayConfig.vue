<script setup>
import { computed } from 'vue'
import {
  PhArrowRight,
  PhCheckCircle,
  PhInfo,
  PhTreeStructure,
} from '@phosphor-icons/vue'
import { workspace } from '../../store/workspace'
import { fmtInt, fmtNum, rangeFill } from '../../utils/format'

defineProps({ tab: { type: String, default: 'data' } })

const p = workspace.params.pathway
const annotationMetrics = computed(() => workspace.results.annotation?.metrics || {})
const pathwayMetrics = computed(() => workspace.results.pathway?.metrics || {})
</script>

<template>
  <div v-if="tab === 'data'" class="sb-pane">
    <div class="sb-group">
      <div class="sb-group-title">Annotated metabolome</div>
      <div class="sb-summary">
        <div class="sb-summary-head">
          <span class="sb-summary-title"><PhCheckCircle :size="14" weight="bold" aria-hidden="true" /> Metabolite annotations · Step 06</span>
          <span class="sb-summary-tag">{{ annotationMetrics.annotatedComponents || 324 }} compounds</span>
        </div>
        <div class="sb-summary-grid">
          <div class="sb-summary-cell"><span>For functional mapping</span><strong>{{ fmtInt(annotationMetrics.annotatedComponents || 324) }}</strong></div>
          <div class="sb-summary-cell"><span>Pathway-mapped</span><strong>{{ fmtInt(pathwayMetrics.pathwayMapped || 218) }}</strong></div>
          <div class="sb-summary-cell"><span>High-confidence</span><strong>{{ fmtInt(annotationMetrics.highConfidence || 118) }}</strong></div>
          <div class="sb-summary-cell"><span>Feature coverage</span><strong>{{ fmtNum(annotationMetrics.featureCoveragePct || 62.3, 1) }}%</strong></div>
        </div>
      </div>
    </div>

    <div class="sb-group">
      <div class="sb-group-title">Reference databases</div>
      <div class="sb-options">
        <div class="sb-option is-on">
          <span class="sb-option-box" aria-hidden="true"><PhCheckCircle :size="14" weight="fill" /></span>
          <span class="sb-option-copy"><strong>KEGG Pathway</strong><small>Pathway membership & over-representation</small></span>
          <span class="sb-option-meta">map</span>
        </div>
        <div class="sb-option is-on">
          <span class="sb-option-box" aria-hidden="true"><PhCheckCircle :size="14" weight="fill" /></span>
          <span class="sb-option-copy"><strong>ClassyFire</strong><small>Chemical taxonomy & metabolite classes</small></span>
          <span class="sb-option-meta">class</span>
        </div>
      </div>
      <div class="sb-hint">Pathway membership and chemical class are distinct lenses: a flavonoid can be annotated in several KEGG pathways.</div>
    </div>

    <div class="sb-group">
      <div class="sb-group-title">Mapping universe</div>
      <div class="sb-summary">
        <div class="sb-readonly-row"><span>Organism</span><strong>Glycine max (soybean)</strong></div>
        <div class="sb-readonly-row"><span>Input set</span><strong>324 annotated metabolites</strong></div>
        <div class="sb-readonly-row"><span>Background</span><strong>218 pathway-mapped</strong></div>
        <div class="sb-readonly-row"><span>Test</span><strong>Hypergeometric ORA</strong></div>
      </div>
      <div class="sb-info">
        <PhArrowRight :size="14" weight="bold" aria-hidden="true" />
        <span>Over-representation asks which KEGG pathways contain more annotated metabolites than expected by chance, given the mapping background.</span>
      </div>
    </div>

    <div class="sb-info">
      <PhInfo :size="14" weight="fill" aria-hidden="true" />
      <span>Demo pathway and class results are synthetic and illustrative: {{ pathwayMetrics.significantPathways || 12 }} enriched pathways across {{ pathwayMetrics.classCount || 11 }} classes.</span>
    </div>
  </div>

  <div v-else class="sb-pane">
    <div class="sb-group">
      <div class="sb-group-title">Annotation context</div>
      <label class="sb-field">
        <span class="sb-label">Organism</span>
        <select v-model="p.organism" class="sb-select" aria-label="Organism">
          <option>Glycine max (soybean)</option>
          <option>Arabidopsis thaliana</option>
          <option>Oryza sativa (rice)</option>
          <option>Zea mays (maize)</option>
        </select>
      </label>
      <div class="sb-grid-2">
        <label class="sb-field">
          <span class="sb-label">Pathway database</span>
          <select v-model="p.pathwayDb" class="sb-select" aria-label="Pathway database">
            <option>KEGG Pathway</option>
          </select>
        </label>
        <label class="sb-field">
          <span class="sb-label">Class taxonomy</span>
          <select v-model="p.classDb" class="sb-select" aria-label="Chemical class taxonomy">
            <option>ClassyFire</option>
          </select>
        </label>
      </div>
      <label class="sb-field">
        <span class="sb-label">Background universe</span>
        <select v-model="p.background" class="sb-select" aria-label="Enrichment background universe">
          <option>Annotated metabolites (218)</option>
          <option>All network features (2,096)</option>
          <option>All consensus features (31,482)</option>
        </select>
        <span class="sb-hint">Choose the set of features that could plausibly have been annotated; this is the denominator of the ORA test.</span>
      </label>
    </div>

    <div class="sb-group">
      <div class="sb-group-title">Enrichment gates</div>
      <div class="sb-field">
        <div class="sb-range-head">
          <span class="sb-label">Minimum pathway size</span>
          <span class="sb-range-value">{{ p.minPathwaySize }} <small>metabolites</small></span>
        </div>
        <input v-model.number="p.minPathwaySize" class="sb-range" :style="rangeFill(p.minPathwaySize, 2, 20)" type="range" min="2" max="20" step="1" aria-label="Minimum pathway size" />
        <div class="sb-range-scale"><span>2</span><span>20</span></div>
      </div>
      <div class="sb-field">
        <div class="sb-range-head">
          <span class="sb-label">Minimum hits</span>
          <span class="sb-range-value">{{ p.minHits }} <small>metabolites</small></span>
        </div>
        <input v-model.number="p.minHits" class="sb-range" :style="rangeFill(p.minHits, 1, 8)" type="range" min="1" max="8" step="1" aria-label="Minimum pathway hits" />
        <div class="sb-range-scale"><span>1</span><span>8</span></div>
      </div>
      <div class="sb-grid-2">
        <label class="sb-field">
          <span class="sb-label">Significance (FDR)</span>
          <select v-model.number="p.fdr" class="sb-select" aria-label="FDR threshold">
            <option :value="0.01">FDR ≤ 1%</option>
            <option :value="0.05">FDR ≤ 5%</option>
            <option :value="0.1">FDR ≤ 10%</option>
          </select>
        </label>
        <label class="sb-field">
          <span class="sb-label">P-value adjustment</span>
          <select v-model="p.adjustment" class="sb-select" aria-label="P-value adjustment">
            <option value="BH">Benjamini–Hochberg</option>
            <option value="bonferroni">Bonferroni</option>
          </select>
        </label>
      </div>
    </div>

    <div class="sb-group">
      <div class="sb-group-title">Outputs</div>
      <div class="sb-toggle-row">
        <span class="sb-toggle-copy"><strong>Assign chemical classes</strong><small>ClassyFire superclass & class for every annotated metabolite.</small></span>
        <button class="sb-switch" :class="{ 'is-on': p.includeClasses }" type="button" role="switch" :aria-checked="p.includeClasses" aria-label="Assign chemical classes" @click="p.includeClasses = !p.includeClasses"></button>
      </div>
      <div class="sb-summary">
        <div class="sb-readonly-row"><span>Pathway test</span><strong>hypergeometric</strong></div>
        <div class="sb-readonly-row"><span>Adjusted p</span><strong class="mono">{{ p.adjustment }} ≤ {{ p.fdr }}</strong></div>
        <div class="sb-readonly-row"><span>Minimum pathway</span><strong class="mono">{{ p.minPathwaySize }} / {{ p.minHits }} hits</strong></div>
        <div class="sb-readonly-row"><span>Metabolite classes</span><strong>{{ p.includeClasses ? 'ClassyFire' : 'off' }}</strong></div>
      </div>
      <div class="sb-info">
        <PhTreeStructure :size="14" weight="bold" aria-hidden="true" />
        <span>Enrichment is descriptive. Pathway direction, flux and causality are not inferred from annotation alone.</span>
      </div>
    </div>
  </div>
</template>
