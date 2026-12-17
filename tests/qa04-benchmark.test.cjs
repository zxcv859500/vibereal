'use strict';

const test = require('node:test');
const assert = require('node:assert/strict');
const crypto = require('node:crypto');
const fs = require('node:fs');
const path = require('node:path');
const { spawn, spawnSync } = require('node:child_process');
const {
  canonicalizeBrowserSavedProject,
  compareReports,
  defaultSessionOutput,
  runBenchmark,
  readProjectDocument,
  summarizeSessions,
  verifyCreatorOutput
} = require('../tools/qa04-benchmark.cjs');

const root = path.resolve(__dirname, '..');
const profilePath = path.join(root, 'benchmarks/qa04/collect-exit-v1.json');
const profile = JSON.parse(fs.readFileSync(profilePath, 'utf8'));

test('QA-04 session output defaults to the ignored verification directory', () => {
  const relativeOutput = 'build/verification/qa04-benchmark/sessions.jsonl';
  assert.equal(defaultSessionOutput(), path.join(root, relativeOutput));
  assert.equal(spawnSync('git', ['check-ignore', '--no-index', relativeOutput], { cwd: root }).status, 0);
});

function runInteractiveCapture(outputPath) {
  return new Promise((resolve, reject) => {
    const child = spawn(process.execPath, [path.join(root, 'tools/qa04-benchmark.cjs'), 'capture-session', '--output', outputPath], { cwd: root });
    const prompts = [
      '제작 과업 ID', '참가자 가명 코드', '기기·OS 라벨', '빌드 또는 커밋 ID',
      '채점 기준과 저장 후 재열기를 통과했습니까?', '외부 사람의 도움이나 JSON 직접 편집을 사용했습니까?',
      '과업 시간 (초)', '완수 전 수동 수정 횟수', '오류·막힘 횟수'
    ];
    const answers = ['', 'P01', 'Linux Chromium', 'qa04-test-build', 'y', 'n', '87', '2', '1'];
    let output = '';
    let error = '';
    let cursor = 0;
    let nextPrompt = 0;
    const timer = setTimeout(() => child.kill('SIGKILL'), 5000);
    child.stdout.setEncoding('utf8');
    child.stderr.setEncoding('utf8');
    child.stdout.on('data', text => {
      output += text;
      while (nextPrompt < prompts.length) {
        const promptAt = output.indexOf(prompts[nextPrompt], cursor);
        if (promptAt < 0) break;
        const promptEnd = output.indexOf(': ', promptAt);
        if (promptEnd < 0) break;
        cursor = promptEnd + 2;
        child.stdin.write(`${answers[nextPrompt]}\n`);
        nextPrompt++;
      }
    });
    child.stderr.on('data', text => { error += text; });
    child.on('error', cause => { clearTimeout(timer); reject(cause); });
    child.on('close', (status, signal) => {
      clearTimeout(timer);
      resolve({ status, signal, output, error, answered: nextPrompt });
    });
  });
}

test('QA-04 fixed collect-and-exit route completes the checked-in project', () => {
  const report = runBenchmark({ runs: 1, warmups: 0 });
  assert.match(report.profile.sha256, /^[a-f0-9]{64}$/);
  assert.equal(report.statistics.taskSuccessRate, 1);
  assert.equal(report.statistics.completedRuns, 1);
  assert.equal(report.statistics.errorCount, 0);
  assert.equal(report.runs[0].completed, true);
  assert.equal(report.project.name, undefined, 'private project titles are not copied into reports');
  assert.equal(report.project.file, undefined, 'project filenames are not copied into reports');
  assert.equal(report.profile.title, undefined, 'profile labels are not copied into reports');
  assert.ok(report.runs[0].routeMs >= 0);
  assert.ok(report.runs[0].sampledPeakRssMiB > 0);
});

