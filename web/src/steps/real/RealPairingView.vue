<script setup>
import { computed } from 'vue'
import {
  PhArrowRight,
  PhArrowsLeftRight,
  PhCheckCircle,
  PhInfo,
  PhWarningCircle,
} from '@phosphor-icons/vue'
import ChartCard from '../../components/charts/ChartCard.vue'
import MetricStrip from '../../components/MetricStrip.vue'
import DataTable from '../../components/DataTable.vue'
import { workspace } from '../../store/workspace'
import { realTraces } from '../../data/realTraces'
import { axisZoom } from '../../charts/zoom'
import {
  baseGrid,
  categoryAxis,
  chartColors,
  chartTheme,
  fontMono,
  fontSans,
  hexToRgba,
  legend,
  lineGradient,
  tooltip,
  valueAxis,
} from '../../charts/theme'
import { GROUP_COLORS } from '../../charts/groups'
import { fmtInt, fmtNum } from '../../utils/format'

const data = computed(() => workspace.results.pairing || {})
const metrics = computed(() => data.value.metrics || {})
const selected = computed(() => data.value.selected || {})
const scatter = computed(() => (Array.isArray(data.value.scatter) ? data.value.scatter : []))
const layers = computed(() => (Array.isArray(data.value.layers) ? data.value.layers : []))
const candidateStatus = computed(() =>
  Array.isArray(data.value.candidateStatus) ? data.value.candidateStatus : [],
)
const rows = computed(() => (Array.isArray(data.value.table) ? data.value.table : []))
const limitations = computed(() =>
  (Array.isArray(data.value.limitations) ? data.value.limitations : []).filter(
    (line) => typeof line === 'string' && line.trim(),
  ),
)
const traces = computed(() => realTraces?.pairing || {})
const traceMeta = computed(() => realTraces?.meta || {})
const traceParams = computed(() => traceMeta.value.parameters || {})
const eicPpm = computed(() => toNumber(traceParams.value.ppm) ?? 8)
const eicRtWindow = computed(() => toNumber(traceParams.value.rtWindowSec) ?? 30)
const ms1MzWindow = computed(() => toNumber(traceParams.value.ms1MzWindowPairing) ?? 80)
const ms1TopPeaks = computed(() => toNumber(traceParams.value.ms1TopPeaks) ?? 500)
const eicScanCount = computed(() => toNumber(traceMeta.value.eic?.ms1ScansPerTrace))
const eicSpacing = computed(() => {
  const count = eicScanCount.value
  const range = traceMeta.value.eic?.rtRangeSec
  if (!count || count < 2 || !Array.isArray(range) || range.length < 2) return null
  const span = Number(range[1]) - Number(range[0])
  return Number.isFinite(span) && span > 0 ? span / (count - 1) : null
})
const eicBadge = computed(() => `±${fmtNum(eicPpm.value, 0)} ppm · ±${fmtNum(eicRtWindow.value, 0)} s`)

function toNumber(value) {
  if (value === null || value === undefined || value === '') return null
  const number = Number(value)
  return Number.isFinite(number) ? number : null
}

function fmtNumOrDash(value, digits = 2) {
  const number = toNumber(value)
  return number === null ? '—' : fmtNum(number, digits)
}

function fmtBig(value) {
  const number = toNumber(value)
  if (number === null) return '—'
  const abs = Math.abs(number)
  if (abs >= 1e9) return `${(number / 1e9).toFixed(2)}B`
  if (abs >= 1e6) return `${(number / 1e6).toFixed(1)}M`
  if (abs >= 1e3) return `${(number / 1e3).toFixed(1)}k`
  return fmtInt(number)
}

// --- status vocabulary ---------------------------------------------------------
// The data contract stores annotation_status as a code (ms2_hit, ms1_only_hit,
// ms1_carbon_conflict, none, plus the one ms2_carbon_conflict row). The UI shows
// the four candidate-level groups, keeping the MS2 carbon conflict inside
// "MS2-level" but naming it in tooltips and notes.
const STATUS_ORDER = ['ms2', 'ms1', 'ms1_conflict', 'unannotated']
const STATUS_GROUPS = {
  ms2: { label: 'MS2-level', tone: 'teal', color: chartColors.teal },
  ms1: { label: 'MS1-only', tone: 'sky', color: chartColors.sky },
  ms1_conflict: { label: 'MS1 C-conflict', tone: 'gold', color: chartColors.golden },
  unannotated: { label: 'Unannotated', tone: 'muted', color: chartColors.slate },
}
const STATUS_NOTES = {
  ms2: 'Putative MS2-level library match (may include an MS2 carbon conflict)',
  ms1: 'Putative library match without MS2-level evidence',
  ms1_conflict: 'MS1 candidate conflicts with the ¹³C count',
  unannotated: 'No carbon-consistent library annotation',
}

function statusGroup(value) {
  const raw = String(value ?? '').trim().toLowerCase()
  if (!raw || raw === 'none' || raw === 'null' || raw.includes('unannot')) return 'unannotated'
  if (raw.includes('ms2')) return 'ms2'
  if (raw.includes('conflict') || raw.includes('c-conflict') || raw.includes('c_conflict')) return 'ms1_conflict'
  if (raw.includes('ms1')) return 'ms1'
  return 'unannotated'
}

function statusText(value) {
  const group = statusGroup(value)
  const conflict = /conflict/i.test(String(value ?? ''))
  if (group === 'ms2') return conflict ? 'MS2-level hit · carbon conflict' : 'MS2-level hit'
  if (group === 'ms1') return 'MS1-only hit'
  if (group === 'ms1_conflict') return 'MS1 C-conflict'
  return 'Unannotated'
}

function statusMeta(value) {
  const group = statusGroup(value)
  return STATUS_GROUPS[group] || STATUS_GROUPS.unannotated
}

const STATUS_BADGE_TONE = {
  ms2: 'teal',
  ms1: 'sky',
  ms1_conflict: 'gold',
  unannotated: 'muted',
}

function statusBadgeTone(value) {
  const group = statusGroup(value)
  return STATUS_BADGE_TONE[group] || 'muted'
}

// --- selected pair (normalised for camelCase + snake_case sources) -------------
const sel = computed(() => {
  const s = selected.value || {}
  return {
    ...s,
    pairId: s.pairId ?? s.pair_id ?? null,
    compound: s.compound ?? null,
    library: s.library ?? null,
    annotationStatus: s.annotationStatus ?? s.annotation_status ?? null,
    lightMz: toNumber(s.lightMz ?? s.light_mz),
    heavyMz: toNumber(s.heavyMz ?? s.heavy_mz),
    rt: toNumber(s.rt),
    z: toNumber(s.z),
    carbon: toNumber(s.carbon),
    labelP: toNumber(s.labelP ?? s.label_p),
    mockArea: toNumber(s.mockArea ?? s.mock_area),
    labelArea: toNumber(s.labelArea ?? s.label_area),
    qcArea: toNumber(s.qcArea ?? s.qc_area),
    blankArea: toNumber(s.blankArea ?? s.blank_area),
    networkPairId: s.networkPairId ?? s.network_pair_id ?? null,
    annotationCarbons: toNumber(s.annotationCarbons ?? s.annotation_carbons),
    annotationCarbonStatus: s.annotationCarbonStatus ?? s.annotation_carbon_status ?? null,
    evidenceLayer: s.evidenceLayer ?? s.evidence_layer ?? null,
    evidenceClass: s.evidenceClass ?? s.evidence_class ?? null,
    centroidStatus: s.centroidStatus ?? s.centroid_status ?? null,
    lowerStatus: s.lowerStatus ?? s.lower_status ?? null,
    alsoNetworkHypothesis: s.alsoNetworkHypothesis ?? s.also_network_hypothesis ?? null,
  }
})
const selectedPairId = computed(() => sel.value.pairId || null)

const selectedStatus = computed(() => {
  const meta = statusMeta(sel.value.annotationStatus)
  return { text: statusText(sel.value.annotationStatus), tone: meta.tone }
})

const massShift = computed(() => {
  if (sel.value.heavyMz === null || sel.value.lightMz === null) return null
  return sel.value.heavyMz - sel.value.lightMz
})

const carbonNote = computed(() => {
  const s = sel.value
  if (!s.annotationCarbonStatus) {
    return s.annotationCarbons !== null ? `Annotation C${s.annotationCarbons} · model C${s.carbon ?? '—'}` : ''
  }
  if (s.annotationCarbonStatus === 'match' && s.annotationCarbons !== null) {
    return `Carbon match · annotation C${s.annotationCarbons} = model C${s.carbon ?? '—'}`
  }
  if (s.annotationCarbonStatus === 'ms1_no_match') return 'Annotation carbon · no carbon-consistent MS1 match'
  return `Annotation carbon · ${String(s.annotationCarbonStatus).replace(/_/g, ' ')}`
})
const carbonMatch = computed(() => sel.value.annotationCarbonStatus === 'match')

function humanCode(value) {
  const text = String(value ?? '—').replace(/_/g, ' ')
  return text.charAt(0).toUpperCase() + text.slice(1)
}

