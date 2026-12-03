// Builds the demo's sample documents: supplier bills (clean PDF, phone photos,
// a WhatsApp forward of an already-posted bill, a handwritten cash memo, a
// Tamil/English bill) and a bank statement with a few stories planted in it.
// Every business, GSTIN and address here is fictitious; the suppliers match the
// demo company's Tally ledgers so the bill reader can find them.
// Usage: node scripts/make-samples.mjs [out-dir]   (default demo/samples)
import { createRequire } from "module";
import { mkdirSync, writeFileSync } from "fs";
const require = createRequire(import.meta.url);
const { chromium } = require(process.env.PLAYWRIGHT_CORE || "/opt/homebrew/lib/node_modules/rea-agents/node_modules/playwright-core");
const OUT = process.argv[2] || "demo/samples";
mkdirSync(OUT, { recursive: true });

const BUYER = { name: "Agent Demo Pvt Ltd", addr: "Plot 14, SIDCO Industrial Estate, Ambattur, Chennai 600098", gstin: "33AAKCA4821M1Z3" };
const inr = (n) => n.toLocaleString("en-IN", { minimumFractionDigits: 2, maximumFractionDigits: 2 });
const ones = ["", "One", "Two", "Three", "Four", "Five", "Six", "Seven", "Eight", "Nine", "Ten", "Eleven", "Twelve", "Thirteen", "Fourteen", "Fifteen", "Sixteen", "Seventeen", "Eighteen", "Nineteen"];
const tens = ["", "", "Twenty", "Thirty", "Forty", "Fifty", "Sixty", "Seventy", "Eighty", "Ninety"];
const two = (n) => n < 20 ? ones[n] : tens[Math.floor(n / 10)] + (n % 10 ? " " + ones[n % 10] : "");
const three = (n) => (n >= 100 ? ones[Math.floor(n / 100)] + " Hundred" + (n % 100 ? " " : "") : "") + (n % 100 ? two(n % 100) : "");
function words(n) {
  n = Math.round(n); const parts = [];
  const cr = Math.floor(n / 1e7), l = Math.floor(n / 1e5) % 100, th = Math.floor(n / 1000) % 100, rest = n % 1000;
  if (cr) parts.push(two(cr) + " Crore"); if (l) parts.push(two(l) + " Lakh"); if (th) parts.push(two(th) + " Thousand"); if (rest) parts.push(three(rest));
  return "Rupees " + parts.join(" ") + " Only";
}

