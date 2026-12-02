// Drives the web app like a browser: login, dashboard, ask, reports, draft -> sign -> post -> sync back, RBAC checks.
const B = "http://127.0.0.1:8080";
const ok = (m) => console.log("  \x1b[32mPASS\x1b[0m " + m), bad = (m) => { console.log("  \x1b[31mFAIL\x1b[0m " + m); process.exitCode = 1; };
function client() {
  let cookie = "";
  return async (path, { method = "GET", body, csrf = true } = {}) => {
    const h = {}; if (cookie) h.cookie = cookie; if (csrf) h["X-Requested-With"] = "agentlayer"; if (body) h["Content-Type"] = "application/json";
    const r = await fetch(B + path, { method, headers: h, body: body ? JSON.stringify(body) : undefined });
    const sc = r.headers.get("set-cookie"); if (sc) cookie = sc.split(";")[0];
    const t = await r.text(); let j; try { j = JSON.parse(t); } catch { j = t; }
    return { status: r.status, body: j, headers: r.headers };
  };
}
const owner = client(), acct = client(), anon = client();
const b64 = (buf) => Buffer.from(buf).toString("base64");

console.log("== auth & security headers");
let r = await anon("/api/me"); r.status === 401 ? ok("unauthenticated /api/me -> 401") : bad("me " + r.status);
r = await anon("/api/login", { method: "POST", body: { email: "rahul@acme.test", password: "x" }, csrf: false }); r.status === 403 ? ok("login without CSRF header -> 403") : bad("csrf " + r.status);
r = await anon("/api/login", { method: "POST", body: { email: "rahul@acme.test", password: "wrong-password" } }); r.status === 401 ? ok("wrong password -> 401") : bad("pw " + r.status);
r = await owner("/api/login", { method: "POST", body: { email: "rahul@acme.test", password: "demo-owner-pass" } }); r.status === 200 ? ok("owner signs in") : bad("owner login " + r.status);
await acct("/api/login", { method: "POST", body: { email: "priya@acme.test", password: "demo-accountant-pass" } });
const csp = (await owner("/")).headers.get("content-security-policy"); csp && csp.includes("script-src 'self'") ? ok("strict CSP on pages") : bad("csp");
const me = (await owner("/api/me")).body; const co = me.companies[0].guid;
ok(`company "${me.companies[0].name}", AI ${me.ai_enabled ? "on" : "off"}, cost display ${me.settings.show_cost ? "on" : "off"}`);

console.log("== dashboard");
const d = (await owner("/api/dashboard?company=" + co)).body;
console.log(`    bank+cash ${d.position.bank_and_cash} | receivables ${d.position.receivables} | payables ${d.position.payables} | sales FYTD ${d.pnl.sales} | net ${d.pnl.net_profit} (${d.pnl.net_margin_pct}%) | months ${d.monthly.length}`);
d.monthly.length >= 8 && d.position.receivables > 0 ? ok("KPIs, monthly trend and ageing computed") : bad("dashboard");

console.log("== ask (rules tier: $0, no AI)");
for (const qq of ["Who owes us money?", "Bank balance", "Sales this month", "Profit this year", "Top customers", "Expenses last month", "Statement of Sharma Traders", "kitna paisa baki hai?", "is mahine ka kharcha", "show entries for rent", "Paid 12000 to Om Logistics"]) {
  const a = (await owner("/api/ask", { method: "POST", body: { company: co, question: qq } })).body;
  console.log(`    [${a.tier}${a.via ? "<-" + a.via : ""}] ${qq}\n        -> ${(a.text || a.error || "").slice(0, 150)}`);
  if (!a.text) bad("no answer for " + qq);
}
let a = (await owner("/api/ask", { method: "POST", body: { company: co, question: "Who owes us money?" } })).body;
a.tier === "cache" ? ok("repeat question served from cache (tier=cache)") : bad("cache tier " + a.tier);
a.cost === undefined ? ok("cost hidden from customer (display off)") : bad("cost leaked");
a = (await owner("/api/ask", { method: "POST", body: { company: co, question: "Why did margins move and what should I watch next quarter?" } })).body;
console.log(`    [${a.tier}] open-ended -> ${a.text.slice(0, 110)}`);

console.log("== reports");
for (const rep of ["pnl", "receivables", "payables", "daybook", "expenses", "monthly"]) {
  r = await owner(`/api/reports/${rep}?company=${co}`); r.status === 200 ? ok(`${rep}: ${r.body.source.report} — ${r.body.source.detail.slice(0, 60)}`) : bad(rep + " " + r.status);
}
r = await owner(`/api/reports/ledger?company=${co}&ledger=` + encodeURIComponent("Sharma Traders")); r.status === 200 ? ok(`ledger statement: ${r.body.data.rows.length} rows, closing ${r.body.data.closing}`) : bad("ledger");
r = await owner(`/api/ledgers?company=${co}`); r.status === 200 && r.body.length && r.body.every((l) => typeof l.name === "string" && typeof l.group === "string") && r.body.some((l) => l.group === "Bank Accounts") ? ok(`ledgers list: ${r.body.length}, as {name, group} (the pickers read these)`) : bad("ledgers shape " + JSON.stringify(r.body && r.body[0]));
r = await owner(`/api/export/receivables.csv?company=${co}`); String(r.body).startsWith("Party,Outstanding") ? ok("receivables CSV export") : bad("csv");
r = (await owner(`/api/reminders?company=${co}`)).body; r.parties[0].link_en.startsWith("https://wa.me/?text=") ? ok(`WhatsApp reminders for ${r.parties.length} customers`) : bad("reminders");

