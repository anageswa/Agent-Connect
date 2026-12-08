"use strict";
// AgentLayer web app. No framework, no inline script (strict CSP). All data is
// inserted with textContent, never innerHTML.

const S = { me: null, company: null, page: "dashboard", chat: [], dashboard: null, ledgers: null, draftText: "" };

// ---------- helpers ----------
function el(tag, attrs, ...kids) {
  const svg = ["svg", "g", "rect", "line", "text", "path", "title", "circle", "defs", "linearGradient", "stop"].includes(tag);
  const n = svg ? document.createElementNS("http://www.w3.org/2000/svg", tag) : document.createElement(tag);
  for (const [k, v] of Object.entries(attrs || {})) {
    if (v === undefined || v === null || v === false) continue;
    if (k === "class") n.setAttribute("class", v);
    else if (k.startsWith("on")) n.addEventListener(k.slice(2), v);
    else if (k === "text") n.textContent = v;
    else n.setAttribute(k, v === true ? "" : v);
  }
  for (const c of kids.flat()) if (c !== null && c !== undefined && c !== false) n.append(c instanceof Node ? c : document.createTextNode(String(c)));
  return n;
}
const $ = (s) => document.querySelector(s);
// Money follows the company's region (from its country in Tally): rupees with
// lakh grouping in India, dirhams with Western grouping in the UAE.
function regionCo() { const c = S.me && (S.me.companies || []).find((x) => x.guid === S.company); return (c && c.region) || "IN"; }
const isUAE = () => regionCo() === "AE";
const inrFmt = new Intl.NumberFormat("en-IN", { style: "currency", currency: "INR", maximumFractionDigits: 0 });
const aedFmt = new Intl.NumberFormat("en-US", { maximumFractionDigits: 0 });
const inr = (v) => { v = Math.round(v || 0); return isUAE() ? (v < 0 ? "-AED " : "AED ") + aedFmt.format(Math.abs(v)) : inrFmt.format(v); };
const taxName = () => (isUAE() ? "VAT" : "GST");
function lakh(v) {
  const a = Math.abs(v);
  if (isUAE()) {
    if (a >= 1e6) return "AED " + (v / 1e6).toFixed(2) + "M";
    if (a >= 1e4) return "AED " + (v / 1e3).toFixed(0) + "K";
    return inr(v);
  }
  if (a >= 1e7) return "₹" + (v / 1e7).toFixed(2) + " Cr";
  if (a >= 1e5) return "₹" + (v / 1e5).toFixed(2) + " L";
  return inr(v);
}
function ago(iso) {
  const s = (Date.now() - new Date(iso).getTime()) / 1000;
  if (s < 60) return "just now";
  if (s < 3600) return Math.floor(s / 60) + " min ago";
  if (s < 86400) return Math.floor(s / 3600) + " h ago";
  return new Date(iso).toLocaleDateString("en-IN");
}
const store = {
  get(k) { try { return localStorage.getItem(k); } catch { return null; } },
  set(k, v) { try { localStorage.setItem(k, v); } catch { /* private mode */ } },
};

async function api(path, opts = {}) {
  const init = { method: opts.method || "GET", credentials: "same-origin", headers: { "X-Requested-With": "agentlayer", "X-UI-Lang": uiLang(), "X-Company": S.company || "" } };
  if (opts.body !== undefined) { init.headers["Content-Type"] = "application/json"; init.body = JSON.stringify(opts.body); }
  const r = await fetch(path, init);
  if (r.status === 401 && path !== "/api/login") { S.me = null; render(); throw new Error("please sign in"); }
  if (r.status === 204) return null;
  const data = await r.json().catch(() => ({}));
  if (!r.ok) throw new Error(data.error || ("HTTP " + r.status));
  return data;
}
function q(params) { return new URLSearchParams(Object.fromEntries(Object.entries(params).filter(([, v]) => v))).toString(); }

function table(columns, rows, numeric) {
  return el("div", { class: "scroll" }, el("table", { class: "tbl" },
    el("thead", {}, el("tr", {}, columns.map((c, i) => el("th", { class: numeric && numeric[i] ? "num" : null, scope: "col" }, c)))),
    el("tbody", {}, rows.map((r) => el("tr", {}, r.map((c, i) => el("td", { class: numeric && numeric[i] ? "num" : null }, c)))))));
}

// ---------- theme ----------
function applyTheme() { const t = store.get("theme"); if (t) document.documentElement.setAttribute("data-theme", t); }
// Status bar / browser chrome follows the app theme (native apps never flash a mismatched bar).
function syncThemeColor() {
  const t = document.documentElement.getAttribute("data-theme");
  document.querySelectorAll('meta[name="theme-color"]').forEach((m) => {
    if (!m.dataset.media) m.dataset.media = m.getAttribute("media") || "";
    if (t) { m.removeAttribute("media"); m.setAttribute("content", t === "dark" ? "#0b1020" : "#f6f7f9"); }
    else if (m.dataset.media) m.setAttribute("media", m.dataset.media);
  });
}

// ---------- icons & logo (hand-drawn 24px strokes) ----------
const ICONS = {
  send: "M5 12h13M12 5l7 7-7 7",
  mic: "M12 3a3 3 0 0 0-3 3v6a3 3 0 0 0 6 0V6a3 3 0 0 0-3-3zM5 11a7 7 0 0 0 14 0M12 18v3M8 21h8",
  dashboard: "M3 3h7v7H3zM14 3h7v7h-7zM14 14h7v7h-7zM3 14h7v7H3z",
  ask: "M21 11.5a8.4 8.4 0 0 1-12.2 7.5L3 21l2-5.3A8.5 8.5 0 1 1 21 11.5z",
  cfo: "M3 17l6-6 4 4 8-8M15 7h6v6",
  reports: "M14 3H6a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V9zM14 3v6h6M8 13h8M8 17h5",
  entries: "M9 6h12M9 12h12M9 18h12M4 6h.01M4 12h.01M4 18h.01",
  bankrec: "M3 21h18M5 21V11M10 21V11M14 21V11M19 21V11M2 11l10-7 10 7z",
  quotes: "M20.6 13.4l-7.2 7.2a2 2 0 0 1-2.8 0L3 13V3h10l7.6 7.6a2 2 0 0 1 0 2.8zM7.5 7.5h.01",
  packs: "M21 8l-9-5-9 5v8l9 5 9-5zM3 8l9 5 9-5M12 13v8",
  reminders: "M18 8a6 6 0 1 0-12 0c0 7-3 9-3 9h18s-3-2-3-9M13.7 21a2 2 0 0 1-3.4 0",
  audit: "M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10zM9 12l2 2 4-4",
  usage: "M13 2L3 14h9l-1 8 10-12h-9z",
  settings: "M4 21v-7M4 10V3M12 21v-9M12 8V3M20 21v-5M20 12V3M1 14h6M9 8h6M17 16h6",
  check: "M20 6L9 17l-5-5",
  more: "M4 6h16M4 12h16M4 18h10",
  upload: "M12 16V4M7 9l5-5 5 5M4 20h16",
  bell: "M6 8a6 6 0 0 1 12 0c0 7 3 9 3 9H3s3-2 3-9M10.3 21a1.94 1.94 0 0 0 3.4 0",
};
function icon(name, cls = "ico") {
  return el("svg", { class: cls, viewBox: "0 0 24 24", fill: "none", stroke: "currentColor", "stroke-width": "1.8", "stroke-linecap": "round", "stroke-linejoin": "round", "aria-hidden": "true" },
    el("path", { d: ICONS[name] }));
}
function logoMark(cls) { // stacked layers: the agent layer on top of your books
  return el("svg", { class: cls, viewBox: "0 0 32 32", "aria-hidden": "true" },
    el("rect", { width: 32, height: 32, rx: 8, fill: "#4f46e5" }),
    el("path", { d: "M16 7.5 6.5 12.6 16 17.7l9.5-5.1z", fill: "#ffffff" }),
    el("path", { d: "M6.5 17.2 16 22.3l9.5-5.1", fill: "none", stroke: "#c7d2fe", "stroke-width": "2.2", "stroke-linecap": "round", "stroke-linejoin": "round" }));
}
const brand = () => el("div", { class: "brand" }, logoMark(), el("span", { class: "word no-tr" }, "Agent", el("b", {}, "Layer")));
const initials = (n) => (n || "?").replace(/\(.*?\)/g, "").trim().split(/\s+/).slice(0, 2).map((w) => w[0]).join("").toUpperCase();

function toggleTheme() {
  const cur = document.documentElement.getAttribute("data-theme") || (matchMedia("(prefers-color-scheme: dark)").matches ? "dark" : "light");
  const next = cur === "dark" ? "light" : "dark";
  document.documentElement.setAttribute("data-theme", next); store.set("theme", next); syncThemeColor();
}

// ---------- tooltip ----------
const tip = () => $("#tooltip");
function showTip(e, lines) {
  const t = tip(); t.replaceChildren(...lines.map((l, i) => el("div", {}, i === 0 ? el("b", {}, l) : l))); t.hidden = false;
  const x = Math.min(e.clientX + 14, innerWidth - t.offsetWidth - 8), y = Math.max(8, e.clientY - t.offsetHeight - 10);
  t.style.left = x + "px"; t.style.top = y + "px";
}
function hideTip() { tip().hidden = true; }

// ---------- charts (inline SVG) ----------
// compact axis ticks: ₹0, ₹5L, ₹12.5L, ₹1.2Cr
function tick(v) {
  const t = (x) => String(+x.toFixed(1));
  if (isUAE()) { // AED 0, 250K, 1.5M
    if (v >= 1e6) return t(v / 1e6) + "M";
    if (v >= 1e3) return t(v / 1e3) + "K";
    return String(Math.round(v));
  }
  if (v >= 1e7) return "₹" + t(v / 1e7) + "Cr";
  if (v >= 1e5) return "₹" + t(v / 1e5) + "L";
  if (v >= 1e3) return "₹" + t(v / 1e3) + "k";
  return "₹" + Math.round(v);
}
function niceMax(v) { if (v <= 0) return 1; const p = Math.pow(10, Math.floor(Math.log10(v))); for (const m of [1, 2, 2.5, 5, 10]) if (m * p >= v) return m * p; return 10 * p; }

function barPath(x, y, w, h) { // 4px rounded top, square at the baseline
  const r = Math.min(4, w / 2, h);
  return `M${x},${y + h}V${y + r}Q${x},${y} ${x + r},${y}H${x + w - r}Q${x + w},${y} ${x + w},${y + r}V${y + h}Z`;
}

function groupedBars(data, series) {
  const W = 640, H = 240, L = 54, R = 8, T = 8, B = 26, ih = H - T - B, iw = W - L - R;
  const max = niceMax(Math.max(1, ...data.flatMap((d) => series.map((s) => d[s.key]))));
  const g = el("g", {});
  for (let i = 0; i <= 4; i++) {
    const y = T + ih - (ih * i) / 4;
    g.append(el("line", { class: i === 0 ? "baseline" : "gridline", x1: L, x2: W - R, y1: y, y2: y }));
    g.append(el("text", { x: L - 8, y: y + 4, "text-anchor": "end" }, tick((max * i) / 4)));
  }
  const band = iw / data.length, gap = 2, bw = Math.min(26, (band * 0.62 - gap) / series.length);
  data.forEach((d, i) => {
    const cx = L + band * i + band / 2, x0 = cx - (bw * series.length + gap * (series.length - 1)) / 2;
    series.forEach((s, j) => {
      const h = (d[s.key] / max) * ih, x = x0 + j * (bw + gap);
      g.append(el("path", { class: "bar", d: barPath(x, T + ih - h, bw, Math.max(h, 0)), fill: `var(${s.color})` }));
    });
    const hit = el("rect", { class: "hit", x: L + band * i, y: T, width: band, height: ih });
    hit.addEventListener("mousemove", (e) => showTip(e, [d.month, ...series.map((s) => `${s.label}: ${inr(d[s.key])}`)]));
    hit.addEventListener("mouseleave", hideTip);
    g.append(hit);
    g.append(el("text", { x: cx, y: H - 8, "text-anchor": "middle" }, d.month));
  });
  const svg = el("svg", { viewBox: `0 0 ${W} ${H}`, role: "img", "aria-label": series.map((s) => s.label).join(" and ") + " by month" }, g);
  return svg;
}

function singleBars(labels, values, color) {
  const W = 420, H = 210, L = 54, R = 8, T = 20, B = 26, ih = H - T - B, iw = W - L - R;
  const max = niceMax(Math.max(1, ...values));
  const g = el("g", {});
  for (let i = 0; i <= 4; i++) {
    const y = T + ih - (ih * i) / 4;
    g.append(el("line", { class: i === 0 ? "baseline" : "gridline", x1: L, x2: W - R, y1: y, y2: y }));
    g.append(el("text", { x: L - 8, y: y + 4, "text-anchor": "end" }, tick((max * i) / 4)));
  }
  const band = iw / values.length, bw = Math.min(44, band * 0.6);
  values.forEach((v, i) => {
    const h = (v / max) * ih, x = L + band * i + (band - bw) / 2;
    g.append(el("path", { class: "bar", d: barPath(x, T + ih - h, bw, Math.max(h, 0)), fill: `var(${Array.isArray(color) ? color[i] : color})` }));
    if (v > 0) g.append(el("text", { x: x + bw / 2, y: T + ih - h - 6, "text-anchor": "middle", }, lakh(v)));
    const hit = el("rect", { class: "hit", x: L + band * i, y: T, width: band, height: ih });
    hit.addEventListener("mousemove", (e) => showTip(e, [labels[i] + " days", inr(v)]));
    hit.addEventListener("mouseleave", hideTip);
    g.append(hit);
    g.append(el("text", { x: L + band * i + band / 2, y: H - 8, "text-anchor": "middle" }, labels[i]));
  });
  return el("svg", { viewBox: `0 0 ${W} ${H}`, role: "img", "aria-label": "Receivables by age" }, g);
}

// chart card with a "Table" toggle (accessibility + light-mode contrast relief)
function chartCard(title, chartFn, tableFn, legend) {
  let asTable = false;
  const body = el("div", { class: "chart" });
  const btn = el("button", { class: "btn sm", onclick: () => { asTable = !asTable; draw(); } }, "Table");
  function draw() { btn.textContent = asTable ? "Chart" : "Table"; body.replaceChildren(asTable ? tableFn() : chartFn()); }
  draw();
  return el("div", { class: "card" }, el("h2", {}, el("span", { class: "grow" }, title), btn), legend || null, body);
}

// ---------- login ----------
// Install bar: one-tap install where the browser offers it (Android/desktop
// Chromium), Share-sheet guidance on iOS where no install API exists. Hidden
// once installed (standalone) or dismissed.
function isStandalone() { return matchMedia("(display-mode: standalone)").matches || navigator.standalone === true; }
function isIOS() { return /iPhone|iPad|iPod/.test(navigator.userAgent) || (navigator.platform === "MacIntel" && navigator.maxTouchPoints > 1); }
function installBar() {
  if (isStandalone() || store.get("install-dismissed")) return null;
  const x = el("button", { class: "btn sm", "aria-label": "Dismiss", onclick: () => { store.set("install-dismissed", "1"); render(); } }, "×");
  if (S.install) return el("div", { class: "install-bar" }, icon("upload"),
    el("span", { class: "grow" }, "Get AgentLayer on your home screen."),
    el("button", { class: "btn primary sm", onclick: async () => { const pr = S.install; S.install = null; await pr.prompt(); render(); } }, "Install app"), x);
  if (isIOS()) return el("div", { class: "install-bar" }, icon("upload"),
    el("span", { class: "grow" }, "To install: tap Share, then Add to Home Screen."), x);
  return null;
}

function loginView() {
  const err = el("div", { class: "note bad", hidden: true });
  const email = el("input", { type: "email", inputmode: "email", autocapitalize: "off", spellcheck: "false", placeholder: "Email", autocomplete: "username", required: true });
  const pw = el("input", { type: "password", placeholder: "Password", autocomplete: "current-password", required: true });
  async function submit(e) {
    e && e.preventDefault(); err.hidden = true;
    try {
      const r = await api("/api/login", { method: "POST", body: { email: email.value, password: pw.value } });
      if (r.mfa_required) {
        const code = el("input", { type: "text", inputmode: "numeric", autocomplete: "one-time-code", placeholder: "6-digit code", maxlength: 6 });
        const form = e.target.closest ? e.target.closest(".card") : $(".login .card");
        $(".login form").replaceWith(el("form", { onsubmit: async (ev) => { ev.preventDefault();
          try { await api("/api/login/mfa", { method: "POST", body: { token: r.mfa_token, code: code.value } }); await boot(); } catch (x2) { err.textContent = x2.message; err.hidden = false; } } },
          el("p", {}, "Enter the code from your authenticator app."), code, err, el("button", { class: "btn primary", type: "submit" }, "Verify")));
        code.focus();
        return;
      }
      await boot();
    } catch (x) { err.textContent = x.message; err.hidden = false; }
  }
  const demo = (e, p) => el("button", { class: "btn sm", type: "button", onclick: () => { email.value = e; pw.value = p; submit(); } }, e.split("@")[0]);
  const point = (t) => el("li", {}, icon("check"), el("span", {}, t));
  return el("div", { class: "login" },
    el("section", { class: "pitch" },
      brand(),
      el("div", {},
        el("h2", {}, "Your Tally books, answered."),
        el("ul", {},
          point("Ask in English, Hindi, Tamil, Malayalam or Arabic. Every figure comes from your Tally data."),
          point("Nothing reaches Tally until an owner approves and signs it."),
          point("Each company's data is kept separate and encrypted in transit."))),
      el("div", { class: "foot" }, "Works with TallyPrime")),
    el("section", { class: "panel" }, el("div", { class: "card" },
      el("div", { class: "row" }, el("h1", { class: "grow" }, "Welcome back"), langSelect()),
      el("p", { class: "muted lead" }, "Sign in to your company's books."),
      el("form", { onsubmit: submit }, email, pw, err, el("button", { class: "btn primary", type: "submit" }, "Sign in")),
      el("div", { class: "demo muted" }, "Demo accounts: ", demo("rahul@acme.test", "demo-owner-pass"), demo("priya@acme.test", "demo-accountant-pass"),
        el("div", {}, "Rahul is the owner (approves entries); Priya is the accountant (drafts them)."),
        el("div", {}, "Demo data — resets nightly.")),
      installBar())));
}

