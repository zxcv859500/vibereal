'use strict';

const fs = require('node:fs');
const path = require('node:path');
const os = require('node:os');
const crypto = require('node:crypto');
const { inflateRawSync } = require('node:zlib');
const { execFileSync } = require('node:child_process');
const { performance } = require('node:perf_hooks');
const { createInterface } = require('node:readline/promises');
const { stdin, stdout } = require('node:process');

const REPO_ROOT = path.resolve(__dirname, '..');
const DEFAULT_PROFILE = path.join(REPO_ROOT, 'benchmarks/qa04/collect-exit-v1.json');
const DEFAULT_PROJECT = path.join(REPO_ROOT, 'examples/Generic-Collect.vibereal.json');
const DEFAULT_SESSION_OUTPUT = path.join(REPO_ROOT, 'build/verification/qa04-benchmark/sessions.jsonl');
const CREATOR_TASK = path.join(REPO_ROOT, 'benchmarks/qa04/creator-task-v1.json');
const MAX_RUNS = 500;
const MIN_COMPARABLE_RUNS = 20;
const MAX_PROJECT_ARCHIVE_BYTES = 34 * 1024 * 1024;
const MAX_PROJECT_ENTRY_BYTES = 32 * 1024 * 1024;

const CRC32_TABLE = Uint32Array.from({length:256}, (_, value) => {
  let crc = value;
  for (let bit = 0; bit < 8; bit++) crc = (crc & 1) ? (0xedb88320 ^ (crc >>> 1)) : (crc >>> 1);
  return crc >>> 0;
});

function sha256(bytes) {
  return crypto.createHash('sha256').update(bytes).digest('hex');
}

function loadRuntime() {
  if (globalThis.VibeSimulation) return globalThis.VibeSimulation;
  globalThis.window = globalThis;
  globalThis.CANNON = require('../web/vendor/cannon.min.js');
  require('../web/scene/transforms.js');
  require('../web/scene/components.js');
  require('../web/runtime/behavior.js');
  require('../web/physics.js');
  require('../web/scene/format.js');
  require('../web/runtime/simulation.js');
  return globalThis.VibeSimulation;
}

function readJson(filePath, label) {
  let text;
  try {
    text = fs.readFileSync(filePath, 'utf8');
  } catch (error) {
    throw new Error(`${label}를 읽을 수 없습니다 (${filePath}): ${error.message}`);
  }
  try {
    return { value: JSON.parse(text), bytes: Buffer.from(text) };
  } catch (error) {
    throw new Error(`${label} JSON이 올바르지 않습니다 (${filePath}): ${error.message}`);
  }
}

function crc32(bytes) {
  let crc = 0xffffffff;
  for (const byte of bytes) crc = CRC32_TABLE[(crc ^ byte) & 0xff] ^ (crc >>> 8);
  return (crc ^ 0xffffffff) >>> 0;
}

function parseProjectZip(bytes) {
  if (!Buffer.isBuffer(bytes) || bytes.length < 22 || bytes.length > MAX_PROJECT_ARCHIVE_BYTES) throw new Error('휴대용 프로젝트 압축 크기를 확인하세요.');
  let endOffset = -1;
  for (let offset = bytes.length - 22; offset >= Math.max(0, bytes.length - 22 - 0xffff); offset--) {
    if (bytes.readUInt32LE(offset) !== 0x06054b50) continue;
    if (offset + 22 + bytes.readUInt16LE(offset + 20) === bytes.length) { endOffset = offset; break; }
  }
  if (endOffset < 0) throw new Error('휴대용 프로젝트 압축 파일의 끝 레코드가 없습니다.');
  const disk = bytes.readUInt16LE(endOffset + 4);
  const directoryDisk = bytes.readUInt16LE(endOffset + 6);
  const diskEntries = bytes.readUInt16LE(endOffset + 8);
  const entryCount = bytes.readUInt16LE(endOffset + 10);
  const directorySize = bytes.readUInt32LE(endOffset + 12);
  const directoryOffset = bytes.readUInt32LE(endOffset + 16);
  if (disk !== 0 || directoryDisk !== 0 || diskEntries !== entryCount || entryCount < 1 || entryCount > 4096 ||
      directoryOffset === 0xffffffff || directorySize === 0xffffffff || directoryOffset + directorySize !== endOffset) {
    throw new Error('휴대용 프로젝트 압축 목차를 확인하세요.');
  }
  const files = new Map();
  let cursor = directoryOffset, totalBytes = 0;
  const decoder = new TextDecoder('utf-8', {fatal:true});
  for (let index = 0; index < entryCount; index++) {
    if (cursor + 46 > endOffset || bytes.readUInt32LE(cursor) !== 0x02014b50) throw new Error('휴대용 프로젝트 압축 목차가 손상되었습니다.');
    const flags = bytes.readUInt16LE(cursor + 8);
    const method = bytes.readUInt16LE(cursor + 10);
    const expectedCrc = bytes.readUInt32LE(cursor + 16);
    const compressedSize = bytes.readUInt32LE(cursor + 20);
    const uncompressedSize = bytes.readUInt32LE(cursor + 24);
    const nameLength = bytes.readUInt16LE(cursor + 28);
    const extraLength = bytes.readUInt16LE(cursor + 30);
    const commentLength = bytes.readUInt16LE(cursor + 32);
    const diskStart = bytes.readUInt16LE(cursor + 34);
    const localOffset = bytes.readUInt32LE(cursor + 42);
    const recordEnd = cursor + 46 + nameLength + extraLength + commentLength;
    if (recordEnd > endOffset || diskStart !== 0 || localOffset === 0xffffffff ||
        (flags & 1) !== 0 || (method !== 0 && method !== 8) ||
        compressedSize === 0xffffffff || uncompressedSize === 0xffffffff ||
        uncompressedSize > MAX_PROJECT_ENTRY_BYTES || totalBytes + uncompressedSize > MAX_PROJECT_ARCHIVE_BYTES) {
      throw new Error('휴대용 프로젝트 압축 파일 항목을 지원하지 않거나 크기가 너무 큽니다.');
    }
    let name;
    try { name = decoder.decode(bytes.subarray(cursor + 46, cursor + 46 + nameLength)); }
    catch { throw new Error('휴대용 프로젝트 파일 이름이 UTF-8이 아닙니다.'); }
    if (!name || name.endsWith('/') || name.includes('\\') || name.startsWith('/') || name.includes('\0') ||
        path.posix.normalize(name) !== name || name.split('/').some(part => !part || part === '.' || part === '..') || files.has(name)) {
      throw new Error('휴대용 프로젝트에 잘못되거나 중복된 경로가 있습니다.');
    }
    if (localOffset + 30 > directoryOffset || bytes.readUInt32LE(localOffset) !== 0x04034b50) throw new Error(`휴대용 프로젝트 ${name}의 로컬 헤더가 손상되었습니다.`);
    const localFlags = bytes.readUInt16LE(localOffset + 6);
    const localMethod = bytes.readUInt16LE(localOffset + 8);
    const localNameLength = bytes.readUInt16LE(localOffset + 26);
    const localExtraLength = bytes.readUInt16LE(localOffset + 28);
    const localNameEnd = localOffset + 30 + localNameLength;
    const dataOffset = localNameEnd + localExtraLength;
    const dataEnd = dataOffset + compressedSize;
    let localName;
    try { localName = decoder.decode(bytes.subarray(localOffset + 30, localNameEnd)); }
    catch { throw new Error(`휴대용 프로젝트 ${name}의 로컬 파일 이름이 올바르지 않습니다.`); }
    if (localFlags !== flags || localMethod !== method || localName !== name || dataEnd > directoryOffset) throw new Error(`휴대용 프로젝트 ${name}의 데이터 위치가 올바르지 않습니다.`);
    let content;
    try {
      const compressed = bytes.subarray(dataOffset, dataEnd);
      content = method === 0 ? Buffer.from(compressed) : inflateRawSync(compressed, {maxOutputLength:MAX_PROJECT_ENTRY_BYTES + 1});
    } catch {
      throw new Error(`휴대용 프로젝트 ${name}의 압축 데이터를 읽지 못했습니다.`);
    }
    if (content.length !== uncompressedSize || crc32(content) !== expectedCrc) throw new Error(`휴대용 프로젝트 ${name}의 크기 또는 CRC가 맞지 않습니다.`);
    totalBytes += content.length;
    files.set(name, content);
    cursor = recordEnd;
  }
  if (cursor !== endOffset) throw new Error('휴대용 프로젝트 압축 목차의 길이가 맞지 않습니다.');
  return files;
}

