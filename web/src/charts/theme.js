// Shared visual language for every ECharts instance. Canvas cannot resolve CSS
// custom properties, so the palette lives here and mirrors styles/tokens.css.
// Mirrors design-system/isometatlas/MASTER.md: blue = 12C/light data,
// amber = 13C/heavy highlight, neutral cool-slate grid.
export const chartColors = {
  teal: '#2563eb',
  tealDeep: '#1e40af',
  tealBright: '#60a5fa',
  orange: '#d97706',
  golden: '#f59e0b',
  violet: '#7c3aed',
  sky: '#0ea5e9',
  rose: '#e11d48',
  green: '#059669',
  slate: '#64748b',
  navy: '#334155',
  brown: '#92400e',
  cyan: '#0891b2',
  indigo: '#4f46e5',
}

export const seriesPalette = [
  chartColors.teal,
  chartColors.orange,
  chartColors.sky,
  chartColors.violet,
  chartColors.green,
  chartColors.rose,
  chartColors.slate,
  chartColors.golden,
  chartColors.indigo,
  chartColors.cyan,
]

export const chartTheme = {
  ink: '#0f1b33',
  inkSoft: '#334155',
  muted: '#64748b',
  faint: '#94a3b8',
  grid: '#e2e8f0',
  axis: '#cbd5e1',
  surface: '#ffffff',
  surfaceMuted: '#f8fafc',
  tooltipBg: '#0f1b33',
  tooltipBorder: 'rgba(148, 163, 184, .24)',
  tooltipText: '#f8fafc',
  tealSoft: 'rgba(37, 99, 235, .12)',
  orangeSoft: 'rgba(217, 119, 6, .12)',
}

export const fontSans = "'Inter Variable', 'Inter', ui-sans-serif, system-ui, sans-serif"
export const fontMono = "'JetBrains Mono Variable', 'JetBrains Mono', ui-monospace, monospace"

export function tooltip(extra = {}) {
  return {
    trigger: 'axis',
    confine: true,
    backgroundColor: chartTheme.tooltipBg,
    borderColor: chartTheme.tooltipBorder,
    borderWidth: 1,
    padding: [10, 12],
    textStyle: {
      color: chartTheme.tooltipText,
      fontSize: 12,
      fontFamily: fontSans,
      lineHeight: 18,
    },
    extraCssText: 'border-radius: 8px; box-shadow: 0 18px 42px -18px rgba(8, 18, 38, .55);',
    axisPointer: {
      type: 'line',
      lineStyle: { color: 'rgba(96, 165, 250, .6)', width: 1, type: 'dashed' },
      crossStyle: { color: 'rgba(96, 165, 250, .5)', width: 1, type: 'dashed' },
      label: {
        backgroundColor: '#17305a',
        color: '#eff6ff',
        fontFamily: fontMono,
        fontSize: 10,
        padding: [4, 6],
      },
    },
    ...extra,
  }
}

export function baseGrid(overrides = {}) {
  return {
    left: 14,
    right: 34,
    top: 32,
    bottom: 42,
    containLabel: true,
    ...overrides,
  }
}

export function categoryAxis(overrides = {}) {
  return {
    type: 'category',
    axisLine: { lineStyle: { color: chartTheme.axis } },
    axisTick: { show: false },
    axisLabel: {
      color: chartTheme.muted,
      fontSize: 10.5,
      fontFamily: fontSans,
      margin: 10,
      hideOverlap: true,
    },
    splitLine: { show: false },
    ...overrides,
  }
}

export function valueAxis(overrides = {}) {
  return {
    type: 'value',
    axisLine: { show: false },
    axisTick: { show: false },
    axisLabel: {
      color: chartTheme.muted,
      fontSize: 10,
      fontFamily: fontMono,
      margin: 10,
    },
    splitLine: {
      lineStyle: { color: chartTheme.grid, type: 'dashed' },
    },
    ...overrides,
  }
}

export function legend(overrides = {}) {
  return {
    top: 0,
    right: 6,
    itemWidth: 9,
    itemHeight: 9,
    itemGap: 14,
    icon: 'circle',
    textStyle: {
      color: chartTheme.inkSoft,
      fontSize: 11,
      fontFamily: fontSans,
    },
    ...overrides,
  }
}

export function emphasisItemStyle(color, opts = {}) {
  return {
    borderColor: '#ffffff',
    borderWidth: 2,
    shadowBlur: 16,
    shadowColor: hexToRgba(color, 0.32),
    ...opts,
  }
}

export function hexToRgba(hex, alpha = 1) {
  const raw = String(hex || '').replace('#', '')
  const value = raw.length === 3 ? raw.split('').map((c) => c + c).join('') : raw
  const int = Number.parseInt(value, 16)
  if (!Number.isFinite(int)) return `rgba(37, 99, 235, ${alpha})`
  const r = (int >> 16) & 255
  const g = (int >> 8) & 255
  const b = int & 255
  return `rgba(${r}, ${g}, ${b}, ${alpha})`
}

export function lineGradient(color, topAlpha = 0.22, bottomAlpha = 0) {
  return {
    type: 'linear',
    x: 0,
    y: 0,
    x2: 0,
    y2: 1,
    colorStops: [
      { offset: 0, color: hexToRgba(color, topAlpha) },
      { offset: 1, color: hexToRgba(color, bottomAlpha) },
    ],
  }
}

export function reducedMotion() {
  return typeof window !== 'undefined' && window.matchMedia
    ? window.matchMedia('(prefers-reduced-motion: reduce)').matches
    : false
}
