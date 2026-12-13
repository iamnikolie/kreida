(() => {
  const $ = (q) => document.querySelector(q);
  const d = JSON.parse($("#data").textContent);
  const ui = {
    view: d.mode,
    group: d.group,
    metric: d.metric,
    search: "",
    filter: "",
    sort: "",
    reverse: false,
    page: 1,
  };
  const form = d.mode === "form",
    selected = new Set(),
    changes = new Map();
  const fields = [...new Set(d.rows.flatMap(Object.keys))],
    rows = d.rows.map((data, index) => ({
      data: Object.assign(Object.create(null), data),
      index,
    }));
  const pageSize = 50,
    historyEdits = [];
  const categories = new Map();
  function categoriesFor(key) {
    if (!categories.has(key)) {
      const values = new Map();
      for (const data of d.rows) {
        const value = Object.hasOwn(data, key) ? data[key] : undefined;
        const token = JSON.stringify(value) ?? "missing";
        if (!values.has(token)) values.set(token, value);
      }
      categories.set(key, values);
    }
    return categories.get(key);
  }
  const groupKey = (r) => JSON.stringify(r.data[ui.group]) ?? "missing";
  const groupName = (k) => {
    const val = categoriesFor(ui.group).get(k);
    return val === undefined
      ? "Missing"
      : val === null
        ? "Null"
        : val === ""
          ? "Empty"
          : str(val);
  };
  const buckets = (list) => {
    const result = new Map();
    for (const r of list) {
      const k = groupKey(r);
      if (!result.has(k)) result.set(k, []);
      result.get(k).push(r);
    }
    return result;
  };

  const numeric = fields.filter(
    (k) =>
      rows.some((r) => typeof r.data[k] === "number") &&
      rows.every((r) => r.data[k] == null || typeof r.data[k] === "number"),
  );
  const choices = fields.filter((k) =>
    rows.every((r) => typeof r.data[k] === "string" && r.data[k] !== ""),
  );
  const label =
    d.label ||
    ["title", "name", "pattern", "id"].find((k) => fields.includes(k)) ||
    fields[0];
  ui.group ||=
    ["status", "kind", "via", "group"].find((k) => choices.includes(k)) ||
    choices.find((k) => k !== label) ||
    fields[0] ||
    "";
  const str = (v) =>
    v == null ? "—" : typeof v === "object" ? JSON.stringify(v) : String(v);
  const fmt = new Intl.NumberFormat(undefined, { maximumFractionDigits: 4 });
  const pretty = (v) => (typeof v === "number" ? fmt.format(v) : str(v));
  const readable = (s) => s.replaceAll("_", " ");
  function el(tag, text, cls) {
    const n = document.createElement(tag);
    if (text != null) n.textContent = text;
    if (cls) n.className = cls;
    return n;
  }
  function btn(text, click) {
    const b = el("button", text);
    b.type = "button";
    b.onclick = click;
    return b;
  }
  function options(n, list) {
    n.replaceChildren(...list.map(([v, t]) => new Option(t, v)));
  }
  const search = $("[type=search]"),
    group = $("#group"),
    metric = $("#metric"),
    filter = $("#filter"),
    status = $("#status"),
    display = $("#display");
  $("h1").textContent = d.title;
  document.title = d.title + " · Kreida";
  $("#source").textContent = d.live ? "Local connection" : "Offline file";
  $("#controls").hidden = form;
  options(
    group,
    fields.map((k) => [k, "Group by " + readable(k)]),
  );
  options(metric, [
    ["", "Row count"],
    ...numeric.map((k) => [k, "Sum of " + readable(k)]),
  ]);
  const tabs = { table: "Table", kanban: "Kanban", dashboard: "Dashboard" };
  const defaults = { ...ui };
  function persist(push = false) {
    const url = new URL(location.href);
    url.hash = new URLSearchParams(
      Object.entries(ui).filter(([k, v]) => v !== defaults[k]),
    ).toString();
    history[push ? "pushState" : "replaceState"](null, "", url);
  }
  function restore() {
    Object.assign(ui, defaults);
    const h = new URLSearchParams(location.hash.slice(1));
    if (Object.hasOwn(tabs, h.get("view"))) ui.view = h.get("view");
    for (const k of ["sort", "group"])
      if (fields.includes(h.get(k))) ui[k] = h.get(k);
    if (numeric.includes(h.get("metric"))) ui.metric = h.get("metric");
    ui.reverse = h.get("reverse") === "true";
    ui.filter = h.get("filter") || "";
    ui.search = h.get("search") || "";
    ui.page = Math.max(1, parseInt(h.get("page"), 10) || 1);
    render();
  }
  function update(values, push = false) {
    Object.assign(ui, { page: 1 }, values);
    persist(push);
    render();
  }
  for (const [id, title] of Object.entries(tabs)) {
    const b = btn(title, () => update({ view: id }, true));
    b.dataset.view = id;
    $("nav").append(b);
  }
  group.onchange = () => update({ group: group.value, filter: "" });
  filter.onchange = () => update({ filter: filter.value });
  metric.onchange = () => update({ metric: metric.value });
  search.oninput = () => update({ search: search.value });
  $("#reset").onclick = () => update(defaults);
  window.onpopstate = restore;
  let dirty = false;
  function edited() {
    dirty = true;
    status.textContent = "";
  }
  window.addEventListener("beforeunload", (event) => {
    if (dirty) {
      event.preventDefault();
      event.returnValue = true;
    }
  });
  function checkBox(text, checked, change, visible = false) {
    const container = el("label"),
      input = el("input");
    input.type = "checkbox";
    input.checked = checked;
    input.setAttribute("aria-label", text);
    input.onchange = () => {
      edited();
      change(input.checked);
    };
    container.append(input);
    if (visible) container.append(el("strong", text));
    return container;
  }
  function selection(r, target, visible = false) {
    const box = checkBox(
      str(r.data[label]),
      selected.has(r.index),
      (on) => {
        if (on) selected.add(r.index);
        else selected.delete(r.index);
        target.classList.toggle("selected", on);
        summary();
      },
      visible,
    );
    target.classList.toggle("selected", selected.has(r.index));
    return box;
  }
  let matched = [],
    shown = [],
    allBox;
  function summary() {
    $("#summary").textContent = form
      ? "Complete the required fields"
      : fmt.format(matched.length) +
        " of " +
        fmt.format(rows.length) +
        " rows · " +
        fmt.format(selected.size) +
        " selected · " +
        fmt.format(changes.size) +
        " edited";
    clear.hidden = !selected.size;
    actions.hidden = !selected.size && !historyEdits.length;
    if (allBox) {
      const n = shown.filter((r) => selected.has(r.index)).length;
      allBox.checked = n === shown.length && n > 0;
      allBox.indeterminate = n > 0 && n < shown.length;
    }
  }
  function table() {
    const wrap = el("div", null, "wrap"),
      t = el("table"),
      h = t.createTHead().insertRow(),
      body = t.createTBody();
    const first = el("th");
    const box = checkBox("Select visible rows", false, (on) => {
      for (const r of shown) {
        if (on) selected.add(r.index);
        else selected.delete(r.index);
      }
      render();
    });
    allBox = box.firstChild;
    first.append(box);
    h.append(first);
    for (const k of fields) {
      const th = el("th");
      th.scope = "col";
      const active = ui.sort === k;
      if (active)
        th.setAttribute("aria-sort", ui.reverse ? "descending" : "ascending");
      th.append(
        btn(readable(k) + (active ? (ui.reverse ? " ↓" : " ↑") : ""), () =>
          update({ sort: k, reverse: active && !ui.reverse }),
        ),
      );
      h.append(th);
    }
    for (const r of shown) {
      const tr = body.insertRow();
      tr.insertCell().append(selection(r, tr));
      for (const k of fields) tr.insertCell().textContent = pretty(r.data[k]);
    }
    wrap.append(t);
    display.append(wrap);
  }
  function kanban(groups, values) {
    const grid = el("div", null, "grid");
    for (const [key, items] of groups) {
      const lane = el("section", null, "lane"),
        heading = el("div", null, "pair");
      heading.append(
        el("h3", groupName(key)),
        el("small", fmt.format(items.length)),
      );
      lane.append(heading);
      for (const r of items) {
        const card = el("article");
        card.append(selection(r, card, true));
        const dl = el("dl");
        for (const k of fields)
          if (k !== label && k !== ui.group) {
            dl.append(el("dt", readable(k)), el("dd", pretty(r.data[k])));
          }
        card.append(dl);
        if (
          choices.includes(ui.group) &&
          values.length > 1 &&
          values.length <= 100
        ) {
          const s = el("select");
          s.setAttribute("aria-label", "Move " + str(r.data[label]));
          options(
            s,
            values.map((v) => [v, readable(ui.group) + " · " + v]),
          );
          s.value = r.data[ui.group];
          s.onchange = () => {
            edited();
            historyEdits.push([r.index, ui.group, r.data[ui.group]]);
            applyEdit(r.index, ui.group, s.value);
            render();
          };
          card.append(s);
        }
        lane.append(card);
      }
      grid.append(lane);
    }
    display.append(grid);
  }
  function applyEdit(index, key, value) {
    const row = rows[index];
    row.data[key] = value;
    const before = d.rows[index];
    if (Object.keys(before).every((k) => row.data[k] === before[k]))
      changes.delete(index);
    else changes.set(index, { index, before, after: row.data });
  }
  const undo = btn("Undo move", () => {
    const edit = historyEdits.pop();
    if (!edit) return;
    applyEdit(...edit);
    edited();
    render();
  });
  const clear = btn("Clear selection", () => {
    selected.clear();
    edited();
    render();
  });
  const actions = el("div", null, "tools");
  actions.append(undo, clear);
  display.after(actions);
  function paging(count) {
    const n = Math.max(1, Math.ceil(count / pageSize));
    ui.page = Math.min(ui.page, n);
    if (n > 1) {
      const pager = el("div", null, "pair pager");
      const prev = btn("Previous", () => update({ page: ui.page - 1 }, true)),
        next = btn("Next", () => update({ page: ui.page + 1 }, true));
      prev.disabled = ui.page === 1;
      next.disabled = ui.page === n;
      pager.append(
        prev,
        el("span", "Page " + fmt.format(ui.page) + " of " + fmt.format(n)),
        next,
      );
      display.append(pager);
    }
    return (ui.page - 1) * pageSize;
  }
  function dashboard(groups) {
    const total = (items) =>
      ui.metric
        ? items.reduce((sum, r) => sum + (r.data[ui.metric] ?? 0), 0)
        : items.length;
    const grid = el("div", null, "grid");
    for (const [text, n] of [
      ["Visible rows", shown.length],
      ["Groups", groups.size],
      ui.metric
        ? ["Total " + readable(ui.metric), total(shown)]
        : [
            "Largest group",
            Math.max(...Array.from(groups.values(), (v) => v.length)),
          ],
    ]) {
      const panel = el("div", null, "panel");
      panel.append(el("small", text), el("strong", fmt.format(n)));
      grid.append(panel);
    }
    const chart = el("section", null, "panel chart");
    chart.append(
      el(
        "h2",
        (ui.metric ? readable(ui.metric) : "Rows") +
          " by " +
          readable(ui.group),
      ),
    );
    const series = Array.from(groups, ([k, v]) => [k, total(v)]).sort(
      (a, b) => b[1] - a[1],
    );
    const max = Math.max(...series.map(([, v]) => Math.abs(v))) || 1;
    const from = paging(series.length);
    for (const [k, v] of series.slice(from, from + pageSize)) {
      const b = btn("", () => update({ view: "table", filter: k }, true));
      const bar = el("span", null, "bar");
      bar.style.width = (100 * Math.abs(v)) / max + "%";
      b.append(el("span", groupName(k)), bar, el("span", fmt.format(v)));
      chart.append(b);
    }
    display.append(grid, chart);
  }
  function render() {
    if (form) return;
    display.replaceChildren();
    undo.hidden = !historyEdits.length;
    allBox = null;
    for (const b of document.querySelectorAll("nav button"))
      b.setAttribute("aria-pressed", String(ui.view === b.dataset.view));
    group.value = ui.group;
    metric.value = ui.metric;
    metric.hidden = ui.view !== "dashboard";
    search.value = ui.search;
    const source = categoriesFor(ui.group);
    const values = [...source.values()];
    const filterValues = Array.from(source.keys()).slice(0, 500);
    if (ui.filter && source.has(ui.filter) && !filterValues.includes(ui.filter))
      filterValues.push(ui.filter);
    options(filter, [
      ["", source.size > 500 ? "All groups · first 500 listed" : "All groups"],
      ...filterValues.map((k) => [k, groupName(k)]),
    ]);
    filter.value = ui.filter;
    const term = ui.search.trim().toLowerCase();
    matched = rows.filter(
      (r) =>
        (!ui.filter || groupKey(r) === ui.filter) &&
        (!term ||
          Object.values(r.data).some((v) =>
            str(v).toLowerCase().includes(term),
          )),
    );
    if (ui.sort) {
      const collator = new Intl.Collator(undefined, { numeric: true });
      const k = ui.sort,
        dir = ui.reverse ? -1 : 1;
      matched.sort((a, b) => {
        const av = a.data[k],
          bv = b.data[k];
        return (
          dir *
          (typeof av === "number" && typeof bv === "number"
            ? av - bv
            : collator.compare(str(av), str(bv)))
        );
      });
    }
    shown = matched;
    if (ui.view !== "dashboard") {
      const from = paging(matched.length);
      shown = matched.slice(from, from + pageSize);
    }
    const groups = buckets(shown);
    if (!shown.length) {
      const p = el("div", null, "panel");
      p.append(
        el("h2", rows.length ? "No matching rows" : "No rows to display"),
      );
      if (rows.length)
        p.append(
          btn("Clear filters", () => update({ filter: "", search: "" })),
        );
      else
        p.append(
          el(
            "p",
            "Provide a JSON array with at least one row to start a review.",
          ),
        );
      display.append(p);
    } else if (ui.view === "table") table();
    else if (ui.view === "kanban") kanban(groups, values);
    else dashboard(groups);
    summary();
  }
  const inputFields = [];
  for (const field of form
    ? d.fields
    : [{ name: "note", type: "textarea", label: "Note for the agent" }]) {
    const lab = el(
      "label",
      field.label + (field.required ? " (required)" : ""),
    );
    const input = el(
      ["select", "textarea"].includes(field.type) ? field.type : "input",
    );
    if (field.type === "select")
      options(input, [["", "Choose…"], ...field.options.map((v) => [v, v])]);
    else if (input.tagName === "INPUT") input.type = field.type;
    input.required = !!field.required;
    if (field.type === "number") input.step = "any";
    if (field.type !== "number") input.maxLength = 16000;
    input.name = field.name;
    input.oninput = () => {
      input.setCustomValidity("");
      edited();
    };
    if (field.type === "email") {
      input.autocomplete = "email";
      input.spellcheck = false;
    }
    lab.append(input);
    $("#fields").append(lab);
    inputFields.push(input);
  }
  const send = $("button[type=submit]");
  send.textContent = d.live ? "Send to agent" : "Download response";
  $("#answer").onkeydown = (e) => {
    if ((e.ctrlKey || e.metaKey) && e.key === "Enter")
      $("#answer").requestSubmit();
  };
  $("#answer").onsubmit = async (e) => {
    e.preventDefault();
    if (send.disabled) return;
    for (const control of inputFields) {
      if (
        control.required &&
        (control.type === "text" || control.type === "textarea") &&
        !control.value.trim()
      ) {
        control.setCustomValidity("Enter a value.");
        control.reportValidity();
        return;
      }
    }
    const answers = Object.fromEntries(
      inputFields.map((v) => [
        v.name,
        v.type === "checkbox"
          ? v.checked
          : v.type === "number" && v.value !== ""
            ? v.valueAsNumber
            : v.value,
      ]),
    );
    const result = {
      version: 1,
      mode: ui.view,
      rows: [...selected].map((i) => rows[i].data),
      indices: [...selected],
      changes: [...changes.values()],
      answers,
    };
    const compact = {
      version: 1,
      mode: ui.view,
      indices: result.indices,
      answers,
      edits: result.changes.map(({ index, before, after }) => ({
        index,
        updates: Object.fromEntries(
          Object.keys(before)
            .filter((k) => before[k] !== after[k])
            .map((k) => [k, after[k]]),
        ),
      })),
    };
    const body = d.live
      ? JSON.stringify(compact)
      : JSON.stringify(result, null, 2);
    send.disabled = true;
    try {
      if (d.live) {
        status.textContent = "Sending…";
        const res = await fetch(location.pathname, {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body,
        });
        if (!res.ok) {
          if (res.status === 400) {
            status.textContent =
              "Check the submitted fields and changes, then try again.";
            send.disabled = false;
            return;
          }
          throw Error();
        }
        status.textContent = "Response sent to the agent.";
        for (const input of document.querySelectorAll(
          "input,textarea,button,select",
        ))
          input.disabled = true;
      } else {
        const a = el("a");
        a.download = "kreida-response.json";
        a.href = URL.createObjectURL(
          new Blob([body], { type: "application/json" }),
        );
        a.click();
        setTimeout(() => URL.revokeObjectURL(a.href), 1000);
        status.textContent = "Response saved as kreida-response.json.";
        send.disabled = false;
      }
      dirty = false;
    } catch {
      status.textContent =
        "Delivery unconfirmed. Check the command before retrying or save a copy.";
      if (!$("#save-copy")) {
        const save = btn("Download response", () => {
          d.live = false;
          $("#answer").requestSubmit();
          d.live = true;
        });
        save.id = "save-copy";
        send.after(save);
      }
      send.disabled = false;
    }
  };
  actions.hidden = true;
  restore();
  summary();
})();