function parseArchiveJson(files, name, label) {
  const bytes = files.get(name);
  if (!bytes) throw new Error(`휴대용 프로젝트에 ${name} 파일이 없습니다.`);
  try { return JSON.parse(bytes.toString('utf8')); }
  catch (error) { throw new Error(`휴대용 프로젝트 ${name} JSON이 올바르지 않습니다: ${error.message}`); }
}

function readArchiveEntries(files, entries, folder, extension) {
  if (!Array.isArray(entries)) throw new Error(`휴대용 프로젝트 ${folder} 색인이 올바르지 않습니다.`);
  const ids = new Set(), paths = new Set(), values = [];
  for (const entry of entries) {
    const expectedPath = entry && typeof entry.id === 'string' ? `${folder}/${entry.id}${extension}` : '';
    const validPath = typeof entry?.path === 'string' && !entry.path.includes('\\') && path.posix.normalize(entry.path) === entry.path &&
      entry.path.startsWith(`${folder}/`) && path.posix.basename(entry.path) === `${entry.id}${extension}` &&
      (folder !== 'levels' || entry.path === expectedPath) && entry.path.split('/').length <= 6;
    if (!entry || typeof entry.id !== 'string' || !/^[A-Za-z0-9_-]{1,80}$/.test(entry.id) || ids.has(entry.id) || !validPath ||
        !Number.isSafeInteger(entry.bytes) || entry.bytes < 1 || typeof entry.sha256 !== 'string' || !/^[a-f0-9]{64}$/.test(entry.sha256) || paths.has(entry.path)) {
      throw new Error(`휴대용 프로젝트 ${folder} 색인을 확인하세요.`);
    }
    const content = files.get(entry.path);
    if (!content || content.length !== entry.bytes || sha256(content) !== entry.sha256) throw new Error(`휴대용 프로젝트 ${entry.path}의 크기 또는 해시가 맞지 않습니다.`);
    ids.add(entry.id); paths.add(entry.path);
    if (folder === 'sources') {
      let source;
      try { source = new TextDecoder('utf-8', {fatal:true}).decode(content); }
      catch { throw new Error(`휴대용 프로젝트 ${entry.path} 원본이 UTF-8이 아닙니다.`); }
      if (source.includes('\0')) throw new Error(`휴대용 프로젝트 ${entry.path} 원본에 잘못된 문자가 있습니다.`);
      values.push({id:entry.id, value:source});
    } else values.push({id:entry.id, value:parseArchiveJson(files, entry.path, folder)});
  }
  return {values, paths};
}

