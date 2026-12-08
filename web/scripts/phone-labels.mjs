// Checks a share link on a phone (headless WebKit, Playwright's iPhone 15 profile) at every presentation step: each
// group label that shows stays inside the screen, and a label's counts line starts under the label (T-1128/T-1163).
// Playwright is not a dependency of this repo:
//   npm i --no-save playwright && npx playwright install webkit      (once, in a scratch dir or here)
//   node web/scripts/phone-labels.mjs <share url> [screenshot prefix]
// Prints every group's label and counts boxes per step; exits 1 when any check fails.
const { webkit, devices } = await import('playwright').catch(() => {
  console.error('needs playwright: npm i --no-save playwright && npx playwright install webkit'); process.exit(2);
});
const [url, shots] = process.argv.slice(2);
if (!url) { console.error('usage: node phone-labels.mjs <share url> [screenshot prefix]'); process.exit(2); }
const browser = await webkit.launch();
const page = await (await browser.newContext({ ...devices['iPhone 15'] })).newPage();
await page.goto(url, { waitUntil: 'networkidle' });
await page.waitForSelector('.phonebar .stepper');
await page.waitForTimeout(1200);
const bad = [], seen = new Set();
for (let step = 1; ; step++) {
  const at = await page.locator('.stepper span').innerText();
  if (seen.has(at)) break; // back round to a step already checked
  seen.add(at);
  const zones = await page.$$eval('.react-flow__node-zone', els => els.map(n => {
    const box = e => { if (!e || getComputedStyle(e).visibility === 'hidden') return null; const r = e.getBoundingClientRect(); return { l: r.left, r: r.right, t: r.top, b: r.bottom }; };
    const z = n.getBoundingClientRect();
    return { label: n.querySelector('.zl')?.textContent ?? '', zone: { l: z.left, r: z.right }, zl: box(n.querySelector('.zl')), zc: box(n.querySelector('.zc')) };
  }));
  const vw = await page.evaluate(() => innerWidth);
  for (const z of zones) {
    const on = z.zone.r > 0 && z.zone.l < vw, f = v => Math.round(v);
    let line = `${at}  ${z.label.slice(0, 40).padEnd(40)} zone ${f(z.zone.l)}..${f(z.zone.r)}`;
    if (z.zl) line += `  label x ${f(z.zl.l)}..${f(z.zl.r)} y ${f(z.zl.t)}..${f(z.zl.b)}`; else line += '  label hidden';
    if (z.zc) line += `  counts y ${f(z.zc.t)}..${f(z.zc.b)}`;
    const fails = [];
    if (on && z.zl && (z.zl.l < -0.5 || z.zl.r > vw + 0.5)) fails.push('label past the screen');
    if (on && z.zl && z.zc && z.zc.t < z.zl.b - 0.5) fails.push('counts over the label');
    if (fails.length) bad.push(`${line}  <- ${fails.join(', ')}`);
    console.log(line + (fails.length ? `  FAIL: ${fails.join(', ')}` : ''));
  }
  if (shots) await page.screenshot({ path: `${shots}-step${step}.png` });
  const next = page.locator('.stepper button:last-of-type');
  if (await next.isDisabled()) break;
  await next.tap(); await page.waitForTimeout(700);
  if (step > 50) break;
}
await browser.close();
if (bad.length) { console.error(`\n${bad.length} failed:\n${bad.join('\n')}`); process.exit(1); }
console.log('\nok: every label inside the screen, counts under their label');
