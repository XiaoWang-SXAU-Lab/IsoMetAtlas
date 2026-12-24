import test from 'node:test'
import assert from 'node:assert/strict'
import { mkdtempSync, mkdirSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { FORBIDDEN_LEGACY_MODULES } from '../scripts/legacy-isolation.mjs'
import { scanDist } from '../scripts/verify-release-dist.mjs'

function makeDist(files) {
  const dir = mkdtempSync(join(tmpdir(), 'isometatlas-release-'))
  for (const [name, text] of Object.entries(files)) {
    const full = join(dir, name)
    mkdirSync(join(full, '..'), { recursive: true })
    writeFileSync(full, text)
  }
  return dir
}

test('release module guard covers legacy workbench, demo fixtures and homepage modules', () => {
  const forbidden = [
    '/repo/web/src/App.vue',
    '/repo/web/src/main.js',
    '/repo/web/src/home/HomeView.vue',
    '/repo/web/src/steps/real/RealInitView.vue',
    '/repo/web/src/store/workspace.js',
    '/repo/web/src/data/real.js',
    '/repo/web/src/data/realTraces.js',
    '/repo/web/src/data/demo.js',
    '/repo/web/src/data/steps.js',
    '/repo/web/src/components/WorkflowSidebar.vue',
    '/repo/web/src/components/sidebar/InitConfig.vue',
  ]
  for (const id of forbidden) {
    assert.ok(
      FORBIDDEN_LEGACY_MODULES.some((pattern) => pattern.test(id)),
      `expected ${id} to be blocked`,
    )
  }
  const allowed = [
    '/repo/web/src/main.release.js',
    '/repo/web/src/release/ReleaseApp.vue',
    '/repo/web/src/workbench/LiveWorkbench.vue',
    '/repo/web/src/workbench/WorkbenchQcStep.vue',
    '/repo/web/src/backend/LiveNetworkView.vue',
    '/repo/web/src/api.js',
    '/repo/web/src/components/charts/ChartCard.vue',
    '/repo/web/src/components/DataTable.vue',
  ]
  for (const id of allowed) {
    assert.ok(
      !FORBIDDEN_LEGACY_MODULES.some((pattern) => pattern.test(id)),
      `expected ${id} to be allowed`,
    )
  }
})

test('release dist scan accepts a workbench-only build', () => {
  const dir = makeDist({
    'index.html': '<script type="module" src="/assets/index-abc.js"></script>',
    'assets/index-abc.js': 'const workbench = true; console.log("Live Workbench");',
  })
  try {
    assert.deepEqual(scanDist(dir), [])
  } finally {
    rmSync(dir, { recursive: true, force: true })
  }
})

test('release dist scan rejects fixture markers, legacy paths and the dev entry', () => {
  const dir = makeDist({
    'index.html': '<script type="module" src="/src/main.js"></script>',
    'assets/index-abc.js': 'const fixture = "P01092"; const path = "src/data/real.js";',
  })
  try {
    const failures = scanDist(dir)
    assert.ok(failures.some((line) => /main\.js/.test(line)))
    assert.ok(failures.some((line) => /P01092/.test(line)))
    assert.ok(failures.some((line) => /legacy source path/.test(line)))
  } finally {
    rmSync(dir, { recursive: true, force: true })
  }
})

test('release dist scan rejects a missing index.html', () => {
  const dir = makeDist({ 'assets/index-abc.js': 'const ok = 1;' })
  try {
    const failures = scanDist(dir)
    assert.ok(failures.some((line) => /index\.html is missing/.test(line)))
  } finally {
    rmSync(dir, { recursive: true, force: true })
  }
})