function decodeProjectArchive(bytes) {
  const files = parseProjectZip(bytes);
  const manifest = parseArchiveJson(files, 'manifest.json', 'manifest');
  const allowedManifestKeys = new Set(['formatVersion','project','identity','release','levels','assets','sources']);
  if (!manifest || manifest.formatVersion !== 1 || !manifest.project || Array.isArray(manifest.project) ||
      Object.hasOwn(manifest.project, 'levels') || Object.hasOwn(manifest.project, 'assets') || Object.hasOwn(manifest.project, 'assetSources') ||
      Object.keys(manifest).some(key => !allowedManifestKeys.has(key)) ||
      !Array.isArray(manifest.levels) || manifest.levels.length === 0 || !Array.isArray(manifest.assets) ||
      (manifest.sources !== undefined && !Array.isArray(manifest.sources))) {
    throw new Error('휴대용 프로젝트 manifest.json 속성을 확인하세요.');
  }
  const levels = readArchiveEntries(files, manifest.levels, 'levels', '.json');
  const assets = readArchiveEntries(files, manifest.assets, 'assets', '.json');
  const sources = readArchiveEntries(files, manifest.sources || [], 'sources', '.obj');
  const expected = new Set(['manifest.json', ...levels.paths, ...assets.paths, ...sources.paths]);
  if (expected.size !== files.size || [...files.keys()].some(name => !expected.has(name))) throw new Error('휴대용 프로젝트에 설명되지 않은 파일이 있습니다.');
  const project = {...manifest.project, levels:levels.values.map(entry => entry.value), assets:assets.values.map(entry => entry.value)};
  if (manifest.identity !== undefined) project.identity = manifest.identity;
  if (manifest.release !== undefined) project.release = manifest.release;
  if (sources.values.length) project.assetSources = Object.fromEntries(sources.values.map(entry => [entry.id, entry.value]));
  return project;
}

function readProjectDocument(filePath, label) {
  let bytes;
  try { bytes = fs.readFileSync(filePath); }
  catch (error) { throw new Error(`${label}를 읽을 수 없습니다 (${filePath}): ${error.message}`); }
  if (bytes.length > MAX_PROJECT_ARCHIVE_BYTES) throw new Error(`${label} 파일이 허용 크기보다 큽니다.`);
  if (bytes.length >= 4 && bytes[0] === 0x50 && bytes[1] === 0x4b) return {value:decodeProjectArchive(bytes), bytes};
  try { return {value:JSON.parse(bytes.toString('utf8')), bytes}; }
  catch (error) { throw new Error(`${label} JSON 또는 .vibereal 압축 파일이 올바르지 않습니다 (${filePath}): ${error.message}`); }
}

let browserValidatorReady = false;
function loadBrowserValidator() {
  if (browserValidatorReady) return;
  globalThis.window = globalThis;
  globalThis.CANNON = require('../web/vendor/cannon.min.js');
  require('../web/scene/transforms.js');
  require('../web/scene/components.js');
  require('../web/runtime/behavior.js');
  require('../web/physics.js');
  require('../web/scene/format.js');
  require('../web/runtime/simulation.js');
  if (!globalThis.VibeEngine?.validate) throw new Error('Browser Studio 장면 검사기를 불러오지 못했습니다.');
  browserValidatorReady = true;
}

function canonicalizeBrowserSavedProject(project, levelId) {
  loadBrowserValidator();
  const expected = structuredClone(project);
  const level = expected.levels?.find(item => item?.id === levelId);
  if (!level?.scene || !Array.isArray(level.scene.objects)) throw new Error(`레벨 ${levelId}의 장면이 없습니다.`);
  const scene = structuredClone(level.scene);
  if (Array.isArray(expected.assets) && expected.assets.length) scene.assets = structuredClone(expected.assets);
  const authoring = {projectVersion:expected.version};
  if (expected.componentTypes) authoring.componentTypes = expected.componentTypes;
  const checked = globalThis.VibeEngine.validate(scene, expected.projectFunctions || [], authoring);
  if (Array.isArray(checked.assets)) expected.assets = structuredClone(checked.assets);
  const savedScene = structuredClone(checked);
  delete savedScene.assets;
  level.scene = savedScene;
  if (expected.assets?.some(asset => asset && (asset.roughness !== undefined || asset.metalness !== undefined))) expected.version = Math.max(expected.version || 1, 25);
  if (expected.assets?.some(asset => asset?.skeletalGltf)) expected.version = Math.max(expected.version || 1, 29);
  if (expected.levels.some(item => item.scene.objects?.some(object => object.components?.animation))) expected.version = Math.max(expected.version || 1, 30);
  if (expected.levels.some(item => item.scene.objects?.some(object => object.components?.animation?.events?.length))) expected.version = Math.max(expected.version || 1, 31);
  if (expected.levels.some(item => item.scene.objects?.some(object => object.components?.animation?.upperBodyRoot))) expected.version = Math.max(expected.version || 1, 32);
  if (expected.levels.some(item => item.scene.objects?.some(object => object.components?.animation?.rootMotionNode))) expected.version = Math.max(expected.version || 1, 33);
  if (expected.assets?.some(asset => asset && (asset.normalImageId !== undefined || asset.metalRoughnessImageId !== undefined))) expected.version = Math.max(expected.version || 1, 26);
  if (expected.levels.some(item => item.scene.objects?.some(object => object.components?.light))) expected.version = Math.max(expected.version || 1, 28);
  return expected;
}

let creatorTaskCache = null;
function loadCreatorTask() {
  if (!creatorTaskCache) creatorTaskCache = readJson(CREATOR_TASK, '제작 과업').value;
  return creatorTaskCache;
}

