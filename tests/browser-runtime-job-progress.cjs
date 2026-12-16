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
  let page;
  try {
    page = await browser.newPage({viewport:{width:1440,height:900}});
    const abortedJobIDs = new Set(), abortWaiters = new Map();
    const waitForJobAbort = id => {
      if (abortedJobIDs.has(id)) return Promise.resolve();
      return new Promise(resolve => abortWaiters.set(id,resolve));
    };
    await page.exposeFunction('__notifyJobAbort',id => {
      abortedJobIDs.add(id);
      abortWaiters.get(id)?.();
    });
    await page.addInitScript(() => {
      const originalFetch = window.fetch.bind(window);
      window.fetch = (input,init={}) => {
        if (String(input).includes('/api/runtime/job') && init.method === 'POST') {
          const id=init.headers?.['X-Vibe-Job-ID'] || '';
          init.signal?.addEventListener('abort',() => window.__notifyJobAbort(id),{once:true});
        }
        return originalFetch(input,init);
      };
    });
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
    let exportPollDuringBody = false;
    let queuedShown, runningShown, objProgressShown, queuedShownResolve, runningShownResolve, objProgressShownResolve;
    const resetProgress = () => {
      queuedShown = new Promise(resolve => { queuedShownResolve = resolve; });
      runningShown = new Promise(resolve => { runningShownResolve = resolve; });
      objProgressShown = new Promise(resolve => { objProgressShownResolve = resolve; });
    };
    resetProgress();
    await page.route('**/api/runtime/job/status?id=*', async route => {
      const id = new URL(route.request().url()).searchParams.get('id');
      const count = statusCounts.get(id) || 0;
      statusCounts.set(id,count+1);
      const objStages = [
        {stage:'parse',completed:64,total:128},
        {stage:'normalize',completed:64,total:128},
        {stage:'mesh',completed:64,total:192},
      ];
      const status = count === 0
        ? {phase:'queued',position:1,active:1,capacity:1,queued:1}
        : {phase:'running',active:1,capacity:1,queued:0,...(operation.startsWith('obj') ? {progress:objStages[Math.min(count-1,objStages.length-1)]} : {})};
      const expectedText = operation.startsWith('obj')
        ? ({parse:'OBJ 행 읽기',normalize:'정점 크기 정규화',mesh:'메시 삼각분할'})[status.progress?.stage]
        : '';
      await route.fulfill({status:200,contentType:'application/json',body:JSON.stringify(status)});
      try {
        await page.waitForFunction(({kind,phase,expectedText}) => {
          const target = kind === 'plan' || kind === 'remote-plan'
            ? document.querySelector('#chat-log .message.assistant:last-child .message-body')
            : kind.startsWith('obj') ? document.querySelector('#obj-import-status')
            : kind === 'export' ? document.querySelector('#export-status') : document.querySelector('#toast');
          const text = target?.textContent || '';
          if (phase === 'queued') return kind === 'remote-plan' ? text.includes('AI 작업 대기 중')
            : kind === 'export' ? text.includes('내보내기 작업 대기 중') : text.includes('엔진 작업 대기 중');
          if (kind === 'remote-plan') return text.includes('AI 제공자에게 변경안을 요청하고 있습니다');
          if (kind === 'export') return text.includes('게임 HTML을 준비하고 있습니다');
          return kind === 'plan' ? text.includes('엔진 실행 1/1') : text.includes(expectedText);
        },{kind:operation,phase:status.phase,expectedText},{timeout:5000});
      } catch (error) {
        throw new Error(`${operation} ${status.phase} status did not reach the UI: ${error.message}`);
      }
      if (operation === 'export' && count > 0) {
        const bodyFinished = await page.evaluate(() => window.__exportBodyFinished);
        if (!bodyFinished) exportPollDuringBody = true;
      }
      if (status.phase === 'queued') {
        queuedShownResolve();
      } else {
        runningShownResolve();
        if (operation === 'obj' && count >= 3) objProgressShownResolve();
      }
    });
    await page.route('**/api/runtime/job', async route => {
      const request = route.request();
      requestIDs.push(request.headers()['x-vibe-job-id'] || '');
      const input = request.postDataJSON();
      const startedAs = operation;
      const queued = queuedShown, running = runningShown, objProgress = objProgressShown;
      if (startedAs === 'obj-cancel') {
        await Promise.all([queued,running]);
        await waitForJobAbort(requestIDs.at(-1));
        try { await route.abort(); } catch { /* The page has already aborted the request. */ }
        return;
      }
      const result = input.kind === 'plan'
        ? plan(input.prompt,input.scene,input.selection)
        : {name:input.name,vertices:[0,0,0,1,0,0,0,1,0],indices:[0,1,2]};
      await Promise.all(startedAs === 'obj' ? [queued,running,objProgress] : [queued,running]);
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

    operation = 'obj-cancel';
    resetProgress();
    await page.locator('.object-row[data-id="crystal-1"]').click();
    await page.getByRole('button',{name:'모델 가져오기'}).click();
    await page.locator('#model-file').setInputFiles({name:'cancel.obj',mimeType:'text/plain',buffer:Buffer.from('v 0 0 0\nv 1 0 0\nv 0 1 0\nf 1 2 3')});
    await runningShown;
    await page.locator('#obj-import-cancel').waitFor({state:'visible'});
    assert.match(requestIDs[1], /^[A-Za-z0-9_-]{1,64}$/);

    operation = 'export';
    resetProgress();
    await page.evaluate(() => {
      const originalFetch = window.fetch.bind(window);
      window.__exportBodyFinished = false;
      window.__exportAborted = false;
      window.__exportJobIDs = [];
      window.__finishExportBody = null;
      window.fetch = (input,init={}) => {
        if (input === '/api/export') {
          const run = window.__exportJobIDs.length;
          const id = init.headers?.['X-Vibe-Job-ID'] || '';
          window.__exportJobIDs.push(id);
          if (run === 0) {
            return Promise.resolve(new Response(new ReadableStream({
              start(controller) {
                controller.enqueue(new TextEncoder().encode('<!doctype html><title>cancel fixture</title>'));
                init.signal?.addEventListener('abort',() => {
                  window.__exportAborted = true;
                  try { controller.error(new DOMException('Aborted','AbortError')); } catch { /* The body reader may already be canceled. */ }
                },{once:true});
              }
            }),{status:200,headers:{'Content-Type':'text/html; charset=utf-8'}}));
          }
          return Promise.resolve(new Response(new ReadableStream({
            start(controller) {
              controller.enqueue(new TextEncoder().encode('<!doctype html><title>fixture game</title>'));
              window.__finishExportBody = () => {
                window.__exportBodyFinished = true;
                controller.close();
              };
            }
          }),{status:200,headers:{'Content-Type':'text/html; charset=utf-8'}}));
        }
        return originalFetch(input,init);
      };
    });
    await page.locator('#export').click();
    await page.waitForFunction(() => window.__exportJobIDs?.length === 1 && document.querySelector('#export-status-message').textContent.includes('게임 HTML을 준비하고 있습니다'));
    const exportID = await page.evaluate(() => window.__exportJobIDs[0]);
    assert.match(exportID, /^[A-Za-z0-9_-]{1,64}$/);
    assert.equal(await page.locator('#export-cancel').isVisible(),true,'HTML export exposes a cancel action while its response body is pending');
    await Promise.all([queuedShown,runningShown]);
    const unexpectedDownload = page.waitForEvent('download',{timeout:800}).then(() => true).catch(() => false);
    await page.locator('#export-cancel').click();
    await page.waitForFunction(() => window.__exportAborted);
    await page.locator('#export-status').waitFor({state:'hidden'});
    assert.equal(await unexpectedDownload,false,'canceling HTML export does not download a partial file');
    await page.waitForFunction(() => !document.querySelector('#export').disabled);
    assert.match(await page.locator('#toast').textContent(),/HTML 내보내기를 취소했습니다/);

    resetProgress();
    const downloadEvent = page.waitForEvent('download');
    await page.locator('#export').click();
    await page.waitForFunction(() => window.__exportJobIDs?.length === 2 && document.querySelector('#export-status-message').textContent.includes('게임 HTML을 준비하고 있습니다'));
    const retryExportID = await page.evaluate(() => window.__exportJobIDs[1]);
    assert.match(retryExportID, /^[A-Za-z0-9_-]{1,64}$/);
    assert.equal(await page.locator('#obj-import-cancel').isVisible(),true,'the OBJ cancel action remains available while export status is shown');
    const bannerBounds = await page.evaluate(() => ['#obj-import-status','#export-status'].map(selector => {
      const rect = document.querySelector(selector).getBoundingClientRect();
      return {top:rect.top,bottom:rect.bottom};
    }));
    assert(bannerBounds[0].bottom <= bannerBounds[1].top || bannerBounds[1].bottom <= bannerBounds[0].top,'concurrent OBJ and export banners do not overlap');
    const cancelMessage = await page.evaluate(() => {
      document.querySelector('#obj-import-cancel').click();
      return document.querySelector('#obj-import-status-message').textContent;
    });
    assert.equal(cancelMessage,'모델 가져오기를 취소하는 중…');
    await waitForJobAbort(requestIDs[1]);
    await page.locator('#obj-import-status').waitFor({state:'hidden'});
    await page.waitForTimeout(500);
    assert.equal(await page.evaluate(() => window.__exportBodyFinished),false,'export body download remains active during OBJ cancellation');
    assert((statusCounts.get(retryExportID)||0)>=2,'HTML export continues status polling while the response body is downloading');
    assert(exportPollDuringBody,'the test observed an export poll during the response body download');
    await page.evaluate(() => window.__finishExportBody?.());
    const download = await downloadEvent;
    assert.match(download.suggestedFilename(), /.html$/);
    await page.waitForFunction(() => document.querySelector('#toast').textContent.includes('내보낸 HTML 파일을 열면 게임을 플레이할 수 있습니다.'));

    operation = 'obj';
    resetProgress();
    await page.locator('.object-row[data-id="crystal-1"]').click();
    await page.getByRole('button',{name:'모델 가져오기'}).click();
    await page.locator('#model-file').setInputFiles({name:'progress.obj',mimeType:'text/plain',buffer:Buffer.from('v 0 0 0\nv 1 0 0\nv 0 1 0\nf 1 2 3')});
    await page.waitForFunction(() => document.querySelector('#toast').textContent.includes('모델 외형을 교체했습니다.'));
    assert.match(await page.locator('#toast').textContent(), /모델 외형을 교체했습니다/);
    assert((statusCounts.get(requestIDs[2])||0)>=3,'OBJ import reports multiple worker stages before returning the mesh');
    assert.match(requestIDs[2], /^[A-Za-z0-9_-]{1,64}$/);
    await page.route('**/api/settings', async route => {
      if (route.request().method() !== 'PUT') return route.fallback();
      await route.fulfill({status:200,contentType:'application/json',body:JSON.stringify({
        provider:'openai',model:'fixture',endpoint:'https://api.openai.com/v1',apiProtocol:'responses',
        contextScope:'current',agentMode:false,hasKey:true,profiles:{},namedProfiles:{},activeProfiles:{}
      })});
    });
    await page.route('**/api/plan', async route => {
      const request = route.request();
      requestIDs.push(request.headers()['x-vibe-job-id'] || '');
      const input = request.postDataJSON();
      await Promise.all([queuedShown, runningShown]);
      await route.fulfill({status:200,contentType:'application/json',body:JSON.stringify(plan(input.prompt,input.scene,input.selectedId))});
    });
    await page.locator('#connection-badge').click();
    await page.locator('#provider').selectOption('openai');
    await page.locator('#api-key').fill('fixture-key-not-sent');
    await page.locator('#save-settings').click();
    await page.locator('#settings-dialog').waitFor({state:'hidden'});

    operation = 'remote-plan';
    resetProgress();
    await page.locator('#prompt').fill('장면을 겨울 분위기로 바꿔 줘');
    await page.locator('#send-prompt').click();
    await page.locator('#ai-preview-dialog').waitFor({state:'visible'});
    assert.match(await page.locator('#chat-log .message.assistant').last().innerText(), /장면 변경안을 검토하고 있습니다/);
    assert.doesNotMatch(await page.locator('#chat-log .message.assistant').last().innerText(), /AI 제공자에게 변경안을 요청하고 있습니다/);
    assert.match(requestIDs[3], /^[A-Za-z0-9_-]{1,64}$/);
    await page.locator('#ai-preview-dialog button[value="apply"]').click();
    await page.waitForFunction(() => !document.querySelector('#prompt').disabled);

    assert(statusCounts.size === 6, 'local and remote plans, canceled and successful OBJ imports, and both HTML export attempts reported tracked status');
    for (const id of [requestIDs[0],requestIDs[1],exportID,retryExportID,requestIDs[2],requestIDs[3]])
      assert((statusCounts.get(id)||0)>=1,`tracked status was polled for ${id}`);
    assert.deepEqual(errors, []);
    console.log('PASS HTML export cancellation discards partial output and retries, OBJ cancellation remains available during export, and local/remote jobs report queued/running status');
  } finally {
    if (page) await page.unrouteAll({behavior:'ignoreErrors'});
    await browser.close();
  }
}

run().catch(error => { console.error(error); process.exitCode = 1; });
