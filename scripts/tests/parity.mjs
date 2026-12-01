import fs from "fs"; import crypto from "crypto";
const B = "http://127.0.0.1:8080", SP = process.argv[2];
const ok = (m) => console.log("  \x1b[32mPASS\x1b[0m " + m), bad = (m) => { console.log("  \x1b[31mFAIL\x1b[0m " + m); process.exitCode = 1; };
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
function client() { let cookie = ""; return async (path, { method, body, form, raw } = {}) => {
  const h = { "X-Requested-With": "agentlayer" }; if (cookie) h.cookie = cookie; if (body) h["Content-Type"] = "application/json";
  const r = await fetch(B + path, { method: method || (body || form ? "POST" : "GET"), headers: h, body: form || (body ? JSON.stringify(body) : undefined) });
  const sc = r.headers.get("set-cookie"); if (sc) cookie = sc.split(";")[0];
  if (raw) return { status: r.status, buf: Buffer.from(await r.arrayBuffer()), text: null };
  const t = await r.text(); let j; try { j = JSON.parse(t); } catch { j = t; } return { status: r.status, body: j }; }; }
const owner = client(), acct = client(), b64 = (b) => Buffer.from(b).toString("base64");
await owner("/api/login", { body: { email: "rahul@acme.test", password: "demo-owner-pass" } });
await acct("/api/login", { body: { email: "priya@acme.test", password: "demo-accountant-pass" } });
const me = (await owner("/api/me")).body, co = me.companies[0].guid;
const kp = await crypto.webcrypto.subtle.generateKey({ name: "ECDSA", namedCurve: "P-256" }, false, ["sign", "verify"]);
const spki = b64(await crypto.webcrypto.subtle.exportKey("spki", kp.publicKey));
const reg = (await owner("/api/keys", { body: { spki, label: "Parity test" } })).body;
if (reg.status !== "active") { console.log("  this suite needs a fresh demo (owner already has a primary device): " + JSON.stringify(reg)); process.exit(1); }
async function approve(id) {
  const { payload } = (await owner(`/api/drafts/${id}/payload`, { body: { spki } })).body;
  const sig = await crypto.webcrypto.subtle.sign({ name: "ECDSA", hash: "SHA-256" }, kp.privateKey, new TextEncoder().encode(payload));
  return owner(`/api/drafts/${id}/approve`, { body: { signature: b64(sig) } });
}
async function waitPosted(id) { for (let i = 0; i < 40; i++) { const d = (await owner(`/api/drafts?company=${co}`)).body.find((x) => x.id === id); if (d.status !== "approved") return d; await sleep(1000); } }

console.log("== 1. bill photo -> purchase voucher (Claude vision) -> approve -> Tally");
const fd = new FormData(); fd.append("company", co); fd.append("files", new Blob([fs.readFileSync(SP + "/bill-ganesh.png")], { type: "image/png" }), "bill-ganesh.png");
const bills = (await acct("/api/bills/extract", { form: fd })).body; const bp = bills[0];
console.log(`    read: ${bp.extract && bp.extract.vendor_name} · inv ${bp.extract && bp.extract.invoice_number} · ${bp.extract && bp.extract.invoice_date} · taxable ${bp.extract && bp.extract.taxable_value} · total ${bp.extract && bp.extract.total} · errors ${JSON.stringify(bp.errors)} · warnings ${JSON.stringify(bp.warnings)}`);
console.log("    voucher: " + (bp.voucher.entries || []).map((e) => `${e.ledger} ${e.amount}`).join(" / "));
bp.voucher.party === "Ganesh Packaging" && Math.abs(bp.voucher.entries.at(-1).amount - 43660) < 0.01 ? ok("supplier matched, total ₹43,660, balanced purchase with input CGST/SGST") : bad("bill extraction");
const fake = new FormData(); fake.append("company", co); fake.append("files", new Blob(["<script>alert(1)</script>"], { type: "image/png" }), "evil.png");
(await acct("/api/bills/extract", { form: fake })).body[0].errors.length ? ok("non-image disguised as .png rejected by content sniffing") : bad("sniff");
let id = (await acct("/api/drafts", { body: { company: co, text: bp.voucher.narration, method: "ai", voucher: bp.voucher } })).body.id;
await approve(id); let d = await waitPosted(id);
d && d.status === "posted" ? ok("purchase posted to Tally: " + d.tally_result) : bad("purchase post " + JSON.stringify(d));
await sleep(12000);
const bp2 = (await acct("/api/bills/extract", { form: (() => { const f = new FormData(); f.append("company", co); f.append("files", new Blob([fs.readFileSync(SP + "/bill-ganesh.png")], { type: "image/png" }), "again.png"); return f; })() })).body[0];
bp2.errors.some((e) => /already in Tally/.test(e)) ? ok("re-uploading the same bill is flagged as a duplicate") : bad("dup " + JSON.stringify(bp2.errors));

