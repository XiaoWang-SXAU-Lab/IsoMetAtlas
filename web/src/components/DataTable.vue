<script setup>
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import {
  PhCaretDown,
  PhCaretUp,
  PhCaretUpDown,
  PhDownloadSimple,
  PhMouseSimple,
  PhTable,
} from '@phosphor-icons/vue'

const props = defineProps({
  title: { type: String, default: '' },
  subtitle: { type: String, default: '' },
  columns: { type: Array, required: true },
  rows: { type: Array, default: () => [] },
  rowKey: { type: String, default: '' },
  highlightKey: { type: [String, Number], default: null },
  height: { type: Number, default: 380 },
  minWidth: { type: Number, default: 1040 },
  exportName: { type: String, default: 'isometatlas-table' },
  initialSort: { type: Object, default: null },
  footnote: { type: String, default: '' },
})

const scrollEl = ref()
const sortKey = ref(props.initialSort?.key || '')
const sortDir = ref(props.initialSort?.direction || 'desc')

// Always-visible custom scrollbars. Native overlay scrollbars on macOS are
// invisible until the user happens to scroll, which hides the fact that these
// evidence tables deliberately scroll in BOTH directions. We hide the native
// bars and draw draggable tracks beside the viewport instead.
const metrics = reactive({
  left: 0,
  top: 0,
  clientW: 0,
  clientH: 0,
  scrollW: 0,
  scrollH: 0,
})
let resizeObserver = null
let dragState = null

const hasH = computed(() => metrics.scrollW > metrics.clientW + 1)
const hasV = computed(() => metrics.scrollH > metrics.clientH + 1)
const hThumbWidth = computed(() => {
  if (!hasH.value || !metrics.clientW) return 0
  return Math.max(38, (metrics.clientW / metrics.scrollW) * metrics.clientW)
})
const vThumbHeight = computed(() => {
  if (!hasV.value || !metrics.clientH) return 0
  return Math.max(32, (metrics.clientH / metrics.scrollH) * metrics.clientH)
})
const hThumbLeft = computed(() => {
  if (!hasH.value) return 0
  const range = metrics.scrollW - metrics.clientW
  const travel = metrics.clientW - hThumbWidth.value
  return range > 0 ? (metrics.left / range) * travel : 0
})
const vThumbTop = computed(() => {
  if (!hasV.value) return 0
  const range = metrics.scrollH - metrics.clientH
  const travel = metrics.clientH - vThumbHeight.value
  return range > 0 ? (metrics.top / range) * travel : 0
})
const hThumbStyle = computed(() => ({ width: `${hThumbWidth.value}px`, transform: `translateX(${hThumbLeft.value}px)` }))
const vThumbStyle = computed(() => ({ height: `${vThumbHeight.value}px`, transform: `translateY(${vThumbTop.value}px)` }))

function measureScroll() {
  const el = scrollEl.value
  if (!el) return
  metrics.clientW = el.clientWidth
  metrics.clientH = el.clientHeight
  metrics.scrollW = el.scrollWidth
  metrics.scrollH = el.scrollHeight
  metrics.left = el.scrollLeft
  metrics.top = el.scrollTop
}

function onScroll() {
  const el = scrollEl.value
  if (!el) return
  metrics.left = el.scrollLeft
  metrics.top = el.scrollTop
}

function writeScroll(left, top) {
  const el = scrollEl.value
  if (!el) return
  if (typeof left === 'number') el.scrollLeft = left
  if (typeof top === 'number') el.scrollTop = top
  metrics.left = el.scrollLeft
  metrics.top = el.scrollTop
}

function axisValue(axis) {
  return axis === 'x'
    ? { pos: metrics.left, range: metrics.scrollW - metrics.clientW, travel: metrics.clientW - hThumbWidth.value, track: metrics.clientW }
    : { pos: metrics.top, range: metrics.scrollH - metrics.clientH, travel: metrics.clientH - vThumbHeight.value, track: metrics.clientH }
}

