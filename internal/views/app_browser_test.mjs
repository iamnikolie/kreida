// Run from a directory with Playwright installed. Pass a locally built Kreida binary.
import { strict as assert } from "node:assert";
import { execFileSync } from "node:child_process";
import { mkdtempSync, rmSync, readFileSync, writeFileSync } from "node:fs";
import { createRequire } from "node:module";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { pathToFileURL } from "node:url";
import test from "node:test";

const { chromium } = createRequire(resolve("package.json"))("playwright");
const binary = resolve(process.env.KREIDA_BIN);
async function setup(t, template = "report") {
  const dir = mkdtempSync(join(tmpdir(), "kreida-ui-"));
  const app = (...args) =>
    execFileSync(binary, ["app", ...args], { cwd: dir, encoding: "utf8" });
  const source = app("template", template);
  writeFileSync(join(dir, "source.yaml"), source);
  app("source.yaml", "--session", "test", "-o", "view.html");
  const browser = await chromium.launch();
  const page = await browser.newPage({ offline: true });
  page.setDefaultTimeout(4000);
  const errors = [];
  page.on("pageerror", (err) => errors.push(err.message));
  t.after(async () => {
    await browser.close();
    rmSync(dir, { recursive: true, force: true });
    assert.deepEqual(errors, []);
  });
  const open = (name) => page.goto(pathToFileURL(join(dir, name)).href);
  await open("view.html");
  const button = (name) => page.getByRole("button", { name, exact: true });
  const save = async (name, file) => {
    const event = page.waitForEvent("download");
    await button(name).click();
    await (await event).saveAs(join(dir, file));
  };
  return {
    page,
    open,
    button,
    save,
    app,
    read: (name) => readFileSync(join(dir, name), "utf8"),
  };
}

test("A pivot links to records, edits update totals and original indices survive", async (t) => {
  const { page, button, save, app } = await setup(t);
  const cell = page.locator("#block-totals .pivot button").first();
  assert.equal(await cell.innerText(), "6");
  await cell.click();
  const rows = page.locator("#block-tasks table:not(.pivot) tbody tr");
  assert.equal(await rows.count(), 2);
  await button("Test navigation").click();
  await page.getByLabel("Hours", { exact: true }).fill("9");
  await button("Apply edits").click();
  await page.locator(".report-tools button").first().click();
  await page.getByRole("link", { name: "Summary" }).click();
  await page.locator("#block-totals").waitFor();
  assert.equal(await cell.innerText(), "11");
  await save("Save review", "review.json");
  const checked = JSON.parse(app("source.yaml", "--response", "review.json"));
  assert.equal(checked.edits[0].index, 1);
  assert.equal(checked.edits[0].values.hours, 9);
});
test("A numeric filter and an average pivot work on the same table", async (t) => {
  const { page, button } = await setup(t);
  await page.getByRole("link", { name: "Details" }).click();
  await button("Analyze").click();
  await button("Add filter").click();
  await page.getByLabel("Filter column 1").selectOption("hours");
  await page.getByLabel("Comparison 1").selectOption("gte");
  await page.getByLabel("Filter value 1").fill("3");
  await page.getByLabel("Group rows by").selectOption("team");
  await page.getByLabel("Calculation").selectOption("avg");
  await page.getByLabel("Measure").selectOption("hours");
  await button("Apply report").click();
  assert.deepEqual(await page.locator(".pivot button").allInnerTexts(), [
    "3.5",
    "6.5",
  ]);
  await page.locator(".pivot button").last().click();
  const rows = page.locator("#block-tasks table:not(.pivot) tbody tr");
  assert.equal(await rows.count(), 2);
  await button("Analyze").click();
  await button("Reset report").click();
  assert.equal(await rows.count(), 6);
});
test("Layout export round-trips order, width, cross-page moves and title, leaving draft data untouched", async (t) => {
  const { page, open, button, save, app, read } = await setup(t);
  const source = read("source.yaml");
  await page.getByRole("link", { name: "Details" }).click();
  await button("Fix sidebar").click();
  await page.getByLabel("Hours", { exact: true }).fill("27");
  await button("Apply edits").click();
  await page.getByRole("link", { name: "Summary" }).click();
  await page.locator("#block-totals").waitFor();
  await button("Edit layout").click();
  await button("Move Hours by team and state later").click();
  assert.equal(
    await page.locator("#grid .block").first().getAttribute("id"),
    "block-counts",
  );
  await button("Undo layout").click();
  assert.equal(
    await page.locator("#grid .block").first().getAttribute("id"),
    "block-totals",
  );
  await button("Configure Hours by team and state").click();
  const label = 'Total: "Planning" & <details>';
  await page.getByLabel("Block title").fill(label);
  await page.getByLabel("Desktop width").selectOption("6");
  await page.getByLabel("Move to page").selectOption("details");
  await button("Apply layout").click();
  await save("Export YAML", "copy.yaml");
  assert.equal(read("source.yaml"), source);
  app("copy.yaml", "-o", "copy.html");
  await button("Done").click();
  await save("Save review", "review.json");
  const checked = JSON.parse(app("source.yaml", "--response", "review.json"));
  assert.equal(checked.edits[0].values.hours, 27);
  await open("copy.html");
  await page.getByRole("link", { name: "Details" }).click();
  const block = page.locator("#block-totals");
  assert.equal(await block.locator("h2").innerText(), label);
  assert.equal(
    await block.evaluate((b) => b.style.getPropertyValue("--span")),
    "6",
  );
  assert.equal(await block.locator(".pivot button").first().innerText(), "6");
  for (const width of [1280, 768, 390, 320]) {
    await page.setViewportSize({ width, height: 820 });
    assert(
      await page.evaluate(
        () => document.documentElement.scrollWidth <= innerWidth,
      ),
      "width " + width,
    );
  }
});
test("Expanded reusable widgets can be exported and validated", async (t) => {
  const { button, save, app } = await setup(t, "compare");
  await button("Edit layout").click();
  await save("Export YAML", "layout.yaml");
  assert.equal(app("source.yaml", "--check"), app("layout.yaml", "--check"));
});