// A GST tax invoice. lines: [desc, hsn, qty, unit, rate, amount?]; amount defaults to qty*rate
// (pass a different one to plant an arithmetic error).
function invoice(o) {
  const rows = o.lines.map(([d, h, q, u, r, a]) => ({ d, h, q, u, r, a: a ?? q * r }));
  const taxable = rows.reduce((s, x) => s + x.a, 0), half = Math.round(taxable * o.rate / 2) / 100;
  const total = Math.round((taxable + 2 * half) * 100) / 100;
  const tamil = o.tamil || {};
  return `<!doctype html><html><head><meta charset="utf-8">
<link href="https://fonts.googleapis.com/css2?family=Noto+Sans+Tamil:wght@400;700&family=Inter:wght@400;600;800&display=swap" rel="stylesheet">
<style>
 body{margin:0;background:#fff;font:12px/1.45 Inter,'Noto Sans Tamil',sans-serif;color:#1d2433}
 .page{width:760px;padding:34px 40px;box-sizing:border-box}
 .top{display:flex;justify-content:space-between;align-items:flex-start;border-bottom:3px solid ${o.color};padding-bottom:12px}
 .brand{font-size:22px;font-weight:800;color:${o.color};letter-spacing:.2px} .ta{font-size:15px;font-weight:700;color:${o.color}}
 .muted{color:#5b6475} h1{font-size:15px;letter-spacing:2px;margin:0 0 4px;text-align:right}
 .grid{display:grid;grid-template-columns:1fr 1fr;gap:10px;margin:14px 0}
 .box{border:1px solid #d5d9e2;padding:8px 10px;border-radius:4px} .box b{display:block;font-size:10px;letter-spacing:1px;color:#5b6475;margin-bottom:2px}
 table{width:100%;border-collapse:collapse;margin-top:6px} th,td{border:1px solid #d5d9e2;padding:6px 7px;text-align:left}
 th{background:${o.color}14;font-size:10.5px;text-transform:uppercase;letter-spacing:.5px} td.n,th.n{text-align:right}
 .tot{width:300px;margin-left:auto;margin-top:8px} .tot td{border:none;padding:3px 7px} .tot tr.g td{border-top:2px solid #1d2433;font-weight:800;font-size:14px}
 .foot{display:flex;justify-content:space-between;margin-top:22px;align-items:flex-end} .sign{text-align:center;width:190px;border-top:1px solid #1d2433;padding-top:4px}
 .fict{margin-top:18px;font-size:9px;color:#9aa1ad;text-align:center}
</style></head><body><div class="page">
<div class="top"><div>${tamil.name ? `<div class="ta">${tamil.name}</div>` : ""}<div class="brand">${o.vendor}</div>
 <div class="muted">${o.addr}</div><div class="muted">GSTIN: <b style="color:#1d2433">${o.gstin}</b> · State: Tamil Nadu (33)</div>${o.phone ? `<div class="muted">${o.phone}</div>` : ""}</div>
 <div><h1>${tamil.title ? tamil.title + "<br>" : ""}TAX INVOICE</h1><div class="muted" style="text-align:right">Original for recipient</div></div></div>
<div class="grid"><div class="box"><b>BILL TO</b>${BUYER.name}<br><span class="muted">${BUYER.addr}</span><br>GSTIN: ${BUYER.gstin}</div>
 <div class="box"><b>INVOICE</b>No: <b style="display:inline;color:#1d2433;font-size:12px;letter-spacing:0">${o.no}</b><br>Date: ${o.date.split("-").reverse().join("-")}<br>Place of supply: Tamil Nadu (33)${o.ref ? "<br>" + o.ref : ""}</div></div>
<table><tr><th>#</th><th>Description</th><th>HSN/SAC</th><th class="n">Qty</th><th class="n">Rate</th><th class="n">Amount</th></tr>
${rows.map((x, i) => `<tr><td>${i + 1}</td><td>${x.d}</td><td>${x.h}</td><td class="n">${x.q} ${x.u}</td><td class="n">${inr(x.r)}</td><td class="n">${inr(x.a)}</td></tr>`).join("")}</table>
<table class="tot"><tr><td>Taxable value</td><td class="n">${inr(taxable)}</td></tr><tr><td>CGST @ ${o.rate / 2}%</td><td class="n">${inr(half)}</td></tr>
<tr><td>SGST @ ${o.rate / 2}%</td><td class="n">${inr(half)}</td></tr><tr class="g"><td>Total</td><td class="n">₹ ${inr(total)}</td></tr></table>
<div style="margin-top:8px"><b>${words(total)}</b></div>
<div class="foot"><div class="muted">Bank: ${o.bank}<br>Terms: ${o.terms || "Payment within 30 days. Interest @18% p.a. on overdue bills."}</div><div class="sign">For ${o.vendor}<br><span class="muted">Authorised signatory</span></div></div>
<div class="fict">Sample document for the AgentLayer demo · fictitious business</div>
</div></body></html>`;
}

