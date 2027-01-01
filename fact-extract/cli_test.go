package facts

import "testing"

func TestParseCLI(t *testing.T) {
	const usage = `"usage":{"input_tokens":2,"cache_creation_input_tokens":30,"cache_read_input_tokens":8,"output_tokens":5}`
	f, u, err := parseCLI([]byte(`{"subtype":"success","structured_output":` + answer + `,` + usage + `}`))
	if err != nil || *f.Value != 12 || u != (Usage{1, 40, 5}) {
		t.Errorf("got %v, %+v, %v", f, u, err)
	}
	for _, out := range []string{
		`{"subtype":"error_max_structured_output_retries","is_error":true,` + usage + `}`,
		`{"subtype":"success",` + usage + `}`, // no structured_output
	} {
		if _, _, err := parseCLI([]byte(out)); !is[*SchemaError](err) {
			t.Errorf("%s: got %v, want SchemaError", out, err)
		}
	}
	if _, _, err := parseCLI([]byte(`{"subtype":"error_during_execution","is_error":true}`)); err == nil || is[*SchemaError](err) {
		t.Errorf("got %v, want another error", err)
	}
}
