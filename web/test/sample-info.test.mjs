import test from 'node:test'
import assert from 'node:assert/strict'
import {
  applySampleInfoToDraft,
  buildSampleInfoTemplate,
  inferPolarityFromFilename,
  inferRoleFromFilename,
  parseSampleInfoTable,
  sampleStem,
} from '../src/workbench/sampleInfo.js'

test('sample filename heuristics infer role, polarity and stem', () => {
  assert.equal(sampleStem('QC_02.mzML'), 'QC_02')
  assert.equal(inferRoleFromFilename('QC_02.mzML'), 'qc')
  assert.equal(inferRoleFromFilename('BK_05.mzML'), 'blank')
  assert.equal(inferRoleFromFilename('soybean-C12-leaf-3.mzML'), 'mock')
  assert.equal(inferRoleFromFilename('soybean-C13-leaf-2.mzML'), 'label')
  assert.equal(inferRoleFromFilename('sample_17.mzML'), 'unknown')
  assert.equal(inferPolarityFromFilename('foo_neg_1.mzML'), 'neg')
  assert.equal(inferPolarityFromFilename('foo_pos_2.mzML'), 'pos')
})

test('CSV sample info parses aliases, order, batch, reference and custom columns', () => {
  const csv = 'File Name,Role,Polarity,Group,Injection Order,Batch,Reference,Treated,Plate\n' +
    'QC_01.mzML,QC,neg,Quality,1,Batch A,yes,no,P1\n' +
    'soybean-C12.mzML,C12,Negative,Mock,2,Batch A,,yes,P1\n'
  const parsed = parseSampleInfoTable(csv)
  assert.deepEqual(parsed.extraColumns, ['Treated', 'Plate'])
  assert.equal(parsed.rows.length, 2)
  assert.equal(parsed.rows[0].sample_id, 'QC_01')
  assert.equal(parsed.rows[0].role, 'qc')
  assert.equal(parsed.rows[0].polarity, 'neg')
  assert.equal(parsed.rows[0].injection_order, 1)
  assert.equal(parsed.rows[0].reference, true)
  assert.equal(parsed.rows[1].role, 'mock')
  assert.equal(parsed.rows[1].polarity, 'neg')
  assert.deepEqual(parsed.rows[1].metadata, { Treated: 'yes', Plate: 'P1' })
})

test('TSV with quoted values and extra columns merges into draft rows', () => {
  const tsv = 'sample_id\trole\tpolarity\tbatch\tinjection_order\tcomment\toperator\n' +
    'C13_02\tlabel\tpos\tB2\t7\t"quoted, note"\tAlice\n' +
    'EXTRA_01\tqc\tneg\tB2\t8\tignored\tBob\n'
  const parsed = parseSampleInfoTable(tsv)
  assert.deepEqual(parsed.extraColumns, ['comment', 'operator'])
  const drafts = [
    { sample_id: 'QC_02', role: 'unknown', polarity: 'neg', normalized_id: 'QC_02', group: 'Unknown', injection_order: '', batch: '', metadata: {} },
    { sample_id: 'C13_02', role: 'unknown', polarity: 'neg', normalized_id: 'C13_02', group: 'Unknown', injection_order: '', batch: '', metadata: {} },
  ]
  const result = applySampleInfoToDraft(drafts, parsed)
  assert.equal(result.matched, 1)
  assert.deepEqual(result.unmatchedRows, ['EXTRA_01'])
  assert.equal(drafts[1].role, 'label')
  assert.equal(drafts[1].polarity, 'pos')
  assert.equal(drafts[1].batch, 'B2')
  assert.equal(drafts[1].injection_order, 7)
  assert.equal(drafts[1].metadata.comment, 'quoted, note')
  assert.deepEqual(result.extraColumns, ['comment', 'operator'])
})

test('missing sample identifier is rejected and template includes custom columns', () => {
  const bad = parseSampleInfoTable('role\tpolarity\nqc\tneg\n')
  assert.equal(bad.rows.length, 0)
  assert.ok(bad.warnings[0].includes('sample_id'))
  const template = buildSampleInfoTemplate([
    { sample_id: 'QC_01', role: 'qc', polarity: 'neg', normalized_id: 'QC_01', group: 'QC', injection_order: 1, batch: 'Batch A', metadata: { Treated: 'no' } },
  ], ['Treated'], 'QC_01')
  assert.ok(template.startsWith('sample_id,role,polarity,normalized_id,group,injection_order,batch,reference,Treated\n'))
  assert.ok(template.includes('QC_01,qc,neg,QC_01,QC,1,Batch A,yes,no'))
})
