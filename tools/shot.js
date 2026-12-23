'use strict';
// UI check: node tools/shot.js <output dir>. Needs Playwright with Chromium.
const path = require('path');
const { chromium } = require('playwright');
const assert = require('assert');

(async () => {
  const out = process.argv[2] || 'shots';
  const browser = await chromium.launch();
  const page = await browser.newPage({ viewport: { width: 1360, height: 830 } });
  const errors = [];
  page.on('pageerror', e => errors.push(e.message));
  page.on('console', m => { if (m.type() === 'error') errors.push(m.text()); });
  await page.goto('file://' + path.resolve(__dirname, '../dist/HivePortal.html'));
  await page.waitForTimeout(900);
  await page.screenshot({ path: `${out}/1-lock.png` });

  for (const k of '9999') await page.keyboard.press(k);
  await page.waitForTimeout(900);
  assert(await page.locator('#app').isHidden(), 'wrong code must not unlock');
  for (const k of '1103') await page.keyboard.press(k);
  await page.waitForTimeout(2200);
  assert.strictEqual(await page.locator('.hex').count(), 11, 'queen plus ten bees');
  await page.screenshot({ path: `${out}/2-hive.png` });

  await page.fill('#briefText', 'Add a pet system with a shop menu');
  await page.press('#briefText', 'Enter');
  await page.click('#go');
  await page.locator('.hex').nth(2).click({ force: true });
  await page.waitForTimeout(1300);
  assert(await page.locator('#drawer .item').count() >= 2, 'drawer lists improvements');
  await page.screenshot({ path: `${out}/3-working.png` });

  await page.click('nav button[data-view=galaxy]');
  await page.waitForTimeout(1200);
  await page.screenshot({ path: `${out}/4-galaxy.png` });
  await page.fill('#q', 'DataStore');
  await page.waitForTimeout(400);
  await page.locator('#results button').first().click();
  await page.waitForTimeout(600);
  assert(await page.locator('#reader h2').isVisible(), 'reader opens');
  await page.screenshot({ path: `${out}/5-reader.png` });

  await page.click('nav button[data-view=log]');
  await page.click('#lockbtn');
  await page.waitForTimeout(900);
  assert(await page.locator('#pad button').first().isVisible(), 'lock returns');
  assert.deepStrictEqual(errors, []);
  console.log('UI check passed, no page errors');
  await browser.close();
})().catch(e => { console.error(e.message); process.exit(1); });