const CENTROID_LABEL = {
  centroid_criteria_pass_origin_unresolved: 'Criteria pass · origin unresolved',
  centroid_criteria_pass_origin_resolved: 'Criteria pass · origin resolved',
  centroid_delta_conflict: 'Centroid delta conflict',
}

const evidenceChecks = computed(() => {
  const s = sel.value
  const checks = []
  if (carbonNote.value) {
    checks.push({ key: 'carbon', ok: carbonMatch.value, label: 'Carbon', text: carbonNote.value.replace(/^Carbon match · /, '') })
  }
  if (s.networkPairId) {
    checks.push({
      key: 'network',
      ok: true,
      label: 'Network',
      text: `${s.networkPairId}${s.alsoNetworkHypothesis ? ' · linked network hypothesis' : ' · candidate-linked pair'}`,
    })
  }
  if (s.centroidStatus) {
    checks.push({
      key: 'centroid',
      ok: false,
      label: 'Centroid',
      text: CENTROID_LABEL[s.centroidStatus] || humanCode(s.centroidStatus),
    })
  }
  if (s.lowerStatus) {
    checks.push({
      key: 'lower',
      ok: s.lowerStatus === 'not_flagged',
      label: 'Lower ion',
      text: humanCode(s.lowerStatus),
    })
  }
  return checks
})

const LAYER_LABEL = {
  network_pair_hypothesis: 'Network pair hypothesis',
  paired_extracted_envelope: 'Paired extracted envelope',
  raw_only_raw_window: 'Raw-only raw window',
}
const CLASS_LABEL = {
  network_relation_hypothesis: 'Network relation hypothesis',
  centroid_pass_no_lower_support: 'Centroid pass · no lower support',
  centroid_pass_lower_area_shape_supported: 'Centroid pass · lower area/shape supported',
  centroid_pass_lower_intensity_only_area_shape_unsupported: 'Centroid pass · lower intensity only',
  centroid_delta_conflict: 'Centroid delta conflict',
}

function layerLabel(layer) {
  if (!layer) return '—'
  if (typeof layer === 'string') return LAYER_LABEL[layer] || layer.replace(/_/g, ' ')
  return layer.label || LAYER_LABEL[layer.id] || String(layer.id || '—').replace(/_/g, ' ')
}

function classLabel(value) {
  if (!value) return '—'
  return CLASS_LABEL[value] || String(value).replace(/_/g, ' ')
}

const selectedLayerText = computed(() => layerLabel(sel.value.evidenceLayer))
const selectedClassText = computed(() => classLabel(sel.value.evidenceClass))

const areaRows = computed(() => {
  const s = sel.value
  const items = [
    { key: 'mock', label: 'Mock ¹²C', value: s.mockArea, color: GROUP_COLORS.C12 },
    { key: 'label', label: 'Label ¹³C', value: s.labelArea, color: GROUP_COLORS.C13 },
    { key: 'qc', label: 'Pooled QC', value: s.qcArea, color: GROUP_COLORS.QC },
    { key: 'blank', label: 'Blank', value: s.blankArea, color: GROUP_COLORS.Blank },
  ]
  const max = Math.max(1, ...items.map((item) => item.value ?? 0))
  return items.map((item) => ({
    ...item,
    display: fmtBig(item.value),
    exact: item.value === null ? 'Not integrated for this candidate' : fmtInt(item.value),
    width: item.value === null ? 0 : Math.min(100, (item.value / max) * 100),
  }))
})

// --- EIC traces -----------------------------------------------------------------
const EIC_DEFS = [
  { key: 'mock-light', role: 'mock', target: 'light', name: '¹²C mock · light', color: chartColors.teal, dash: false, width: 2.6, primary: true },
  { key: 'label-heavy', role: 'label', target: 'heavy', name: '¹³C label · heavy', color: chartColors.orange, dash: false, width: 2.4, primary: true },
  { key: 'qc-light', role: 'qc', target: 'light', name: 'QC · light', color: chartColors.navy, dash: false, width: 1.8, primary: false },
  { key: 'qc-heavy', role: 'qc', target: 'heavy', name: 'QC · heavy', color: chartColors.navy, dash: true, width: 1.8, primary: false },
  { key: 'blank-light', role: 'blank', target: 'light', name: 'Blank · light', color: chartColors.slate, dash: true, width: 1.5, primary: false },
]
const FALLBACK_COLORS = [chartColors.teal, chartColors.orange, chartColors.navy, chartColors.slate, chartColors.golden, chartColors.violet]

const eicTraces = computed(() => (Array.isArray(traces.value.eic) ? traces.value.eic : []))

function cleanedPoints(trace) {
  const points = Array.isArray(trace?.points) ? trace.points : []
  const out = []
  for (const point of points) {
    if (!Array.isArray(point) || point.length < 2) continue
    const rt = Number(point[0])
    const intensity = Number(point[1])
    if (Number.isFinite(rt) && Number.isFinite(intensity)) out.push([rt, intensity])
  }
  return out.sort((a, b) => a[0] - b[0])
}

const eicSeries = computed(() => {
  const remaining = [...eicTraces.value]
  const out = []
  for (const def of EIC_DEFS) {
    let index = remaining.findIndex((trace) => trace.key === def.key)
    if (index < 0) index = remaining.findIndex((trace) => trace.role === def.role && trace.target === def.target)
    if (index < 0) continue
    const [trace] = remaining.splice(index, 1)
    out.push({ ...def, trace, points: cleanedPoints(trace) })
  }
  if (!out.length && remaining.length) {
    remaining.slice(0, 6).forEach((trace, index) => {
      out.push({
        key: trace.key || `trace-${index}`,
        name: trace.key || trace.sample || `Trace ${index + 1}`,
        color: FALLBACK_COLORS[index % FALLBACK_COLORS.length],
        dash: index >= 3,
        width: index < 2 ? 2.3 : 1.6,
        primary: index < 2,
        trace,
        points: cleanedPoints(trace),
      })
    })
  }
  return out
})

function apexOf(points) {
  let best = { rt: null, intensity: null }
  for (const [rt, intensity] of points) {
    if (best.intensity === null || intensity > best.intensity) best = { rt, intensity }
  }
  return best
}

const mockLightEntry = computed(
  () =>
    eicSeries.value.find((entry) => entry.key === 'mock-light' || (entry.trace?.role === 'mock' && entry.trace?.target === 'light')) ||
    eicSeries.value[0] ||
    null,
)
const labelHeavyEntry = computed(
  () =>
    eicSeries.value.find((entry) => entry.key === 'label-heavy' || (entry.trace?.role === 'label' && entry.trace?.target === 'heavy')) ||
    null,
)
const mockApex = computed(() => apexOf(mockLightEntry.value?.points || []))
const labelApex = computed(() => apexOf(labelHeavyEntry.value?.points || []))
const eicApexSeriesIndex = computed(() => {
  const entry = mockLightEntry.value
  return entry ? eicSeries.value.findIndex((item) => item.key === entry.key) : -1
})

// Keep the title short enough to stay on one line at every desktop width
// (the selected-pair card beside it supplies the full evidence detail).
const eicTitle = computed(() => {
  const parts = []
  if (sel.value.pairId) parts.push(sel.value.pairId)
  if (sel.value.compound) parts.push(sel.value.compound)
  if (sel.value.carbon !== null) parts.push(`C${sel.value.carbon}`)
  return parts.length ? parts.join(' · ') : 'Selected pair · light / heavy EIC'
})

const eicSubtitle = computed(() => {
  const light = fmtNumOrDash(sel.value.lightMz, 4)
  const heavy = fmtNumOrDash(sel.value.heavyMz, 4)
  return `Selected pair · light / heavy EIC · light m/z ${light} (¹²C mock) vs heavy m/z ${heavy} (¹³C label) · pooled-QC and blank controls`
})

const eicFootnote = computed(() => {
  const targetRt = fmtNumOrDash(sel.value.rt, 2)
  const light = fmtNumOrDash(sel.value.lightMz, 4)
  const heavy = fmtNumOrDash(sel.value.heavyMz, 4)
  const apices = []
  if (mockApex.value.rt !== null) apices.push(`¹²C mock apex ${fmtNum(mockApex.value.rt, 2)} s`)
  if (labelApex.value.rt !== null) apices.push(`¹³C label apex ${fmtNum(labelApex.value.rt, 2)} s`)
  const apexText = apices.length ? `${apices.join('; ')}.` : ''
  const scanText = eicScanCount.value
    ? ` Each trace uses ${fmtInt(eicScanCount.value)} native MS1 scans${eicSpacing.value !== null ? ` (~${fmtNum(eicSpacing.value, 2)} s spacing)` : ''}; every scan in the window is kept.`
    : ''
  return `Extracted from native mzML MS1 scans: summed intensity within ±${fmtNum(eicPpm.value, 0)} ppm of target m/z over ±${fmtNum(eicRtWindow.value, 0)} s around RT ${targetRt} s (light ${light}, heavy ${heavy}).${scanText} ${apexText} Raw intensity; no smoothing, alignment or interpolation; the dashed marker is the measured ¹²C mock apex.`
})