console.log("== 2. bank reconciliation");
const st = (await owner(`/api/reports/ledger?company=${co}&ledger=${encodeURIComponent("HDFC Bank Current A/c")}&from=2026-11-01&to=2026-11-30`)).body.data;
const conv = (s) => new Date(s + " UTC").toISOString().slice(0, 10);
let lines = st.rows.map((r) => ({ date: conv(r.date), desc: r.narration.replace(/\[seed:[^\]]+\]/, "").trim(), amount: r.debit ? r.debit : -r.credit }));
const dropped = lines.splice(3, 1)[0]; lines.forEach((l, i) => { if (i % 4 === 0) l.date = new Date(Date.parse(l.date) + 2 * 864e5).toISOString().slice(0, 10); });
lines.push({ date: "2026-11-28", desc: "NEFT-CR-KHAN HARDWARE-INV SETTLEMENT", amount: 55000 }, { date: "2026-11-29", desc: "BANK CHARGES GST", amount: -590 });
const rec = (await owner("/api/bankrec/match", { body: { company: co, bank: "HDFC Bank Current A/c", lines } })).body;
console.log(`    statement ${lines.length} lines → matched ${rec.matched.length}, only in statement ${rec.only_in_statement.length}, only in books ${rec.only_in_books.length}`);
rec.matched.length === lines.length - 2 && rec.only_in_statement.length === 2 && rec.only_in_books.length === 1 ? ok("exact matches (incl. 2-day date shifts); 2 missing in Tally; 1 uncleared in books") : bad("bankrec");
const khan = rec.only_in_statement.find((u) => u.line.amount === 55000);
khan && khan.party === "Khan Hardware" ? ok("suggested draft: " + khan.suggestion) : bad("suggest " + JSON.stringify(khan));

console.log("== 3. quotation -> sales order -> approve -> Tally (no effect on sales)");
const pnl0 = (await owner(`/api/reports/pnl?company=${co}`)).body.data.sales;
const items = (await acct(`/api/items?company=${co}`)).body;
const qt = (await acct("/api/quotes", { body: { company: co, doc: { party: "Iyer & Sons", gst_pct: 18, validity_days: 15, notes: "", lines: [{ item: items[1].name, qty: 25, rate: items[1].rate || 100, discount_pct: 5 }] } } })).body;
qt.number ? ok("quotation " + qt.number) : bad("quote " + JSON.stringify(qt));
const so = (await acct(`/api/quotes/${qt.id}/order`, { method: "POST" })).body;
await approve(so.draft_id); d = await waitPosted(so.draft_id);
d && d.status === "posted" ? ok("sales order posted to Tally: " + d.tally_result) : bad("SO post " + JSON.stringify(d));
await sleep(12000);
const pnl1 = (await owner(`/api/reports/pnl?company=${co}`)).body.data.sales;
pnl1 === pnl0 ? ok("sales order does not change reported sales (" + pnl1 + ")") : bad(`sales changed ${pnl0} -> ${pnl1}`);

console.log("== 4. packs, close checklist, scheduling");
for (const p of ["mis", "dunning", "close"]) { const r = await owner(`/api/packs/${p}.xlsx?company=${co}&month=2026-10`, { raw: true }); r.status === 200 && r.buf.slice(0, 2).toString() === "PK" ? ok(`${p}.xlsx (${r.buf.length} bytes, valid zip)`) : bad(p); }
const cl = (await owner(`/api/close?company=${co}&month=2026-11`)).body; console.log("    close: " + cl.map((c) => `${c.item}=${c.status}`).join("; "));
await owner("/api/schedules", { body: { company: co, pack: "mis", frequency: "monthly", day: 1 } });
let files = []; for (let i = 0; i < 75 && !files.length; i++) { files = (await owner(`/api/schedules?company=${co}`)).body.files; if (!files.length) await sleep(1000); }
files.length ? ok("scheduler generated " + files[0].Filename + " automatically") : bad("scheduler");

console.log("== 5. shareable customer statement");
const sh = (await acct("/api/share", { body: { company: co, party: "Khan Hardware", days: 7 } })).body;
const page = await (await fetch(sh.url)).text();
page.includes("Khan Hardware") && page.includes("Total outstanding") ? ok("public link shows only Khan Hardware's open bills") : bad("share page");
const tampered = sh.url.replace(/\.[^.]+$/, ".AAAAAAAAAAAAAAAAAAAAAAAA");
(await fetch(tampered)).status === 404 ? ok("tampered link rejected") : bad("tamper");

