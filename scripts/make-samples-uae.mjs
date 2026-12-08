// Builds the UAE demo company's sample documents (Bayan Trading LLC, Dubai):
// a VAT tax invoice with an overcharge planted in it, and an Emirates NBD
// statement built from the company's own bank ledger with a few stories added.
// Every business, TRN and account number here is fictitious; the supplier
// matches the UAE demo company's Tally ledgers so the bill reader can find it.
// Usage: node scripts/make-samples-uae.mjs [out-dir]   (default demo/samples/uae; needs the demo running for the statement)
import { createRequire } from "module";
import { mkdirSync, writeFileSync } from "fs";
const require = createRequire(import.meta.url);
const { chromium } = require(process.env.PLAYWRIGHT_CORE || "/opt/homebrew/lib/node_modules/rea-agents/node_modules/playwright-core");
const OUT = process.argv[2] || "demo/samples/uae";
const COMPANY = "Bayan Trading LLC", BANK = "Emirates NBD Current A/c";
mkdirSync(OUT, { recursive: true });

const BUYER = { name: COMPANY, addr: "Warehouse 17, Al Quoz Industrial Area 3, Dubai, UAE", trn: "100482193700003" };
const aed = (n) => n.toLocaleString("en-US", { minimumFractionDigits: 2, maximumFractionDigits: 2 });
const ones = ["", "One", "Two", "Three", "Four", "Five", "Six", "Seven", "Eight", "Nine", "Ten", "Eleven", "Twelve", "Thirteen", "Fourteen", "Fifteen", "Sixteen", "Seventeen", "Eighteen", "Nineteen"];
const tens = ["", "", "Twenty", "Thirty", "Forty", "Fifty", "Sixty", "Seventy", "Eighty", "Ninety"];
const two = (n) => n < 20 ? ones[n] : tens[Math.floor(n / 10)] + (n % 10 ? " " + ones[n % 10] : "");
const three = (n) => (n >= 100 ? ones[Math.floor(n / 100)] + " Hundred" + (n % 100 ? " " : "") : "") + (n % 100 ? two(n % 100) : "");
function words(v) {
  const n = Math.floor(v), fils = Math.round((v - n) * 100), parts = [];
  const m = Math.floor(n / 1e6), th = Math.floor(n / 1000) % 1000, rest = n % 1000;
  if (m) parts.push(three(m) + " Million"); if (th) parts.push(three(th) + " Thousand"); if (rest) parts.push(three(rest));
  return "UAE Dirhams " + parts.join(" ") + (fils ? ` and ${two(fils)} Fils` : "") + " Only";
}

