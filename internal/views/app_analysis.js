// Report controls are per-tab views, never part of a review response.
const reports = new Map();
const pivotFmt = new Intl.NumberFormat(undefined, {
  maximumSignificantDigits: 10,
});
const aggregates = [
  ["count", "Count rows"],
  ["sum", "Sum"],
  ["avg", "Average"],
  ["min", "Minimum"],
  ["max", "Maximum"],
];
const comparisons = [
  ["contains", "contains"],
  ["eq", "equals"],
  ["gte", "at least"],
  ["lte", "at most"],
  ["empty", "is empty"],
];
function reportFor(b) {
  if (!reports.has(b.id))
    reports.set(b.id, { filters: [], pivot: null, drill: [] });
  return reports.get(b.id);
}
const cachedSources = new Map();
function reportData(b, includeDrill = true) {
  if (!includeDrill && cachedSources.has(b.id)) return cachedSources.get(b.id);
  const patches = new Map(
    state.edits.filter((e) => e.id === b.id).map((e) => [e.index, e.values]),
  );
  const { filters, drill } = reportFor(b);
  const items = [];
  for (const [i, raw] of b.rows.entries()) {
    const r = patches.has(i) ? { ...raw, ...patches.get(i) } : raw;
    if (
      includeDrill &&
      !drill.every((f) => identity(own(r, f.key)) === f.token)
    )
      continue;
    if (
      !filters.every((f) => {
        const v = own(r, f.key);
        switch (f.op) {
          case "contains":
            return str(v).toLowerCase().includes(f.value.toLowerCase());
          case "eq":
            return str(v) === f.value;
          case "gte":
            return typeof v === "number" && v >= Number(f.value);
          case "lte":
            return typeof v === "number" && v <= Number(f.value);
          case "empty":
            return v == null || v === "";
        }
      })
    )
      continue;
    items.push({ r, i });
  }
  if (!includeDrill) cachedSources.set(b.id, { patches, items });
  return { patches, items };
}
function filterDialog(b, apply) {
  const report = reportFor(b);
  const columns = b.columns.map((c) => [c.key, label(c)]);
  const host = popup("Filters & pivot");
  const form = el("form", null, "fields");
  const old = report.filters.map((f) => ({ ...f }));
  const filters = box("filter-set");
  const add = btn("Add filter", () => {
    old.push({ key: columns[0][0], op: "contains", value: "" });
    redraw();
  });
  function redraw() {
    filters.replaceChildren();
    add.disabled = old.length >= 8;
    old.forEach((f, i) => {
      const col = choose(columns, f.key),
        op = choose(comparisons, f.op),
        value = el("input");
      col.onchange = () => {
        f.key = col.value;
        redraw();
      };
      op.onchange = () => {
        f.op = op.value;
        redraw();
      };
      value.setAttribute("aria-label", "Filter value " + (i + 1));
      col.setAttribute("aria-label", "Filter column " + (i + 1));
      op.setAttribute("aria-label", "Comparison " + (i + 1));
      value.placeholder = "Value";
      value.value = f.value;
      if (["gte", "lte"].includes(f.op)) {
        value.type = "number";
        value.step = "any";
      }
      value.hidden = value.disabled = f.op === "empty";
      value.required = !value.disabled;
      value.oninput = () => {
        f.value = value.value;
      };
      // Suggest short categorical values while keeping the filter editable.
      if (f.op === "eq" || f.op === "contains") {
        const values = new Set();
        for (const row of b.rows) {
          const item = own(row, f.key);
          if (typeof item === "string" && item.length && item.length <= 80)
            values.add(item);
          if (values.size > 100) break;
        }
        if (values.size && values.size <= 100) {
          const list = el("datalist");
          list.id = "values-" + i;
          value.setAttribute("list", list.id);
          for (const item of values) list.append(new Option(item, item));
          filters.append(list);
        }
      }
      filters.append(
        box(
          "filter-clause",
          col,
          op,
          value,
          iconButton("close", "Remove filter " + (i + 1), () => {
            old.splice(i, 1);
            redraw();
          }),
        ),
      );
    });
  }
  redraw();
  const pivot = report.pivot;
  const row = choose([["", "No grouping"], ...columns], pivot?.match || ""),
    split = choose([["", "All rows"], ...columns], pivot?.group || ""),
    agg = choose(aggregates, pivot?.aggregate || "count"),
    metric = choose(
      columns,
      pivot?.value ||
        b.columns.find((c) => c.format === "number" || c.edit === "number")
          ?.key ||
        columns[0][0],
    );
  function refresh() {
    split.disabled = agg.disabled = !row.value;
    for (const option of split.options)
      option.disabled = !!row.value && option.value === row.value;
    if (split.value === row.value) split.value = "";
    metric.disabled = !row.value || agg.value === "count";
  }
  row.onchange = agg.onchange = refresh;
  refresh();
  const submit = btn("Apply report", null, "primary");
  submit.type = "submit";
  form.append(
    box("pair", el("h3", "Match all filters"), add),
    filters,
    el("h3", "Pivot table"),
    box(
      "pivot-config",
      control("Group rows by", row),
      control("Split columns by", split),
      control("Calculation", agg),
      control("Measure", metric),
    ),
    el(
      "small",
      "Only numeric values enter calculations. Select a result to inspect its rows.",
    ),
    box(
      "tools",
      btn("Reset report", () => {
        reports.delete(b.id);
        modal.close();
        apply();
      }),
      submit,
    ),
  );
  form.onsubmit = (e) => {
    e.preventDefault();
    report.filters = old;
    report.drill = [];
    report.pivot = row.value
      ? {
          match: row.value,
          group: split.value,
          aggregate: agg.value,
          value: metric.disabled ? "" : metric.value,
        }
      : null;
    modal.close();
    apply();
  };
  host.append(form);
}
function identity(value) {
  return JSON.stringify(value ?? null);
}
function pivotView(conf, source, items, host, drill) {
  const { match, group, aggregate, value } = conf;
  const field = (k) => label(source.columns.find((c) => c.key === k));
  const title =
    aggregates.find((a) => a[0] === aggregate)[1] +
    (value ? " · " + field(value) : "");
  const buckets = new Map(),
    columns = new Map();
  let skipped = 0;
  for (const { r } of items) {
    const rowValue = own(r, match),
      cellValue = group ? own(r, group) : null;
    const rid = identity(rowValue),
      cid = identity(cellValue);
    if (!buckets.has(rid))
      buckets.set(rid, { name: str(rowValue), cells: new Map() });
    columns.set(cid, group ? str(cellValue) : title);
    if (buckets.size > 200 || columns.size > 20) {
      host.append(
        el(
          "p",
          "More than 200 groups or 20 columns. Narrow the source table with filters or choose a different grouping.",
          "empty",
        ),
      );
      return;
    }
    const cells = buckets.get(rid).cells;
    if (!cells.has(cid))
      cells.set(cid, { n: 0, sum: 0, min: Infinity, max: -Infinity });
    const cell = cells.get(cid);
    const val = aggregate === "count" ? 1 : own(r, value);
    if (typeof val !== "number") {
      skipped++;
      continue;
    }
    cell.n++;
    cell.sum += val;
    cell.min = Math.min(cell.min, val);
    cell.max = Math.max(cell.max, val);
  }
  const caption = [
    title,
    field(match) + (group ? " by " + field(group) : ""),
    fmt.format(items.length) + (items.length === 1 ? " row" : " rows"),
  ];
  if (skipped) caption.push(fmt.format(skipped) + " missing or nonnumeric");
  const t = el("table", null, "pivot");
  const head = t.createTHead().insertRow();
  head.append(el("th", field(match)));
  for (const name of columns.values()) {
    const col = el("th", name, "number");
    col.scope = "col";
    head.append(col);
  }
  const body = t.createTBody();
  for (const [rid, row] of buckets) {
    const tr = body.insertRow(),
      key = el("th", row.name);
    key.scope = "row";
    tr.append(key);
    for (const [cid, name] of columns) {
      const cell = row.cells.get(cid);
      const td = tr.insertCell();
      td.className = "number";
      if (!cell) {
        td.textContent = "—";
        continue;
      }
      const n =
        cell.n === 0
          ? null
          : aggregate === "count"
            ? cell.n
            : aggregate === "avg"
              ? cell.sum / cell.n
              : cell[aggregate];
      const text = n == null ? "—" : pivotFmt.format(n);
      const button = btn(
        text,
        () => {
          const filters = [{ key: match, token: rid, text: row.name }];
          if (group) filters.push({ key: group, token: cid, text: name });
          drill(filters);
        },
        "bare",
      );
      button.title =
        "Inspect " +
        row.name +
        " · " +
        name +
        " · " +
        (n == null ? "No numeric data" : String(n));
      button.setAttribute("aria-label", button.title);
      td.append(button);
    }
  }
  host.append(
    el("p", caption.join(" · "), "report-caption"),
    box("gridbox pivot-box", t),
  );
}
function pivotBlock(b, host, head) {
  const source = blocks.get(b.link),
    report = reportFor(source);
  const open = (filters) => {
    report.drill = filters;
    go({ page: labels.get(source.id), section: source.id });
    document
      .getElementById("block-" + source.id)
      ?.scrollIntoView({ block: "start" });
  };
  head.append(btn("Source table", () => open([])));
  if (report.filters.length)
    head.append(
      btn("Clear source filters · " + report.filters.length, () => {
        report.filters = [];
        report.drill = [];
        render();
      }),
    );
  const items = reportData(source, false).items;
  if (!items.length) {
    host.append(el("p", "No matching source rows.", "empty"));
    return;
  }
  pivotView(b, source, items, host, open);
}
function addReportTools(b, tools, host, update) {
  const report = reportFor(b);
  const resetOffset = () => update({});
  const filters = btn("Analyze", () => filterDialog(b, resetOffset));
  filters.prepend(icon("funnel"));
  filters.title = "Filters & pivot";
  tools.append(filters);
  const chips = box("tools report-tools");
  const field = (key) => label(b.columns.find((c) => c.key === key));
  for (const [i, f] of report.filters.entries()) {
    const name =
      field(f.key) +
      " " +
      comparisons.find((p) => p[0] === f.op)[1] +
      (f.op === "empty" ? "" : " " + f.value);
    chips.append(
      btn(name + " ×", () => {
        report.filters.splice(i, 1);
        resetOffset();
      }),
    );
  }
  if (report.drill.length)
    chips.append(
      btn(
        report.drill.map((f) => field(f.key) + " · " + f.text).join(" / ") +
          " ×",
        () => {
          report.drill = [];
          resetOffset();
        },
      ),
    );
  if (report.pivot)
    chips.append(
      btn("Pivot ×", () => {
        report.pivot = null;
        resetOffset();
      }),
    );
  if (report.pivot && blocks.size < 120)
    chips.append(btn("Add pivot to layout", () => pinPivot(b, report)));
  if (chips.children.length) host.append(chips);
}
