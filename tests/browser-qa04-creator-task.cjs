'use strict';

const assert = require('node:assert/strict');
const fs = require('node:fs/promises');
const path = require('node:path');
const {chromium} = require('playwright');
const {verifyCreatorOutput} = require('../tools/qa04-benchmark.cjs');

const root = path.resolve(__dirname, '..');
const instanceFile = process.env.VIBEREAL_INSTANCE;
if (!instanceFile) throw new Error('Set VIBEREAL_INSTANCE to the test app instance.json.');

async function main() {
  const {url} = JSON.parse(await fs.readFile(instanceFile, 'utf8'));
  const outputDir = path.resolve(process.env.VIBEREAL_QA_OUTPUT || path.join(root, 'build/verification/qa04-browser-creator-task'));
  await fs.mkdir(outputDir, {recursive:true});
  const starterPath = path.join(root, 'examples/Generic-Collect-QA04.vibereal');
  const outputPath = path.join(outputDir, `participant-result-${process.pid}.vibereal`);
  const resultPath = path.join(outputDir, `browser-roundtrip-${process.pid}.json`);
  const browserConfig = {
    headless:true,
    args:['--no-sandbox','--use-gl=angle','--use-angle=swiftshader','--enable-unsafe-swiftshader']
  };
  if (process.env.CHROMIUM_BIN) browserConfig.executablePath = process.env.CHROMIUM_BIN;
  const browser = await chromium.launch(browserConfig);
  try {
    const context = await browser.newContext({viewport:{width:1280,height:800},acceptDownloads:true});
    const page = await context.newPage();
    const errors = [];
    page.on('pageerror', error => errors.push(error.message));
    await page.goto(url, {waitUntil:'domcontentloaded'});
    await page.locator('#stage canvas').waitFor({timeout:15000});
    await page.locator('#project-file').setInputFiles(starterPath);
    await page.waitForFunction(() => document.querySelector('#project-title')?.textContent === '범용 행동 수집', undefined, {timeout:15000});
    await page.locator('.object-row[data-id="crystal_b"]').click();
    const zPosition = page.locator('#inspector-content label.field').filter({hasText:'위치 Z'}).locator('input');
    await zPosition.fill('2');
    await zPosition.press('Tab');
    await page.waitForFunction(async () => {
      const saved = await fetch('/api/project').then(response => response.json());
      const project = saved.game;
      const target = project?.levels?.find(level => level.id === project.activeLevelId)?.scene?.objects?.find(object => object.id === 'crystal_b');
      const hero = project?.levels?.find(level => level.id === project.activeLevelId)?.scene?.objects?.find(object => object.id === 'hero');
      return target?.z === 2 && hero?.color === '#e7c269';
    }, undefined, {timeout:20000});

    const downloadPromise = page.waitForEvent('download');
    await page.locator('#project-menu-button').click();
    await page.locator('#project-menu [data-action="save"]').click();
    const download = await downloadPromise;
    assert.match(download.suggestedFilename(), /\.vibereal$/);
    await download.saveAs(outputPath);

    await page.locator('#project-file').setInputFiles(outputPath);
    await page.waitForFunction(() => document.querySelector('#project-title')?.textContent === '범용 행동 수집', undefined, {timeout:15000});
    await page.waitForFunction(async () => {
      const saved = await fetch('/api/project').then(response => response.json());
      const project = saved.game;
      const target = project?.levels?.find(level => level.id === project.activeLevelId)?.scene?.objects?.find(object => object.id === 'crystal_b');
      return target?.z === 2;
    }, undefined, {timeout:20000});
    const verification = verifyCreatorOutput(outputPath);
    assert.equal(verification.passed, true, verification.errors.join('; '));
    assert.deepEqual(errors, [], 'Browser Studio raised an exception during open/edit/save/reopen');
    const report = {
      schemaVersion:1,
      flow:'Browser Studio open portable starter, edit crystal_b Z, save .vibereal, reopen, and verify',
      starterSha256:verification.starterProjectSha256,
      submittedSha256:verification.submittedProjectSha256,
      taskConfigSha256:verification.taskConfigSha256,
      taskInstructionsSha256:verification.taskInstructionsSha256,
      savedProjectReopened:true,
      checkerPassed:true,
      errors:[]
    };
    await fs.writeFile(resultPath, `${JSON.stringify(report,null,2)}\n`);
    console.log(JSON.stringify({passed:true,report:resultPath,submittedSha256:verification.submittedProjectSha256}));
  } finally {
    await browser.close();
  }
}

main().catch(error => { console.error(error); process.exitCode = 1; });
