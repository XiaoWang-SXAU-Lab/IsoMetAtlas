import test from 'node:test'
import assert from 'node:assert/strict'
import {
  confidenceTone,
  fmtCompact,
  fmtInt,
  fmtNum,
  fmtSci,
  fmtSigned,
  groupTone,
  rangeFill,
} from '../src/utils/format.js'

test('number formatting keeps scientific values readable', () => {
  assert.equal(fmtInt(31482), '31,482')
  assert.equal(fmtNum(0.982), '1.0')
  assert.equal(fmtNum(0.982, 3), '0.982')
  assert.equal(fmtCompact(3860000), '3.86M')
  assert.equal(fmtCompact(31482), '31.5k')
  assert.equal(fmtSigned(0.6, 1), '+0.6')
  assert.equal(fmtSigned(-2.4, 1), '−2.4')
  assert.equal(fmtSci(1.2e-9), '1.2e-9')
  assert.equal(fmtSci(0), '0')
})

test('range fill maps the slider value to a CSS custom property', () => {
  assert.deepEqual(rangeFill(500, 100, 1200), { '--fill': '36.4%' })
  assert.deepEqual(rangeFill(2000, 100, 1200), { '--fill': '100.0%' })
  assert.deepEqual(rangeFill(0, 100, 1200), { '--fill': '0.0%' })
})

test('sample groups and confidence classes share a semantic colour tone', () => {
  assert.equal(groupTone('C12'), 'teal')
  assert.equal(groupTone('C13'), 'orange')
  assert.equal(groupTone('QC'), 'navy')
  assert.equal(confidenceTone('High'), 'teal')
  assert.equal(confidenceTone('Medium'), 'gold')
  assert.equal(confidenceTone('Low'), 'rose')
})
