import test from 'node:test'
import assert from 'node:assert/strict'
import { demoData, demoProject } from '../src/data/demo.js'

test('demo sample design matches the full-C18 negative-mode manifest counts', () => {
  assert.equal(demoData.project.id, demoProject.id)
  assert.equal(demoData.samples.length, 29)
  const counts = {}
  for (const sample of demoData.samples) counts[sample.group] = (counts[sample.group] || 0) + 1
  assert.deepEqual(counts, { Blank: 3, IS: 1, QC: 7, C12: 9, C13: 9 })
  assert.equal(demoData.samples.filter((sample) => sample.role === 'internal_standard').length, 1)
  assert.deepEqual(
    demoData.samples.map((sample) => sample.injection).sort((a, b) => a - b),
    Array.from({ length: 29 }, (_, i) => i + 1),
  )
})

test('validation report is internally consistent', () => {
  const { checks, advisories, summary } = demoData.validation
  assert.equal(checks.length, 9)
  const passed = checks.filter((check) => check.status === 'pass').length
  const warnings = checks.filter((check) => check.status === 'warn').length
  assert.equal(passed, summary.passed)
  assert.equal(warnings, summary.warnings)
  assert.equal(summary.failed, 0)
  assert.equal(advisories.length, 2)
  assert.ok(checks.every((check) => check.title && check.detail && check.value))
})

test('peak-picking fixtures keep the selected configuration and QC metrics consistent', () => {
  const { landscape, sensitivity, yieldByGroup, table, metrics } = demoData.peak
  assert.equal(landscape.length, 24)
  assert.equal(sensitivity.length, 12)
  assert.equal(yieldByGroup.length, 5)
  assert.equal(table.length, 16)
  const recommended = landscape.find((candidate) => candidate.recommended)
  assert.equal(recommended.id, metrics.bestConfig)
  assert.equal(recommended.features, metrics.features)
  assert.equal(recommended.qcCv, metrics.qcMedianCv)
  assert.equal(landscape.filter((candidate) => candidate.pareto).length, 4)
  assert.ok(table.some((row) => row.featureId === 'F-10284'))
})

test('QC fixtures reconcile sample counts, outliers and CV distributions', () => {
  const qc = demoData.qc
  assert.equal(qc.pca.points.length, 29)
  const outliers = qc.pca.points.filter((point) => point.outlier)
  assert.equal(outliers.length, 1)
  assert.equal(outliers[0].sample, 'C13-stem-3')
  assert.equal(qc.correlation.values.length, 7)
  assert.ok(qc.correlation.values.every((row) => row.length === 7))
  for (const [rowIndex, row] of qc.correlation.values.entries()) {
    assert.equal(row[rowIndex], 1)
    for (const [colIndex, value] of row.entries()) {
      assert.ok(value >= 0.94 && value <= 1)
      assert.equal(value, qc.correlation.values[colIndex][rowIndex])
    }
  }
  assert.ok(Math.abs(qc.cvBins.reduce((sum, bin) => sum + bin.qc, 0) - 100) < 0.05)
  assert.ok(Math.abs(qc.cvBins.reduce((sum, bin) => sum + bin.bio, 0) - 100) < 0.05)
  assert.equal(qc.table.length, 29)
  assert.equal(qc.table.filter((row) => row.status === 'warn').length, 1)
  assert.equal(qc.criteria.filter((criterion) => criterion.status === 'warn').length, 1)
})

test('light/heavy pairing fixtures add up to the reported totals', () => {
  const pairing = demoData.pairing
  const totals = pairing.incorporation.reduce(
    (acc, row) => ({
      all: acc.all + row.high + row.medium + row.weak,
      high: acc.high + row.high,
    }),
    { all: 0, high: 0 },
  )
  assert.equal(totals.all, pairing.metrics.candidatePairs)
  assert.equal(totals.high, pairing.metrics.highConfidence)
  assert.equal(pairing.table.length, 20)
  assert.equal(pairing.table[0].pairId, pairing.selected.pairId)
  assert.equal(pairing.scatter.filter((point) => point.selected).length, 1)
  const selected = pairing.selected
  assert.equal(selected.eic.rt.length, 85)
  assert.equal(selected.eic.light.length, 85)
  assert.equal(selected.eic.heavy.length, 85)
  assert.equal(selected.fragments.length, 9)
  assert.ok(selected.fragments.every((fragment) => fragment.matched))
  assert.ok(Math.abs(selected.heavyMz - (selected.lightMz + selected.n13C * 1.003355)) < 0.001)
})

test('feature-network fixtures are internally consistent', () => {
  const network = demoData.network
  assert.equal(network.evidence.reduce((sum, item) => sum + item.count, 0), network.metrics.coreEdges)
  assert.equal(network.sizeDist.reduce((sum, item) => sum + item.count, 0), network.metrics.components)
  assert.equal(network.table.length, 14)
  assert.equal(network.table[0].component, 'C-019')
  const graphComponents = new Set(network.graph.nodes.map((node) => node.component))
  assert.equal(graphComponents.size, 6)
  const focusNodes = new Set(network.graph.nodes.filter((node) => node.component === 'C-019').map((node) => node.id))
  assert.equal(focusNodes.size, network.table[0].nodes)
  assert.equal(
    network.graph.links.filter((link) => focusNodes.has(link.source) && focusNodes.has(link.target)).length,
    network.table[0].edges,
  )
  assert.ok(network.graph.nodes.some((node) => node.id === 'F-10284'))
  assert.ok(network.atlas.some((point) => point.selected))
})

test('annotation fixtures reconcile source totals and selected evidence', () => {
  const annotation = demoData.annotation
  const totals = annotation.sources.reduce(
    (acc, row) => ({
      total: acc.total + row.high + row.medium + row.low,
      high: acc.high + row.high,
    }),
    { total: 0, high: 0 },
  )
  assert.equal(totals.total, annotation.metrics.annotatedComponents)
  assert.equal(totals.high, annotation.metrics.highConfidence)
  assert.equal(annotation.table.length, 22)
  assert.equal(annotation.table[0].metabolite, annotation.selected.metabolite)
  assert.equal(annotation.selected.mirror.length, 11)
  assert.ok(annotation.selected.evidence.every((item) => item.status === 'pass'))
  assert.ok(annotation.scatter.some((point) => point.name === 'Sucrose' && point.ppm === 0.6))
})

test('pathway fixtures reconcile classes, significance and Sankey flows', () => {
  const pathway = demoData.pathway
  assert.equal(pathway.classes.reduce((sum, row) => sum + row.count, 0), pathway.metrics.annotatedMetabolites)
  assert.equal(pathway.enrichment.filter((row) => row.fdr < 0.05).length, pathway.metrics.significantPathways)
  assert.equal(pathway.enrichment.length, 14)
  assert.equal(pathway.enrichment[0].pathway, pathway.metrics.topPathway)
  const nodeNames = new Set(pathway.sankey.nodes.map((node) => node.name))
  assert.ok(pathway.sankey.links.every((link) => nodeNames.has(link.source) && nodeNames.has(link.target)))
  assert.ok(pathway.sankey.links.every((link) => link.value > 0))
})