function validateProfile(profile) {
  if (!profile || profile.schemaVersion !== 1) throw new Error('profile.schemaVersion은 1이어야 합니다.');
  if (typeof profile.id !== 'string' || !profile.id.trim()) throw new Error('profile.id가 필요합니다.');
  if (typeof profile.levelId !== 'string' || !profile.levelId.trim()) throw new Error('profile.levelId가 필요합니다.');
  if (typeof profile.actorId !== 'string' || !profile.actorId.trim()) throw new Error('profile.actorId가 필요합니다.');
  if (!Array.isArray(profile.waypointIds) || profile.waypointIds.length === 0 || profile.waypointIds.some(id => typeof id !== 'string' || !id)) {
    throw new Error('profile.waypointIds에 하나 이상의 객체 ID가 필요합니다.');
  }
  for (const [field, value] of Object.entries({
    fixedStepSeconds: profile.fixedStepSeconds,
    arrivalRadius: profile.arrivalRadius,
    inputThreshold: profile.inputThreshold,
    maxFramesPerWaypoint: profile.maxFramesPerWaypoint,
    cameraYawRadians: profile.cameraYawRadians
  })) {
    if (!Number.isFinite(value)) throw new Error(`profile.${field}는 유한한 숫자여야 합니다.`);
  }
  if (profile.fixedStepSeconds <= 0 || profile.fixedStepSeconds > 0.1) throw new Error('profile.fixedStepSeconds는 0 초과 0.1 이하이어야 합니다.');
  if (profile.arrivalRadius <= 0 || profile.inputThreshold <= 0 || !Number.isInteger(profile.maxFramesPerWaypoint) || profile.maxFramesPerWaypoint < 1) throw new Error('profile 경로 설정이 범위를 벗어났습니다.');
  if (!profile.expected || typeof profile.expected.mode !== 'string' || !Array.isArray(profile.expected.hidden)) {
    throw new Error('profile.expected.mode와 profile.expected.hidden이 필요합니다.');
  }
  const budget = profile.comparisonBudget;
  if (!budget || !Number.isFinite(budget.latencyRegressionRatio) || budget.latencyRegressionRatio < 1 ||
      !Number.isFinite(budget.latencyToleranceMs) || budget.latencyToleranceMs < 0 ||
      !Number.isFinite(budget.memoryRegressionRatio) || budget.memoryRegressionRatio < 1 ||
      !Number.isFinite(budget.memoryToleranceMiB) || budget.memoryToleranceMiB < 0) {
    throw new Error('profile.comparisonBudget의 회귀 비율과 허용 오차를 확인하세요.');
  }
}

function loadProject(projectPath, profile) {
  const { value: project, bytes } = readJson(projectPath, '프로젝트');
  if (!project || !Array.isArray(project.levels)) throw new Error('프로젝트에 levels 배열이 없습니다.');
  const level = project.levels.find(item => item && item.id === profile.levelId);
  if (!level || !level.scene || !Array.isArray(level.scene.objects)) throw new Error(`프로젝트에서 레벨 ${profile.levelId}의 scene.objects를 찾지 못했습니다.`);
  const objectIds = new Set();
  for (const item of level.scene.objects) {
    if (!item || typeof item.id !== 'string' || objectIds.has(item.id)) throw new Error('기준 장면에 ID가 없거나 중복된 객체가 있습니다.');
    objectIds.add(item.id);
  }
  for (const id of [profile.actorId, ...profile.waypointIds]) {
    if (!objectIds.has(id)) throw new Error(`기준 장면에 profile 객체 ${id}가 없습니다.`);
  }
  return { project, level, bytes };
}

function poseFor(snapshot, actorId) {
  const pose = snapshot.poses.find(item => item.id === actorId);
  if (!pose || !Array.isArray(pose.p) || pose.p.length < 3 || !pose.p.slice(0, 3).every(Number.isFinite)) {
    throw new Error(`시뮬레이션에서 유효한 ${actorId} 위치를 얻지 못했습니다.`);
  }
  return pose;
}

function keysToward(dx, dz, profile) {
  const right = dx * Math.cos(profile.cameraYawRadians) - dz * Math.sin(profile.cameraYawRadians);
  const forward = -dx * Math.sin(profile.cameraYawRadians) - dz * Math.cos(profile.cameraYawRadians);
  return [
    right > profile.inputThreshold && 'KeyD',
    right < -profile.inputThreshold && 'KeyA',
    forward > profile.inputThreshold && 'KeyW',
    forward < -profile.inputThreshold && 'KeyS'
  ].filter(Boolean);
}

function walkToWaypoint(simulation, actorId, target, profile, sampleRss, onFrame) {
  if (!Number.isFinite(target.x) || !Number.isFinite(target.z)) throw new Error(`경유 객체 ${target.id}에 유효한 x/z 좌표가 없습니다.`);
  for (let frame = 0; frame <= profile.maxFramesPerWaypoint; frame++) {
    const snapshot = simulation.snapshot();
    const pose = poseFor(snapshot, actorId);
    if (Math.hypot(target.x - pose.p[0], target.z - pose.p[2]) <= profile.arrivalRadius || snapshot.status.mode === profile.expected.mode) {
      return;
    }
    if (frame === profile.maxFramesPerWaypoint) break;
    simulation.input({ keys: keysToward(target.x - pose.p[0], target.z - pose.p[2], profile), jump: 0, paused: false });
    simulation.advance(profile.fixedStepSeconds);
    onFrame();
    if (frame % 12 === 0) sampleRss();
  }
  throw new Error(`경유 객체 ${target.id}에 ${profile.maxFramesPerWaypoint} frame 안에 도착하지 못했습니다.`);
}

