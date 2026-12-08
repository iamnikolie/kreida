// How long a step tap takes on a phone share link, first tap against later ones (T-1128).
// Headless WebKit with Playwright's iPhone 15 profile; Playwright is not a dependency of this repo:
//   npm i --no-save playwright && npx playwright install webkit      (once, in a scratch dir or here)
//   node web/scripts/tap-timing.mjs <share url> [runs=3] [taps=5]
// Per tap it prints three numbers: wall (Playwright's tap until the step label changed and two frames painted - this
// includes Playwright's own overhead), page (touchstart to the second frame after the label changed, timed in the page)
// and dom (DOM mutations the tap caused: the work the page did). A first tap that is slower in wall but not in page or
// dom is the browser or the harness, not kreida.
const { webkit, devices } = await import('playwright').catch(() => {
  console.error('needs playwright: npm i --no-save playwright && npx playwright install webkit'); process.exit(2);
});
const [url, runs = '3', taps = '5'] = process.argv.slice(2);
if (!url) { console.error('usage: node tap-timing.mjs <share url> [runs] [taps]'); process.exit(2); }
const med = a => [...a].sort((x, y) => x - y)[Math.floor(a.length / 2)];
const browser = await webkit.launch();
const first = { wall: [], page: [], dom: [] }, later = { wall: [], page: [], dom: [] };
for (let r = 0; r < +runs; r++) {
  const ctx = await browser.newContext({ ...devices['iPhone 15'] });
  const page = await ctx.newPage();
  await page.goto(url, { waitUntil: 'networkidle' });
  await page.waitForSelector('.phonebar .stepper');
  await page.waitForTimeout(1500);
  await page.evaluate(() => {
    const w = window; w.__page = []; w.__dom = 0;
    addEventListener('touchstart', () => { w.__t0 = performance.now(); }, { capture: true });
    new MutationObserver(l => { w.__dom += l.length; }).observe(document.body, { subtree: true, childList: true, attributes: true, characterData: true });
    new MutationObserver(() => {
      const t = w.__t0; if (t == null) return; w.__t0 = null;
      requestAnimationFrame(() => requestAnimationFrame(() => w.__page.push(Math.round(performance.now() - t))));
    }).observe(document.querySelector('.stepper span'), { childList: true, characterData: true, subtree: true });
  });
  const line = [];
  for (let i = 0; i < +taps; i++) {
    const before = await page.locator('.stepper span').innerText();
    await page.evaluate(() => { window.__dom = 0; });
    const t0 = Date.now();
    await page.tap('.stepper button:last-of-type');
    await page.waitForFunction(b => document.querySelector('.stepper span')?.textContent !== b, before);
    await page.evaluate(() => new Promise(r => requestAnimationFrame(() => requestAnimationFrame(r))));
    const wall = Date.now() - t0;
    await page.waitForTimeout(800);
    const [pg, dom] = await page.evaluate(() => [window.__page.at(-1), window.__dom]);
    const into = i === 0 ? first : later;
    into.wall.push(wall); into.page.push(pg); into.dom.push(dom);
    line.push(`${wall}/${pg}/${dom}`);
  }
  console.log(`run ${r + 1} (wall/page/dom per tap): ${line.join('  ')}`);
  await ctx.close();
}
await browser.close();
for (const k of ['wall', 'page', 'dom']) console.log(`${k}: first tap median ${med(first[k])}, later taps median ${med(later[k])}`);