// A phone photo of a printed page: perspective, a desk, uneven light, JPEG.
const photo = (img, o = {}) => `<!doctype html><html><body style="margin:0;width:${o.w || 1080}px;height:${o.h || 1350}px;overflow:hidden;
 background:${o.desk || "radial-gradient(ellipse at 30% 20%,#8a7356,#4d3c2a 70%)"};display:flex;align-items:center;justify-content:center">
<div style="position:relative;transform:perspective(1600px) rotateX(${o.rx ?? 7}deg) rotateZ(${o.rz ?? -2.5}deg) scale(${o.s || 1.25});box-shadow:0 30px 60px rgba(0,0,0,.55)">
<img src="${img}" style="display:block;width:760px;filter:contrast(.93) brightness(${o.b || .97}) sepia(.06)">
<div style="position:absolute;inset:0;background:linear-gradient(${o.light || "115deg"},rgba(255,255,255,.18),rgba(0,0,0,.0) 45%,rgba(0,0,0,.22))"></div>
${o.fold ? `<div style="position:absolute;left:0;right:0;top:48%;height:3px;background:linear-gradient(rgba(0,0,0,.18),rgba(255,255,255,.25))"></div>` : ""}
</div>${o.thumb ? `<div style="position:absolute;bottom:-40px;right:120px;width:170px;height:260px;border-radius:80px;background:#c98d6a;transform:rotate(-25deg);box-shadow:0 0 30px rgba(0,0,0,.4)"></div>` : ""}
</body></html>`;

const memo = `<!doctype html><html><head><meta charset="utf-8"><link href="https://fonts.googleapis.com/css2?family=Kalam:wght@400;700&family=Noto+Sans+Tamil:wght@600&display=swap" rel="stylesheet">
<style>body{margin:0;background:#fff}.p{width:760px;padding:26px 34px;box-sizing:border-box;background:#fffdf3;font:15px Georgia,serif;color:#222}
.h{text-align:center;border-bottom:2px solid #333;padding-bottom:6px}.h b{font-size:22px;letter-spacing:1px}.ta{font:600 14px 'Noto Sans Tamil'}
.hw{font-family:Kalam,cursive;color:#173a8c;font-size:21px}
table{width:100%;border-collapse:collapse;margin-top:10px}td,th{border:1px solid #555;padding:6px 8px;height:30px}th{font-size:13px}td.n{text-align:right}
.fict{margin-top:14px;font:9px sans-serif;color:#9aa1ad;text-align:center}</style></head><body><div class="p">
<div class="h"><div class="ta">ஸ்ரீ முருகன் ஹார்டுவேர் ஸ்டோர்ஸ்</div><b>SRI MURUGAN HARDWARE STORES</b><div style="font-size:12px">No. 7, Bazaar Street, Ambattur, Chennai · Ph 044-0000 0000</div><div style="font-size:13px;margin-top:4px"><b>CASH MEMO / ESTIMATE</b></div></div>
<div style="display:flex;justify-content:space-between;margin-top:10px">No. <span class="hw">482</span><span>Date: <span class="hw">01/12/26</span></span></div>
<div>M/s. <span class="hw">Agent Demo Pvt Ltd</span></div>
<table><tr><th>Particulars</th><th>Qty</th><th>Rate</th><th>Amount</th></tr>
<tr><td class="hw">M8 bolts &amp; nuts</td><td class="hw">2 box</td><td class="hw">340</td><td class="n hw">680</td></tr>
<tr><td class="hw">Hacksaw blades</td><td class="hw">1 doz</td><td class="hw">420</td><td class="n hw">420</td></tr>
<tr><td class="hw">Teflon tape</td><td class="hw">10</td><td class="hw">18</td><td class="n hw">180</td></tr>
<tr><td></td><td></td><td></td><td></td></tr>
<tr><td colspan="3" style="text-align:right"><b>Total</b></td><td class="n hw"><b>1,280</b></td></tr></table>
<div style="margin-top:10px">Rupees <span class="hw">One thousand two hundred eighty only</span></div>
<div style="display:flex;justify-content:space-between;margin-top:26px"><span class="hw" style="font-size:26px">Paid - cash</span><span>for Sri Murugan Hardware<br><span class="hw">R. Senthil</span></span></div>
<div class="fict">Sample document for the AgentLayer demo · fictitious business</div></div></body></html>`;

