// Package llm is the one place the app talks to an AI model. The assistant
// describes what it needs (a system prompt, messages, read-only tools, a JSON
// shape, an attached bill) and a Provider turns that into one vendor's API.
//
// Two providers exist:
//   - "anthropic": Claude through Anthropic's own API (prompt caching,
//     effort, refusal fallbacks, structured outputs).
//   - "openai": any OpenAI-compatible /chat/completions endpoint, which
//     covers OpenAI, OpenRouter, Google Gemini, DeepSeek, Groq, Together,
//     and self-hosted servers such as vLLM and Ollama.
//
// Each of the three jobs (classifier, analysis, vision) picks its own
// provider and model, so a cheap model can sort questions while a strong one
// answers the hard ones. See config.go.
package llm

import (
	"context"
	"strings"
)

// Role is one job the assistant gives a model.
type Role string

const (
	Classifier Role = "classifier" // short structured tasks: sort a question, parse a note or an alert
	Analysis   Role = "analysis"   // open-ended questions answered with read-only report tools
	Vision     Role = "vision"     // reads bills from images and PDFs
)

var Roles = []Role{Classifier, Analysis, Vision}

// Attachment is a file sent with a user message (a bill photo or PDF).
type Attachment struct {
	Name string
	MIME string // image/jpeg, image/png, image/webp, image/gif or application/pdf
	Data []byte
}

// ToolCall is the model asking to run one tool. Input is raw JSON.
type ToolCall struct {
	ID, Name, Input string
}

// ToolResult answers one ToolCall.
type ToolResult struct {
	ID, Content string
	IsError     bool
}

// Message is one turn of a conversation.
type Message struct {
	Role        string // "user" or "assistant"
	Text        string
	Attachments []Attachment
	ToolCalls   []ToolCall   // assistant turns
	ToolResults []ToolResult // user turns that answer tool calls

	// The provider's own copy of an assistant turn. It keeps what the neutral
	// fields can't hold (Claude's thinking blocks, reasoning details), and is
	// sent back unchanged when the same provider continues the conversation.
	raw     any
	rawFrom string
}

func UserText(s string) Message      { return Message{Role: "user", Text: s} }
func AssistantText(s string) Message { return Message{Role: "assistant", Text: s} }

// Tool is a read-only function the model may call.
type Tool struct {
	Name, Description string
	Properties        map[string]any
	Required          []string
}

// Request is everything one model call needs.
type Request struct {
	System      string
	Messages    []Message
	Tools       []Tool
	NoMoreTools bool           // tools stay visible but the model must answer now
	Schema      map[string]any // when set, the reply must be one JSON object of this shape
	SchemaName  string
	MaxTokens   int
	Light       bool // a short structured task: least reasoning the model allows
	Cache       bool // reuse the system prompt, tools and history across calls where the provider supports it
}

// Usage counts tokens. Input excludes tokens read from or written to a cache.
type Usage struct {
	Input, CacheRead, CacheWrite, Output int64
}

// Response is one model reply.
type Response struct {
	Text      string
	ToolCalls []ToolCall // non-empty when the model wants tools run before it answers
	Refused   bool       // the provider declined on policy grounds
	Usage     Usage
	Message   Message // the assistant turn, ready to append to Messages
}

// Provider sends a Request to one vendor's API.
type Provider interface {
	Name() string
	Complete(ctx context.Context, model string, req Request) (Response, error)
}

// Price is US dollars per million tokens.
type Price struct {
	In         float64 `json:"in"`
	Out        float64 `json:"out"`
	CacheRead  float64 `json:"cache_read"`
	CacheWrite float64 `json:"cache_write"`
}

// Model is a provider plus a model id and its price.
type Model struct {
	Provider Provider
	ID       string
	Price    Price
}

// Cost is the dollar cost of one call's usage.
func (m Model) Cost(u Usage) float64 {
	p := m.Price
	return (float64(u.Input)*p.In + float64(u.CacheRead)*p.CacheRead +
		float64(u.CacheWrite)*p.CacheWrite + float64(u.Output)*p.Out) / 1e6
}

// Label is "provider/model" for logs.
func (m Model) Label() string { return m.Provider.Name() + ":" + m.ID }

// JSONText returns the JSON object in a model's reply. Models without strict
// structured output sometimes wrap it in a code fence or add a sentence.
func JSONText(s string) string {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "{") && strings.HasSuffix(s, "}") {
		return s
	}
	i, j := strings.Index(s, "{"), strings.LastIndex(s, "}")
	if i >= 0 && j > i {
		return s[i : j+1]
	}
	return s
}