function runOnce(scene, profile) {
  const rssStart = process.memoryUsage().rss;
  let sampledPeakRss = rssStart;
  const sampleRss = () => { sampledPeakRss = Math.max(sampledPeakRss, process.memoryUsage().rss); };
  let simulation;
  let simulationInitializationMs = null;
  let routeStart = null;
  let frameCount = 0;
  let stage = 'simulation_initialization';
  const createStart = performance.now();
  try {
    simulation = loadRuntime().create(scene);
    simulationInitializationMs = performance.now() - createStart;
    stage = 'scripted_route';
    routeStart = performance.now();
    for (const waypointId of profile.waypointIds) {
      const target = scene.objects.find(item => item.id === waypointId);
      walkToWaypoint(simulation, profile.actorId, target, profile, sampleRss, () => { frameCount++; });
      sampleRss();
    }
    const routeMs = performance.now() - routeStart;
    stage = 'completion_check';
    const final = simulation.snapshot();
    const missingHidden = profile.expected.hidden.filter(id => !final.hidden.includes(id));
    const completed = final.status.mode === profile.expected.mode && missingHidden.length === 0;
    sampleRss();
    return {
      simulationInitializationMs: round(simulationInitializationMs),
      routeMs: round(routeMs),
      totalMs: round(simulationInitializationMs + routeMs),
      simulationFrames: frameCount,
      simulatedSeconds: round(frameCount * profile.fixedStepSeconds),
      framesPerSecond: routeMs > 0 ? round(frameCount * 1000 / routeMs) : null,
      sampledPeakRssMiB: round(sampledPeakRss / 1024 / 1024),
      rssStartMiB: round(rssStart / 1024 / 1024),
      completed,
      errorCount: completed ? 0 : 1,
      errorCode: completed ? null : 'expected_state_not_reached',
    };
  } catch (error) {
    sampleRss();
    return {
      simulationInitializationMs: simulationInitializationMs === null ? round(performance.now() - createStart) : round(simulationInitializationMs),
      routeMs: routeStart === null ? null : round(performance.now() - routeStart),
      totalMs: round(performance.now() - createStart),
      simulationFrames: frameCount,
      simulatedSeconds: round(frameCount * profile.fixedStepSeconds),
      framesPerSecond: null,
      sampledPeakRssMiB: round(sampledPeakRss / 1024 / 1024),
      rssStartMiB: round(rssStart / 1024 / 1024),
      completed: false,
      errorCount: 1,
      errorCode: `${stage}_failed`,
    };
  } finally {
    simulation?.dispose();
  }
}

function round(value, digits = 3) {
  if (!Number.isFinite(value)) return null;
  const factor = 10 ** digits;
  return Math.round(value * factor) / factor;
}

function percentile(values, fraction) {
  const sorted = values.filter(Number.isFinite).slice().sort((a, b) => a - b);
  if (!sorted.length) return null;
  const rank = (sorted.length - 1) * fraction;
  const lower = Math.floor(rank);
  const upper = Math.ceil(rank);
  return sorted[lower] + (sorted[upper] - sorted[lower]) * (rank - lower);
}

function statistics(runs, field) {
  const values = runs.map(run => run[field]).filter(Number.isFinite);
  return {
    min: round(values.length ? Math.min(...values) : null),
    median: round(percentile(values, 0.5)),
    p95: round(percentile(values, 0.95)),
    max: round(values.length ? Math.max(...values) : null)
  };
}

function machineDetails() {
  const cpus = os.cpus();
  const first = cpus[0];
  const hardware = {
    platform: process.platform,
    arch: process.arch,
    cpuModel: first?.model || 'unknown',
    logicalCpuCount: cpus.length,
    memoryGiB: round(os.totalmem() / 1024 ** 3, 1),
    nodeMajor: Number(process.versions.node.split('.')[0])
  };
  return {
    ...hardware,
    osRelease: os.release(),
    nodeVersion: process.version,
    hardwareSignature: sha256(Buffer.from(JSON.stringify(hardware)))
  };
}

function sourceRevision() {
  try {
    const revision = execFileSync('git', ['rev-parse', 'HEAD'], { cwd: REPO_ROOT, encoding: 'utf8', stdio: ['ignore', 'pipe', 'ignore'] }).trim();
    const dirty = Boolean(execFileSync('git', ['status', '--porcelain'], { cwd: REPO_ROOT, encoding: 'utf8', stdio: ['ignore', 'pipe', 'ignore'] }).trim());
    return { revision, dirty };
  } catch {
    return { revision: null, dirty: null };
  }
}

function compareReports(report, baseline, profile) {
  if (!baseline || baseline.schemaVersion !== 1 || !baseline.statistics || !baseline.environment || !baseline.project || !baseline.profile || !baseline.source) throw new Error('기준 보고서 형식이 올바르지 않습니다.');
  if (report.environment.hardwareSignature !== baseline.environment.hardwareSignature) throw new Error('하드웨어 서명이 달라 기준 비교를 건너뜁니다. 같은 하드웨어·Node 주 버전에서 기준을 다시 측정하세요.');
  if (report.project.sha256 !== baseline.project?.sha256) throw new Error('프로젝트 SHA-256이 달라 기준 비교를 건너뜁니다.');
  if (report.profile.sha256 !== baseline.profile?.sha256) throw new Error('경로 프로필 SHA-256이 달라 기준 비교를 건너뜁니다.');
  if (baseline.statistics.taskSuccessRate !== 1) throw new Error('완주하지 못한 기준 보고서는 회귀 비교에 사용할 수 없습니다.');
  for (const field of ['simulationInitializationMs', 'routeMs', 'sampledPeakRssMiB']) {
    if (!Number.isFinite(baseline.statistics[field]?.p95) || !Number.isFinite(report.statistics[field]?.p95)) throw new Error(`기준 또는 현재 보고서에 ${field} p95가 없습니다.`);
  }
  const ratio = profile.comparisonBudget.latencyRegressionRatio;
  const latencyToleranceMs = profile.comparisonBudget.latencyToleranceMs;
  const memoryRatio = profile.comparisonBudget.memoryRegressionRatio;
  const memoryToleranceMiB = profile.comparisonBudget.memoryToleranceMiB;
  const limits = {
    simulationInitializationP95Ms: round((baseline.statistics.simulationInitializationMs.p95 || 0) * ratio + latencyToleranceMs),
    routeP95Ms: round((baseline.statistics.routeMs.p95 || 0) * ratio + latencyToleranceMs),
    sampledPeakRssP95MiB: round((baseline.statistics.sampledPeakRssMiB.p95 || 0) * memoryRatio + memoryToleranceMiB)
  };
  const actual = {
    simulationInitializationP95Ms: report.statistics.simulationInitializationMs.p95,
    routeP95Ms: report.statistics.routeMs.p95,
    sampledPeakRssP95MiB: report.statistics.sampledPeakRssMiB.p95
  };
  const checks = Object.fromEntries(Object.keys(limits).map(key => [key, {
    limit: limits[key],
    actual: actual[key],
    passed: Number.isFinite(actual[key]) && actual[key] <= limits[key]
  }]));
  return { baselineRevision: baseline.source.revision, policy: { latencyRegressionRatio: ratio, latencyToleranceMs, memoryRegressionRatio: memoryRatio, memoryToleranceMiB }, limits, checks, passed: Object.values(checks).every(check => check.passed) };
}

