import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'
import { FORBIDDEN_LEGACY_MODULES } from './scripts/legacy-isolation.mjs'

// Release edition (`vite build --mode release`) swaps the HTML entry to
// src/main.release.js (Live Workbench only) and fails the build if any legacy
// demo module/fixture enters the bundle. The default build keeps the dev
// homepage + legacy demo fixture.
function releaseIsolation() {
  return {
    name: 'isometatlas-release-isolation',
    enforce: 'pre',
    transformIndexHtml: {
      order: 'pre',
      handler(html) {
        return html.replace('/src/main.js', '/src/main.release.js')
      },
    },
    generateBundle() {
      const leaked = []
      for (const id of this.getModuleIds()) {
        const normalized = id.replace(/\\/g, '/')
        if (FORBIDDEN_LEGACY_MODULES.some((pattern) => pattern.test(normalized))) leaked.push(normalized)
      }
      if (leaked.length) {
        this.error(`release build includes legacy/demo modules:\n  ${leaked.join('\n  ')}`)
      }
    },
  }
}

export default defineConfig(({ mode }) => {
  const release = mode === 'release'
  return {
    plugins: [vue(), ...(release ? [releaseIsolation()] : [])],
    build: release ? { outDir: 'dist' } : undefined,
    server: {
      port: 5173,
      proxy: {
        '/api': 'http://127.0.0.1:8080',
      },
    },
    preview: {
      host: '127.0.0.1',
      port: 4173,
      proxy: {
        '/api': 'http://127.0.0.1:8080',
      },
    },
  }
})
