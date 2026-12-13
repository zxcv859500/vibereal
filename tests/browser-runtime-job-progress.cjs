// Run against a fresh app data folder. Requires Playwright and an installed Chromium browser.
const assert = require('node:assert/strict');
const fs = require('node:fs/promises');
const {chromium} = require('playwright');
const {plan} = require('../web/commands.js');

const instanceFile = process.env.VIBEREAL_INSTANCE;
if (!instanceFile) throw new Error('Set VIBEREAL_INSTANCE to the test app instance.json.');
const config = {headless:true, args:['--use-gl=angle', '--use-angle=swiftshader', '--enable-unsafe-swiftshader']};
if (process.env.VIBEREAL_CHROME) config.executablePath = process.env.VIBEREAL_CHROME;

async function run() {
  const {url} = JSON.parse(await fs.readFile(instanceFile, 'utf8'));
  const browser = await chromium.launch(config);
  try {
    const page = await browser.newPage({viewport:{width:1440,height:900}});
    const errors = [];
    page.on('pageerror', error => errors.push(error.message));
    await page.goto(url, {waitUntil:'domcontentloaded'});
    await page.locator('#stage canvas').waitFor();
    await page.waitForFunction(() => !document.querySelector('.studio').inert);

    const scene = await page.evaluate(() => VibeEngine.starter('grove'));
    scene.name = '엔진 작업 상태 표시';
    await page.locator('#project-file').setInputFiles({name:'job-progress.vibereal.json',mimeType:'application/json',buffer:Buffer.from(JSON.stringify(scene))});
    await page.waitForFunction(() => document.querySelector('#project-title').textContent === '엔진 작업 상태 표시');

    const requestIDs = [];
    const statusCounts = new Map();
    let operation = 'plan';
    let queuedShown, runningShown, queuedShownResolve, runningShownResolve;
    const resetProgress = () => {
      queuedShown = new Promise(resolve => { queuedShownResolve = resolve; });
      runningShown = new Promise(resolve => { runningShownResolve = resolve; });
    };
    resetProgress();
    await page.route('**/api/runtime/job/status?id=*', async route => {
      const id = new URL(route.request().url()).searchParams.get('id');
      const count = statusCounts.get(id) || 0;
      statusCounts.set(id,count+1);
      const status = count === 0
        ? {phase:'queued',position:1,active:1,capacity:1,queued:1}
        : {phase:'running',active:1,capacity:1,queued:0};
      await route.fulfill({status:200,contentType:'application/json',body:JSON.stringify(status)});
      await page.waitForFunction(({kind,phase}) => {
        const target = kind === 'plan'
          ? document.querySelector('#chat-log .message.assistant:last-child .message-body')
          : document.querySelector('#toast');
        const text = target?.textContent || '';
        if (phase === 'queued') return text.includes('엔진 작업 대기 중');
        return kind === 'plan' ? text.includes('엔진 실행 1/1') : /OBJ 메시를 변환하고 있습니다.*엔진 실행 1\/1/.test(text);
      },{kind:operation,phase:status.phase});
      if (status.phase === 'queued') {
        queuedShownResolve();
      } else {
        runningShownResolve();
      }
    });
    await page.route('**/api/runtime/job', async route => {
      const request = route.request();
      requestIDs.push(request.headers()['x-vibe-job-id'] || '');
      const input = request.postDataJSON();
      const result = input.kind === 'plan'
        ? plan(input.prompt,input.scene,input.selection)
        : {name:input.name,vertices:[0,0,0,1,0,0,0,1,0],indices:[0,1,2]};
      await Promise.all([queuedShown, runningShown]);
      await route.fulfill({status:200,contentType:'application/json',body:JSON.stringify(result)});
    });

    await page.locator('#prompt').fill('나무 세 그루와 바위 두 개를 추가해 줘');
    await page.locator('#send-prompt').click();
    await page.locator('#ai-preview-dialog').waitFor({state:'visible'});
    assert.match(await page.locator('#chat-log .message.assistant').last().innerText(), /장면 변경안을 검토하고 있습니다/);
    assert.doesNotMatch(await page.locator('#chat-log .message.assistant').last().innerText(), /엔진 실행 1\/1/);
    assert.match(requestIDs[0], /^[A-Za-z0-9_-]{1,64}$/);
    await page.locator('#ai-preview-dialog button[value="apply"]').click();
    await page.waitForFunction(() => !document.querySelector('#prompt').disabled);

    operation = 'obj';
    resetProgress();
    await page.locator('.object-row[data-id="crystal-1"]').click();
    await page.getByRole('button',{name:'모델 가져오기'}).click();
    await page.locator('#model-file').setInputFiles({name:'progress.obj',mimeType:'text/plain',buffer:Buffer.from('v 0 0 0\nv 1 0 0\nv 0 1 0\nf 1 2 3')});
    await page.waitForFunction(() => document.querySelector('#toast').textContent.includes('모델 외형을 교체했습니다.'));
    assert.match(await page.locator('#toast').textContent(), /모델 외형을 교체했습니다/);
    assert.match(requestIDs[1], /^[A-Za-z0-9_-]{1,64}$/);
    assert(statusCounts.size === 2 && [...statusCounts.values()].every(count => count >= 2), 'both jobs reported queued and running status');
    assert.deepEqual(errors, []);
    console.log('PASS local plan and OBJ import report queued and running engine phases before completing');
  } finally {
    await browser.close();
  }
}

run().catch(error => { console.error(error); process.exitCode = 1; });
