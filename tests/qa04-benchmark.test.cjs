'use strict';

const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const {
  compareReports,
  runBenchmark,
  summarizeSessions
} = require('../tools/qa04-benchmark.cjs');

const root = path.resolve(__dirname, '..');
const profilePath = path.join(root, 'benchmarks/qa04/collect-exit-v1.json');
const profile = JSON.parse(fs.readFileSync(profilePath, 'utf8'));

test('QA-04 fixed collect-and-exit route completes the checked-in project', () => {
  const report = runBenchmark({ runs: 1, warmups: 0 });
  assert.equal(report.profile.id, 'qa04-generic-collect-exit-v1');
  assert.equal(report.statistics.taskSuccessRate, 1);
  assert.equal(report.statistics.completedRuns, 1);
  assert.equal(report.statistics.errorCount, 0);
  assert.equal(report.runs[0].finalStatus.mode, 'won');
  assert.deepEqual(report.runs[0].hidden, ['crystal_a', 'crystal_b', 'crystal_c']);
  assert.ok(report.runs[0].routeMs >= 0);
  assert.ok(report.runs[0].sampledPeakRssMiB > 0);
});

test('QA-04 comparison applies only to an identical project, profile and machine', () => {
  const baseline = runBenchmark({ runs: 1, warmups: 0 });
  assert.equal(compareReports(baseline, baseline, profile).passed, true);
  assert.throws(() => compareReports({ ...baseline, project: { ...baseline.project, sha256: 'different' } }, baseline, profile), /프로젝트 SHA-256/);
  assert.throws(() => compareReports({ ...baseline, environment: { ...baseline.environment, hardwareSignature: 'different' } }, baseline, profile), /하드웨어 서명/);
});

test('QA-04 creator sessions summarize success, editing, time and errors by scenario and device', () => {
  const records = [
    { schemaVersion: 1, scenarioId: 'collect-exit', participantCode: 'P01', deviceLabel: 'Linux test', buildId: 'abc', completed: true, elapsedSeconds: 120, manualEdits: 1, errorCount: 0 },
    { schemaVersion: 1, scenarioId: 'collect-exit', participantCode: 'P02', deviceLabel: 'Linux test', buildId: 'abc', completed: false, elapsedSeconds: 180, manualEdits: 3, errorCount: 2 },
    { schemaVersion: 1, scenarioId: 'collect-exit', participantCode: 'P03', deviceLabel: 'Mac test', buildId: 'abc', completed: true, elapsedSeconds: 90, manualEdits: 0, errorCount: 1 }
  ];
  const summary = summarizeSessions(records);
  assert.equal(summary.sessionCount, 3);
  assert.equal(summary.groups.length, 2);
  assert.deepEqual(summary.groups[0], {
    scenarioId: 'collect-exit', deviceLabel: 'Linux test', buildId: 'abc', sampleSize: 2,
    completedCount: 1, successRate: 0.5, medianElapsedSeconds: 150, medianCompletionSeconds: 120, medianManualEdits: 2, medianErrorCount: 1
  });
  assert.throws(() => summarizeSessions([{ ...records[0], participantCode: 'someone@example.com' }]), /가명 participantCode/);
});