function createReport({ projectData, profile, profileBytes, measuredRuns, warmups }) {
  const completed = measuredRuns.filter(run => run.completed).length;
  const report = {
    schemaVersion: 1,
    generatedAt: new Date().toISOString(),
    source: sourceRevision(),
    project: {
      sha256: sha256(projectData.bytes),
      objectCount: projectData.level.scene.objects.length
    },
    profile: {
      sha256: sha256(profileBytes),
      fixedStepSeconds: profile.fixedStepSeconds,
      warmups,
      measuredRuns: measuredRuns.length
    },
    environment: machineDetails(),
    statistics: {
      taskSuccessRate: round(completed / measuredRuns.length, 4),
      completedRuns: completed,
      failedRuns: measuredRuns.length - completed,
      errorCount: measuredRuns.reduce((sum, run) => sum + run.errorCount, 0),
      simulationInitializationMs: statistics(measuredRuns, 'simulationInitializationMs'),
      routeMs: statistics(measuredRuns, 'routeMs'),
      totalMs: statistics(measuredRuns, 'totalMs'),
      framesPerSecond: statistics(measuredRuns, 'framesPerSecond'),
      simulationFrames: statistics(measuredRuns, 'simulationFrames'),
      sampledPeakRssMiB: statistics(measuredRuns, 'sampledPeakRssMiB')
    },
    runs: measuredRuns
  };
  return report;
}

function runBenchmark({ projectPath = DEFAULT_PROJECT, profilePath = DEFAULT_PROFILE, runs = MIN_COMPARABLE_RUNS, warmups = 3, baselinePath = null }) {
  if (!Number.isInteger(runs) || runs < 1 || runs > MAX_RUNS) throw new Error(`--runs는 1-${MAX_RUNS} 사이의 정수여야 합니다.`);
  if (baselinePath && runs < MIN_COMPARABLE_RUNS) throw new Error(`p95 기준 비교에는 최소 ${MIN_COMPARABLE_RUNS}회 측정이 필요합니다.`);
  if (!Number.isInteger(warmups) || warmups < 0 || warmups > MAX_RUNS) throw new Error(`--warmups는 0-${MAX_RUNS} 사이의 정수여야 합니다.`);
  projectPath = path.resolve(projectPath);
  profilePath = path.resolve(profilePath);
  const { value: profile, bytes: profileBytes } = readJson(profilePath, '벤치마크 프로필');
  validateProfile(profile);
  const projectData = loadProject(projectPath, profile);
  loadRuntime();
  for (let index = 0; index < warmups; index++) {
    const result = runOnce(projectData.level.scene, profile);
    if (!result.completed) throw new Error(`워밍업 ${index + 1}회차 실패 (${result.errorCode}).`);
  }
  const measuredRuns = [];
  for (let index = 0; index < runs; index++) measuredRuns.push(runOnce(projectData.level.scene, profile));
  const report = createReport({ projectData, profile, profileBytes, measuredRuns, warmups });
  if (baselinePath) {
    const { value: baseline } = readJson(path.resolve(baselinePath), '기준 보고서');
    report.comparison = compareReports(report, baseline, profile);
  } else {
    report.comparison = null;
  }
  return report;
}

function validateSession(session, lineNumber = null) {
  const prefix = lineNumber === null ? '세션' : `${lineNumber}번째 세션`;
  if (!session || session.schemaVersion !== 1) throw new Error(`${prefix}: schemaVersion은 1이어야 합니다.`);
  if (typeof session.scenarioId !== 'string' || !session.scenarioId.trim()) throw new Error(`${prefix}: scenarioId가 필요합니다.`);
  if (session.scenarioId.length > 80 || /[\r\n\u0000-\u001f]/.test(session.scenarioId)) throw new Error(`${prefix}: scenarioId는 80자 이내여야 합니다.`);
  if (typeof session.participantCode !== 'string' || !/^[a-zA-Z0-9_-]{1,32}$/.test(session.participantCode)) throw new Error(`${prefix}: 가명 participantCode는 영문·숫자·_·- 1-32자여야 합니다.`);
  if (typeof session.deviceLabel !== 'string' || !session.deviceLabel.trim() || session.deviceLabel.length > 80 || /[\r\n\u0000-\u001f]/.test(session.deviceLabel)) throw new Error(`${prefix}: deviceLabel은 1-80자의 일반 라벨이어야 합니다.`);
  if (session.buildId !== undefined && (typeof session.buildId !== 'string' || session.buildId.length > 80 || /[\r\n\u0000-\u001f]/.test(session.buildId))) throw new Error(`${prefix}: buildId는 80자 이내의 문자열이어야 합니다.`);
  if (typeof session.completed !== 'boolean') throw new Error(`${prefix}: completed는 true/false여야 합니다.`);
  if (typeof session.helpUsed !== 'boolean') throw new Error(`${prefix}: helpUsed는 true/false여야 합니다.`);
  for (const field of ['elapsedSeconds', 'manualEdits', 'errorCount']) {
    if (!Number.isFinite(session[field]) || session[field] < 0) throw new Error(`${prefix}: ${field}는 0 이상의 숫자여야 합니다.`);
  }
  if (!Number.isInteger(session.manualEdits) || !Number.isInteger(session.errorCount)) throw new Error(`${prefix}: manualEdits와 errorCount는 정수여야 합니다.`);
  const task = loadCreatorTask();
  if (session.scenarioId === task.id && session.elapsedSeconds > task.timeLimitSeconds) {
    throw new Error(`${prefix}: ${task.id}는 제한 시간 ${task.timeLimitSeconds}초를 넘길 수 없습니다. 시간 초과 실패는 ${task.timeLimitSeconds}초로 기록하세요.`);
  }
  return session;
}

