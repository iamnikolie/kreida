// Layout changes are independent of selections, edits and live actions.
// A snapshot copies presentation metadata only. Columns and rows remain immutable.
const layout = { active: false, changed: false, stack: [] };
function replacePages(next) {
  pages = next;
  labels.clear();
  blocks.clear();
  for (const p of pages)
    for (const b of p.blocks) {
      labels.set(b.id, p.id);
      blocks.set(b.id, b);
    }
}
function arrange(mutator, focusID) {
  const next = pages.map((p) => ({
    ...p,
    blocks: p.blocks.map((b) => ({ ...b })),
  }));
  mutator(next);
  layout.stack.push({ pages, changed: layout.changed });
  if (layout.stack.length > 40) layout.stack.shift();
  layout.changed = true;
  replacePages(next);
  const target = labels.get(focusID);
  if (target && hashPage().id !== target) go({ page: target });
  else render();
  if (focusID)
    document
      .getElementById("block-" + focusID)
      ?.querySelector(".arrange button")
      ?.focus();
}
function pinPivot(table, report) {
  if (blocks.size >= 120 || !report.pivot) return;
  const ids = new Set([
    ...blocks.keys(),
    ...pages.map((p) => p.id),
    ...d.actions.map((a) => a.id),
  ]);
  let n = 1;
  while (ids.has("pivot" + n)) n++;
  const id = "pivot" + n;
  const pivot = report.pivot;
  const dimension = label(table.columns.find((c) => c.key === pivot.match));
  report.pivot = null;
  layout.active = true;
  arrange((next) => {
    const page = next.find((item) => item.id === labels.get(table.id));
    const index = page.blocks.findIndex((item) => item.id === table.id);
    page.blocks.splice(index, 0, {
      id,
      kind: "pivot",
      title: (table.title || table.id) + " by " + dimension,
      link: table.id,
      span: 12,
      columns: [],
      rows: [],
      ...pivot,
    });
  }, id);
}
function choose(options, value) {
  const select = el("select");
  for (const [id, label] of options) select.add(new Option(label, id));
  select.value = value;
  return select;
}
function control(title, input) {
  const label = el("label", title);
  label.append(input);
  return label;
}
function configureBlock(page, b) {
  const area = popup("Block settings"),
    form = el("form", null, "fields");
  const title = el("textarea");
  title.rows = 2;
  title.value = b.title;
  title.placeholder = b.id;
  const span = choose(
    Array.from({ length: 12 }, (_, i) => [String(i + 1), i + 1 + " of 12"]),
    String(b.span),
  );
  const destination = choose(
    pages.map((p) => [p.id, p.title]),
    page.id,
  );
  destination.disabled = page.blocks.length === 1 || pages.length === 1;
  form.append(
    control("Block title", title),
    control("Desktop width", span),
    control("Move to page", destination),
  );
  if (page.blocks.length === 1 && pages.length > 1)
    form.append(el("small", "Keep at least one block on each page."));
  const apply = btn("Apply layout", null, "primary");
  apply.type = "submit";
  form.append(
    box(
      "tools",
      btn("Cancel", () => modal.close()),
      apply,
    ),
  );
  form.onsubmit = (e) => {
    e.preventDefault();
    modal.close();
    arrange((next) => {
      const from = next.find((p) => p.id === page.id),
        target = next.find((p) => p.id === destination.value);
      const block = from.blocks.find((item) => item.id === b.id);
      block.title = title.value.trim();
      block.span = Number(span.value);
      if (from !== target) {
        from.blocks = from.blocks.filter((item) => item !== block);
        target.blocks.push(block);
      }
    }, b.id);
  };
  area.append(form);
  title.focus();
}
function arrangeBar(page, b, index) {
  const name = b.title || b.id;
  const settings = btn(
    name + " · " + b.span + "/12",
    () => configureBlock(page, b),
    "bare",
  );
  settings.prepend(icon("adjust"));
  settings.setAttribute("aria-label", "Configure " + name);
  const move = (offset) => {
    const dest = index + offset;
    const button = iconButton(
      offset < 0 ? "up" : "down",
      "Move " + name + (offset < 0 ? " earlier" : " later"),
      () => {
        arrange((next) => {
          const list = next.find((p) => p.id === page.id).blocks;
          [list[index], list[dest]] = [list[dest], list[index]];
        }, b.id);
      },
    );
    button.disabled = dest < 0 || dest >= page.blocks.length;
    return button;
  };
  return box("arrange", settings, box("tools", move(-1), move(1)));
}
// Use YAML block structure for pages, with JSON flow mappings for arbitrary
// row content. Quote strings even when they resemble dates or booleans.
function layoutSource() {
  const quote = (v) =>
    JSON.stringify(v).replace(
      /[\u0085\u2028\u2029]/g,
      (c) => "\\u" + c.charCodeAt(0).toString(16).padStart(4, "0"),
    );
  const lines = ["version: 1", "title: " + quote(d.title)];
  if (d.context) lines.push("context: " + quote(d.context));
  lines.push("pages:");
  for (const p of pages) {
    lines.push("  - id: " + quote(p.id), "    title: " + quote(p.title));
    if (p.heading) lines.push("    heading: " + quote(p.heading));
    if (p.hint) lines.push("    hint: " + quote(p.hint));
    lines.push("    blocks:");
    for (const b of p.blocks) {
      lines.push("      - id: " + quote(b.id));
      for (const field of [
        "kind",
        "title",
        "hint",
        "span",
        "group",
        "link",
        "match",
        "unit",
        "value",
        "aggregate",
      ])
        if (b[field]) lines.push("        " + field + ": " + quote(b[field]));
      for (const key of ["columns", "rows"]) {
        if (!b[key].length) continue;
        lines.push("        " + key + ":");
        for (const item of b[key]) {
          const value =
            key === "columns"
              ? Object.fromEntries(
                  Object.entries(item).filter(
                    ([, v]) => v !== null && v !== "" && v !== false,
                  ),
                )
              : item;
          lines.push("          - " + quote(value));
        }
      }
    }
  }
  lines.push("actions:");
  for (const a of d.actions) lines.push("  - " + quote(a));
  return lines.join("\n") + "\n";
}
function exportLayout() {
  const blob = new Blob([layoutSource()], { type: "application/yaml" });
  if (blob.size > 16 * 1024 * 1024) {
    notify(
      "Expanded YAML exceeds 16 MiB. Reduce the source data before exporting.",
    );
    return;
  }
  saveFile(blob, "kreida-layout.yaml");
  layout.changed = false;
  render();
  if (!stale)
    notify(
      "Layout downloaded with original rows. Save your review separately.",
    );
}
function setLayout(active) {
  if (sending || done) return;
  layout.active = active;
  render();
}
function showLayout() {
  const toolbar = $("#layout");
  toolbar.hidden = !layout.active;
  $("#editLayout").setAttribute("aria-pressed", String(layout.active));
  toolbar.replaceChildren();
  if (!layout.active) return;
  const undo = btn("Undo layout", () => {
    const previous = layout.stack.pop();
    replacePages(previous.pages);
    layout.changed = previous.changed;
    render();
  });
  undo.disabled = !layout.stack.length;
  const reset = btn("Reset layout", () => {
    confirmAction(
      "Restore source layout",
      "Restore all original block positions, widths and titles? Review edits stay in place.",
      "Restore",
      () => {
        replacePages(d.pages);
        layout.stack.length = 0;
        layout.changed = false;
        render();
      },
    );
  });
  reset.disabled = pages === d.pages;
  toolbar.append(
    box(
      "copy",
      el("h2", "Layout editor"),
      el(
        "p",
        "Choose a block to change its title, width or page. Export includes original data and expands widgets. Filters and review edits stay separate.",
        "hint",
      ),
    ),
    box("tools", undo, reset),
  );
}
$("#editLayout").onclick = () => setLayout(!layout.active);
$("#editLayout").append(icon("adjust"));