// A UAE VAT tax invoice (bilingual heading, as the FTA expects "Tax Invoice" to be shown).
// lines: [desc, qty, unit, rate, amount?]; amount defaults to qty*rate (pass another to plant an error).
function invoice(o) {
  const rows = o.lines.map(([d, q, u, r, a]) => ({ d, q, u, r, a: a ?? q * r }));
  const taxable = rows.reduce((s, x) => s + x.a, 0), vat = Math.round(taxable * 5) / 100, total = Math.round((taxable + vat) * 100) / 100;
  return { total, taxable, vat, html: `<!doctype html><html><head><meta charset="utf-8">
<link href="https://fonts.googleapis.com/css2?family=Noto+Sans+Arabic:wght@400;700&family=Inter:wght@400;600;800&display=swap" rel="stylesheet">
<style>
 body{margin:0;background:#fff;font:12px/1.45 Inter,'Noto Sans Arabic',sans-serif;color:#1d2433}
 .page{width:760px;padding:34px 40px;box-sizing:border-box}
 .top{display:flex;justify-content:space-between;align-items:flex-start;border-bottom:3px solid ${o.color};padding-bottom:12px}
 .brand{font-size:22px;font-weight:800;color:${o.color}} .ar{font-size:15px;font-weight:700;color:${o.color};direction:rtl}
 .muted{color:#5b6475} h1{font-size:15px;letter-spacing:2px;margin:0 0 2px;text-align:right}
 .grid{display:grid;grid-template-columns:1fr 1fr;gap:10px;margin:14px 0}
 .box{border:1px solid #d5d9e2;padding:8px 10px;border-radius:4px} .box b{display:block;font-size:10px;letter-spacing:1px;color:#5b6475;margin-bottom:2px}
 table{width:100%;border-collapse:collapse;margin-top:6px} th,td{border:1px solid #d5d9e2;padding:6px 7px;text-align:left}
 th{background:${o.color}14;font-size:10.5px;text-transform:uppercase;letter-spacing:.5px} td.n,th.n{text-align:right}
 .tot{width:320px;margin-left:auto;margin-top:8px} .tot td{border:none;padding:3px 7px} .tot tr.g td{border-top:2px solid #1d2433;font-weight:800;font-size:14px}
 .foot{display:flex;justify-content:space-between;margin-top:22px;align-items:flex-end} .sign{text-align:center;width:190px;border-top:1px solid #1d2433;padding-top:4px}
 .fict{margin-top:18px;font-size:9px;color:#9aa1ad;text-align:center}
</style></head><body><div class="page">
<div class="top"><div><div class="ar">${o.arabic}</div><div class="brand">${o.vendor}</div>
 <div class="muted">${o.addr}</div><div class="muted">TRN: <b style="color:#1d2433">${o.trn}</b></div></div>
 <div><h1>TAX INVOICE</h1><div class="ar" style="text-align:right;color:#1d2433">فاتورة ضريبية</div></div></div>
<div class="grid"><div class="box"><b>BILL TO</b>${BUYER.name}<br><span class="muted">${BUYER.addr}</span><br>TRN: ${BUYER.trn}</div>
 <div class="box"><b>INVOICE</b>No: <b style="display:inline;color:#1d2433;font-size:12px;letter-spacing:0">${o.no}</b><br>Date: ${o.date.split("-").reverse().join("/")}<br>Place of supply: Dubai, UAE</div></div>
<table><tr><th>#</th><th>Description</th><th class="n">Qty</th><th class="n">Unit price (AED)</th><th class="n">Amount (AED)</th></tr>
${rows.map((x, i) => `<tr><td>${i + 1}</td><td>${x.d}</td><td class="n">${x.q} ${x.u}</td><td class="n">${aed(x.r)}</td><td class="n">${aed(x.a)}</td></tr>`).join("")}</table>
<table class="tot"><tr><td>Total excluding VAT</td><td class="n">${aed(taxable)}</td></tr><tr><td>VAT @ 5%</td><td class="n">${aed(vat)}</td></tr>
<tr class="g"><td>Total including VAT</td><td class="n">AED ${aed(total)}</td></tr></table>
<div style="margin-top:8px"><b>${words(total)}</b></div>
<div class="foot"><div class="muted">Bank: ${o.bank}<br>Terms: Payment within 30 days of invoice date.</div><div class="sign">For ${o.vendor}<br><span class="muted">Authorised signatory</span></div></div>
<div class="fict">Sample document for the AgentLayer demo · fictitious business</div>
</div></body></html>` };
}

const bill = invoice({ vendor: "Al Waha Chemicals", arabic: "الواحة للكيماويات", color: "#7a2d8c", addr: "Plot 12, Jebel Ali Industrial Area 1, Dubai, UAE", trn: "100376512400003",
  no: "AWC/2456", date: "2026-11-27", bank: "Emirates Islamic · IBAN AE07 0340 0000 1234 5678 901",
  lines: [["Industrial Adhesive 5L", 40, "cans", 98, 4120], ["Drum handling charges", 1, "lot", 65]] });

const browser = await chromium.launch({ executablePath: process.env.CHROME || "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome", headless: true });
{
  const page = await (await browser.newContext({ deviceScaleFactor: 2, viewport: { width: 760, height: 1000 } })).newPage();
  await page.setContent(bill.html, { waitUntil: "networkidle" }); await page.evaluate(() => document.fonts.ready);
  writeFileSync(`${OUT}/02-al-waha-chemicals-overcharged.png`, await page.locator(".page").screenshot({ type: "png" }));
  console.log("wrote", `${OUT}/02-al-waha-chemicals-overcharged.png`, `(total AED ${aed(bill.total)}; 40 × 98 = 3,920 but billed 4,120)`);
}

