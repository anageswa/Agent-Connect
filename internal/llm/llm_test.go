package llm

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func env(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func TestResolveDefaultsNeedAnthropicKey(t *testing.T) {
	s, off, err := Resolve(Config{}, Defaults, env(nil))
	if err != nil || s != nil || !strings.Contains(off, "ANTHROPIC_API_KEY") {
		t.Fatalf("no key should mean AI off: %v %q %v", s, off, err)
	}
	s, _, err = Resolve(Config{}, Defaults, env(map[string]string{"ANTHROPIC_API_KEY": "k"}))
	if err != nil || s == nil || s.Analysis.ID != "claude-opus-5-5" || s.Classifier.Provider.Name() != "anthropic" {
		t.Fatalf("defaults: %+v %v", s, err)
	}
	if s.Analysis.Price.CacheWrite != 5 {
		t.Fatalf("built-in price: %+v", s.Analysis.Price)
	}
}

func TestResolveMixedProviders(t *testing.T) {
	dir := t.TempDir()
	keyFile := filepath.Join(dir, "or_key")
	if err := os.WriteFile(keyFile, []byte("sk-or-test\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := ParseConfig(`{
	  "providers": {"openrouter": {"key_file": "` + keyFile + `"}, "local": {"type": "openai", "base_url": "http://127.0.0.1:8000/v1"}},
	  "classifier": {"provider": "openrouter", "model": "google/gemini-2.5-flash", "price": {"in": 0.3, "out": 2.5, "cache_read": 0.075}},
	  "analysis": {"provider": "anthropic", "model": "claude-sonnet-5-5"},
	  "vision": {"provider": "local", "model": "qwen2.5-vl", "price": {"in": 0, "out": 0}}
	}`)
	if err != nil {
		t.Fatal(err)
	}
	s, off, err := Resolve(cfg, Defaults, env(map[string]string{"ANTHROPIC_API_KEY": "k"}))
	if err != nil || s == nil {
		t.Fatalf("resolve: %v %q", err, off)
	}
	if s.Classifier.Label() != "openrouter:google/gemini-2.5-flash" || s.Analysis.Label() != "anthropic:claude-sonnet-5-5" || s.Vision.Label() != "local:qwen2.5-vl" {
		t.Fatalf("labels: %v", s.Describe())
	}
	if p := s.Classifier.Provider.(*OpenAI); p.apiKey != "sk-or-test" || p.baseURL != "https://openrouter.ai/api/v1" {
		t.Fatalf("openrouter built-in not kept: %+v", p)
	}
	if s.Classifier.Price.CacheWrite != 0.3 {
		t.Fatalf("OpenAI-style cache writes cost input price: %+v", s.Classifier.Price)
	}
}

func TestResolveErrors(t *testing.T) {
	for _, tc := range []struct{ cfg, want string }{
		{`{"analysis": {"provider": "nope", "model": "x"}}`, "unknown provider"},
		{`{"analysis": {"provider": "openrouter", "model": "some/model"}}`, "needs a \"price\""},
		{`{"providers": {"x": {"type": "openai"}}, "analysis": {"provider": "x", "model": "m", "price": {"in": 1, "out": 1}}}`, "base_url"},
		{`{"analysis": {"provider": "anthropic", "model": "claude-opus-5-5"}, "typo": 1}`, "unknown field"},
	} {
		cfg, err := ParseConfig(tc.cfg)
		if err == nil {
			_, _, err = Resolve(cfg, Defaults, env(map[string]string{"ANTHROPIC_API_KEY": "k", "OPENROUTER_API_KEY": "k"}))
		}
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: got %v, want %q", tc.cfg, err, tc.want)
		}
	}
}

func TestJSONText(t *testing.T) {
	for in, want := range map[string]string{
		`{"a":1}`:                         `{"a":1}`,
		"```json\n{\"a\":1}\n```":         `{"a":1}`,
		"Here you go: {\"a\":{\"b\":2}}.": `{"a":{"b":2}}`,
	} {
		if got := JSONText(in); got != want {
			t.Errorf("JSONText(%q) = %q", in, got)
		}
	}
}

// A fake OpenAI-compatible server: the first call asks for a tool, the second
// answers. It checks what the client sends on each.
func TestOpenAIToolLoop(t *testing.T) {
	var calls []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer sk-test" {
			t.Errorf("request %s auth %q", r.URL.Path, r.Header.Get("Authorization"))
		}
		b, _ := io.ReadAll(r.Body)
		var body map[string]any
		_ = json.Unmarshal(b, &body)
		calls = append(calls, body)
		if len(calls) == 1 {
			io.WriteString(w, `{"choices":[{"finish_reason":"tool_calls","message":{"role":"assistant","content":null,"reasoning":"look it up",
				"tool_calls":[{"id":"call_1","type":"function","function":{"name":"get_cash_position","arguments":"{\"as_of\":\"2026-12-01\"}"}}]}}],
				"usage":{"prompt_tokens":1200,"completion_tokens":40,"prompt_tokens_details":{"cached_tokens":1000}}}`)
			return
		}
		io.WriteString(w, `{"choices":[{"finish_reason":"stop","message":{"role":"assistant","content":"Cash is ₹65 lakh."}}],
			"usage":{"prompt_tokens":1500,"completion_tokens":20}}`)
	}))
	defer srv.Close()
	p := NewOpenAI("test", srv.URL+"/v1", "sk-test", nil)
	m := Model{Provider: p, ID: "some/model", Price: Price{In: 1, Out: 2, CacheRead: 0.1, CacheWrite: 1}}
	req := Request{System: "sys", MaxTokens: 100, Messages: []Message{UserText("cash?")},
		Tools: []Tool{{Name: "get_cash_position", Description: "cash", Properties: map[string]any{"as_of": map[string]any{"type": "string"}}}}}

	r1, err := p.Complete(context.Background(), m.ID, req)
	if err != nil || len(r1.ToolCalls) != 1 || r1.ToolCalls[0].Input != `{"as_of":"2026-12-01"}` {
		t.Fatalf("first reply: %+v %v", r1, err)
	}
	if r1.Usage.Input != 200 || r1.Usage.CacheRead != 1000 || r1.Usage.Output != 40 {
		t.Fatalf("usage: %+v", r1.Usage)
	}
	if got := m.Cost(r1.Usage); got < 0.00037 || got > 0.00039 { // (200*1 + 1000*0.1 + 40*2)/1e6
		t.Fatalf("cost %v", got)
	}
	req.Messages = append(req.Messages, r1.Message, Message{Role: "user", ToolResults: []ToolResult{{ID: "call_1", Content: `{"total":6500000}`}}})
	req.NoMoreTools = true
	r2, err := p.Complete(context.Background(), m.ID, req)
	if err != nil || r2.Text != "Cash is ₹65 lakh." || len(r2.ToolCalls) != 0 {
		t.Fatalf("second reply: %+v %v", r2, err)
	}

	sent := calls[1]
	if sent["tool_choice"] != "none" || sent["max_tokens"] != float64(100) {
		t.Fatalf("second request: tool_choice %v max_tokens %v", sent["tool_choice"], sent["max_tokens"])
	}
	msgs := sent["messages"].([]any)
	if len(msgs) != 4 {
		t.Fatalf("want system, user, assistant, tool; got %d", len(msgs))
	}
	asst := msgs[2].(map[string]any)
	if asst["reasoning"] != "look it up" { // the provider's own assistant turn goes back unchanged
		t.Fatalf("assistant turn not passed back raw: %v", asst)
	}
	if tool := msgs[3].(map[string]any); tool["role"] != "tool" || tool["tool_call_id"] != "call_1" {
		t.Fatalf("tool result: %v", tool)
	}
}

