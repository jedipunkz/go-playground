package facts

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// ExtractCLI extracts facts with the claude command, which uses the login of
// Claude Code instead of an API key. The command makes its own requests and
// retries, so the stop reasons that Extractor handles are not visible here.
func ExtractCLI(ctx context.Context, model, text string) (*Facts, Usage, error) {
	s, err := json.Marshal(schema)
	if err != nil {
		return nil, Usage{}, err
	}
	// No tools, settings or CLAUDE.md, so that only the prompt and the schema matter.
	cmd := exec.CommandContext(ctx, "claude", "-p",
		"--safe-mode", "--strict-mcp-config", "--tools", "", "--no-session-persistence",
		"--model", model, "--effort", "medium", "--system-prompt", "You extract facts from text.",
		"--output-format", "json", "--json-schema", string(s))
	cmd.Dir = os.TempDir()
	cmd.Stdin = strings.NewReader(prompt + text)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, runErr := cmd.Output()
	f, usage, err := parseCLI(out)
	if _, ok := errors.AsType[*SchemaError](err); runErr != nil && !ok {
		return nil, usage, fmt.Errorf("claude: %w: %s%s", runErr, stderr.String(), out)
	}
	return f, usage, err
}

func parseCLI(out []byte) (*Facts, Usage, error) {
	var res struct {
		IsError bool            `json:"is_error"`
		Subtype string          `json:"subtype"`
		Output  json.RawMessage `json:"structured_output"`
		Usage   struct {
			Input         int64 `json:"input_tokens"`
			CacheCreation int64 `json:"cache_creation_input_tokens"`
			CacheRead     int64 `json:"cache_read_input_tokens"`
			Output        int64 `json:"output_tokens"`
		} `json:"usage"`
	}
	if err := json.Unmarshal(out, &res); err != nil {
		return nil, Usage{}, fmt.Errorf("output of claude: %w", err)
	}
	u := res.Usage
	usage := Usage{Calls: 1, Input: u.Input + u.CacheCreation + u.CacheRead, Output: u.Output}
	if res.Subtype == "error_max_structured_output_retries" {
		return nil, usage, &SchemaError{Reason: res.Subtype}
	}
	if res.IsError || res.Subtype != "success" {
		return nil, usage, fmt.Errorf("claude failed: %s", res.Subtype)
	}
	f, err := parse(string(res.Output))
	return f, usage, err
}