// Emirates NBD statement for the last three weeks, from the UAE company's bank ledger.
const B = process.env.DEMO_URL || "http://127.0.0.1:8080";
let stmt = null;
try {
  const p = await (await browser.newContext()).newPage();
  await p.goto(B + "/", { timeout: 5000 });
  await p.fill("input[type=email]", "priya@acme.test"); await p.fill("input[type=password]", "demo-accountant-pass");
  await p.click("button[type=submit]"); await p.waitForSelector(".kpis .kpi");
  stmt = await p.evaluate(async ([name, bank]) => {
    const co = S.me.companies.find((c) => c.name === name);
    if (!co) return null;
    const to = S.me.today, from = new Date(Date.parse(to) - 21 * 864e5).toISOString().slice(0, 10);
    const r = await fetch(`/api/reports/ledger?company=${co.guid}&ledger=${encodeURIComponent(bank)}&from=${from}&to=${to}`, { headers: { "X-Requested-With": "agentlayer" } });
    return { today: to, ...(await r.json()).data };
  }, [COMPANY, BANK]);
} catch (e) { console.log("demo not reachable at " + B + ": bank statement skipped"); }
await browser.close();

if (stmt) {
  // The demo serves this company's figures as "AED 1,234" text in some places; the ledger report sends numbers.
  const iso = (d) => new Date(Date.parse(d + " UTC")).toISOString().slice(0, 10);
  const shift = (d, n) => new Date(Date.parse(d) + n * 864e5).toISOString().slice(0, 10);
  const up = (x) => x.toUpperCase().replace(/&/g, "AND").replace(/[^A-Z0-9 ]/g, "");
  const rows = stmt.rows.map((r) => ({ ...r, d: iso(r.date), amt: (r.debit || 0) - (r.credit || 0) }));
  const payments = rows.filter((r) => r.amt < 0 && r.party);
  const uncleared = payments[payments.length - 1]; // cheque issued, not yet presented
  const twice = payments[payments.length - 2];      // paid again the next day
  let n = 0; const ref = (k) => k + String(77100 + ++n);
  const tx = [];
  for (const r of rows) {
    if (r === uncleared) continue;
    const desc = r.amt > 0 ? `IPI TRF FROM ${up(r.party || "TRANSFER")} REF ${r.number.replace("/", "")}`
      : r.party ? `TRANSFER TO ${up(r.party)} REF ${r.number.replace("/", "")}`
      : /VAT paid/.test(r.narration) ? "FTA VAT PAYMENT GIBAN " + (100000 + n)
      : /Salar/i.test(r.narration) ? "WPS SALARY TRANSFER " + r.d.slice(5, 7)
      : /DEWA/i.test(r.narration) ? "DEWA BILL PAYMENT"
      : /Rent/i.test(r.narration) ? "RENT PAYMENT WAREHOUSE 17"
      : up(r.narration.replace(/\[.*\]/, "")).slice(0, 34);
    tx.push([r.party && r.amt > 0 ? shift(r.d, 1) : r.d, desc, ref(r.amt > 0 ? "IP" : "TR"), r.amt]);
    if (r === twice) tx.push([shift(r.d, 1), `TRANSFER TO ${up(r.party)} REF ${r.number.replace("/", "")}`, ref("TR"), r.amt]);
  }
  const mid = shift(stmt.today, -6), late = shift(stmt.today, -2);
  tx.push([mid, "CHQ DEPOSIT MARINA ELECTROMECH CHQ 118842", "118842", 3800],
    [shift(mid, 2), "CHQ RETURN MARINA ELECTROMECH 118842 INSUFFICIENT FUNDS", "118842", -3800],
    [shift(mid, 2), "CHQ RETURN CHARGES INCL VAT", ref("CH"), -52.5],
    [late, "AANI INSTANT CR MOBILE XXXX2345 A RAHMAN", ref("AN"), 1500],
    [late, "SMS ALERT CHARGES QTR", ref("CH"), -5.25]);
  tx.sort((a, b) => a[0].localeCompare(b[0]));
  const MON = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"];
  const dmy = (d) => `${d.slice(8, 10)}-${MON[+d.slice(5, 7) - 1]}-${d.slice(0, 4)}`;
  let bal = stmt.opening;
  const out = ["Emirates NBD", `Account statement · Current account XXXXXXXX7731 · ${COMPANY} (sample, fictitious) · Currency: AED`,
    "Transaction Date,Description,Reference,Debit,Credit,Balance"];
  for (const [d, desc, r, a] of tx) { bal = Math.round((bal + a) * 100) / 100; out.push([dmy(d), desc, r, a < 0 ? (-a).toFixed(2) : "", a > 0 ? a.toFixed(2) : "", bal.toFixed(2)].join(",")); }
  writeFileSync(`${OUT}/08-emirates-nbd-statement.csv`, out.join("\n") + "\n");
  console.log("wrote", `${OUT}/08-emirates-nbd-statement.csv`, `(${tx.length} lines; paid twice: ${twice.party}; uncleared: ${uncleared.party})`);
}
