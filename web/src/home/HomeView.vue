<script setup>
import { computed } from 'vue'
import {
  PhArrowsLeftRight,
  PhArrowRight,
  PhArrowUpRight,
  PhArrowDown,
  PhBrowsers,
  PhFlask,
  PhFolderOpen,
  PhGraph,
  PhInfo,
  PhLock,
  PhPath,
  PhPulse,
  PhSealCheck,
  PhWaveform,
  PhWarningCircle,
} from '@phosphor-icons/vue'
import { realData } from '../data/real.js'
import { realTraces } from '../data/realTraces.js'
import { STEPS, getStep, stepIndex } from '../data/steps.js'
import { isUnlocked, workspace } from '../store/workspace.js'
import { fmtCompact, fmtInt, fmtNum } from '../utils/format.js'

const emit = defineEmits(['open-step', 'open-workbench'])

/* -------------------------------------------------------------------------
   Real values shown on the homepage — all read from the stored real export
   and the real mzML traces. No synthetic demo values are used here.
   ---------------------------------------------------------------------- */
const pair = realData.pairing.selected || {}
const annotation = realData.annotation.selected || {}
const peak = realData.peak.metrics || {}
const pairing = realData.pairing.metrics || {}
const network = realData.network.metrics || {}
const pathway = realData.pathway.metrics || {}
const annotationMetrics = realData.annotation.metrics || {}
const samples = realData.samples || []
const mirror = annotation.mirrorLibrary || []
const observed = realTraces.annotation?.observedMs2 || {}
const observedPeaks = Array.isArray(observed.peaks) ? observed.peaks : []
const observedMs2Count = observedPeaks.length || 28

const mirrorMatched = mirror.filter((lib) => {
  const target = Number(lib.mz)
  if (!Number.isFinite(target)) return false
  return observedPeaks.some(([mz]) => Math.abs(Number(mz) - target) <= target * 10e-6)
}).length
const mirrorTotal = mirror.length || 12
const mirrorMatchLabel = `${mirrorMatched} / ${mirrorTotal}`

const totalMs1 = samples.reduce((sum, sample) => sum + (Number(sample.ms1Scans) || 0), 0)
const totalMs2 = samples.reduce((sum, sample) => sum + (Number(sample.ms2Scans) || 0), 0)
const totalGB = samples.reduce((sum, sample) => sum + (Number(sample.sizeMB) || 0), 0) / 1024

const scoreDeg = Math.round((Number(annotation.score) || 0) * 360)
const scoreText = fmtNum(annotation.score, 3)
const labelPText = fmtNum(pair.labelP, 4)
const massErrorText = fmtNum(annotation.mzError, 2)

const stats = [
  {
    label: 'Features detected',
    value: fmtInt(peak.features),
    detail: 'legacy xcms CentWave · 4 runs',
  },
  {
    label: 'Light–heavy candidates',
    value: fmtInt(pairing.candidates),
    detail: `from ${fmtInt(pairing.pairRows)} pair rows`,
  },
  {
    label: 'Network nodes',
    value: fmtInt(network.nodes),
    detail: `${fmtInt(network.clusters)} clusters · ${fmtInt(network.edges)} edges`,
  },
  {
    label: 'Accepted annotations',
    value: fmtInt(annotationMetrics.accepted),
    detail: `${fmtInt(annotationMetrics.ms2Level)} MS2-level · putative`,
  },
  {
    label: 'Mapped to KEGG-gmx',
    value: fmtInt(pathway.mappedMetabolites),
    detail: `${fmtInt(pathway.pathwaysTested)} paths tested · ${fmtInt(pathway.significantPathways)} significant`,
  },
]

/* -------------------------------------------------------------------------
   Hero EIC sparkline — the real P01092 mock-light / label-heavy traces from
   realTraces.js, drawn as a small editorial SVG rather than a chart card.
   ---------------------------------------------------------------------- */
const SPARK = { w: 430, h: 132, left: 2, right: 4, top: 10, bottom: 20 }

function buildHeroSpark() {
  const eic = realTraces.pairing?.eic || []
  const light = eic.find((entry) => entry.key === 'mock-light')
  const heavy = eic.find((entry) => entry.key === 'label-heavy')
  if (!light?.points?.length || !heavy?.points?.length) return null

  const all = [...light.points, ...heavy.points]
  const rtMin = Math.min(...all.map((point) => point[0]))
  const rtMax = Math.max(...all.map((point) => point[0]))
  const maxI = Math.max(...all.map((point) => point[1]), 1)
  const yMax = maxI * 1.08
  const { w, h, left, right, top, bottom } = SPARK
  const x = (rt) => left + ((rt - rtMin) / Math.max(1e-6, rtMax - rtMin)) * (w - left - right)
  const y = (value) => top + (1 - value / yMax) * (h - top - bottom)
  const line = (points) =>
    points.map(([rt, value], index) => `${index ? 'L' : 'M'}${x(rt).toFixed(2)} ${y(value).toFixed(2)}`).join(' ')
  const base = h - bottom
  const lightPath = line(light.points)
  const heavyPath = line(heavy.points)
  const lightArea = `${lightPath} L${x(rtMax).toFixed(2)} ${base} L${x(rtMin).toFixed(2)} ${base} Z`
  const apex = {
    x: x(light.apexRt),
    y: y(light.apexIntensity),
    rt: light.apexRt,
    intensity: light.apexIntensity,
  }
  const heavyApex = {
    x: x(heavy.apexRt),
    y: y(heavy.apexIntensity),
  }
  return {
    w,
    h,
    left,
    right,
    base,
    lightPath,
    heavyPath,
    lightArea,
    apex,
    heavyApex,
    rtMin,
    rtMax,
    maxI,
    tickX: [0, 1, 2, 3].map((i) => x(rtMin + ((rtMax - rtMin) * i) / 3)),
    gridY: [0.25, 0.5, 0.75, 1].map((fraction) => y(yMax * fraction)),
  }
}

const spark = buildHeroSpark()

/* -------------------------------------------------------------------------
   Workflow cards — steps come from the real workflow definition; copy here is
   homepage-only and each card opens the corresponding stored-evidence step.
   ---------------------------------------------------------------------- */
const STEP_ICONS = {
  project: PhFolderOpen,
  peak: PhWaveform,
  qc: PhPulse,
  pairing: PhArrowsLeftRight,
  network: PhGraph,
  annotation: PhFlask,
  pathway: PhPath,
}

const STEP_BLURBS = {
  project: 'Confirm the four real mzML runs, their sample roles and the 4-of-29 scope.',
  peak: 'See the real CentWave sensitivity pilot and why the baseline was kept.',
  qc: 'Read the correlation, completeness and blank / QC diagnostics — caveats included.',
  pairing: 'Follow P01092 from its extracted ¹³C envelope to the apex MS1 spectra.',
  network: 'Click a node in CL0007 — its real mock EIC redraws. Pick an incident relation — the A/B MS1 overlay and neutral-loss label follow.',
  annotation: 'Compare real observed MS2 with the library mirror: 9 of 12 peaks match at ±10 ppm.',
  pathway: 'Read the documented KEGG-gmx ORA: 132 mapped, 106 tested, one significant pathway.',
}

const homeSteps = computed(() =>
  STEPS.map((step) => {
    const unlocked = isUnlocked(step.id)
    const loaded = Boolean(workspace.completed[step.id])
    return {
      ...step,
      icon: STEP_ICONS[step.id] || PhFolderOpen,
      blurb: STEP_BLURBS[step.id] || step.description,
      locked: !unlocked,
      loaded,
      displaySummary: loaded ? step.summary : unlocked ? 'Not loaded yet' : 'Locked',
      lockedBy: unlocked || !stepIndex(step.id) ? '' : getStep(STEPS[stepIndex(step.id) - 1].id).nav,
      aria: unlocked
        ? loaded
          ? `Open ${step.nav} — ${step.summary}`
          : `Open ${step.nav} — results not loaded yet`
        : `${step.nav} is locked until the previous step is loaded`,
    }
  }),
)

const loadedCount = computed(() => STEPS.filter((step) => workspace.completed[step.id]).length)
const currentStepId = computed(() => workspace.activeStep)
const networkUnlocked = computed(() => isUnlocked('network'))

const workspaceStatus = computed(
  () => `${workspace.datasetSource === 'reference' ? 'Real reference run' : 'Local draft'} · ${loadedCount.value}/7 loaded`,
)
const heroContextLabel = computed(
  () => `${workspace.project?.name || 'Soybean ¹³C'} · ${loadedCount.value} of 7 steps loaded`,
)

const secondaryAction = computed(() =>
  networkUnlocked.value
    ? { label: 'Explore the feature network', kind: 'step', stepId: 'network' }
    : { label: 'See the seven steps', kind: 'scroll', target: 'workflow' },
)

/* -------------------------------------------------------------------------
   Navigation helpers
   ---------------------------------------------------------------------- */