const DOCS = [
  { file: "01-bharat-steel-invoice.pdf", note: "Clean GST invoice (PDF). Reads straight into a purchase entry for Bharat Steel Supplies.",
    html: invoice({ vendor: "Bharat Steel Supplies", color: "#1f4e8c", addr: "B-22, Industrial Estate, Guindy, Chennai 600032", gstin: "33AAGFB7314K1Z8", phone: "accounts@bharatsteel.example",
      no: "BSS/26-27/1184", date: "2026-11-28", rate: 18, bank: "Indian Overseas Bank · A/c 0123 4567 8901", ref: "Your PO: AD/PO/311",
      lines: [["Steel Brackets 40mm", "7326", 500, "nos", 120], ["Steel Brackets 25mm", "7326", 300, "nos", 85]] }) },
  { file: "02-lakshmi-chemicals-overcharged.png", note: "Arithmetic error planted: 40 × ₹980 is ₹39,200 but the bill says ₹41,200, so ₹2,360 extra with GST. The reader flags it.",
    html: invoice({ vendor: "Lakshmi Chemicals", color: "#7a2d8c", addr: "12, SIDCO Estate, Thirumazhisai, Chennai 600124", gstin: "33AAFCL5521P1ZQ",
      no: "LC/2456", date: "2026-11-27", rate: 18, bank: "Canara Bank · A/c 3344 5566 7788",
      lines: [["Industrial Adhesive 5L", "3506", 40, "cans", 980, 41200], ["Drum handling charges", "9965", 1, "lot", 650]] }) },
  { file: "03-ganesh-packaging-photo.jpg", note: "Phone photo on a desk, at an angle, with a fold. Shows the reader copes with real-world snaps.",
    photoOf: invoice({ vendor: "Ganesh Packaging", color: "#b4540a", addr: "45, Red Hills Road, Puzhal, Chennai 600066", gstin: "33AAHFG2210R1Z5",
      no: "GP-0932", date: "2026-11-29", rate: 18, bank: "State Bank of India · A/c 3021 8890 1123",
      lines: [["Corrugated Box 18x12", "4819", 1500, "nos", 19], ["Bubble wrap roll 1m x 100m", "3920", 10, "rolls", 450]] }), photo: { rz: -3.5, rx: 9, fold: true } },
  { file: "04-bharat-steel-whatsapp-forward.jpg", note: "The SAME invoice as 01, forwarded on WhatsApp as a photo. Upload it after 01 is posted: it's caught as a duplicate.",
    photoOf: "01", photo: { rz: 2.2, rx: 4, s: 1.12, w: 900, h: 1200, desk: "linear-gradient(160deg,#5d6670,#2c3238)", light: "200deg", b: .93 }, quality: 55 },
  { file: "05-om-logistics-freight.png", note: "Freight bill at 5% GST (2.5 + 2.5): shows the reader isn't hard-wired to 18%.",
    html: invoice({ vendor: "Om Logistics", color: "#0d7a5f", addr: "Plot 9, Truck Terminal, Madhavaram, Chennai 600110", gstin: "33AABFO8823D1ZM",
      no: "OL/TN/7781", date: "2026-11-30", rate: 5, bank: "HDFC Bank · A/c 5010 0234 5678", terms: "GTA services. Payable within 15 days.",
      lines: [["Freight Chennai to Coimbatore (LR 22871, 22874, 22880)", "9965", 3, "trips", 6500]] }) },
  { file: "06-murugan-cash-memo.jpg", note: "Handwritten cash memo from a shop that isn't in Tally and has no GSTIN: nothing is guessed, the user is told to create the ledger.",
    photoOf: memo, photo: { rz: 1.5, rx: 6, desk: "radial-gradient(ellipse at 70% 30%,#9c8f7c,#55493a 75%)" } },
  { file: "07-sai-raw-materials-tamil.png", note: "Tamil + English bill from a Chennai supplier, for the Tamil demo.",
    html: invoice({ vendor: "Sai Raw Materials", color: "#a3172f", tamil: { name: "சாய் ரா மெட்டீரியல்ஸ்", title: "வரி விலைப்பட்டியல்" }, addr: "88, Kamarajar Salai, Avadi, Chennai 600054", gstin: "33AAJFS6612H1ZT",
      no: "SRM/1520", date: "2026-12-01", rate: 18, bank: "Indian Bank · A/c 6677 8899 0011",
      lines: [["Copper Wire 2.5sqmm (90m) / செப்பு கம்பி", "8544", 20, "coils", 1750], ["PVC Conduit 25mm / PVC குழாய்", "3917", 400, "nos", 60]] }) },
];