const eicAriaLabel = computed(
  () =>
    `Extracted-ion chromatograms for the selected pair${sel.value.pairId ? ` ${sel.value.pairId}` : ''}: light and heavy traces across the carbon-12 mock, carbon-13 label, pooled QC and blank runs, with the measured carbon-12 apex marked near ${fmtNumOrDash(mockApex.value.rt, 1)} seconds`,
)

const eicOption = computed(() => {
  const entries = eicSeries.value
  const apex = mockApex.value
  const apexIndex = eicApexSeriesIndex.value
  const series = entries.map((entry, index) => {
    const option = {
      name: entry.name,
      type: 'line',
      smooth: 0.26,
      showSymbol: false,
      symbol: 'circle',
      symbolSize: 5,
      connectNulls: false,
      z: entry.primary ? 5 : 3,
      lineStyle: {
        color: entry.color,
        width: entry.width,
        type: entry.dash ? 'dashed' : 'solid',
        opacity: entry.dash ? 0.82 : 1,
        ...(entry.primary
          ? { shadowBlur: 10, shadowColor: hexToRgba(entry.color, 0.24) }
          : {}),
      },
      itemStyle: { color: entry.color },
      emphasis: { focus: 'series', scale: 1.2 },
      data: entry.points,
      animationDuration: 950,
      animationEasing: 'cubicOut',
    }
    if (entry.primary) {
      option.areaStyle = { color: lineGradient(entry.color, 0.13, 0) }
    }
    if (index === apexIndex && apex.rt !== null) {
      option.markLine = {
        silent: true,
        symbol: 'none',
        animation: false,
        lineStyle: { color: chartTheme.inkSoft, width: 1.2, type: 'dashed', opacity: 0.72 },
        label: {
          show: true,
          position: 'insideEndTop',
          distance: 5,
          formatter: `¹²C apex ${fmtNum(apex.rt, 2)} s`,
          color: chartTheme.ink,
          fontFamily: fontMono,
          fontSize: 8.6,
          fontWeight: 600,
          backgroundColor: 'rgba(255, 255, 255, .93)',
          borderColor: 'rgba(15, 27, 51, .12)',
          borderWidth: 1,
          borderRadius: 4,
          padding: [2, 4],
        },
        data: [{ xAxis: apex.rt }],
      }
    }
    return option
  })
  return {
    animation: true,
    animationDuration: 950,
    animationEasing: 'cubicOut',
    tooltip: tooltip({
      trigger: 'axis',
      formatter: (params) => {
        if (!params?.length) return ''
        // Traces come from different injections, so their native RT grids differ.
        // Show, for every trace, the scan nearest the pointer's RT instead of
        // ECharts' default "series that happen to have a point at this x".
        const axisRt = Number(params[0]?.axisValue ?? params[0]?.value?.[0])
        if (!Number.isFinite(axisRt)) return ''
        const rows = []
        for (const entry of entries) {
          let best = null
          for (const [rt, intensity] of entry.points) {
            const distance = Math.abs(rt - axisRt)
            if (!best || distance < best.distance) best = { distance, rt, intensity }
          }
          if (best) {
            rows.push(
              `<span style="display:inline-block;width:8px;height:8px;border-radius:50%;background:${entry.color};margin-right:5px"></span>${entry.name}: <b>${fmtBig(best.intensity)}</b> <span style="color:#cbd5e1">@ ${fmtNum(best.rt, 2)} s</span>`,
            )
          }
        }
        return `<div style="font-weight:700;margin-bottom:4px">RT ≈ ${fmtNum(axisRt, 2)} s <span style="font-weight:500;color:#cbd5e1">· nearest scan per trace</span></div>
          <div style="font-family:${fontMono};font-size:10.5px;line-height:1.7;color:#e2e8f0">
          ${rows.join('<br/>')}
          </div>`
      },
    }),
    legend: legend({
      top: 0,
      right: 0,
      itemWidth: 16,
      itemHeight: 8,
      itemGap: 10,
      textStyle: { color: chartTheme.inkSoft, fontSize: 9.5, fontFamily: fontSans },
    }),
    grid: baseGrid({ left: 8, right: 42, top: 46, bottom: 42 }),
    xAxis: valueAxis({
      scale: true,
      axisLabel: {
        color: chartTheme.muted,
        fontSize: 9.5,
        fontFamily: fontMono,
        formatter: (value) => `${fmtNum(value, 0)} s`,
      },
    }),
    yAxis: valueAxis({
      min: 0,
      axisLabel: {
        color: chartTheme.muted,
        fontSize: 9.5,
        fontFamily: fontMono,
        formatter: (value) => fmtBig(value),
      },
    }),
    dataZoom: axisZoom({ x: true, y: true }),
    series,
  }
})

// --- apex MS1 spectra -----------------------------------------------------------
const ms1Light = computed(() => traces.value.ms1?.light || {})
const ms1Heavy = computed(() => traces.value.ms1?.heavy || {})
const ms1LightPeaks = computed(() => cleanedPeaks(ms1Light.value.peaks))
const ms1HeavyPeaks = computed(() => cleanedPeaks(ms1Heavy.value.peaks))

function cleanedPeaks(peaks) {
  const out = []
  for (const peak of Array.isArray(peaks) ? peaks : []) {
    if (!Array.isArray(peak) || peak.length < 2) continue
    const mz = Number(peak[0])
    const intensity = Number(peak[1])
    if (Number.isFinite(mz) && Number.isFinite(intensity)) out.push([mz, intensity])
  }
  return out.sort((a, b) => a[0] - b[0])
}

const ms1LightTarget = computed(() => toNumber(ms1Light.value.mz ?? sel.value.lightMz))
const ms1HeavyTarget = computed(() => toNumber(ms1Heavy.value.mz ?? sel.value.heavyMz))
const ms1LightApexRt = computed(() => toNumber(ms1Light.value.apexRt ?? ms1Light.value.apex_rt ?? sel.value.rt))
const ms1HeavyApexRt = computed(() => toNumber(ms1Heavy.value.apexRt ?? ms1Heavy.value.apex_rt ?? sel.value.rt))
const ms1LightSample = computed(() => ms1Light.value.sample || 'soybean-C12-leaf-1')
const ms1HeavySample = computed(() => ms1Heavy.value.sample || 'soybean-C13-leaf-1')

const ms1Title = 'Apex MS1 spectra · light vs heavy'
const ms1Subtitle = computed(
  () =>
    `Native MS1 centroids at the EIC apex · ¹²C mock ${fmtNumOrDash(ms1LightApexRt.value, 1)} s vs ¹³C label ${fmtNumOrDash(ms1HeavyApexRt.value, 1)} s · ±${fmtNum(ms1MzWindow.value, 0)} m/z window · raw intensity`,
)

const ms1Footnote = computed(() => {
  const light = fmtNumOrDash(ms1LightTarget.value, 4)
  const heavy = fmtNumOrDash(ms1HeavyTarget.value, 4)
  return `Native MS1 centroids from the scan nearest each EIC apex — ¹²C mock sample ${ms1LightSample.value} (apex RT ${fmtNumOrDash(ms1LightApexRt.value, 2)} s) and ¹³C label sample ${ms1HeavySample.value} (apex RT ${fmtNumOrDash(ms1HeavyApexRt.value, 2)} s). Peaks lie within ±${fmtNum(ms1MzWindow.value, 0)} m/z of each target, at most ${fmtInt(ms1TopPeaks.value)} per spectrum by intensity; bars are raw intensity, not normalised. Dashed lines mark the precursor targets: light ${light} and heavy ${heavy}.`
})

const ms1AriaLabel = computed(
  () =>
    `Overlaid native MS1 spectra at the apex: the carbon-12 mock light spectrum in teal and the carbon-13 label heavy spectrum in orange, with precursor targets ${fmtNumOrDash(ms1LightTarget.value, 4)} and ${fmtNumOrDash(ms1HeavyTarget.value, 4)} marked`,
)

