package assistant

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/jackc/pgx/v5"

	"agentlayer/internal/books"
	"agentlayer/internal/posting"
)

type DraftPreview struct {
	Voucher  posting.Voucher `json:"voucher"`
	Method   string          `json:"method"` // rules | ai
	Warnings []string        `json:"warnings"`
	Errors   []string        `json:"errors"`
	Cost     *Cost           `json:"cost,omitempty"`
}

var (
	reAmt     = regexp.MustCompile(`(?i)(?:₹|rs\.?|inr)?\s*(\d[\d,]*(?:\.\d+)?)\s*(k|thousand|l|lakh|lakhs|lac|cr|crore)?\b(?:/-)?`)
	rePayWord = regexp.MustCompile(`(?i)\b(paid|pay|payment|debited|withdrawn|diya|diye|bheja|bheje|spent|transferred to|kharcha|koduthen|kuduthen|koduthom|kuduthom|kattinen|kattinom|kattiyachu|anuppinen|anuppinom|anupiyachu|settled|selavu)\b`)
	reRcvWord = regexp.MustCompile(`(?i)\b(received|receive|receipt|credited|deposited|got|collected|mila|mile|aaya|aaye|vanginen|vaanginen|vanginom|vaanginom|vandhuchu|vanthuchu|vandhadhu|kidaichuchu|kedachuchu)\b`)
	reYest    = regexp.MustCompile(`(?i)\b(yesterday|kal|nethu|naethu|neththu)\b`)
	reOnDate  = regexp.MustCompile(`(?i)\bon\s+(\d{1,2})(?:st|nd|rd|th)?\s+(jan|feb|mar|apr|may|jun|jul|aug|sep|oct|nov|dec)[a-z]*\b`)
)

var monthIdx = map[string]time.Month{"jan": 1, "feb": 2, "mar": 3, "apr": 4, "may": 5, "jun": 6, "jul": 7, "aug": 8, "sep": 9, "oct": 10, "nov": 11, "dec": 12}

// PreviewDraft turns free text into a balanced Payment/Receipt voucher.
// Rules first ($0); Claude Haiku only when the rules can't tell.
func (a *Assistant) PreviewDraft(ctx context.Context, r Request, text string) (DraftPreview, error) {
	var ledgers []books.Ledger
	if err := a.DB(ctx, func(tx pgx.Tx) error {
		var err error
		ledgers, err = books.Ledgers(ctx, tx, r.CompanyGUID)
		return err
	}); err != nil {
		return DraftPreview{}, err
	}
	pv := DraftPreview{Method: "rules", Warnings: []string{}, Errors: []string{}}
	v, ok := parseDraft(text, ledgers, r.Today)
	unsure := false
	if !ok && a.Claude != nil {
		cost := &Cost{}
		av, confident, err := a.extractDraft(ctx, r, text, ledgers, cost)
		var unknown *unknownPartyError
		switch {
		case err == nil:
			v, ok, pv.Method, unsure = av, true, "ai", !confident
		case errors.As(err, &unknown):
			pv.Cost = cost
			a.record(ctx, r, "extract", cost)
			pv.Errors = append(pv.Errors, unknownPartyMessage(unknown.Name, ledgers))
			return pv, nil
		}
		pv.Cost = cost
		a.record(ctx, r, "extract", cost)
	}
	if !ok {
		pv.Errors = append(pv.Errors, draftProblem(text, ledgers))
		return pv, nil
	}
	pv.Voucher = v
	pv.Warnings, pv.Errors = a.ValidateDraft(ctx, r, v, ledgers)
	if unsure {
		pv.Warnings = append([]string{"The AI wasn't sure about this one. Please check the type, party, bank and amount before submitting."}, pv.Warnings...)
	}
	return pv, nil
}

