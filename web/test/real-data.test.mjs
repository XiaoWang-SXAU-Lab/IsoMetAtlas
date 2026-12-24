import test from 'node:test'
import assert from 'node:assert/strict'
import { realData, realProject } from '../src/data/real.js'

test('real reference project and 4-run subset are internally consistent', () => {
  assert.equal(realData.project.id, realProject.id)
  assert.equal(realData.samples.length, 4)
  assert.deepEqual(
    realData.samples.map((sample) => sample.id),
    ['BK_05', 'QC_01', 'soybean-C12-leaf-1', 'soybean-C13-leaf-1'],
  )
  const groups = {}
  for (const sample of realData.samples) groups[sample.group] = (groups[sample.group] || 0) + 1
  assert.equal(groups.Blank, 1)
  assert.equal(groups.QC, 1)
  assert.equal(groups.C12, 1)
  assert.equal(groups.C13, 1)
  assert.equal(realData.samples.some((sample) => sample.id === 'ISNEG'), false)
  assert.equal(realData.project.fullManifest.isSample, 'ISNEG')
  assert.equal(realData.project.fullManifest.samples, 29)
  assert.ok(realData.samples.every((sample) => sample.ms1Scans > 0 && sample.ms2Scans > 0))
})

test('real validation checks reconcile with the reported summary', () => {
  const { checks, advisories } = realData.validation
  assert.ok(checks.length >= 6)
  const passed = checks.filter((check) => check.status === 'pass').length
  const warnings = checks.filter((check) => check.status === 'warn').length
  assert.equal(passed, realData.validation.summary.passed)
  assert.equal(warnings, realData.validation.summary.warnings)
  assert.equal(realData.validation.summary.failed, 0)
  assert.ok(advisories.some((advisory) => /subset|4 of 29/i.test(`${advisory.title} ${advisory.detail}`)))
  assert.ok(advisories.some((advisory) => /single QC|one.*QC|QC injection/i.test(`${advisory.title} ${advisory.detail}`)))
})

test('real peak-picking data comes from the tuning pilot and feature table', () => {
  const peak = realData.peak
  assert.equal(peak.metrics.features, 34551)
  assert.equal(peak.metrics.profiles, 4)
  assert.equal(peak.metrics.retainedProfile, 'baseline')
  assert.equal(peak.tuning.length, 4)
  assert.deepEqual(
    peak.tuning.map((profile) => profile.id),
    ['baseline', 'ppm8', 'width3_20', 'sn5'],
  )
  assert.equal(peak.tuning.find((profile) => profile.id === 'baseline').biologicalPeaks, 22109)
  assert.equal(peak.bySample.length, 4)
  assert.equal(peak.table.length, 20)
  assert.ok(peak.density.cells.length > 40)
  assert.ok(peak.density.rtBins.length > 8)
  assert.ok(peak.density.mzBins.length > 8)
})

test('real QC diagnostics cover four runs and keep the single-QC limitation visible', () => {
  const qc = realData.qc
  assert.equal(qc.metrics.samples, 4)
  assert.equal(qc.metrics.completeAll, 473)
  assert.equal(qc.correlation.samples.length, 4)
  assert.equal(qc.correlation.values.length, 4)
  for (let i = 0; i < 4; i += 1) {
    assert.equal(qc.correlation.values[i][i], 1)
    assert.equal(qc.correlation.values[i].length, 4)
  }
  assert.equal(qc.completeness.reduce((sum, row) => sum + row.count, 0), 34551)
  assert.equal(qc.blankQc.bins.reduce((sum, row) => sum + row.count, 0), qc.blankQc.pairedFeatureCount)
  assert.equal(qc.table.length, 4)
  assert.ok(qc.limitations.some((text) => /QC/i.test(text)))
})