test('QA-04 refuses p95 baseline comparison with fewer than twenty measured runs', () => {
  assert.throws(() => runBenchmark({ runs: 5, warmups: 0, baselinePath: 'not-read.json' }), /최소 20회/);
  const cli = spawnSync(process.execPath, [path.join(root, 'tools/qa04-benchmark.cjs'), 'benchmark', '--runs', '19'], { cwd: root, encoding: 'utf8' });
  assert.equal(cli.status, 1);
  assert.match(cli.stderr, /최소 20/);
});

test('QA-04 comparison applies only to an identical project, profile and machine', () => {
  const baseline = runBenchmark({ runs: 1, warmups: 0 });
  assert.equal(compareReports(baseline, baseline, profile).passed, true);
  assert.throws(() => compareReports({ ...baseline, project: { ...baseline.project, sha256: 'different' } }, baseline, profile), /프로젝트 SHA-256/);
  assert.throws(() => compareReports({ ...baseline, environment: { ...baseline.environment, hardwareSignature: 'different' } }, baseline, profile), /하드웨어 서명/);
});

test('QA-04 creator sessions summarize success, editing, time and errors by scenario and device', () => {
  const records = [
    { schemaVersion: 1, scenarioId: 'collect-exit', participantCode: 'P01', deviceLabel: 'Linux test', buildId: 'abc', completed: true, helpUsed: false, elapsedSeconds: 120, manualEdits: 1, errorCount: 0 },
    { schemaVersion: 1, scenarioId: 'collect-exit', participantCode: 'P02', deviceLabel: 'Linux test', buildId: 'abc', completed: false, helpUsed: false, elapsedSeconds: 180, manualEdits: 3, errorCount: 2 },
    { schemaVersion: 1, scenarioId: 'collect-exit', participantCode: 'P03', deviceLabel: 'Mac test', buildId: 'abc', completed: true, helpUsed: true, elapsedSeconds: 90, manualEdits: 0, errorCount: 1 }
  ];
  const summary = summarizeSessions(records);
  assert.equal(summary.sessionCount, 3);
  assert.equal(summary.groups.length, 2);
  assert.deepEqual(summary.groups[0], {
    scenarioId: 'collect-exit', deviceLabel: 'Linux test', buildId: 'abc', sampleSize: 2,
    completedCount: 1, successRate: 0.5, helpFreeCompletedCount: 1, helpFreeSuccessRate: 0.5,
    medianElapsedSeconds: 150, medianCompletionSeconds: 120, medianManualEdits: 2, medianErrorCount: 1
  });
  assert.equal(summary.groups[1].helpFreeSuccessRate, 0);
  assert.throws(() => summarizeSessions([{ ...records[0], participantCode: 'someone@example.com' }]), /가명 participantCode/);
  const fixedTask = { ...records[0], scenarioId: 'qa04-place-crystal-z-v1' };
  assert.equal(summarizeSessions([{ ...fixedTask, elapsedSeconds: 600 }]).sessionCount, 1);
  assert.throws(() => summarizeSessions([{ ...fixedTask, elapsedSeconds: 601 }]), /제한 시간 600초/);
});

