package web

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"agentlayer/internal/books"
)

func TestSniffAudio(t *testing.T) {
	for _, c := range []struct {
		b   []byte
		ext string
	}{
		{[]byte{0x1a, 0x45, 0xdf, 0xa3, 1, 2}, "webm"},
		{[]byte("OggS\x00\x02"), "ogg"},
		{[]byte("RIFF\x00\x00\x00\x00WAVEfmt "), "wav"},
		{[]byte("\x00\x00\x00\x20ftypM4A "), "mp4"},
		{[]byte("ID3\x04"), "mp3"},
	} {
		if ext, ok := sniffAudio(c.b); !ok || ext != c.ext {
			t.Errorf("%q: got %q %v, want %q", c.b[:4], ext, ok, c.ext)
		}
	}
	for _, b := range [][]byte{[]byte("<html>"), []byte("%PDF-1.7"), {0x89, 'P', 'N', 'G'}, nil} {
		if _, ok := sniffAudio(b); ok {
			t.Errorf("%q accepted as audio", b)
		}
	}
}

func TestVoicePromptUsesPartyLedgers(t *testing.T) {
	p := voicePrompt([]books.Ledger{{Name: "Sharma Traders", Group: "Sundry Debtors"}, {Name: "Om Logistics", Group: "Sundry Creditors"},
		{Name: "HDFC Bank Current A/c", Group: "Bank Accounts"}, {Name: "Office Rent", Group: "Indirect Expenses"}})
	for _, want := range []string{"Sharma Traders", "Om Logistics", "HDFC Bank Current A/c"} {
		if !strings.Contains(p, want) {
			t.Errorf("prompt misses %q: %s", want, p)
		}
	}
	if strings.Contains(p, "Office Rent") {
		t.Error("expense ledgers aren't needed in the prompt")
	}
	var many []books.Ledger
	for i := 0; i < 500; i++ {
		many = append(many, books.Ledger{Name: "Some Long Customer Name Pvt Ltd", Group: "Sundry Debtors"})
	}
	if len(voicePrompt(many)) > 800 {
		t.Error("prompt not capped")
	}
}

func TestTranscribeSpeaksOpenAIAPI(t *testing.T) {
	var got map[string]string
	var file []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/audio/transcriptions" || r.Header.Get("Authorization") != "Bearer k1" {
			w.WriteHeader(401)
			return
		}
		_ = r.ParseMultipartForm(1 << 20)
		got = map[string]string{}
		for k, v := range r.MultipartForm.Value {
			got[k] = v[0]
		}
		f, h, _ := r.FormFile("file")
		file, _ = io.ReadAll(f)
		got["filename"] = h.Filename
		_, _ = w.Write([]byte(`{"text":"  Sharma Traders எவ்வளவு பாக்கி?  "}`))
	}))
	defer srv.Close()
	v := &voiceConfig{URL: srv.URL, Model: "m1", Key: "k1", client: srv.Client()}
	text, err := v.transcribe(context.Background(), []byte("OggS-audio"), "ogg", "ta", "Parties: Sharma Traders")
	if err != nil || text != "Sharma Traders எவ்வளவு பாக்கி?" {
		t.Fatalf("got %q %v", text, err)
	}
	if got["model"] != "m1" || got["language"] != "ta" || got["prompt"] != "Parties: Sharma Traders" || got["filename"] != "speech.ogg" || string(file) != "OggS-audio" {
		t.Errorf("request fields %v", got)
	}
	if _, err := v.transcribe(context.Background(), []byte("x"), "ogg", "xx", ""); err != nil {
		t.Fatal(err)
	}
	if _, ok := got["language"]; ok {
		t.Error("unknown language passed through")
	}
	v.Key = "wrong"
	if _, err := v.transcribe(context.Background(), []byte("x"), "ogg", "en", ""); err == nil {
		t.Error("error status not reported")
	}
}

func TestVoiceMode(t *testing.T) {
	if (*voiceConfig)(nil).mode() != "off" || (&voiceConfig{URL: "http://x"}).mode() != "server" ||
		(&voiceConfig{Browser: true}).mode() != "browser" || (&voiceConfig{}).mode() != "off" {
		t.Error("mode")
	}
}