test('real pairing evidence reconciles pair rows, candidates and the focused pair', () => {
  const pairing = realData.pairing
  assert.equal(pairing.metrics.pairRows, 7404)
  assert.equal(pairing.metrics.candidates, 2561)
  assert.equal(pairing.metrics.networkHypotheses, 4843)
  assert.equal(pairing.metrics.candidates + pairing.metrics.networkHypotheses, 7404)
  assert.equal(pairing.metrics.annotated, 522)
  assert.equal(pairing.selected.pairId, 'P01092')
  assert.equal(pairing.selected.compound, 'daidzin')
  assert.equal(pairing.selected.carbon, 21)
  assert.equal(pairing.scatter.length, 2561)
  assert.ok(pairing.table.some((row) => row.pairId === 'P01092'))
  assert.ok(pairing.layers.reduce((sum, layer) => sum + layer.count, 0) === 7404)
  assert.ok(pairing.candidateStatus.reduce((sum, row) => sum + row.count, 0) === 2561)
})

test('real network metrics, focus cluster and edge layers reconcile', () => {
  const network = realData.network
  const metrics = network.metrics
  assert.equal(metrics.nodes, 13903)
  assert.equal(metrics.clusters, 2105)
  assert.equal(metrics.edges, 4561)
  assert.equal(metrics.coreEdges, 3091)
  assert.equal(metrics.contextEdges, 1470)
  assert.equal(metrics.clusteredNodes + metrics.singletons + metrics.unclusteredCandidates, metrics.nodes)
  assert.equal(network.evidence.reduce((sum, row) => sum + row.count, 0), metrics.edges)
  assert.equal(network.sizeDist.reduce((sum, row) => sum + row.count, 0), metrics.clusters)
  assert.equal(network.selected.clusterId, 'CL0007')
  assert.equal(network.selected.nodes.length, 8)
  assert.ok(network.selected.nodes.some((node) => node.id.endsWith('CP26086')))
  assert.equal(network.selected.edges.length, 11)
  assert.equal(network.selected.incidentEdges.length, 4)
  assert.ok(network.selected.contextNodes.length >= 1)
  assert.equal(network.atlas.filter((point) => point.selected).length, network.selected.nodes.length)
  assert.equal(network.table.length, 14)
})

test('real annotation fixtures reconcile accepted, rejected and focused evidence', () => {
  const annotation = realData.annotation
  const metrics = annotation.metrics
  assert.equal(metrics.candidates, 2561)
  assert.equal(metrics.accepted, 522)
  assert.equal(metrics.ms2Level + metrics.ms1Only, metrics.accepted)
  assert.equal(metrics.ms1CarbonConflicts + metrics.unannotated + metrics.accepted, metrics.candidates)
  assert.equal(annotation.selected.nodeId.endsWith('CP26086'), true)
  assert.equal(annotation.selected.pairId, 'P01092')
  assert.equal(annotation.selected.metabolite, 'daidzin')
  assert.equal(annotation.selected.mirrorLibrary.length, 12)
  assert.equal(annotation.scatter.length, 2561)
  assert.equal(annotation.sources.reduce((sum, row) => sum + row.total, 0), 522)
  assert.equal(annotation.table.length, 22)
  assert.equal(annotation.table[0].selected, true)
})

test('real pathway derivation is documented and flows reconcile', () => {
  const pathway = realData.pathway
  assert.equal(pathway.metrics.annotatedMetabolites, 522)
  assert.ok(pathway.metrics.mappedMetabolites > 0 && pathway.metrics.mappedMetabolites <= 522)
  assert.equal(pathway.backgroundSize, 1308)
  assert.equal(pathway.pathwayCount, 106)
  assert.ok(pathway.enrichment.length >= 10)
  assert.equal(pathway.enrichment.filter((row) => row.significant).length, pathway.metrics.significantPathways)
  assert.ok(pathway.classes.length > 0)
  assert.equal(pathway.metrics.categoryCount, pathway.classes.length)
  const nodeNames = new Set(pathway.sankey.nodes.map((node) => node.name))
  assert.ok(pathway.sankey.links.every((link) => nodeNames.has(link.source) && nodeNames.has(link.target)))
  assert.ok(pathway.sankey.links.every((link) => link.value > 0))
  assert.ok(/ClassyFire/i.test(JSON.stringify(pathway.classNote || pathway.limitations || '')))
})