function median(values) {
  const sorted = values.slice().sort((a, b) => a - b);
  if (!sorted.length) return null;
  const mid = Math.floor(sorted.length / 2);
  return round(sorted.length % 2 ? sorted[mid] : (sorted[mid - 1] + sorted[mid]) / 2);
}

function summarizeSessions(sessions) {
  if (!Array.isArray(sessions)) throw new Error('세션 목록은 배열이어야 합니다.');
  const groups = new Map();
  for (const session of sessions) {
    validateSession(session);
    const key = JSON.stringify([session.scenarioId, session.deviceLabel, session.buildId || 'unspecified']);
    if (!groups.has(key)) groups.set(key, []);
    groups.get(key).push(session);
  }
  return {
    schemaVersion: 1,
    sessionCount: sessions.length,
    groups: [...groups.values()].map(group => {
      const completed = group.filter(session => session.completed).length;
      return {
        scenarioId: group[0].scenarioId,
        deviceLabel: group[0].deviceLabel,
        buildId: group[0].buildId || null,
        sampleSize: group.length,
        completedCount: completed,
        successRate: round(completed / group.length, 4),
        helpFreeCompletedCount: group.filter(session => session.completed && !session.helpUsed).length,
        helpFreeSuccessRate: round(group.filter(session => session.completed && !session.helpUsed).length / group.length, 4),
        medianElapsedSeconds: median(group.map(session => session.elapsedSeconds)),
        medianCompletionSeconds: median(group.filter(session => session.completed).map(session => session.elapsedSeconds)),
        medianManualEdits: median(group.map(session => session.manualEdits)),
        medianErrorCount: median(group.map(session => session.errorCount))
      };
    })
  };
}

function readSessionFile(filePath) {
  const text = fs.readFileSync(filePath, 'utf8');
  return text.split(/\r?\n/).flatMap((line, index) => {
    if (!line.trim()) return [];
    let value;
    try { value = JSON.parse(line); } catch (error) { throw new Error(`${index + 1}번째 줄 JSON이 올바르지 않습니다: ${error.message}`); }
    return [validateSession(value, index + 1)];
  });
}

function parseArgs(args) {
  const options = {};
  for (let i = 0; i < args.length; i++) {
    const name = args[i];
    if (!name.startsWith('--')) throw new Error(`알 수 없는 인자: ${name}`);
    if (i + 1 >= args.length || args[i + 1].startsWith('--')) throw new Error(`${name} 값이 필요합니다.`);
    options[name.slice(2)] = args[++i];
  }
  return options;
}

function writeOutput(value, outputPath) {
  const text = `${JSON.stringify(value, null, 2)}\n`;
  if (!outputPath || outputPath === '-') {
    stdout.write(text);
    return;
  }
  const resolved = path.resolve(outputPath);
  fs.mkdirSync(path.dirname(resolved), { recursive: true });
  fs.writeFileSync(resolved, text);
  stdout.write(`기록: ${resolved}\n`);
}

async function captureSession(outputPath) {
  outputPath ||= DEFAULT_SESSION_OUTPUT;
  const rl = createInterface({ input: stdin, output: stdout });
  const ask = async (label, fallback = '') => (await rl.question(`${label}${fallback ? ` (${fallback})` : ''}: `)).trim() || fallback;
  const askYesNo = async (label) => {
    const answer = await ask(label, 'no');
    if (!/^(y(es)?|n(o)?)$/i.test(answer)) throw new Error('y 또는 n으로 입력하세요.');
    return /^y(es)?$/i.test(answer);
  };
  try {
    const session = {
      schemaVersion: 1,
      recordedAt: new Date().toISOString(),
      scenarioId: await ask('제작 과업 ID', 'qa04-place-crystal-z-v1'),
      participantCode: await ask('참가자 가명 코드 (이름 금지)'),
      deviceLabel: await ask('기기·OS 라벨 (기기 일련번호 금지)'),
      buildId: await ask('빌드 또는 커밋 ID', 'unspecified'),
      completed: await askYesNo('채점 기준과 저장 후 재열기를 통과했습니까? [y/N]'),
      helpUsed: await askYesNo('외부 사람의 도움이나 JSON 직접 편집을 사용했습니까? [y/N]'),
      elapsedSeconds: Number(await ask('과업 시간 (초)')),
      manualEdits: Number(await ask('완수 전 수동 수정 횟수')),
      errorCount: Number(await ask('오류·막힘 횟수'))
    };
    validateSession(session);
    const resolved = path.resolve(outputPath);
    fs.mkdirSync(path.dirname(resolved), { recursive: true });
    fs.appendFileSync(resolved, `${JSON.stringify(session)}\n`);
    stdout.write(`익명 세션 기록 추가: ${resolved}\n`);
  } finally {
    rl.close();
  }
}