function onDragMove(event) {
  if (!dragState) return
  const el = scrollEl.value
  if (!el) return
  const pointer = dragState.axis === 'x' ? event.clientX : event.clientY
  const delta = pointer - dragState.startPointer
  const travel = Math.max(1, dragState.travel)
  const scroll = dragState.range > 0 ? dragState.startScroll + (delta / travel) * dragState.range : 0
  if (dragState.axis === 'x') writeScroll(scroll, null)
  else writeScroll(null, scroll)
}

function endDrag() {
  dragState = null
  window.removeEventListener('pointermove', onDragMove)
  window.removeEventListener('pointerup', endDrag)
  window.removeEventListener('pointercancel', endDrag)
  if (typeof document !== 'undefined') document.body.classList.remove('is-dragging-table')
}

function startDrag(axis, event) {
  if (event.button !== 0 || !scrollEl.value) return
  event.preventDefault()
  event.stopPropagation()
  const value = axisValue(axis)
  dragState = {
    axis,
    startPointer: axis === 'x' ? event.clientX : event.clientY,
    startScroll: value.pos,
    range: value.range,
    travel: value.travel,
  }
  window.addEventListener('pointermove', onDragMove)
  window.addEventListener('pointerup', endDrag)
  window.addEventListener('pointercancel', endDrag)
  if (typeof document !== 'undefined') document.body.classList.add('is-dragging-table')
}

function onTrackPointerDown(axis, event) {
  if (event.target !== event.currentTarget || event.button !== 0) return
  const rect = event.currentTarget.getBoundingClientRect()
  const value = axisValue(axis)
  if (value.range <= 0) return
  const pointer = axis === 'x' ? event.clientX - rect.left : event.clientY - rect.top
  const thumb = axis === 'x' ? hThumbWidth.value : vThumbHeight.value
  const ratio = Math.min(1, Math.max(0, (pointer - thumb / 2) / Math.max(1, value.track - thumb)))
  const target = ratio * value.range
  if (axis === 'x') writeScroll(target, null)
  else writeScroll(null, target)
}

function onTrackKeydown(axis, event) {
  const el = scrollEl.value
  if (!el) return
  const step = event.shiftKey ? 240 : 64
  let handled = true
  if (event.key === 'ArrowLeft') el.scrollLeft -= step
  else if (event.key === 'ArrowRight') el.scrollLeft += step
  else if (event.key === 'ArrowUp') el.scrollTop -= step
  else if (event.key === 'ArrowDown') el.scrollTop += step
  else if (event.key === 'Home') {
    if (axis === 'x') el.scrollLeft = 0
    else el.scrollTop = 0
  } else if (event.key === 'End') {
    if (axis === 'x') el.scrollLeft = el.scrollWidth
    else el.scrollTop = el.scrollHeight
  } else {
    handled = false
  }
  if (handled) {
    event.preventDefault()
    onScroll()
  }
}

onMounted(() => {
  measureScroll()
  if (typeof ResizeObserver !== 'undefined' && scrollEl.value) {
    resizeObserver = new ResizeObserver(measureScroll)
    resizeObserver.observe(scrollEl.value)
  }
  window.addEventListener('resize', measureScroll)
})

onBeforeUnmount(() => {
  endDrag()
  resizeObserver?.disconnect()
  resizeObserver = null
  window.removeEventListener('resize', measureScroll)
})

function valueFor(row, column) {
  const value = row?.[column.key]
  return typeof column.format === 'function' ? column.format(value, row) : value
}

function rawFor(row, column) {
  const raw = row?.[column.key]
  return typeof column.sortValue === 'function' ? column.sortValue(raw, row) : raw
}

function cellText(row, column) {
  const value = valueFor(row, column)
  if (value === null || value === undefined || value === '') return '—'
  if (typeof value === 'number') {
    return Number.isInteger(value) ? value.toLocaleString('en-US') : String(value)
  }
  return String(value)
}

const sortedRows = computed(() => {
  if (!sortKey.value) return props.rows
  const column = props.columns.find((col) => col.key === sortKey.value)
  if (!column) return props.rows
  const direction = sortDir.value === 'asc' ? 1 : -1
  return [...props.rows].sort((a, b) => {
    const av = rawFor(a, column)
    const bv = rawFor(b, column)
    const numeric = column.sortType === 'number' || (typeof av === 'number' && typeof bv === 'number')
    if (numeric) {
      const an = Number(av)
      const bn = Number(bv)
      if (Number.isFinite(an) && Number.isFinite(bn)) return (an - bn) * direction
    }
    return String(av ?? '').localeCompare(String(bv ?? ''), undefined, { numeric: true }) * direction
  })
})

