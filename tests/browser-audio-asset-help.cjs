'use strict';

const assert = require('node:assert/strict');
const fs = require('node:fs/promises');
const {chromium} = require('playwright');

const instanceFile = process.env.VIBEREAL_INSTANCE;
if (!instanceFile) throw new Error('Set VIBEREAL_INSTANCE to the test app instance.json.');

async function main() {
  const {url} = JSON.parse(await fs.readFile(instanceFile, 'utf8'));
  const config = {headless:true, args:['--no-sandbox','--use-gl=angle','--use-angle=swiftshader','--enable-unsafe-swiftshader']};
  const executablePath = process.env.CHROMIUM_BIN || (await fs.stat('/usr/bin/chromium').then(() => '/usr/bin/chromium').catch(() => ''));
  if (executablePath) config.executablePath = executablePath;
  const browser = await chromium.launch(config);
  try {
    const page = await browser.newPage({viewport:{width:1280,height:800}}), errors = [];
    page.on('pageerror', error => errors.push(error.message));
    await page.goto(url, {waitUntil:'domcontentloaded'});
    await page.locator('#stage canvas').waitFor({timeout:15000});
    await page.locator('#project-menu-button').click();
    await page.locator('[data-action="audio-assets"]').click();
    assert.equal(await page.locator('#audio-assets-dialog').evaluate(node => node.open), true);

    await page.locator('#audio-assets-help').click();
    const section = page.locator('#help-audio-assets');
    assert.equal(await section.isVisible(), true, 'contextual WAV help should open in the Studio help dialog');
    assert.equal(await section.evaluate(node => node === document.activeElement), true, 'contextual help should focus its section heading');
    const helpText = await section.evaluate(node => node.nextElementSibling.textContent);
    for (const phrase of ['비압축 PCM RIFF/WAVE','모노·스테레오','8~48 kHz','8·16 bit','1 ms~120초','8 MiB','32개·16 MiB','브라우저가 디코딩·재생하지 못하면','ID는 유지','먼저 해당 참조를 제거','레벨 행동과 Game UI 버튼이 참조하는 WAV만','effects 버스로 한 번 재생'])
      assert.ok(helpText.includes(phrase), `contextual help should explain ${phrase}`);

    const manualResponse = await page.request.get(new URL('/manual.html', url).toString());
    assert.equal(manualResponse.ok(), true, 'the matching manual guidance should be served');
    const manualHTML = await manualResponse.text();
    for (const phrase of ['8~48 kHz','8·16 bit','1 ms~120초','8 MiB','32개·16 MiB','미리 듣기 오류','ID를 유지'])
      assert.ok(manualHTML.includes(phrase), `manual guidance should document ${phrase}`);

    await page.locator('#help-dialog [data-close]').click();
    assert.equal(await page.evaluate(() => document.activeElement.id), 'audio-assets-help', 'closing help should restore focus to its opener');
    assert.equal(await page.locator('#audio-assets-dialog').evaluate(node => node.open), true, 'closing help should leave the audio dialog open');
    await page.locator('#audio-assets-dialog [data-close]').first().click();
    assert.equal(await page.locator('#audio-assets-dialog').evaluate(node => node.open), false);
    assert.deepEqual(errors, [], 'the browser editor raised an exception during contextual help');
    console.log('Browser WAV help passed: format and quota guidance, preview recovery, asset-ID behavior, packaging scope, manual parity, nested dialog focus, and focus restoration.');
  } finally {
    await browser.close();
  }
}

main().catch(error => { console.error(error); process.exitCode = 1; });