// unknownPartyMessage: the note names a party that isn't a Tally ledger. Never
// guess another one; say so, and offer the nearest names.
func unknownPartyMessage(name string, ledgers []books.Ledger) string {
	if name == "" {
		return "Couldn't find the party in your Tally ledgers. Use the name as it appears in Tally, e.g. \"Paid ₹12,500 to Om Logistics from HDFC\"."
	}
	var near []string
	for _, l := range ledgers {
		if l.Group == "Bank Accounts" || l.Group == "Cash-in-Hand" {
			continue
		}
		if _, ok := books.MatchLedger([]books.Ledger{l}, name); ok && len(near) < 3 {
			near = append(near, l.Name)
		}
	}
	msg := "\"" + name + "\" isn't a ledger in Tally, so nothing was drafted."
	if len(near) > 0 {
		msg += " Did you mean " + strings.Join(near, " or ") + "?"
	}
	return msg + " If it's a new party, create the ledger in Tally first."
}

// draftProblem says which part of the note couldn't be read.
func draftProblem(text string, ledgers []books.Ledger) string {
	pay := rePayWord.MatchString(text) || rePayTa.MatchString(text) || rePayHi.MatchString(text)
	rcv := reRcvWord.MatchString(text) || reRcvTa.MatchString(text) || reRcvHi.MatchString(text)
	var others []books.Ledger
	for _, l := range ledgers {
		if l.Group != "Bank Accounts" && l.Group != "Cash-in-Hand" {
			others = append(others, l)
		}
	}
	switch _, hasAmt := parseAmount(reOnDate.ReplaceAllString(text, "")); {
	case !hasAmt:
		return "Couldn't find the amount. Try: \"Paid ₹12,500 to Om Logistics from HDFC\"."
	case pay == rcv:
		return "Is this money paid out or received? Start with \"Paid …\" or \"Received …\", e.g. \"Paid ₹12,500 to Om Logistics from HDFC\"."
	}
	if _, ok := books.MatchLedgerAll(others, text); !ok {
		return "Couldn't find the party in your Tally ledgers. Use the name as it appears in Tally, e.g. \"Paid ₹12,500 to Om Logistics from HDFC\"."
	}
	return "Couldn't read this entry. Try: \"Paid ₹12,500 to Om Logistics from HDFC\"."
}

func parseAmount(text string) (float64, bool) {
	for _, m := range reAmt.FindAllStringSubmatch(text, -1) {
		n, err := strconv.ParseFloat(strings.ReplaceAll(m[1], ",", ""), 64)
		if err != nil || n == 0 {
			continue
		}
		switch strings.ToLower(m[2]) {
		case "k", "thousand":
			n *= 1e3
		case "l", "lakh", "lakhs", "lac":
			n *= 1e5
		case "cr", "crore":
			n *= 1e7
		}
		// skip things that look like days/dates ("on 2 nov")
		if n < 10 {
			continue
		}
		return math.Round(n*100) / 100, true
	}
	return 0, false
}

var (
	rePayTa  = regexp.MustCompile(`கொடுத்தேன்|கொடுத்தோம்|செலுத்தினேன்|செலுத்தினோம்|அனுப்பினேன்|கட்டினேன்|கட்டினோம்`)
	reRcvTa  = regexp.MustCompile(`வாங்கினேன்|வந்தது|கிடைத்தது|பெற்றோம்|பெற்றேன்|வசூலானது`)
	reYestTa = regexp.MustCompile(`நேற்று|कल`)
	rePayHi  = regexp.MustCompile(`दिया|दिए|भेजा|भेजे|चुकाया|भुगतान किया`)
	reRcvHi  = regexp.MustCompile(`मिला|मिले|आया|आए|प्राप्त`)
)

