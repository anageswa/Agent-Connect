package assistant

import (
	"context"
	"fmt"
	"time"

	"agentlayer/internal/llm"
	"agentlayer/internal/telemetry"
)

// The AI behind each job (sorting questions, open-ended analysis, reading
// bills) is configured per role in package llm: Claude by default, or any
// OpenAI-compatible provider. A nil *llm.Set means rules-only mode: most
// questions still get an answer, at zero AI cost.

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

func (c *Cost) add(m llm.Model, u llm.Usage) {
	c.Calls++
	c.Model = m.ID
	c.InputTokens += u.Input
	c.CacheRead += u.CacheRead
	c.CacheWrite += u.CacheWrite
	c.OutputTokens += u.Output
	c.USD += m.Cost(u)
}

// call sends one request to the model configured for role.
func (a *Assistant) call(ctx context.Context, role llm.Role, req llm.Request, cost *Cost) (llm.Response, error) {
	m := a.AI.For(role)
	start, before := time.Now(), cost.USD
	resp, err := m.Provider.Complete(ctx, m.ID, req)
	if err != nil {
		telemetry.Generation(ctx, m.Provider.Name(), m.ID, start, telemetry.Usage{}, 0, err)
		return resp, fmt.Errorf("%s: %w", m.Provider.Name(), err)
	}
	cost.add(m, resp.Usage)
	telemetry.Generation(ctx, m.Provider.Name(), m.ID, start, telemetry.Usage{Input: resp.Usage.Input, Output: resp.Usage.Output,
		CacheRead: resp.Usage.CacheRead, CacheWrite: resp.Usage.CacheWrite}, cost.USD-before, nil)
	return resp, nil
}