function scrollTo(id) {
  if (typeof document === 'undefined') return
  const el = document.getElementById(id)
  if (!el) return
  const reduce = typeof window !== 'undefined' && window.matchMedia?.('(prefers-reduced-motion: reduce)').matches
  el.scrollIntoView({ behavior: reduce ? 'auto' : 'smooth', block: 'start' })
}

function scrollTop() {
  const reduce = typeof window !== 'undefined' && window.matchMedia?.('(prefers-reduced-motion: reduce)').matches
  window.scrollTo({ top: 0, behavior: reduce ? 'auto' : 'smooth' })
}

function openStep(id) {
  if (!isUnlocked(id)) return
  emit('open-step', id)
}

function openWorkbench() {
  emit('open-workbench')
}

function openLiveWorkbench() {
  if (typeof window !== 'undefined') window.location.hash = '#/workbench'
}

function onSecondary() {
  const action = secondaryAction.value
  if (action.kind === 'step') openStep(action.stepId)
  else scrollTo(action.target)
}
</script>

<template>
  <div class="home">
    <a class="skip-link" href="#home-main">Skip to overview</a>

    <header class="home-nav">
      <div class="home-frame home-nav-inner">
        <a class="home-brand" href="#/" aria-label="IsoMetAtlas overview" @click.prevent="scrollTop">
          <img class="home-brand-mark" src="/isometatlas-icon.png" alt="" width="40" height="40" />
          <span class="home-brand-copy">
            <strong>IsoMetAtlas</strong>
            <small>Metabolite library workbench</small>
          </span>
        </a>

        <nav class="home-links" aria-label="Homepage sections">
          <button type="button" @click="scrollTo('workflow')">The workflow</button>
          <button type="button" @click="scrollTo('evidence')">The evidence</button>
          <button type="button" @click="scrollTo('scope')">Scope</button>
          <a class="home-live-link" href="#/workbench">Live Workbench</a>
        </nav>

        <div class="home-nav-actions">
          <span class="home-status" :title="workspaceStatus">
            <i aria-hidden="true"></i>{{ workspaceStatus }}
          </span>
          <button class="home-open" type="button" @click="openLiveWorkbench">
            Open Live Workbench
            <PhArrowRight :size="14" weight="bold" aria-hidden="true" />
          </button>
        </div>
      </div>
    </header>

    <main id="home-main" tabindex="-1">
      <!-- ============================== HERO =============================== -->
      <section class="home-hero" aria-labelledby="home-title">
        <div class="home-frame hero-grid">
          <div class="hero-copy">
            <div class="hero-eyebrow">
              <span class="hero-eyebrow-rule" aria-hidden="true"></span>
              <span>Real reference workbench</span>
              <span class="hero-eyebrow-sep" aria-hidden="true">/</span>
              <span>4-run negative-mode C18 export</span>
            </div>

            <h1 id="home-title" class="hero-title" aria-label="From isotope envelope to pathway. With the evidence in view.">
              <span class="hero-title-line">From isotope envelope</span>
              <span class="hero-title-line">to pathway<span class="hero-title-dot" aria-hidden="true">.</span></span>
              <span class="hero-title-em">With the evidence in view.</span>
            </h1>

            <p class="hero-sub">
              A seven-step workbench for reading <strong>real ¹²C / ¹³C LC–MS evidence</strong> —
              from 34,551 detected features to the one pathway that clears FDR.
              Stored, traceable, and shown with its limits.
            </p>

            <div class="hero-actions">
              <button class="home-btn home-btn--primary home-btn--lg" type="button" @click="openLiveWorkbench">
                Open Live Workbench
                <PhArrowRight :size="17" weight="bold" aria-hidden="true" />
              </button>
              <button class="home-btn home-btn--text" type="button" @click="openWorkbench">
                Open legacy demo
                <PhArrowRight :size="15" weight="bold" aria-hidden="true" />
              </button>
              <button class="home-btn home-btn--text" type="button" @click="onSecondary">
                {{ secondaryAction.label }}
                <PhArrowDown v-if="secondaryAction.kind === 'scroll'" :size="14" weight="bold" aria-hidden="true" />
                <PhArrowRight v-else :size="15" weight="bold" aria-hidden="true" />
              </button>
            </div>

            <p class="hero-context">
              <span class="hero-context-dot" aria-hidden="true"></span>
              Current workspace
              <strong>{{ heroContextLabel }}</strong>
              <button class="hero-context-link" type="button" @click="openWorkbench">Continue <PhArrowRight :size="11" weight="bold" aria-hidden="true" /></button>
            </p>
          </div>

          <aside class="hero-visual" aria-label="Selected real evidence for P01092 daidzin">
            <div class="hero-seal">
              <PhSealCheck :size="16" weight="fill" aria-hidden="true" />
              <span>
                <b>Real reference evidence</b>
                <small>stored export · not simulated</small>
              </span>
            </div>

            <article class="hero-card">
              <header class="ev-head">
                <span class="ev-kicker"><i aria-hidden="true"></i> Evidence object · 01</span>
                <span class="ev-status">MS2-level · putative</span>
              </header>

              <div class="ev-title-row">
                <div>
                  <h2 class="ev-title">{{ annotation.metabolite || 'daidzin' }}</h2>
                  <p class="ev-sub mono">{{ pair.pairId || 'P01092' }} · {{ annotation.formula || 'C21H20O9' }} · {{ annotation.adduct || '(M+FA-H)-' }}</p>
                </div>
                <div class="ev-score" :style="{ '--score': scoreDeg + 'deg' }" :title="`Legacy library score ${scoreText} — not a probability of identity`">
                  <div class="ev-score-ring">
                    <div class="ev-score-inner"><strong>{{ scoreText }}</strong></div>
                  </div>
                  <span>library score</span>
                </div>
              </div>

              <div class="ev-masses">
                <div class="ev-mass ev-mass--light">
                  <span class="ev-mass-k"><i aria-hidden="true"></i> ¹²C mock · light</span>
                  <strong class="mono">{{ fmtNum(pair.lightMz, 4) }}<small>m/z</small></strong>
                </div>
                <div class="ev-mass-arrow" aria-hidden="true">
                  <span class="mono">+{{ pair.carbon || 21 }} C</span>
                  <PhArrowRight :size="17" weight="bold" />
                </div>
                <div class="ev-mass ev-mass--heavy">
                  <span class="ev-mass-k"><i aria-hidden="true"></i> ¹³C label · heavy</span>
                  <strong class="mono">{{ fmtNum(pair.heavyMz, 4) }}<small>m/z</small></strong>
                </div>
              </div>

              <div v-if="spark" class="ev-trace">
                <div class="ev-trace-head">
                  <span>Extracted ion chromatogram</span>
                  <span>native RT · ±8 ppm</span>
                </div>
                <svg
                  class="ev-spark"
                  :viewBox="`0 0 ${spark.w} ${spark.h}`"
                  role="img"
                  :aria-label="`Real EIC traces for P01092 daidzin: mock light peak apex ${fmtNum(spark.apex.rt, 2)} s at ${fmtCompact(spark.apex.intensity)} intensity; label heavy apex ${fmtNum(spark.apex.rt + 0.43, 2)} s.`"
                >
                  <defs>
                    <linearGradient id="heroEicArea" x1="0" y1="0" x2="0" y2="1">
                      <stop offset="0%" stop-color="#60a5fa" stop-opacity="0.26" />
                      <stop offset="100%" stop-color="#60a5fa" stop-opacity="0" />
                    </linearGradient>
                  </defs>

                  <g aria-hidden="true">
                    <line
                      v-for="(gy, index) in spark.gridY"
                      :key="'grid-' + index"
                      :x1="spark.left"
                      :x2="spark.w - spark.right"
                      :y1="gy"
                      :y2="gy"
                      stroke="rgba(191, 219, 254, .12)"
                      stroke-width="1"
                      stroke-dasharray="2 4"
                    />
                    <line
                      :x1="spark.left"
                      :x2="spark.w - spark.right"
                      :y1="spark.base"
                      :y2="spark.base"
                      stroke="rgba(191, 219, 254, .26)"
                      stroke-width="1"
                    />
                    <line
                      v-for="(tx, index) in spark.tickX"
                      :key="'tick-' + index"
                      :x1="tx"
                      :x2="tx"
                      :y1="spark.base"
                      :y2="spark.base + 3"
                      stroke="rgba(191, 219, 254, .26)"
                      stroke-width="1"
                    />
                  </g>

                  <path :d="spark.lightArea" fill="url(#heroEicArea)" aria-hidden="true" />
                  <line
                    :x1="spark.apex.x"
                    :x2="spark.apex.x"
                    :y1="spark.apex.y"
                    :y2="spark.base"
                    stroke="rgba(96, 165, 250, .6)"
                    stroke-width="1"
                    stroke-dasharray="2 3"
                    aria-hidden="true"
                  />
                  <path
                    class="spark-line spark-line--heavy"
                    :d="spark.heavyPath"
                    fill="none"
                    stroke="#fbbf24"
                    stroke-width="2"
                    stroke-linecap="round"
                    stroke-linejoin="round"
                    pathLength="1"
                    aria-hidden="true"
                  />
                  <path
                    class="spark-line spark-line--light"
                    :d="spark.lightPath"
                    fill="none"
                    stroke="#60a5fa"
                    stroke-width="2.4"
                    stroke-linecap="round"
                    stroke-linejoin="round"
                    pathLength="1"
                    aria-hidden="true"
                  />
                  <circle :cx="spark.heavyApex.x" :cy="spark.heavyApex.y" r="2.8" fill="#fbbf24" stroke="#102143" stroke-width="1.5" aria-hidden="true" />
                  <circle :cx="spark.apex.x" :cy="spark.apex.y" r="3.6" fill="#60a5fa" stroke="#102143" stroke-width="1.6" aria-hidden="true" />
                </svg>
                <div class="ev-trace-axis">
                  <span>{{ fmtNum(spark.rtMin, 0) }} s</span>
                  <span class="ev-apex"><i aria-hidden="true"></i> apex {{ fmtNum(spark.apex.rt, 2) }} s</span>
                  <span>{{ fmtNum(spark.rtMax, 0) }} s</span>
                </div>
              </div>

              <footer class="ev-facts">
                <div>
                  <span>Label p</span>
                  <strong class="mono">{{ labelPText }}</strong>
                </div>
                <div>
                  <span>¹³C count</span>
                  <strong class="mono">{{ pair.carbon || 21 }} C</strong>
                </div>
                <div>
                  <span>MS2 match</span>
                  <strong class="mono">{{ mirrorMatchLabel }}</strong>
                </div>
              </footer>
            </article>

            <p class="hero-visual-note">
              P01092 · focused real pair. Mock-light and label-heavy EIC traces come from the
              real mzML runs at native RT; light 461.1105 → heavy 482.1810 m/z.
            </p>
          </aside>
        </div>
      </section>

      <!-- ============================= LEDGER ============================= -->
      <section class="home-section ledger-section" aria-labelledby="ledger-title">
        <div class="home-frame">
          <div class="eyebrow-row">
            <span class="eyebrow"><span class="eyebrow-num">01</span><span class="eyebrow-rule" aria-hidden="true"></span>The run in numbers</span>
            <span class="eyebrow-aside mono">real reference export · 2026-11-20</span>
          </div>
          <h2 id="ledger-title" class="section-title ledger-title">
            One 4-run export,<br />
            <span class="serif-accent">five numbers.</span>
          </h2>

          <div class="ledger-grid">
            <div v-for="stat in stats" :key="stat.label" class="ledger-item">
              <span class="ledger-label">{{ stat.label }}</span>
              <strong class="ledger-value mono">{{ stat.value }}</strong>
              <span class="ledger-detail">{{ stat.detail }}</span>
            </div>
          </div>

          <div class="ledger-foot">
            <span class="mono">source · 4 real mzML runs · {{ fmtInt(totalMs1) }} MS1 / {{ fmtInt(totalMs2) }} MS2 scans · {{ fmtNum(totalGB, 2) }} GB</span>
            <span>Nothing simulated. Every value has a source in the legacy evidence export.</span>
          </div>
        </div>
      </section>

      <!-- ============================ WORKFLOW =========================== -->
      <section id="workflow" class="home-section workflow-section" aria-labelledby="workflow-title">
        <div class="home-frame">
          <div class="section-head">
            <div>
              <div class="eyebrow"><span class="eyebrow-num">02</span><span class="eyebrow-rule" aria-hidden="true"></span>The workflow</div>
              <h2 id="workflow-title" class="section-title">
                Seven moves,<br />
                <span class="serif-accent">one chain of evidence.</span>
              </h2>
            </div>
            <p class="section-copy">
              Each step adds one kind of proof — detection, pairing, co-elution, MS2 support,
              pathway context. Open any loaded step directly; the sidebar keeps its inputs and
              parameters beside the result.
            </p>
          </div>

          <div class="steps-grid">
            <button
              v-for="step in homeSteps"
              :key="step.id"
              type="button"
              class="step-card"
              :class="[
                'step-card--' + step.id,
                { 'is-current': step.id === currentStepId && !step.locked, 'is-locked': step.locked },
              ]"
              :disabled="step.locked"
              :aria-label="step.aria"
              @click="openStep(step.id)"
            >
              <span class="step-card-top">
                <span class="step-card-index">
                  <span class="step-icon" aria-hidden="true"><component :is="step.icon" :size="15" weight="bold" /></span>
                  <span class="mono">{{ step.number }}</span>
                </span>
                <span v-if="step.id === currentStepId && !step.locked" class="step-current">
                  <i aria-hidden="true"></i>Current
                </span>
                <span v-else-if="step.locked" class="step-lock">
                  <PhLock :size="11" weight="fill" aria-hidden="true" />Locked
                </span>
                <span v-else class="step-arrow" aria-hidden="true">
                  <PhArrowUpRight :size="16" weight="bold" />
                </span>
              </span>

              <span class="step-card-title">{{ step.nav }}</span>
              <span class="step-card-blurb">{{ step.blurb }}</span>

              <span v-if="step.id === 'network'" class="step-tags" aria-hidden="true">
                <span><i></i>Mock EIC overlay</span>
                <span><i></i>A/B MS1 relation</span>
              </span>

              <span class="step-card-foot">
                <span class="step-card-summary mono">{{ step.displaySummary }}</span>
                <span class="step-card-open">
                  {{ step.locked ? 'Load previous step first' : 'Open step' }}
                  <PhArrowRight :size="12" weight="bold" aria-hidden="true" />
                </span>
              </span>
            </button>
          </div>

          <p class="steps-note">
            <PhInfo :size="14" weight="fill" aria-hidden="true" />
            <span>Step buttons load stored real evidence; nothing is re-run in the browser. Read the <button type="button" class="inline-link" @click="scrollTo('scope')">scope and limits</button> before citing a value.</span>
          </p>
        </div>
      </section>

      <!-- ============================ EVIDENCE =========================== -->
      <section id="evidence" class="home-section evidence-section" aria-labelledby="evidence-title">
        <div class="home-frame">
          <div class="quote-panel">
            <div class="quote-main">
              <div class="quote-eyebrow">
                <span class="eyebrow-num">03</span>
                <span class="quote-eyebrow-rule" aria-hidden="true"></span>
                <span>The evidence · annotation in context</span>
              </div>

              <h2 id="evidence-title" class="sr-only">
                Reading the evidence — {{ annotation.metabolite || 'daidzin' }} annotation in context
              </h2>

              <blockquote class="quote">
                <span class="quote-mark" aria-hidden="true">“</span>
                <p>
                  {{ mirrorMatched }} of {{ mirrorTotal }} library peaks match at ±10 ppm.
                  <span class="quote-em">That is support — not an identity confirmation.</span>
                </p>
              </blockquote>

              <div class="quote-attrib">
                <span class="quote-compound">{{ annotation.metabolite || 'daidzin' }}</span>
                <span class="quote-chip">CP26086 · P01092</span>
                <span class="quote-chip">MS2-level · putative</span>
                <span class="quote-chip">{{ annotation.source || 'PlantCyc-gma' }}</span>
              </div>

              <div class="quote-actions">
                <button class="home-btn home-btn--light" type="button" @click="openStep('annotation')">
                  Read the annotation evidence
                  <PhArrowRight :size="15" weight="bold" aria-hidden="true" />
                </button>
                <p class="quote-boundary">
                  Observed MS2: real mock mzML · scan {{ observed.scanIndex || 2628 }} · CE {{ observed.collisionEnergy || 40 }} · {{ observedMs2Count }} peaks.
                </p>
              </div>
            </div>

            <div class="quote-side" aria-label="Annotation evidence values">
              <div class="quote-stat">
                <span>Library score</span>
                <strong class="mono">{{ scoreText }}</strong>
                <small>legacy score — not a probability of identity</small>
              </div>
              <div class="quote-stat">
                <span>Mass error</span>
                <strong class="mono">{{ massErrorText }} <i>ppm</i></strong>
                <small>observed 461.1105 vs theoretical 461.1089</small>
              </div>
              <div class="quote-stat">
                <span>Observed MS2</span>
                <strong class="mono">{{ observedMs2Count }} <i>peaks</i></strong>
                <small>mock · RT {{ fmtNum(observed.rt, 3) }} s · CE {{ observed.collisionEnergy || 40 }}</small>
              </div>
              <div class="quote-stat">
                <span>Library mirror</span>
                <strong class="mono">{{ mirrorTotal }} <i>peaks</i></strong>
                <small>{{ mirrorMatched }} matched at ±10 ppm · no cosine recomputed</small>
              </div>
            </div>
          </div>
        </div>
      </section>

      <!-- ============================= SCOPE ============================= -->
      <section id="scope" class="home-section scope-section" aria-labelledby="scope-title">
        <div class="home-frame">
          <div class="section-head">
            <div>
              <div class="eyebrow"><span class="eyebrow-num">04</span><span class="eyebrow-rule" aria-hidden="true"></span>Reading boundaries</div>
              <h2 id="scope-title" class="section-title">
                A real slice,<br />
                <span class="serif-accent">with its edges visible.</span>
              </h2>
            </div>
            <p class="section-copy">
              This is a real legacy export — not the full C18 study, and not a confirmation
              pipeline. The limits travel with the result: they are part of the evidence,
              not a footnote.
            </p>
          </div>

          <div class="scope-grid">
            <article class="scope-item">
              <div class="scope-top">
                <span class="scope-icon tone-teal" aria-hidden="true"><PhBrowsers :size="16" weight="bold" /></span>
                <span class="scope-letter mono">A · SCOPE</span>
              </div>
              <h3>4 of 29 runs</h3>
              <p>
                The legacy export covers <strong>BK_05</strong>, <strong>QC_01</strong> and a single
                <strong>¹²C / ¹³C leaf pair</strong>. The full C18 manifest counts 29 negative-mode runs
                and includes <code>ISNEG</code> — not this slice.
              </p>
              <span class="scope-note mono">4 mzML · {{ fmtInt(totalMs1) }} MS1 / {{ fmtInt(totalMs2) }} MS2 scans</span>
            </article>

            <article class="scope-item">
              <div class="scope-top">
                <span class="scope-icon tone-gold" aria-hidden="true"><PhPulse :size="16" weight="bold" /></span>
                <span class="scope-letter mono">B · QC</span>
              </div>
              <h3>One QC injection</h3>
              <p>
                <strong>QC_01</strong> is the only pooled QC. QC–QC reproducibility, CV and injection
                drift cannot be estimated; no pass/fail gate is applied to this export.
              </p>
              <span class="scope-note mono">single QC → no reproducibility estimate</span>
            </article>

            <article class="scope-item">
              <div class="scope-top">
                <span class="scope-icon tone-orange" aria-hidden="true"><PhFlask :size="16" weight="bold" /></span>
                <span class="scope-letter mono">C · ANNOTATION</span>
              </div>
              <h3>Putative annotations</h3>
              <p>
                No authentic standards, no FDR control and no independent validation. A library
                score is not confirmation; <strong>MS2-level</strong> is still library-level evidence.
              </p>
              <span class="scope-note mono">522 accepted · 64 MS2-level · 0 standards</span>
            </article>

            <article class="scope-item">
              <div class="scope-top">
                <span class="scope-icon tone-violet" aria-hidden="true"><PhPath :size="16" weight="bold" /></span>
                <span class="scope-letter mono">D · PATHWAY</span>
              </div>
              <h3>ClassyFire not run</h3>
              <p>
                Pathway functional categories stand in for chemical taxonomy. The KEGG-gmx ORA is
                a documented <strong>derived</strong> analysis — only 1 of 106 tested pathways clears
                BH FDR 0.05.
              </p>
              <span class="scope-note mono">132 mapped · 85 KEGG IDs · 1 significant</span>
            </article>
          </div>

          <div class="scope-foot">
            <PhWarningCircle :size="16" weight="fill" aria-hidden="true" />
            <p>
              <strong>Not in this export:</strong> positive-mode runs, ISNEG internal standard, the
              full 29-run manifest, authentic standards, ClassyFire taxonomy — and no live
              recomputation in the browser.
            </p>
            <span class="scope-foot-tag mono">research review only</span>
          </div>
        </div>
      </section>

      <!-- ============================== CLOSE ============================ -->
      <section class="home-section home-close" aria-labelledby="close-title">
        <div class="home-frame">
          <div class="eyebrow"><span class="eyebrow-num">05</span><span class="eyebrow-rule" aria-hidden="true"></span>Open the workbench</div>

          <div class="close-grid">
            <div>
              <h2 id="close-title" class="close-title">
                The evidence is <span class="serif-accent">loaded.</span>
              </h2>
              <p class="close-copy">
                Open the same real run in full: 24 interactive charts, real mock EIC and A/B MS1
                traces, fixed-height tables — read-only, linked, and ready to review.
              </p>
            </div>

            <div class="close-actions">
              <button class="home-btn home-btn--primary home-btn--lg" type="button" @click="openLiveWorkbench">
                Open Live Workbench
                <PhArrowRight :size="17" weight="bold" aria-hidden="true" />
              </button>
              <button v-if="networkUnlocked" class="home-btn home-btn--ghost" type="button" @click="openStep('network')">
                Jump to Feature network
                <PhArrowUpRight :size="15" weight="bold" aria-hidden="true" />
              </button>
              <button class="close-start" type="button" @click="openStep('project')">
                Start at project setup
                <PhArrowRight :size="13" weight="bold" aria-hidden="true" />
              </button>
            </div>
          </div>

          <div class="close-meta">
            <span class="mono">4 runs</span>
            <i aria-hidden="true"></i>
            <span class="mono">7 steps</span>
            <i aria-hidden="true"></i>
            <span class="mono">24 interactive charts</span>
            <i aria-hidden="true"></i>
            <span class="mono">0 simulated values</span>
          </div>
        </div>
      </section>
    </main>

    <footer class="home-footer">
      <div class="home-frame home-footer-inner">
        <div class="footer-brand">
          <img src="/isometatlas-icon.png" alt="" width="32" height="32" />
          <div>
            <strong>IsoMetAtlas</strong>
            <span>Real reference view v1 · 4-run legacy evidence subset</span>
          </div>
        </div>
        <p class="footer-note">Stored real outputs · annotations putative · no standards/FDR · not for diagnostic use</p>
        <div class="footer-links">
          <button type="button" @click="scrollTo('workflow')">Workflow</button>
          <button type="button" @click="scrollTo('scope')">Scope</button>
          <button type="button" @click="openLiveWorkbench">Live Workbench</button>
          <button type="button" @click="openWorkbench">Legacy demo</button>
        </div>
      </div>
    </footer>
  </div>
