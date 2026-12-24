// Single source of truth for the release-edition demo/legacy exclusion check.
// Used by vite.config.js (bundle module graph) and
// scripts/verify-release-dist.mjs (built dist text scan).

export const FORBIDDEN_LEGACY_MODULES = [
  /(?:^|[\\/])src[\\/]App\.vue$/,
  /(?:^|[\\/])src[\\/]main\.js$/,
  /(?:^|[\\/])src[\\/]home[\\/]/,
  /(?:^|[\\/])src[\\/]steps[\\/]/,
  /(?:^|[\\/])src[\\/]store[\\/]workspace\.js$/,
  /(?:^|[\\/])src[\\/]data[\\/](?:real|realTraces|demo|steps)\.js$/,
  /(?:^|[\\/])src[\\/]components[\\/](?:AppTopbar|WorkflowSidebar|StageHeader|StepEmptyState|StepRunning|NewProjectDialog|ToastStack)\.vue$/,
  /(?:^|[\\/])src[\\/]components[\\/]sidebar[\\/]/,
]

// Markers that only occur in the legacy/demo fixtures (data/real.js,
// data/realTraces.js, data/demo.js, data/steps.js, legacy views/homepage).
export const FORBIDDEN_FIXTURE_MARKERS = [
  'P01092',
  'CP26086',
  'isometatlas.workbench.real.v1',
  'soybean-C12-leaf-1',
  'soybean-C13-leaf-1',
  'Legacy precomputed demo',
  'Legacy demo',
  'real reference view v1',
]

export function findForbiddenMarker(text) {
  for (const marker of FORBIDDEN_FIXTURE_MARKERS) {
    if (text.includes(marker)) return marker
  }
  return null
}
