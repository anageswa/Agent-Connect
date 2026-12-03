# Making Ask (and the demo) impressive

Research notes and a build plan, December 2026.

**Status, 3 Dec 2026:** everything in sections 3–8 is built and tested, including voice. See ROADMAP §1.21 and `docs/VOICE.md`. Still open:
- record real owners' questions for a Tamil speech-accuracy test
- MSME flags per supplier (the 45-day answer currently asks the owner to check which suppliers are MSME)
- a GSTR-2B match for GST credit at risk Sample documents for the demo
are in `demo/samples/`; `node scripts/make-samples.mjs` regenerates them.

## 1. What the research says

- **The pain is around Tally, not in it.** In an analysis of 686 Indian
  manufacturers' sales demos, 2.8% wanted to leave Tally, but 59% described a
  problem next to it. Typical: cash, stock and dues are in Tally, but the owner
  has to ask the accountant to pull a report, so simple questions wait. Manual
  work came up as purchase bills (74%), bank work (67%) and GST reconciliation
  (33%). This comes from a vendor's own calls ([AI Accountant][aia]), so treat
  it as direction rather than proof.
- **Reports on the phone are already taken.** Biz Analyst puts Tally reports and
  WhatsApp payment reminders on the phone, with about 14,700 Play Store reviews
  averaging 4.3 ([AppFollow][ba]). "See your reports" can't be the pitch.
- **Tally is adding AI, starting with documents.** TallyPrime 7.1 (June 2026)
  shipped TallyIra for document processing ([Tally][t71]). Bill reading will
  stop being special. What it won't do soon: owner approval, answers in Tamil,
  and spotting problems unprompted.
- **AI CFO products all lead with the same questions:** runway ("how long does
  my cash last?"), who owes me and who is paying late, and what-ifs
  ([Pilot][pilot], [CentSight guide][cs], [Mastercard][mc]). QuickBooks' agents
  lead with proactive work in a feed that the owner accepts or ignores
  ([Intuit][intuit]). In both, the AI does the work and the human approves it.
- **India-specific worries that make a demo land:**
  - GST credit is lost when a supplier doesn't file ([ClearTax][ct],
    [Tally][itc]).
  - Section 43B(h): pay a micro or small supplier within 45 days, or lose the
    deduction for that year ([ClearTax][43b]).
  - Bounced cheques.
  - Cash payments over ₹10,000.
- **WhatsApp is where owners already are.** It's used by 97% of MSMEs
  ([Entrepreneur][wa]). Answers should be easy to forward, and reminders should
  go out on WhatsApp.

**What follows:** the demo should show AgentLayer as the owner's finance
manager, not a report viewer. That means it:

- tells the owner what needs attention before they ask,
- answers in their language,
- catches money leaking out, and
- does the work, which the owner approves with one tap.

## 2. The demo story (about 5 minutes)

"Rahul runs a ₹10 crore manufacturing business in Ambattur. Priya does his
books in Tally. Rahul never opens Tally."

1. **Morning briefing (Ask home).** Rahul opens the app and sees three cards,
   each with a button:
   - "₹2.1 lakh is due from Iyer & Sons. Their cheque bounced on Friday."
     [Send reminder]
   - "Salaries (₹3.4 lakh) and GST (₹1.1 lakh) are due by the 20th, and you'll
     be ₹60,000 short unless Gupta pays." [See forecast]
   - "Ganesh Packaging was paid twice: ₹28,400 on 1 and 2 Dec." [Ask for
     refund]
2. **Rahul speaks in Tamil.** He asks "இன்னிக்கு யாருக்கு போன் பண்ணனும்?" (who
   should I call today?). He gets a call list ranked by amount and how late each
   customer is, with tap-to-call and WhatsApp reminder buttons.
3. **Why is profit down?** The answer comes with a chart and the three causes:
   - electricity doubled,
   - Lakshmi Chemicals' price went up 8%,
   - one customer bought less.

   Every figure can be tapped to see the vouchers behind it, and there's a
   "Share on WhatsApp" button.
4. **Priya's side.** She drops in 4 bill photos from WhatsApp:
   - three are read into entries,
   - one overcharge is caught ("₹2,360 more than 40 × ₹980"),
   - one forwarded photo is caught as an invoice already in Tally,
   - the handwritten cash memo gets "not a ledger in Tally" instead of a guess.
5. **Bank reco.** 21 of 28 lines match by themselves. AgentLayer explains the
   rest instead of drafting them blindly:
   - the bounced cheque (reverse it, reopen the bill, charge ₹590),
   - the duplicate payment (ask the supplier for a refund),
   - an unknown ₹15,000 UPI credit (ask who it is).
