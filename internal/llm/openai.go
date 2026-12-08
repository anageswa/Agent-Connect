package llm

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// OpenAI sends requests to any OpenAI-compatible /chat/completions endpoint:
// OpenAI, OpenRouter, Gemini's OpenAI endpoint, DeepSeek, Groq, Together,
// vLLM, Ollama and others.
type OpenAI struct {
	name, baseURL, apiKey string
	headers               map[string]string
	http                  *http.Client
}

func NewOpenAI(name, baseURL, apiKey string, headers map[string]string) *OpenAI {
	return &OpenAI{name: name, baseURL: strings.TrimRight(baseURL, "/"), apiKey: apiKey, headers: headers,
		http: &http.Client{Timeout: 180 * time.Second}}
}

func (p *OpenAI) Name() string { return p.name }

func rawJSON(s string) json.RawMessage {
	if strings.TrimSpace(s) == "" {
		return json.RawMessage("{}")
	}
	return json.RawMessage(s)
}

type oaToolCall struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

func (p *OpenAI) Complete(ctx context.Context, model string, req Request) (Response, error) {
	body := map[string]any{"model": model, "messages": p.messages(req)}
	// OpenAI's own API wants max_completion_tokens (its reasoning models reject
	// max_tokens); every other compatible server still reads max_tokens.
	if u, err := url.Parse(p.baseURL); err == nil && u.Host == "api.openai.com" {
		body["max_completion_tokens"] = req.MaxTokens
	} else {
		body["max_tokens"] = req.MaxTokens
	}
	if len(req.Tools) > 0 {
		var tools []map[string]any
		for _, t := range req.Tools {
			props := t.Properties
			if props == nil {
				props = map[string]any{}
			}
			params := map[string]any{"type": "object", "properties": props}
			if len(t.Required) > 0 {
				params["required"] = t.Required
			}
			tools = append(tools, map[string]any{"type": "function", "function": map[string]any{
				"name": t.Name, "description": t.Description, "parameters": params}})
		}
		body["tools"] = tools
		if req.NoMoreTools {
			body["tool_choice"] = "none"
		}
	}
	if req.Schema != nil {
		name := req.SchemaName
		if name == "" {
			name = "answer"
		}
		// Strict mode needs a closed schema (additionalProperties false, every
		// property required), which all of the assistant's schemas are.
		strict := req.Schema["additionalProperties"] == false
		body["response_format"] = map[string]any{"type": "json_schema", "json_schema": map[string]any{
			"name": name, "schema": req.Schema, "strict": strict}}
	}

	raw, err := json.Marshal(body)
	if err != nil {
		return Response{}, err
	}
	var res struct {
		Choices []struct {
			Message      json.RawMessage `json:"message"`
			FinishReason string          `json:"finish_reason"`
		} `json:"choices"`
		Usage struct {
			PromptTokens        int64 `json:"prompt_tokens"`
			CompletionTokens    int64 `json:"completion_tokens"`
			PromptTokensDetails struct {
				CachedTokens     int64 `json:"cached_tokens"`
				CacheWriteTokens int64 `json:"cache_write_tokens"`
			} `json:"prompt_tokens_details"`
		} `json:"usage"`
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := p.post(ctx, raw, &res); err != nil {
		return Response{}, err
	}
	if res.Error != nil {
		return Response{}, fmt.Errorf("%s", res.Error.Message)
	}
	if len(res.Choices) == 0 {
		return Response{}, fmt.Errorf("no reply")
	}
	var m struct {
		Content   any          `json:"content"`
		Refusal   string       `json:"refusal"`
		ToolCalls []oaToolCall `json:"tool_calls"`
	}
	if err := json.Unmarshal(res.Choices[0].Message, &m); err != nil {
		return Response{}, fmt.Errorf("unreadable reply: %w", err)
	}
	u := res.Usage
	out := Response{
		Text:    strings.TrimSpace(contentText(m.Content)),
		Refused: m.Refusal != "" || res.Choices[0].FinishReason == "content_filter",
		Usage: Usage{Input: u.PromptTokens - u.PromptTokensDetails.CachedTokens - u.PromptTokensDetails.CacheWriteTokens,
			CacheRead: u.PromptTokensDetails.CachedTokens, CacheWrite: u.PromptTokensDetails.CacheWriteTokens, Output: u.CompletionTokens},
	}
	for _, tc := range m.ToolCalls {
		out.ToolCalls = append(out.ToolCalls, ToolCall{ID: tc.ID, Name: tc.Function.Name, Input: tc.Function.Arguments})
	}
	out.Message = Message{Role: "assistant", Text: out.Text, ToolCalls: out.ToolCalls, raw: res.Choices[0].Message, rawFrom: p.name}
	return out, nil
}

// contentText reads a message's content, which is a string on most servers
// and a list of parts on a few.
func contentText(c any) string {
	switch v := c.(type) {
	case string:
		return v
	case []any:
		var b strings.Builder
		for _, part := range v {
			if m, ok := part.(map[string]any); ok {
				if t, ok := m["text"].(string); ok {
					b.WriteString(t)
				}
			}
		}
		return b.String()
	}
	return ""
}

func (p *OpenAI) messages(req Request) []any {
	var out []any
	if req.System != "" {
		out = append(out, map[string]any{"role": "system", "content": req.System})
	}
	for _, m := range req.Messages {
		if m.Role == "assistant" {
			if raw, ok := m.raw.(json.RawMessage); ok && m.rawFrom == p.name {
				out = append(out, raw) // keeps reasoning fields some servers need back
				continue
			}
			msg := map[string]any{"role": "assistant", "content": m.Text}
			if len(m.ToolCalls) > 0 {
				var calls []map[string]any
				for _, tc := range m.ToolCalls {
					calls = append(calls, map[string]any{"id": tc.ID, "type": "function",
						"function": map[string]any{"name": tc.Name, "arguments": tc.Input}})
				}
				msg["tool_calls"] = calls
			}
			out = append(out, msg)
			continue
		}
		for _, r := range m.ToolResults {
			content := r.Content
			if r.IsError {
				content = "error: " + strings.TrimPrefix(content, "error: ")
			}
			out = append(out, map[string]any{"role": "tool", "tool_call_id": r.ID, "content": content})
		}
		if len(m.Attachments) == 0 {
			if m.Text != "" {
				out = append(out, map[string]any{"role": "user", "content": m.Text})
			}
			continue
		}
		var parts []map[string]any
		for _, a := range m.Attachments {
			uri := "data:" + a.MIME + ";base64," + base64.StdEncoding.EncodeToString(a.Data)
			if a.MIME == "application/pdf" {
				name := a.Name
				if name == "" {
					name = "document.pdf"
				}
				parts = append(parts, map[string]any{"type": "file", "file": map[string]any{"filename": name, "file_data": uri}})
			} else {
				parts = append(parts, map[string]any{"type": "image_url", "image_url": map[string]any{"url": uri}})
			}
		}
		if m.Text != "" {
			parts = append(parts, map[string]any{"type": "text", "text": m.Text})
		}
		out = append(out, map[string]any{"role": "user", "content": parts})
	}
	return out
}

// post sends the request, retrying twice on rate limits and server errors.
func (p *OpenAI) post(ctx context.Context, body []byte, out any) error {
	var last error
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(time.Duration(attempt*attempt) * time.Second):
			}
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.baseURL+"/chat/completions", bytes.NewReader(body))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/json")
		if p.apiKey != "" {
			req.Header.Set("Authorization", "Bearer "+p.apiKey)
		}
		for k, v := range p.headers {
			req.Header.Set(k, v)
		}
		resp, err := p.http.Do(req)
		if err != nil {
			last = err
			continue
		}
		data, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		resp.Body.Close()
		if err != nil {
			last = err
			continue
		}
		if resp.StatusCode == 429 || resp.StatusCode >= 500 {
			last = fmt.Errorf("HTTP %d: %s", resp.StatusCode, snippet(data))
			continue
		}
		if resp.StatusCode >= 400 {
			return fmt.Errorf("HTTP %d: %s", resp.StatusCode, snippet(data))
		}
		return json.Unmarshal(data, out)
	}
	return last
}

func snippet(b []byte) string {
	s := strings.TrimSpace(string(b))
	if len(s) > 300 {
		s = s[:300] + "…"
	}
	return s
}