console.log("== maker-checker write-back: draft -> sign -> connector posts -> syncs back");
const pv = (await acct("/api/drafts/preview", { method: "POST", body: { company: co, text: "Paid ₹12,500 to Om Logistics from HDFC for freight" } })).body;
pv.errors.length === 0 && pv.voucher.type === "Payment" ? ok(`accountant preview: ${pv.voucher.type} ${pv.voucher.entries.map((e) => e.ledger + " " + e.amount).join(" / ")} (method=${pv.method}, warnings=${pv.warnings.length})`) : bad("preview " + JSON.stringify(pv));
const bad1 = (await acct("/api/drafts", { method: "POST", body: { company: co, text: "x", voucher: { ...pv.voucher, entries: [{ ledger: "Om Logistics", amount: -999999 }, pv.voucher.entries[1]] } } }));
bad1.status === 422 ? ok("tampered (unbalanced) voucher rejected server-side") : bad("tamper " + bad1.status);
const created = (await acct("/api/drafts", { method: "POST", body: { company: co, text: "Paid ₹12,500 to Om Logistics from HDFC for freight", method: pv.method, voucher: pv.voucher } })).body;
created.id ? ok("draft submitted by accountant") : bad("create " + JSON.stringify(created));
r = await acct(`/api/drafts/${created.id}/payload`, { method: "POST" }); r.status === 403 ? ok("accountant cannot approve (403)") : bad("acct approve " + r.status);
r = await owner(`/api/drafts/${created.id}/payload`, { method: "POST" }); r.status === 409 && /approval key/.test(r.body.error) ? ok("owner must approve from a registered device") : bad("nokey " + r.status + JSON.stringify(r.body));
const kp = await crypto.subtle.generateKey({ name: "ECDSA", namedCurve: "P-256" }, false, ["sign", "verify"]);
const spki = b64(await crypto.subtle.exportKey("spki", kp.publicKey));
r = await owner("/api/keys", { method: "POST", body: { spki, label: "Test laptop" } }); r.status === 200 && r.body.is_primary && r.body.status === "active" ? ok("owner registered non-extractable P-256 key as primary " + r.body.key_id) : bad("key " + JSON.stringify(r.body));
const kp2 = await crypto.subtle.generateKey({ name: "ECDSA", namedCurve: "P-256" }, false, ["sign", "verify"]);
r = await owner("/api/keys", { method: "POST", body: { spki: b64(await crypto.subtle.exportKey("spki", kp2.publicKey)), label: "Unknown device" } }); r.body.status === "pending" ? ok("a second key only waits; it can't approve until the primary adds it") : bad("rekey " + JSON.stringify(r.body));
const { payload } = (await owner(`/api/drafts/${created.id}/payload`, { method: "POST", body: { spki } })).body;
r = await owner(`/api/drafts/${created.id}/approve`, { method: "POST", body: { signature: b64(new Uint8Array(64)) } }); r.status === 409 ? ok("forged signature rejected") : bad("forged " + r.status);
const sig = await crypto.subtle.sign({ name: "ECDSA", hash: "SHA-256" }, kp.privateKey, new TextEncoder().encode(payload));
r = await owner(`/api/drafts/${created.id}/approve`, { method: "POST", body: { signature: b64(sig) } }); r.status === 200 ? ok("owner signed and approved") : bad("approve " + JSON.stringify(r.body));
let st; for (let i = 0; i < 30; i++) { st = (await owner(`/api/drafts?company=${co}`)).body.find((x) => x.id === created.id); if (st.status !== "approved") break; await new Promise((s) => setTimeout(s, 1000)); }
st.status === "posted" ? ok("connector verified signature and posted to Tally: " + st.tally_result) : bad("post status " + st.status + " " + st.tally_result);
let found = false; for (let i = 0; i < 25 && !found; i++) { const db = (await owner(`/api/reports/daybook?company=${co}&q=` + encodeURIComponent("[al:" + created.id))).body; found = db.data.length === 1; if (!found) await new Promise((s) => setTimeout(s, 1000)); }
found ? ok("posted voucher synced back from Tally exactly once") : bad("not synced back");

console.log("== owner can't approve own draft (maker-checker)");
const own = (await owner("/api/drafts", { method: "POST", body: { company: co, text: "Received 5000 from Khan Hardware", method: "rules", voucher: { type: "Receipt", date: me.today, party: "Khan Hardware", narration: "Received 5000 from Khan Hardware", entries: [{ ledger: "HDFC Bank Current A/c", amount: -5000 }, { ledger: "Khan Hardware", amount: 5000 }] } } })).body;
r = await owner(`/api/drafts/${own.id}/payload`, { method: "POST", body: { spki } }); r.status === 409 && /maker-checker/.test(r.body.error) ? ok("self-approval blocked") : bad("self " + r.status);

console.log("== audit trail");
const au = (await owner("/api/audit")).body; const acts = new Set(au.events.map((e) => e.action));
["login", "draft_created", "approver_key_registered", "draft_approved", "draft_posted"].every((x) => acts.has(x)) ? ok("audit has login, draft, key, approval and posting events; " + au.syncs.length + " sync batches") : bad("audit " + [...acts]);