const ms1Option = computed(() => {
  const lightTarget = ms1LightTarget.value
  const heavyTarget = ms1HeavyTarget.value
  const markLineData = []
  if (lightTarget !== null) {
    markLineData.push({
      xAxis: lightTarget,
      lineStyle: { color: chartColors.teal, width: 1.4, type: 'dashed', opacity: 0.9 },
      label: {
        show: true,
        position: 'insideEndTop',
        distance: 5,
        formatter: `¹²C ${fmtNum(lightTarget, 4)}`,
        color: '#1e40af',
        fontFamily: fontMono,
        fontSize: 8.8,
        fontWeight: 600,
        backgroundColor: 'rgba(255, 255, 255, .93)',
        borderRadius: 4,
        padding: [2, 4],
      },
    })
  }
  if (heavyTarget !== null) {
    markLineData.push({
      xAxis: heavyTarget,
      lineStyle: { color: chartColors.orange, width: 1.4, type: 'dashed', opacity: 0.9 },
      label: {
        show: true,
        position: 'insideEndTop',
        distance: 5,
        formatter: `¹³C ${fmtNum(heavyTarget, 4)}`,
        color: '#b45309',
        fontFamily: fontMono,
        fontSize: 8.8,
        fontWeight: 600,
        backgroundColor: 'rgba(255, 255, 255, .93)',
        borderRadius: 4,
        padding: [2, 4],
      },
    })
  }
  return {
    animation: true,
    animationDuration: 900,
    animationEasing: 'cubicOut',
    tooltip: tooltip({
      trigger: 'item',
      formatter: (params) => {
        const [mz, intensity] = params.value || []
        const light = params.seriesName?.startsWith('¹²C')
        const spectrum = light ? ms1Light.value : ms1Heavy.value
        return `<div style="font-weight:700;margin-bottom:4px">${params.marker} ${params.seriesName}</div>
          <div style="font-family:${fontMono};font-size:10.5px;line-height:1.75;color:#e2e8f0">
          m/z ${fmtNumOrDash(mz, 4)}<br/>
          intensity ${fmtInt(intensity)}<br/>
          ${spectrum.sample || (light ? ms1LightSample.value : ms1HeavySample.value)} · apex RT ${fmtNumOrDash(light ? ms1LightApexRt.value : ms1HeavyApexRt.value, 2)} s
          </div>`
      },
    }),
    legend: legend({
      top: 0,
      right: 0,
      itemGap: 14,
      textStyle: { color: chartTheme.inkSoft, fontSize: 10, fontFamily: fontSans },
    }),
    grid: baseGrid({ left: 8, right: 42, top: 34, bottom: 42 }),
    xAxis: valueAxis({
      scale: true,
      axisLabel: {
        color: chartTheme.muted,
        fontSize: 9.5,
        fontFamily: fontMono,
        formatter: (value) => fmtNum(value, 0),
      },
    }),
    yAxis: valueAxis({
      min: 0,
      axisLabel: {
        color: chartTheme.muted,
        fontSize: 9.5,
        fontFamily: fontMono,
        formatter: (value) => fmtBig(value),
      },
    }),
    dataZoom: axisZoom({ x: true, y: true }),
    series: [
      {
        name: '¹²C mock · light',
        type: 'bar',
        barWidth: 1.5,
        barGap: '-100%',
        barMinHeight: 1,
        z: 4,
        itemStyle: { color: hexToRgba(chartColors.teal, 0.85), borderRadius: [1.5, 1.5, 0, 0] },
        emphasis: { itemStyle: { color: chartColors.tealDeep } },
        data: ms1LightPeaks.value,
        markLine: markLineData.length
          ? {
              silent: true,
              symbol: 'none',
              animation: false,
              lineStyle: { width: 1.2, type: 'dashed' },
              data: markLineData,
            }
          : undefined,
        animationDuration: 800,
        animationEasing: 'cubicOut',
      },
      {
        name: '¹³C label · heavy',
        type: 'bar',
        barWidth: 1.5,
        barGap: '-100%',
        barMinHeight: 1,
        z: 5,
        itemStyle: { color: hexToRgba(chartColors.orange, 0.82), borderRadius: [1.5, 1.5, 0, 0] },
        emphasis: { itemStyle: { color: chartColors.orange } },
        data: ms1HeavyPeaks.value,
        animationDuration: 800,
        animationEasing: 'cubicOut',
        animationDelay: 80,
      },
    ],
  }
})

// --- candidate scatter ----------------------------------------------------------
const scatterPoints = computed(() => {
  const out = []
  for (const point of scatter.value) {
    const carbon = toNumber(point.carbon ?? point.n13C ?? point.n13c)
    const labelP = toNumber(point.labelP ?? point.label_p)
    if (carbon === null || labelP === null) continue
    const rawStatus = point.annotationStatus ?? point.annotation_status ?? null
    out.push({
      pairId: point.pairId ?? point.pair_id ?? '—',
      carbon,
      labelP,
      rawStatus,
      group: statusGroup(rawStatus),
      evidenceClass: point.evidenceClass ?? point.evidence_class ?? null,
      rt: toNumber(point.rt),
      selected: Boolean(point.selected),
    })
  }
  return out
})

const selectedPoint = computed(() => {
  const id = sel.value.pairId
  const found = scatterPoints.value.find((point) => (id && point.pairId === id) || point.selected)
  if (found) return found
  if (id && sel.value.carbon !== null && sel.value.labelP !== null) {
    return {
      pairId: id,
      carbon: sel.value.carbon,
      labelP: sel.value.labelP,
      rawStatus: sel.value.annotationStatus,
      group: statusGroup(sel.value.annotationStatus),
      evidenceClass: sel.value.evidenceClass,
      rt: sel.value.rt,
      selected: true,
    }
  }
  return null
})

const scatterGroups = computed(() => {
  const groups = { ms2: [], ms1: [], ms1_conflict: [], unannotated: [] }
  for (const point of scatterPoints.value) {
    const group = groups[point.group] || groups.unannotated
    group.push(point)
  }
  return groups
})

const scatterLegendNames = computed(() =>
  STATUS_ORDER.filter((key) => scatterGroups.value[key]?.length).map((key) => STATUS_GROUPS[key].label),
)
const scatterConflictCount = computed(
  () => scatterPoints.value.filter((point) => point.group === 'ms2' && /conflict/i.test(String(point.rawStatus))).length,
)
const scatterCarbonRange = computed(() => {
  const values = scatterPoints.value.map((point) => point.carbon)
  if (!values.length) return null
  return { min: Math.min(...values), max: Math.max(...values) }
})

const scatterOption = computed(() => {
  const groups = scatterGroups.value
  const series = []
  for (const key of STATUS_ORDER) {
    const points = groups[key]
    if (!points.length) continue
    const meta = STATUS_GROUPS[key]
    series.push({
      name: meta.label,
      type: 'scatter',
      symbol: 'circle',
      symbolSize: key === 'ms2' ? 7.5 : key === 'unannotated' ? 5.5 : 6.5,
      z: { ms2: 6, ms1: 5, ms1_conflict: 4, unannotated: 3 }[key],
      itemStyle: {
        color: hexToRgba(meta.color, key === 'unannotated' ? 0.48 : 0.78),
        borderColor: chartTheme.surface,
        borderWidth: 0.8,
      },
      emphasis: { scale: 1.7, focus: 'series' },
      data: points.map((point) => ({ name: point.pairId, value: [point.carbon, point.labelP, point.pairId], point })),
      animationDuration: 700,
      animationEasing: 'cubicOut',
    })
  }
  const selectedP = selectedPoint.value
  if (selectedP) {
    const label = `${selectedP.pairId}${selectedP.carbon !== null ? ` · ${selectedP.carbon} C` : ''}`
    series.push({
      name: 'Selected pair',
      type: 'scatter',
      symbol: 'circle',
      symbolSize: 21,
      z: 12,
      itemStyle: {
        color: 'rgba(255, 255, 255, 0.01)',
        borderColor: chartColors.orange,
        borderWidth: 2.2,
        shadowBlur: 16,
        shadowColor: 'rgba(217, 119, 6, .42)',
      },
      label: {
        show: true,
        position: 'top',
        distance: 9,
        formatter: label,
        color: '#b45309',
        fontFamily: fontMono,
        fontSize: 9.2,
        fontWeight: 600,
        backgroundColor: 'rgba(255, 255, 255, .94)',
        borderRadius: 5,
        padding: [3, 5],
      },
      emphasis: { scale: 1.12 },
      data: [
        {
          name: selectedP.pairId,
          value: [selectedP.carbon, selectedP.labelP, selectedP.pairId],
          point: selectedP,
        },
      ],
      animationDuration: 700,
    })
  }
  return {
    animation: true,
    animationDuration: 850,
    animationEasing: 'cubicOut',
    tooltip: tooltip({
      trigger: 'item',
      formatter: (params) => {
        const point = params.data?.point
        if (!point) return ''
        return `<div style="font-weight:700;margin-bottom:4px">${params.marker} ${point.pairId}${point.pairId === sel.value.pairId ? ' · selected' : ''}</div>
          <div style="font-family:${fontMono};font-size:10.5px;line-height:1.75;color:#e2e8f0">
          ${statusText(point.rawStatus)}<br/>
          ¹³C count ${point.carbon} · label p ${fmtNum(point.labelP, 4)}<br/>
          RT ${fmtNumOrDash(point.rt, 2)} s · ${classLabel(point.evidenceClass)}
          </div>`
      },
    }),
    legend: legend({
      top: 0,
      right: 0,
      itemGap: 16,
      data: scatterLegendNames.value,
      textStyle: { color: chartTheme.inkSoft, fontSize: 10.5, fontFamily: fontSans },
    }),
    grid: baseGrid({ left: 8, right: 42, top: 38, bottom: 46 }),
    xAxis: valueAxis({
      min: 1,
      max: 60,
      splitNumber: 6,
      axisLabel: {
        color: chartTheme.muted,
        fontSize: 9.5,
        fontFamily: fontMono,
        formatter: (value) => fmtNum(value, 0),
      },
    }),
    yAxis: valueAxis({
      min: 0.85,
      max: 1,
      splitNumber: 5,
      axisLabel: {
        color: chartTheme.muted,
        fontSize: 9.5,
        fontFamily: fontMono,
        formatter: (value) => fmtNum(value, 2),
      },
    }),
    dataZoom: axisZoom({ x: true, y: true }),
    series,
  }
})