// ---------- shell ----------
const PAGES = [["dashboard", "Dashboard"], ["ask", "Ask"], ["cfo", "CFO desk"], ["reports", "Reports"], ["entries", "Entries"], ["bankrec", "Bank reco"],
  ["quotes", "Quotes"], ["packs", "Packs"], ["reminders", "Reminders"], ["audit", "Audit trail"], ["usage", "AI usage"], ["settings", "Settings"]];

function shell(content) {
  const showUsage = S.me.settings.show_cost && S.me.role === "owner";
  const pending = S.dashboard ? S.dashboard.pending_drafts : 0;
  const allowed = PAGES.filter(([k]) => k !== "usage" || showUsage)
    .filter(([k]) => !["reminders", "audit", "cfo", "bankrec", "quotes", "packs"].includes(k) || S.me.role !== "viewer");
  const nav = el("nav", { class: "nav", "aria-label": "Main" }, allowed
    .flatMap(([k, label]) => [k === "reports" || k === "audit" ? el("div", { class: "sep", role: "separator" }) : null,
      el("a", { href: "#/" + k, class: S.page === k ? "active" : null, "aria-current": S.page === k ? "page" : null },
        icon(k), el("span", { class: "lbl" }, label), k === "entries" && pending ? el("span", { class: "badge-count" }, pending) : null)]).filter(Boolean));
  // Phones: a bottom tab bar with the four everyday pages, and "More" for the rest.
  const TABS = ["dashboard", "ask", "entries", "reports"];
  const signOut = async () => { await pushOff().catch(() => {}); await api("/api/logout", { method: "POST" }); S.me = null; S.notes = null; S.chat = [] /* the next person on this browser must not see this chat */; setAppBadge(0); render(); };
  function openMore() {
    const close = () => bg.remove();
    const bg = el("div", { class: "sheet-bg", onclick: (e) => { if (e.target === bg) close(); } },
      el("div", { class: "sheet", role: "dialog", "aria-modal": "true", "aria-label": "More" },
        el("div", { class: "sheet-grip", "aria-hidden": "true" }),
        el("div", { class: "who" }, el("span", { class: "avatar", "aria-hidden": "true" }, initials(S.me.name)),
          el("div", { class: "who-text" }, el("div", { class: "name" }, S.me.name), el("div", { class: "role" }, S.me.role))),
        el("nav", { class: "sheet-nav" }, allowed.filter(([k]) => !TABS.includes(k)).map(([k, label]) =>
          el("a", { href: "#/" + k, class: S.page === k ? "active" : null, onclick: close }, icon(k), el("span", {}, label)))),
        S.install ? el("button", { class: "btn primary sheet-install", onclick: async () => { const pr = S.install; S.install = null; close(); pr.prompt(); } }, icon("upload"), "Install app") : null,
        el("div", { class: "sheet-foot" }, langSelect(),
          el("button", { class: "btn", onclick: () => { toggleTheme(); close(); } }, "Theme"),
          el("button", { class: "btn", onclick: signOut }, "Sign out"))));
    document.body.append(bg);
    swipeToClose(bg.querySelector(".sheet"), close);
  }
  const tabbar = el("nav", { class: "tabbar", "aria-label": "Main" },
    ...allowed.filter(([k]) => TABS.includes(k)).map(([k, label]) => el("a", { href: "#/" + k, class: S.page === k ? "active" : null, "aria-current": S.page === k ? "page" : null,
      onclick: (e) => { if (S.page === k) { e.preventDefault(); scrollTo({ top: 0, behavior: "smooth" }); } } },
      el("span", { class: "tab-ico" }, icon(k), k === "entries" && pending ? el("span", { class: "badge-count" }, pending) : null), el("span", { class: "lbl" }, label))),
    el("button", { class: TABS.includes(S.page) ? null : "active", onclick: openMore, "aria-haspopup": "dialog" }, el("span", { class: "tab-ico" }, icon("more")), el("span", { class: "lbl" }, "More")));
  const sel = el("select", { class: S.me.companies.length > 1 ? "co-sel" : "co-sel single", "aria-label": "Company", onchange: (e) => { S.company = e.target.value; store.set("company", S.company); S.dashboard = null; S.ledgers = null; S.chat = []; render(); } },
    S.me.companies.map((c) => el("option", { value: c.guid, selected: c.guid === S.company }, c.name)));
  const co = S.me.companies.find((c) => c.guid === S.company);
  return el("div", { class: "shell" },
    el("aside", { class: "side" }, brand(), nav,
      el("div", { class: "side-foot" },
        el("div", { class: "who" }, el("span", { class: "avatar", "aria-hidden": "true" }, initials(S.me.name)),
          el("div", { class: "who-text" }, el("div", { class: "name" }, S.me.name), el("div", { class: "role" }, S.me.role))),
        el("div", { class: "row" },
          el("button", { class: "btn sm", onclick: toggleTheme, "aria-label": "Toggle dark mode" }, "Theme"),
          el("button", { class: "btn sm", onclick: signOut }, "Sign out")))),
    el("main", { class: "main" },
      el("div", { class: "topbar" }, el("h1", {}, PAGES.find(([k]) => k === S.page)[1]), langSelect(), sel,
        co ? el("span", { class: "sync" }, el("i", { class: "dot", "aria-hidden": "true" }), "Synced from Tally " + ago(S.dashboard ? S.dashboard.last_sync : co.last_sync)) : null,
        bellButton()),
      installBar(),
      content),
    tabbar);
}

// ---------- notifications: the bell, and push to this device ----------
// The bell lists alerts and entry updates (latest 50). Push shows them on the
// phone or laptop even when the app is closed; payloads are encrypted to this
// browser by the server (Web Push), and the service worker shows them.
function bellButton() {
  const n = (S.notes || []).filter((x) => !x.read).length;
  return el("button", { class: "bell", onclick: openNotifications, "aria-label": "Notifications", "aria-haspopup": "dialog" },
    icon("bell"), n ? el("span", { class: "badge-count" }, n > 9 ? "9+" : n) : null);
}
function setAppBadge(n) { try { if (n && navigator.setAppBadge) navigator.setAppBadge(n); else if (navigator.clearAppBadge) navigator.clearAppBadge(); } catch { /* unsupported */ } }
async function refreshBell() {
  if (!S.me || !S.company) return;
  try { S.notes = await api("/api/notifications?" + q({ company: S.company, all: "1" })); } catch { return; }
  const b = $(".topbar .bell"); if (b) b.replaceWith(bellButton());
  setAppBadge(S.notes.filter((x) => !x.read).length);
  const list = $(".notif-list"); if (list) list.replaceWith(notifList());
}
function notifList() {
  const notes = S.notes || [];
  if (!notes.length) return el("div", { class: "notif-list" }, el("p", { class: "muted notif-empty" }, "No notifications yet. Alerts you create and updates on entries will show up here."));
  return el("div", { class: "notif-list" }, notes.map((n) => el("button", { class: "notif-item" + (n.read ? "" : " unread"), onclick: async () => {
    if (!n.read) await api("/api/notifications/read", { method: "POST", body: { ids: [n.id] } }).catch(() => {});
    n.read = true; closeSheets(); const to = (n.url || "/#/dashboard").slice(1);
    if (location.hash === to) render(); else location.hash = to; refreshBell();
  } }, el("i", { class: "notif-dot", "aria-hidden": "true" }), el("span", { class: "notif-text" }, el("span", { class: "notif-body no-tr" }, n.body), el("span", { class: "small muted" }, ago(n.created_at))))));
}
function closeSheets() { document.querySelectorAll(".sheet-bg").forEach((x) => x.remove()); }
async function openNotifications() {
  const close = () => bg.remove();
  const push = el("div", { class: "notif-push" });
  const bg = el("div", { class: "sheet-bg notif-bg", onclick: (e) => { if (e.target === bg) close(); } },
    el("div", { class: "sheet notif-sheet", role: "dialog", "aria-modal": "true", "aria-label": "Notifications" },
      el("div", { class: "sheet-grip", "aria-hidden": "true" }),
      el("div", { class: "notif-head" }, el("h2", {}, "Notifications"),
        el("button", { class: "btn sm", onclick: async () => { await api("/api/notifications/read", { method: "POST", body: { all: true, company: S.company } }).catch(() => {}); refreshBell(); } }, "Mark all read")),
      push, notifList()));
  document.body.append(bg);
  swipeToClose(bg.querySelector(".sheet"), close);
  bg.querySelector(".notif-head .btn").focus();
  const st = await pushState();
  if (st === "off") push.replaceChildren(el("div", { class: "note info row" }, el("span", { class: "grow" }, "Get these on this device, even when the app is closed."),
    el("button", { class: "btn sm primary", onclick: async () => { try { await pushOn(); push.replaceChildren(el("p", { class: "note good" }, "✓ Notifications are on for this device.")); } catch (e) { push.replaceChildren(el("p", { class: "note bad" }, e.message)); } } }, "Turn on")));
  else if (st === "ios-install") push.replaceChildren(el("p", { class: "note info small" }, "On iPhone, first add this app to your Home Screen (Share → Add to Home Screen), then turn on notifications."));
  refreshBell();
}

const pushSupported = () => "serviceWorker" in navigator && "PushManager" in window && "Notification" in window;
const b64uBytes = (s) => Uint8Array.from(atob(s.replace(/-/g, "+").replace(/_/g, "/") + "===".slice((s.length + 3) % 4)), (c) => c.charCodeAt(0));
const sameKey = (sub, key) => { const a = sub.options && sub.options.applicationServerKey; if (!a) return false; const x = new Uint8Array(a), y = b64uBytes(key); return x.length === y.length && x.every((v, i) => v === y[i]); };