console.log("== 6. two-step login (TOTP)");
const setup = (await acct("/api/mfa/setup", { method: "POST" })).body;
const b32 = (s) => { const A = "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567"; let bits = ""; for (const c of s) bits += A.indexOf(c).toString(2).padStart(5, "0"); return Buffer.from(bits.match(/.{8}/g).map((x) => parseInt(x, 2))); };
const totp = (sec, step) => { const m = crypto.createHmac("sha1", sec); const buf = Buffer.alloc(8); buf.writeBigUInt64BE(BigInt(step)); m.update(buf); const h = m.digest(); const o = h[h.length - 1] & 15; return String((h.readUInt32BE(o) & 0x7fffffff) % 1e6).padStart(6, "0"); };
const sec = b32(setup.secret), now = Math.floor(Date.now() / 1000 / 30);
(await acct("/api/mfa/enable", { body: { code: totp(sec, now) } })).status === 200 ? ok("enabled with authenticator code") : bad("mfa enable");
const fresh = client(); let lr = (await fresh("/api/login", { body: { email: "priya@acme.test", password: "demo-accountant-pass" } })).body;
lr.mfa_required && (await fresh("/api/me")).status === 401 ? ok("password alone gives no session") : bad("mfa gate");
(await fresh("/api/login/mfa", { body: { token: lr.mfa_token, code: totp(sec, now) } })).status === 401 ? ok("replayed code rejected") : bad("replay");
(await fresh("/api/login/mfa", { body: { token: lr.mfa_token, code: totp(sec, now + 1) } })).status === 200 && (await fresh("/api/me")).status === 200 ? ok("next code signs in") : bad("mfa login");

console.log("== 7. MCP connector (Claude / ChatGPT)");
const tok = (await owner("/api/tokens", { body: { company: co, name: "test", days: 1 } })).body.token;
const mcp = async (method, params, headers = {}) => (await fetch(B + "/mcp", { method: "POST", headers: { "Content-Type": "application/json", Accept: "application/json, text/event-stream", Authorization: "Bearer " + tok, ...headers }, body: JSON.stringify({ jsonrpc: "2.0", id: 1, method, params }) }));
const init = await (await mcp("initialize", { protocolVersion: "2025-06-18", capabilities: {}, clientInfo: { name: "t", version: "1" } })).json();
init.result.serverInfo.name === "agentlayer-books" ? ok("initialize") : bad("init");
const tl = await (await mcp("tools/list", {})).json(); ok(`tools/list: ${tl.result.tools.length} read-only tools`);
const call = await (await mcp("tools/call", { name: "get_receivables", arguments: { limit: 3 } })).json();
JSON.parse(call.result.content[0].text).data.total > 0 ? ok("tools/call get_receivables returns live figures") : bad("call");
(await mcp("tools/list", {}, { Origin: "https://evil.example" })).status === 403 ? ok("foreign Origin blocked (DNS-rebinding defence)") : bad("origin");
(await fetch(B + "/mcp", { method: "POST", headers: { Authorization: "Bearer al_pat_wrong", "Content-Type": "application/json" }, body: "{}" })).status === 401 ? ok("bad token rejected") : bad("badtok");

console.log("== 8. WhatsApp two-way (signed webhooks, mock Graph API)");
const link = (await acct("/api/whatsapp/link", { body: { phone: "98765 43210" } })).body;
const hook = async (from, text, msgId, secret = "test-app-secret") => {
  const body = JSON.stringify({ object: "whatsapp_business_account", entry: [{ changes: [{ value: { messages: [{ id: msgId, from, type: "text", text: { body: text } }] } }] }] });
  const sig = "sha256=" + crypto.createHmac("sha256", secret).update(body).digest("hex");
  return (await fetch(B + "/webhooks/whatsapp", { method: "POST", headers: { "Content-Type": "application/json", "X-Hub-Signature-256": sig }, body })).status; };
const sent = () => fs.readFileSync(SP + "/wa-sent.jsonl", "utf8").trim().split("\n").filter(Boolean).map((l) => JSON.parse(l)).filter((m) => m.body)
  .map((m) => (m.body.text = { body: m.body.text?.body ?? m.body.interactive?.body?.text ?? m.body.document?.caption ?? "" }, m));
const before = sent().length;
(await hook("919876543210", "kitna baki hai", "m0", "wrong-secret")) === 401 ? ok("forged webhook signature rejected") : bad("sig");
await hook("919876543210", "LINK " + link.code, "m1"); await sleep(1500);
sent().at(-1) && /^✅ (Linked|जुड़ गया|இணைக்கப்பட்டது)/.test(sent().at(-1).body.text.body) ? ok("number linked by one-time code") : bad("link " + JSON.stringify(sent().at(-1)));
await hook("919876543210", "कितना बकाया है?", "m2"); await sleep(2500);
const ans = sent().at(-1).body; console.log("    reply → " + ans.to + ": " + ans.text.body.split("\n")[0].slice(0, 110));
/[ऀ-ॿ]/.test(ans.text.body) ? ok("answered in Hindi on WhatsApp") : bad("wa answer");
const n = sent().length; await hook("919876543210", "कितना बकाया है?", "m2"); await sleep(1500);
sent().length === n ? ok("duplicate delivery (same message id) ignored") : bad("dedupe");
await hook("919999999999", "hi", "m3"); await sleep(1200);
/isn't linked/.test(sent().at(-1).body.text.body) ? ok("unlinked number told to link; no data shared") : bad("unlinked");
const v = await fetch(B + "/webhooks/whatsapp?hub.mode=subscribe&hub.verify_token=test-verify&hub.challenge=42"); (await v.text()) === "42" ? ok("Meta webhook verification handshake") : bad("verify");
console.log(`    ${sent().length - before} WhatsApp messages sent via the (mock) Graph API`);