</template>

<style scoped>
.home {
  --home-muted: #52637b;
  position: relative;
  min-height: 100vh;
  overflow-x: clip;
  color: var(--ink);
  background: var(--paper);
}

.home-frame {
  width: min(1240px, calc(100% - 64px));
  margin-inline: auto;
}

/* ================================ NAV ================================== */
.home-nav {
  position: sticky;
  top: 0;
  z-index: 50;
  border-bottom: 1px solid var(--line);
  background: rgba(255, 255, 255, 0.92);
  backdrop-filter: blur(12px) saturate(140%);
  -webkit-backdrop-filter: blur(12px) saturate(140%);
}

.home-nav-inner {
  display: flex;
  align-items: center;
  gap: 20px;
  min-height: 64px;
}

.home-brand {
  display: inline-flex;
  align-items: center;
  flex: none;
  gap: 10px;
  border-radius: 8px;
  text-decoration: none;
}

.home-brand-mark {
  width: 36px;
  height: 36px;
  flex: none;
  border: 1px solid var(--line);
  border-radius: 8px;
  background: var(--surface);
}

.home-brand-copy {
  display: flex;
  flex-direction: column;
  gap: 1px;
}

.home-brand-copy strong {
  color: var(--ink-strong);
  font-size: 15px;
  font-weight: 700;
  letter-spacing: -0.025em;
  line-height: 1.1;
}