// unsupported | ios-install | server-off | denied | on | off
async function pushState() {
  if (!pushSupported()) return isIOS() && !isStandalone() ? "ios-install" : "unsupported";
  const k = await api("/api/push/key").catch(() => ({}));
  if (!k.enabled) return "server-off";
  if (Notification.permission === "denied") return "denied";
  const reg = await navigator.serviceWorker.getRegistration();
  const sub = reg && await reg.pushManager.getSubscription();
  return sub && Notification.permission === "granted" && sameKey(sub, k.key) ? "on" : "off";
}
async function registerSub(sub) {
  const j = sub.toJSON();
  await api("/api/push/subscribe", { method: "POST", body: { endpoint: j.endpoint, keys: j.keys, lang: uiLang(), label: deviceLabel() } });
}
async function pushOn() {
  if (!pushSupported()) throw new Error(isIOS() ? "On iPhone, first add this app to your Home Screen (Share → Add to Home Screen), then turn on notifications." : "This browser can't show notifications.");
  if (inAppBrowser()) throw new Error("Open this page in Chrome or Safari to turn on notifications.");
  const perm = await Notification.requestPermission();
  if (perm !== "granted") throw new Error("Notifications are blocked for this site. Allow them in the browser's site settings, then try again.");
  const k = await api("/api/push/key");
  if (!k.enabled) throw new Error("Notifications aren't set up on this server yet.");
  const reg = await navigator.serviceWorker.ready;
  let sub = await reg.pushManager.getSubscription();
  if (sub && !sameKey(sub, k.key)) { await sub.unsubscribe(); sub = null; }
  if (!sub) sub = await reg.pushManager.subscribe({ userVisibleOnly: true, applicationServerKey: b64uBytes(k.key) });
  await registerSub(sub);
}
async function pushOff() {
  if (!pushSupported()) return;
  const reg = await navigator.serviceWorker.getRegistration();
  const sub = reg && await reg.pushManager.getSubscription();
  if (!sub) return;
  await api("/api/push/unsubscribe", { method: "POST", body: { endpoint: sub.endpoint } }).catch(() => {});
  await sub.unsubscribe();
}
// On every start: keep this device's registration current (language, a
// rotated key, a server that lost it).
async function syncPush() {
  try {
    if (!pushSupported() || Notification.permission !== "granted") return;
    const reg = await navigator.serviceWorker.getRegistration();
    const sub = reg && await reg.pushManager.getSubscription();
    if (!sub) return;
    const k = await api("/api/push/key");
    if (!k.enabled) return;
    if (!sameKey(sub, k.key)) { await pushOn(); return; }
    await registerSub(sub);
  } catch { /* best effort */ }
}
if ("serviceWorker" in navigator) navigator.serviceWorker.addEventListener("message", (e) => {
  const m = e.data || {};
  if (m.type === "notification") { refreshBell(); if (S.page === "dashboard" || S.page === "entries") { S.dashboard = null; render(); } }
  if (m.type === "open" && /^\/#\/[a-z]{1,20}$/.test(m.url || "")) { closeSheets(); const to = m.url.slice(1); if (location.hash === to) render(); else location.hash = to; }
});

// ---------- dashboard ----------
async function alertsBanner() {
  let notes = [];
  try { notes = await api("/api/notifications?" + q({ company: S.company })); } catch { return null; }
  if (!notes.length) return null;
  const card = el("div", { class: "card alerts-card", role: "status" },
    el("h2", {}, icon("reminders"), el("span", { class: "grow" }, "Alerts"),
      el("button", { class: "btn sm", onclick: async () => { await api("/api/notifications/read", { method: "POST", body: { ids: notes.map((n) => n.id) } }).catch(() => {}); card.remove(); } }, "Dismiss")),
    ...notes.map((n) => el("div", { class: "alert-item no-tr" }, el("div", { class: "alert-body" }, n.body), el("div", { class: "small muted" }, ago(n.created_at)))));
  return card;
}

async function dashboardView() {
  const [d, banner] = await Promise.all([api("/api/dashboard?" + q({ company: S.company })), alertsBanner()]);
  S.dashboard = d;
  const p = d.position, pnl = d.pnl;
  const kpi = (label, value, sub) => el("div", { class: "card kpi" }, el("div", { class: "label" }, label), el("div", { class: "value" }, value), el("div", { class: "sub" }, sub));
  const series = [{ key: "sales", label: "Sales", color: "--series-1" }, { key: "purchases", label: "Purchases", color: "--series-2" }];
  const legend = el("div", { class: "legend" }, el("span", {}, el("i", { class: "s1" }), "Sales"), el("span", {}, el("i", { class: "s2" }), "Purchases"));
  const buckets = ["0–30", "31–60", "61–90", "90+"];
  return el("div", {},
    el("div", { class: "grid kpis" },
      kpi("Bank & cash", inr(p.bank_and_cash), (p.bank_accounts || []).map((a) => a.name).join(", ")),
      kpi("Customers owe you", inr(p.receivables), d.ageing.buckets[3] > 0 ? inr(d.ageing.buckets[3]) + " over 90 days" : "none over 90 days"),
      kpi("You owe suppliers", inr(p.payables), "as of today"),
      kpi("Sales (FY to date)", inr(pnl.sales), "Net profit " + inr(pnl.net_profit) + " · " + pnl.net_margin_pct + "%")),
    banner,
    el("div", { class: "grid two" },
      chartCard("Sales vs purchases by month", () => groupedBars(d.monthly, series),
        () => table(["Month", "Sales", "Purchases", "Expenses"], d.monthly.map((m) => [m.month, inr(m.sales), inr(m.purchases), inr(m.expenses)]), [0, 1, 1, 1]), legend),
      chartCard("Receivables by age (days)", () => singleBars(buckets, d.ageing.buckets, ["--age-1", "--age-2", "--age-3", "--age-4"]),
        () => table(["Age", "Amount"], buckets.map((b, i) => [b + " days", inr(d.ageing.buckets[i])]), [0, 1]))),
    el("div", { class: "grid two" },
      el("div", { class: "card" }, el("h2", {}, "Recent entries"),
        table(["Date", "Type", "Party / narration", "Amount"], d.recent.map((v) => [v.date, v.type, v.party || v.narration, inr(v.amount)]), [0, 0, 0, 1])),
      el("div", { class: "card" }, el("h2", {}, el("span", { class: "grow" }, "Largest dues"), el("a", { href: "#/reminders", class: "small" }, "Send reminders →")),
        table(["Customer", "Outstanding", "Oldest"], d.ageing.top.map((x) => [x.party, inr(x.outstanding), x.oldest_days + " d"]), [0, 1, 1]))));
}

// ---------- ask ----------
const LANGS = [["en", "English"], ["hi", "हिन्दी"], ["ta", "தமிழ்"], ["ml", "മലയാളം"], ["ar", "العربية"]];
// Starter questions, grouped by what an owner worries about, in each language.
const STARTERS = {
  en: [["Today", ["What needs my attention today?", "Who should I call today?"]],
    ["Money in", ["Who owes us money?", "Which customers are paying slower?"]],
    ["Money out", ["Did I pay anyone twice?", "Is any supplier charging me more?"]],
    ["Can I afford it?", ["Can I pay salaries and GST this month?", "Bank balance"]],
    ["Profit", ["Why did profit change between September and October?", "Profit this year"]],
    ["Stock & tax", ["What stock isn't moving?", "Which supplier bills are over 45 days (MSME)?", "Cash payments above 10,000"]]],
  hi: [["Today", ["आज किन बातों पर ध्यान देना है?", "आज किसे फ़ोन करूँ?"]],
    ["Money in", ["कितना बकाया है?", "कौन से ग्राहक देर से भुगतान कर रहे हैं?"]],
    ["Money out", ["क्या किसी को दो बार भुगतान हुआ?", "कौन सा सप्लायर ज़्यादा दाम ले रहा है?"]],
    ["Can I afford it?", ["क्या इस महीने वेतन और GST दे पाएँगे?", "बैंक में कितना पैसा है?"]],
    ["Profit", ["सितंबर और अक्टूबर के बीच मुनाफ़ा क्यों बदला?", "इस साल मुनाफ़ा कितना हुआ?"]],
    ["Stock & tax", ["कौन सा स्टॉक नहीं बिक रहा?", "कौन से सप्लायर बिल 45 दिन से पुराने हैं (MSME)?", "₹10,000 से ऊपर के नकद भुगतान"]]],
  ta: [["Today", ["இன்னிக்கு என்ன கவனிக்கணும்?", "இன்னிக்கு யாருக்கு போன் பண்ணனும்?"]],
    ["Money in", ["எவ்வளவு பாக்கி இருக்கு?", "யார் தாமதமாகப் பணம் தருகிறார்கள்?"]],
    ["Money out", ["யாருக்காவது ரெண்டு தடவை பணம் போச்சா?", "எந்த சப்ளையர் விலை ஏற்றினார்?"]],
    ["Can I afford it?", ["இந்த மாசம் சம்பளம், GST கொடுக்க முடியுமா?", "வங்கியில் எவ்வளவு பணம் உள்ளது?"]],
    ["Profit", ["செப்டம்பர், அக்டோபர் இடையே லாபம் ஏன் மாறியது?", "இந்த ஆண்டு லாபம் என்ன?"]],
    ["Stock & tax", ["எந்த சரக்கு விற்காமல் இருக்கு?", "45 நாளுக்கு மேல் உள்ள சப்ளையர் பில்கள் (MSME)?", "₹10,000-க்கு மேல் ரொக்கமாக கொடுத்தவை"]]],
  // Same wording as the server's starters (internal/assistant/card.go), so the free rules tier answers them.
  ml: [["Today", ["ഇന്ന് എന്തൊക്കെ ശ്രദ്ധിക്കണം?", "ഇന്ന് ആരെയൊക്കെ വിളിക്കണം?"]],
    ["Money in", ["ആരൊക്കെ നമുക്ക് പണം തരാനുണ്ട്?", "ഏതൊക്കെ ഉപഭോക്താക്കളാണ് വൈകി പണം തരുന്നത്?"]],
    ["Money out", ["ആർക്കെങ്കിലും രണ്ടു തവണ പണം കൊടുത്തോ?", "ഏതെങ്കിലും സപ്ലയർ വില കൂട്ടിയോ?"]],
    ["Can I afford it?", ["ഈ മാസം ശമ്പളവും GST-യും കൊടുക്കാൻ കഴിയുമോ?", "ബാങ്കിൽ എത്ര പണമുണ്ട്?"]],
    ["Profit", ["സെപ്റ്റംബറിനും ഒക്ടോബറിനും ഇടയിൽ ലാഭം എന്തുകൊണ്ട് മാറി?", "ഈ വർഷത്തെ ലാഭം എത്ര?"]],
    ["Stock & tax", ["ഏതൊക്കെ സ്റ്റോക്ക് വിറ്റുപോകുന്നില്ല?", "45 ദിവസത്തിലധികം പഴക്കമുള്ള സപ്ലയർ ബില്ലുകൾ ഏതൊക്കെ (MSME)?", "₹10,000-ൽ കൂടുതലുള്ള പണമായുള്ള പേയ്മെന്റുകൾ"]]],
  ar: [["Today", ["ما الذي يحتاج انتباهي اليوم؟", "بمن يجب أن أتصل اليوم؟"]],
    ["Money in", ["من يدين لنا بالمال؟", "أي العملاء يتأخرون في الدفع؟"]],
    ["Money out", ["هل دفعت لأحد مرتين؟", "هل رفع أي مورد أسعاره علي؟"]],
    ["Can I afford it?", ["هل أستطيع دفع الرواتب وGST هذا الشهر؟", "كم الرصيد في البنك؟"]],
    ["Profit", ["لماذا تغيّر الربح بين سبتمبر وأكتوبر؟", "كم الربح هذا العام؟"]],
    ["Stock & tax", ["ما المخزون الذي لا يُباع؟", "ما فواتير الموردين التي تجاوزت 45 يومًا (MSME)؟", "المدفوعات النقدية فوق 10,000 روبية"]]],
};
const PLACEHOLDER = { en: "Ask about your books…", hi: "अपने खातों के बारे में पूछें… (हिन्दी या Hinglish)", ta: "உங்கள் கணக்குகள் பற்றிக் கேளுங்கள்… (தமிழ் அல்லது Tanglish)", ml: "നിങ്ങളുടെ കണക്കുകളെക്കുറിച്ച് ചോദിക്കൂ… (മലയാളം അല്ലെങ്കിൽ Manglish)", ar: "اسأل عن دفاترك…" };
function lang() { const l = store.get("lang"); return STARTERS[l] ? l : uiLang(); }
function langSelect() {
  return el("select", { class: "no-tr lang-sel", "aria-label": "Language", onchange: (e) => { setUILang(e.target.value); location.reload(); } },
    UI_LANGS.map(([k, l]) => el("option", { value: k, selected: uiLang() === k }, l)));
}
const TIER = { rules: ["Instant · from your books", ""], cache: ["Instant · cached", ""], classifier: ["Smart match", ""], agent: ["AI analysis", "agent"], none: ["", ""] };

// Renders **bold** from AI answers safely: text nodes only, never HTML.
function richText(t) {
  return String(t || "").split(/(\*\*[^*\n]+\*\*)/g).filter(Boolean)
    .map((part) => part.startsWith("**") && part.endsWith("**") ? el("strong", {}, part.slice(2, -2)) : part);
}

// An action button on an answer or a briefing card.
function runAction(x, ask) {
  if (x.kind === "ask") return ask(x.value);
  if (x.kind === "draft") { S.draftText = x.value; location.hash = "#/entries"; return; }
  location.hash = "#/" + x.value;
}

// The entries behind a figure: tap a row in an answer to see the ledger.
async function ledgerSheet(name) {
  const body = el("div", {}, el("p", { class: "muted" }, "Loading…"));
  const close = () => bg.remove();
  const bg = el("div", { class: "modal-bg", onclick: (e) => { if (e.target === bg) close(); } },
    el("div", { class: "card modal sheet-modal", role: "dialog", "aria-label": name }, el("h2", {}, el("span", { class: "grow" }, name), el("button", { class: "btn sm", onclick: close }, "Close")), body));
  document.body.append(bg); translateTree(bg);
  const today = S.me.today, from = today.slice(0, 4) - (today.slice(5, 7) < "04" ? 1 : 0) + "-04-01";
  try {
    const st = (await api("/api/reports/ledger?" + q({ company: S.company, ledger: name, from, to: today }))).data;
    const rows = st.rows.slice().reverse().slice(0, 15);
    body.replaceChildren(el("p", { class: "small" }, tf("Balance now: {amount}", { amount: inr(Math.abs(st.closing)) + (st.closing >= 0 ? " Dr" : " Cr") })),
      rows.length ? table(["Date", "Type", "Narration", "Debit", "Credit"], rows.map((v) => [v.date, v.type, v.narration.replace(/\s*\[seed:[^\]]+\]/, ""), v.debit ? inr(v.debit) : "", v.credit ? inr(v.credit) : ""]), [0, 0, 0, 1, 1])
        : el("p", { class: "muted" }, "No entries this year."),
      el("p", { class: "small muted" }, tf("Latest {n} entries this financial year, from Tally.", { n: rows.length })));
    translateTree(body);
  } catch (e) { body.replaceChildren(el("div", { class: "note bad" }, e.message)); }
}

function answerTable(t) {
  const rowsAll = t.rows, linked = t.links && t.links.length === t.rows.length;
  const wrap = el("div", { class: "card ans-table" });
  const draw = (all) => {
    const rows = all ? rowsAll : rowsAll.slice(0, 5);
    const tb = table(t.columns, rows, t.numeric);
    if (linked) tb.querySelectorAll("tbody tr").forEach((tr, i) => {
      tr.classList.add("linked"); tr.tabIndex = 0; tr.title = tr.title || t.links[i];
      tr.addEventListener("click", () => ledgerSheet(t.links[i]));
      tr.addEventListener("keydown", (e) => { if (e.key === "Enter") ledgerSheet(t.links[i]); });
    });
    wrap.replaceChildren(...[tb,
      !all && rowsAll.length > 5 ? el("button", { class: "btn sm", onclick: () => draw(true) }, tf("Show all {n}", { n: rowsAll.length })) : null,
      linked ? el("p", { class: "small muted" }, "Tap a row to see its entries.") : null].filter(Boolean));
    translateTree(wrap);
  };
  draw(false);
  return wrap;
}

// A small line or bar chart for an answer card.
function miniChart(c) {
  const vals = c.series[0].values, n = vals.length;
  const W = 640, H = 180, L = 56, R = 8, T = 8, B = 24, iw = W - L - R, ih = H - T - B;
  const lo = Math.min(0, ...vals), hi = niceMax(Math.max(...vals, 1));
  const y = (v) => T + ih - ((v - lo) / (hi - lo)) * ih, x = (i) => L + (n === 1 ? iw / 2 : (iw * i) / (n - 1));
  const g = el("g", {});
  for (let i = 0; i <= 3; i++) { const v = lo + ((hi - lo) * i) / 3; g.append(el("line", { class: "gridline", x1: L, x2: W - R, y1: y(v), y2: y(v) }), el("text", { x: L - 8, y: y(v) + 4, "text-anchor": "end" }, tick(v))); }
  if (lo < 0) g.append(el("line", { class: "baseline", x1: L, x2: W - R, y1: y(0), y2: y(0) }));
  if (c.kind === "bar") {
    const bw = Math.max(4, iw / n * 0.6);
    vals.forEach((v, i) => g.append(el("rect", { x: x(i) - bw / 2, y: Math.min(y(v), y(0)), width: bw, height: Math.abs(y(v) - y(0)), rx: 3, fill: "var(--series-1)" })));
  } else {
    g.append(el("path", { d: vals.map((v, i) => `${i ? "L" : "M"}${x(i)},${y(v)}`).join(""), fill: "none", stroke: "var(--series-1)", "stroke-width": 2 }));
    vals.forEach((v, i) => g.append(el("circle", { cx: x(i), cy: y(v), r: 3.5, fill: "var(--series-1)", stroke: "var(--surface-1)", "stroke-width": 2 })));
  }
  const step = Math.ceil(n / 6);
  c.labels.forEach((l, i) => { if (i % step === 0) g.append(el("text", { x: x(i), y: H - 6, "text-anchor": "middle" }, l)); });
  vals.forEach((v, i) => {
    const hit = el("rect", { class: "hit", x: x(i) - iw / n / 2, y: T, width: iw / n, height: ih });
    hit.addEventListener("mousemove", (e) => showTip(e, [c.labels[i], c.series[0].name + " " + inr(v)]));
    hit.addEventListener("mouseleave", hideTip);
    g.append(hit);
  });
  return el("svg", { viewBox: `0 0 ${W} ${H}`, role: "img", "aria-label": c.series[0].name }, g);
}

async function shareAnswer(a, btn) {
  const text = (a.text || a.headline) + "\n\n— " + tr("from AgentLayer, computed from our Tally books");
  if (navigator.share) { try { await navigator.share({ text }); return; } catch { return; } }
  window.open("https://wa.me/?text=" + encodeURIComponent(text), "_blank", "noopener");
  btn.textContent = tr("Opened WhatsApp");
}

function answerView(a, ask) {
  const kids = [];
  if (a.notice === "ai_unavailable") kids.push(el("div", { class: "note warn" }, "AI analysis is unavailable right now, so this is the closest standard answer."));
  if (a.notice === "budget") kids.push(el("div", { class: "note warn" }, "This month's AI analysis limit is reached; standard answers still work."));
  if (a.headline) {
    kids.push(el("div", { class: "ans-head" }, a.status ? el("span", { class: "ans-dot " + a.status, "aria-hidden": "true" }) : null, el("span", {}, richText(a.headline))));
    if (a.points && a.points.length) kids.push(el("ul", { class: "ans-points" }, a.points.map((p) => el("li", {}, richText(p)))));
  } else kids.push(el("div", { class: "text" }, richText(a.text)));
  if (a.chart && a.chart.series && a.chart.series[0].values.length) kids.push(el("div", { class: "chart ans-chart" }, miniChart(a.chart)));
  if (a.table && a.table.rows.length) kids.push(answerTable(a.table));
  if (a.details) kids.push(el("details", { class: "ans-more" }, el("summary", {}, "Explain more"), el("div", { class: "text small" }, richText(a.details))));
  const acts = (a.actions || []).map((x) => el("button", { class: x.kind === "watch" ? "btn sm primary" : "btn sm", onclick: async (e) => {
    if (x.kind === "watch") { // alerts are saved only when the user confirms the read-back
      try {
        const r = await api("/api/watches", { method: "POST", body: { company: S.company, rule: JSON.parse(x.value), lang: lang() } });
        e.target.replaceWith(el("span", { class: "note good" }, r.already_now ? "Alert saved. It's already true right now; you'll be told the next time it happens." : "Alert saved. You'll be told here and on WhatsApp."));
      } catch (err) { alertModal(err.message); }
      return;
    }
    runAction(x, ask); } }, x.label));
  const share = el("button", { class: "btn sm ghost", onclick: (e) => shareAnswer(a, e.currentTarget) }, "Share");
  kids.push(el("div", { class: "row ans-actions" }, ...acts, a.tier !== "none" ? share : null));
  if (a.follow_ups && a.follow_ups.length) kids.push(el("div", { class: "suggest follow" }, a.follow_ups.map((f) => el("button", { class: "chip", onclick: () => ask(f) }, f))));
  const meta = el("div", { class: "meta" });
  const [label, cls] = TIER[a.tier] || ["", ""];
  if (label) meta.append(el("span", { class: "tier " + cls }, label));
  if (a.verified && a.verified.checked > 0) {
    meta.append(a.verified.unverified && a.verified.unverified.length
      ? el("span", { class: "unverified", title: a.verified.unverified.join(", ") }, "⚠ " + a.verified.unverified.length + " figure(s) not found in reports")
      : el("span", { class: "verified" }, "✓ " + a.verified.checked + " figure(s) match your books"));
  }
  kids.push(meta);
  const tech = [];
  if (a.cost) tech.push(a.cost.usd > 0 ? `$${a.cost.usd.toFixed(4)} · ${a.cost.calls} call(s) · ${(a.cost.input_tokens + a.cost.cache_read_tokens + a.cost.cache_write_tokens).toLocaleString()} in / ${a.cost.output_tokens.toLocaleString()} out` : "$0 AI cost");
  if (a.latency_ms !== undefined) tech.push((a.latency_ms / 1000).toFixed(2) + " s");
  if ((a.sources && a.sources.length) || tech.length) kids.push(el("details", {}, el("summary", {}, "Where these numbers come from"),
    el("ul", { class: "small muted" }, (a.sources || []).map((s) => el("li", {}, `${s.report}: ${s.detail}${s.vouchers ? ` (${s.vouchers} vouchers)` : ""}`)),
      tech.length ? el("li", { class: "no-tr" }, tech.join(" · ")) : null)));
  return el("div", { class: "msg bot" + (a.status ? " st-" + a.status : "") }, kids);
}