const scatterSubtitle = computed(
  () =>
    `Every uniform candidate pair (n = ${fmtInt(scatterPoints.value.length)}) · x = ¹³C count, y = pair-level label probability · colour = strongest putative annotation status`,
)

const scatterFootnote = computed(() => {
  const range = scatterCarbonRange.value
  const rangeText = range ? `observed ${fmtNum(range.min, 0)}–${fmtNum(range.max, 0)} ¹³C` : '¹³C count'
  const conflict = scatterConflictCount.value
  const selectedP = selectedPoint.value
  const selectedText = selectedP
    ? `Selected ${selectedP.pairId}${sel.value.compound ? ` (${sel.value.compound})` : ''} at ${fmtNum(selectedP.carbon, 0)} ¹³C and label p ${fmtNum(selectedP.labelP, 4)} is ringed.`
    : ''
  return `${fmtInt(scatterPoints.value.length)} uniform candidate pairs on a ¹³C count axis (${rangeText}) and a label-probability axis. Colour is the strongest putative annotation status${conflict ? `; MS2-level contains ${conflict} MS2 carbon conflict${conflict === 1 ? '' : 's'}` : ''}. ${selectedText} Label p is a model probability from the legacy evidence export, not a validated error rate.`
})

const scatterAriaLabel = computed(
  () =>
    `Scatter plot of ${fmtInt(scatterPoints.value.length)} uniform candidate pairs by carbon-13 count and label probability, coloured by annotation status, with the selected pair${sel.value.pairId ? ` ${sel.value.pairId}` : ''} ringed and labelled`,
)

// --- candidate annotation status -----------------------------------------------
const candidateTotal = computed(
  () => Number(metrics.value.candidates) || scatterPoints.value.length || statusRowsFallbackTotal(),
)

function statusRowsFallbackTotal() {
  return candidateStatus.value.reduce((sum, row) => sum + (Number(row.count) || 0), 0)
}

const statusRows = computed(() => {
  const fromData = []
  for (const row of candidateStatus.value) {
    const group = statusGroup(row.status ?? row.label ?? row.key)
    const count = Number(row.count) || 0
    fromData.push({ group, label: STATUS_GROUPS[group]?.label || row.label || row.status || '—', count })
  }
  if (fromData.length) {
    const deduped = []
    for (const key of STATUS_ORDER) {
      const rowsForGroup = fromData.filter((row) => row.group === key)
      if (!rowsForGroup.length) continue
      deduped.push({
        group: key,
        label: STATUS_GROUPS[key].label,
        count: rowsForGroup.reduce((sum, row) => sum + row.count, 0),
      })
    }
    return deduped
  }
  return STATUS_ORDER.map((key) => ({
    group: key,
    label: STATUS_GROUPS[key].label,
    count: scatterGroups.value[key]?.length || 0,
  })).filter((row) => row.count > 0)
})

function statusCount(key) {
  const row = statusRows.value.find((item) => item.group === key)
  if (row) return row.count
  if (key === 'ms2') return Number(metrics.value.ms2Hits) || 0
  if (key === 'ms1') return Number(metrics.value.ms1Only) || 0
  if (key === 'ms1_conflict') return Number(metrics.value.ms1CarbonConflicts) || 0
  if (key === 'unannotated') return Number(metrics.value.unannotated) || 0
  return 0
}

const statusOption = computed(() => {
  const items = statusRows.value
  const total = candidateTotal.value || 1
  return {
    animation: true,
    animationDuration: 850,
    animationEasing: 'cubicOut',
    tooltip: tooltip({
      trigger: 'axis',
      axisPointer: { type: 'shadow', shadowStyle: { color: 'rgba(15, 27, 51, .035)' } },
      formatter: (params) => {
        const index = params[0]?.dataIndex
        const row = items[index]
        if (!row) return ''
        return `<div style="font-weight:700;margin-bottom:4px">${params[0]?.marker || ''} ${row.label}</div>
          <div style="font-family:${fontMono};font-size:10.5px;line-height:1.75;color:#e2e8f0">
          ${fmtInt(row.count)} candidates · ${fmtNum((row.count / total) * 100, 1)}% of ${fmtInt(total)}<br/>
          <span style="color:#cbd5e1">${STATUS_NOTES[row.group]}</span>
          </div>`
      },
    }),
    grid: baseGrid({ left: 8, right: 58, top: 18, bottom: 42 }),
    xAxis: valueAxis({
      min: 0,
      axisLabel: {
        color: chartTheme.muted,
        fontSize: 9.5,
        fontFamily: fontMono,
        formatter: (value) => fmtInt(value),
      },
    }),
    yAxis: categoryAxis({
      data: items.map((row) => row.label),
      inverse: true,
      axisLine: { show: false },
      axisTick: { show: false },
      axisLabel: {
        color: chartTheme.inkSoft,
        fontSize: 10,
        fontFamily: fontSans,
        fontWeight: 600,
        margin: 10,
        interval: 0,
      },
    }),
    dataZoom: axisZoom({ x: true, y: true }),
    series: [
      {
        name: 'Candidates',
        type: 'bar',
        barMaxWidth: 30,
        itemStyle: {
          borderRadius: [0, 7, 7, 0],
          color: (params) => STATUS_GROUPS[items[params.dataIndex]?.group]?.color || chartColors.slate,
          shadowBlur: 9,
          shadowColor: 'rgba(15, 27, 51, .12)',
        },
        emphasis: { focus: 'series' },
        label: {
          show: true,
          position: 'right',
          distance: 6,
          formatter: (params) => fmtInt(params.value),
          color: chartTheme.inkSoft,
          fontFamily: fontMono,
          fontSize: 9.5,
        },
        data: items.map((row) => row.count),
        animationDelay: (index) => index * 65,
      },
    ],
  }
})

const statusSubtitle = computed(
  () => `${fmtInt(candidateTotal.value)} uniform candidate pairs by strongest putative annotation level · bar length = candidates`,
)

const statusFootnote = computed(() => {
  const total = candidateTotal.value || 1
  const ms2 = statusCount('ms2')
  const ms1 = statusCount('ms1')
  const conflict = statusCount('ms1_conflict')
  const unannotated = statusCount('unannotated')
  const annotated = Number(metrics.value.annotated) || ms2 + ms1
  const ms2Conflict = scatterConflictCount.value
  return `${fmtInt(annotated)} of ${fmtInt(total)} candidates (${fmtNum((annotated / total) * 100, 1)}%) carry an accepted putative annotation: ${fmtInt(ms2)} MS2-level${ms2Conflict ? ` (including ${ms2Conflict} MS2 carbon conflict${ms2Conflict === 1 ? '' : 's'})` : ''}, ${fmtInt(ms1)} MS1-only and ${fmtInt(conflict)} MS1 C-conflict; ${fmtInt(unannotated)} are unannotated. Status is putative library evidence, not a confirmed identity; ${fmtInt(total)} candidates are a different cut from the evidence layers below.`
})

// --- evidence layers + limitations ----------------------------------------------
const layerRows = computed(() => {
  const items = layers.value.map((layer) => ({
    id: layer.id || layer.key || layer.layer || layer.label,
    label: layerLabel(layer),
    count: Number(layer.count) || 0,
  }))
  const total = items.reduce((sum, layer) => sum + layer.count, 0)
  return items
    .slice()
    .sort((a, b) => b.count - a.count)
    .map((layer) => ({
      ...layer,
      share: total > 0 ? (layer.count / total) * 100 : 0,
    }))
})
const layerTotal = computed(() => layerRows.value.reduce((sum, layer) => sum + layer.count, 0))

const essentialLimitations = computed(() => {
  const candidates = fmtInt(Number(metrics.value.candidates) || scatterPoints.value.length)
  const network = fmtInt(Number(metrics.value.networkHypotheses) || 0)
  return [
    {
      match: /putative|standard|FDR|confirmed|identit/i,
      text: 'Annotations are putative legacy library matches — no authentic standards, FDR or independent validation. Candidate pairs are evidence candidates, not confirmed identities.',
    },
    {
      match: /network/i,
      text: `Network-only hypotheses (${network}) are a separate evidence stream and are not counted among the ${candidates} uniform candidate pairs.`,
    },
    {
      match: /ISNEG|4-run|single|QC|validated/i,
      text: 'This 4-run negative-mode subset has a single QC injection and no ISNEG; label p is a model probability from the legacy evidence export, not a validated error rate.',
    },
  ]
})

