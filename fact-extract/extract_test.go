package facts

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
)

const answer = `{"target":"決済 API","cause":null,"scope":null,"value":12,"unit":"percent","action":null,"recovered":false}`

func is[E error](err error) bool { _, ok := errors.AsType[E](err); return ok }

// fakeAPI answers with the given stop reasons in order and records max_tokens.
func fakeAPI(t *testing.T, text string, stops []string) (*Extractor, *[]int64) {
	t.Helper()
	var maxTokens []int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			MaxTokens int64 `json:"max_tokens"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || len(maxTokens) >= len(stops) {
			t.Errorf("unexpected request %d (err: %v)", len(maxTokens)+1, err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		stop := stops[len(maxTokens)]
		maxTokens = append(maxTokens, req.MaxTokens)
		body, _ := json.Marshal(text)
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"id":"msg_1","type":"message","role":"assistant","model":"fake","stop_reason":%q,
			"content":[{"type":"text","text":%s}],"usage":{"input_tokens":100,"output_tokens":10}}`, stop, body)
	}))
	t.Cleanup(srv.Close)
	return &Extractor{
		// Without WithMaxRetries(0) the SDK adds its own retries to ours.
		Client:    anthropic.NewClient(option.WithBaseURL(srv.URL), option.WithAPIKey("test"), option.WithMaxRetries(0)),
		Model:     "fake",
		MaxTokens: 1024, MaxAttempts: 3,
	}, &maxTokens
}

func TestExtractRetries(t *testing.T) {
	const schema = "schema_enforcement_failed"
	tests := []struct {
		name    string
		stops   []string
		want    []int64 // max_tokens of each request
		wantErr func(error) bool
	}{
		{"success", []string{"end_turn"}, []int64{1024}, nil},
		{"schema mismatch, then success", []string{schema, "end_turn"}, []int64{1024, 1024}, nil},
		{"truncated, then success", []string{"max_tokens", "end_turn"}, []int64{1024, 2048}, nil},
		{"refusal is not retried", []string{"refusal"}, []int64{1024}, is[*RefusalError]},
		{"gives up", []string{schema, schema, schema}, []int64{1024, 1024, 1024}, is[*SchemaError]},
		{"unknown stop reason is not retried", []string{"stop_sequence"}, []int64{1024}, func(err error) bool { return err != nil }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, maxTokens := fakeAPI(t, answer, tt.stops)
			f, usage, err := e.Extract(t.Context(), "x")
			if tt.wantErr == nil && err != nil || tt.wantErr != nil && !tt.wantErr(err) {
				t.Fatalf("unexpected err: %v", err)
			}
			if err == nil && (f.Cause != nil || *f.Value != 12 || *f.Recovered) {
				t.Errorf("unexpected facts: %v", f.Strings())
			}
			if !slices.Equal(*maxTokens, tt.want) {
				t.Errorf("max_tokens = %v, want %v", *maxTokens, tt.want)
			}
			n := int64(len(tt.want))
			if want := (Usage{n, n * 100, n * 10}); usage != want {
				t.Errorf("usage = %+v, want %+v", usage, want)
			}
		})
	}
}

// A response can claim end_turn and still be unusable.
func TestExtractBadJSON(t *testing.T) {
	for _, text := range []string{"", `{"target":"決`, `{"target":"決済 API"}`} {
		e, _ := fakeAPI(t, text, []string{"end_turn", "end_turn", "end_turn"})
		if _, _, err := e.Extract(t.Context(), "x"); !is[*SchemaError](err) {
			t.Errorf("%q: got %v, want SchemaError", text, err)
		}
	}
}