// The morning briefing: what needs attention, worked out from the books.
function briefingView(ask) {
  const box = el("div", { class: "briefing" }, el("div", { class: "brief skeleton" }), el("div", { class: "brief skeleton" }));
  api("/api/briefing?" + q({ company: S.company, lang: lang() })).then((r) => {
    const cards = r.cards || [];
    box.replaceChildren(...(cards.length ? cards.map((c) => el("div", { class: "brief " + c.status },
      el("div", { class: "brief-title" }, el("span", { class: "ans-dot " + c.status, "aria-hidden": "true" }), c.title),
      el("div", { class: "small brief-body" }, c.body),
      c.action ? el("button", { class: "btn sm", onclick: () => runAction(c.action, ask) }, c.action.label) : null))
      : [el("div", { class: "brief good" }, el("div", { class: "brief-title" }, "Nothing needs your attention today."))]));
    translateTree(box);
  }).catch(() => box.replaceChildren());
  return box;
}

function askView() {
  const log = el("div", { class: "chat", "aria-live": "polite" });
  const starters = el("div", { class: "starters" });
  const drawStarters = () => starters.replaceChildren(...STARTERS[lang()].map(([g, qs]) => el("div", { class: "starter-group" },
    el("div", { class: "small muted starter-label" }, g), el("div", { class: "suggest" }, qs.map((x) => el("button", { class: "chip", onclick: () => ask(x) }, x))))));
  let brief = null;
  const hero = () => el("div", { class: "hero ask-home" },
    el("h2", {}, "Today"), brief || (brief = briefingView(ask)),
    el("h2", {}, "Ask about your books"), el("p", { class: "muted" }, "Tap a question, speak, or type your own."), starters);
  // Today's highlights stay at the top of Ask: in full before the first question,
  // folded into a one-line "Today" bar above the conversation after that.
  const today = () => el("details", { class: "today-bar" }, el("summary", {}, "Today"), brief || (brief = briefingView(ask)));
  const redraw = () => S.chat.length
    ? log.replaceChildren(today(), ...S.chat.map((m) => m.role === "user" ? el("div", { class: "msg user" }, m.text) : m.pending ? el("div", { class: "msg bot thinking" }, "Looking at your books…") : m.error ? el("div", { class: "msg bot note bad" }, m.error) : answerView(m.answer, ask)))
    : log.replaceChildren(hero());
  const input = el("input", { type: "text", enterkeyhint: "send", autocomplete: "off", placeholder: PLACEHOLDER[lang()], maxlength: 500, "aria-label": "Question" });
  const langTabs = el("div", { class: "tabs", role: "tablist", "aria-label": "Language" }, LANGS.map(([k, label]) =>
    el("button", { role: "tab", "aria-selected": String(lang() === k), class: lang() === k ? "active" : null, onclick: (e) => {
      store.set("lang", k); store.set("rem-lang", k);
      [...e.target.parentNode.children].forEach((b) => { b.classList.toggle("active", b === e.target); b.setAttribute("aria-selected", String(b === e.target)); });
      input.placeholder = PLACEHOLDER[k]; drawStarters(); brief = null; if (!S.chat.length) { redraw(); translateTree(log); } } }, label)));
  drawStarters();
  async function ask(text) {
    text = text.trim(); if (!text) return;
    const history = S.chat.filter((m) => !m.pending && !m.error).slice(-6).map((m) => ({ role: m.role, text: m.role === "user" ? m.text : m.answer.text }));
    S.chat.push({ role: "user", text }); const slot = { role: "assistant", pending: true }; S.chat.push(slot); redraw(); input.value = "";
    try { slot.answer = await api("/api/ask", { method: "POST", body: { company: S.company, question: text, history: [] .concat(history.length > 4 ? history.slice(-4) : history) } }); }
    catch (e) { slot.error = e.message; }
    slot.pending = false; redraw(); translateTree(log);
    const last = log.lastElementChild; if (last) last.scrollIntoView({ block: "start", behavior: "smooth" }); // read the new answer from its top
  }
  redraw();
  if (S.askText) { const t = S.askText; S.askText = ""; setTimeout(() => ask(t)); }
  const mic = micButton(input, lang);
  const notice = S.me.ai_enabled ? null : el("div", { class: "note info" }, "AI is off on this server (no API key). Standard questions are answered instantly from your books; open-ended analysis needs Claude.");
  return el("div", {}, notice, log, el("div", { class: "composer" },
    langTabs,
    el("form", { onsubmit: (e) => { e.preventDefault(); ask(input.value); } }, input, mic, el("button", { class: "btn primary ask-send", "aria-label": tr("Ask") }, icon("send"), el("span", { class: "send-label" }, "Ask"))), mic && mic.status,
    el("div", { class: "row small muted composer-foot" }, el("button", { class: "btn sm", onclick: () => { S.chat = []; brief = null; redraw(); translateTree(log); } }, "New conversation"),
      "Answers are computed from your synced Tally data; AI only explains them.")));
}

// tr() with {placeholders} filled in after translation.
function tf(str, vars) { return tr(str).replace(/\{(\w+)\}/g, (_, k) => vars[k] ?? ""); }
const KIND_LABEL = { bounce: "Bounced cheque", bounce_reverse: "Bounced cheque", duplicate: "Possible duplicate", charges: "Bank charges", unknown_in: "Unknown sender", missing: "To post" };

// ---------- voice ----------
// Speech goes into the text box for the user to check and send; nothing is
// asked or drafted straight from speech. On a server with its own speech
// service the clip is posted there (audio stays on your infrastructure);
// otherwise the browser's built-in recognition is used.
const SPEECH_LANG = { en: "en-IN", hi: "hi-IN", ta: "ta-IN", ml: "ml-IN", ar: "ar-AE" };
function micButton(target, langOf) {
  const Rec = window.SpeechRecognition || window.webkitSpeechRecognition;
  const server = S.me.voice === "server" && navigator.mediaDevices && window.MediaRecorder;
  if (!server && !(S.me.voice === "browser" && Rec)) return null;
  const btn = el("button", { type: "button", class: "btn mic", "aria-pressed": "false", "aria-label": tr("Speak"),
    title: tr(server ? "Speak" : "Speak (uses your browser's speech service)") }, icon("mic"));
  const status = el("div", { class: "mic-status small muted", "aria-live": "polite" });
  btn.status = status;
  let stop = null;
  const say = (m) => { status.textContent = m ? tr(m) : ""; };
  const on = (v) => { btn.classList.toggle("on", v); btn.setAttribute("aria-pressed", String(v)); };
  const put = (t, base) => { target.value = (base ? base + " " : "") + t; target.dispatchEvent(new Event("input", { bubbles: true })); };
  async function viaServer() {
    let stream;
    try { stream = await navigator.mediaDevices.getUserMedia({ audio: { echoCancellation: true, noiseSuppression: true } }); }
    catch { say("Microphone blocked. Allow it in your browser's site settings."); return; }
    const type = ["audio/webm;codecs=opus", "audio/ogg;codecs=opus", "audio/mp4"].find((t) => MediaRecorder.isTypeSupported(t)) || "";
    const rec = new MediaRecorder(stream, type ? { mimeType: type } : {});
    const chunks = []; rec.ondataavailable = (e) => { if (e.data.size) chunks.push(e.data); };
    const t0 = Date.now(), tick = setInterval(() => { status.textContent = tr("Listening… tap to stop") + " " + Math.round((Date.now() - t0) / 1000) + "s"; }, 500);
    const limit = setTimeout(() => stop && stop(), 60000);
    rec.onstop = async () => {
      clearInterval(tick); clearTimeout(limit); stream.getTracks().forEach((t) => t.stop()); stop = null; on(false);
      say("Turning speech into text…"); btn.disabled = true;
      try {
        const fd = new FormData(); fd.append("company", S.company); fd.append("lang", langOf());
        fd.append("audio", new Blob(chunks, { type: (rec.mimeType || type || "audio/webm").split(";")[0] }), "speech");
        const r = await fetch("/api/voice/transcribe", { method: "POST", body: fd, credentials: "same-origin", headers: { "X-Requested-With": "agentlayer", "X-UI-Lang": uiLang(), "X-Company": S.company || "" } });
        const d = await r.json().catch(() => ({}));
        if (!r.ok) throw new Error(d.error || "HTTP " + r.status);
        if (d.text) { put(d.text, target.value.trim()); say("Check the text, then send."); target.focus(); } else say("Didn't catch that. Try again, a little closer to the phone.");
      } catch (e) { status.textContent = tr(e.message); }
      btn.disabled = false;
    };
    rec.start(); on(true); say("Listening… tap to stop"); stop = () => { if (rec.state !== "inactive") rec.stop(); };
  }
  function viaBrowser() {
    const rec = new Rec(); rec.lang = SPEECH_LANG[langOf()] || "en-IN"; rec.interimResults = true; rec.continuous = false;
    const base = target.value.trim(); let heard = "", failed = false, ended = false;
    const finish = () => { if (ended) return; ended = true; clearTimeout(watch); clearTimeout(cap); stop = null; on(false); };
    // Some browsers (notably iOS Safari / installed PWAs) accept start() and
    // then never fire any event. Watchdogs keep the button from hanging:
    // no start/result within 5 s, or 30 s total, ends the attempt cleanly.
    const watch = setTimeout(() => { if (!heard) { failed = true; say("Voice isn't responding here; please type, or try Chrome."); try { rec.abort(); } catch {} finish(); } }, 5000);
    const cap = setTimeout(() => { try { rec.stop(); } catch {} setTimeout(() => { try { rec.abort(); } catch {} finish(); }, 1500); }, 30000);
    rec.onstart = () => clearTimeout(watch);
    rec.onresult = (e) => { clearTimeout(watch); heard = [...e.results].map((r) => r[0].transcript).join(""); put(heard, base); };
    rec.onerror = (e) => { failed = true; say(e.error === "not-allowed" || e.error === "service-not-allowed" ? "Microphone blocked. Allow it in your browser's site settings." : e.error === "no-speech" ? "Didn't catch that. Try again, a little closer to the phone." : e.error === "audio-capture" ? "No microphone found on this device." : "Voice isn't available right now; please type."); };
    rec.onend = () => { finish(); if (!failed) say(heard ? "Check the text, then send." : ""); target.focus(); };
    try { rec.start(); } catch { clearTimeout(watch); clearTimeout(cap); say("Voice isn't available right now; please type."); return; }
    on(true); say("Listening… tap to stop");
    stop = () => { try { rec.stop(); } catch {} setTimeout(() => { try { rec.abort(); } catch {} finish(); if (!failed) say(heard ? "Check the text, then send." : ""); }, 1500); };
  }
  btn.addEventListener("click", () => (stop ? stop() : server ? viaServer() : viaBrowser()));
  return btn;
}

// ---------- reports ----------
async function reportsView() {
  const today = S.me.today, fyStart = today.slice(0, 4) - (today.slice(5, 7) < "04" ? 1 : 0) + "-04-01";
  const st = { tab: store.get("report-tab") || "pnl", from: fyStart, to: today, ledger: "" };
  if (!S.ledgers) S.ledgers = await api("/api/ledgers?" + q({ company: S.company }));
  const out = el("div", {});
  const from = el("input", { type: "date", value: st.from, "aria-label": "From" }), to = el("input", { type: "date", value: st.to, "aria-label": "To" });
  const ledgerSel = el("select", { "aria-label": "Ledger" }, el("option", { value: "" }, "Choose a ledger…"), S.ledgers.map((l) => el("option", { value: l.name }, `${l.name} (${l.group})`)));
  const tabs = el("div", { class: "tabs", role: "tablist" });
  const fromLbl = el("span", {}, "From"), toLbl = el("span", {}, "to");
  const TABS = [["pnl", "Profit & loss"], ["balance-sheet", "Balance sheet"], ["trial-balance", "Trial balance"], ["cash-flow", "Cash flow"],
    ["receivables", "Receivables"], ["payables", "Payables"], ["gst", "GST"], ["stock", "Stock"], ["register", "Registers"],
    ["daybook", "Day book"], ["ledger", "Ledger statement"], ["expenses", "Expenses"]];
  const typeSel = el("select", { "aria-label": "Voucher type" }, ["Sales", "Purchase", "Receipt", "Payment"].map((t) => el("option", { value: t }, t + " register")));
  typeSel.addEventListener("change", () => load());
  async function load() {
    st.from = from.value; st.to = to.value; st.ledger = ledgerSel.value; store.set("report-tab", st.tab);
    tabs.replaceChildren(...TABS.map(([k, l]) => el("button", { role: "tab", "aria-selected": String(st.tab === k), class: st.tab === k ? "active" : null, onclick: () => { st.tab = k; load(); } }, l)));
    ledgerSel.hidden = st.tab !== "ledger"; typeSel.hidden = st.tab !== "register";
    const asOf = ["balance-sheet", "trial-balance", "stock", "receivables", "payables"].includes(st.tab);
    from.hidden = fromLbl.hidden = asOf; toLbl.textContent = asOf ? "As of" : "to";
    if (st.tab === "ledger" && !st.ledger) { out.replaceChildren(el("p", { class: "muted" }, "Pick a ledger to see its statement.")); return; }
    out.replaceChildren(skeletonRows());
    try {
      const r = await api(`/api/reports/${st.tab}?` + q({ company: S.company, from: st.from, to: st.to, ledger: st.ledger, type: typeSel.value }));
      out.replaceChildren(renderReport(st.tab, r.data), el("p", { class: "small muted" }, `Source: ${r.source.report} — ${r.source.detail}`));
    } catch (e) { out.replaceChildren(el("div", { class: "note bad" }, e.message)); }
  }
  from.addEventListener("change", load); to.addEventListener("change", load); ledgerSel.addEventListener("change", load);
  const csv = el("a", { class: "btn sm", href: "/api/export/receivables.csv?" + q({ company: S.company }), download: "" }, "Export receivables CSV");
  setTimeout(load);
  return el("div", {}, tabs, el("div", { class: "row card" }, fromLbl, from, toLbl, to, ledgerSel, typeSel, el("span", { class: "grow" }), csv), el("div", { class: "card", }, out));
}

function renderReport(tab, d) {
  const dr = (v) => (v < 0 ? inr(-v) + " Cr" : inr(v) + " Dr");
  switch (tab) {
    case "pnl": return el("div", {}, table(["", "Amount"], [["Sales", inr(d.sales)], ["Purchases", inr(d.purchases)], ["Direct expenses", inr(d.direct_expenses)],
      ["Gross profit", inr(d.gross_profit)], ["Other income", inr(d.other_income)], ["Indirect expenses", inr(d.indirect_expenses)],
      ["Net profit", inr(d.net_profit) + " (" + d.net_margin_pct + "%)"]], [0, 1]), el("p", { class: "small muted" }, d.note));
    case "receivables": case "payables":
      return el("div", {}, el("p", {}, "Total " + inr(d.total) + " as of " + d.as_of),
        table(["Party", "Outstanding", "0–30", "31–60", "61–90", "90+", "Oldest", "Last payment"],
          (d.parties || []).map((x) => [x.party, inr(x.outstanding), inr(x.d0_30), inr(x.d31_60), inr(x.d61_90), inr(x.d90_plus), x.oldest_days + " d", x.last_payment || "—"]), [0, 1, 1, 1, 1, 1, 1, 0]));
    case "daybook": return table(["Date", "Type", "No.", "Party", "Narration", "Amount"], (d || []).map((v) => [v.date, v.type, v.number, v.party, v.narration, inr(v.amount)]), [0, 0, 0, 0, 0, 1]);
    case "ledger": return el("div", {}, el("p", {}, `${d.ledger} (${d.group}) · opening ${dr(d.opening)} · closing ${dr(d.closing)}`),
      table(["Date", "Type", "No.", "Narration", "Debit", "Credit", "Balance"], d.rows.map((v) => [v.date, v.type, v.number, v.narration, v.debit ? inr(v.debit) : "", v.credit ? inr(v.credit) : "", dr(v.balance)]), [0, 0, 0, 0, 1, 1, 1]));
    case "expenses": return table(["Expense head", "Amount", "Vouchers"], (d || []).map((x) => [x.name, inr(x.amount), x.vouchers]), [0, 1, 1]);
    case "register": return table(["Date", "No.", "Party", "Narration", "Amount"], (d || []).map((v) => [v.date, v.number, v.party, v.narration, inr(v.amount)]), [0, 0, 0, 0, 1]);
    case "trial-balance": return el("div", {}, table(["Ledger", "Group", "Debit", "Credit"],
      [...d.rows.map((r) => [r.ledger, r.group, r.debit ? inr(r.debit) : "", r.credit ? inr(r.credit) : ""]), [el("b", {}, "Total"), "", el("b", {}, inr(d.total_debit)), el("b", {}, inr(d.total_credit))]], [0, 0, 1, 1]),
      d.opening_difference ? el("div", { class: "note warn" }, "Difference in opening balances: " + inr(d.opening_difference)) : el("div", { class: "note good" }, "✓ Debits equal credits"));
    case "balance-sheet": return el("div", { class: "grid two" },
      el("div", {}, el("h2", {}, "Liabilities"), table(["", "Amount"], [...d.liabilities.map((x) => [x.group, inr(x.amount)]), [el("b", {}, "Total"), el("b", {}, inr(d.total_liabilities))]], [0, 1])),
      el("div", {}, el("h2", {}, "Assets"), table(["", "Amount"], [...d.assets.map((x) => [x.group, inr(x.amount)]), [el("b", {}, "Total"), el("b", {}, inr(d.total_assets))]], [0, 1])),
      d.note ? el("p", { class: "small muted" }, d.note) : null);
    case "cash-flow": {
      const cats = [...new Set(d.months.flatMap((m) => [...Object.keys(m.inflows), ...Object.keys(m.outflows)]))];
      const rows = [["Opening", ...d.months.map((m) => inr(m.opening))]];
      for (const c of cats) { if (d.months.some((m) => m.inflows[c])) rows.push(["+ " + c, ...d.months.map((m) => m.inflows[c] ? inr(m.inflows[c]) : "")]); }
      for (const c of cats) { if (d.months.some((m) => m.outflows[c])) rows.push(["− " + c, ...d.months.map((m) => m.outflows[c] ? inr(m.outflows[c]) : "")]); }
      rows.push([el("b", {}, "Closing"), ...d.months.map((m) => el("b", {}, inr(m.closing)))]);
      return table(["", ...d.months.map((m) => m.month)], rows, [0, ...d.months.map(() => 1)]);
    }
    case "gst": return el("div", {}, table(["Month", "Taxable sales", "Output tax", "Input credit", "Net payable", "Due"],
      d.months.map((m) => [m.month, inr(m.taxable_sales), inr(m.output_cgst + m.output_sgst + m.output_igst), inr(m.input_cgst + m.input_sgst + m.input_igst), inr(m.net_payable), m.due_date]), [0, 1, 1, 1, 1, 0]),
      el("p", { class: "small muted" }, d.note));
    case "stock": return el("div", {}, el("p", {}, `Stock value ${inr(d.closing_value)} · dead stock ${inr(d.dead_value)}`),
      table(["Item", "Group", "Closing qty", "Avg cost", "Value", "Last sale", "Status"],
        d.items.map((i) => [i.item, i.group, i.closing_qty, inr(i.avg_cost), inr(i.closing_value), i.last_sale || "never",
          el("span", { class: "status " + (i.status === "dead" ? "failed" : i.status === "slow" ? "pending" : "posted") }, i.status === "dead" ? "✕ dead" : i.status === "slow" ? "! slow" : "✓ moving")]), [0, 0, 1, 1, 1, 0, 0]));
  }
  return el("div", {});
}