func parseDraft(text string, ledgers []books.Ledger, today time.Time) (posting.Voucher, bool) {
	pay := rePayWord.MatchString(text) || rePayTa.MatchString(text) || rePayHi.MatchString(text)
	rcv := reRcvWord.MatchString(text) || reRcvTa.MatchString(text) || reRcvHi.MatchString(text)
	if pay == rcv {
		return posting.Voucher{}, false
	}
	amt, ok := parseAmount(reOnDate.ReplaceAllString(text, ""))
	if !ok {
		return posting.Voucher{}, false
	}
	bank, ok := books.MatchLedger(ledgers, text, "Bank Accounts", "Cash-in-Hand")
	if !ok {
		bank, ok = defaultBank(ledgers, strings.Contains(strings.ToLower(text), "cash"))
		if !ok {
			return posting.Voucher{}, false
		}
	}
	var others []books.Ledger
	for _, l := range ledgers {
		if l.Group != "Bank Accounts" && l.Group != "Cash-in-Hand" {
			others = append(others, l)
		}
	}
	party, ok := books.MatchLedgerAll(others, text)
	if !ok {
		return posting.Voucher{}, false
	}
	d := today
	if reYest.MatchString(text) || reYestTa.MatchString(text) {
		d = today.AddDate(0, 0, -1)
	}
	if m := reOnDate.FindStringSubmatch(text); m != nil {
		dd, _ := strconv.Atoi(m[1])
		mon := monthIdx[strings.ToLower(m[2])[:3]]
		y := today.Year()
		if mon > today.Month() {
			y--
		}
		d = time.Date(y, mon, dd, 0, 0, 0, 0, time.UTC)
	}
	v := posting.Voucher{Date: d.Format("2006-01-02"), Narration: strings.TrimSpace(text)}
	if pay {
		v.Type = "Payment"
		v.Entries = []posting.Entry{{Ledger: party.Name, Amount: -amt}, {Ledger: bank.Name, Amount: amt}}
	} else {
		v.Type = "Receipt"
		v.Entries = []posting.Entry{{Ledger: bank.Name, Amount: -amt}, {Ledger: party.Name, Amount: amt}}
	}
	if party.Group == "Sundry Debtors" || party.Group == "Sundry Creditors" {
		v.Party = party.Name
	}
	return v, true
}

func defaultBank(ledgers []books.Ledger, cash bool) (books.Ledger, bool) {
	for _, l := range ledgers {
		if (cash && l.Group == "Cash-in-Hand") || (!cash && l.Group == "Bank Accounts") {
			return l, true
		}
	}
	return books.Ledger{}, false
}

// extractDraft asks Claude Haiku to fill a schema whose ledger fields are
// enums of the company's real ledgers, so it cannot invent an account.
// The voucher is returned even when the model isn't confident (confident=false),
// so the person can check a best guess instead of retyping.
// notInLedgers is the AI's way to say the note names a party Tally doesn't have.
const notInLedgers = "(not in the ledger list)"

type unknownPartyError struct{ Name string }

func (e *unknownPartyError) Error() string { return "party not in ledgers: " + e.Name }

func (a *Assistant) extractDraft(ctx context.Context, r Request, text string, ledgers []books.Ledger, cost *Cost) (v posting.Voucher, confident bool, err error) {
	var banks, others []string
	for _, l := range ledgers {
		if l.Group == "Bank Accounts" || l.Group == "Cash-in-Hand" {
			banks = append(banks, l.Name)
		} else {
			others = append(others, l.Name)
		}
	}
	if len(banks) == 0 || len(others) == 0 || len(others) > 1000 {
		return posting.Voucher{}, false, fmt.Errorf("ledger list unsuitable for extraction")
	}
	schema := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"type":         map[string]any{"type": "string", "enum": []string{"Payment", "Receipt"}},
			"amount":       map[string]any{"type": "number"},
			"counterparty": map[string]any{"type": "string", "enum": append(others, notInLedgers)},
			"named":        map[string]any{"type": "string", "description": "the counterparty's name exactly as written in the note"},
			"bank":         map[string]any{"type": "string", "enum": banks},
			"date":         map[string]any{"type": "string", "description": "YYYY-MM-DD"},
			"confident":    map[string]any{"type": "boolean"},
		},
		"required":             []string{"type", "amount", "counterparty", "named", "bank", "date", "confident"},
		"additionalProperties": false,
	}
	msg, err := a.Claude.call(ctx, anthropic.BetaMessageNewParams{
		Model:     a.Claude.Models.Classifier,
		MaxTokens: 400,
		System: []anthropic.BetaTextBlockParam{{Text: "Extract one accounting entry (Indian business, Tally) from the user's note. " +
			"Payment = money going out of the bank/cash ledger to the counterparty; Receipt = money coming in. " +
			"Amounts may use k (thousand), lakh or crore. Set confident=false if the note is ambiguous. " +
			"The counterparty must be the ledger the note names, not one that merely shares a word with it (an item bought, a city). " +
			"If the named party is not in the list, answer " + notInLedgers + "; never substitute a different party."}},
		Thinking: anthropic.BetaThinkingConfigParamUnion{OfDisabled: &anthropic.BetaThinkingConfigDisabledParam{}},
		OutputConfig: anthropic.BetaOutputConfigParam{Effort: anthropic.BetaOutputConfigEffortLow,
			Format: anthropic.BetaJSONOutputFormatParam{Schema: schema}},
		Messages: []anthropic.BetaMessageParam{anthropic.NewBetaUserMessage(anthropic.NewBetaTextBlock(
			"Today: " + r.Today.Format("2006-01-02") + "\nNote: " + text))},
	}, cost)
	if err != nil {
		return posting.Voucher{}, false, err
	}
	var out struct {
		Type, Counterparty, Named, Bank, Date string
		Amount                                float64
		Confident                             bool
	}
	if err := json.Unmarshal([]byte(textOf(msg)), &out); err != nil {
		return posting.Voucher{}, false, err
	}
	if out.Amount <= 0 {
		return posting.Voucher{}, false, fmt.Errorf("no amount")
	}
	if out.Counterparty == notInLedgers {
		return posting.Voucher{}, false, &unknownPartyError{Name: strings.TrimSpace(out.Named)}
	}
	amt := math.Round(out.Amount*100) / 100
	v = posting.Voucher{Type: out.Type, Date: out.Date, Narration: strings.TrimSpace(text)}
	if out.Type == "Payment" {
		v.Entries = []posting.Entry{{Ledger: out.Counterparty, Amount: -amt}, {Ledger: out.Bank, Amount: amt}}
	} else {
		v.Entries = []posting.Entry{{Ledger: out.Bank, Amount: -amt}, {Ledger: out.Counterparty, Amount: amt}}
	}
	for _, l := range ledgers {
		if l.Name == out.Counterparty && (l.Group == "Sundry Debtors" || l.Group == "Sundry Creditors") {
			v.Party = l.Name
		}
	}
	return v, out.Confident, nil
}

