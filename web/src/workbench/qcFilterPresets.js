export const QC_FILTER_PRESETS = [
  { id: 'full', label: 'full — no filtering', detail: 'Keep every consensus feature. No filtered-consensus artifact is written.' },
  { id: 'labeled', label: 'labeled — labeled-group ≥ 0.5', detail: 'Keep features present in at least half of their C12 or C13 labeling group (max of C12/C13 presence).' },
  { id: 'labeled-no-blank', label: 'labeled-no-blank — labeled + no blank hit', detail: 'Labeled-group ≥ 0.5 and no matching blank featureXML hit (10 ppm / 6 s).' },
  { id: 'labeled-qc', label: 'labeled-qc — labeled + QC ≥ 0.5', detail: 'Labeled-group ≥ 0.5 and detected in at least half of QC samples.' },
  { id: 'labeled-qc-no-blank', label: 'labeled-qc-no-blank — labeled + QC + no blank hit', detail: 'Labeled-group ≥ 0.5, QC fraction ≥ 0.5 and no blank hit.' },
  { id: 'labeled-qc-ratio', label: 'labeled-qc-ratio — labeled + QC + blank ratio ≤ 0.1', detail: 'Labeled-group ≥ 0.5, QC fraction ≥ 0.5 and blank max / biological median ≤ 0.1.' },
  { id: 'labeled-qc-no-blank-int25', label: 'labeled-qc-no-blank-int25 — + intensity q25', detail: 'labeled-qc-no-blank plus biological median intensity ≥ q25 of base-passing features.' },
  { id: 'bio-qc', label: 'bio-qc — biological + QC ≥ 0.5', detail: 'Biological fraction ≥ 0.5 (C12+C13) and QC fraction ≥ 0.5.' },
  { id: 'bio-qc-no-blank', label: 'bio-qc-no-blank — biological + QC + no blank hit', detail: 'Biological fraction ≥ 0.5, QC fraction ≥ 0.5 and no blank hit.' },
  { id: 'c12-no-blank', label: 'c12-no-blank — C12 + no blank hit (legacy comparison)', detail: 'C12 fraction ≥ 0.5 and no blank hit. Legacy comparison only — not suitable as isotope-network input because heavy partners are C13.' },
  { id: 'c12-qc-no-blank', label: 'c12-qc-no-blank — C12 + QC + no blank hit (legacy comparison)', detail: 'C12 fraction ≥ 0.5, QC fraction ≥ 0.5 and no blank hit. Legacy comparison only.' },
]

export function qcFilterPresetMeta(id) {
  return QC_FILTER_PRESETS.find((preset) => preset.id === id) || QC_FILTER_PRESETS[0]
}