// ---------- CFO desk ----------
function lineChart(weeks) {
  const W = 640, H = 220, L = 60, R = 10, T = 10, B = 26, ih = H - T - B, iw = W - L - R;
  const vals = weeks.map((w) => w.closing), lo = Math.min(0, ...vals), hi = niceMax(Math.max(...vals));
  const y = (v) => T + ih - ((v - lo) / (hi - lo)) * ih, x = (i) => L + (iw * i) / (weeks.length - 1);
  const g = el("g", {});
  for (let i = 0; i <= 4; i++) { const v = lo + ((hi - lo) * i) / 4; g.append(el("line", { class: "gridline", x1: L, x2: W - R, y1: y(v), y2: y(v) }), el("text", { x: L - 8, y: y(v) + 4, "text-anchor": "end" }, tick(v))); }
  if (lo < 0) g.append(el("line", { class: "baseline", x1: L, x2: W - R, y1: y(0), y2: y(0) }));
  g.append(el("path", { d: vals.map((v, i) => `${i ? "L" : "M"}${x(i)},${y(v)}`).join(""), fill: "none", stroke: "var(--series-1)", "stroke-width": 2 }));
  const cross = el("line", { class: "baseline", x1: 0, x2: 0, y1: T, y2: T + ih, visibility: "hidden" });
  g.append(cross);
  weeks.forEach((w, i) => {
    g.append(el("circle", { cx: x(i), cy: y(w.closing), r: 4, fill: "var(--series-1)", stroke: "var(--surface-1)", "stroke-width": 2 }));
    if (i % 2 === 0) g.append(el("text", { x: x(i), y: H - 8, "text-anchor": "middle" }, w.start));
    const hit = el("rect", { class: "hit", x: x(i) - iw / weeks.length / 2, y: T, width: iw / weeks.length, height: ih });
    hit.addEventListener("mousemove", (e) => { cross.setAttribute("x1", x(i)); cross.setAttribute("x2", x(i)); cross.setAttribute("visibility", "visible");
      showTip(e, ["Week of " + w.start, "Closing " + inr(w.closing), "In " + inr(w.collections + w.new_sales + w.other), "Out " + inr(w.supplier_pay + w.new_purchases + w.expenses + w.gst)]); });
    hit.addEventListener("mouseleave", () => { cross.setAttribute("visibility", "hidden"); hideTip(); });
    g.append(hit);
  });
  return el("svg", { viewBox: `0 0 ${W} ${H}`, role: "img", "aria-label": "Projected bank and cash balance by week" }, g);
}

async function cfoView() {
  const wrap = el("div", {});
  const parties = (S.dashboard && S.dashboard.ageing.top || []).map((p) => p.party);
  const wi = { delay_party: "", delay_weeks: 4, extra_monthly: 0, order_amount: 0, order_collect_week: 6, early_pay_party: "", early_discount_pct: 2, skip_new_sales: false };
  const num = (k, label, step) => el("label", { class: "small" }, label, " ", el("input", { type: "text", inputmode: "numeric", value: String(wi[k] || ""), size: 9, onchange: (e) => { wi[k] = Number(e.target.value.replace(/[^0-9.]/g, "")) || 0; } }));
  const sel = (k, label) => el("label", { class: "small" }, label, " ", el("select", { onchange: (e) => { wi[k] = e.target.value; } }, el("option", { value: "" }, "—"), parties.map((p) => el("option", { value: p }, p))));
  const STATUS = { good: ["✓", "posted"], warn: ["!", "pending"], bad: ["✕", "failed"] };
  let base = null;
  async function load(scenario) {
    const d = await api("/api/cfo", { method: "POST", body: { company: S.company, what_if: scenario ? wi : {} } });
    if (!scenario) base = d;
    const f = d.forecast, wc = d.working_capital;
    const kpi = (label, value, sub) => el("div", { class: "card kpi" }, el("div", { class: "label" }, label), el("div", { class: "value" }, value), el("div", { class: "sub" }, sub));
    wrap.replaceChildren(
      el("div", { class: "grid kpis" },
        kpi("Cash today", inr(f.opening), "bank and cash"), kpi("Lowest in 13 weeks", inr(f.min_closing), "week of " + f.min_week + (scenario && base ? ` · base ${inr(base.forecast.min_closing)}` : "")),
        kpi("Customers pay in", Math.round(wc.dso_days) + " days", "DSO"), kpi("You pay suppliers in", Math.round(wc.dpo_days) + " days", "DPO · cash cycle " + Math.round(wc.cash_cycle_days) + " d")),
      el("div", { class: "grid two" },
        el("div", { class: "card" }, el("h2", {}, "Three things to do this week"), el("ol", {}, d.actions.map((a) => el("li", {}, el("b", {}, a.title), el("div", { class: "small muted" }, a.detail),
          a.kind === "collect" ? el("a", { href: "#/reminders", class: "small" }, "Send reminder →") : a.kind === "pay" ? el("button", { class: "btn sm", onclick: () => { S.draftText = `Paid ₹${Math.round(a.amount / 0.6)} to ${a.party} from HDFC`; location.hash = "#/entries"; } }, "Draft payment") : null)))),
        el("div", { class: "card" }, el("h2", {}, "Health check"), table(["", "Check", "Value"], d.checks.map((c) => [el("span", { class: "status " + STATUS[c.status][1], title: c.detail }, STATUS[c.status][0] + " " + c.status), c.name, c.value]), [0, 0, 1]))),
      chartCard("13-week cash forecast" + (scenario ? " (what-if)" : ""), () => lineChart(f.weeks),
        () => table(["Week", "Collections", "New sales", "Suppliers", "New purchases", "Expenses", "GST", "Other", "Closing"],
          f.weeks.map((w) => [w.start, inr(w.collections), inr(w.new_sales), inr(w.supplier_pay), inr(w.new_purchases), inr(w.expenses), inr(w.gst), inr(w.other), inr(w.closing)]), [0, 1, 1, 1, 1, 1, 1, 1, 1])),
      el("details", { class: "small muted" }, el("summary", {}, "Assumptions"), el("ul", {}, f.assumptions.map((a) => el("li", {}, a)))),
      el("div", { class: "card" }, el("h2", {}, "What if…"),
        el("div", { class: "row" }, sel("delay_party", "Customer pays late:"), num("delay_weeks", "by weeks")),
        el("div", { class: "row" }, num("extra_monthly", "New monthly cost ₹"), num("order_amount", "Big order ₹"), num("order_collect_week", "collected in week")),
        el("div", { class: "row" }, sel("early_pay_party", "Offer early-pay discount to:"), num("early_discount_pct", "discount %"),
          el("label", { class: "small" }, el("input", { type: "checkbox", onchange: (e) => { wi.skip_new_sales = e.target.checked; } }), " Stress test: no new sales")),
        el("div", { class: "row" }, el("button", { class: "btn primary", onclick: () => load(true) }, "Run scenario"), el("button", { class: "btn", onclick: () => load(false) }, "Reset"),
          el("button", { class: "btn", onclick: () => { S.askText = "Look at my 13-week cash forecast and health check. What are the biggest risks and what should I do?"; location.hash = "#/ask"; } }, "Ask AI to explain"))));
  }
  await load(false);
  return wrap;
}

// ---------- approver key (WebCrypto, non-extractable, IndexedDB) ----------
function idb() {
  return new Promise((res, rej) => { const r = indexedDB.open("agentlayer", 1); r.onupgradeneeded = () => r.result.createObjectStore("keys"); r.onsuccess = () => res(r.result); r.onerror = () => rej(r.error); });
}
async function idbGet(k) { const db = await idb(); return new Promise((res, rej) => { const r = db.transaction("keys").objectStore("keys").get(k); r.onsuccess = () => res(r.result); r.onerror = () => rej(r.error); }); }
async function idbPut(k, v) { const db = await idb(); return new Promise((res, rej) => { const t = db.transaction("keys", "readwrite"); t.objectStore("keys").put(v, k); t.oncomplete = () => res(); t.onerror = () => rej(t.error); }); }
async function idbDel(k) { const db = await idb(); return new Promise((res, rej) => { const t = db.transaction("keys", "readwrite"); t.objectStore("keys").delete(k); t.oncomplete = () => res(); t.onerror = () => rej(t.error); }); }
const b64 = (buf) => btoa(String.fromCharCode(...new Uint8Array(buf)));

function deviceLabel() {
  const ua = navigator.userAgent;
  const os = /iPhone|iPad/.test(ua) ? "iPhone" : /Android/.test(ua) ? "Android" : /Mac/.test(ua) ? "Mac" : /Windows/.test(ua) ? "Windows" : "device";
  const br = /Edg\//.test(ua) ? "Edge" : /Chrome\//.test(ua) ? "Chrome" : /Firefox\//.test(ua) ? "Firefox" : /Safari\//.test(ua) ? "Safari" : "Browser";
  return br + " on " + os;
}
// WhatsApp and similar apps open links in a built-in browser whose storage is
// separate (and may be cleared), so approval keys are only made in a real browser.
const inAppBrowser = () => /FBAN|FBAV|Instagram|WhatsApp|; wv\)/.test(navigator.userAgent);

// This device's approval key: created once, never exportable, kept in IndexedDB.
// Returns the key only when the server says this device may approve.
async function deviceKey(create) {
  let kp = await idbGet(S.me.user_id);
  if (!kp) {
    if (!create) return null;
    if (inAppBrowser()) throw new Error("Open this page in Chrome or Safari to approve: tap the menu and choose “Open in browser”. Approval keys aren't kept in WhatsApp's built-in browser.");
    kp = await crypto.subtle.generateKey({ name: "ECDSA", namedCurve: "P-256" }, false, ["sign", "verify"]); // private key can never be exported
    await idbPut(S.me.user_id, kp); // store first, so a network error can't lose it
  }
  const spki = b64(await crypto.subtle.exportKey("spki", kp.publicKey));
  const r = await api("/api/keys", { method: "POST", body: { spki, label: deviceLabel() } }); // idempotent: reports this device's status
  if (r.status === "revoked") { // a removed device's key is retired for good: start over with a new key, added again from the primary
    await idbDel(S.me.user_id);
    if (!create) return null;
    return deviceKey(true);
  }
  return { kp, spki, keyId: r.key_id, status: r.status, primary: r.is_primary };
}
async function ensureKey() {
  const k = await deviceKey(true);
  if (k.status === "pending") throw new Error("This device can't approve yet. On your primary device, open Settings → Approval devices and tap “Add this device”. You'll also get a WhatsApp alert.");
  S.me.has_key = true;
  return k;
}

// A translatable file button (the browser's own "Choose Files" can't be translated).
function filePicker(input, label) {
  const name = el("span", { class: "filepick-name" });
  input.addEventListener("change", () => { name.textContent = [...input.files].map((f) => f.name).join(", "); });
  return el("label", { class: "filepick" }, input, el("span", { class: "btn" }, icon("upload"), el("span", {}, label)), name);
}

