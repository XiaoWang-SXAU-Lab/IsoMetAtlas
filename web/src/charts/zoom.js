import { chartTheme } from './theme'

// Every Cartesian chart gets both horizontal and vertical dataZoom. The slider
// pair makes each axis independently draggable; the inside pair enables wheel
// zoom and drag-pan directly on the plot. ECharts keeps both orientations in
// sync through `filterMode: 'filter'`.
const sliderStyle = {
  showDetail: false,
  showDataShadow: false,
  brushSelect: false,
  borderColor: 'transparent',
  backgroundColor: '#f1f5f9',
  fillerColor: 'rgba(37, 99, 235, .18)',
  handleSize: '120%',
  handleStyle: {
    color: chartTheme.ink,
    borderColor: chartTheme.surface,
    borderWidth: 2,
    shadowBlur: 0,
  },
  moveHandleSize: 0,
  emphasis: {
    handleStyle: { color: '#2563eb' },
    fillerColor: 'rgba(37, 99, 235, .26)',
  },
}

export function axisZoom({
  x = true,
  y = true,
  xStart = 0,
  xEnd = 100,
  yStart = 0,
  yEnd = 100,
} = {}) {
  const layers = []
  if (x) {
    layers.push(
      {
        type: 'inside',
        xAxisIndex: 0,
        filterMode: 'filter',
        start: xStart,
        end: xEnd,
        zoomOnMouseWheel: true,
        moveOnMouseMove: true,
        moveOnMouseWheel: false,
        preventDefaultMouseMove: true,
      },
      {
        ...sliderStyle,
        type: 'slider',
        xAxisIndex: 0,
        filterMode: 'filter',
        start: xStart,
        end: xEnd,
        height: 10,
        bottom: 2,
        left: 18,
        right: 44,
        throttle: 32,
      },
    )
  }
  if (y) {
    layers.push(
      {
        type: 'inside',
        yAxisIndex: 0,
        filterMode: 'filter',
        start: yStart,
        end: yEnd,
        zoomOnMouseWheel: true,
        moveOnMouseMove: true,
        moveOnMouseWheel: false,
        preventDefaultMouseMove: true,
      },
      {
        ...sliderStyle,
        type: 'slider',
        yAxisIndex: 0,
        orient: 'vertical',
        filterMode: 'filter',
        start: yStart,
        end: yEnd,
        width: 10,
        right: 4,
        top: 38,
        bottom: 48,
        throttle: 32,
      },
    )
  }
  return layers
}

// A compact legend-style note for the ChartCard footer, shared by views so the
// interaction hint stays consistent across the whole workbench.
export const zoomHint = 'Scroll / drag on the plot to zoom and pan both axes · drag the sliders for independent control'
