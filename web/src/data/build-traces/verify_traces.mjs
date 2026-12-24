// Verification for web/src/data/realTraces.js (run: node web/src/data/build-traces/verify_traces.mjs)
// Self-consistency checks on the generated trace module; no dependencies.
import assert from 'node:assert/strict';
import { readFileSync, statSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';

import realTracesDefault, { realTraces } from '../realTraces.js';

const here = dirname(fileURLToPath(import.meta.url));
const tracePath = join(here, '..', 'realTraces.js');
const jsText = readFileSync(tracePath, 'utf8');
const bytes = statSync(tracePath).size;

const failures = [];
function check(name, fn) {
  try {
    fn();
  } catch (err) {
    failures.push(`${name}: ${err.message}`);
  }
}

assert.equal(realTracesDefault, realTraces, 'default and named export must be the same object');
assert.deepEqual(Object.keys(realTraces), ['meta', 'network', 'pairing', 'annotation']);
check('file size < 1.5 MB', () => assert.ok(bytes < 1_500_000, `${bytes} bytes`));
check('no external imports / no Node APIs in module', () => {
  assert.ok(!/^\s*import\s/m.test(jsText), 'module must not import');
  assert.ok(!/require\(|process\.|node:/.test(jsText), 'module must be browser-safe');
});
check('all numbers finite', () => {
  let count = 0;
  const walk = (v, p) => {
    if (typeof v === 'number') {
      count += 1;
      assert.ok(Number.isFinite(v), `non-finite at ${p}: ${v}`);
    } else if (Array.isArray(v)) v.forEach((x, i) => walk(x, `${p}[${i}]`));
    else if (v && typeof v === 'object') for (const [k, x] of Object.entries(v)) walk(x, `${p}.${k}`);
  };
  walk(realTraces, 'realTraces');
  assert.ok(count > 10_000, `only ${count} numbers walked`);
});

const { meta, network, pairing, annotation } = realTraces;

// ---------------------------------------------------------------- meta
check('meta provenance', () => {
  assert.equal(meta.rtUnit, 'seconds');
  assert.match(meta.extractedAt, /^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d[+-]\d\d:\d\d$/);
  assert.deepEqual(meta.files, {
    mock: 'NEG/Mock/soybean-C12-leaf-1.mzML',
    label: 'NEG/Label/soybean-C13-leaf-1.mzML',
    qc: 'NEG/QC/QC_01.mzML',
    blank: 'NEG/Blank/BK_05.mzML',
  });
  for (const role of ['mock', 'label', 'qc', 'blank']) {
    const s = meta.fileStats[role];
    assert.ok(s.bytes > 60_000_000, `${role} bytes`);
    assert.match(s.sha256, /^[0-9a-f]{64}$/);
    assert.equal(s.totalSpectra, s.ms1Scans + s.ms2Scans);
  }
  assert.equal(meta.parameters.ppm, 8);
  assert.equal(meta.parameters.rtWindowSec, 30);
  assert.equal(meta.parameters.ms1MzWindowNetwork, 300);
  assert.equal(meta.parameters.ms1MzWindowPairing, 80);
  assert.equal(meta.parameters.ms2PrecursorPpm, 10);
  assert.equal(meta.parameters.ms2RtWindowSec, 15);
  assert.equal(meta.parameters.ms1TopPeaks, 500);
  assert.equal(meta.parameters.ms2TopPeaks, 400);
  assert.equal(meta.eic.ms1ScansPerTrace, 72);
  assert.deepEqual(meta.fileStats.mock.ms1RtRangeSec, [0.212, 1079.72]);
  assert.equal(meta.fileStats.mock.ms1Scans, 1307);
  assert.equal(meta.fileStats.mock.ms2Scans, 7761);
  assert.equal(meta.ms2Selection.candidateCounts.mock, 3);
  assert.equal(meta.ms2Selection.candidateCounts.label, 0);
  assert.equal(meta.ms2Selection.candidateCounts.qc, 3);
  assert.equal(meta.ms2Selection.candidateCounts.blank, 0);
  assert.ok(meta.source.includes('ppm 8') && meta.source.includes('rtWindow 30'));
});

// ---------------------------------------------------------------- generic EIC checks
function checkEicPoints(trace, label) {
  const pts = trace.points;
  assert.ok(Array.isArray(pts) && pts.length === 72, `${label}: expected 72 points, got ${pts.length}`);
  let prev = -Infinity;
  let nonzero = 0;
  let maxI = -Infinity;
  let maxRt = null;
  for (const [rt, int] of pts) {
    assert.ok(Number.isFinite(rt) && Number.isFinite(int), `${label}: non-finite point`);
    assert.ok(int >= 0 && Number.isInteger(int), `${label}: intensity not non-negative integer: ${int}`);
    assert.ok(rt > prev, `${label}: rt not strictly ascending at ${rt}`);
    assert.ok(Math.abs(rt - trace.rt) <= 30.0001, `${label}: rt ${rt} outside ±30 s of ${trace.rt}`);
    prev = rt;
    if (int > 0) nonzero += 1;
    if (int > maxI) {
      maxI = int;
      maxRt = rt;
    }
  }
  assert.equal(nonzero, trace.nNonZero, `${label}: nNonZero mismatch`);
  assert.equal(trace.nPoints, pts.length, `${label}: nPoints mismatch`);
  assert.equal(trace.apexIntensity, maxI, `${label}: apexIntensity mismatch`);
  assert.equal(trace.apexRt, maxI > 0 ? maxRt : null, `${label}: apexRt mismatch`);
}

// ---------------------------------------------------------------- network
check('network keys / cluster', () => {
  assert.equal(network.clusterId, 'CL0007');
  assert.equal(network.selectedNodeId, 'D717536366902097f22bfad9d839defdf:CP26086');
  assert.equal(network.selectedLabel, 'M461T312_3_NEG');
  assert.equal(network.sample, 'soybean-C12-leaf-1');
  assert.equal(network.role, 'mock');
  assert.equal(network.eic.length, 8);
  assert.equal(network.ms1.length, 9);
  assert.equal(network.eic[0].nodeId, network.selectedNodeId);
  assert.equal(network.eic[0].selected, true);
  assert.equal(network.eic.filter((e) => e.selected).length, 1);
  assert.equal(new Set(network.eic.map((e) => e.nodeId)).size, 8);
  assert.equal(new Set(network.ms1.map((e) => e.nodeId)).size, 9);
  assert.equal(new Set(network.ms1.map((e) => e.nodeId)).size, network.ms1.length);
  assert.equal(network.ms1[0].nodeId, network.selectedNodeId);
  const counts = network.ms1.reduce((acc, e) => ((acc[e.relation] = (acc[e.relation] || 0) + 1), acc), {});
  assert.deepEqual(counts, { selected: 1, incident: 4, cluster: 4 });
  const labels = network.ms1.map((e) => e.label);
  for (const expected of ['M461T312_3_NEG', 'M462T312_NEG', 'M415T312_NEG', 'M451T312_NEG', 'M503T312_NEG', 'M416T312_NEG', 'M452T312_NEG', 'M463T312_NEG', 'M464T312_NEG']) {
    assert.ok(labels.includes(expected), `missing network ms1 node ${expected}`);
  }
});
check('network EIC points/apexes', () => {
  for (const t of network.eic) checkEicPoints(t, `network eic ${t.label}`);
  const sel = network.eic[0];
  assert.equal(sel.label, 'M461T312_3_NEG');
  assert.equal(sel.mz, 461.110525979134);
  assert.equal(sel.rt, 311.918792724609);
  assert.equal(sel.apexRt, 310.615);
  assert.equal(sel.apexIntensity, 105162552);
  assert.equal(sel.nNonZero, 39);
  assert.ok(Math.abs(sel.apexRt - sel.rt) <= 2, 'selected EIC apex should be near target RT');
  // substantial intensity above the baseline: compare to mean/median of positive points
  const pos = sel.points.map((p) => p[1]).filter((v) => v > 0).sort((a, b) => a - b);
  const median = pos[Math.floor(pos.length / 2)];
  const sum = sel.points.reduce((a, p) => a + p[1], 0);
  assert.ok(sel.apexIntensity > 100_000_000);
  assert.ok(sel.apexIntensity / median > 2, 'apex not clearly above positive-point median');
  assert.ok(sel.points.filter((p) => p[1] === 0).length === 33);
  console.log(`  selected EIC: apex ${sel.apexRt} s / ${sel.apexIntensity.toLocaleString()} = ${(sel.apexIntensity / median).toFixed(2)}x positive-point median (${median.toLocaleString()}); sum ${sum.toLocaleString()}; positive points ${pos.length}/72; zeros 33`);
  console.log('  network EIC apexes: ' + network.eic.map((e) => `${e.label}@${e.apexRt}s:${e.apexIntensity}`).join(' | '));
});
check('network MS1 peaks', () => {
  for (const t of network.ms1) {
    assert.equal(t.apexRt, 312.274, `${t.label} scan rt`);
    assert.equal(t.scanIndex, 2632);
    assert.equal(t.spectrumIndex, 2631);
    assert.equal(t.nPeaks, t.peaks.length);
    assert.equal(t.peaks.length, 500, `${t.label}: expected top-500`);
    assert.equal(t.nSpectrumPeaks, 873);
    assert.ok(t.nPeaksInWindow > 500 && t.nPeaksInWindow <= 873);
    let prev = -Infinity;
    for (const [mz, int] of t.peaks) {
      assert.ok(mz > prev, `${t.label}: m/z not ascending`);
      assert.ok(Math.abs(mz - t.mz) <= 300.0001, `${t.label}: m/z ${mz} outside ±300 of ${t.mz}`);
      assert.ok(Number.isInteger(int) && int > 0, `${t.label}: intensity ${int}`);
      prev = mz;
    }
    assert.ok(t.targetHits.length >= 1, `${t.label}: target peak missing from top-500 spectrum`);
    const hit = t.targetHits[0];
    assert.ok(Math.abs(hit[0] - t.mz) <= t.mz * 8e-6, `${t.label}: target hit outside 8 ppm`);
  }
  console.log('  network MS1: 9 spectra @ scan 2632 (rt 312.274 s), 500 peaks each, target peak in top-500 for all 9');
});
check('network EIC order (selected + top 5 by degree / mock_area)', () => {
  assert.deepEqual(network.eic.map((e) => e.label), [
    'M461T312_3_NEG', 'M462T312_NEG', 'M415T312_NEG', 'M416T312_NEG',
    'M451T312_NEG', 'M452T312_NEG', 'M463T312_NEG', 'M464T312_NEG',
  ]);
});

// ---------------------------------------------------------------- pairing
check('pairing metadata', () => {
  assert.equal(pairing.pairId, 'P01092');
  assert.equal(pairing.nodeId, 'D717536366902097f22bfad9d839defdf:CP26086');
  assert.equal(pairing.compound, 'daidzin');
  assert.equal(pairing.lightMz, 461.110525979134);
  assert.equal(pairing.heavyMz, 482.180977572934);
  assert.equal(pairing.rt, 311.918792724609);
  assert.equal(pairing.eic.length, 6);
  assert.deepEqual(pairing.eic.map((e) => e.key), [
    'mock-light', 'label-heavy', 'qc-light', 'qc-heavy', 'blank-light', 'blank-heavy',
  ]);
  for (const t of pairing.eic) {
    assert.equal(typeof t.label, 'string');
    assert.ok(t.points.length === 72);
    checkEicPoints(t, `pairing eic ${t.key}`);
  }
  assert.equal(pairing.eic[0].sample, 'soybean-C12-leaf-1');
  assert.equal(pairing.eic[0].role, 'mock');
  assert.equal(pairing.eic[0].target, 'light');
  assert.equal(pairing.eic[1].sample, 'soybean-C13-leaf-1');
  assert.equal(pairing.eic[1].role, 'label');
  assert.equal(pairing.eic[1].target, 'heavy');
  assert.equal(pairing.eic[2].role, 'qc');
  assert.equal(pairing.eic[4].role, 'blank');
});
check('pairing EIC apex checks', () => {
  const byKey = Object.fromEntries(pairing.eic.map((e) => [e.key, e]));
  assert.equal(byKey['mock-light'].apexRt, 310.615);
  assert.equal(byKey['mock-light'].apexIntensity, 105162552);
  assert.equal(byKey['label-heavy'].apexRt, 311.045);
  assert.equal(byKey['label-heavy'].apexIntensity, 31249670);
  assert.equal(byKey['qc-light'].apexRt, 310.749);
  assert.equal(byKey['qc-light'].apexIntensity, 27772476);
  assert.equal(byKey['qc-heavy'].apexRt, 310.749);
  assert.equal(byKey['qc-heavy'].apexIntensity, 42009192);
  assert.equal(byKey['blank-light'].apexRt, 311.475);
  assert.equal(byKey['blank-light'].apexIntensity, 76507);
  assert.equal(byKey['blank-heavy'].apexRt, null);
  assert.equal(byKey['blank-heavy'].apexIntensity, 0);
  assert.ok(byKey['blank-heavy'].points.every((p) => p[1] === 0));
  for (const key of ['mock-light', 'label-heavy', 'qc-light', 'qc-heavy', 'blank-light']) {
    assert.ok(Math.abs(byKey[key].apexRt - pairing.rt) <= 2.5, `${key} apex not near 311.9`);
  }
  console.log('  pairing EIC apexes: ' + pairing.eic.map((e) => `${e.key}@${e.apexRt}s:${e.apexIntensity}`).join(' | '));
});
check('pairing MS1 spectra', () => {
  for (const target of ['light', 'heavy']) {
    const t = pairing.ms1[target];
    assert.equal(t.target, target);
    assert.equal(t.nPeaks, t.peaks.length);
    assert.ok(t.peaks.length > 100 && t.peaks.length <= 500);
    assert.equal(t.nPeaks, t.nPeaksInWindow, 'all in-window peaks kept when < 500');
    assert.ok(t.nSpectrumPeaks > t.nPeaksInWindow, 'whole spectrum should contain more peaks than the m/z window');
    assert.ok(t.targetHits.length === 1, `${target}: target peak missing`);
    let prev = -Infinity;
    for (const [mz, int] of t.peaks) {
      assert.ok(mz > prev, `${target}: m/z not ascending`);
      assert.ok(Math.abs(mz - t.mz) <= 80.0001, `${target}: m/z ${mz} outside ±80 of ${t.mz}`);
      assert.ok(Number.isInteger(int) && int > 0);
      prev = mz;
    }
    assert.equal(Math.abs(t.apexRt - pairing.eic.find((e) => e.target === target && e.role === t.role).apexRt), 0);
  }
  assert.equal(pairing.ms1.light.sample, 'soybean-C12-leaf-1');
  assert.equal(pairing.ms1.light.apexRt, 310.615);
  assert.equal(pairing.ms1.light.peaks.length, 236);
  assert.equal(pairing.ms1.light.scanIndex, 2618);
  assert.equal(pairing.ms1.light.spectrumIndex, 2617);
  assert.equal(pairing.ms1.light.nSpectrumPeaks, 954);
  assert.equal(pairing.ms1.heavy.sample, 'soybean-C13-leaf-1');
  assert.equal(pairing.ms1.heavy.apexRt, 311.045);
  assert.equal(pairing.ms1.heavy.peaks.length, 214);
  assert.equal(pairing.ms1.heavy.scanIndex, 2625);
  assert.equal(pairing.ms1.heavy.spectrumIndex, 2624);
  assert.equal(pairing.ms1.heavy.nSpectrumPeaks, 1061);
  console.log(`  pairing MS1: light mock apexRT ${pairing.ms1.light.apexRt} scan ${pairing.ms1.light.scanIndex} (${pairing.ms1.light.peaks.length} peaks); heavy label apexRT ${pairing.ms1.heavy.apexRt} scan ${pairing.ms1.heavy.scanIndex} (${pairing.ms1.heavy.peaks.length} peaks)`);
});

// ---------------------------------------------------------------- annotation
check('observed MS2', () => {
  const ms2 = annotation.observedMs2;
  assert.equal(annotation.nodeId, 'D717536366902097f22bfad9d839defdf:CP26086');
  assert.equal(annotation.pairId, 'P01092');
  assert.equal(annotation.compound, 'daidzin');
  assert.equal(ms2.sample, 'soybean-C12-leaf-1');
  assert.equal(ms2.role, 'mock');
  assert.equal(ms2.scanIndex, 2628);
  assert.equal(ms2.spectrumIndex, 2627);
  assert.equal(ms2.scanNumber, 2628);
  assert.equal(ms2.rt, 311.904);
  assert.ok(Math.abs(ms2.rt - pairing.rt) <= 15);
  assert.ok(Math.abs(ms2.precursorMz - pairing.lightMz) <= pairing.lightMz * 10e-6);
  assert.ok(Math.abs(ms2.precursorPpmError) < 1);
  assert.equal(ms2.collisionEnergy, 40);
  assert.ok(ms2.peaks.length > 0);
  assert.equal(ms2.peaks.length, 28);
  assert.equal(ms2.nPeaks, 28);
  assert.equal(ms2.nSpectrumPeaks, 28);
  let prev = -Infinity;
  let base = -Infinity;
  for (const [mz, int] of ms2.peaks) {
    assert.ok(mz > prev, 'MS2 m/z not ascending');
    assert.ok(Number.isInteger(int) && int > 0);
    prev = mz;
    base = Math.max(base, int);
  }
  assert.equal(base, 16317504);
  assert.equal(ms2.nearestRtDeltaSec, 0.015);
  assert.equal(ms2.candidatesConsidered, 3);
  assert.deepEqual(Object.fromEntries(Object.entries(annotation.ms2Candidates).map(([k, v]) => [k, v.length])), { mock: 3, label: 0, qc: 3, blank: 0 });
  for (const c of annotation.ms2Candidates.mock) {
    assert.ok(Math.abs(c.rt - pairing.rt) <= 15);
    assert.ok(Math.abs(c.precursorPpmError) <= 10);
  }
  console.log(`  observed MS2: sample ${ms2.sample} (${ms2.role}), scanIndex ${ms2.scanIndex} / spectrumIndex ${ms2.spectrumIndex}, rt ${ms2.rt} s, precursor ${ms2.precursorMz} (${ms2.precursorPpmError} ppm), CE ${ms2.collisionEnergy}, ${ms2.peaks.length} peaks, base peak m/z ${ms2.peaks.find((p) => p[1] === base)[0]} / ${base}`);
});

// ---------------------------------------------------------------- summary
const summary = {
  file: tracePath,
  bytes,
  lines: jsText.split('\n').length,
  network: {
    eicTraces: network.eic.length,
    eicPointsPerTrace: [...new Set(network.eic.map((e) => e.points.length))],
    ms1Spectra: network.ms1.length,
    ms1PeaksPerSpectrum: [...new Set(network.ms1.map((e) => e.peaks.length))],
    selectedEic: { label: network.eic[0].label, apexRt: network.eic[0].apexRt, apexIntensity: network.eic[0].apexIntensity, nPoints: network.eic[0].nPoints, nNonZero: network.eic[0].nNonZero },
  },
  pairing: {
    eicKeys: pairing.eic.map((e) => e.key),
    apex: Object.fromEntries(pairing.eic.map((e) => [e.key, { apexRt: e.apexRt, apexIntensity: e.apexIntensity }])),
    ms1Light: { peaks: pairing.ms1.light.peaks.length, apexRt: pairing.ms1.light.apexRt, scanIndex: pairing.ms1.light.scanIndex },
    ms1Heavy: { peaks: pairing.ms1.heavy.peaks.length, apexRt: pairing.ms1.heavy.apexRt, scanIndex: pairing.ms1.heavy.scanIndex },
  },
  annotation: {
    ms2Sample: annotation.observedMs2.sample,
    ms2ScanIndex: annotation.observedMs2.scanIndex,
    ms2Rt: annotation.observedMs2.rt,
    ms2Peaks: annotation.observedMs2.peaks.length,
  },
  checksFailed: failures.length,
  failures,
};

if (failures.length) {
  console.error('FAILED CHECKS:');
  for (const f of failures) console.error(' - ' + f);
  process.exit(1);
}
console.log('\nALL CHECKS PASSED');
console.log(JSON.stringify(summary, null, 2));