function verifyCreatorOutput(projectPath) {
  if (!projectPath) throw new Error('verify-creator-output에는 --project 결과.vibereal 경로가 필요합니다.');
  const { value: task, bytes: taskBytes } = readJson(CREATOR_TASK, '제작 과업');
  const taskInstructionsBytes = fs.readFileSync(path.join(REPO_ROOT, 'docs/QA04-CREATOR-TASK.ko.md'));
  const { value: rawStarter, bytes: starterBytes } = readProjectDocument(path.resolve(REPO_ROOT, task.starterProject), '기준 프로젝트');
  if (sha256(starterBytes) !== task.starterProjectSha256) throw new Error('QA-04 제작 과업의 기준 프로젝트 해시가 달라졌습니다. 작업 카드와 기준을 함께 갱신하세요.');
  const starter = canonicalizeBrowserSavedProject(rawStarter, task.levelId);
  const { value: submitted, bytes: submittedBytes } = readProjectDocument(path.resolve(projectPath), '제출 프로젝트');
  const baselineLevel = starter.levels?.find(level => level.id === task.levelId);
  const submittedLevel = submitted.levels?.find(level => level.id === task.levelId);
  if (!baselineLevel?.scene?.objects || !submittedLevel?.scene?.objects) throw new Error(`레벨 ${task.levelId}의 객체 목록이 없습니다.`);
  const beforeList = baselineLevel.scene.objects;
  const afterList = submittedLevel.scene.objects;
  const before = new Map(beforeList.map(object => [object.id, object]));
  const after = new Map(afterList.map(object => [object.id, object]));
  const errors = [];
  if (before.size !== beforeList.length || after.size !== afterList.length) errors.push('중복 객체 ID가 있습니다.');
  const beforeIds = [...before.keys()].sort();
  const afterIds = [...after.keys()].sort();
  if (JSON.stringify(beforeIds) !== JSON.stringify(afterIds)) errors.push('객체 ID 목록이 기준 프로젝트와 다릅니다.');
  const target = after.get(task.target.objectId);
  if (!target) errors.push(`대상 객체 ${task.target.objectId}가 없습니다.`);
  if (target) {
    for (const axis of ['x', 'y', 'z']) {
      if (!Number.isFinite(target[axis]) || Math.abs(target[axis] - task.target.position[axis]) > task.tolerance) {
        errors.push(`${task.target.objectId}.${axis}는 ${task.target.position[axis]}이어야 합니다.`);
      }
    }
    const expectedTarget = structuredClone(before.get(task.target.objectId));
    for (const axis of ['x', 'y', 'z']) expectedTarget[axis] = target[axis];
    if (stableJson(expectedTarget) !== stableJson(target)) errors.push(`${task.target.objectId}의 위치 외 속성이 기준 프로젝트와 다릅니다.`);
  }
  const expectedProject = structuredClone(starter);
  const expectedLevel = expectedProject.levels.find(level => level.id === task.levelId);
  const expectedTarget = expectedLevel.scene.objects.find(object => object.id === task.target.objectId);
  if (target && expectedTarget) for (const axis of ['x', 'y', 'z']) expectedTarget[axis] = target[axis];
  if (stableJson(expectedProject) !== stableJson(submitted)) errors.push('목표 위치 외의 레벨·객체·에셋·프로젝트 데이터가 기준과 다릅니다.');
  return {
    schemaVersion: 1,
    scenarioId: task.id,
    taskConfigSha256: sha256(taskBytes),
    taskInstructionsSha256: sha256(taskInstructionsBytes),
    starterProjectSha256: sha256(starterBytes),
    submittedProjectSha256: sha256(submittedBytes),
    passed: errors.length === 0,
    errors
  };
}

function stableJson(value) {
  if (Array.isArray(value)) return `[${value.map(stableJson).join(',')}]`;
  if (value && typeof value === 'object') return `{${Object.keys(value).sort().map(key => `${JSON.stringify(key)}:${stableJson(value[key])}`).join(',')}}`;
  return JSON.stringify(value);
}

function usage() {
  return [
    'QA-04 로컬 벤치마크 및 제작 과업 평가',
    '  npm run qa04:benchmark -- [--project FILE] [--profile FILE] [--runs N] [--warmups N] [--output FILE] [--compare BASELINE.json]',
    '  npm run qa04:verify-creator-output -- --project submitted.vibereal',
    '  npm run qa04:capture-session -- [--output build/verification/qa04-benchmark/sessions.jsonl]',
    '  npm run qa04:summarize-sessions -- --input sessions.jsonl [--output summary.json]'
  ].join('\n');
}

async function main(argv = process.argv.slice(2)) {
  const [command, ...args] = argv;
  if (!command || command === '--help' || command === 'help') {
    stdout.write(`${usage()}\n`);
    return;
  }
  const options = parseArgs(args);
  if (command === 'benchmark') {
    const runs = options.runs === undefined ? MIN_COMPARABLE_RUNS : Number(options.runs);
    if (!Number.isInteger(runs) || runs < MIN_COMPARABLE_RUNS || runs > MAX_RUNS) throw new Error(`p95 기준을 위해 --runs는 최소 ${MIN_COMPARABLE_RUNS}, 최대 ${MAX_RUNS}여야 합니다.`);
    const report = runBenchmark({
      projectPath: options.project || DEFAULT_PROJECT,
      profilePath: options.profile || DEFAULT_PROFILE,
      runs,
      warmups: options.warmups === undefined ? 3 : Number(options.warmups),
      baselinePath: options.compare || null
    });
    writeOutput(report, options.output);
    if (report.statistics.taskSuccessRate !== 1 || report.comparison?.passed === false) process.exitCode = 1;
    return;
  }
  if (command === 'verify-creator-output') {
    const report = verifyCreatorOutput(options.project);
    writeOutput(report, options.output);
    if (!report.passed) process.exitCode = 1;
    return;
  }
  if (command === 'capture-session') return captureSession(options.output || DEFAULT_SESSION_OUTPUT);
  if (command === 'summarize-sessions') {
    if (!options.input) throw new Error('summarize-sessions에는 --input sessions.jsonl 경로가 필요합니다.');
    const summary = summarizeSessions(readSessionFile(path.resolve(options.input)));
    writeOutput(summary, options.output);
    return;
  }
  throw new Error(`알 수 없는 명령: ${command}\n${usage()}`);
}

if (require.main === module) {
  main().catch(error => {
    console.error(`QA-04 실패: ${error.message}`);
    process.exitCode = 1;
  });
}

module.exports = { canonicalizeBrowserSavedProject, compareReports, defaultSessionOutput: () => DEFAULT_SESSION_OUTPUT, loadProject, readProjectDocument, runBenchmark, summarizeSessions, validateProfile, validateSession, verifyCreatorOutput };