const browser = await chromium.launch({ executablePath: process.env.CHROME || "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome", headless: true });
const ctx = await browser.newContext({ deviceScaleFactor: 2, viewport: { width: 760, height: 1000 } });
const page = await ctx.newPage();
const shots = {};
async function render(html) { await page.setContent(html, { waitUntil: "networkidle" }); await page.evaluate(() => document.fonts.ready); return page.locator(".page, .p").screenshot({ type: "png" }); }
for (const d of DOCS) {
  const path = `${OUT}/${d.file}`;
  if (d.html && d.file.endsWith(".pdf")) {
    await page.setContent(d.html, { waitUntil: "networkidle" }); await page.evaluate(() => document.fonts.ready);
    await page.pdf({ path, width: "210mm", height: "297mm", printBackground: true, margin: { top: "8mm", left: "6mm" } });
    shots[d.file.slice(0, 2)] = await render(d.html);
  } else if (d.html) {
    writeFileSync(path, shots[d.file.slice(0, 2)] = await render(d.html));
  } else {
    const src = d.photoOf.length === 2 ? shots[d.photoOf] : await render(d.photoOf);
    const p2 = await ctx.newPage(); const o = d.photo;
    await p2.setViewportSize({ width: o.w || 1080, height: o.h || 1350 });
    await p2.setContent(photo("data:image/png;base64," + src.toString("base64"), o), { waitUntil: "load" });
    await p2.screenshot({ path, type: "jpeg", quality: d.quality || 72 }); await p2.close();
  }
  console.log("wrote", path);
}
// Bank statement for the last three weeks, built from the demo's own HDFC
// ledger so most lines match the books the way a real statement does. On top
// of that: a customer cheque that bounced (with charges), one supplier payment
// that went out twice, a UPI credit from someone who isn't in Tally, SMS
// charges, and the latest supplier payment not yet cleared (in books only).
// Needs the demo running (scripts/demo.sh); skipped otherwise.
const B = process.env.DEMO_URL || "http://127.0.0.1:8080";
let stmt = null;
try {
  const p = await (await browser.newContext()).newPage();
  await p.goto(B + "/", { timeout: 5000 });
  await p.fill("input[type=email]", "priya@acme.test"); await p.fill("input[type=password]", "demo-accountant-pass");
  await p.click("button[type=submit]"); await p.waitForSelector(".kpis .kpi");
  stmt = await p.evaluate(async () => {
    const to = S.me.today, from = new Date(Date.parse(to) - 21 * 864e5).toISOString().slice(0, 10);
    const r = await fetch(`/api/reports/ledger?company=${S.company}&ledger=${encodeURIComponent("HDFC Bank Current A/c")}&from=${from}&to=${to}`, { headers: { "X-Requested-With": "agentlayer" } });
    return { today: to, ...(await r.json()).data };
  });
} catch (e) { console.log("demo not reachable at " + B + ": bank statement skipped"); }
await browser.close();

