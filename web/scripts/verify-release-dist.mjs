// Post-build gate for the release edition. Fails if any legacy demo fixture
// marker or legacy source reference leaked into the built dist directory.
// Usage: node scripts/verify-release-dist.mjs [distDir=dist]

import { readdirSync, readFileSync, statSync } from 'node:fs'
import { join, relative, resolve } from 'node:path'
import { pathToFileURL } from 'node:url'
import { findForbiddenMarker } from './legacy-isolation.mjs'

const DIST_EXTENSIONS = new Set(['.html', '.js', '.mjs', '.css', '.json', '.map', '.txt'])
const LEGACY_PATH_PATTERNS = [
  /src\/(?:data\/(?:real|realTraces|demo|steps)\.js|steps\/|home\/|store\/workspace\.js|App\.vue)/,
]

function walk(dir, files = []) {
  for (const entry of readdirSync(dir, { withFileTypes: true })) {
    const full = join(dir, entry.name)
    if (entry.isDirectory()) walk(full, files)
    else files.push(full)
  }
  return files
}

export function scanDist(distDir) {
  const failures = []
  const htmlPath = join(distDir, 'index.html')
  let html = ''
  try {
    html = readFileSync(htmlPath, 'utf8')
  } catch {
    failures.push('dist/index.html is missing')
  }
  if (html && /src="\/src\/main\.js"/.test(html)) {
    failures.push('dist/index.html still references /src/main.js instead of the release entry')
  }
  for (const file of walk(distDir)) {
    if (!DIST_EXTENSIONS.has(/\.([a-z0-9]+)$/i.exec(file)?.[0]?.toLowerCase() || '')) continue
    const text = readFileSync(file, 'utf8')
    const marker = findForbiddenMarker(text)
    if (marker) failures.push(`${relative(distDir, file)} contains legacy fixture marker ${JSON.stringify(marker)}`)
    for (const pattern of LEGACY_PATH_PATTERNS) {
      if (pattern.test(text)) failures.push(`${relative(distDir, file)} references legacy source path ${pattern}`)
    }
  }
  return failures
}

function main() {
  const distDir = resolve(process.argv[2] || 'dist')
  if (!statSync(distDir).isDirectory()) {
    console.error(`verify-release-dist: ${distDir} is not a directory`)
    process.exit(1)
  }
  const failures = scanDist(distDir)
  if (failures.length) {
    console.error('verify-release-dist: release dist contains legacy/demo content:')
    for (const failure of failures) console.error(`  - ${failure}`)
    process.exit(1)
  }
  console.log(`verify-release-dist: OK (${distDir}) — no legacy/demo fixtures`)
}

if (process.argv[1] && import.meta.url === pathToFileURL(resolve(process.argv[1])).href) {
  main()
}