const limitationItems = computed(() => {
  const items = [...limitations.value]
  const joined = items.join(' ')
  for (const essential of essentialLimitations.value) {
    if (!essential.match.test(joined)) items.push(essential.text)
  }
  return items
})

// --- metric strip ---------------------------------------------------------------
const metricCards = computed(() => [
  {
    label: 'Candidate pairs',
    value: fmtInt(metrics.value.candidates ?? scatterPoints.value.length),
    unit: 'pairs',
    icon: 'pair',
    tone: 'teal',
    caption: `uniform isotope-pair candidates from ${fmtInt(metrics.value.pairRows)} pair rows`,
  },
  {
    label: 'Network-only hypotheses',
    value: fmtInt(metrics.value.networkHypotheses),
    unit: 'hypotheses',
    icon: 'tree',
    tone: 'violet',
    caption: `separate stream · ${fmtInt(metrics.value.withNetworkSupport)} candidates also carry network support`,
  },
  {
    label: 'Annotated candidates',
    value: fmtInt(metrics.value.annotated),
    unit: 'candidates',
    icon: 'sparkle',
    tone: 'orange',
    caption: `putative library matches · ${fmtInt(metrics.value.ms2Hits)} MS2-level + ${fmtInt(metrics.value.ms1Only)} MS1-only`,
  },
  {
    label: 'MS2-level hits',
    value: fmtInt(metrics.value.ms2Hits),
    unit: 'candidates',
    icon: 'target',
    tone: 'gold',
    caption: 'putative MS2-level evidence · no standards or FDR',
  },
])

// --- table ----------------------------------------------------------------------
const tableRows = computed(() =>
  rows.value.map((row, index) => ({
    ...row,
    rank: row.rank ?? index + 1,
    pairId: row.pairId ?? row.pair_id ?? `row-${index + 1}`,
    annotationStatus: row.annotationStatus ?? row.annotation_status ?? null,
    lightMz: toNumber(row.lightMz ?? row.light_mz),
    heavyMz: toNumber(row.heavyMz ?? row.heavy_mz),
    rt: toNumber(row.rt),
    carbon: toNumber(row.carbon),
    labelP: toNumber(row.labelP ?? row.label_p),
    mockArea: toNumber(row.mockArea ?? row.mock_area),
    labelArea: toNumber(row.labelArea ?? row.label_area),
    qcArea: toNumber(row.qcArea ?? row.qc_area),
  })),
)

const pairColumns = [
  { key: 'rank', label: '#', width: 44, align: 'right', sortType: 'number' },
  { key: 'pairId', label: 'Pair', width: 80, mono: true },
  { key: 'compound', label: 'Compound', width: 198, format: (value) => value || '—' },
  { key: 'library', label: 'Library', width: 102, format: (value) => value || '—' },
  { key: 'lightMz', label: 'Light m/z', width: 96, align: 'right', mono: true, sortType: 'number', format: (value) => fmtNumOrDash(value, 4) },
  { key: 'heavyMz', label: 'Heavy m/z', width: 96, align: 'right', mono: true, sortType: 'number', format: (value) => fmtNumOrDash(value, 4) },
  { key: 'rt', label: 'RT (s)', width: 76, align: 'right', mono: true, sortType: 'number', format: (value) => fmtNumOrDash(value, 2) },
  { key: 'carbon', label: '¹³C', width: 52, align: 'right', mono: true, sortType: 'number', format: (value) => (value === null ? '—' : value) },
  { key: 'labelP', label: 'Label p', width: 78, align: 'right', mono: true, sortType: 'number', format: (value) => fmtNumOrDash(value, 4) },
  { key: 'mockArea', label: 'Mock area', width: 96, align: 'right', mono: true, sortType: 'number', format: fmtBig },
  { key: 'labelArea', label: 'Label area', width: 96, align: 'right', mono: true, sortType: 'number', format: fmtBig },
  { key: 'qcArea', label: 'QC area', width: 92, align: 'right', mono: true, sortType: 'number', format: fmtBig },
  {
    key: 'annotationStatus',
    label: 'Status',
    width: 126,
    badge: true,
    dot: true,
    badgeTone: (value) => statusBadgeTone(value),
    format: (value) => statusText(value),
  },
]

const tableSubtitle = computed(
  () =>
    `Top ${tableRows.value.length} of ${fmtInt(metrics.value.candidates ?? scatterPoints.value.length)} uniform candidate pairs · ${fmtInt(metrics.value.annotated ?? statusCount('ms2') + statusCount('ms1'))} annotated, ${fmtInt(metrics.value.ms2Hits ?? statusCount('ms2'))} MS2-level · 4-run real negative-mode subset`,
)

const tableFootnote = computed(() => {
  const s = sel.value
  const selectedText = s.pairId
    ? `${s.pairId}${s.compound ? ` (${s.compound}${s.carbon !== null ? `, ${s.carbon} ¹³C` : ''})` : ''}${s.labelP !== null ? ` · label p ${fmtNum(s.labelP, 4)}` : ''}${s.rt !== null ? ` · RT ${fmtNum(s.rt, 2)} s` : ''} is highlighted.`
    : ''
  const note = typeof data.value.tableNote === 'string' ? data.value.tableNote.trim() : ''
  const noteText = note ? ` ${note}` : ''
  return `${selectedText}${noteText} Areas are raw integrated intensities in compact notation (k = 10³, M = 10⁶, B = 10⁹); '—' = no integrated area for this candidate. Annotations are putative legacy library matches — evidence candidates, not confirmed identities.`
})

const selectedPairSummary = computed(() => {
  const s = sel.value
  return {
    id: s.pairId || '—',
    compound: s.compound || '—',
    library: s.library || '—',
  }
})
</script>

