<script setup>
import { onBeforeUnmount, onMounted } from 'vue'
import AuthGate from '../components/AuthGate.vue'
import LiveWorkbench from '../workbench/LiveWorkbench.vue'

// Release edition: the Live Workbench is the only route. Legacy demo links
// (`#/step/*`, `#/`, `#/backend` etc.) are normalized back to `#/workbench`
// without ever loading the legacy views or their fixtures.
function normalizeHash() {
  if (typeof window === 'undefined') return
  const raw = window.location.hash || ''
  if (!/^#\/workbench(?:$|[/?])/.test(raw)) {
    window.history.replaceState(null, '', '#/workbench')
  }
}

onMounted(() => {
  normalizeHash()
  window.addEventListener('hashchange', normalizeHash)
  document.title = 'Live Workbench · IsoMetAtlas'
})

onBeforeUnmount(() => {
  window.removeEventListener('hashchange', normalizeHash)
})
</script>

<template>
  <AuthGate>
    <LiveWorkbench />
  </AuthGate>
</template>
