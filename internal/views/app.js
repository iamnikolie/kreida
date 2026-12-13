(() => {
  "use strict";
  const $ = (q) => document.querySelector(q),
    d = JSON.parse($("#data").textContent);
  let pages = d.pages;
  const blocks = new Map(pages.flatMap((p) => p.blocks.map((b) => [b.id, b]))),
    labels = new Map(pages.flatMap((p) => p.blocks.map((b) => [b.id, p.id])));
  const live = d.mode !== "file" && /^https?:$/.test(location.protocol),
    storeKey = "kreida:app:" + d.session + ":" + d.revision;
  let persisted = false,
    stale = false,
    sending = false,
    dirty = false,
    done = false,
    shownPage,
    timer,
    restored = false;
  const fmt = new Intl.NumberFormat(undefined, { maximumFractionDigits: 2 }),
    dateFmt = new Intl.DateTimeFormat(undefined, {
      month: "short",
      day: "numeric",
      year: "numeric",
      timeZone: "UTC",
    });
  const str = (v) =>
    v == null ? "—" : typeof v === "object" ? JSON.stringify(v) : String(v);
  const pretty = (v) => (typeof v === "number" ? fmt.format(v) : str(v));
  function el(tag, txt, cls) {
    const t = document.createElement(tag);
    if (txt != null) t.textContent = txt;
    if (cls) t.className = cls;
    return t;
  }
  function box(cls, ...children) {
    const t = el("div", null, cls);
    t.append(...children);
    return t;
  }
  function btn(name, fn, cls) {
    const t = el("button", name, cls);
    t.type = "button";
    t.onclick = fn;
    return t;
  }
  const symbols = {
    up: "M5 12l7-7 7 7M12 5v15",
    down: "M5 12l7 7 7-7M12 19V4",
    adjust: "M4 7h3m5 0h8M4 17h8m5 0h3M7 5h5v4H7zM12 15h5v4h-5z",
    funnel: "M3 5h18l-7 8v5l-4 2v-7z",
    overview: "M3 3h7v7H3z M14 3h7v7h-7z M3 14h7v7H3z M14 14h7v7h-7z",
    runs: "M4 20V10m6 10V4m6 16v-6m5 6H2",
    signals: "M10 4H3v7l9 9 8-8-9-8z M7 8h.1",
    review: "M9 5H5v16h14V5h-4 M9 3h6v4H9z M8 14l3 3 5-6",
    moon: "M20.9 13A9 9 0 0 1 11 3a9 9 0 1 0 9.9 10Z",
    sun: "M12 2v2m0 16v2M2 12h2m16 0h2M5 5l1 1m12 12 1 1M5 19l1-1M18 6l1-1 M17 12a5 5 0 1 1-10 0 5 5 0 1 1 10 0",
    arrow: "M4 12h16m-7-7 7 7-7 7",
    right: "M9 6l6 6-6 6",
    left: "M15 6l-6 6 6 6",
    close: "M6 6l12 12M6 18 18 6",
    download: "M12 3v12m-5-5 5 5 5-5M4 15v5h16v-5",
    live: "M5 5a10 10 0 0 0 0 14M19 5a10 10 0 0 1 0 14M8 8a6 6 0 0 0 0 8m8-8a6 6 0 0 1 0 8M12 11v2",
  };
  function svg(tag, attrs) {
    const t = document.createElementNS("http://www.w3.org/2000/svg", tag);
    for (const [k, v] of Object.entries(attrs)) t.setAttribute(k, v);
    return t;
  }
  function icon(name) {
    const s = svg("svg", {
      viewBox: "0 0 24 24",
      width: 18,
      height: 18,
      fill: "none",
      stroke: "currentColor",
      "stroke-linecap": "round",
      "stroke-linejoin": "round",
      "stroke-width": 1.8,
      "aria-hidden": true,
    });
    s.append(svg("path", { d: symbols[name] || symbols.overview }));
    return s;
  }
  function iconButton(name, txt, fn) {
    const t = btn("", fn, "icon");
    t.append(icon(name));
    t.setAttribute("aria-label", txt);
    t.title = txt;
    return t;
  }
  function theme(light) {
    document.documentElement.classList.toggle("light", light);
    $("meta[name=theme-color]").content = getComputedStyle(
      document.documentElement,
    )
      .getPropertyValue("--bg")
      .trim();
    $("#theme").replaceChildren(icon(light ? "moon" : "sun"));
    $("#theme").title = light ? "Use dark theme" : "Use light theme";
  }
  theme(false);
  $("#theme").onclick = () =>
    theme(!document.documentElement.classList.contains("light"));
  document.title = d.title + " · Kreida";
  $("#name").textContent = d.title;
  $("#mode").append(
    icon(live ? "live" : "download"),
    live ? "Live" : "Offline",
  );
  $("#context").textContent = d.context || "Kreida · Local workspace";
  const notice = $(".notice");
  function notify(msg, ...buttons) {
    notice.hidden = false;
    notice.replaceChildren(el("span", msg), ...buttons);
  }
  function clearNotice() {
    if (!stale) notice.hidden = true;
  }
  function blank() {
    return { revision: d.revision, selected: {}, edits: [], answers: {} };
  }
  let state = blank();
  const stack = [];
  const own = (o, k) => (Object.hasOwn(o, k) ? o[k] : undefined);
  function put(o, k, v) {
    Object.defineProperty(o, k, {
      value: v,
      enumerable: true,
      writable: true,
      configurable: true,
    });
  }
  function setupForms() {
    for (const b of blocks.values())
      if (b.kind === "form" && !own(state.answers, b.id)) {
        put(
          state.answers,
          b.id,
          Object.fromEntries(
            b.columns.map((c) => [c.key, c.edit === "checkbox" ? false : ""]),
          ),
        );
      }
  }
  setupForms();
  if (d.initial) {
    const { action, ...initial } = d.initial;
    state = initial;
    dirty = restored = true;
  } else if (d.session)
    try {
      const saved = JSON.parse(localStorage.getItem(storeKey));
      if (
        saved &&
        saved.revision === d.revision &&
        Array.isArray(saved.edits) &&
        saved.selected &&
        saved.answers
      ) {
        state = saved;
        setupForms();
        restored = true;
        dirty = true;
      }
    } catch {
      notify(
        "Draft storage unavailable. Download your answers before closing.",
      );
    }
  function sync() {
    const n = Object.values(state.selected).reduce((a, v) => a + v.length, 0);
    $("#changes").textContent =
      n +
      " selected · " +
      state.edits.length +
      " edited" +
      (dirty ? (d.session ? " · Draft" : " · Unsaved") : "");
    if (d.session)
      try {
        if (dirty) {
          localStorage.setItem(storeKey, JSON.stringify(state));
          persisted = true;
        } else {
          localStorage.removeItem(storeKey);
          persisted = false;
        }
      } catch {
        persisted = false;
        notify("Storage unavailable. Save a local copy.");
      }
  }
  function change(mutator, remember = true) {
    if (remember) {
      stack.push(structuredClone(state));
      if (stack.length > 20) stack.shift();
    }
    mutator();
    dirty = true;
    clearNotice();
    sync();
    const undo = $("#undo");
    if (undo) undo.hidden = !stack.length;
  }
  function row(b, i) {
    const patch = state.edits.find((x) => x.id === b.id && x.index === i);
    return { ...b.rows[i], ...patch?.values };
  }
  function patchMany(b, indices, values) {
    const local = new Map(),
      rest = [];
    for (const entry of state.edits) {
      if (entry.id === b.id) local.set(entry.index, entry);
      else rest.push(entry);
    }
    for (const i of indices) {
      const item = local.get(i) || { id: b.id, index: i, values: {} };
      for (const [k, v] of Object.entries(values)) {
        if (v === b.rows[i][k]) delete item.values[k];
        else put(item.values, k, v);
      }
      if (Object.keys(item.values).length) local.set(i, item);
      else local.delete(i);
    }
    state.edits = rest.concat([...local.values()]);
  }
  function selection(b) {
    return own(state.selected, b.id) || [];
  }
  function setSelected(b, ids, on) {
    const s = new Set(selection(b));
    for (const i of ids) on ? s.add(i) : s.delete(i);
    put(state.selected, b.id, [...s]);
  }
  const modal = $("dialog");
  function popup(title) {
    const header = el("h2", title);
    header.id = "modalTitle";
    const area = box("body");
    $("#modal").replaceChildren(
      box(
        "blockHead",
        header,
        iconButton("close", "Close", () => modal.close()),
      ),
      area,
    );
    modal.showModal();
    return area;
  }
  function confirmAction(title, text, label, fn) {
    const host = popup(title);
    host.append(
      el("p", text),
      box(
        "tools",
        btn("Cancel", () => modal.close()),
        btn(
          label,
          () => {
            modal.close();
            fn();
          },
          "primary",
        ),
      ),
    );
  }
  function download(data) {
    saveFile(
      new Blob([JSON.stringify(data, null, 2)], { type: "application/json" }),
      "kreida-review.json",
    );
  }
  function saveFile(blob, name) {
    const link = el("a");
    link.href = URL.createObjectURL(blob);
    link.download = name;
    link.click();
    setTimeout(() => URL.revokeObjectURL(link.href), 4000);
  }
  const urlState = () => new URLSearchParams(location.hash.slice(1));
  function go(params, push = true) {
    const u = new URL(location.href);
    u.hash = new URLSearchParams(params);
    history[push ? "pushState" : "replaceState"](null, "", u);
    render();
  }
  function hashPage() {
    return pages.find((p) => p.id === urlState().get("page")) || pages[0];
  }
  function link(p, label, cls) {
    const a = el("a", label, cls);
    a.href = "#page=" + encodeURIComponent(p.id);
    return a;
  }
  function navigate(b, x) {
    reportFor(blocks.get(b.link)).drill = [];
    go({
      page: labels.get(b.link),
      section: b.link,
      from: b.id,
      group: str(x),
    });
    document
      .getElementById("block-" + b.link)
      ?.scrollIntoView({ block: "start" });
  }
  function check(label, on, fn) {
    const t = el("input");
    t.type = "checkbox";
    t.checked = on;
    t.setAttribute("aria-label", label);
    t.onchange = () => fn(t.checked);
    const wrap = el("label", null, "check");
    wrap.append(t);
    return wrap;
  }
  function label(c) {
    return c.label || c.key;
  }
  function field(c, v, fn) {
    const wrap = el("label", label(c) + (c.required ? " *" : ""));
    const input = el(
      c.edit === "select"
        ? "select"
        : c.edit === "textarea"
          ? "textarea"
          : "input",
    );
    if (c.edit === "select")
      input.replaceChildren(
        new Option("Choose…", ""),
        ...c.options.map((o) => new Option(o, o)),
      );
    else if (input.tagName === "INPUT") input.type = c.edit;
    input.name = c.key;
    input.required = c.required;
    if (c.edit === "number") {
      input.step = "any";
      input.min = -Number.MAX_SAFE_INTEGER;
      input.max = Number.MAX_SAFE_INTEGER;
    } else if (c.edit !== "checkbox") input.maxLength = 16000;
    if (c.edit === "checkbox") input.checked = !!v;
    else input.value = v ?? "";
    if (c.edit === "email") {
      input.autocomplete = "email";
      input.spellcheck = false;
    }
    const error = el("small", null, "error");
    input.oninput = () => {
      input.setCustomValidity("");
      error.textContent = "";
      const value =
        c.edit === "checkbox"
          ? input.checked
          : c.edit === "number" && input.value !== ""
            ? input.valueAsNumber
            : input.value;
      fn(value);
    };
    input.oninvalid = () => {
      error.textContent = input.validationMessage;
    };
    wrap.append(input, error);
    return wrap;
  }
  function validInputs(root) {
    for (const input of root.querySelectorAll("input,textarea,select")) {
      if (
        input.required &&
        ["textarea", "text"].includes(input.type) &&
        !input.value.trim()
      )
        input.setCustomValidity("Enter a value.");
      if (
        input.type === "number" &&
        Math.abs(input.valueAsNumber) > Number.MAX_SAFE_INTEGER
      )
        input.setCustomValidity("Use a smaller number.");
      if (!input.reportValidity()) {
        input.focus();
        return false;
      }
    }
    return true;
  }
  function edit(b, indices) {
    const many = indices.length > 1,
      first = row(b, indices[0]);
    const target = popup(
      many ? "Edit " + indices.length + " rows" : str(first[b.columns[0].key]),
    );
    const controls = el("form", null, "fields"),
      values = Object.create(null),
      list = el("dl");
    for (const c of b.columns) {
      if (c.edit) {
        const entry = field(c, many ? "" : first[c.key], (v) => {
          values[c.key] = v;
        });
        if (many) {
          const input = entry.querySelector("input,select,textarea");
          input.disabled = true;
          const enable = check("Update " + label(c), false, (on) => {
            input.disabled = !on;
            if (!on) delete values[c.key];
            else input.oninput();
          });
          controls.append(box("pair", enable, entry));
        } else controls.append(entry);
      } else if (!many)
        list.append(el("dt", label(c)), el("dd", pretty(first[c.key])));
    }
    if (list.children.length) target.append(list);
    if (controls.children.length) {
      const save = btn("Apply edits", null, "primary");
      save.type = "submit";
      controls.onsubmit = (e) => {
        e.preventDefault();
        if (!validInputs(controls)) return;
        if (Object.keys(values).length)
          change(() => {
            patchMany(b, indices, values);
          });
        modal.close();
        render();
      };
      controls.append(
        box(
          "tools",
          btn("Cancel", () => modal.close()),
          save,
        ),
      );
      target.append(controls);
    }
  }
  function reviewRequired() {
    for (const b of blocks.values())
      if (b.kind === "form") {
        const invalid = b.columns.find((c) => {
          const v = state.answers[b.id][c.key];
          if (
            c.edit === "number" &&
            v !== "" &&
            Math.abs(v) > Number.MAX_SAFE_INTEGER
          )
            return true;
          if (c.required && (c.edit === "checkbox" ? !v : !str(v).trim()))
            return true;
          if (c.edit === "email" && v && !/^[^@\s]+@[^@\s]+$/.test(v))
            return true;
          return false;
        });
        if (invalid) {
          if (shownPage !== labels.get(b.id)) go({ page: labels.get(b.id) });
          const form = document.getElementById("block-" + b.id);
          validInputs(form);
          return false;
        }
      }
    return [...document.querySelectorAll("#grid .fields")].every(validInputs);
  }
  async function send(a, offline = false) {
    if (sending || done || layout.active || !reviewRequired()) return;
    if (a.confirm && !offline) {
      confirmAction(a.label, a.confirm, a.label, () => deliver(a, false));
      return;
    }
    await deliver(a, offline);
  }
  async function deliver(a, offline) {
    if (sending || done) return;
    const body = { ...state, action: a.id };
    if (new Blob([JSON.stringify(body)]).size > 8 * 1024 * 1024) {
      notify(
        "Response exceeds 8 MiB. Reduce the selection or shorten large edits.",
      );
      return;
    }
    if (!live || offline) {
      download(body);
      dirty = false;
      sync();
      notify("Review downloaded. No source data changed.");
      return;
    }
    if (stale) {
      notify(
        "Source changed. Download this draft or load the new version.",
        btn("Download draft", () => download(body)),
        btn("Load update", reload),
      );
      return;
    }
    sending = true;
    const grid = $("#grid");
    grid.inert = true;
    $("#commands").inert = true;
    notify("Sending review…");
    try {
      const res = await fetch(location.pathname, {
        method: "POST",
        headers: {
          "Content-Type": "application/json",
          "If-Match": '"' + d.revision + '"',
        },
        body: JSON.stringify(body),
        signal: AbortSignal.timeout(15000),
      });
      if (!res.ok) {
        if (res.status === 409) stale = true;
        if (res.status === 422 || res.status === 503) {
          notify(
            res.status === 422
              ? "Action failed. Check the command before retrying."
              : "Source unavailable. Keep your draft and try again later.",
            btn("Download draft", () => download(body)),
          );
          return;
        }
        if (res.status === 400) {
          notify("Check the entered values and required fields.");
          return;
        }
        throw Error();
      }
      dirty = false;
      sync();
      stack.length = 0;
      done = d.mode === "wait";
      if (!done) {
        state = blank();
        setupForms();
        render();
      }
      notify(
        "Review sent to the agent.",
        ...(done && layout.changed ? [btn("Export YAML", exportLayout)] : []),
      );
    } catch {
      notify(
        stale
          ? "Source changed. Your edits are still here."
          : "Delivery unconfirmed. Check the command before retrying.",
        btn("Download draft", () => download(body)),
        ...(stale ? [btn("Load update", reload)] : []),
      );
    } finally {
      sending = false;
      grid.inert = done;
      $("#commands").inert = done;
    }
  }
  function reload() {
    dirty = false;
    location.reload();
  }
  function commandBar(p) {
    const bar = $("#commands");
    bar.replaceChildren();
    showLayout();
    if (layout.active) {
      bar.append(
        btn("Done", () => setLayout(false)),
        btn("Export YAML", exportLayout, "primary"),
      );
      return;
    }
    const undo = btn("Undo", () => {
      const answers = state.answers;
      state = stack.pop();
      state.answers = answers;
      dirty = true;
      render();
    });
    undo.id = "undo";
    undo.hidden = !stack.length;
    bar.append(undo);
    if (layout.changed) bar.append(btn("Export YAML", exportLayout));
    const finish = pages.find((page) =>
      page.blocks.some((b) => b.kind === "form"),
    );
    if (finish && p !== finish) {
      const a = link(finish, "Review changes", "button primary");
      a.append(icon("arrow"));
      bar.append(a);
    } else {
      d.actions.forEach((a, i) => {
        const t = btn(
          a.label,
          () => send(a),
          i === d.actions.length - 1 ? "primary" : "",
        );
        if (!live && i === d.actions.length - 1) t.append(icon("download"));
        bar.append(t);
      });
    }
  }
  function stats(b, host) {
    host.classList.add("strip");
    for (const r of b.rows) {
      const value = box(
        "value",
        el("span", pretty(r.value), r.status === "good" ? "good" : ""),
      );
      if (r.unit) value.append(el("small", r.unit));
      host.append(
        box(
          "stat",
          el("div", r.label, "key"),
          value,
          el("div", r.detail, "hint"),
        ),
      );
    }
  }
  function paired(b, host) {
    const list = box("paired");
    for (const r of b.rows) {
      const maximum = Math.max(1, r.before, r.after);
      const delta = r.after - r.before;
      const title = box(
        "pair",
        el("span", r.label),
        el(
          "strong",
          (delta > 0 ? "+" : "") + pretty(delta) + (r.unit ? " " + r.unit : ""),
        ),
      );
      const unit = box("duo", title);
      for (const [k, v] of [
        [r.from || "Baseline", r.before],
        [r.to || "Batch", r.after],
      ]) {
        const i = el("i");
        i.style.width = (100 * v) / maximum + "%";
        unit.append(
          box("meter", el("small", k), box("track", i), el("small", pretty(v))),
        );
      }
      list.append(unit);
    }
    host.append(list);
  }
  function bars(b, host) {
    const max = Math.max(1, ...b.rows.map((r) => Math.abs(r.value))),
      list = box("barlist");
    for (const r of b.rows) {
      const item = b.link
        ? btn("", () => navigate(b, r.label), "rank")
        : box("rank");
      const fill = el("i");
      fill.style.width = (Math.abs(r.value) * 100) / max + "%";
      item.append(
        box(
          "pair",
          el("span", r.label),
          el("strong", pretty(r.value) + (b.unit ? " " + b.unit : "")),
        ),
        box("track", fill),
      );
      list.append(item);
    }
    host.append(list);
  }
  function trend(b, host, head) {
    const series = b.columns.slice(1),
      legend = box("legend");
    for (const c of series) {
      const t = el("span");
      t.append(el("i"), label(c));
      legend.append(t);
    }
    head.append(legend);
    const plot = box("plot"),
      foot = box("chartfoot");
    const rows = b.rows,
      keys = rows.map((r) => str(r[b.columns[0].key]));
    let pos = rows.length - 1;
    const values = rows.flatMap((r) => series.map((c) => r[c.key]));
    const lo = Math.min(0, ...values),
      hi = Math.max(0, ...values);
    const step = Math.pow(10, Math.floor(Math.log10((hi - lo || 1) / 4)));
    const max = Math.ceil(hi / step) * step || (!lo ? 1 : 0),
      min = Math.floor(lo / step) * step;
    const large = window.matchMedia("(min-width:721px)").matches;
    const width = large ? 660 : 310,
      left = 44,
      right = width - 20,
      top = 12,
      bottom = 168;
    const chart = svg("svg", {
      viewBox: "0 0 " + width + " 200",
      preserveAspectRatio: "none",
      role: "img",
      "aria-label": b.title,
    });
    const x = (i) =>
        rows.length === 1
          ? (left + right) / 2
          : left + ((right - left) * i) / (rows.length - 1),
      y = (v) => bottom - ((v - min) / (max - min)) * (bottom - top);
    function line(a, z, c, e, style) {
      const l = svg("line", { x1: a, y1: z, x2: c, y2: e, class: style });
      chart.append(l);
      return l;
    }
    function text(x, y, value, anchor) {
      const t = svg("text", { x, y, "text-anchor": anchor });
      t.textContent = value;
      chart.append(t);
    }
    for (let i = 0; i < 5; i++) {
      const n = min + ((max - min) * i) / 4;
      line(left, y(n), right, y(n), "gridline");
      text(
        left - 8,
        y(n) + 4,
        new Intl.NumberFormat(undefined, {
          notation: "compact",
          maximumFractionDigits: 1,
        }).format(n),
        "end",
      );
    }
    const sameYear = keys.every(
      (k) =>
        /^\d{4}-\d{2}-\d{2}$/.test(k) && k.slice(0, 4) === keys[0].slice(0, 4),
    );
    const abbreviate = (k) =>
      sameYear ? k.slice(5) : Array.from(k).slice(0, 10).join("");
    const longest = Math.max(...keys.map((k) => abbreviate(k).length));
    const ticks = Math.min(
      rows.length,
      large ? 7 : 4,
      Math.max(2, 1 + Math.floor((right - left) / (1.5 * (9 * longest + 10)))),
    );
    for (let j = 0; j < ticks; j++) {
      const i = Math.round((j * (rows.length - 1)) / Math.max(ticks - 1, 1));
      text(
        x(i),
        193,
        abbreviate(keys[i]),
        ticks === 1
          ? "middle"
          : j === ticks - 1
            ? "end"
            : j === 0
              ? "start"
              : "middle",
      );
    }
    const guide = line(0, top, 0, bottom, "hover");
    const dots = series.map((c, j) => {
      const kind = series.length > 1 && !j ? "alt" : "line";
      chart.append(
        svg("polyline", {
          points: rows.map((r, i) => x(i) + "," + y(r[c.key])).join(" "),
          class: kind,
          fill: "none",
          "stroke-width": 2.5,
          "stroke-linejoin": "round",
          "stroke-linecap": "round",
          "stroke-dasharray": kind === "alt" ? "6 5" : "none",
          "vector-effect": "non-scaling-stroke",
        }),
      );
      const dot = svg("circle", { r: 4.5, class: "dot " + kind });
      chart.append(dot);
      return dot;
    });
    const readout = el("b");
    readout.setAttribute("aria-live", "polite");
    function inspect(i) {
      pos = Math.max(0, Math.min(rows.length - 1, i));
      guide.setAttribute("x1", x(pos));
      guide.setAttribute("x2", x(pos));
      dots.forEach((dot, j) => {
        dot.setAttribute("cx", x(pos));
        dot.setAttribute("cy", y(rows[pos][series[j].key]));
      });
      readout.textContent =
        (rows[pos].detail || keys[pos]) +
        "   ·   " +
        series
          .map(
            (c) =>
              label(c) +
              " " +
              pretty(rows[pos][c.key]) +
              (b.unit ? " " + b.unit : ""),
          )
          .join("   ·   ");
    }
    inspect(pos);
    chart.onpointermove = (e) => {
      const rect = chart.getBoundingClientRect();
      if (!rect.width) return;
      inspect(
        Math.round(
          ((((e.clientX - rect.left) / rect.width) * width - left) /
            (right - left)) *
            (rows.length - 1),
        ),
      );
    };
    const actions = box(
      "tools",
      iconButton("left", "Previous point", () => inspect(pos - 1)),
      iconButton("right", "Next point", () => inspect(pos + 1)),
    );
    if (b.link) actions.append(btn("Inspect", () => navigate(b, keys[pos])));
    foot.append(readout, actions);
    plot.append(chart);
    host.classList.add("trend");
    host.append(plot, foot);
  }
  /*LAYOUT*/
  /*ANALYSIS*/
  function table(b, host, head) {
    const params = urlState(),
      active = params.get("section") === b.id;
    const filter = active ? params.get("group") : null;
    const lookup =
      [...blocks.values()].find(
        (x) => x.link === b.id && x.id === params.get("from"),
      ) || [...blocks.values()].find((x) => x.link === b.id);
    const key = active ? params.get("sort") : null,
      desc = active && params.get("desc") === "1";
    const tools = box("tools"),
      search = el("input");
    search.type = "search";
    search.name = "search";
    search.placeholder = "Search rows…";
    search.value = active ? params.get("q") || "" : "";
    search.setAttribute("aria-label", "Search " + b.title);
    const update = (patch, push = true) => {
      const u = active ? urlState() : new URLSearchParams({ page: shownPage });
      u.set("section", b.id);
      u.delete("offset");
      for (const [k, v] of Object.entries(patch)) {
        if (v == null || v === "") u.delete(k);
        else u.set(k, v);
      }
      go(u, push);
    };
    search.oninput = () => {
      const pos = search.selectionStart;
      update({ q: search.value }, false);
      const input = document
        .getElementById("block-" + b.id)
        .querySelector("input[type=search]");
      input.focus({ preventScroll: true });
      input.setSelectionRange(pos, pos);
    };
    tools.append(search);
    const picked = selection(b),
      set = new Set(picked);
    if (filter !== null && lookup)
      tools.prepend(btn(filter + " ×", () => update({ group: null })));
    if (picked.length) {
      if (b.columns.some((c) => c.edit))
        tools.append(btn("Edit " + picked.length, () => edit(b, picked)));
      tools.append(
        btn("Clear selection", () => {
          change(() => put(state.selected, b.id, []));
          render();
        }),
      );
    }
    head.append(tools);
    addReportTools(b, tools, host, update);
    const { patches, items } = reportData(b);
    const needle = search.value.toLowerCase().trim();
    const list = items.filter(
      ({ r }) =>
        (filter === null || !lookup || str(r[lookup.match]) === filter) &&
        (!needle ||
          b.columns.some((c) => str(r[c.key]).toLowerCase().includes(needle))),
    );
    if (key && b.columns.some((c) => c.key === key)) {
      const compare = new Intl.Collator(undefined, { numeric: true });
      list.sort(
        ({ r: a }, { r: b }) =>
          (desc ? -1 : 1) *
          (typeof a[key] === "number" && typeof b[key] === "number"
            ? a[key] - b[key]
            : compare.compare(str(a[key]), str(b[key]))),
      );
    }
    const report = reportFor(b);
    if (list.length && report.pivot)
      pivotView(report.pivot, b, list, host, (filters) => {
        report.drill = filters;
        update({});
      });
    const size = 12,
      offset = Math.min(
        Math.max(
          0,
          Math.floor((active ? Number(params.get("offset")) || 0 : 0) / size) *
            size,
        ),
        Math.max(0, Math.floor((list.length - 1) / size) * size),
      );
    const part = list.slice(offset, offset + size);
    if (!part.length) {
      const empty = box(
        "empty",
        el("p", "No matching rows."),
        btn("Clear filters", () => {
          reports.delete(b.id);
          update({ q: null, group: null });
        }),
      );
      host.append(empty);
      return;
    }
    const t = el("table"),
      tr = t.createTHead().insertRow();
    const all = el("th"),
      toggle = check(
        "Select this page",
        part.every((x) => set.has(x.i)),
        (v) => {
          change(() =>
            setSelected(
              b,
              part.map((x) => x.i),
              v,
            ),
          );
          render();
        },
      );
    toggle.firstChild.indeterminate =
      part.some((x) => set.has(x.i)) && !toggle.firstChild.checked;
    all.append(toggle);
    tr.append(all);
    for (const c of b.columns) {
      const td = el("th"),
        sorted = c.key === key;
      td.scope = "col";
      if (sorted)
        td.setAttribute("aria-sort", desc ? "descending" : "ascending");
      if (c.format === "number") td.className = "number";
      td.append(
        btn(label(c) + (sorted ? (desc ? " ↓" : " ↑") : ""), () =>
          update({ sort: c.key, desc: sorted && !desc ? "1" : null }),
        ),
      );
      tr.append(td);
    }
    tr.append(el("th"));
    const tbody = t.createTBody();
    for (const { r, i } of part) {
      const tr = tbody.insertRow(),
        title = pretty(r[b.columns[0].key]);
      tr.insertCell().append(
        check("Select " + title, set.has(i), (on) => {
          change(() => setSelected(b, [i], on));
          render();
        }),
      );
      b.columns.forEach((c, j) => {
        const td = tr.insertCell(),
          v = r[c.key],
          txt = pretty(v);
        if (!j) {
          td.append(btn(txt, () => edit(b, [i]), "bare"));
          if (patches.has(i)) td.append(el("small", " · Edited", "good"));
        } else {
          td.dataset.key = label(c);
          if (c.format === "status")
            td.append(
              el(
                "span",
                txt,
                "tag " +
                  (/^(pass|passed|ready|keep|reviewed|good|complete)$/i.test(
                    txt,
                  )
                    ? "good"
                    : /^(fail|failed|reject|blocked)$/i.test(txt)
                      ? "bad"
                      : "warn"),
              ),
            );
          else {
            td.textContent = txt;
            if (c.format === "number") td.className = "number";
          }
        }
      });
      tr.insertCell().append(
        iconButton("right", "Open " + title, () => edit(b, [i])),
      );
    }
    const previous = btn("Previous", () => update({ offset: offset - size })),
      next = btn("Next", () => update({ offset: offset + size }));
    previous.disabled = offset === 0;
    next.disabled = offset + size >= list.length;
    const pager = box(
      "pager",
      el(
        "small",
        offset +
          1 +
          "–" +
          (offset + part.length) +
          " of " +
          fmt.format(list.length) +
          (picked.length ? " · " + picked.length + " selected" : ""),
      ),
    );
    if (list.length > size) pager.append(box("tools", previous, next));
    host.append(box("gridbox", t), pager);
  }
  function board(b, host, head) {
    const group = b.columns.find((c) => c.key === b.group),
      lanes = box("lanes");
    const u = urlState(),
      page = Math.max(
        0,
        Math.min(
          Math.floor((b.rows.length - 1) / 48),
          Number(u.get("board-" + b.id)) || 0,
        ),
      );
    const goto = (v) => {
      u.set("board-" + b.id, v);
      go(u);
    };
    if (b.rows.length > 48) {
      const a = btn("Previous", () => goto(page - 1)),
        z = btn("Next", () => goto(page + 1));
      a.disabled = page <= 0;
      z.disabled = (page + 1) * 48 >= b.rows.length;
      head.append(box("tools", a, el("small", "Page " + (page + 1)), z));
    }
    const selected = new Set(selection(b));
    const rows = b.rows
      .slice(page * 48, page * 48 + 48)
      .map((_, j) => ({ r: row(b, page * 48 + j), i: page * 48 + j }));
    for (const option of group.options) {
      const lane = box("lane"),
        items = rows.filter(({ r }) => r[b.group] === option);
      lane.append(
        box("pair", el("h3", option), el("small", fmt.format(items.length))),
      );
      for (const { r, i } of items) {
        const name = pretty(r[b.columns[0].key]),
          move = el("select");
        move.setAttribute("aria-label", "Move " + name);
        move.replaceChildren(...group.options.map((o) => new Option(o, o)));
        move.value = option;
        move.onchange = () => {
          change(() => patchMany(b, [i], { [b.group]: move.value }));
          render();
        };
        const t = box(
          "ticket",
          box(
            "rowname",
            btn(name, () => edit(b, [i]), "bare"),
            check("Select " + name, selected.has(i), (v) => {
              change(() => setSelected(b, [i], v));
              render();
            }),
          ),
        );
        for (const c of b.columns.slice(1))
          if (c.key !== b.group)
            t.append(el("div", label(c) + " · " + pretty(r[c.key]), "hint"));
        t.append(move);
        lane.append(t);
      }
      lanes.append(lane);
    }
    host.append(lanes);
  }
  function extras(b, host) {
    const list = box(b.kind);
    if (b.kind === "form") {
      list.className = "fields";
      for (const c of b.columns)
        list.append(
          field(c, state.answers[b.id][c.key], (v) =>
            change(() => put(state.answers[b.id], c.key, v), false),
          ),
        );
    }
    const rows =
      b.kind === "calendar"
        ? [...b.rows].sort((a, b) => a.date.localeCompare(b.date))
        : b.rows;
    for (const r of rows) {
      switch (b.kind) {
        case "timeline":
        case "text":
        case "calendar": {
          const item = box("item");
          if (b.kind === "calendar")
            item.append(
              el("time", dateFmt.format(new Date(r.date + "T00:00:00Z"))),
            );
          const body = box("copy", el("strong", r.label));
          if (r.detail) body.append(el("p", r.detail, "hint detail"));
          item.append(body);
          if (r.value != null)
            item.append(
              el(
                "span",
                pretty(r.value),
                r.status === "good" ? "good" : "muted",
              ),
            );
          list.append(item);
          break;
        }
        case "tree": {
          const t = el("details");
          t.append(el("summary", r.label));
          for (const child of Array.isArray(r.children)
            ? r.children
            : [r.detail])
            t.append(el("p", str(child), "muted"));
          list.append(t);
          break;
        }
        case "diff":
          list.append(
            box(
              "before",
              el("small", r.from || "Before"),
              el("pre", str(r.before)),
            ),
            box(
              "after",
              el("small", r.to || "After"),
              el("pre", str(r.after), "after"),
            ),
          );
          break;
        case "gallery": {
          const img = el("img");
          img.width = 720;
          img.height = 480;
          img.loading = "lazy";
          img.alt = r.label || "Preview";
          img.src = r.src;
          const open = btn("", () => popup(img.alt).append(img.cloneNode()));
          open.append(img, el("span", img.alt));
          list.append(open);
          break;
        }
      }
    }
    host.append(list);
  }
  function render() {
    cachedSources.clear();
    const p = hashPage(),
      nav = $("nav");
    shownPage = p.id;
    nav.replaceChildren();
    pages.forEach((page, i) => {
      const a = link(page, page.title);
      a.prepend(icon(["overview", "runs", "signals", "review"][i % 4]));
      if (page.id === p.id) a.setAttribute("aria-current", "page");
      nav.append(a);
    });
    $("h1").textContent = p.heading;
    $("#subtitle").textContent = p.hint;
    $("#subtitle").hidden = !p.hint;
    commandBar(p);
    const grid = $("#grid");
    grid.replaceChildren();
    for (const b of p.blocks) {
      const host = el("section", null, "block");
      host.style.setProperty("--span", b.span);
      host.id = "block-" + b.id;
      const copy = box("copy", el("h2", b.title));
      if (b.hint) copy.append(el("p", b.hint, "hint"));
      const head = box("blockHead", copy);
      if (layout.active) host.append(arrangeBar(p, b, p.blocks.indexOf(b)));
      if (b.kind !== "stats" || b.title || b.hint) host.append(head);
      if (!b.rows.length && b.kind !== "form" && b.kind !== "pivot")
        host.append(el("div", "No data yet. Add rows to this block.", "empty"));
      else
        switch (b.kind) {
          case "stats":
            stats(b, host);
            break;
          case "paired":
            paired(b, host);
            break;
          case "bars":
            bars(b, host);
            break;
          case "trend":
            trend(b, host, head);
            break;
          case "pivot":
            pivotBlock(b, host, head);
            break;
          case "table":
            table(b, host, head);
            break;
          case "board":
            board(b, host, head);
            break;
          default:
            extras(b, host);
        }
      grid.append(host);
    }
    cachedSources.clear();
    sync();
  }
  window.onhashchange = () => {
    const prev = shownPage;
    render();
    if (prev !== shownPage) window.scrollTo(0, 0);
  };
  window.onbeforeunload = (ev) => {
    if (layout.changed || (dirty && !done && !persisted)) {
      ev.preventDefault();
      ev.returnValue = true;
    }
  };
  window.onkeydown = (e) => {
    if (modal.open || done || sending || layout.active) return;
    if ((e.metaKey || e.ctrlKey) && e.key === "Enter") {
      e.preventDefault();
      send(d.actions.at(-1));
    }
  };
  const wide = window.matchMedia("(min-width:1001px)");
  function placeTabs() {
    const nav = $("nav");
    if (wide.matches && pages.length <= 4) $("#name").after(nav);
    else $("main").prepend(nav);
  }
  placeTabs();
  wide.addEventListener("change", placeTabs);
  render();
  if (restored)
    notify(
      "Draft restored on this device.",
      btn("Discard draft", () =>
        confirmAction(
          "Discard draft",
          "Clear edits and selections for this version?",
          "Discard",
          () => {
            state = blank();
            setupForms();
            dirty = false;
            stack.length = 0;
            clearNotice();
            render();
          },
        ),
      ),
    );
  if (live && d.mode === "watch") {
    let disconnected = false;
    async function poll() {
      if (stale || done) return;
      try {
        if (document.hidden || sending) return;
        const res = await fetch(location.pathname + "?since=" + d.revision, {
          signal: AbortSignal.timeout(10000),
        });
        if (!res.ok) throw Error();
        if (res.status !== 204) {
          await res.body?.cancel();
          if (
            !dirty &&
            !modal.open &&
            !sending &&
            !layout.active &&
            !layout.changed
          ) {
            reload();
            return;
          }
          stale = true;
          notify(
            "A new version is available. Keep your draft before reloading.",
            btn("Download draft", () => download(state)),
            btn("Load update", reload),
          );
          return;
        }
        if (disconnected) {
          disconnected = false;
          notify("Connected. The current version is up to date.");
        }
      } catch {
        disconnected = true;
        notify(
          "Updates paused. Check the source file and the local command.",
          btn("Download draft", () => download(state)),
        );
      } finally {
        if (!stale) timer = setTimeout(poll, 1200);
      }
    }
    timer = setTimeout(poll, 1200);
  }
})();
