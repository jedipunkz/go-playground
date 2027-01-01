package facts

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/anthropics/anthropic-sdk-go/v2"
)

// The API returns these three failures with HTTP 200, so the SDK reports no error.

// RefusalError means that the model declined the request.
type RefusalError struct{ Category string }

func (e *RefusalError) Error() string { return fmt.Sprintf("refused (category %q)", e.Category) }

// TruncatedError means that the output hit max_tokens.
type TruncatedError struct{ MaxTokens int64 }

func (e *TruncatedError) Error() string {
	return fmt.Sprintf("truncated at max_tokens=%d", e.MaxTokens)
}

// SchemaError means that the output does not match the schema.
type SchemaError struct{ Reason string }

func (e *SchemaError) Error() string { return "schema mismatch: " + e.Reason }

// Usage adds up every response, including the discarded ones. Responses that
// the SDK retried by itself (429, 5xx, timeouts) are not visible here.
type Usage struct {
	Calls  int64 `json:"calls"`
	Input  int64 `json:"input"`
	Output int64 `json:"output"`
}

const prompt = `次の障害の要約から事実を取り出してください。
要約に書かれていることだけを使い、書かれていない項目は推測せずに null にしてください。
文字列の項目は、要約の中の言葉をできるだけそのまま使って短く書いてください。

`

func nullable(typ, desc string) map[string]any {
	return map[string]any{"type": []string{typ, "null"}, "description": desc}
}

func nullableEnum(desc string, values ...string) map[string]any {
	return map[string]any{
		"description": desc,
		"anyOf": []any{
			map[string]any{"type": "string", "enum": values},
			map[string]any{"type": "null"},
		},
	}
}

var schema = map[string]any{
	"type": "object",
	"properties": map[string]any{
		"target":    nullable("string", "障害の影響を受けたシステムや部品の名前"),
		"cause":     nullable("string", "障害を引き起こした最初の出来事"),
		"scope":     nullableEnum("影響を受けたユーザーの範囲。全ユーザーなら all、一部のユーザーなら partial", "all", "partial"),
		"value":     nullable("number", "影響の大きさを表す数値。時刻は含めない"),
		"unit":      nullableEnum("value の単位。割合は percent、件数は count、分は minute", "percent", "count", "minute"),
		"action":    nullable("string", "復旧のために行った対応"),
		"recovered": nullable("boolean", "復旧したなら true、復旧していないなら false"),
	},
	// Required and nullable: an optional field could be skipped even when the
	// summary has the value.
	"required":             Fields[:],
	"additionalProperties": false,
}

// Extractor extracts facts from one summary at a time.
type Extractor struct {
	Client      anthropic.Client
	Model       anthropic.Model
	MaxTokens   int64 // includes thinking tokens
	MaxAttempts int
}

// Extract retries in a way that depends on the kind of failure.
// Usage is valid even when err is not nil.
func (e *Extractor) Extract(ctx context.Context, text string) (*Facts, Usage, error) {
	var usage Usage
	var err error
	maxTokens := e.MaxTokens
	for range e.MaxAttempts {
		var f *Facts
		if f, err = e.once(ctx, text, maxTokens, &usage); err == nil {
			return f, usage, nil
		}
		if _, ok := errors.AsType[*TruncatedError](err); ok {
			maxTokens *= 2
			continue
		}
		if _, ok := errors.AsType[*SchemaError](err); ok {
			continue // the same request can succeed
		}
		return nil, usage, err // refusals, and API errors that the SDK already retried
	}
	return nil, usage, fmt.Errorf("gave up after %d attempts: %w", e.MaxAttempts, err)
}

func (e *Extractor) once(ctx context.Context, text string, maxTokens int64, usage *Usage) (*Facts, error) {
	res, err := e.Client.Messages.New(ctx, anthropic.MessageNewParams{
		Model:     e.Model,
		MaxTokens: maxTokens,
		Messages:  []anthropic.MessageParam{anthropic.NewUserMessage(anthropic.NewTextBlock(prompt + text))},
		OutputConfig: anthropic.OutputConfigParam{
			Effort: anthropic.OutputConfigEffortMedium,
			Format: anthropic.JSONOutputFormatParam{Schema: schema},
		},
	})
	if err != nil {
		return nil, err
	}
	// Count before looking at the stop reason: discarded output can be billed too.
	usage.Calls++
	usage.Input += res.Usage.InputTokens
	usage.Output += res.Usage.OutputTokens

	switch res.StopReason {
	case anthropic.StopReasonEndTurn:
	case anthropic.StopReasonRefusal:
		return nil, &RefusalError{Category: string(res.StopDetails.Category)}
	case anthropic.StopReasonMaxTokens:
		return nil, &TruncatedError{MaxTokens: maxTokens}
	case anthropic.StopReasonSchemaEnforcementFailed:
		return nil, &SchemaError{Reason: string(res.StopReason)}
	default:
		return nil, fmt.Errorf("unexpected stop reason %q", res.StopReason)
	}

	var out string
	for _, block := range res.Content {
		if t, ok := block.AsAny().(anthropic.TextBlock); ok {
			out = t.Text
		}
	}
	return parse(out)
}

// parse checks that every field is present, because json.Unmarshal alone cannot
// tell a missing field from null.
func parse(s string) (*Facts, error) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal([]byte(s), &raw); err != nil {
		return nil, &SchemaError{Reason: err.Error()}
	}
	for _, name := range Fields {
		if _, ok := raw[name]; !ok {
			return nil, &SchemaError{Reason: "missing field " + name}
		}
	}
	var f Facts
	if err := json.Unmarshal([]byte(s), &f); err != nil {
		return nil, &SchemaError{Reason: err.Error()}
	}
	return &f, nil
}