func TestOpenAISchemaAndAttachments(t *testing.T) {
	var body map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		io.WriteString(w, "{\"choices\":[{\"finish_reason\":\"stop\",\"message\":{\"content\":\"```json\\n{\\\"total\\\": 100}\\n```\"}}],\"usage\":{}}")
	}))
	defer srv.Close()
	p := NewOpenAI("test", srv.URL, "", nil)
	schema := map[string]any{"type": "object", "additionalProperties": false, "required": []string{"total"},
		"properties": map[string]any{"total": map[string]any{"type": "number"}}}
	r, err := p.Complete(context.Background(), "m", Request{MaxTokens: 50, Schema: schema, SchemaName: "bill",
		Messages: []Message{{Role: "user", Text: "read it", Attachments: []Attachment{
			{Name: "a.pdf", MIME: "application/pdf", Data: []byte("%PDF")}, {MIME: "image/png", Data: []byte{1, 2}}}}}})
	if err != nil || JSONText(r.Text) != `{"total": 100}` {
		t.Fatalf("reply %+v %v", r, err)
	}
	rf := body["response_format"].(map[string]any)["json_schema"].(map[string]any)
	if rf["name"] != "bill" || rf["strict"] != true {
		t.Fatalf("response_format: %v", rf)
	}
	parts := body["messages"].([]any)[0].(map[string]any)["content"].([]any)
	if parts[0].(map[string]any)["type"] != "file" || parts[1].(map[string]any)["type"] != "image_url" || parts[2].(map[string]any)["type"] != "text" {
		t.Fatalf("parts: %v", parts)
	}
	if !strings.HasPrefix(parts[1].(map[string]any)["image_url"].(map[string]any)["url"].(string), "data:image/png;base64,") {
		t.Fatal("image not sent as a data URL")
	}
}

func TestOpenAIRetriesThenReportsErrors(t *testing.T) {
	n := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n++
		if n == 1 {
			w.WriteHeader(503)
			return
		}
		if n == 2 {
			io.WriteString(w, `{"choices":[{"finish_reason":"content_filter","message":{"content":""}}],"usage":{}}`)
			return
		}
		w.WriteHeader(400)
		io.WriteString(w, `{"error":{"message":"bad model"}}`)
	}))
	defer srv.Close()
	p := NewOpenAI("test", srv.URL, "", nil)
	r, err := p.Complete(context.Background(), "m", Request{MaxTokens: 10, Messages: []Message{UserText("hi")}})
	if err != nil || !r.Refused || n != 2 {
		t.Fatalf("retry after 503 then refusal: %+v %v (calls %d)", r, err, n)
	}
	if _, err := p.Complete(context.Background(), "m", Request{MaxTokens: 10, Messages: []Message{UserText("hi")}}); err == nil || !strings.Contains(err.Error(), "400") {
		t.Fatalf("400 should fail at once: %v", err)
	}
}