6. **Rahul approves on his phone.** He signs with his phone's key, the entries
   post to Tally, and the bell confirms it.
7. **What-if.** "What if Gupta pays 30 days late?" shows the 13-week forecast
   redrawn.

## 3. Shaping the Ask screen

- **Open on "Today", not an empty chat.** Show 3 to 5 attention cards worked out
  from the books (rules, no AI cost), then the question box. Each card has a
  single action: Remind, Draft, Set alert, Open.
- **Answers are cards, not paragraphs.** Each one has:
  - one headline figure,
  - a small chart when there's a trend,
  - the table,
  - "why", in 2–3 bullets,
  - action buttons.

  Tapping any figure shows the vouchers behind it. That builds trust and is the
  best demo moment.
- **Follow-up chips after every answer.** For example "Only overdue",
  "Compare with last year", "Send reminders", "Set an alert". Two taps go deeper
  without typing.
- **Starter questions grouped by worry, not by report:**

  | Group | Example questions |
  |---|---|
  | Money coming in | Who owes me? Who is paying late? |
  | Money going out | What's due this week? Did I pay anyone twice? |
  | Can I afford it? | Salaries, GST, a new machine |
  | Profit | Why did it change? Which customers and products earn the most? |
  | Stock | What's not moving? What's running low? |
  | Tax & compliance | GST this month; MSME 45-day dues; cash payments over ₹10,000 |
- **Voice input.** A mic button using the browser's speech recognition with
  `ta-IN`, `hi-IN` and `en-IN`, with the transcript editable before sending.
  Owners talk; they don't type Tamil.
- **Share.** "Share on WhatsApp" sends the answer as text with the key figures,
  or as an image of the card.
- **Role-aware.** The owner sees decisions and approvals. Priya sees tasks:
  bills to enter, reco differences, drafts sent back.

## 4. The questions to build (ranked for demo impact)

✅ works today · 🟡 partly works · 🔨 needs building

| # | Question (English / Tamil idea) | What the answer shows | Status |
|---|---|---|---|
| 1 | What needs my attention today? / இன்னிக்கு என்ன கவனிக்கணும்? | 3–5 cards: bounced cheques, duplicates, cash shortfall, overdue > 90 days, unusual expense | 🔨 rules over existing reports |
| 2 | Who should I call for money today? | Call list: amount, days late, last payment, phone and WhatsApp buttons | 🟡 receivables exist; add ranking and actions |
| 3 | Can I pay salaries and GST this month? | Cash today + expected receipts − dues, by week; shortfall date | 🟡 forecast exists; add known dues (salary, GST on the 20th, supplier bills) |
| 4 | Did I pay anyone twice? | Same party, same amount, within 7 days; matching bill numbers | 🔨 |
| 5 | Which customers are paying slower than before? | Days-to-pay this quarter vs last, per customer | 🔨 per-customer payment-days trend |
| 6 | Is any supplier charging me more? | Item rate per supplier over time, with % change | 🔨 from purchase item lines (the seed has them) |
| 7 | Why did profit change? | Already good; add a chart and figures you can tap through to vouchers | ✅ → polish |
| 8 | Which MSME suppliers must I pay within 45 days? | Unpaid bills to MSE suppliers older than 30/45 days; deduction at risk | 🔨 needs an MSME flag on suppliers |
| 9 | Show cash payments above ₹10,000 | Section 40A(3) risk list | 🟡 search exists; add the rule |
| 10 | What stock isn't moving? | Dead stock and slow movers, with money tied up (the pump and valve are planted) | 🟡 stock summary exists |
| 11 | How much GST do I pay this month, and is any credit at risk? | Output − input; purchase bills without a GSTIN | 🟡 GST summary exists; credit risk needs the GSTIN on bills |
| 12 | What if Gupta pays 30 days late? / What if sales drop 10%? | Forecast redrawn | ✅ CFO desk; bring it into Ask |
| 13 | How dependent am I on my top customer? | Share of sales and of receivables | ✅ top customers; add a percentage note |
| 14 | Compare November with October | Side-by-side, with the biggest movers named | ✅ / 🟡 |
| 15 | Draft a reminder to everyone overdue more than 60 days | Reminders in each customer's language, sent after approval | ✅ reminders exist; reach them from Ask |

## 5. Data stories to plant in the demo books

Answers are only impressive if there's something to find. The seed is random,
so plant these in `internal/seed` (all deterministic):

- **Iyer & Sons slowing down:** pays in about 30 days until August, about 70
  days since. Also a bounced ₹45,000 cheque in the books.