// ---------- entries ----------
async function entriesView() {
  const wrap = el("div", {});
  const text = el("textarea", { placeholder: "e.g. Paid ₹12,500 to Om Logistics from HDFC  ·  Received 1.2 lakh from Sharma Traders  ·  Electricity bill 8,400 paid yesterday", maxlength: 500, "aria-label": "Describe the entry" });
  const draftMic = micButton(text, uiLang);
  text.value = S.draftText || ""; S.draftText = "";
  const preview = el("div", {});
  const list = el("div", {});
  const canDraft = S.me.role !== "viewer";

  if (!S.ledgers) S.ledgers = await api("/api/ledgers?" + q({ company: S.company }));
  const isBank = (l) => l.group === "Bank Accounts" || l.group === "Cash-in-Hand";
  const parties = S.ledgers.filter((l) => !isBank(l)), banks = S.ledgers.filter(isBank);

  // While typing, show the Tally ledgers that match the name being typed, so the
  // exact ledger goes in (no guessing later from a word like "Steel").
  const sugg = el("div", { class: "ledger-sugg", "aria-live": "polite" });
  const NOISE = new Set(["paid", "pay", "payment", "to", "from", "for", "received", "receive", "receipt", "got", "by", "in", "via", "the", "and", "account", "bank", "debited", "credited", "rs", "inr", "cash", "lakh", "k", "on", "at", "of", "today", "yesterday"]);
  const norm = (x) => x.toLowerCase().replace(/[^a-z0-9ऀ-ॿ஀-௿]+/g, " ").trim();
  function suggest() {
    const caret = text.selectionEnd ?? text.value.length;
    const upto = text.value.slice(0, caret);
    const toks = [...upto.matchAll(/\S+/g)];
    let found = null;
    for (let k = Math.min(3, toks.length); k >= 1 && !found; k--) {
      const tail = toks.slice(-k), phrase = norm(tail.map((m) => m[0]).join(" "));
      if (phrase.length < 2 || /^[\d\s.,₹]+$/.test(phrase) || NOISE.has(norm(tail[0][0]))) continue;
      const before = toks.length > k ? norm(toks[toks.length - k - 1][0]) : "";
      if (before === "for") continue; // "for steel" is what was bought, not who was paid
      if (parties.some((l) => norm(l.name) === phrase)) { sugg.replaceChildren(); return; } // already an exact ledger name
      // From the start of the name; mid-name only for two or more words ("Steel Supplies"), so a
      // lone common word like "steel" doesn't offer every ledger that contains it.
      const hits = parties.filter((l) => norm(l.name).startsWith(phrase) || (k > 1 && (" " + norm(l.name)).includes(" " + phrase))).slice(0, 6);
      if (hits.length) found = { at: tail[0].index, hits };
    }
    if (!found) { sugg.replaceChildren(); return; }
    sugg.replaceChildren(el("span", { class: "small muted" }, "Tally ledgers:"), ...found.hits.map((l) => el("button", { type: "button", class: "chip", onclick: () => {
      const after = text.value.slice(caret);
      const keep = after.slice(after.search(/\s|$/)); // drop the rest of a half-typed word
      text.value = text.value.slice(0, found.at) + l.name + (keep.startsWith(" ") ? "" : " ") + keep;
      const pos = found.at + l.name.length + 1; text.focus(); text.setSelectionRange(pos, pos); sugg.replaceChildren();
    } }, l.name, el("span", { class: "muted" }, " · " + l.group))));
    translateTree(sugg);
  }
  text.addEventListener("input", suggest); text.addEventListener("click", suggest);

  // The preview is editable: type, date, amount, party and bank. Every change is
  // re-checked against the books, and the server checks again on submit.
  function editor(pv) {
    const v = JSON.parse(JSON.stringify(pv.voucher));
    const bankLine = v.entries.find((e) => banks.some((b) => b.name === e.ledger)) || v.entries[1];
    const partyLine = v.entries.find((e) => e !== bankLine) || v.entries[0];
    const st = { type: v.type, date: v.date, amount: Math.abs(partyLine.amount), party: partyLine.ledger, bank: bankLine.ledger };
    let edited = false, seq = 0, checkErrs = pv.errors;
    const opt = (l, cur) => el("option", { value: l.name, selected: l.name === cur }, l.name);
    const groups = [...new Set(parties.map((l) => l.group))];
    const typeSel = el("select", { "aria-label": "Type" }, ["Payment", "Receipt"].map((t) => el("option", { value: t, selected: t === st.type }, tr(t))));
    const date = el("input", { type: "date", value: st.date, max: S.me.today, "aria-label": "Date" });
    const amount = el("input", { type: "text", inputmode: "decimal", value: String(st.amount), "aria-label": "Amount" });
    const partySel = el("select", { "aria-label": "Party" }, groups.map((g) => el("optgroup", { label: g }, parties.filter((l) => l.group === g).map((l) => opt(l, st.party)))));
    const bankSel = el("select", { "aria-label": "Bank / cash" }, banks.map((l) => opt(l, st.bank)));
    const notes = el("div", {}), tbl = el("div", {}), tag = el("span", { class: "small muted" });
    const submit = el("button", { class: "btn primary" }, "Submit for approval");
    const field = (label, c) => el("label", { class: "vfield" }, el("span", { class: "small muted" }, label), c);
    const unsure = (pv.warnings || []).filter((w) => /AI wasn't sure/.test(w)); // stays until submitted
    const build = () => {
      const amt = Math.round(Number(String(amount.value).replace(/[^0-9.]/g, "")) * 100) / 100;
      v.type = typeSel.value; v.date = date.value;
      v.entries = v.type === "Payment" ? [{ ledger: partySel.value, amount: -amt }, { ledger: bankSel.value, amount: amt }]
        : [{ ledger: bankSel.value, amount: -amt }, { ledger: partySel.value, amount: amt }];
    };
    const showNotes = (errs, warns) => {
      checkErrs = errs;
      notes.replaceChildren(...errs.map((e) => el("div", { class: "note bad" }, e)), ...warns.map((w) => el("div", { class: "note warn" }, "⚠ " + w)));
      submit.disabled = errs.length > 0; tbl.replaceChildren(voucherTable(v));
      translateTree(notes); translateTree(tbl);
    };
    async function changed() {
      edited = true; tag.textContent = tr("Edited — re-checked against your books"); build();
      const my = ++seq; submit.disabled = true;
      try {
        const r = await api("/api/drafts/check", { method: "POST", body: { company: S.company, voucher: v } });
        if (my !== seq) return;
        Object.assign(v, r.voucher);
        showNotes(r.errors, unsure.concat(r.warnings));
      } catch (e) { if (my === seq) showNotes([e.message], []); }
    }
    [typeSel, date, partySel, bankSel].forEach((c) => c.addEventListener("change", changed));
    amount.addEventListener("input", () => { clearTimeout(amount.t); amount.t = setTimeout(changed, 350); });
    submit.addEventListener("click", async () => {
      submit.disabled = true;
      try {
        await api("/api/drafts", { method: "POST", body: { company: S.company, text: text.value, method: pv.method, voucher: v, edited } });
        preview.replaceChildren(el("div", { class: "note good" }, "Sent for approval. Nothing reaches Tally until an owner signs it.")); translateTree(preview); loadList();
      } catch (x) { notes.append(el("div", { class: "note bad" }, x.message)); submit.disabled = checkErrs.length > 0; }
    });
    showNotes(pv.errors, pv.warnings);
    return el("div", { class: "card" },
      el("div", { class: "row" }, el("b", {}, "Check and correct before submitting"),
        el("span", { class: "muted small" }, pv.method === "ai" ? "· read by AI" : "· read by rules"),
        pv.cost ? el("span", { class: "muted small" }, `· $${pv.cost.usd.toFixed(5)}`) : null, tag),
      el("div", { class: "vedit" }, field("Type", typeSel), field("Date", date), field("Amount (₹)", amount), field("Party", partySel), field("Bank / cash", bankSel)),
      notes, tbl, el("div", { class: "row" }, submit));
  }

  async function doPreview() {
    sugg.replaceChildren();
    preview.replaceChildren(el("p", { class: "muted" }, "Reading…"));
    try {
      const pv = await api("/api/drafts/preview", { method: "POST", body: { company: S.company, text: text.value } });
      const v = pv.voucher;
      if (v && v.entries && v.entries.length === 2) { preview.replaceChildren(editor(pv)); translateTree(preview); return; }
      // no voucher: a plain message needs no box around it
      preview.replaceChildren(el("div", {}, ...pv.errors.map((e) => el("div", { class: "note bad" }, e)), ...pv.warnings.map((w) => el("div", { class: "note warn" }, "⚠ " + w))));
    } catch (e) { preview.replaceChildren(el("div", { class: "note bad" }, e.message)); }
  }

  let timer = null;
  async function loadList() {
    const ds = await api("/api/drafts?" + q({ company: S.company }));
    list.replaceChildren(ds.length ? el("div", { class: "grid" }, ds.map(draftCard)) : el("p", { class: "muted" }, "No entries yet."));
    clearTimeout(timer);
    if (ds.some((d) => d.status === "approved") && S.page === "entries") timer = setTimeout(loadList, 3000); // watch the connector post it
  }
  function draftCard(d) {
    const mine = d.created_by_id === S.me.user_id;
    const actions = el("div", { class: "row" });
    if (d.status === "pending" && S.me.role === "owner" && !mine) {
      actions.append(el("button", { class: "btn primary sm", onclick: () => approve(d) }, "Review & approve"),
        el("button", { class: "btn sm danger", onclick: async () => { await api(`/api/drafts/${d.id}/reject`, { method: "POST" }); loadList(); } }, "Reject"));
    } else if (d.status === "pending") actions.append(el("span", { class: "small muted" }, mine && S.me.role === "owner" ? "You drafted this, so another owner must approve it." : "Waiting for an owner to approve."));
    const by = `Drafted by ${d.created_by} ${ago(d.created_at)}` + (d.approved_by ? ` · approved by ${d.approved_by}` : "") + (d.posted_at ? ` · ${d.status} ${ago(d.posted_at)}` : "");
    return el("div", { class: "card" },
      el("div", { class: "row" }, el("span", { class: "status " + d.status }, d.status === "approved" ? "approved · posting…" : d.status),
        el("b", {}, `${d.voucher.type} ${inr(d.voucher.entries.reduce((s, e) => s + (e.amount > 0 ? e.amount : 0), 0))}`),
        el("span", { class: "muted" }, d.voucher.date), el("span", { class: "grow" }), actions),
      el("div", { class: "small muted" }, "“" + d.source_text + "”"), voucherTable(d.voucher),
      d.tally_result ? el("div", { class: "note " + (d.status === "posted" ? "good" : "bad") }, "Tally: " + d.tally_result) : null,
      el("div", { class: "small muted" }, by));
  }
  async function approve(d) {
    try {
      const { kp, spki } = await ensureKey();
      const { payload } = await api(`/api/drafts/${d.id}/payload`, { method: "POST", body: { spki } });
      const p = JSON.parse(payload); // the review shows exactly the bytes being signed
      const ok = await confirmModal(el("div", {},
        el("h2", {}, "Approve and sign this entry?"),
        el("p", {}, `${p.voucher.type} on ${p.voucher.date} in `, el("b", {}, p.company_name)),
        voucherTable(p.voucher),
        el("p", { class: "small muted" }, `Narration: ${p.voucher.narration}`),
        el("p", { class: "small muted" }, `Signed with your device key ${p.key_id}. Valid until ${new Date(p.expires_at).toLocaleString("en-IN")}. The Tally PC checks this signature before posting.`)));
      if (!ok) return;
      const sig = await crypto.subtle.sign({ name: "ECDSA", hash: "SHA-256" }, kp.privateKey, new TextEncoder().encode(payload));
      await api(`/api/drafts/${d.id}/approve`, { method: "POST", body: { signature: b64(sig) } });
      loadList();
    } catch (e) { alertModal(e.message); }
  }
  const billOut = el("div", {});
  const billInput = el("input", { type: "file", accept: "image/jpeg,image/png,image/webp,application/pdf", multiple: true, "aria-label": "Bill files" });
  async function readBills() {
    if (!billInput.files.length) return;
    if (billInput.files.length > 5) { billOut.replaceChildren(el("div", { class: "note bad" }, "Choose up to 5 bills.")); return; }
    const fd = new FormData(); fd.append("company", S.company); for (const f of billInput.files) fd.append("files", f);
    billOut.replaceChildren(el("p", { class: "muted" }, "Reading " + billInput.files.length + " bill(s)…"));
    try {
      const r = await fetch("/api/bills/extract", { method: "POST", body: fd, credentials: "same-origin", headers: { "X-Requested-With": "agentlayer", "X-Company": S.company || "" } });
      const res = await r.json(); if (!r.ok) throw new Error(res.error || "upload failed");
      billOut.replaceChildren(...res.map((pv) => {
        const x = pv.extract, kids = [el("div", { class: "row" }, el("b", {}, pv.file), x ? el("span", { class: "muted small" }, `${x.vendor_name} · Inv ${x.invoice_number} · ${x.invoice_date} · total ${inr(x.total)}`) : null,
          pv.cost ? el("span", { class: "muted small" }, `· $${pv.cost.usd.toFixed(4)}`) : null)];
        pv.errors.forEach((e) => kids.push(el("div", { class: "note bad" }, e)));
        pv.warnings.forEach((w) => kids.push(el("div", { class: "note warn" }, "⚠ " + w)));
        if (pv.voucher && pv.voucher.entries && pv.voucher.entries.length) {
          // What it was booked to (goods, freight, repairs…) can be changed; the server checks it again on submit.
          const heads = (S.ledgers || []).filter((l) => ["Purchase Accounts", "Direct Expenses", "Indirect Expenses"].includes(l.group));
          const vt = el("div", {}, voucherTable(pv.voucher));
          let edited = false;
          const head = heads.length ? el("label", { class: "vfield bill-head" }, el("span", { class: "small muted" }, "Booked to"),
            el("select", { "aria-label": "Booked to", onchange: (e) => { pv.voucher.entries[0].ledger = e.target.value; edited = true; vt.replaceChildren(voucherTable(pv.voucher)); translateTree(vt); } },
              heads.map((l) => el("option", { value: l.name, selected: l.name === pv.voucher.entries[0].ledger }, `${l.name} (${l.group})`)))) : null;
          if (head) kids.push(head);
          kids.push(vt);
          kids.push(el("button", { class: "btn primary", disabled: pv.errors.length > 0, onclick: async (e) => { e.target.disabled = true;
            try { await api("/api/drafts", { method: "POST", body: { company: S.company, text: pv.voucher.narration, method: "ai", voucher: pv.voucher, edited } }); e.target.replaceWith(el("span", { class: "note good" }, "Sent for approval")); loadList(); }
            catch (x2) { e.target.disabled = false; alertModal(x2.message); } } }, "Submit purchase for approval"));
        }
        return el("div", { class: "card" }, kids);
      }));
    } catch (e) { billOut.replaceChildren(el("div", { class: "note bad" }, e.message)); }
  }
  await loadList();
  wrap.append(canDraft ? el("div", { class: "card" }, el("h2", {}, "Upload supplier bills"), el("div", { class: "row" }, filePicker(billInput, "Choose bill photos or PDFs"),
      el("button", { class: "btn primary", onclick: readBills }, "Read bills"), el("span", { class: "small muted" }, "Photos or PDFs, up to 5 × 10 MB. AI reads them; GST maths is double-checked; files aren't stored.")), billOut) : null,
    canDraft ? el("div", { class: "card" }, el("h2", {}, "Draft an entry"), text, sugg,
    el("div", { class: "row" }, el("button", { class: "btn primary", onclick: doPreview }, "Preview"), draftMic, draftMic && draftMic.status,
      el("span", { class: "small muted" }, "Payments and receipts. You review it, an owner approves it, then it posts to Tally.")), preview) : null,
    el("h2", {}, "Entries"), list);
  if (text.value) setTimeout(doPreview);
  return wrap;
}

function voucherTable(v) {
  return table(["Ledger", "Debit", "Credit"], v.entries.map((e) => [e.ledger, e.amount < 0 ? inr(-e.amount) : "", e.amount > 0 ? inr(e.amount) : ""]), [0, 1, 1]);
}

function confirmModal(body, okLabel = "Sign & approve", danger = false) {
  return new Promise((res) => {
    const close = (v) => { bg.remove(); res(v); };
    const ok = el("button", { class: danger ? "btn danger" : "btn primary", onclick: () => close(true) }, okLabel);
    const bg = el("div", { class: "modal-bg", onclick: (e) => { if (e.target === bg) close(false); } },
      el("div", { class: "card modal", role: "dialog", "aria-modal": "true" }, body, el("div", { class: "row" }, ok, el("button", { class: "btn", onclick: () => close(false) }, "Cancel"))));
    document.body.append(bg); ok.focus();
  });
}
function alertModal(msg) {
  const bg = el("div", { class: "modal-bg", onclick: () => bg.remove() }, el("div", { class: "card modal" }, el("div", { class: "note bad" }, msg), el("button", { class: "btn" }, "OK")));
  document.body.append(bg);
}

// ---------- reminders ----------
async function remindersView() {
  const d = await api("/api/reminders?" + q({ company: S.company }));
  let rl = store.get("rem-lang") || lang();
  const msg = (p) => p["message_" + rl] || p.message_en;
  const link = (p) => p["link_" + rl] || p.link_en;
  const preview = el("p", {});
  const shares = {};
  const body = el("div", {});
  function draw() {
    if (d.parties[0]) preview.textContent = msg(d.parties[0]);
    body.replaceChildren(table(["Customer", "Outstanding", "Overdue (30+ d)", "Oldest", "Last payment", ""],
      d.parties.map((p) => [p.party, inr(p.outstanding), inr(p.overdue), p.oldest_days + " d", p.last_payment || "—",
        el("div", { class: "row" },
          el("a", { class: "btn sm primary", href: link(p), target: "_blank", rel: "noopener noreferrer" }, "WhatsApp"),
          p.email ? el("a", { class: "btn sm", href: `mailto:${encodeURIComponent(p.email)}?subject=${encodeURIComponent("Payment reminder — " + inr(p.outstanding))}&body=${encodeURIComponent(msg(p) + (shares[p.party] ? "\n\nYour statement: " + shares[p.party] : ""))}` }, "Email") : null,
          el("button", { class: "btn sm", onclick: async (e) => { try { const r = await api("/api/share", { method: "POST", body: { company: S.company, party: p.party, days: 7 } });
            shares[p.party] = r.url; await navigator.clipboard.writeText(r.url).catch(() => {}); e.target.textContent = "Link copied (7 days)"; } catch (x) { e.target.textContent = x.message; } } }, "Share statement"),
          el("button", { class: "btn sm", onclick: async (e) => { try { await navigator.clipboard.writeText(msg(p)); e.target.textContent = "Copied"; } catch { e.target.textContent = "Copy failed"; } } }, "Copy"))]),
      [0, 1, 1, 1, 0, 0]));
  }
  draw();
  const toggle = el("div", { class: "tabs" }, LANGS.map(([k, l]) => el("button", { class: rl === k ? "active" : null, onclick: (e) => { rl = k; store.set("rem-lang", k); [...e.target.parentNode.children].forEach((b) => b.classList.toggle("active", b === e.target)); draw(); } }, l)));
  return el("div", {}, el("div", { class: "note info" }, `${d.parties.length} customers owe ${inr(d.total)} as of ${d.as_of}. "WhatsApp" opens your own WhatsApp with the message ready; you choose the contact and press send. Nothing is sent automatically.`),
    toggle, el("div", { class: "card" }, body),
    d.parties[0] ? el("div", { class: "card" }, el("h2", {}, "Message preview"), preview) : null);
}

// ---------- audit ----------
async function auditView() {
  const d = await api("/api/audit");
  const LABEL = { login: "Signed in", login_failed: "Failed sign-in", draft_created: "Drafted entry", draft_approved: "Approved & signed", draft_rejected: "Rejected", draft_posted: "Posted to Tally", draft_failed: "Tally refused", approver_key_registered: "Registered approval key" };
  return el("div", { class: "grid" },
    el("div", { class: "card" }, el("h2", {}, "Activity"), table(["When", "Who", "What", "Details"],
      d.events.map((e) => [new Date(e.at).toLocaleString("en-IN"), e.actor, LABEL[e.action] || e.action, Object.entries(e.detail || {}).map(([k, v]) => `${k}: ${typeof v === "number" ? v.toLocaleString("en-IN") : v}`).join(" · ")]))),
    el("div", { class: "card" }, el("h2", {}, "Sync from Tally"), table(["When", "Device", "Kind", "Records", "Accepted", "Stale", "Deleted"],
      d.syncs.map((s) => [new Date(s.at).toLocaleString("en-IN"), s.Device, s.Kind, s.Records, s.Accepted, s.Stale, s.Tombstoned]), [0, 0, 0, 1, 1, 1, 1])));
}

// ---------- usage (only when cost display is enabled) ----------
async function usageView() {
  const d = await api("/api/usage");
  const total = d.tiers.reduce((s, t) => s + t.usd, 0), answers = d.tiers.reduce((s, t) => s + t.answers, 0);
  const free = d.tiers.filter((t) => ["rules", "cache"].includes(t.tier)).reduce((s, t) => s + t.answers, 0);
  const NAME = { rules: "Rules (SQL + template)", cache: "Answer cache", classifier: "Haiku classifier", agent: "Opus analysis", extract: "Haiku entry reading" };
  return el("div", {},
    el("div", { class: "grid kpis" },
      el("div", { class: "card kpi" }, el("div", { class: "label" }, "AI spend this month"), el("div", { class: "value" }, "$" + total.toFixed(4)), el("div", { class: "sub" }, `budget $${d.budget_usd.toFixed(2)}`)),
      el("div", { class: "card kpi" }, el("div", { class: "label" }, "Answers"), el("div", { class: "value" }, answers), el("div", { class: "sub" }, `${free} answered with no AI call`)),
      el("div", { class: "card kpi" }, el("div", { class: "label" }, "Avg cost per answer"), el("div", { class: "value" }, "$" + (answers ? total / answers : 0).toFixed(5)), el("div", { class: "sub" }, "estimate from token usage"))),
    el("div", { class: "card" }, el("h2", {}, "By path"), table(["Path", "Answers", "Input tokens", "Output tokens", "Cost (USD)"],
      d.tiers.map((t) => [NAME[t.tier] || t.tier, t.answers, t.input_tokens.toLocaleString(), t.output_tokens.toLocaleString(), "$" + t.usd.toFixed(5)]), [0, 1, 1, 1, 1])),
    el("p", { class: "small muted" }, "Visible only because cost display is enabled for this workspace. Customers don't see this by default."));
}

// ---------- bank reconciliation (statement parsed on this device) ----------
function parseCSV(text) {
  const rows = []; let row = [], f = "", q = false;
  for (let i = 0; i < text.length; i++) {
    const c = text[i];
    if (q) { if (c === '"' && text[i + 1] === '"') { f += '"'; i++; } else if (c === '"') q = false; else f += c; }
    else if (c === '"') q = true; else if (c === ",") { row.push(f); f = ""; } else if (c === "\n" || c === "\r") { if (c === "\r" && text[i + 1] === "\n") i++; row.push(f); rows.push(row); row = []; f = ""; } else f += c;
  }
  if (f || row.length) { row.push(f); rows.push(row); }
  return rows.filter((r) => r.some((x) => x.trim()));
}
const MON = { jan: 1, feb: 2, mar: 3, apr: 4, may: 5, jun: 6, jul: 7, aug: 8, sep: 9, oct: 10, nov: 11, dec: 12 };
function parseDate(s) {
  s = s.trim(); let m;
  if ((m = s.match(/^(\d{4})-(\d{1,2})-(\d{1,2})/))) return `${m[1]}-${m[2].padStart(2, "0")}-${m[3].padStart(2, "0")}`;
  if ((m = s.match(/^(\d{1,2})[\/\-.](\d{1,2})[\/\-.](\d{2,4})/))) { const y = m[3].length === 2 ? "20" + m[3] : m[3]; return `${y}-${m[2].padStart(2, "0")}-${m[1].padStart(2, "0")}`; }
  if ((m = s.match(/^(\d{1,2})[\s\-]([A-Za-z]{3})[a-z]*[\s\-,]+(\d{2,4})/))) { const y = m[3].length === 2 ? "20" + m[3] : m[3]; return `${y}-${String(MON[m[2].toLowerCase()] || 1).padStart(2, "0")}-${m[1].padStart(2, "0")}`; }
  return "";
}
const money = (s) => Number(String(s || "").replace(/[^0-9.\-]/g, "")) || 0;
function statementLines(rows) {
  const hi = rows.findIndex((r) => r.some((c) => /date/i.test(c)));
  if (hi < 0) throw new Error("Couldn't find a header row with a Date column.");
  const h = rows[hi].map((c) => c.toLowerCase());
  const col = (re) => h.findIndex((c) => re.test(c));
  const d = col(/date/), desc = col(/narration|description|particular|details|remarks/), dr = col(/withdraw|debit|dr\b/), cr = col(/deposit|credit|cr\b/), amt = col(/^amount/);
  return rows.slice(hi + 1).map((r) => ({ date: parseDate(r[d] || ""), desc: (r[desc] || "").trim(),
    amount: amt >= 0 && dr < 0 ? money(r[amt]) : money(r[cr]) - money(r[dr]) })).filter((l) => l.date && l.amount);
}
async function bankrecView() {
  if (!S.ledgers) S.ledgers = await api("/api/ledgers?" + q({ company: S.company }));
  const banks = S.ledgers.filter((l) => l.group === "Bank Accounts");
  const bankSel = el("select", { "aria-label": "Bank ledger" }, banks.map((b) => el("option", { value: b.name }, b.name)));
  const file = el("input", { type: "file", accept: ".csv,text/csv", "aria-label": "Bank statement CSV" });
  const out = el("div", {});
  async function run() {
    if (!file.files[0]) return;
    try {
      const lines = statementLines(parseCSV(await file.files[0].text())); // parsed here, on your device
      out.replaceChildren(el("p", { class: "muted" }, `Matching ${lines.length} statement lines…`));
      const r = await api("/api/bankrec/match", { method: "POST", body: { company: S.company, bank: bankSel.value, lines } });
      const draft = (t) => { S.draftText = t; location.hash = "#/entries"; };
      const day = (d) => d ? new Date(d + "T00:00:00").toLocaleDateString(uiLang() === "en" ? "en-IN" : uiLang() === "ar" ? "ar-u-nu-latn" : uiLang() + "-IN", { day: "numeric", month: "short" }) : "";
      const decide = r.only_in_statement.filter((u) => ["bounce", "duplicate", "unknown_in"].includes(u.kind)).length;
      const what = (u) => {
        const v = { party: u.party || "?", amount: inr(Math.abs(u.line.amount)), date: day(u.related) };
        const note = (cls, text, ...btns) => el("div", { class: "rec-what" }, el("span", { class: "badge " + cls }, tr(KIND_LABEL[u.kind])), el("div", { class: "small" }, tf(text, v)), btns.length ? el("div", { class: "row" }, ...btns) : null);
        const b = (label, fn, primary) => el("button", { class: "btn sm" + (primary ? " primary" : ""), onclick: fn }, tf(label, v));
        switch (u.kind) {
          case "bounce": return u.line.amount < 0
            ? note("bad", "Cheque from {party} bounced (deposited {date}). The deposit and the return cancel out, so there's nothing to post. Their dues are still open.", b("Remind {party}", () => { location.hash = "#/reminders"; }, true))
            : note("bad", "Cheque deposit that came back unpaid on {date}. Nothing to post.");
          case "bounce_reverse": return note("bad", "Cheque from {party} bounced, but the receipt is already in Tally. It needs reversing, and their dues reopen.", b("Draft reversal", () => draft(u.suggestion), true));
          case "duplicate": return note("warn", "Looks like a second payment to {party}: the same amount went out on {date}. Ask them to refund it or adjust it against the next bill.",
            b("Copy message to {party}", async (e) => {
              const msg = tf("Dear {party}, our records show we paid you {amount} twice, on {date} and {date2}. Please refund the extra payment or adjust it against our next bill. Thank you.", { ...v, date2: day(u.line.date) });
              try { await navigator.clipboard.writeText(msg); e.target.textContent = tr("Copied"); } catch { alertModal(msg); }
            }, true), b("It's a real payment", () => draft(u.suggestion)));
          case "charges": return note("muted", "Bank charges.", b("Draft entry", () => draft(u.suggestion)));
          case "unknown_in": return note("warn", "Money from someone who isn't in Tally. Find out who sent it before posting.", b("Draft (pick party)", () => draft(u.suggestion)));
        }
        return note("muted", "Not in Tally yet.", b(u.party ? "Draft entry" : "Draft (pick party)", () => draft(u.suggestion), true));
      };
      out.replaceChildren(
        el("div", { class: "grid kpis" }, ...[["Matched", r.matched.length], ["To post", r.only_in_statement.length - decide], ["Need a decision", decide], ["In books, not in statement", r.only_in_books.length]]
          .map(([l, v]) => el("div", { class: "card kpi" }, el("div", { class: "label" }, l), el("div", { class: "value" }, v)))),
        el("div", { class: "card" }, el("h2", {}, "In the statement but not in Tally"), r.only_in_statement.length ? el("div", { class: "scroll" }, table(["Date", "Description", "Amount", "What it is"],
          r.only_in_statement.map((u) => [u.line.date, u.line.desc, inr(u.line.amount), what(u)]), [0, 0, 1, 0])) : el("p", { class: "muted" }, "Nothing missing.")),
        el("div", { class: "card" }, el("h2", {}, "In Tally but not on the statement"), r.only_in_books.length ? table(["Date", "Type", "Narration", "Debit", "Credit"],
          r.only_in_books.map((v) => [v.date, v.type, v.narration, v.debit ? inr(v.debit) : "", v.credit ? inr(v.credit) : ""]), [0, 0, 0, 1, 1]) : el("p", { class: "muted" }, "Everything in Tally cleared the bank.")),
        el("details", {}, el("summary", {}, `${r.matched.length} matched lines`), table(["Statement date", "Description", "Amount", "Tally date", "Voucher"],
          r.matched.map((m) => [m.line.date, m.line.desc, inr(m.line.amount), m.book.date, m.book.type + " " + m.book.number]), [0, 0, 1, 0, 0])));
    } catch (e) { out.replaceChildren(el("div", { class: "note bad" }, e.message)); }
  }
  return el("div", {}, el("div", { class: "card" }, el("h2", {}, "Reconcile a bank statement"), el("div", { class: "row" }, bankSel, filePicker(file, "Choose statement CSV"), el("button", { class: "btn primary", onclick: run }, "Reconcile")),
    el("p", { class: "small muted" }, "Export your statement as CSV from net banking. It is read in this browser; only dates, descriptions and amounts are sent for matching. Missing entries become drafts that an owner approves.")), out);
}

// ---------- quotations -> sales orders ----------
async function quotesView() {
  if (!S.ledgers) S.ledgers = await api("/api/ledgers?" + q({ company: S.company }));
  const items = await api("/api/items?" + q({ company: S.company }));
  const customers = S.ledgers.filter((l) => l.group === "Sundry Debtors");
  const party = el("select", { "aria-label": "Customer" }, customers.map((c) => el("option", { value: c.name }, c.name)));
  const gst = el("select", { "aria-label": "GST" }, (isUAE() ? [5, 0] : [18, 12, 5, 28, 0]).map((g) => el("option", { value: g }, g + "% " + taxName())));
  const lines = []; const body = el("tbody", {}); const totals = el("p", {});
  const addLine = () => {
    const it = el("select", {}, items.map((i) => el("option", { value: i.name }, `${i.name} (stock ${i.stock})`)));
    const qty = el("input", { type: "text", inputmode: "numeric", value: "10", size: 6 }), rate = el("input", { type: "text", inputmode: "decimal", size: 9 }), disc = el("input", { type: "text", inputmode: "decimal", value: "0", size: 4 });
    const setRate = () => { const x = items.find((i) => i.name === it.value); rate.value = x && x.rate ? x.rate : ""; calc(); };
    [it, qty, rate, disc].forEach((x) => x.addEventListener("input", calc)); it.addEventListener("change", setRate);
    lines.push({ it, qty, rate, disc }); body.append(el("tr", {}, el("td", {}, it), el("td", {}, qty), el("td", {}, rate), el("td", {}, disc))); setRate();
  };
  function calc() { const t = lines.reduce((s, l) => s + money(l.qty.value) * money(l.rate.value) * (1 - money(l.disc.value) / 100), 0); const g = t * Number(gst.value) / 100; totals.textContent = `Taxable ${inr(t)} + GST ${inr(g)} = ${inr(t + g)}`; }
  gst.addEventListener("change", calc);
  const list = el("div", {});
  async function loadList() {
    const qs = await api("/api/quotes?" + q({ company: S.company }));
    list.replaceChildren(qs.length ? table(["No.", "Customer", "Total", "Status", ""], qs.map((x) => [x.number, x.party, inr(x.doc.total),
      el("span", { class: "status " + (x.status === "open" ? "pending" : "posted") }, x.status),
      el("div", { class: "row" }, el("button", { class: "btn sm", onclick: () => printQuote(x) }, "Print / PDF"),
        x.status === "open" ? el("button", { class: "btn sm primary", onclick: async () => { try { await api(`/api/quotes/${x.id}/order`, { method: "POST" }); loadList(); alertModal("Sales order drafted. An owner approves it on the Entries page before it goes to Tally."); } catch (e) { alertModal(e.message); } } }, "Convert to sales order") : null)]), [0, 0, 1, 0, 0]) : el("p", { class: "muted" }, "No quotations yet."));
  }
  function printQuote(x) {
    const co = S.me.companies.find((c) => c.guid === S.company).name, d = x.doc;
    const w = window.open("", "_blank"); if (!w) return; w.opener = null;
    const doc = w.document; doc.title = "Quotation " + x.number;
    const pageEl = (t, a, ...k) => { const n = doc.createElement(t); for (const [kk, v] of Object.entries(a || {})) n.setAttribute(kk, v); n.append(...k); return n; };
    doc.body.append(pageEl("h2", {}, co), pageEl("p", {}, `Quotation ${x.number} · ${d.date} · valid ${d.validity_days} days`), pageEl("p", {}, "To: " + d.party),
      pageEl("table", { border: "1", cellpadding: "6", cellspacing: "0" }, pageEl("tr", {}, ...["Item", "Qty", "Rate", "Disc %", "Amount"].map((h) => pageEl("th", {}, h))),
        ...d.lines.map((l) => pageEl("tr", {}, pageEl("td", {}, l.item), pageEl("td", {}, String(l.qty)), pageEl("td", {}, inr(l.rate)), pageEl("td", {}, String(l.discount_pct)), pageEl("td", {}, inr(l.qty * l.rate * (1 - l.discount_pct / 100)))))),
      pageEl("p", {}, `Taxable ${inr(d.taxable)} · GST ${d.gst_pct}% ${inr(d.tax)} · Total ${inr(d.total)}`), pageEl("p", {}, d.notes || ""));
    w.print();
  }
  addLine(); await loadList();
  const notes = el("input", { type: "text", placeholder: "Notes / terms (optional)", maxlength: 300, size: 40 });
  return el("div", {}, el("div", { class: "card" }, el("h2", {}, "New quotation"), el("div", { class: "row" }, party, gst, notes),
    el("div", { class: "scroll" }, el("table", { class: "tbl" }, el("thead", {}, el("tr", {}, ["Item", "Qty", "Rate", "Disc %"].map((h) => el("th", {}, h)))), body)),
    el("div", { class: "row" }, el("button", { class: "btn sm", onclick: addLine }, "+ Line"), totals, el("span", { class: "grow" }),
      el("button", { class: "btn primary", onclick: async () => { try {
        await api("/api/quotes", { method: "POST", body: { company: S.company, doc: { party: party.value, gst_pct: Number(gst.value), notes: notes.value, validity_days: 15,
          lines: lines.map((l) => ({ item: l.it.value, qty: money(l.qty.value), rate: money(l.rate.value), discount_pct: money(l.disc.value) })) } } }); loadList(); } catch (e) { alertModal(e.message); } } }, "Save quotation"))),
    el("div", { class: "card" }, el("h2", {}, "Quotations"), list));
}

// ---------- packs ----------
async function packsView() {
  const month = el("input", { type: "month", value: S.me.today.slice(0, 7), "aria-label": "Month" });
  const dl = (pack, label) => el("button", { class: "btn", onclick: () => { location.href = `/api/packs/${pack}.xlsx?` + q({ company: S.company, month: month.value, lang: uiLang() }); } }, label);
  const checklist = el("div", {}), sched = el("div", {});
  async function loadClose() {
    const items = await api("/api/close?" + q({ company: S.company, month: month.value }));
    const ST = { done: ["✓ done", "posted"], attention: ["! attention", "pending"], manual: ["○ manual", "approved"] };
    checklist.replaceChildren(table(["", "Check", "Detail"], items.map((i) => [el("span", { class: "status " + ST[i.status][1] }, ST[i.status][0]), i.item, i.detail])));
  }
  async function loadSched() {
    const d = await api("/api/schedules?" + q({ company: S.company }));
    const pack = el("select", {}, [["mis", "MIS pack"], ["dunning", "Dunning pack"], ["close", "Close checklist"]].map(([v, l]) => el("option", { value: v }, l)));
    const freq = el("select", {}, el("option", { value: "monthly" }, "Monthly on day"), el("option", { value: "weekly" }, "Weekly on weekday (1=Mon)"));
    const day = el("input", { type: "text", inputmode: "numeric", value: "1", size: 3 });
    sched.replaceChildren(
      S.me.role === "owner" ? el("div", { class: "row" }, pack, freq, day, el("button", { class: "btn", onclick: async () => { try { await api("/api/schedules", { method: "POST", body: { company: S.company, pack: pack.value, frequency: freq.value, day: Number(day.value) } }); loadSched(); } catch (e) { alertModal(e.message); } } }, "Schedule")) : null,
      d.schedules.length ? table(["Pack", "When", "Last run", ""], d.schedules.map((x) => [x.Pack, `${x.Frequency} · day ${x.Day}`, x.LastRun ? new Date(x.LastRun).toLocaleString("en-IN") : "not yet",
        S.me.role === "owner" ? el("button", { class: "btn sm danger", onclick: async () => { await api(`/api/schedules/${x.ID}/delete`, { method: "POST" }); loadSched(); } }, "Remove") : ""])) : el("p", { class: "muted" }, "No schedules."),
      d.files.length ? el("div", {}, el("h2", {}, "Generated files"), table(["File", "Created", ""], d.files.map((f) => [f.Filename, new Date(f.Created).toLocaleString("en-IN"), el("a", { href: `/api/packfiles/${f.ID}` }, "Download")]))) : null);
  }
  month.addEventListener("change", loadClose);
  await Promise.all([loadClose(), loadSched()]);
  return el("div", {},
    el("div", { class: "card" }, el("h2", {}, "Download a pack"), el("div", { class: "row" }, month, dl("mis", "MIS pack (Excel)"), dl("dunning", "Dunning pack"), dl("close", "Close checklist")),
      el("p", { class: "small muted" }, "Built from the same reports you see in the app, so the numbers always agree.")),
    el("div", { class: "card" }, el("h2", {}, "Month-end close checklist"), checklist),
    el("div", { class: "card" }, el("h2", {}, "Schedules"), sched));
}

// ---------- settings ----------
async function settingsView() {
  const d = await api("/api/security");
  const mfa = el("div", {}), wa = el("div", {}), toks = el("div", {}), devs = el("div", {}), alerts = el("div", {}), notif = el("div", {});
  async function drawNotif() {
    const st = await pushState();
    const test = el("button", { class: "btn sm", onclick: async () => { try { await api("/api/push/test", { method: "POST" }); } catch (e) { alertModal(e.message); } } }, "Send a test");
    const on = el("button", { class: "btn primary", onclick: async () => { try { await pushOn(); } catch (e) { alertModal(e.message); } drawNotif(); } }, "Turn on notifications");
    const off = el("button", { class: "btn sm", onclick: async () => { await pushOff().catch(() => {}); drawNotif(); } }, "Turn off");
    const what = el("p", { class: "small muted" }, "Alerts that fire, entries waiting for your approval, and entries posted or rejected. Shown on this device even when the app is closed.");
    const views = {
      on: [el("div", { class: "row" }, el("span", { class: "note good grow" }, "✓ On for this device"), test, off)],
      off: [on],
      denied: [el("p", { class: "note warn" }, "Notifications are blocked for this site. Allow them in the browser's site settings, then come back here.")],
      "ios-install": [el("p", { class: "note info" }, "On iPhone, first add this app to your Home Screen (Share → Add to Home Screen), then turn on notifications.")],
      "server-off": [el("p", { class: "note info" }, "Notifications aren't set up on this server yet.")],
      unsupported: [el("p", { class: "note info" }, "This browser can't show notifications. Use Chrome, Edge, Firefox or Safari.")],
    };
    notif.replaceChildren(...(views[st] || views.unsupported), what);
  }
  async function drawAlerts() {
    try {
      const ws = await api("/api/watches?" + q({ company: S.company }));
      alerts.replaceChildren(el("p", { class: "small muted" }, "Alerts are checked after every Tally sync. Create one by asking, e.g. “remind me when I receive payment from Sharma Traders”."),
        ...(ws.length ? ws.map((w) => el("div", { class: "row alert-row" }, el("span", { class: "grow no-tr" }, w.readback),
          w.fired_count ? el("span", { class: "small muted" }, "fired " + w.fired_count + "×") : null,
          el("button", { class: "btn sm danger", onclick: async () => { await api(`/api/watches/${w.id}/stop`, { method: "POST" }).catch((e) => alertModal(e.message)); drawAlerts(); } }, "Stop")))
          : [el("p", { class: "muted" }, "No alerts yet.")]));
    } catch (e) { alerts.replaceChildren(el("p", { class: "note bad" }, e.message)); }
  }
  async function drawDevices() {
    if (S.me.role !== "owner") return;
    try {
      const [list, mine] = await Promise.all([api("/api/devices"), deviceKey(false)]);
      const meIsPrimary = mine && mine.primary && mine.status === "active";
      const rows = list.map((x) => {
        const here = mine && mine.keyId === x.key_id;
        const badge = el("span", { class: "status " + (x.status === "pending" ? "pending" : "posted") }, x.is_primary ? "primary" : x.status === "pending" ? "waiting" : "active");
        const add = x.status === "pending" && meIsPrimary ? el("button", { class: "btn sm primary", onclick: () => endorse(x, mine) }, "Add this device") : null;
        const del = el("button", { class: "btn sm danger", onclick: () => revoke(x) }, "Remove");
        return el("div", { class: "row" }, el("b", {}, x.label), here ? el("span", { class: "muted small" }, "This device") : null, badge, el("span", { class: "grow" }), add, del);
      });
      devs.replaceChildren(el("p", { class: "small muted" }, "Devices that can approve entries for you. Your primary device is the one pinned on the Tally PC; other devices must be added from it."),
        ...(rows.length ? rows : [el("p", { class: "muted" }, "No approval devices yet. The first time you approve an entry, this browser becomes your primary device.")]));
    } catch (e) { devs.replaceChildren(el("p", { class: "note bad" }, e.message)); }
  }
  async function endorse(x, mine) {
    try {
      const { payload } = await api(`/api/devices/${x.key_id}/endorse-payload`, { method: "POST", body: { endorser_spki: mine.spki } });
      const ok = await confirmModal(el("div", {}, el("h2", {}, "Add this device as an approval device?"), el("p", {}, el("b", {}, x.label)),
        el("p", { class: "small muted" }, "Only add a device you are holding yourself. The Tally PC will check this approval from your primary device before trusting it.")), "Sign & add device");
      if (!ok) return;
      const sig = await crypto.subtle.sign({ name: "ECDSA", hash: "SHA-256" }, mine.kp.privateKey, new TextEncoder().encode(payload));
      await api(`/api/devices/${x.key_id}/endorse`, { method: "POST", body: { endorser_spki: mine.spki, signature: b64(sig) } });
      drawDevices();
    } catch (e) { alertModal(e.message); }
  }
  async function revoke(x) {
    const ok = await confirmModal(el("div", {}, el("h2", {}, "Remove this device?"), el("p", {}, el("b", {}, x.label)),
      el("p", { class: "small muted" }, "It can't approve anything after this. Entries it already approved still go to Tally.")), "Remove", true);
    if (!ok) return;
    try { const r = await api(`/api/devices/${x.key_id}/revoke`, { method: "POST" }); if (r.note) alertModal(r.note); drawDevices(); } catch (e) { alertModal(e.message); }
  }
  function drawMFA(on) {
    if (on) {
      const code = el("input", { type: "text", inputmode: "numeric", placeholder: "Current code", maxlength: 6, size: 8 });
      mfa.replaceChildren(el("p", { class: "note good" }, "✓ Two-step login is on."), el("div", { class: "row" }, code, el("button", { class: "btn danger", onclick: async () => { try { await api("/api/mfa/disable", { method: "POST", body: { code: code.value } }); drawMFA(false); } catch (e) { alertModal(e.message); } } }, "Turn off")));
    } else mfa.replaceChildren(el("p", {}, "Protect your login with a code from Google Authenticator, Microsoft Authenticator or similar."), el("button", { class: "btn primary", onclick: async () => {
      try { const s = await api("/api/mfa/setup", { method: "POST" }); const code = el("input", { type: "text", inputmode: "numeric", placeholder: "6-digit code", maxlength: 6, size: 8 });
        mfa.replaceChildren(el("p", {}, "Scan with your authenticator app, then enter the code it shows."), el("img", { src: s.qr, width: 180, height: 180, alt: "Authenticator QR code" }),
          el("p", { class: "small muted" }, "Can't scan? Key: " + s.secret), el("div", { class: "row" }, code, el("button", { class: "btn primary", onclick: async () => { try { await api("/api/mfa/enable", { method: "POST", body: { code: code.value } }); drawMFA(true); } catch (e) { alertModal(e.message); } } }, "Verify & turn on")));
      } catch (e) { alertModal(e.message); } } }, "Set up two-step login"));
  }
  function drawWA() {
    const phone = el("input", { type: "tel", placeholder: "+91 98xxxxxxxx", size: 16 });
    wa.replaceChildren(
      d.wa_phone ? el("div", { class: "row" }, el("span", { class: "note good" }, "✓ Linked: +" + d.wa_phone), el("button", { class: "btn sm", onclick: async () => { await api("/api/whatsapp/unlink", { method: "POST" }); d.wa_phone = null; drawWA(); } }, "Unlink"))
        : el("div", { class: "row" }, phone, el("button", { class: "btn", onclick: async () => { try { const r = await api("/api/whatsapp/link", { method: "POST", body: { phone: phone.value } }); wa.append(el("p", { class: "note info" }, r.instruction)); } catch (e) { alertModal(e.message); } } }, "Get link code")),
      el("p", { class: "small muted" }, d.whatsapp_configured ? "Use the whole app on WhatsApp: questions, reports, entries, bills, bank statements, quotes and reminders. Approving an entry opens this app on your phone, where it is signed on your device." : "WhatsApp chat isn't configured on this server yet (needs a WhatsApp Business account)."));
  }
  function drawTokens() {
    const name = el("input", { type: "text", placeholder: "e.g. Claude on my laptop", size: 24, maxlength: 80 });
    toks.replaceChildren(el("div", { class: "row" }, name, el("button", { class: "btn", onclick: async () => { try { const r = await api("/api/tokens", { method: "POST", body: { company: S.company, name: name.value, days: 30 } });
        toks.append(el("div", { class: "note warn" }, el("div", {}, "Copy this token now; it won't be shown again:"), el("code", {}, r.token),
          el("div", { class: "small" }, `Claude Code: claude mcp add --transport http agentlayer ${location.origin}/mcp --header "Authorization: Bearer ${r.token}"`))); } catch (e) { alertModal(e.message); } } }, "Create read-only token")),
      d.tokens.length ? table(["Name", "Expires", "Last used", ""], d.tokens.map((t) => [t.Name, new Date(t.Expires).toLocaleDateString("en-IN"), t.LastUsed ? ago(t.LastUsed) : "never",
        el("button", { class: "btn sm danger", onclick: async () => { await api(`/api/tokens/${t.ID}/revoke`, { method: "POST" }); d.tokens = d.tokens.filter((x) => x.ID !== t.ID); drawTokens(); } }, "Revoke")])) : "");
  }
  drawMFA(d.mfa_enabled); drawWA(); drawTokens(); drawDevices(); drawAlerts(); drawNotif();
  return el("div", { class: "grid" },
    el("div", { class: "card" }, el("h2", {}, "Two-step login"), mfa),
    el("div", { class: "card" }, el("h2", {}, "WhatsApp"), wa),
    el("div", { class: "card" }, el("h2", {}, "Notifications"), notif),
    el("div", { class: "card" }, el("h2", {}, "My alerts"), alerts),
    S.me.role === "owner" ? el("div", { class: "card" }, el("h2", {}, "Approval devices"), devs) : null,
    S.me.role !== "viewer" ? el("div", { class: "card" }, el("h2", {}, "Claude & ChatGPT connector (MCP)"), el("p", { class: "small muted" }, "Let your own Claude or ChatGPT read this company's reports. Read-only, one company per token, expires in 30 days."), toks) : null);
}

// ---------- router ----------
const VIEWS = { dashboard: dashboardView, ask: askView, cfo: cfoView, bankrec: bankrecView, quotes: quotesView, packs: packsView, settings: settingsView, reports: reportsView, entries: entriesView, reminders: remindersView, audit: auditView, usage: usageView };

async function render() {
  const app = $("#app");
  hideTip();
  if (!S.me) { app.replaceChildren(loginView()); return; }
  S.page = (location.hash.replace("#/", "") || "dashboard");
  if (!VIEWS[S.page]) S.page = "dashboard";
  if (!S.me.companies.length) { app.replaceChildren(shell(el("div", { class: "card" }, "No company has synced yet. Start the connector on the Tally PC."))); return; }
  const changed = S.shown !== S.page;
  if (changed) scrollTo(0, 0); // a new screen starts at the top
  app.replaceChildren(shell(skeleton()));
  try {
    if (!S.dashboard && S.page !== "dashboard") S.dashboard = await api("/api/dashboard?" + q({ company: S.company }));
    const content = await VIEWS[S.page]();
    if (changed) content.classList.add("page-enter");
    app.replaceChildren(shell(content));
    S.shown = S.page; S.renderedAt = Date.now();
    if (!S.notes || S.notesCo !== S.company || Date.now() - (S.notesAt || 0) > 30000) { S.notesCo = S.company; S.notesAt = Date.now(); refreshBell(); }
  } catch (e) { app.replaceChildren(shell(el("div", { class: "note bad" }, e.message))); }
}

// Placeholder shapes while a screen loads (instead of a bare "Loading…").
function skeleton() {
  const bar = (w, h = 12) => el("div", { class: "sk", style: null, "data-w": w, "data-h": h });
  const card = (lines) => el("div", { class: "card sk-card" }, ...lines);
  return el("div", { "aria-busy": "true", "aria-label": "Loading…", role: "status" },
    el("div", { class: "grid kpis" }, ...[0, 1, 2, 3].map(() => card([bar("w40"), bar("w70", "h24"), bar("w55")]))),
    card([bar("w35"), bar("w100", "h120")]), card([bar("w30"), bar("w90"), bar("w80"), bar("w85")]));
}

function skeletonRows() {
  return el("div", { class: "sk-card", "aria-busy": "true", "aria-label": "Loading…", role: "status" },
    ...["w40", "w90", "w85", "w80", "w90", "w70"].map((w) => el("div", { class: "sk", "data-w": w })));
}

// Bottom sheets close with a downward swipe, like native ones.
function swipeToClose(sheet, close) {
  if (!sheet) return;
  let y0 = null, dy = 0;
  sheet.addEventListener("touchstart", (e) => { if (sheet.scrollTop <= 0) { y0 = e.touches[0].clientY; dy = 0; sheet.style.transition = "none"; } }, { passive: true });
  sheet.addEventListener("touchmove", (e) => { if (y0 === null) return; dy = Math.max(0, e.touches[0].clientY - y0); sheet.style.transform = `translateY(${dy}px)`; }, { passive: true });
  sheet.addEventListener("touchend", () => {
    if (y0 === null) return; y0 = null; sheet.style.transition = "transform .18s ease-out";
    if (dy > 90) { sheet.style.transform = "translateY(100%)"; setTimeout(close, 160); } else sheet.style.transform = "";
  });
}

// Native-app conveniences: install prompt, fresh data on return, keyboard shortcuts on laptops.
addEventListener("beforeinstallprompt", (e) => { e.preventDefault(); S.install = e;
  const a = document.activeElement; // never wipe a half-typed sign-in
  if (!a || !/^(INPUT|TEXTAREA)$/.test(a.tagName) || !a.value) render(); });
addEventListener("appinstalled", () => { S.install = null; render(); });
document.addEventListener("visibilitychange", () => {
  if (document.visibilityState !== "visible" || !S.me || !S.renderedAt || S.page === "ask") return;
  if (Date.now() - S.renderedAt > 60000) { S.dashboard = null; render(); } // back after a while: show today's numbers
});
document.addEventListener("keydown", (e) => {
  const typing = /^(INPUT|TEXTAREA|SELECT)$/.test(document.activeElement && document.activeElement.tagName);
  if (e.key === "Escape") { const top = [...document.querySelectorAll(".sheet-bg, .modal-bg")].pop(); if (top) top.click(); return; }
  if (!S.me || typing || e.metaKey || e.ctrlKey || e.altKey) return;
  if (e.key === "/") { e.preventDefault(); if (S.page !== "ask") location.hash = "#/ask"; setTimeout(() => { const i = $(".composer input"); if (i) i.focus(); }, 60); }
});

async function boot() {
  try { S.me = await api("/api/me"); } catch { S.me = null; }
  if (S.me) {
    const saved = store.get("company");
    S.company = S.me.companies.some((c) => c.guid === saved) ? saved : (S.me.companies[0] || {}).guid;
  }
  render();
  if (S.me) syncPush();
}
setInterval(() => { if (document.visibilityState === "visible" && S.me) refreshBell(); }, 60000);

applyTheme(); syncThemeColor();
// Installable app (PWA): the service worker caches only the app shell, never API data.
if ("serviceWorker" in navigator) addEventListener("load", () => navigator.serviceWorker.register("/sw.js").catch(() => {}));
addEventListener("hashchange", render);
addEventListener("DOMContentLoaded", boot);