if (stmt) {
  const iso = (d) => new Date(Date.parse(d + " UTC")).toISOString().slice(0, 10);
  const shift = (d, n) => new Date(Date.parse(d) + n * 864e5).toISOString().slice(0, 10);
  const up = (x) => x.toUpperCase().replace(/&/g, "AND").replace(/[^A-Z0-9 ]/g, "");
  const rows = stmt.rows.map((r) => ({ ...r, d: iso(r.date), amt: (r.debit || 0) - (r.credit || 0) }));
  const payments = rows.filter((r) => r.amt < 0 && r.party);
  const uncleared = payments[payments.length - 1];          // cheque issued, not yet presented
  const twice = payments[payments.length - 2];               // paid again the next day
  let n = 0; const ref = (k) => k + String(4400 + ++n);
  const tx = [];
  for (const r of rows) {
    if (r === uncleared) continue;
    const desc = r.amt > 0 ? `NEFT CR-${up(r.party || "TRANSFER")}-${r.number.replace("/", "")}`
      : r.party ? `RTGS DR-${up(r.party)}-${r.number.replace("/", "")}`
      : /GST/.test(r.narration) ? "GST CHALLAN-CBIC-CPIN 2611" + (1000 + n)
      : /Salar/i.test(r.narration) ? "SALARY BULK UPLOAD-" + r.d.slice(5, 7)
      : /Electric/i.test(r.narration) ? "BILLPAY-ELECTRICITY BOARD"
      : /Rent/i.test(r.narration) ? "NEFT DR-OFFICE RENT"
      : "NEFT DR-" + up(r.narration.replace(/\[.*\]/, "")).slice(0, 30);
    tx.push([r.party && r.amt > 0 ? shift(r.d, 1) : r.d, desc, ref(r.amt > 0 ? "N" : "R"), r.amt]);
    if (r === twice) tx.push([shift(r.d, 1), `RTGS DR-${up(r.party)}-${r.number.replace("/", "")}`, ref("R"), r.amt]);
  }
  const mid = shift(stmt.today, -6), late = shift(stmt.today, -2);
  tx.push([mid, "CHQ DEP-PATEL TEXTILES-CHQ 118842", "118842", 38000],
    [shift(mid, 2), "CHQ RETURN-PATEL TEXTILES-118842-FUNDS INSUFFICIENT", "118842", -38000],
    [shift(mid, 2), "CHQ RETURN CHARGES INCL GST", ref("C"), -590],
    [late, "UPI CR-XXXXXX2345@UPI-R KUMAR", ref("U"), 15000],
    [late, "SMS ALERT CHARGES QTR", ref("C"), -59]);
  tx.sort((a, b) => a[0].localeCompare(b[0]));
  const ddmmyy = (d) => `${d.slice(8, 10)}/${d.slice(5, 7)}/${d.slice(2, 4)}`;
  let bal = stmt.opening;
  const out = ["HDFC BANK LTD", "Statement of account · A/c XXXXXX4521 · Agent Demo Pvt Ltd (sample, fictitious)", "Date,Narration,Chq./Ref.No.,Withdrawal Amt.,Deposit Amt.,Closing Balance"];
  for (const [d, desc, r, a] of tx) { bal = Math.round((bal + a) * 100) / 100; out.push([ddmmyy(d), desc, r, a < 0 ? (-a).toFixed(2) : "", a > 0 ? a.toFixed(2) : "", bal.toFixed(2)].join(",")); }
  writeFileSync(`${OUT}/08-hdfc-statement.csv`, out.join("\n") + "\n");
  console.log("wrote", `${OUT}/08-hdfc-statement.csv`, `(${tx.length} lines; paid twice: ${twice.party}; uncleared: ${uncleared.party})`);
}

writeFileSync(`${OUT}/README.md`, `# Demo sample documents\n\nGenerated by \`node scripts/make-samples.mjs\` (with the demo running, for the bank statement). Every business, GSTIN, address and account number is fictitious; the suppliers match the demo company's Tally ledgers.\n\n| File | What it shows |\n|---|---|\n${DOCS.map((d) => `| \`${d.file}\` | ${d.note} |`).join("\n")}\n| \`08-hdfc-statement.csv\` | Bank statement for the last three weeks, built from the demo's HDFC ledger so most lines match. Planted: a bounced ₹38,000 cheque from Patel Textiles plus ₹590 charges, one supplier payment that went out twice, a ₹15,000 UPI credit from someone not in Tally, SMS charges, and the latest supplier payment not yet cleared. Regenerate it after restarting the demo, since the demo's dates move with today. |\n`);
