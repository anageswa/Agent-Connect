package llm

import (
	"context"
	"encoding/base64"
	"strings"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
)

// Anthropic sends requests to Claude through Anthropic's API.
type Anthropic struct {
	name   string
	client anthropic.Client
}

func NewAnthropic(name, apiKey, baseURL string) *Anthropic {
	opts := []option.RequestOption{option.WithAPIKey(apiKey), option.WithMaxRetries(2)}
	if baseURL != "" {
		opts = append(opts, option.WithBaseURL(baseURL))
	}
	return &Anthropic{name: name, client: anthropic.NewClient(opts...)}
}

func (p *Anthropic) Name() string { return p.name }

func (p *Anthropic) Complete(ctx context.Context, model string, req Request) (Response, error) {
	params := anthropic.BetaMessageNewParams{
		Model:        anthropic.Model(model),
		MaxTokens:    int64(req.MaxTokens),
		OutputConfig: anthropic.BetaOutputConfigParam{Effort: anthropic.BetaOutputConfigEffortLow},
	}
	if req.System != "" {
		sys := anthropic.BetaTextBlockParam{Text: req.System}
		if req.Cache {
			sys.CacheControl = anthropic.NewBetaCacheControlEphemeralParam()
		}
		params.System = []anthropic.BetaTextBlockParam{sys}
	}
	if req.Cache && len(req.Tools) > 0 {
		params.CacheControl = anthropic.NewBetaCacheControlEphemeralParam() // also cache the growing tool-loop history
	}
	// Haiku may skip thinking for short structured tasks; Opus and Sonnet 5.5
	// reject disabled thinking, so they rely on low effort alone.
	if req.Light && strings.HasPrefix(model, "claude-haiku") {
		params.Thinking = anthropic.BetaThinkingConfigParamUnion{OfDisabled: &anthropic.BetaThinkingConfigDisabledParam{}}
	}
	if req.Schema != nil {
		params.OutputConfig.Format = anthropic.BetaJSONOutputFormatParam{Schema: req.Schema}
	}
	for _, t := range req.Tools {
		params.Tools = append(params.Tools, anthropic.BetaToolUnionParam{OfTool: &anthropic.BetaToolParam{
			Name:        t.Name,
			Description: anthropic.String(t.Description),
			InputSchema: anthropic.BetaToolInputSchemaParam{Properties: t.Properties, Required: t.Required},
		}})
	}
	if req.NoMoreTools && len(req.Tools) > 0 {
		params.ToolChoice = anthropic.BetaToolChoiceUnionParam{OfNone: &anthropic.BetaToolChoiceNoneParam{}}
	}
	for _, m := range req.Messages {
		params.Messages = append(params.Messages, p.message(m))
	}
	// A policy decline on the larger models is re-served by a fallback model.
	if strings.HasPrefix(model, "claude-opus") || strings.HasPrefix(model, "claude-sonnet") || strings.HasPrefix(model, "claude-fable") {
		params.Fallbacks = anthropic.BetaFallbacksParamOfDefault()
		params.Betas = append(params.Betas, anthropic.AnthropicBetaServerSideFallback2026_07_01)
	}

	msg, err := p.client.Beta.Messages.New(ctx, params)
	if err != nil {
		return Response{}, err
	}
	out := Response{
		Refused: msg.StopReason == anthropic.BetaStopReasonRefusal,
		Usage: Usage{Input: msg.Usage.InputTokens, CacheRead: msg.Usage.CacheReadInputTokens,
			CacheWrite: msg.Usage.CacheCreationInputTokens, Output: msg.Usage.OutputTokens},
	}
	var text strings.Builder
	for _, blk := range msg.Content {
		switch b := blk.AsAny().(type) {
		case anthropic.BetaTextBlock:
			text.WriteString(b.Text)
		case anthropic.BetaToolUseBlock:
			if msg.StopReason == anthropic.BetaStopReasonToolUse {
				out.ToolCalls = append(out.ToolCalls, ToolCall{ID: b.ID, Name: b.Name, Input: b.JSON.Input.Raw()})
			}
		}
	}
	out.Text = strings.TrimSpace(text.String())
	out.Message = Message{Role: "assistant", Text: out.Text, ToolCalls: out.ToolCalls, raw: msg.ToParam(), rawFrom: p.name}
	return out, nil
}

func (p *Anthropic) message(m Message) anthropic.BetaMessageParam {
	if m.Role == "assistant" {
		if raw, ok := m.raw.(anthropic.BetaMessageParam); ok && m.rawFrom == p.name {
			return raw // keeps thinking blocks, which Claude needs back unchanged
		}
		var blocks []anthropic.BetaContentBlockParamUnion
		if m.Text != "" {
			blocks = append(blocks, anthropic.NewBetaTextBlock(m.Text))
		}
		for _, tc := range m.ToolCalls {
			blocks = append(blocks, anthropic.NewBetaToolUseBlock(tc.ID, rawJSON(tc.Input), tc.Name))
		}
		return anthropic.BetaMessageParam{OfAssistant: &anthropic.BetaAssistantMessageParam{Content: blocks}}
	}
	var blocks []anthropic.BetaContentBlockParamUnion
	for _, r := range m.ToolResults {
		blocks = append(blocks, anthropic.NewBetaToolResultBlock(r.ID, r.Content, r.IsError))
	}
	for _, a := range m.Attachments {
		b64 := base64.StdEncoding.EncodeToString(a.Data)
		if a.MIME == "application/pdf" {
			blocks = append(blocks, anthropic.NewBetaDocumentBlock(anthropic.BetaBase64PDFSourceParam{Data: b64}))
		} else {
			blocks = append(blocks, anthropic.NewBetaImageBlock(anthropic.BetaBase64ImageSourceParam{Data: b64, MediaType: anthropic.BetaBase64ImageSourceMediaType(a.MIME)}))
		}
	}
	if m.Text != "" {
		blocks = append(blocks, anthropic.NewBetaTextBlock(m.Text))
	}
	return anthropic.NewBetaUserMessage(blocks...)
}
