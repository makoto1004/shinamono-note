package main

// 本物の Claude を呼ぶ部品（Anthropic の公式 Go SDK）。テストと e2e では使わない（にせものを使う）

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
)

type claudeAdvisor struct {
	client anthropic.Client
	model  string
}

// API キーは環境変数（.env・本番の環境変数）から受け取る。コードには書かない
func newClaudeAdvisor(apiKey, model string) stocktakeAdvisor {
	return &claudeAdvisor{
		client: anthropic.NewClient(option.WithAPIKey(apiKey), option.WithMaxRetries(2)),
		model:  model,
	}
}

// 答えの形（構造化出力の JSON スキーマ）。長さの上限はサーバーで切る（sanitizeAdvice）
var adviceSchema = map[string]any{
	"type": "object",
	"properties": map[string]any{
		"summary": map[string]any{"type": "string"},
		"items": map[string]any{
			"type": "array",
			"items": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"product_id": map[string]any{"type": "integer"},
					"causes": map[string]any{
						"type": "array",
						"items": map[string]any{
							"type": "object",
							"properties": map[string]any{
								"title":  map[string]any{"type": "string"},
								"reason": map[string]any{"type": "string"},
								"check":  map[string]any{"type": "string"},
							},
							"required":             []string{"title", "reason", "check"},
							"additionalProperties": false,
						},
					},
				},
				"required":             []string{"product_id", "causes"},
				"additionalProperties": false,
			},
		},
	},
	"required":             []string{"summary", "items"},
	"additionalProperties": false,
}

// 呼ぶ側（API）が context.WithTimeout で全体の時間（やり直しを含めて 60 秒）を決める
func (a *claudeAdvisor) Advise(ctx context.Context, in adviceIn) (adviceOut, aiUsage, error) {
	system, user := buildAdvicePrompt(in)
	res, err := a.client.Messages.New(ctx, anthropic.MessageNewParams{
		Model:     a.model,
		MaxTokens: 4000,
		System:    []anthropic.TextBlockParam{{Text: system}},
		Messages:  []anthropic.MessageParam{anthropic.NewUserMessage(anthropic.NewTextBlock(user))},
		OutputConfig: anthropic.OutputConfigParam{
			Effort: anthropic.OutputConfigEffortMedium,
			Format: anthropic.JSONOutputFormatParam{Schema: adviceSchema},
		},
	})
	if err != nil {
		// 時間切れ・つながらない・API のエラー。トークン数は分からないので 0（失敗として記録される）
		return adviceOut{}, aiUsage{Model: a.model}, errAIFailed
	}
	u := aiUsage{Model: string(res.Model), InputTokens: int(res.Usage.InputTokens), OutputTokens: int(res.Usage.OutputTokens)}
	if u.Model == "" {
		u.Model = a.model
	}
	// 断った・途中で切れたときは、答えとして使わない
	if res.StopReason == anthropic.StopReasonRefusal || res.StopReason == anthropic.StopReasonMaxTokens {
		return adviceOut{}, u, errAIFailed
	}
	var text strings.Builder
	for _, block := range res.Content {
		if t, ok := block.AsAny().(anthropic.TextBlock); ok {
			text.WriteString(t.Text)
		}
	}
	var out adviceOut
	if err := json.Unmarshal([]byte(text.String()), &out); err != nil {
		return adviceOut{}, u, errAIFailed
	}
	return out, u, nil
}