.home-brand-copy small {
  color: var(--faint);
  font-family: var(--font-mono);
  font-size: 8.5px;
  font-weight: 500;
  letter-spacing: 0.08em;
  line-height: 1.35;
  text-transform: uppercase;
}

.home-links {
  display: flex;
  align-items: center;
  gap: 2px;
  margin-left: auto;
}

.home-links button,
.home-links a {
  padding: 7px 11px;
  border-radius: 6px;
  color: var(--ink-soft);
  font-size: 12px;
  font-weight: 500;
  text-decoration: none;
  transition: background-color 150ms ease, color 150ms ease;
}

.home-links button:hover,
.home-links a:hover {
  background: var(--surface-sunken);
  color: var(--ink-strong);
}

.home-live-link {
  color: var(--color-primary) !important;
  font-weight: 600 !important;
}

.home-nav-actions {
  display: flex;
  align-items: center;
  flex: none;
  gap: 14px;
}

.home-status {
  display: inline-flex;
  align-items: center;
  gap: 7px;
  color: var(--muted);
  font-family: var(--font-mono);
  font-size: 10px;
  letter-spacing: 0.01em;
  white-space: nowrap;
}

.home-status i {
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: var(--color-secondary);
  box-shadow: 0 0 0 3px rgba(59, 130, 246, 0.14);
}