test("An ad hoc pivot becomes a validated reusable block", async (t) => {
  const { page, button, save, app, open } = await setup(t, "analytics");
  await page.getByRole("link", { name: "Channels" }).click();
  await button("Analyze").click();
  await page.getByLabel("Group rows by").selectOption("channel");
  await page.getByLabel("Calculation").selectOption("sum");
  await page.getByLabel("Measure").selectOption("orders");
  await button("Apply report").click();
  await button("Add pivot to layout").click();
  await save("Export YAML", "copy.yaml");
  app("copy.yaml", "-o", "copy.html");
  await open("copy.html");
  await page.getByRole("link", { name: "Channels" }).click();
  await page.locator(".pivot").waitFor();
  assert.deepEqual(await page.locator(".pivot button").allInnerTexts(), [
    "44",
    "20",
  ]);
  await page.locator(".pivot button").first().click();
  assert.equal(await page.locator("#block-details tbody tr").count(), 1);
  assert.equal(await page.locator(".pivot tbody tr").count(), 2);
});
test("Action and source failures preserve the edited draft and allow offline delivery", async (t) => {
  const { page, button, save, app, read } = await setup(t, "plan");
  const url = "http://127.0.0.1:18991/fixture";
  const html = read("view.html").replace('"mode":"file"', '"mode":"wait"');
  let status = 422;
  await page.route(url, (route) =>
    route.fulfill(
      route.request().method() === "POST"
        ? { status }
        : { status: 200, body: html, contentType: "text/html" },
    ),
  );
  await page.goto(url);
  await page.getByLabel("Move Verify the build").selectOption("Done");
  await button("Save plan").click();
  await page
    .getByText("Action failed. Check the command before retrying.")
    .waitFor();
  status = 503;
  await button("Save plan").click();
  await page.getByText(/Source unavailable/).waitFor();
  await save("Download draft", "draft.json");
  const checked = JSON.parse(app("source.yaml", "--response", "draft.json"));
  assert.equal(checked.edits[0].values.lane, "Done");
  assert.equal(
    await page.getByLabel("Move Verify the build").inputValue(),
    "Done",
  );
});