watch(
  () => [sortedRows.value.length, sortKey.value, sortDir.value, props.height, props.minWidth],
  async () => {
    await nextTick()
    measureScroll()
  },
)

function toggleSort(column) {
  if (column.sortable === false) return
  if (sortKey.value === column.key) {
    sortDir.value = sortDir.value === 'desc' ? 'asc' : 'desc'
    return
  }
  sortKey.value = column.key
  const first = column.sortType === 'number' ? 'desc' : 'asc'
  sortDir.value = first
}

function rowIdentity(row, index) {
  return props.rowKey && row?.[props.rowKey] != null ? row[props.rowKey] : index
}

function badgeTone(column, row) {
  const value = row?.[column.key]
  let tone = 'neutral'
  if (typeof column.badgeTone === 'function') tone = column.badgeTone(value, row)
  else if (column.badgeTone && typeof column.badgeTone === 'object') tone = column.badgeTone[value] || 'neutral'
  return `tone-${tone}`
}

function csvCell(value) {
  const text = value === null || value === undefined ? '' : String(value)
  if (/[",\n\r]/.test(text)) return `"${text.replace(/"/g, '""')}"`
  return text
}

function downloadCsv() {
  const header = props.columns.map((column) => csvCell(column.label)).join(',')
  const body = sortedRows.value
    .map((row) => props.columns.map((column) => csvCell(valueFor(row, column) ?? '')).join(','))
    .join('\n')
  const blob = new Blob([`\uFEFF${header}\n${body}\n`], { type: 'text/csv;charset=utf-8' })
  const url = URL.createObjectURL(blob)
  const anchor = document.createElement('a')
  anchor.href = url
  anchor.download = `${props.exportName}.csv`
  document.body.appendChild(anchor)
  anchor.click()
  anchor.remove()
  window.setTimeout(() => URL.revokeObjectURL(url), 1500)
}

function onWheel(event) {
  // Native wheel already scrolls vertical and horizontal trackpad gestures.
  // Shift + wheel is a familiar shortcut for wide evidence tables.
  if (event.shiftKey && Math.abs(event.deltaY) > Math.abs(event.deltaX)) {
    event.preventDefault()
    if (scrollEl.value) scrollEl.value.scrollLeft += event.deltaY
  }
}
</script>

<template>
  <section class="table-card surface-card" aria-labelledby="table-title">
    <header class="table-head">
      <div class="table-title-wrap">
        <span class="table-mark" aria-hidden="true"><PhTable :size="15" weight="bold" /></span>
        <div class="table-titles">
          <h2 id="table-title">{{ title }}</h2>
          <p v-if="subtitle">{{ subtitle }}</p>
        </div>
      </div>
      <div class="table-tools">
        <span class="table-scroll-hint" title="Scroll vertically, horizontally, or hold Shift + wheel">
          <PhMouseSimple :size="15" aria-hidden="true" />
          <span>Scroll to explore</span>
        </span>
        <button
          class="table-icon-btn"
          type="button"
          :aria-label="`Download ${title} as CSV`"
          :title="`Download ${title} as CSV`"
          @click="downloadCsv"
        >
          <PhDownloadSimple :size="16" weight="bold" aria-hidden="true" />
        </button>
      </div>
    </header>

    <div class="table-viewport" :style="{ height: height + 'px' }">
      <div
        ref="scrollEl"
        class="table-scroll"
        role="region"
        :aria-label="`${title}. Scroll in both directions to view all columns.`"
        tabindex="0"
        @wheel="onWheel"
        @scroll.passive="onScroll"
      >
        <table class="data-table" :style="{ minWidth: minWidth + 'px' }">
        <caption class="sr-only">{{ title }}</caption>
        <colgroup>
          <col
            v-for="column in columns"
            :key="column.key"
            :style="column.width ? { width: column.width + 'px' } : undefined"
          />
        </colgroup>
        <thead>
          <tr>
            <th
              v-for="(column, colIndex) in columns"
              :key="column.key"
              scope="col"
              :class="[
                'align-' + (column.align || 'left'),
                { 'is-sorted': sortKey === column.key, 'is-sticky': colIndex === 0 || column.sticky },
              ]"
              :style="column.width ? { minWidth: column.width + 'px' } : undefined"
              :aria-sort="
                sortKey === column.key
                  ? sortDir === 'asc'
                    ? 'ascending'
                    : 'descending'
                  : 'none'
              "
            >
              <button
                v-if="column.sortable !== false"
                type="button"
                class="sort-button"
                :title="`Sort by ${column.label}`"
                @click="toggleSort(column)"
              >
                <span>{{ column.label }}</span>
                <PhCaretUp v-if="sortKey === column.key && sortDir === 'asc'" :size="10" weight="bold" aria-hidden="true" />
                <PhCaretDown v-else-if="sortKey === column.key && sortDir === 'desc'" :size="10" weight="bold" aria-hidden="true" />
                <PhCaretUpDown v-else :size="10" class="sort-idle" aria-hidden="true" />
              </button>
              <span v-else class="plain-head">{{ column.label }}</span>
            </th>
          </tr>
        </thead>
        <tbody>
          <tr
            v-for="(row, rowIndex) in sortedRows"
            :key="rowIdentity(row, rowIndex)"
            :class="[
              { 'is-highlight': highlightKey !== null && rowIdentity(row, rowIndex) === highlightKey },
              { 'is-warning': row?.status === 'warn' || row?.status === 'Review' || row?.status === 'Advisory' },
            ]"
          >
            <td
              v-for="(column, colIndex) in columns"
              :key="column.key"
              :class="[
                'align-' + (column.align || 'left'),
                { 'is-mono': column.mono, 'is-sticky': colIndex === 0 || column.sticky, 'is-strong': colIndex === 0 },
              ]"
            >
              <span v-if="column.badge" class="badge" :class="badgeTone(column, row)">
                <span v-if="column.dot" class="dot"></span>
                {{ cellText(row, column) }}
              </span>
              <span v-else>{{ cellText(row, column) }}</span>
            </td>
          </tr>
          <tr v-if="!sortedRows.length">
            <td :colspan="columns.length" class="table-empty">No rows to display yet.</td>
          </tr>
        </tbody>
        </table>
      </div>

      <div
        class="scroll-track v-track"
        :class="{ 'is-idle': !hasV }"
        role="scrollbar"
        aria-orientation="vertical"
        aria-label="Scroll table rows"
        aria-valuemin="0"
        :aria-valuemax="Math.round(metrics.scrollH)"
        :aria-valuenow="Math.round(metrics.top)"
        tabindex="0"
        @pointerdown="onTrackPointerDown('y', $event)"
        @keydown="onTrackKeydown('y', $event)"
      >
        <div
          v-if="hasV"
          class="scroll-thumb v-thumb"
          :style="vThumbStyle"
          aria-hidden="true"
          @pointerdown="startDrag('y', $event)"
        ></div>
      </div>

      <div
        class="scroll-track h-track"
        :class="{ 'is-idle': !hasH }"
        role="scrollbar"
        aria-orientation="horizontal"
        aria-label="Scroll table columns"
        aria-valuemin="0"
        :aria-valuemax="Math.round(metrics.scrollW)"
        :aria-valuenow="Math.round(metrics.left)"
        tabindex="0"
        @pointerdown="onTrackPointerDown('x', $event)"
        @keydown="onTrackKeydown('x', $event)"
      >
        <div
          v-if="hasH"
          class="scroll-thumb h-thumb"
          :style="hThumbStyle"
          aria-hidden="true"
          @pointerdown="startDrag('x', $event)"
        ></div>
      </div>

      <div class="scroll-corner" aria-hidden="true"></div>
    </div>

    <footer class="table-foot">
      <span>{{ rows.length }} records</span>
      <span class="foot-sep" aria-hidden="true"></span>
      <span>Fixed viewport {{ height }} px</span>
      <span class="foot-sep" aria-hidden="true"></span>
      <span>Wheel or drag both scrollbars · Shift + wheel for sideways</span>
      <span v-if="footnote" class="table-footnote">{{ footnote }}</span>
    </footer>
  </section>
</template>

<style scoped>
.table-card {
  overflow: hidden;
}

.table-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 14px;
  padding: 15px 18px 13px;
  border-bottom: 1px solid var(--line);
}

.table-title-wrap {
  display: flex;
  align-items: flex-start;
  gap: 10px;
  min-width: 0;
}

.table-mark {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex: none;
  width: 28px;
  height: 28px;
  margin-top: 1px;
  border: 1px solid var(--line);
  border-radius: 9px;
  background: var(--surface-muted);
  color: var(--teal-deep);
}

.table-titles {
  min-width: 0;
}

.table-titles h2 {
  color: var(--ink-strong);
  font-size: 14px;
  font-weight: 720;
  letter-spacing: -0.02em;
  line-height: 1.3;
}

.table-titles p {
  margin-top: 3px;
  color: var(--muted);
  font-size: 11px;
  line-height: 1.45;
}

.table-tools {
  display: flex;
  align-items: center;
  gap: 8px;
  flex: none;
}

.table-scroll-hint {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  color: var(--faint);
  font-size: 10px;
  white-space: nowrap;
}

.table-icon-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 31px;
  height: 31px;
  border: 1px solid var(--line);
  border-radius: 9px;
  background: var(--surface);
  color: var(--ink-soft);
  transition:
    border-color 140ms ease,
    background-color 140ms ease,
    color 140ms ease,
    transform 120ms var(--ease-out);
}

.table-icon-btn:hover {
  border-color: var(--line-strong);
  background: var(--surface-raised);
  color: var(--ink);
}

.table-icon-btn:active {
  transform: scale(0.94);
}

.table-viewport {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 14px;
  grid-template-rows: minmax(0, 1fr) 14px;
  width: 100%;
  min-width: 0;
  background: var(--surface);
}

.table-scroll {
  position: relative;
  min-width: 0;
  min-height: 0;
  overflow: auto;
  overscroll-behavior: contain;
  background: var(--surface);
  outline: none;
  /* Native overlay scrollbars are hidden; the always-visible tracks beside
     this viewport provide the scroll affordance and stay draggable. */
  scrollbar-width: none;
  -ms-overflow-style: none;
}

.table-scroll::-webkit-scrollbar {
  display: none;
  width: 0;
  height: 0;
}

.table-scroll:focus-visible {
  box-shadow: inset 0 0 0 2px var(--teal);
}

.scroll-track {
  position: relative;
  background: #f1f5f9;
  touch-action: none;
  outline: none;
}

.scroll-track:focus-visible {
  box-shadow: inset 0 0 0 2px var(--teal);
}

.scroll-track.is-idle {
  background: #f8fafc;
}

.h-track {
  border-top: 1px solid var(--line);
  margin-left: 1px;
}

.v-track {
  border-left: 1px solid var(--line);
  margin-top: 1px;
}

.scroll-thumb {
  position: absolute;
  border: 1px solid rgba(255, 255, 255, 0.72);
  border-radius: 99px;
  background: linear-gradient(180deg, #93c5fd, #2563eb);
  box-shadow: 0 1px 3px rgba(15, 27, 51, 0.17);
  cursor: grab;
  transition: background 140ms ease;
}

.h-thumb {
  top: 2px;
  bottom: 2px;
  left: 0;
  background: linear-gradient(90deg, #93c5fd, #2563eb);
}

.v-thumb {
  top: 0;
  left: 2px;
  right: 2px;
  background: linear-gradient(180deg, #93c5fd, #2563eb);
}

.scroll-thumb:hover {
  background: #2563eb;
}

.scroll-thumb:active {
  cursor: grabbing;
  background: #2563eb;
}

.scroll-corner {
  margin-top: 1px;
  margin-left: 1px;
  border-top: 1px solid var(--line);
  border-left: 1px solid var(--line);
  background: #f1f5f9;
}

:global(body.is-dragging-table) {
  cursor: grabbing;
  user-select: none;
}

.data-table {
  width: 100%;
  border-collapse: separate;
  border-spacing: 0;
  table-layout: auto;
  font-size: 11.5px;
}

.data-table thead th {
  position: sticky;
  top: 0;
  z-index: 4;
  height: 38px;
  border-bottom: 1px solid var(--line-strong);
  background: #f8fafc;
  color: var(--muted);
  font-size: 9.5px;
  font-weight: 740;
  letter-spacing: 0.06em;
  text-align: left;
  text-transform: uppercase;
  white-space: nowrap;
}

.data-table thead th.is-sticky {
  left: 0;
  z-index: 6;
  box-shadow: 1px 0 0 var(--line);
}

.sort-button {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  width: 100%;
  min-height: 30px;
  padding: 0 12px;
  color: inherit;
  font: inherit;
  font-weight: inherit;
  letter-spacing: inherit;
  text-transform: inherit;
  text-align: inherit;
  white-space: nowrap;
}

.sort-button:hover {
  color: var(--ink);
}

.sort-button:focus-visible {
  outline: 2px solid var(--teal);
  outline-offset: -3px;
  border-radius: 6px;
}

.data-table thead th.align-right .sort-button {
  justify-content: flex-end;
}

.data-table thead th.align-center .sort-button {
  justify-content: center;
}

.sort-idle {
  opacity: 0.46;
}

.data-table th.is-sorted {
  color: var(--ink);
}

.plain-head {
  display: block;
  padding: 0 12px;
}

.data-table tbody td {
  height: 39px;
  padding: 7px 12px;
  border-bottom: 1px solid var(--line);
  background: var(--surface);
  color: var(--ink-soft);
  vertical-align: middle;
  white-space: nowrap;
}

.data-table tbody tr:nth-child(even) td {
  background: #ffffff;
}

.data-table tbody tr:hover td {
  background: #f1f5f9;
}

.data-table tbody tr.is-highlight td {
  background: #f8fafc;
}

.data-table tbody tr.is-highlight td:first-child {
  box-shadow: inset 3px 0 0 var(--teal);
}

.data-table tbody tr.is-warning td {
  background: #f8fafc;
}

.data-table tbody tr.is-warning td:first-child {
  box-shadow: inset 3px 0 0 var(--gold);
}

.data-table tbody td.is-sticky {
  position: sticky;
  left: 0;
  z-index: 3;
  box-shadow: 1px 0 0 var(--line);
}

.data-table tbody tr.is-highlight td.is-sticky {
  box-shadow: 1px 0 0 var(--line), inset 3px 0 0 var(--teal);
}

.data-table tbody tr.is-warning td.is-sticky {
  box-shadow: 1px 0 0 var(--line), inset 3px 0 0 var(--gold);
}

.data-table tbody td.is-strong {
  color: var(--ink);
  font-weight: 650;
}

.data-table tbody td.is-mono {
  font-family: var(--font-mono);
  font-size: 10.6px;
  font-variant-numeric: tabular-nums;
  letter-spacing: -0.02em;
}

.data-table tbody td.align-right {
  text-align: right;
}

.data-table tbody td.align-center {
  text-align: center;
}

.data-table tbody td .badge {
  font-size: 9.5px;
  min-height: 20px;
  padding: 2px 7px;
}

.table-empty {
  height: 140px !important;
  color: var(--faint) !important;
  text-align: center !important;
  background: var(--surface) !important;
}

.table-foot {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px 9px;
  border-top: 1px solid var(--line);
  padding: 9px 18px;
  color: var(--faint);
  font-size: 9.5px;
  line-height: 1.5;
}

.foot-sep {
  width: 2px;
  height: 2px;
  border-radius: 50%;
  background: var(--line-strong);
}

.table-footnote {
  margin-left: auto;
  color: var(--muted);
}

@media (max-width: 720px) {
  .table-head {
    align-items: flex-start;
    padding: 13px 13px 11px;
  }

  .table-scroll-hint span {
    display: none;
  }

  .table-foot {
    padding: 8px 13px;
  }

  .table-footnote {
    margin-left: 0;
    flex-basis: 100%;
  }
}
</style>