// SetParty derives the voucher's party from its entries (the non-bank ledger,
// if it's a customer or supplier). The browser's copy is never trusted for this.
func SetParty(v *posting.Voucher, ledgers []books.Ledger) {
	v.Party = ""
	group := map[string]string{}
	for _, l := range ledgers {
		group[l.Name] = l.Group
	}
	for _, e := range v.Entries {
		if g := group[e.Ledger]; g == "Sundry Debtors" || g == "Sundry Creditors" {
			v.Party = e.Ledger
		}
	}
}

// ValidateDraft re-checks a voucher against the books. Called on preview and
// again server-side on submit (never trust the browser's copy).
func (a *Assistant) ValidateDraft(ctx context.Context, r Request, v posting.Voucher, ledgers []books.Ledger) (warnings, errs []string) {
	warnings, errs = []string{}, []string{}
	if err := v.CheckShape(); err != nil {
		return warnings, append(errs, err.Error())
	}
	known := map[string]string{}
	for _, l := range ledgers {
		known[l.Name] = l.Group
	}
	for _, e := range v.Entries {
		if _, ok := known[e.Ledger]; !ok {
			errs = append(errs, fmt.Sprintf("ledger %q does not exist in Tally", e.Ledger))
		}
	}
	d, _ := time.Parse("2006-01-02", v.Date)
	if d.After(r.Today) {
		errs = append(errs, "date is in the future")
	}
	if d.Before(books.FYStart(r.Today)) {
		warnings = append(warnings, "date is in a previous financial year")
	}
	if v.Total() >= 500000 {
		warnings = append(warnings, "large amount: "+books.INR(v.Total()))
	}
	if v.Party != "" && len(errs) == 0 && (v.Type == "Payment" || v.Type == "Receipt") {
		_ = a.DB(ctx, func(tx pgx.Tx) error {
			ag, err := books.AgeingReport(ctx, tx, r.CompanyGUID, r.Today, v.Type == "Payment")
			if err != nil {
				return err
			}
			var due float64
			for _, p := range ag.Parties {
				if p.Party == v.Party {
					due = p.Outstanding
				}
			}
			if v.Total() > due+0.5 {
				warnings = append(warnings, fmt.Sprintf("%s exceeds the outstanding balance of %s (%s); this creates an advance", books.INR(v.Total()), v.Party, books.INR(due)))
			}
			return nil
		})
	}
	return warnings, errs
}