<template>
  <div class="stage-stack">
    <MetricStrip :items="metricCards" label="Real isotope pairing summary" />

    <div class="chart-grid stretch">
      <ChartCard
        class="col-span-7"
        :title="eicTitle"
        :subtitle="eicSubtitle"
        :option="eicOption"
        height="376px"
        :badge="eicBadge"
        :footnote="eicFootnote"
        :chart-aria-label="eicAriaLabel"
      />

      <section class="pair-card surface-card col-span-5" aria-labelledby="selected-pair-title">
        <header class="pair-head">
          <div class="pair-heading">
            <span class="pair-glyph" aria-hidden="true">
              <PhArrowsLeftRight :size="17" weight="duotone" />
            </span>
            <div class="pair-head-copy">
              <p class="pair-eyebrow">Selected candidate pair</p>
              <h2 id="selected-pair-title">
                <span class="pair-id mono">{{ selectedPairSummary.id }}</span>
                <template v-if="sel.compound"> · {{ sel.compound }}</template>
              </h2>
            </div>
          </div>
          <span class="badge" :class="'tone-' + selectedStatus.tone">{{ selectedStatus.text }}</span>
        </header>

        <div class="pair-body">
          <div class="pair-mass" aria-label="Precursor mass pair">
            <div class="mass-cell is-light">
              <span class="mass-tag"><i class="mass-dot" aria-hidden="true"></i>¹²C light</span>
              <strong>{{ fmtNumOrDash(sel.lightMz, 4) }}</strong>
              <small>m/z</small>
            </div>
            <div class="mass-link" aria-hidden="true">
              <span class="mass-delta mono">Δ {{ fmtNumOrDash(massShift, 4) }}</span>
              <PhArrowRight :size="16" />
            </div>
            <div class="mass-cell is-heavy">
              <span class="mass-tag"><i class="mass-dot" aria-hidden="true"></i>¹³C heavy</span>
              <strong>{{ fmtNumOrDash(sel.heavyMz, 4) }}</strong>
              <small>m/z</small>
            </div>
          </div>

          <dl class="pair-facts">
            <div>
              <dt>Retention time</dt>
              <dd>{{ fmtNumOrDash(sel.rt, 2) }} <small>s</small></dd>
            </div>
            <div>
              <dt>¹³C count</dt>
              <dd>{{ sel.carbon === null ? '—' : sel.carbon }} <small>C</small></dd>
            </div>
            <div>
              <dt>Label p</dt>
              <dd>{{ fmtNumOrDash(sel.labelP, 4) }}</dd>
            </div>
            <div>
              <dt>Library</dt>
              <dd class="is-text">{{ sel.library || '—' }}</dd>
            </div>
          </dl>

          <div v-if="evidenceChecks.length" class="pair-checks">
            <div class="areas-head">
              <span>Evidence checks</span>
              <span>legacy pairing export</span>
            </div>
            <ul class="check-list">
              <li v-for="check in evidenceChecks" :key="check.key" :class="{ 'is-info': !check.ok }">
                <span class="check-icon" aria-hidden="true">
                  <PhCheckCircle v-if="check.ok" :size="11" weight="fill" />
                  <PhInfo v-else :size="11" weight="fill" />
                </span>
                <span class="check-label">{{ check.label }}</span>
                <span class="check-text">{{ check.text }}</span>
              </li>
            </ul>
          </div>

          <div class="pair-areas">
            <div class="areas-head">
              <span>Integrated area by run</span>
              <span>raw legacy intensity</span>
            </div>
            <div v-for="area in areaRows" :key="area.key" class="area-row">
              <span class="area-name"><i class="area-dot" :style="{ background: area.color }" aria-hidden="true"></i>{{ area.label }}</span>
              <span class="area-track" aria-hidden="true">
                <span class="area-fill" :style="{ width: area.width + '%', background: area.color }"></span>
              </span>
              <span class="area-value mono" :title="area.exact">{{ area.display }}</span>
            </div>
          </div>
        </div>

        <footer class="pair-foot">
          <p class="pair-layer">
            <span class="pair-layer-key">Evidence layer</span>
            <span>{{ selectedLayerText }}</span>
            <span class="pair-sep" aria-hidden="true">·</span>
            <span>{{ selectedClassText }}</span>
          </p>
          <p class="pair-note">Areas are raw integrated intensities from the legacy pairing export; label p is a pair-level model probability.</p>
        </footer>
      </section>
    </div>

    <div class="chart-grid stretch">
      <ChartCard
        class="col-span-7"
        :title="ms1Title"
        :subtitle="ms1Subtitle"
        :option="ms1Option"
        height="360px"
        :footnote="ms1Footnote"
        :chart-aria-label="ms1AriaLabel"
      />
      <ChartCard
        class="col-span-5"
        title="Candidate annotation status"
        :subtitle="statusSubtitle"
        :option="statusOption"
        height="360px"
        :footnote="statusFootnote"
        chart-aria-label="Horizontal bar chart of candidate annotation status: MS2-level, MS1-only, MS1 C-conflict and unannotated counts among the uniform candidate pairs"
      />
    </div>

    <div class="chart-grid">
      <ChartCard
        class="col-span-12"
        title="Label probability vs ¹³C count"
        :subtitle="scatterSubtitle"
        :option="scatterOption"
        height="336px"
        :footnote="scatterFootnote"
        :chart-aria-label="scatterAriaLabel"
      />
    </div>

    <section class="notes-card surface-card" aria-labelledby="pair-notes-title">
      <header class="notes-head">
        <span class="notes-glyph" aria-hidden="true">
          <PhInfo :size="17" weight="duotone" />
        </span>
        <div class="notes-heading">
          <p class="notes-eyebrow">Reading the pairing evidence</p>
          <h2 id="pair-notes-title">Putative candidates, separate network hypotheses</h2>
        </div>
        <span class="badge tone-gold notes-badge">No confirmed identities</span>
      </header>
      <div class="notes-body">
        <div class="notes-layers">
          <div class="notes-block-head">
            <h3>Evidence layers</h3>
            <span>all {{ fmtInt(layerTotal || metrics.pairRows) }} pair rows</span>
          </div>
          <ul class="layer-list">
            <li v-for="layer in layerRows" :key="layer.id">
              <span class="layer-name">{{ layer.label }}</span>
              <span class="layer-track" aria-hidden="true">
                <span class="layer-fill" :style="{ width: layer.share + '%' }"></span>
              </span>
              <span class="layer-count mono">{{ fmtInt(layer.count) }}</span>
              <span class="layer-share mono">{{ fmtNum(layer.share, 1) }}%</span>
            </li>
          </ul>
          <p class="notes-caption">
            Evidence layers partition all pair rows; candidate annotation status partitions the uniform candidates. Different denominators — do not add them. Network-only hypotheses are not candidates.
          </p>
        </div>
        <div class="notes-limits">
          <div class="notes-block-head">
            <h3>Limitations</h3>
            <span>real export scope</span>
          </div>
          <ul class="limit-list">
            <li v-for="(line, index) in limitationItems" :key="index" class="limit-item">
              <span class="limit-mark" aria-hidden="true">
                <PhWarningCircle v-if="index === 0" :size="15" weight="fill" />
                <PhInfo v-else :size="15" weight="fill" />
              </span>
              <p>{{ line }}</p>
            </li>
          </ul>
        </div>
      </div>
    </section>

    <DataTable
      title="Candidate pairs"
      :subtitle="tableSubtitle"
      :columns="pairColumns"
      :rows="tableRows"
      row-key="pairId"
      :highlight-key="selectedPairId"
      :height="388"
      :min-width="1280"
      export-name="isometatlas-real-candidate-pairs"
      :footnote="tableFootnote"
    />
  </div>
</template>

<style scoped>
.chart-grid.stretch {
  align-items: stretch;
}

.chart-grid.stretch > * {
  height: 100%;
}

/* Between the project sidebar breakpoints the 7/5 split leaves the 5-column
   card too narrow for its evidence text; drop to a balanced 6/6 there. */
@media (min-width: 861px) and (max-width: 1360px) {
  .chart-grid > .col-span-5,
  .chart-grid > .col-span-7 {
    grid-column: span 6;
  }
}

/* --------------------------------------------------------------------------
   Selected pair card
-------------------------------------------------------------------------- */
.pair-card {
  display: flex;
  flex-direction: column;
  min-width: 0;
  overflow: hidden;
  height: 100%;
  background: linear-gradient(160deg, #ffffff 0%, var(--surface) 46%, #ffffff 100%);
}

.pair-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 10px;
  padding: 15px 16px 12px;
  border-bottom: 1px solid var(--line);
}

.pair-heading {
  display: flex;
  align-items: flex-start;
  gap: 10px;
  min-width: 0;
}