- **Lakshmi Chemicals' adhesive goes from ₹980 to ₹1,060 in October.** This
  ties into the "why did profit change" answer.
- **Electricity doubles in October** (a new furnace). It's already the reason
  behind the profit question, so make it clearly visible.
- **A duplicate payment to Ganesh Packaging,** in the books rather than only on
  the statement, so Ask can find it.
- **Two cash payments above ₹10,000.**
- **Om Logistics marked as a micro enterprise,** with a bill 52 days unpaid.
- **One customer at about 35% of sales,** for the concentration risk question.

## 6. Sample documents (done, in `demo/samples/`)

All seven bills went through the real bill reader. Each read correctly: vendor,
invoice number, date, GST and total.

| File | Result |
|---|---|
| `01-bharat-steel-invoice.pdf` | Clean ₹1,00,890 purchase |
| `02-lakshmi-chemicals-overcharged.png` | Warned: quantity × rate ≠ amount |
| `03-ganesh-packaging-photo.jpg` | Angled phone photo, read correctly |
| `04-bharat-steel-whatsapp-forward.jpg` | Same invoice as 01; caught as a duplicate once 01 is in Tally |
| `05-om-logistics-freight.png` | 5% GST read correctly |
| `06-murugan-cash-memo.jpg` | Handwritten; refused as "not a ledger in Tally" |
| `07-sai-raw-materials-tamil.png` | Tamil + English, read correctly |
| `08-hdfc-statement.csv` | 21 matched; 6 planted differences; 1 uncleared payment |

## 7. Gaps the samples exposed (fix before demoing them)

1. **Bank reco offers "Draft entry" for things that shouldn't be posted as-is.**
   - The bounced cheque would become two entries that cancel out, and the
     customer's dues wouldn't reopen.
   - The duplicate Ganesh payment would be booked as a second real payment.

   Fix: pair deposit and return lines, flag same-party same-amount payments as
   possible duplicates, and send unknown credits to "Ask who this is" or a
   suspense account. This is the most important fix here.
2. **The overcharge warning doesn't give the amount.** It should say "₹2,360 more
   than 40 × ₹980, including GST" and offer a credit-note request to the
   supplier.
3. **Freight is posted to "Purchases - Raw Material".** The ledger should follow
   what was bought (Freight Inward, Packing, Repairs…), chosen from the Tally
   ledgers.
4. **The duplicate-bill check only looks in Tally.** A second upload while the
   first is still waiting for approval isn't caught. It should check pending
   drafts too.
5. **The demo header says "Synced from Tally 15 h ago".** The demo should show a
   fresh sync.

## 8. Build order

| Phase | What | Effort | Demo payoff |
|---|---|---|---|
| A | Smarter bank reco (gap 1) + overcharge amount (gap 2) + pending-draft duplicates (gap 4) + fresh sync in the demo (gap 5) | 1–2 days | Big: "it caught the bounce and the double payment" |
| B | Plant the data stories (§5) | 1 day | Makes every answer worth showing |
| C | "Today" briefing + answer cards with tap-through to vouchers + follow-up chips | 2–3 days | The opening shot of the demo |
| D | Questions #2–#6 and #8–#9 as rules (no AI cost) | 2–3 days | "It found money I didn't know about" |
| E | Voice input (ta/hi/en) + Share on WhatsApp | 1 day | Tamil voice is memorable |
| F | Re-record the demo videos with the new story | half a day | |

[aia]: https://www.aiaccountant.com/indian-manufacturers-tally-accounting-research
[ba]: https://apps.appfollow.io/android/biz-analyst-app-for-tally-user/in.bizanalyst?country=in
[t71]: https://tallysolutions.com/darpan/product-update-tallyprime-7-1/
[pilot]: https://pilot.com/blog/instant-answers-pilot-ai
[cs]: https://beancount.io/blog/2026/11/09/centsight-ai-launch-plain-english-financial-questions-small-business-guide
[mc]: https://www.aol.com/articles/most-small-businesses-t-afford-120000276.html
[intuit]: https://investors.intuit.com/news-events/press-releases/detail/1258/intuit-introduces-ground-breaking-virtual-team-of-ai-agents-to-fuel-growth-for-businesses
[ct]: https://cleartax.in/s/supplier-not-filed-gstr-1
[itc]: https://tallysolutions.com/gst/gstr-2b-reconciliation-mismatches-how-to-fix/
[43b]: https://cleartax.in/s/section-43bh-of-income-tax-act
[wa]: https://india.entrepreneur.com/news-and-trends/whatsapp-and-whatsapp-business-dominate-msme-landscape-with/476232