test('QA-04 creator-task checker limits edits to the target position and hashes config and instructions separately', () => {
  fs.mkdirSync(path.join(root, 'build/verification'), { recursive: true });
  const tempDir = fs.mkdtempSync(path.join(root, 'build/verification/qa04-creator-task-'));
  try {
    const task = JSON.parse(fs.readFileSync(path.join(root, 'benchmarks/qa04/creator-task-v1.json'), 'utf8'));
    const {value:starterProject} = readProjectDocument(path.join(root, task.starterProject), 'QA-04 Browser Studio starter');
    const project = canonicalizeBrowserSavedProject(starterProject, 'main');
    project.levels[0].scene.objects.find(item => item.id === 'crystal_b').z = 2;
    const submittedPath = path.join(tempDir, 'submitted.vibereal.json');
    fs.writeFileSync(submittedPath, JSON.stringify(project));
    const passed = verifyCreatorOutput(submittedPath);
    assert.equal(passed.passed, true);
    assert.equal(passed.taskConfigSha256, crypto.createHash('sha256').update(fs.readFileSync(path.join(root, 'benchmarks/qa04/creator-task-v1.json'))).digest('hex'));
    assert.equal(passed.taskInstructionsSha256, crypto.createHash('sha256').update(fs.readFileSync(path.join(root, 'docs/QA04-CREATOR-TASK.ko.md'))).digest('hex'));

    project.levels[0].scene.objects.find(item => item.id === 'crystal_a').z = 1;
    fs.writeFileSync(submittedPath, JSON.stringify(project));
    const rejected = verifyCreatorOutput(submittedPath);
    assert.equal(rejected.passed, false);
    assert.match(rejected.errors[0], /기준과 다릅니다/);

    const changedProjectMetadata = canonicalizeBrowserSavedProject(starterProject, 'main');
    changedProjectMetadata.levels[0].scene.objects.find(item => item.id === 'crystal_b').z = 2;
    changedProjectMetadata.name = 'changed project metadata';
    fs.writeFileSync(submittedPath, JSON.stringify(changedProjectMetadata));
    assert.equal(verifyCreatorOutput(submittedPath).passed, false);

    const changedOtherLevel = canonicalizeBrowserSavedProject(starterProject, 'main');
    changedOtherLevel.levels[0].scene.objects.find(item => item.id === 'crystal_b').z = 2;
    changedOtherLevel.levels.push({ id: 'other', scene: structuredClone(changedOtherLevel.levels[0].scene) });
    fs.writeFileSync(submittedPath, JSON.stringify(changedOtherLevel));
    const levelRejected = verifyCreatorOutput(submittedPath);
    assert.equal(levelRejected.passed, false);
    assert.ok(levelRejected.errors.some(error => /레벨·객체·에셋·프로젝트 데이터/.test(error)));
  } finally {
    fs.rmSync(tempDir, { recursive: true, force: true });
  }
});

test('QA-04 creator-task checker reads the portable starter archive and rejects its unedited position', () => {
  const task = JSON.parse(fs.readFileSync(path.join(root, 'benchmarks/qa04/creator-task-v1.json'), 'utf8'));
  const result = verifyCreatorOutput(path.join(root, task.starterProject));
  assert.equal(result.passed, false);
  assert.ok(result.errors.some(error => /crystal_b\.z/.test(error)));
});

test('QA-04 session CLI records the fixed task locally and summarizes help-free success', async () => {
  fs.mkdirSync(path.join(root, 'build/verification'), { recursive: true });
  const tempDir = fs.mkdtempSync(path.join(root, 'build/verification/qa04-session-cli-'));
  try {
    const sessionPath = path.join(tempDir, 'sessions.jsonl');
    const capture = await runInteractiveCapture(sessionPath);
    assert.equal(capture.status, 0, capture.error);
    assert.equal(capture.answered, 9, capture.output);
    const session = JSON.parse(fs.readFileSync(sessionPath, 'utf8').trim());
    assert.equal(session.scenarioId, 'qa04-place-crystal-z-v1');
    assert.equal(session.completed, true);
    assert.equal(session.helpUsed, false);

    const summarize = spawnSync(process.execPath, [path.join(root, 'tools/qa04-benchmark.cjs'), 'summarize-sessions', '--input', sessionPath], { cwd: root, encoding: 'utf8' });
    assert.equal(summarize.status, 0, summarize.stderr);
    const summary = JSON.parse(summarize.stdout);
    assert.equal(summary.groups[0].helpFreeSuccessRate, 1);
    assert.equal(summary.groups[0].medianCompletionSeconds, 87);
  } finally {
    fs.rmSync(tempDir, { recursive: true, force: true });
  }
});
