// Real-data workflow definition. The app now presents the legacy IsoMetAtlas
// evidence export from the 4-run negative-mode C18 reference subset. Copy is
// intentionally careful: these are stored real results, not live recomputation
// and not confirmed compound identities.

export const STEPS = [
  {
    id: 'project',
    number: '01',
    nav: 'Project setup',
    title: 'Project initialization',
    kicker: 'Real reference workspace · raw inputs · sample sheet',
    description:
      'Open the real IsoMetAtlas evidence workspace, inspect the four negative-mode mzML runs and their sample metadata, and check the input package before walking the stored evidence.',
    action: 'Validate raw inputs',
    actioning: 'Validating real inputs',
    nextLabel: 'Peak picking',
    summary: '4 mzML · real subset',
    icon: 'folder',
    phases: ['Checking mzML inventory', 'Reading real scan metadata', 'Resolving sample roles', 'Compiling validation report'],
  },
  {
    id: 'peak',
    number: '02',
    nav: 'Peak picking',
    title: 'Peak picking & parameter sensitivity',
    kicker: 'xcms CentWave · real tuning pilot',
    description:
      'Review the real one-factor tuning pilot (four CentWave profiles), the retained baseline and the 34,551-feature legacy table. Baseline was retained — no profile was applied automatically.',
    action: 'Load peak-picking evidence',
    actioning: 'Loading peak-picking evidence',
    nextLabel: 'Data QC',
    summary: '34,551 features · baseline',
    icon: 'waveform',
    phases: ['Reading the real tuning pilot', 'Summarising four profile trade-offs', 'Loading the feature table', 'Binning the RT × m/z landscape'],
  },
  {
    id: 'qc',
    number: '03',
    nav: 'Data QC',
    title: 'Data quality control',
    kicker: 'Real sample diagnostics · four runs',
    description:
      'Check real sample correlations, feature detection completeness and blank / QC intensity ratios. This legacy export has one pooled QC injection, so QC–QC reproducibility and drift are not estimable.',
    action: 'Load QC evidence',
    actioning: 'Loading QC diagnostics',
    nextLabel: 'Light–heavy pairing',
    summary: '473 complete · 1 QC',
    icon: 'pulse',
    phases: ['Quantifying per-sample coverage', 'Computing pairwise log-intensity correlations', 'Comparing blank and QC response', 'Writing the scope caveats'],
  },
  {
    id: 'pairing',
    number: '04',
    nav: 'Light–heavy pairing',
    title: 'Light–heavy peak matching',
    kicker: 'Real ¹²C / ¹³C evidence · uniform candidates',
    description:
      'Inspect the real 2,561 uniform light/heavy candidates alongside 4,843 network-only hypotheses. Candidate P01092 (daidzin) links the extracted ¹³C envelope, co-elution and its MS1 spectra.',
    action: 'Load pairing evidence',
    actioning: 'Loading pairing evidence',
    nextLabel: 'Feature network',
    summary: '2,561 candidates · 522 annotated',
    icon: 'pair',
    phases: ['Reading candidate pair table', 'Loading label-probability evidence', 'Extracting selected-pair traces', 'Indexing annotation status'],
  },
  {
    id: 'network',
    number: '05',
    nav: 'Feature network',
    title: 'Feature network',
    kicker: 'Real legacy network · co-elution evidence',
    description:
      'Explore the real legacy feature network. Click a node in focus cluster CL0007 to see its mock EIC overlay; choose an incident relation to inspect the real A/B MS1 spectra and adduct or neutral-loss annotation.',
    action: 'Load network evidence',
    actioning: 'Loading network evidence',
    nextLabel: 'Metabolite annotation',
    summary: '13,903 nodes · 2,105 clusters',
    icon: 'network',
    phases: ['Reading the real network export', 'Placing focus cluster CL0007', 'Loading EIC overlay traces', 'Linking incident MS1 spectra'],
  },
  {
    id: 'annotation',
    number: '06',
    nav: 'Metabolite annotation',
    title: 'Metabolite annotation',
    kicker: 'Real library evidence · putative annotations',
    description:
      'Review real MS2-level and MS1-only library candidates. Compound identities remain putative: there are no standards, no FDR and no independent validation in this legacy export.',
    action: 'Load annotation evidence',
    actioning: 'Loading annotation evidence',
    nextLabel: 'Functional annotation',
    summary: '522 accepted · 64 MS2-level',
    icon: 'flask',
    phases: ['Reading accepted and rejected candidates', 'Comparing observed and library MS2', 'Summarising library provenance', 'Loading the annotation table'],
  },
  {
    id: 'pathway',
    number: '07',
    nav: 'Functional annotation',
    title: 'Functional & pathway annotation',
    kicker: 'KEGG-gmx mapping · real ORA derivation',
    description:
      'Map real accepted annotations into the legacy KEGG-gmx pathway catalogue and inspect pathway over-representation. ClassyFire was not run in the legacy pipeline; pathway functional categories are shown instead.',
    action: 'Load pathway mapping',
    actioning: 'Mapping KEGG-gmx pathways',
    nextLabel: 'Export review pack',
    summary: '132 mapped · 1 significant',
    icon: 'pathway',
    phases: ['Resolving compound names to KEGG-gmx IDs', 'Building the pathway background', 'Running hypergeometric ORA', 'Grouping pathways into functional categories'],
  },
]

export const STEP_IDS = STEPS.map((step) => step.id)

export function getStep(id) {
  return STEPS.find((step) => step.id === id) || STEPS[0]
}

export function stepIndex(id) {
  return Math.max(0, STEP_IDS.indexOf(id))
}

// Kept for backward compatibility with any utility importing defaults; real
// data is read-only in this viewer and does not use these editable values.
export const DEFAULT_PARAMS = {}