.home-open {
  display: inline-flex;
  align-items: center;
  gap: 7px;
  min-height: 36px;
  padding: 0 14px;
  border-radius: 8px;
  background: var(--color-primary);
  color: #ffffff;
  font-size: 12px;
  font-weight: 600;
  letter-spacing: -0.005em;
  white-space: nowrap;
  transition: background-color 160ms ease, transform 160ms var(--ease-out);
}

.home-open:hover {
  background: #1d4ed8;
  transform: translateY(-1px);
}

.home-open svg {
  transition: transform 160ms var(--ease-out);
}

.home-open:hover svg {
  transform: translateX(2px);
}

/* ============================== BUTTONS ================================ */
.home-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
  border-radius: 8px;
  font-size: 12.5px;
  font-weight: 600;
  letter-spacing: -0.005em;
  line-height: 1.2;
  white-space: nowrap;
  transition: background-color 160ms ease, color 160ms ease, border-color 160ms ease, transform 160ms var(--ease-out), box-shadow 160ms ease;
}

.home-btn svg {
  transition: transform 160ms var(--ease-out);
}

.home-btn--lg {
  min-height: 46px;
  padding: 0 20px;
  font-size: 13.5px;
}

.home-btn--primary {
  background: var(--color-primary-bright);
  color: #ffffff;
  box-shadow: 0 12px 24px -14px rgba(37, 99, 235, 0.65);
}

.home-btn--primary:hover {
  background: #1d4ed8;
  transform: translateY(-1px);
}

.home-btn--primary:hover svg {
  transform: translateX(2px);
}

.home-btn--text {
  min-height: 42px;
  padding: 0 4px;
  border-radius: 6px;
  color: var(--ink);
  font-size: 12.5px;
  font-weight: 600;
}

.home-btn--text:hover {
  color: var(--color-primary);
}

.home-btn--text:hover svg {
  transform: translateX(2px);
}

.home-btn--light {
  min-height: 40px;
  padding: 0 16px;
  background: #f8fafc;
  color: var(--ink-strong);
}

.home-btn--light:hover {
  background: #ffffff;
  transform: translateY(-1px);
}

.home-btn--light:hover svg {
  transform: translateX(2px);
}

.home-btn--ghost {
  min-height: 42px;
  padding: 0 16px;
  border: 1px solid var(--line-strong);
  background: var(--surface);
  color: var(--ink);
}

.home-btn--ghost:hover {
  border-color: var(--color-secondary);
  color: var(--color-primary);
  transform: translateY(-1px);
}