.pair-glyph {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex: none;
  width: 34px;
  height: 34px;
  margin-top: 1px;
  color: var(--teal-deep);
  background: linear-gradient(160deg, #ffffff 0%, var(--teal-soft) 100%);
  border: 1px solid rgba(37, 99, 235, 0.18);
  border-radius: 10px;
}

.pair-head-copy {
  min-width: 0;
}

.pair-eyebrow {
  color: var(--teal-deep);
  font-size: 8.8px;
  font-weight: 740;
  letter-spacing: 0.1em;
  line-height: 1.4;
  text-transform: uppercase;
}

.pair-head-copy h2 {
  margin-top: 2px;
  color: var(--ink-strong);
  font-size: 15px;
  font-weight: 730;
  letter-spacing: -0.02em;
  line-height: 1.32;
  overflow-wrap: anywhere;
}

.pair-id {
  font-size: 12px;
  font-weight: 500;
  letter-spacing: -0.01em;
}

.pair-head .badge {
  flex: none;
  margin-top: 2px;
}

.pair-body {
  display: flex;
  flex-direction: column;
  justify-content: space-between;
  gap: 11px;
  flex: 1 1 auto;
  padding: 14px 16px 13px;
}

.pair-mass {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto minmax(0, 1fr);
  align-items: center;
  gap: 8px;
}

.mass-cell {
  display: flex;
  flex-direction: column;
  gap: 1px;
  min-width: 0;
  padding: 8px 10px 7px;
  border: 1px solid var(--line);
  border-radius: 10px;
  background: var(--surface);
}

.mass-cell.is-light {
  border-left: 2px solid var(--teal);
}

.mass-cell.is-heavy {
  border-left: 2px solid var(--orange);
}

.mass-tag {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  color: var(--muted);
  font-size: 8.6px;
  font-weight: 720;
  letter-spacing: 0.06em;
  text-transform: uppercase;
}

.mass-dot {
  width: 5px;
  height: 5px;
  border-radius: 50%;
}

.mass-cell.is-light .mass-dot {
  background: var(--teal);
}

.mass-cell.is-heavy .mass-dot {
  background: var(--orange);
}

.mass-cell strong {
  color: var(--ink-strong);
  font-family: var(--font-mono);
  font-size: 16px;
  font-weight: 600;
  letter-spacing: -0.02em;
  line-height: 1.25;
  font-variant-numeric: tabular-nums;
}

.mass-cell small {
  color: var(--faint);
  font-size: 8.5px;
  font-weight: 600;
}

.mass-link {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 1px;
  color: var(--faint);
}

.mass-delta {
  color: var(--muted);
  font-size: 8px;
  white-space: nowrap;
}

.pair-facts {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 0;
  margin: 0;
  border: 1px solid var(--line);
  border-radius: 10px;
  overflow: hidden;
  background: var(--surface);
}

.pair-facts > div {
  min-width: 0;
  padding: 7px 9px;
  border-right: 1px solid var(--line);
}

.pair-facts > div:last-child {
  border-right: 0;
}

.pair-facts dt {
  color: var(--muted);
  font-size: 8px;
  font-weight: 700;
  letter-spacing: 0.055em;
  text-transform: uppercase;
  line-height: 1.4;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.pair-facts dd {
  margin: 2px 0 0;
  color: var(--ink-strong);
  font-family: var(--font-mono);
  font-size: 11px;
  font-weight: 500;
  line-height: 1.35;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.pair-facts dd small {
  color: var(--faint);
  font-size: 8.5px;
  font-weight: 500;
}

.pair-facts dd.is-text {
  font-family: var(--font-sans);
  font-size: 10.5px;
  font-weight: 650;
}

.pair-checks {
  display: flex;
  flex-direction: column;
  gap: 6px;
  padding: 9px 10px 8px;
  border: 1px solid var(--line);
  border-radius: 10px;
  background: var(--surface);
}

.check-list {
  display: flex;
  flex-direction: column;
  gap: 5px;
  margin: 0;
  padding: 0;
  list-style: none;
}

.check-list li {
  display: grid;
  grid-template-columns: 13px 58px minmax(0, 1fr);
  align-items: start;
  gap: 6px;
}

.check-icon {
  display: inline-flex;
  margin-top: 1px;
  color: var(--teal);
}

.check-list li.is-info .check-icon {
  color: var(--gold);
}

.check-label {
  color: var(--muted);
  font-size: 8.4px;
  font-weight: 720;
  letter-spacing: 0.055em;
  line-height: 1.55;
  text-transform: uppercase;
}

.check-text {
  color: var(--ink-soft);
  font-size: 9.8px;
  line-height: 1.5;
  overflow-wrap: anywhere;
}

.pair-areas {
  display: flex;
  flex-direction: column;
  gap: 6px;
  padding: 9px 10px 8px;
  border: 1px solid var(--line);
  border-radius: 10px;
  background: linear-gradient(180deg, rgba(241, 245, 249, 0.72), rgba(255, 255, 255, 0.25));
}

.areas-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  color: var(--muted);
  font-size: 8.5px;
  font-weight: 700;
  letter-spacing: 0.055em;
  text-transform: uppercase;
}

.areas-head span:last-child {
  color: var(--faint);
  font-weight: 600;
  letter-spacing: 0.02em;
  text-transform: none;
  font-size: 8.5px;
}

.area-row {
  display: grid;
  grid-template-columns: 68px minmax(0, 1fr) 64px;
  align-items: center;
  gap: 7px;
}

.area-name {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  color: var(--ink-soft);
  font-size: 9.5px;
  font-weight: 600;
  white-space: nowrap;
}

.area-dot {
  flex: none;
  width: 5px;
  height: 5px;
  border-radius: 50%;
}

.area-track {
  display: block;
  height: 6px;
  overflow: hidden;
  border-radius: 3px;
  background: var(--surface-sunken);
}

.area-fill {
  display: block;
  min-width: 2px;
  height: 100%;
  border-radius: 3px;
  opacity: 0.85;
}

.area-value {
  color: var(--ink-soft);
  font-size: 9.5px;
  text-align: right;
  white-space: nowrap;
}

.pair-foot {
  display: flex;
  flex-direction: column;
  gap: 5px;
  padding: 9px 16px 11px;
  border-top: 1px solid var(--line);
  background: linear-gradient(180deg, rgba(241, 245, 249, 0.25), rgba(241, 245, 249, 0.68));
}

.pair-chips {
  display: flex;
  flex-wrap: wrap;
  gap: 5px;
}

.pair-chip {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 2px 7px;
  color: var(--ink-soft);
  background: var(--surface);
  border: 1px solid var(--line);
  border-radius: var(--radius-pill);
  font-size: 9px;
  font-weight: 600;
  line-height: 1.5;
  white-space: nowrap;
}

.pair-chip svg {
  flex: none;
  color: var(--teal);
}

.pair-layer {
  color: var(--ink-soft);
  font-size: 9.6px;
  line-height: 1.5;
  overflow-wrap: anywhere;
}

.pair-layer-key {
  margin-right: 5px;
  color: var(--muted);
  font-size: 8.4px;
  font-weight: 700;
  letter-spacing: 0.06em;
  text-transform: uppercase;
}

.pair-sep {
  margin: 0 4px;
  color: var(--faint);
}

.pair-note {
  color: var(--faint);
  font-size: 9.2px;
  line-height: 1.5;
}

/* --------------------------------------------------------------------------
   Evidence layers + limitations
-------------------------------------------------------------------------- */
.notes-card {
  overflow: hidden;
}

.notes-head {
  display: flex;
  align-items: flex-start;
  gap: 10px;
  padding: 14px 18px 12px;
  border-bottom: 1px solid var(--line);
}

.notes-glyph {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex: none;
  width: 32px;
  height: 32px;
  color: var(--teal-deep);
  background: linear-gradient(160deg, #ffffff 0%, var(--teal-soft) 100%);
  border: 1px solid rgba(37, 99, 235, 0.18);
  border-radius: 9px;
}

.notes-heading {
  flex: 1 1 auto;
  min-width: 0;
}

.notes-eyebrow {
  color: var(--teal-deep);
  font-size: 8.6px;
  font-weight: 740;
  letter-spacing: 0.095em;
  line-height: 1.4;
  text-transform: uppercase;
}

.notes-heading h2 {
  margin-top: 2px;
  color: var(--ink-strong);
  font-size: 14.5px;
  font-weight: 730;
  letter-spacing: -0.018em;
  line-height: 1.34;
}

.notes-badge {
  flex: none;
  margin-top: 2px;
}

.notes-body {
  display: grid;
  grid-template-columns: minmax(0, 1.05fr) minmax(0, 1fr);
  gap: 0;
}

.notes-layers {
  padding: 13px 18px 14px;
  border-right: 1px solid var(--line);
  min-width: 0;
}

.notes-limits {
  padding: 13px 18px 14px;
  min-width: 0;
}

.notes-block-head {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 10px;
  margin-bottom: 9px;
}

.notes-block-head h3 {
  color: var(--ink-strong);
  font-size: 11px;
  font-weight: 730;
  letter-spacing: 0.01em;
}

.notes-block-head span {
  color: var(--faint);
  font-size: 9px;
  font-weight: 600;
  letter-spacing: 0.03em;
}

.layer-list {
  display: flex;
  flex-direction: column;
  gap: 8px;
  margin: 0;
  padding: 0;
  list-style: none;
}

.layer-list li {
  display: grid;
  grid-template-columns: 150px minmax(40px, 1fr) 46px 42px;
  align-items: center;
  gap: 8px;
}

.layer-name {
  color: var(--ink-soft);
  font-size: 10.5px;
  font-weight: 600;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.layer-track {
  display: block;
  height: 7px;
  overflow: hidden;
  border-radius: 4px;
  background: var(--surface-sunken);
}

.layer-fill {
  display: block;
  height: 100%;
  min-width: 3px;
  border-radius: 4px;
  background: linear-gradient(90deg, var(--teal), var(--teal-bright));
  opacity: 0.82;
}

.layer-count {
  color: var(--ink);
  font-size: 10px;
  text-align: right;
  white-space: nowrap;
}

.layer-share {
  color: var(--muted);
  font-size: 9px;
  text-align: right;
  white-space: nowrap;
}

.notes-caption {
  margin-top: 10px;
  color: var(--muted);
  font-size: 9.8px;
  line-height: 1.55;
}

.limit-list {
  display: flex;
  flex-direction: column;
  gap: 8px;
  margin: 0;
  padding: 0;
  list-style: none;
}

.limit-item {
  display: flex;
  align-items: flex-start;
  gap: 7px;
}

.limit-mark {
  display: inline-flex;
  flex: none;
  margin-top: 1px;
  color: var(--gold);
}

.limit-item:not(:first-child) .limit-mark {
  color: var(--teal);
}

.limit-item p {
  color: var(--ink-soft);
  font-size: 10.5px;
  line-height: 1.58;
  overflow-wrap: anywhere;
}

/* Same breakpoint: four fact columns would ellipsize labels in the narrower
   pair card, so use a 2 × 2 grid. */
@media (min-width: 861px) and (max-width: 1420px) {
  .pair-facts {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .pair-facts > div:nth-child(2n) {
    border-right: 0;
  }

  .pair-facts > div:nth-child(-n + 2) {
    border-bottom: 1px solid var(--line);
  }
}

@media (max-width: 1260px) {
  .notes-layers {
    border-right: 0;
    border-bottom: 1px solid var(--line);
  }

  .notes-body {
    grid-template-columns: minmax(0, 1fr);
  }
}

@media (max-width: 860px) {
  .pair-card {
    height: auto;
  }
}

@media (max-width: 560px) {
  .pair-head {
    flex-wrap: wrap;
  }

  .pair-facts {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .pair-facts > div:nth-child(2n) {
    border-right: 0;
  }

  .pair-facts > div:nth-child(-n + 2) {
    border-bottom: 1px solid var(--line);
  }

  .mass-cell strong {
    font-size: 14px;
  }

  .notes-head {
    flex-wrap: wrap;
    padding: 13px 14px 10px;
  }

  .notes-badge {
    order: 3;
    margin-left: 42px;
  }

  .notes-layers,
  .notes-limits {
    padding: 11px 14px 12px;
  }

  .layer-list li {
    grid-template-columns: 118px minmax(24px, 1fr) 40px 38px;
    gap: 6px;
  }

  .layer-name {
    font-size: 9.5px;
    white-space: normal;
    overflow: visible;
    line-height: 1.3;
  }

  .area-row {
    grid-template-columns: 62px minmax(0, 1fr) 58px;
  }
}
</style>
