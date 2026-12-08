package web

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"agentlayer/internal/i18n"
)

// WhatsApp Cloud API client (Graph API). Standard library only.
//
// Message shapes follow Meta's Cloud API: reply buttons (max 3, title <= 20
// chars), lists (max 10 rows, title <= 24, description <= 72), a URL button
// (cta_url), documents (uploaded with POST /{phone-number-id}/media) and
// templates for business-initiated messages outside the 24-hour window.

// waOut is one outgoing message. Handlers return these; the worker sends them
// in order. Keeping handlers free of HTTP makes the bot easy to test.
type waOut struct {
	Text      string
	Buttons   []waBtn // reply buttons (<= 3)
	ListLabel string  // list message when Rows is set
	Rows      []waRow // <= 10
	URL       string  // URL button (cta_url) when set
	URLLabel  string
	DocName   string // document when set
	DocMime   string
	Doc       []byte
}

type waBtn struct{ ID, Title string }
type waRow struct{ ID, Title, Desc string }

func clip(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)
	return string(r[:n-1]) + "…"
}

// waError is a Graph API error with Meta's numeric code.
type waError struct {
	Status, Code int
	Msg          string
}

func (e *waError) Error() string {
	return fmt.Sprintf("graph API %d (code %d): %s", e.Status, e.Code, e.Msg)
}

// outsideWindow reports Meta's "re-engagement" error: free-form messages are
// only allowed within 24 hours of the user's last message.
func outsideWindow(err error) bool {
	var we *waError
	return errors.As(err, &we) && we.Code == 131047
}

func (s *Server) waPost(ctx context.Context, payload map[string]any) error {
	payload["messaging_product"] = "whatsapp"
	b, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.wa.APIBase+"/"+s.wa.PhoneNumberID+"/messages", bytes.NewReader(b))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+s.wa.AccessToken)
	req.Header.Set("Content-Type", "application/json")
	return s.waDo(req, nil)
}

func (s *Server) waDo(req *http.Request, out any) error {
	resp, err := (&http.Client{Timeout: 30 * time.Second}).Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if resp.StatusCode >= 300 {
		var e struct {
			Error struct {
				Code    int    `json:"code"`
				Message string `json:"message"`
			} `json:"error"`
		}
		_ = json.Unmarshal(body, &e)
		return &waError{resp.StatusCode, e.Error.Code, clip(e.Error.Message+string(body), 300)}
	}
	if out != nil {
		return json.Unmarshal(body, out)
	}
	return nil
}

// waDeliver sends one message. Text is capped at WhatsApp's 4096 characters.
func (s *Server) waDeliver(ctx context.Context, to string, m waOut) error {
	body := clip(m.Text, 1024) // interactive body limit
	switch {
	case m.Doc != nil:
		id, err := s.waUpload(ctx, m.DocName, m.DocMime, m.Doc)
		if err != nil {
			return err
		}
		return s.waPost(ctx, map[string]any{"to": to, "type": "document",
			"document": map[string]any{"id": id, "filename": m.DocName, "caption": clip(m.Text, 1000)}})
	case m.URL != "":
		return s.waPost(ctx, map[string]any{"to": to, "type": "interactive", "interactive": map[string]any{
			"type": "cta_url", "body": map[string]any{"text": body},
			"action": map[string]any{"name": "cta_url", "parameters": map[string]any{"display_text": clip(m.URLLabel, 20), "url": m.URL}}}})
	case len(m.Buttons) > 0:
		var bs []any
		for _, b := range m.Buttons[:min(3, len(m.Buttons))] {
			bs = append(bs, map[string]any{"type": "reply", "reply": map[string]any{"id": b.ID, "title": clip(b.Title, 20)}})
		}
		return s.waPost(ctx, map[string]any{"to": to, "type": "interactive", "interactive": map[string]any{
			"type": "button", "body": map[string]any{"text": body}, "action": map[string]any{"buttons": bs}}})
	case len(m.Rows) > 0:
		var rows []any
		for _, r := range m.Rows[:min(10, len(m.Rows))] {
			row := map[string]any{"id": r.ID, "title": clip(r.Title, 24)}
			if r.Desc != "" {
				row["description"] = clip(r.Desc, 72)
			}
			rows = append(rows, row)
		}
		return s.waPost(ctx, map[string]any{"to": to, "type": "interactive", "interactive": map[string]any{
			"type": "list", "body": map[string]any{"text": body},
			"action": map[string]any{"button": clip(m.ListLabel, 20), "sections": []any{map[string]any{"title": clip(m.ListLabel, 24), "rows": rows}}}}})
	default:
		return s.waPost(ctx, map[string]any{"to": to, "type": "text", "text": map[string]any{"body": clip(m.Text, 4096), "preview_url": false}})
	}
}

