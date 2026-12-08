package web

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"agentlayer/internal/assistant"
	"agentlayer/internal/i18n"
)

// handleBriefing: what needs attention today, shown above the question box in
// Ask. Rules only (no AI), so it is instant and free to load on every visit.
func (s *Server) handleBriefing(w http.ResponseWriter, r *http.Request, sess Session) {
	co, lang := company(r), r.URL.Query().Get("lang")
	lang = i18n.Norm(lang)
	var pending int
	if err := s.scoped(r.Context(), sess.TenantID, func(tx pgx.Tx) error {
		if _, err := companyName(r.Context(), tx, co); err != nil {
			return err
		}
		return tx.QueryRow(r.Context(), `SELECT count(*) FROM app.drafts WHERE company_guid = $1 AND status = 'pending'`, co).Scan(&pending)
	}); err != nil {
		jsonErr(w, 404, "unknown company")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	cards, err := s.assistantFor(sess.TenantID).Briefing(ctx, assistant.Request{TenantID: sess.TenantID, UserID: sess.UserID, CompanyGUID: co, Today: s.today(), Lang: lang})
	if err != nil {
		s.fail(w, err)
		return
	}
	if pending > 0 && sess.Role == "owner" {
		say := map[string][2]string{"en": {"%d entries waiting for your approval", "Nothing reaches Tally until you sign."},
			"hi": {"%d एंट्री आपकी मंज़ूरी का इंतज़ार कर रही हैं", "आपके हस्ताक्षर के बिना Tally में कुछ नहीं जाता।"},
			"ta": {"%d பதிவுகள் உங்கள் ஒப்புதலுக்குக் காத்திருக்கின்றன", "நீங்கள் கையொப்பமிடும் வரை எதுவும் Tally-க்குச் செல்லாது."},
			"ml": {"%d എൻട്രികൾ നിങ്ങളുടെ അംഗീകാരത്തിനായി കാത്തിരിക്കുന്നു", "നിങ്ങൾ ഒപ്പിടുന്നതുവരെ Tally-യിലേക്ക് ഒന്നും പോകില്ല."},
			"ar": {"%d قيود بانتظار اعتمادك", "لا يصل شيء إلى Tally حتى توقّع."}}[lang]
		label := map[string]string{"en": "Review", "hi": "देखें", "ta": "பார்", "ml": "കാണുക", "ar": "مراجعة"}[lang]
		cards = append([]assistant.Card{{ID: "approvals", Status: "info", Title: fmt.Sprintf(say[0], pending), Body: say[1],
			Action: &assistant.Action{Label: label, Kind: "navigate", Value: "entries"}}}, cards...)
	}
	if len(cards) > 6 {
		cards = cards[:6]
	}
	jsonOut(w, map[string]any{"cards": cards})
}