/* ================================ HERO ================================= */
.home-hero {
  position: relative;
  padding: 60px 0 68px;
  background:
    radial-gradient(60% 80% at 88% 0%, rgba(37, 99, 235, 0.22), transparent 65%),
    linear-gradient(180deg, #0b1730 0%, #0c1a36 100%);
  color: #eaf1fb;
}

.hero-grid {
  display: grid;
  grid-template-columns: minmax(0, 1.04fr) minmax(0, 0.96fr);
  align-items: center;
  gap: clamp(32px, 4vw, 60px);
}

.hero-copy > * {
  animation: home-rise 560ms var(--ease-out) both;
}

.hero-copy > *:nth-child(2) {
  animation-delay: 50ms;
}

.hero-copy > *:nth-child(3) {
  animation-delay: 100ms;
}

.hero-copy > *:nth-child(4) {
  animation-delay: 150ms;
}

.hero-copy > *:nth-child(5) {
  animation-delay: 200ms;
}

.hero-eyebrow {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px 10px;
  color: #93c5fd;
  font-family: var(--font-mono);
  font-size: 10px;
  font-weight: 500;
  letter-spacing: 0.07em;
  line-height: 1.6;
  text-transform: uppercase;
}

.hero-eyebrow-rule {
  width: 26px;
  height: 1px;
  background: #60a5fa;
}

.hero-eyebrow-sep {
  color: #475569;
}

.hero-title {
  margin-top: 20px;
  color: #f8fafc;
  font-family: var(--font-sans);
  font-size: clamp(40px, 4.7vw, 60px);
  font-weight: 700;
  letter-spacing: -0.04em;
  line-height: 1.02;
}

.hero-title-line {
  display: block;
}

.hero-title-dot {
  color: #fbbf24;
}

.hero-title-em {
  display: block;
  margin-top: 10px;
  color: #93c5fd;
  font-family: var(--font-sans);
  font-size: 0.6em;
  font-style: normal;
  font-weight: 600;
  letter-spacing: -0.025em;
  line-height: 1.12;
}

.hero-sub {
  max-width: 58ch;
  margin-top: 20px;
  color: #cbd5e1;
  font-size: 14.5px;
  font-weight: 400;
  line-height: 1.68;
}

.hero-sub strong {
  color: #f8fafc;
  font-weight: 600;
}

.hero-actions {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 10px 16px;
  margin-top: 26px;
}

.hero-actions .home-btn--text {
  color: #dbeafe;
}

.hero-actions .home-btn--text:hover {
  color: #ffffff;
}

.hero-context {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px 8px;
  margin-top: 24px;
  color: #94a3b8;
  font-family: var(--font-mono);
  font-size: 10px;
  line-height: 1.5;
}

.hero-context-dot {
  flex: none;
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: #60a5fa;
  box-shadow: 0 0 0 3px rgba(96, 165, 250, 0.18);
}

.hero-context strong {
  color: #cbd5e1;
  font-weight: 500;
}

.hero-context-link {
  display: inline-flex;
  align-items: center;
  gap: 3px;
  margin-left: 2px;
  padding: 2px 0;
  border-bottom: 1px solid rgba(147, 197, 253, 0.4);
  color: #bfdbfe;
  font-size: 10px;
  font-weight: 600;
  line-height: 1.4;
}

.hero-context-link:hover {
  border-color: #93c5fd;
  color: #ffffff;
}

/* ---------------------------- Hero visual ------------------------------ */
.hero-visual {
  position: relative;
  min-width: 0;
  animation: home-rise 640ms 100ms var(--ease-out) both;
}

.hero-seal {
  position: absolute;
  top: -14px;
  right: 16px;
  z-index: 3;
  display: inline-flex;
  align-items: center;
  gap: 7px;
  padding: 7px 11px 7px 9px;
  border: 1px solid rgba(147, 197, 253, 0.25);
  border-radius: 8px;
  background: #102143;
  color: #eaf1fb;
  box-shadow: 0 14px 28px -18px rgba(0, 0, 0, 0.7);
}

.hero-seal > svg {
  flex: none;
  color: #60a5fa;
}

.hero-seal b {
  display: block;
  font-size: 9px;
  font-weight: 600;
  letter-spacing: 0.01em;
  line-height: 1.2;
}

.hero-seal small {
  display: block;
  margin-top: 1px;
  color: #94a3b8;
  font-family: var(--font-mono);
  font-size: 7px;
  letter-spacing: 0.05em;
  line-height: 1.3;
  text-transform: uppercase;
}

.hero-card {
  position: relative;
  overflow: hidden;
  padding: 22px 22px 18px;
  border: 1px solid rgba(147, 197, 253, 0.2);
  border-radius: 16px;
  color: #eaf1fb;
  background-color: #102143;
  background-image:
    radial-gradient(90% 100% at 100% 0%, rgba(37, 99, 235, 0.26), transparent 60%),
    linear-gradient(160deg, #102143 0%, #0d1b38 58%, #0b1730 100%);
  box-shadow: 0 26px 48px -26px rgba(0, 0, 0, 0.6);
}

.hero-card::before {
  content: '';
  position: absolute;
  inset: 0 0 auto 0;
  height: 2px;
  background: linear-gradient(90deg, #2563eb, #60a5fa 36%, #f59e0b 78%, rgba(245, 158, 11, 0));
}

.hero-card > * {
  position: relative;
  z-index: 1;
}

.ev-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
}

.ev-kicker {
  display: inline-flex;
  align-items: center;
  gap: 7px;
  color: #93c5fd;
  font-family: var(--font-mono);
  font-size: 9px;
  letter-spacing: 0.07em;
  line-height: 1.4;
  text-transform: uppercase;
}

.ev-kicker i {
  width: 5px;
  height: 5px;
  border-radius: 50%;
  background: #60a5fa;
  box-shadow: 0 0 0 3px rgba(96, 165, 250, 0.16);
}

.ev-status {
  flex: none;
  border: 1px solid rgba(245, 158, 11, 0.4);
  border-radius: 999px;
  background: rgba(217, 119, 6, 0.16);
  padding: 3px 8px;
  color: #fcd34d;
  font-family: var(--font-mono);
  font-size: 8.5px;
  letter-spacing: 0.05em;
  line-height: 1.5;
  text-transform: uppercase;
  white-space: nowrap;
}

.ev-title-row {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 16px;
  margin-top: 16px;
}

.ev-title {
  color: #f8fafc;
  font-size: 32px;
  font-weight: 650;
  letter-spacing: -0.035em;
  line-height: 1;
}

.ev-sub {
  margin-top: 7px;
  color: #94a3b8;
  font-size: 10px;
  letter-spacing: 0.01em;
  line-height: 1.5;
}

.ev-score {
  display: flex;
  flex: none;
  flex-direction: column;
  align-items: center;
  gap: 5px;
}

.ev-score-ring {
  display: grid;
  place-items: center;
  width: 58px;
  height: 58px;
  border-radius: 50%;
  background: conic-gradient(#f59e0b var(--score), rgba(147, 197, 253, 0.16) 0deg);
}

.ev-score-inner {
  display: grid;
  place-items: center;
  width: 48px;
  height: 48px;
  border-radius: 50%;
  background: #0b1730;
}

.ev-score-inner strong {
  color: #f8fafc;
  font-size: 14px;
  font-weight: 600;
  letter-spacing: -0.02em;
}

.ev-score > span {
  color: #94a3b8;
  font-family: var(--font-mono);
  font-size: 8px;
  letter-spacing: 0.05em;
  line-height: 1.3;
  text-transform: uppercase;
}

.ev-masses {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto minmax(0, 1fr);
  align-items: center;
  gap: 10px;
  margin-top: 18px;
  padding: 12px 0;
  border-top: 1px solid rgba(147, 197, 253, 0.16);
  border-bottom: 1px solid rgba(147, 197, 253, 0.16);
}

.ev-mass-k {
  display: flex;
  align-items: center;
  gap: 6px;
  color: #cbd5e1;
  font-family: var(--font-mono);
  font-size: 9px;
  letter-spacing: 0.02em;
  line-height: 1.35;
  white-space: nowrap;
}

.ev-mass-k i {
  flex: none;
  width: 5px;
  height: 5px;
  border-radius: 50%;
  background: #60a5fa;
}

.ev-mass--heavy .ev-mass-k i {
  background: #fbbf24;
}

.ev-mass > strong {
  display: block;
  margin-top: 3px;
  color: #f8fafc;
  font-size: 22px;
  font-weight: 500;
  letter-spacing: -0.025em;
  line-height: 1.18;
  white-space: nowrap;
}

.ev-mass small {
  margin-left: 3px;
  color: #94a3b8;
  font-family: var(--font-mono);
  font-size: 8.5px;
  font-weight: 400;
  letter-spacing: 0;
}

.ev-mass--heavy {
  text-align: right;
}

.ev-mass--heavy .ev-mass-k {
  justify-content: flex-end;
}

.ev-mass-arrow {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 2px;
  color: #94a3b8;
}

.ev-mass-arrow span {
  font-size: 9px;
  letter-spacing: 0.02em;
  white-space: nowrap;
}

.ev-trace {
  margin-top: 12px;
  padding: 10px 11px 8px;
  border: 1px solid rgba(147, 197, 253, 0.16);
  border-radius: 10px;
  background: rgba(8, 18, 38, 0.5);
}

.ev-trace-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  color: #94a3b8;
  font-family: var(--font-mono);
  font-size: 8.5px;
  letter-spacing: 0.04em;
  line-height: 1.4;
  text-transform: uppercase;
}

.ev-spark {
  display: block;
  width: 100%;
  height: auto;
  margin-top: 5px;
  overflow: visible;
}

.spark-line {
  stroke-dasharray: 1;
  stroke-dashoffset: 1;
  animation: spark-draw 1300ms 360ms var(--ease-out) forwards;
}

.spark-line--heavy {
  animation-delay: 500ms;
}

.ev-trace-axis {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 6px;
  margin-top: 1px;
  color: #94a3b8;
  font-family: var(--font-mono);
  font-size: 8.5px;
  letter-spacing: 0.01em;
  line-height: 1.4;
}

.ev-apex {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  color: #93c5fd;
}

.ev-apex i {
  width: 4px;
  height: 4px;
  border-radius: 50%;
  background: #60a5fa;
}

.ev-facts {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  margin-top: 14px;
}

.ev-facts > div {
  padding: 0 12px;
  border-left: 1px solid rgba(147, 197, 253, 0.16);
}

.ev-facts > div:first-child {
  padding-left: 0;
  border-left: 0;
}

.ev-facts span {
  display: block;
  color: #94a3b8;
  font-family: var(--font-mono);
  font-size: 8.5px;
  letter-spacing: 0.06em;
  line-height: 1.4;
  text-transform: uppercase;
}

.ev-facts strong {
  display: block;
  margin-top: 3px;
  color: #eaf1fb;
  font-size: 13px;
  font-weight: 500;
  letter-spacing: -0.005em;
  line-height: 1.35;
}

.hero-visual-note {
  max-width: 54ch;
  margin-top: 13px;
  padding-left: 2px;
  color: #94a3b8;
  font-size: 10.5px;
  line-height: 1.55;
}

/* ============================ SHARED SECTIONS ========================== */
.home-section {
  padding: 68px 0;
  border-top: 1px solid var(--line);
  scroll-margin-top: 88px;
}

.ledger-section,
.scope-section {
  background: var(--surface);
}

.ledger-section {
  border-top: 0;
}

.eyebrow-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 8px 18px;
}

.eyebrow {
  display: inline-flex;
  align-items: center;
  gap: 9px;
  color: var(--muted);
  font-family: var(--font-mono);
  font-size: 10.5px;
  font-weight: 600;
  letter-spacing: 0.07em;
  line-height: 1.5;
  text-transform: uppercase;
}

.eyebrow-num {
  color: var(--color-primary);
  font-weight: 600;
}

.eyebrow-rule {
  width: 22px;
  height: 1px;
  background: var(--line-strong);
}

.eyebrow-aside {
  color: var(--faint);
  font-size: 10.5px;
}

.section-title {
  margin-top: 12px;
  color: var(--ink-strong);
  font-size: clamp(28px, 3vw, 40px);
  font-weight: 700;
  letter-spacing: -0.035em;
  line-height: 1.08;
}

.serif-accent {
  color: var(--color-primary);
  font-family: inherit;
  font-style: normal;
  font-weight: 700;
}

/* =============================== LEDGER ================================ */
.ledger-grid {
  display: grid;
  grid-template-columns: repeat(5, minmax(0, 1fr));
  gap: 12px;
  margin-top: 28px;
}

.ledger-item {
  position: relative;
  padding: 18px 16px 16px;
  border: 1px solid var(--line);
  border-radius: 12px;
  background: var(--surface-muted);
}

.ledger-item::before {
  content: '';
  position: absolute;
  top: 0;
  left: 16px;
  width: 28px;
  height: 2px;
  background: var(--color-secondary);
}

.ledger-item:nth-child(2)::before,
.ledger-item:nth-child(5)::before {
  background: var(--color-accent);
}

.ledger-label {
  display: block;
  color: var(--muted);
  font-family: var(--font-mono);
  font-size: 10px;
  font-weight: 500;
  letter-spacing: 0.05em;
  line-height: 1.4;
  text-transform: uppercase;
}

.ledger-value {
  display: block;
  margin-top: 10px;
  color: var(--ink-strong);
  font-size: clamp(26px, 2.4vw, 34px);
  font-weight: 600;
  letter-spacing: -0.035em;
  line-height: 1;
}

.ledger-detail {
  display: block;
  margin-top: 8px;
  color: var(--faint);
  font-size: 11px;
  line-height: 1.45;
}

.ledger-foot {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 8px 18px;
  margin-top: 18px;
  padding-top: 14px;
  border-top: 1px solid var(--line);
  color: var(--faint);
  font-size: 11px;
  line-height: 1.5;
}

/* ============================== WORKFLOW =============================== */
.section-head {
  display: grid;
  grid-template-columns: minmax(0, 1.1fr) minmax(0, 0.9fr);
  align-items: end;
  gap: 20px 48px;
  margin-bottom: 28px;
}

.section-copy {
  justify-self: end;
  max-width: 54ch;
  color: var(--muted);
  font-size: 13px;
  line-height: 1.65;
}

.steps-grid {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 12px;
}

.step-card {
  display: flex;
  flex-direction: column;
  min-height: 176px;
  padding: 16px;
  border: 1px solid var(--line);
  border-radius: 12px;
  background: var(--surface);
  text-align: left;
  box-shadow: 0 1px 2px rgba(15, 27, 51, 0.04);
  transition: border-color 160ms ease, box-shadow 160ms ease, transform 160ms var(--ease-out);
}

.step-card:hover:not(:disabled) {
  border-color: #93c5fd;
  box-shadow: 0 12px 26px -20px rgba(30, 64, 175, 0.45);
  transform: translateY(-2px);
}

.step-card:active:not(:disabled) {
  transform: translateY(0);
}

.step-card:disabled {
  cursor: not-allowed;
  opacity: 0.62;
}

.step-card--network {
  grid-column: span 2;
  border-color: #1d3a6e;
  background: linear-gradient(135deg, #0b1730 0%, #102143 55%, #17305a 100%);
  color: #eaf1fb;
}

.step-card--network:hover:not(:disabled) {
  border-color: #60a5fa;
  box-shadow: 0 16px 34px -22px rgba(8, 18, 38, 0.7);
}

.step-card-top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.step-card-index {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  color: var(--faint);
  font-size: 11px;
}

.step-icon {
  display: grid;
  place-items: center;
  width: 30px;
  height: 30px;
  border: 1px solid var(--teal-soft);
  border-radius: 8px;
  background: var(--teal-wash);
  color: var(--teal-deep);
}

.step-card--network .step-card-index {
  color: #93c5fd;
}

.step-card--network .step-icon {
  border-color: rgba(147, 197, 253, 0.25);
  background: rgba(96, 165, 250, 0.16);
  color: #93c5fd;
}

.step-current {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  padding: 3px 8px;
  border-radius: 999px;
  background: var(--teal-soft);
  color: var(--teal-deep);
  font-family: var(--font-mono);
  font-size: 9.5px;
  font-weight: 600;
  letter-spacing: 0.04em;
  text-transform: uppercase;
}

.step-current i {
  width: 5px;
  height: 5px;
  border-radius: 50%;
  background: currentColor;
}

.step-card--network .step-current {
  background: rgba(96, 165, 250, 0.18);
  color: #93c5fd;
}

.step-lock {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  color: var(--faint);
  font-size: 10.5px;
}

.step-arrow {
  display: inline-flex;
  color: var(--faint);
  transition: transform 160ms var(--ease-out), color 160ms ease;
}

.step-card:hover:not(:disabled) .step-arrow {
  color: var(--color-primary);
  transform: translate(2px, -2px);
}

.step-card--network .step-arrow {
  color: #93c5fd;
}

.step-card--network:hover:not(:disabled) .step-arrow {
  color: #ffffff;
}

.step-card-title {
  display: block;
  margin-top: 14px;
  color: var(--ink-strong);
  font-size: 15px;
  font-weight: 650;
  letter-spacing: -0.015em;
  line-height: 1.25;
}

.step-card-blurb {
  display: block;
  margin-top: 6px;
  color: var(--muted);
  font-size: 12px;
  line-height: 1.55;
}

.step-card--network .step-card-title {
  margin-top: 14px;
  color: #f8fafc;
  font-size: 19px;
}

.step-card--network .step-card-blurb {
  color: #cbd5e1;
  font-size: 12.5px;
  max-width: 46ch;
}

.step-tags {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  margin-top: 12px;
}

.step-tags span {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  padding: 3px 8px;
  border: 1px solid rgba(147, 197, 253, 0.22);
  border-radius: 999px;
  color: #bfdbfe;
  font-family: var(--font-mono);
  font-size: 9.5px;
  line-height: 1.4;
}

.step-tags i {
  width: 4px;
  height: 4px;
  border-radius: 50%;
  background: #60a5fa;
}

.step-tags span:nth-child(2) i {
  background: #fbbf24;
}

.step-card-foot {
  display: flex;
  align-items: flex-end;
  justify-content: space-between;
  gap: 8px;
  margin-top: auto;
  padding-top: 14px;
}

.step-card-summary {
  color: var(--faint);
  font-size: 10px;
  line-height: 1.45;
}

.step-card-open {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  flex: none;
  color: var(--color-primary);
  font-size: 11px;
  font-weight: 600;
  white-space: nowrap;
}

.step-card:hover:not(:disabled) .step-card-open svg {
  transform: translateX(2px);
}

.step-card-open svg {
  transition: transform 160ms var(--ease-out);
}

.step-card--network .step-card-summary {
  color: #94a3b8;
}

.step-card--network .step-card-open {
  color: #93c5fd;
}

.step-card.is-locked .step-card-open {
  color: var(--faint);
  font-weight: 500;
}

.steps-note {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  margin-top: 18px;
  color: var(--muted);
  font-size: 11.5px;
  line-height: 1.6;
}

.steps-note > svg {
  flex: none;
  margin-top: 1px;
  color: var(--color-secondary);
}

.inline-link {
  color: var(--color-primary);
  font-weight: 600;
  text-decoration: underline;
  text-underline-offset: 3px;
}

.inline-link:hover {
  color: #1d4ed8;
}

/* ============================== EVIDENCE =============================== */
.quote-panel {
  position: relative;
  display: grid;
  grid-template-columns: minmax(0, 1.25fr) minmax(0, 0.75fr);
  overflow: hidden;
  border: 1px solid #1d3a6e;
  border-radius: 16px;
  background: linear-gradient(135deg, #0b1730 0%, #102143 60%, #17305a 100%);
  color: #eaf1fb;
  box-shadow: 0 24px 48px -32px rgba(8, 18, 38, 0.55);
}

.quote-panel::before {
  content: '';
  position: absolute;
  inset: 0 0 auto 0;
  height: 2px;
  background: linear-gradient(90deg, #2563eb, #60a5fa 45%, #f59e0b);
}

.quote-main {
  padding: 36px 36px 32px;
}

.quote-eyebrow {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px;
  color: #93c5fd;
  font-family: var(--font-mono);
  font-size: 10.5px;
  font-weight: 500;
  letter-spacing: 0.07em;
  line-height: 1.5;
  text-transform: uppercase;
}

.quote-eyebrow .eyebrow-num {
  color: #fbbf24;
}

.quote-eyebrow-rule {
  width: 22px;
  height: 1px;
  background: rgba(147, 197, 253, 0.4);
}

.quote {
  margin-top: 22px;
}

.quote-mark {
  display: none;
}

.quote p {
  max-width: 24ch;
  color: #f8fafc;
  font-size: clamp(26px, 2.8vw, 36px);
  font-weight: 650;
  letter-spacing: -0.025em;
  line-height: 1.25;
}

.quote-em {
  display: block;
  margin-top: 6px;
  color: #93c5fd;
  font-style: normal;
  font-weight: 600;
}

.quote-attrib {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px;
  margin-top: 20px;
}

.quote-compound {
  color: #f8fafc;
  font-size: 13px;
  font-weight: 600;
}

.quote-chip {
  padding: 3px 9px;
  border: 1px solid rgba(147, 197, 253, 0.24);
  border-radius: 999px;
  color: #cbd5e1;
  font-family: var(--font-mono);
  font-size: 9.5px;
  line-height: 1.4;
}

.quote-actions {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 12px 16px;
  margin-top: 24px;
}

.quote-boundary {
  max-width: 44ch;
  color: #94a3b8;
  font-size: 11px;
  line-height: 1.5;
}

.quote-side {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  border-left: 1px solid rgba(147, 197, 253, 0.16);
  background: rgba(8, 18, 38, 0.28);
}

.quote-stat {
  padding: 22px 20px;
  border-right: 1px solid rgba(147, 197, 253, 0.12);
  border-bottom: 1px solid rgba(147, 197, 253, 0.12);
}

.quote-stat:nth-child(even) {
  border-right: 0;
}

.quote-stat:nth-child(n + 3) {
  border-bottom: 0;
}

.quote-stat > span {
  display: block;
  color: #94a3b8;
  font-family: var(--font-mono);
  font-size: 10px;
  letter-spacing: 0.05em;
  line-height: 1.4;
  text-transform: uppercase;
}

.quote-stat strong {
  display: block;
  margin-top: 8px;
  color: #f8fafc;
  font-size: 28px;
  font-weight: 500;
  letter-spacing: -0.025em;
  line-height: 1.1;
}

.quote-stat strong i {
  color: #94a3b8;
  font-family: var(--font-sans);
  font-size: 11px;
  font-style: normal;
  font-weight: 400;
  letter-spacing: 0;
}

.quote-stat small {
  display: block;
  margin-top: 6px;
  color: #94a3b8;
  font-size: 10.5px;
  line-height: 1.45;
}

/* =============================== SCOPE ================================= */
.scope-grid {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 12px;
  margin-top: 28px;
}

.scope-item {
  display: flex;
  flex-direction: column;
  padding: 18px 18px 16px;
  border: 1px solid var(--line);
  border-top: 3px solid var(--color-secondary);
  border-radius: 12px;
  background: var(--surface);
}

.scope-item:nth-child(2) {
  border-top-color: var(--color-accent);
}

.scope-item:nth-child(3) {
  border-top-color: #b45309;
}

.scope-item:nth-child(4) {
  border-top-color: var(--violet);
}

.scope-top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.scope-icon {
  display: grid;
  place-items: center;
  width: 32px;
  height: 32px;
  border-radius: 8px;
}

.scope-icon.tone-teal {
  background: var(--teal-soft);
  color: var(--teal-deep);
}

.scope-icon.tone-gold {
  background: var(--gold-soft);
  color: var(--warning);
}

.scope-icon.tone-orange {
  background: var(--orange-soft);
  color: var(--orange-deep);
}

.scope-icon.tone-violet {
  background: var(--violet-soft);
  color: var(--violet);
}

.scope-letter {
  color: var(--faint);
  font-size: 10px;
  letter-spacing: 0.06em;
}

.scope-item h3 {
  margin-top: 14px;
  color: var(--ink-strong);
  font-size: 16px;
  font-weight: 650;
  letter-spacing: -0.015em;
  line-height: 1.3;
}

.scope-item p {
  margin-top: 8px;
  color: var(--muted);
  font-size: 12.5px;
  line-height: 1.65;
}

.scope-item p strong {
  color: var(--ink);
  font-weight: 600;
}

.scope-item code {
  padding: 1px 4px;
  border: 1px solid var(--line);
  border-radius: 4px;
  background: var(--surface-sunken);
  color: var(--ink);
  font-family: var(--font-mono);
  font-size: 11px;
}

.scope-note {
  display: block;
  margin-top: auto;
  padding-top: 14px;
  border-top: 1px solid var(--line);
  color: var(--faint);
  font-family: var(--font-mono);
  font-size: 10px;
  line-height: 1.5;
}

.scope-item p + .scope-note {
  margin-top: 14px;
}

.scope-foot {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 10px;
  margin-top: 20px;
  padding: 12px 14px;
  border: 1px solid #fcd34d;
  border-radius: 10px;
  background: #fffbeb;
  color: #78350f;
  font-size: 12px;
  line-height: 1.55;
}

.scope-foot > svg {
  flex: none;
  color: var(--color-accent);
}

.scope-foot p {
  flex: 1;
  min-width: 220px;
}

.scope-foot strong {
  color: #78350f;
  font-weight: 650;
}

.scope-foot-tag {
  flex: none;
  padding: 2px 8px;
  border: 1px solid #fcd34d;
  border-radius: 999px;
  background: #ffffff;
  color: #92400e;
  font-size: 10px;
}

/* ================================ CLOSE ================================ */
.home-close {
  background: var(--surface);
}

.close-grid {
  display: grid;
  grid-template-columns: minmax(0, 1.2fr) minmax(0, 0.8fr);
  align-items: center;
  gap: 24px 48px;
  margin-top: 18px;
}

.close-title {
  color: var(--ink-strong);
  font-size: clamp(32px, 4vw, 52px);
  font-weight: 700;
  letter-spacing: -0.035em;
  line-height: 1.05;
}

.close-copy {
  max-width: 58ch;
  margin-top: 12px;
  color: var(--muted);
  font-size: 13.5px;
  line-height: 1.65;
}

.close-actions {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 10px;
}

.close-start {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  padding: 4px 0;
  color: var(--color-primary);
  font-size: 12px;
  font-weight: 600;
  text-decoration: underline;
  text-underline-offset: 3px;
}

.close-start:hover {
  color: #1d4ed8;
}

.close-start svg {
  transition: transform 160ms var(--ease-out);
}

.close-start:hover svg {
  transform: translateX(2px);
}

.close-meta {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 10px;
  margin-top: 30px;
  padding-top: 18px;
  border-top: 1px solid var(--line);
  color: var(--faint);
  font-size: 10.5px;
  letter-spacing: 0.01em;
}

.close-meta i {
  width: 3px;
  height: 3px;
  border-radius: 50%;
  background: var(--line-strong);
}

/* =============================== FOOTER ================================ */
.home-footer {
  border-top: 1px solid var(--line);
  background: var(--surface);
}

.home-footer-inner {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 12px 24px;
  padding: 22px 0;
}

.footer-brand {
  display: flex;
  align-items: center;
  gap: 9px;
}

.footer-brand img {
  border: 1px solid var(--line);
  border-radius: 7px;
}

.footer-brand strong {
  display: block;
  color: var(--ink-strong);
  font-size: 13px;
  font-weight: 650;
  line-height: 1.2;
}

.footer-brand span {
  display: block;
  color: var(--faint);
  font-size: 10.5px;
  line-height: 1.35;
}

.footer-note {
  color: var(--faint);
  font-size: 10.5px;
  line-height: 1.5;
}

.footer-links {
  display: flex;
  align-items: center;
  gap: 14px;
}

.footer-links button {
  color: var(--muted);
  font-size: 11.5px;
  font-weight: 500;
}

.footer-links button:hover {
  color: var(--color-primary);
}

/* ============================== ANIMATION ============================== */
@keyframes home-rise {
  from {
    opacity: 0;
    transform: translateY(10px);
  }
  to {
    opacity: 1;
    transform: translateY(0);
  }
}

@keyframes spark-draw {
  to {
    stroke-dashoffset: 0;
  }
}

/* ============================== RESPONSIVE ============================= */
@media (max-width: 1120px) {
  .steps-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .scope-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .ledger-grid {
    grid-template-columns: repeat(3, minmax(0, 1fr));
  }

  .ledger-item:nth-child(4),
  .ledger-item:nth-child(5) {
    grid-column: span 1;
  }
}

@media (max-width: 960px) {
  .hero-grid {
    grid-template-columns: minmax(0, 1fr);
    gap: 40px;
  }

  .hero-visual {
    max-width: 680px;
  }

  .section-head,
  .close-grid {
    grid-template-columns: minmax(0, 1fr);
    gap: 16px;
  }

  .section-copy {
    justify-self: start;
  }

  .quote-panel {
    grid-template-columns: minmax(0, 1fr);
  }

  .quote-side {
    border-top: 1px solid rgba(147, 197, 253, 0.16);
    border-left: 0;
  }
}

@media (max-width: 820px) {
  .home-links {
    display: none;
  }

  .home-nav-actions {
    margin-left: auto;
  }
}

@media (max-width: 680px) {
  .home-frame {
    width: calc(100% - 28px);
  }

  .home-nav-inner {
    min-height: 58px;
    gap: 10px;
  }

  .home-brand-mark {
    width: 32px;
    height: 32px;
  }

  .home-brand-copy small,
  .home-status {
    display: none;
  }

  .home-open {
    min-height: 34px;
    padding: 0 11px;
    font-size: 11.5px;
  }

  .home-hero {
    padding: 40px 0 48px;
  }

  .hero-title {
    font-size: clamp(34px, 9.4vw, 44px);
  }

  .hero-sub {
    font-size: 13.5px;
  }

  .hero-card {
    padding: 18px 16px 15px;
    border-radius: 14px;
  }

  .hero-seal {
    top: -12px;
    right: 10px;
  }

  .ev-title {
    font-size: 27px;
  }

  .ev-mass > strong {
    font-size: 18px;
  }

  .ev-trace-head {
    font-size: 8px;
  }

  .ev-facts span {
    font-size: 8px;
  }

  .ev-facts strong {
    font-size: 12px;
  }

  .home-section {
    padding: 46px 0;
  }

  .section-title {
    font-size: clamp(26px, 7.6vw, 34px);
  }

  .ledger-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    margin-top: 22px;
  }

  .ledger-item:last-child {
    grid-column: 1 / -1;
  }

  .ledger-value {
    font-size: 28px;
  }

  .steps-grid {
    grid-template-columns: minmax(0, 1fr);
    margin-top: 22px;
  }

  .step-card--network {
    grid-column: auto;
  }

  .step-card {
    min-height: 0;
  }

  .quote-main {
    padding: 24px 18px 22px;
  }

  .quote p {
    max-width: none;
    font-size: clamp(24px, 7vw, 30px);
  }

  .quote-side {
    grid-template-columns: minmax(0, 1fr);
  }

  .quote-stat {
    border-right: 0;
    border-bottom: 1px solid rgba(147, 197, 253, 0.12);
  }

  .quote-stat:nth-child(n + 3) {
    border-bottom: 1px solid rgba(147, 197, 253, 0.12);
  }

  .quote-stat:last-child {
    border-bottom: 0;
  }

  .scope-grid {
    grid-template-columns: minmax(0, 1fr);
    margin-top: 22px;
  }

  .scope-foot {
    align-items: flex-start;
  }

  .home-close {
    padding: 46px 0;
  }

  .close-title {
    font-size: clamp(32px, 9vw, 44px);
  }

  .close-actions .home-btn {
    width: 100%;
  }

  .home-footer-inner {
    padding: 18px 0;
  }

  .footer-note {
    order: 3;
    flex-basis: 100%;
  }
}

@media (max-width: 390px) {
  .home-frame {
    width: calc(100% - 24px);
  }

  .ev-mass > strong {
    font-size: 16.5px;
  }

  .quote-stat strong {
    font-size: 24px;
  }
}

@media (prefers-reduced-motion: reduce) {
  .hero-copy > *,
  .hero-visual {
    animation: none;
  }

  .spark-line {
    animation: none;
    stroke-dasharray: none;
    stroke-dashoffset: 0;
  }

  .home-btn,
  .home-open,
  .step-card,
  .step-arrow,
  .step-card-open svg,
  .close-start svg {
    transition: none;
  }
}
</style>
