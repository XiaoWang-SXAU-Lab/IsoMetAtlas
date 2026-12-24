import { reactive } from 'vue'

// App-wide figure-viewer state. This is a plain reactive singleton (not a
// provide/inject composable), so any ChartCard can open the full-screen viewer
// and the single <FigureViewer /> mounted in App.vue reacts to it.
export const figureViewer = reactive({
  open: false,
  title: '',
  subtitle: '',
  option: null,
  zoomable: true,
  origin: null,
})

function isPlainObject(value) {
  if (!value || typeof value !== 'object') return false
  const proto = Object.getPrototypeOf(value)
  return proto === Object.prototype || proto === null
}

// Deep-copy a (possibly Vue-reactive) ECharts option into plain JS data.
// ECharts keeps references to option sub-objects and expects raw data; the
// snapshot also freezes the fullscreen figure at the moment "Expand" is
// clicked, so later edits to a step view cannot mutate the open figure.
// Functions (formatters, symbol renderers), Date objects, typed arrays and
// other non-plain values are kept by reference so every chart type still works.
export function snapshotOption(source, seen = new WeakMap()) {
  if (source === null || typeof source !== 'object') return source

  if (Array.isArray(source)) {
    if (seen.has(source)) return seen.get(source)
    const copy = new Array(source.length)
    seen.set(source, copy)
    for (let index = 0; index < source.length; index += 1) {
      copy[index] = snapshotOption(source[index], seen)
    }
    return copy
  }

  if (!isPlainObject(source)) return source
  if (seen.has(source)) return seen.get(source)

  const copy = {}
  seen.set(source, copy)
  for (const key of Object.keys(source)) {
    copy[key] = snapshotOption(source[key], seen)
  }
  return copy
}

// payload: { title, subtitle?, option, zoomable?, origin? }
// `origin` is the DOM element that opened the viewer (the expand button); it
// is used to restore focus when the viewer closes.
export function openFigureViewer(payload = {}) {
  if (!payload || !payload.option || typeof payload.option !== 'object') return false

  figureViewer.title = payload.title || 'Figure'
  figureViewer.subtitle = payload.subtitle || ''
  figureViewer.option = snapshotOption(payload.option)
  figureViewer.zoomable = payload.zoomable !== false
  figureViewer.origin = payload.origin || null
  figureViewer.open = true
  return true
}

// Keep `option` (and the rest of the payload) around while the exit transition
// runs, so the closing figure does not blank out mid-fade.
export function closeFigureViewer() {
  figureViewer.open = false
}

// Full cleanup for route changes / teardown. Not called by the viewer itself.
export function resetFigureViewer() {
  figureViewer.open = false
  figureViewer.title = ''
  figureViewer.subtitle = ''
  figureViewer.option = null
  figureViewer.zoomable = true
  figureViewer.origin = null
  return figureViewer
}
