'use strict';
// Drives the portal like a developer would.
//   node tools/e2e.js <url | cdp:http://127.0.0.1:9222> <screenshot dir>
// The URL form runs against cmd/devserver; the cdp form attaches to HivePortal.exe.
const assert = require('assert');
const { chromium } = require('playwright');

(async () => {
  const [target, out] = process.argv.slice(2);
  const cdp = target.startsWith('cdp:');
  const browser = cdp ? await chromium.connectOverCDP(target.slice(4)) : await chromium.launch();
  const page = cdp ? browser.contexts()[0].pages()[0] : await browser.newPage({ viewport: { width: 1420, height: 860 } });
  const errors = [];
  page.on('pageerror', e => errors.push(e.message));
  page.on('console', m => { if (m.type() === 'warning' || m.type() === 'error') console.log('page:', m.text()); });
  if (!cdp) await page.goto(target);
  page.on('dialog', d => d.accept());
  const slow = +(process.env.E2E_TIMEOUT || 60000);
  process.on('unhandledRejection', () => {});
  globalThis.failShot = () => page.screenshot({ path: `${out}/failure.png` });
  const shot = name => page.screenshot({ path: `${out}/${name}.png` });
  const state = () => page.evaluate(async () => window.hive(window.HIVE_TOKEN, 'state', '{}'));
  const until = async (what, check) => {
    for (const end = Date.now() + slow; Date.now() < end; await page.waitForTimeout(500)) {
      const s = await state();
      if (check(s)) return s;
    }
    throw new Error('timed out waiting for ' + what);
  };

  await page.locator('#pad button').first().waitFor();
  await shot('1-lock');
  for (const k of '9999') await page.keyboard.press(k);
  await page.waitForTimeout(1800);
  assert(await page.locator('#app').isHidden(), 'wrong code must not unlock');
  for (const k of '1103') await page.keyboard.press(k);
  await page.locator('.hex').nth(10).waitFor();
  assert.strictEqual(await page.locator('.hex').count(), 11);
  await until('Claude connection', s => s.claude.state === 'ready');

  const name = 'E2E Game ' + Date.now().toString(36);
  await page.fill('#newname', name);
  await page.press('#newname', 'Enter');
  await page.locator('.proj', { hasText: name }).waitFor();
  await shot('2-hive');
  if (cdp) {
    await page.click('#shortcut');
    await page.locator('#toast', { hasText: 'desktop' }).waitFor();
  }

  await page.click('#mode button[data-mode=chat]');
  await page.fill('#text', 'In one sentence: which Roblox service saves player data?');
  await page.press('#text', 'Enter');
  let s = await until('chat answer', s => (s.chat || []).some(m => m.role !== 'you'));
  console.log('chat:', s.chat[s.chat.length - 1].role, '-', s.chat[s.chat.length - 1].text.slice(0, 200));
  assert.strictEqual(s.chat[s.chat.length - 1].role, 'queen');

  await page.click('#mode button[data-mode=build]');
  await page.fill('#text', process.env.E2E_BRIEF || 'A coin pickup: one gameplay script that spawns 5 coins and counts them, and a tiny HUD label showing the count. Keep it very small. Use only the gameplay and UI bees.');
  await page.click('#sendbtn');
  s = await until('plan', s => s.plan || /failed/.test(s.notice.text));
  assert(s.plan, s.notice.text);
  console.log('plan:', s.plan.tasks.map(t => `${t.bee}:w${t.wave}`).join(' '));
  await page.locator('#plancard').waitFor();
  await shot('3-plan');
  await page.click('[data-launch]');
  await until('bees flying', s => (s.runs || []).some(r => r.status === 'working'));
  await page.waitForTimeout(700);
  await shot('4-working');
  s = await until('mission', s => s.missions && s.missions.every(m => m.status === 'done' || m.status === 'stopped'));
  for (const r of s.runs) console.log(`run ${r.bee} ${r.model} ${r.status} files=${(r.files || []).map(f => f.path).join(',')} denied=${(r.denied || []).length} tokens=${r.usage.input}+${r.usage.output}`);
  console.log('report:', s.missions[0].report.slice(0, 400));
  assert(s.runs.every(r => r.status === 'done'), JSON.stringify(s.runs.map(r => r.summary)));
  assert(s.runs.some(r => (r.files || []).length), 'bees must write files');

  const written = s.runs.find(r => (r.files || []).length);
  await page.locator(`.hex[data-bee=${written.bee}]`).click({ force: true });
  await page.locator('#dlog [data-undo]').first().waitFor();
  await shot('5-bee');
  await page.click('#p-studio');
  await page.waitForTimeout(800);
  await page.locator('#dlog [data-undo]').first().click();
  await until('undo', s => s.runs.find(r => r.id === written.id).undone);
  await page.click('#drawer .x');

  await page.click('nav button[data-view=galaxy]');
  await page.fill('#q', 'DataStore');
  await page.locator('#results button').first().click();
  await page.waitForTimeout(800);
  assert((await page.locator('#reader p').innerText()).length > 200, 'reader shows the full entry');
  await shot('6-galaxy');

  await page.click('nav button[data-view=log]');
  assert(await page.locator('#loglist .item').count() > 0);
  await page.click('#lockbtn');
  await page.waitForTimeout(900);
  assert(await page.locator('#app').isHidden());
  assert.deepStrictEqual(errors, []);
  console.log('E2E passed');
  await browser.close();
})().catch(async e => { console.error('E2E FAILED:', e.message); await globalThis.failShot?.().catch(() => {}); process.exit(1); });