// waNotify sends a business-initiated message. Outside the 24-hour window
// Meta only delivers approved templates, so it falls back to the template
// named in WA_TEMPLATE_NOTIFY (a UTILITY template with one body variable,
// e.g. "{{1}}"), whose variable carries the notice text.
func (s *Server) waNotify(ctx context.Context, to, lang string, m waOut) error {
	err := s.waDeliver(ctx, to, m)
	if err == nil || !outsideWindow(err) {
		return err
	}
	name := os.Getenv("WA_TEMPLATE_NOTIFY")
	if name == "" {
		return fmt.Errorf("outside the 24-hour window and WA_TEMPLATE_NOTIFY is not set: %w", err)
	}
	text := m.Text
	if m.URL != "" {
		text += " " + m.URL
	}
	text = strings.Join(strings.Fields(text), " ") // template variables can't hold newlines or long runs of spaces
	code := "en"
	if lang != "en" && i18n.Supported(lang) {
		code = lang // the template must be approved in each language used
	}
	return s.waPost(ctx, map[string]any{"to": to, "type": "template", "template": map[string]any{
		"name": name, "language": map[string]any{"code": code},
		"components": []any{map[string]any{"type": "body", "parameters": []any{map[string]any{"type": "text", "text": clip(text, 1000)}}}}}})
}

// waUpload stores a document with Meta and returns its media id.
func (s *Server) waUpload(ctx context.Context, name, mime string, data []byte) (string, error) {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.WriteField("messaging_product", "whatsapp")
	_ = mw.WriteField("type", mime)
	h := make(textproto.MIMEHeader)
	h.Set("Content-Disposition", fmt.Sprintf(`form-data; name="file"; filename="%s"`, strings.ReplaceAll(name, `"`, "")))
	h.Set("Content-Type", mime)
	part, err := mw.CreatePart(h)
	if err != nil {
		return "", err
	}
	_, _ = part.Write(data)
	_ = mw.Close()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.wa.APIBase+"/"+s.wa.PhoneNumberID+"/media", &buf)
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+s.wa.AccessToken)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	var out struct {
		ID string `json:"id"`
	}
	if err := s.waDo(req, &out); err != nil {
		return "", err
	}
	if out.ID == "" {
		return "", errors.New("media upload returned no id")
	}
	return out.ID, nil
}

// ---------- incoming media ----------

var errMediaTooBig = errors.New("file too large")

// mediaHostAllowed accepts Meta's media CDN hosts, plus the configured API
// host so a test or proxy deployment (WA_API_BASE) works.
func (s *Server) mediaHostAllowed(u *url.URL) bool {
	if base, err := url.Parse(s.wa.APIBase); err == nil && u.Host == base.Host && u.Scheme == base.Scheme {
		return true
	}
	if u.Scheme != "https" {
		return false
	}
	h := u.Hostname()
	for _, d := range []string{"fbsbx.com", "facebook.com", "whatsapp.net", "fbcdn.net"} {
		if h == d || strings.HasSuffix(h, "."+d) {
			return true
		}
	}
	return false
}

func (s *Server) waBearerGet(ctx context.Context, u string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+s.wa.AccessToken)
	cl := &http.Client{Timeout: 60 * time.Second, CheckRedirect: func(r *http.Request, _ []*http.Request) error {
		if !s.mediaHostAllowed(r.URL) {
			return fmt.Errorf("redirect to disallowed host %s", r.URL.Host)
		}
		return nil
	}}
	resp, err := cl.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return nil, fmt.Errorf("media fetch %d", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > limit {
		return nil, errMediaTooBig
	}
	return b, nil
}

// waDownload resolves a WhatsApp media id to its bytes (two Meta calls:
// metadata, then the short-lived download URL, both with the access token).
func (s *Server) waDownload(ctx context.Context, mediaID string, limit int64) ([]byte, error) {
	meta, err := s.waBearerGet(ctx, s.wa.APIBase+"/"+url.PathEscape(mediaID), 64<<10)
	if err != nil {
		return nil, err
	}
	var m struct {
		URL      string `json:"url"`
		FileSize int64  `json:"file_size"`
	}
	if err := json.Unmarshal(meta, &m); err != nil {
		return nil, err
	}
	if m.FileSize > limit {
		return nil, errMediaTooBig
	}
	u, err := url.Parse(m.URL)
	if err != nil || !s.mediaHostAllowed(u) {
		return nil, errors.New("media url host not allowed")
	}
	return s.waBearerGet(ctx, u.String(), limit)
}
