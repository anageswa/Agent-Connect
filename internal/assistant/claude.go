package assistant

import (
	"context"
	"fmt"
	"strings"
	"time"

	"agentlayer/internal/telemetry"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
)

// Models. The analysis model defaults to Claude Opus 5.5 at low effort; the
// classifier/extractor is Claude Haiku 5.5, used only for short structured
// tasks where a small model is reliable.
type Models struct {
	Analysis   string
	Classifier string
	Vision     string // reads bills (images/PDFs)
}

var DefaultModels = Models{Analysis: "claude-opus-5-5", Classifier: "claude-haiku-5-5", Vision: "claude-opus-5-5"}

// price per million tokens (USD). Cache writes (5-minute TTL) are billed at
// 1.25x input. Haiku 5.5's cache-read price is not in our table; 10% of
// input is assumed. Treat all costs shown as estimates.
type price struct{ in, out, cacheRead float64 }

var prices = map[string]price{
	"claude-opus-5-5":   {4, 20, 0.20},
	"claude-sonnet-5-5": {2, 10, 0.10},
	"claude-haiku-5-5":  {0.10, 0.50, 0.01},
	"claude-fable-5-2":  {8, 40, 0.20},
}

// Cost is what one answer consumed. It is recorded for every answer (for
// budgets and margins) but only shown when the tenant or operator enables it.
type Cost struct {
	Calls        int     `json:"calls"`
	InputTokens  int64   `json:"input_tokens"`
	CacheRead    int64   `json:"cache_read_tokens"`
	CacheWrite   int64   `json:"cache_write_tokens"`
	OutputTokens int64   `json:"output_tokens"`
	USD          float64 `json:"usd"`
	Model        string  `json:"model,omitempty"`
}

func (c *Cost) add(model string, u anthropic.BetaUsage) {
	p, ok := prices[model]
	if !ok {
		p = prices["claude-opus-5-5"]
	}
	c.Calls++
	c.Model = model
	c.InputTokens += u.InputTokens
	c.CacheRead += u.CacheReadInputTokens
	c.CacheWrite += u.CacheCreationInputTokens
	c.OutputTokens += u.OutputTokens
	c.USD += (float64(u.InputTokens)*p.in + float64(u.CacheReadInputTokens)*p.cacheRead +
		float64(u.CacheCreationInputTokens)*p.in*1.25 + float64(u.OutputTokens)*p.out) / 1e6
}

type Claude struct {
	client anthropic.Client
	Models Models
}

// NewClaude returns nil when no API key is configured; callers then run in
// rules-only mode (most questions still get an answer, at zero AI cost).
func NewClaude(apiKey string, m Models) *Claude {
	if strings.TrimSpace(apiKey) == "" {
		return nil
	}
	return &Claude{client: anthropic.NewClient(option.WithAPIKey(apiKey), option.WithMaxRetries(2)), Models: m}
}

// call sends one request. Opus/Sonnet/Fable requests carry the server-side
// refusal fallback so a policy decline is retried on a fallback model.
func (c *Claude) call(ctx context.Context, p anthropic.BetaMessageNewParams, cost *Cost) (*anthropic.BetaMessage, error) {
	if strings.HasPrefix(p.Model, "claude-opus") || strings.HasPrefix(p.Model, "claude-sonnet") || strings.HasPrefix(p.Model, "claude-fable") {
		p.Fallbacks = anthropic.BetaFallbacksParamOfDefault()
		p.Betas = append(p.Betas, anthropic.AnthropicBetaServerSideFallback2026_07_01)
	}
	start, before := time.Now(), cost.USD
	msg, err := c.client.Beta.Messages.New(ctx, p)
	if err != nil {
		telemetry.Generation(ctx, "claude", p.Model, start, telemetry.Usage{}, 0, err)
		return nil, fmt.Errorf("claude: %w", err)
	}
	cost.add(p.Model, msg.Usage)
	telemetry.Generation(ctx, "claude", p.Model, start, telemetry.Usage{Input: msg.Usage.InputTokens, Output: msg.Usage.OutputTokens,
		CacheRead: msg.Usage.CacheReadInputTokens, CacheWrite: msg.Usage.CacheCreationInputTokens}, cost.USD-before, nil)
	return msg, nil
}

func textOf(m *anthropic.BetaMessage) string {
	var b strings.Builder
	for _, blk := range m.Content {
		if t, ok := blk.AsAny().(anthropic.BetaTextBlock); ok {
			b.WriteString(t.Text)
		}
	}
	return strings.TrimSpace(b.String())
}
