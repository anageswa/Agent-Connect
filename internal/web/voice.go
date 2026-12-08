package web

// Voice input. Two ways to turn speech into text, chosen per deployment:
//
//   - Server: the browser records a short clip and posts it here; it is
//     forwarded to a self-hosted speech-to-text service speaking the OpenAI
//     /v1/audio/transcriptions API (e.g. Speaches/faster-whisper on a
//     DigitalOcean droplet). Audio never leaves your infrastructure and is not
//     stored. Set WEB_STT_URL (and WEB_STT_MODEL, optionally WEB_STT_KEY_FILE).
//   - Browser: with no server configured, the page uses the browser's own speech
//     recognition (Chrome sends audio to Google, Safari to Apple). Turn this off
//     with WEB_VOICE_BROWSER=0 when that isn't acceptable.
//
// Either way the transcript goes into the text box for the user to check and
// send; nothing is asked or drafted from speech without that.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"strings"
	"time"

	"agentlayer/internal/books"
	"agentlayer/internal/i18n"

	"github.com/jackc/pgx/v5"
)

type voiceConfig struct {
	URL     string // base URL of an OpenAI-compatible STT server
	Model   string
	Key     string
	Browser bool // allow the browser's own speech recognition when no server is set
	client  *http.Client
}

func voiceFromEnv() *voiceConfig {
	c := &voiceConfig{URL: strings.TrimRight(os.Getenv("WEB_STT_URL"), "/"), Model: os.Getenv("WEB_STT_MODEL"),
		Browser: os.Getenv("WEB_VOICE_BROWSER") != "0", client: &http.Client{Timeout: 45 * time.Second}}
	if c.Model == "" {
		c.Model = "Systran/faster-whisper-large-v3"
	}
	if f := os.Getenv("WEB_STT_KEY_FILE"); f != "" {
		if b, err := os.ReadFile(f); err == nil {
			c.Key = strings.TrimSpace(string(b))
		}
	}
	return c
}

func (v *voiceConfig) mode() string {
	switch {
	case v == nil:
		return "off"
	case v.URL != "":
		return "server"
	case v.Browser:
		return "browser"
	}
	return "off"
}

const maxVoiceBytes = 3 << 20 // about 3 minutes of Opus; the page stops recording at 60 s

var voiceTypes = map[string]string{"audio/webm": "webm", "audio/ogg": "ogg", "audio/mp4": "mp4", "audio/mpeg": "mp3", "audio/wav": "wav", "audio/x-wav": "wav", "video/webm": "webm"}

// sniffAudio checks the clip's magic bytes rather than trusting the declared type.
func sniffAudio(b []byte) (string, bool) {
	switch {
	case len(b) >= 4 && bytes.Equal(b[:4], []byte{0x1a, 0x45, 0xdf, 0xa3}):
		return "webm", true
	case len(b) >= 4 && string(b[:4]) == "OggS":
		return "ogg", true
	case len(b) >= 12 && string(b[:4]) == "RIFF" && string(b[8:12]) == "WAVE":
		return "wav", true
	case len(b) >= 8 && string(b[4:8]) == "ftyp":
		return "mp4", true
	case len(b) >= 3 && (string(b[:3]) == "ID3" || (b[0] == 0xff && b[1]&0xe0 == 0xe0)):
		return "mp3", true
	}
	return "", false
}

// voicePrompt biases recognition toward the company's own ledger names, so
// "Sharma Traders" comes back spelt the way Tally has it.
func voicePrompt(ledgers []books.Ledger) string {
	var b strings.Builder
	b.WriteString("Tally accounts. Parties: ")
	n := 0
	for _, l := range ledgers {
		if l.Group != "Sundry Debtors" && l.Group != "Sundry Creditors" && l.Group != "Bank Accounts" {
			continue
		}
		if b.Len()+len(l.Name) > 700 {
			break
		}
		if n > 0 {
			b.WriteString(", ")
		}
		b.WriteString(l.Name)
		n++
	}
	b.WriteString(". Amounts in rupees, lakh, crore; GST, receivables, payables.")
	return b.String()
}

// transcribe sends one clip to the STT server and returns the text.
func (v *voiceConfig) transcribe(ctx context.Context, audio []byte, ext, lang, prompt string) (string, error) {
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, _ := mw.CreateFormFile("file", "speech."+ext)
	_, _ = fw.Write(audio)
	_ = mw.WriteField("model", v.Model)
	_ = mw.WriteField("response_format", "json")
	_ = mw.WriteField("temperature", "0")
	if i18n.Supported(lang) { // Whisper language codes match ours
		_ = mw.WriteField("language", lang)
	}
	if prompt != "" {
		_ = mw.WriteField("prompt", prompt)
	}
	_ = mw.Close()
	req, err := http.NewRequestWithContext(ctx, "POST", v.URL+"/v1/audio/transcriptions", &body)
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	if v.Key != "" {
		req.Header.Set("Authorization", "Bearer "+v.Key)
	}
	resp, err := v.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("speech service answered %d", resp.StatusCode)
	}
	var out struct {
		Text string `json:"text"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return "", errors.New("speech service sent an unreadable reply")
	}
	return strings.TrimSpace(out.Text), nil
}

func (s *Server) registerVoice(api func(string, string, func(http.ResponseWriter, *http.Request, Session))) {
	api("POST /api/voice/transcribe", "", s.handleTranscribe)
}

func (s *Server) handleTranscribe(w http.ResponseWriter, r *http.Request, sess Session) {
	if s.voice.mode() != "server" {
		jsonErr(w, 404, "voice transcription isn't set up on this server")
		return
	}
	if !s.askLimit.allow("voice|" + sess.UserID) {
		jsonErr(w, 429, "too many requests; wait a minute")
		return
	}
	if err := r.ParseMultipartForm(maxVoiceBytes); err != nil {
		jsonErr(w, 413, "recording too long")
		return
	}
	f, hdr, err := r.FormFile("audio")
	if err != nil {
		jsonErr(w, 400, "no audio")
		return
	}
	defer f.Close()
	audio, _ := io.ReadAll(io.LimitReader(f, maxVoiceBytes+1))
	if len(audio) > maxVoiceBytes {
		jsonErr(w, 413, "recording too long")
		return
	}
	declared := strings.TrimSpace(strings.SplitN(hdr.Header.Get("Content-Type"), ";", 2)[0])
	ext, ok := sniffAudio(audio)
	if _, known := voiceTypes[declared]; !ok || !known {
		jsonErr(w, 415, "not an audio recording")
		return
	}
	var ledgers []books.Ledger
	if co := r.FormValue("company"); co != "" {
		_ = s.scoped(r.Context(), sess.TenantID, func(tx pgx.Tx) error {
			ledgers, err = books.Ledgers(r.Context(), tx, co)
			return err
		})
	}
	text, err := s.voice.transcribe(r.Context(), audio, ext, r.FormValue("lang"), voicePrompt(ledgers))
	if err != nil {
		s.log.Warn("transcribe", "err", err)
		jsonErr(w, 502, "couldn't turn the recording into text; try again or type it")
		return
	}
	jsonOut(w, map[string]any{"text": text})
}
