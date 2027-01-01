# fact-extract

Extracts seven facts from Japanese incident summaries with Claude structured
outputs, and measures how accurate the extraction is. This is a separate Go
module, so its dependencies stay out of the other samples.

| File | Content |
|---|---|
| `facts.go` | The `Facts` type, comparison with the right answers, precision and recall |
| `extract.go` | The API call, an error type for each kind of failure, and retries |
| `cli.go` | The same extraction through the `claude` command |
| `incidents.go` | Loads the test data |
| `cmd/measure` | Extracts from every summary and prints the results |

Three failures come back with HTTP 200, so `err != nil` from the SDK does not
catch them. `Extract` turns them into error types and retries accordingly.

| Stop reason | Error type | Retry |
|---|---|---|
| `refusal` | `RefusalError` | No |
| `max_tokens` | `TruncatedError` | With twice the `max_tokens` |
| `schema_enforcement_failed` | `SchemaError` | Same request |

## Usage

Run these commands in this directory. The tests use a fake server and need no
credentials.

```sh
go test ./...
```

`measure` calls the Claude API, which costs money. It makes 24 requests for each
`-n`, plus retries.

```sh
ant auth login   # or set ANTHROPIC_API_KEY, ant CLI: https://platform.claude.com/docs/en/cli-sdks-libraries/cli/quickstart
go run ./cmd/measure -n 1
go run ./cmd/measure -n 10
```

Without an API key, `-cli` runs the `claude` command (Claude Code) with its own
login. It uses the same prompt and schema, but the command adds its own input
and handles failures by itself, so the results can differ from the API.

```sh
go run ./cmd/measure -cli -n 1
```

Answers are kept in `results.jsonl` and reused, so `-n 10` after `-n 1` only
requests the nine runs that are missing. The committed file has five runs of all
30 summaries with `-cli` for `claude-opus-5-6` and `claude-haiku-5-5`, so
`-cli -n 5` prints those results without a request. Use another file with `-out`
to measure again, for example after changing the prompt or the schema.

## Data

The six incidents in `testdata/incidents.json` are fictional and come from
[llm-metrics](../llm-metrics). Each has four summaries: the reference, a
paraphrase, one with a wrong fact, and one with a fact left out.

The six reports in `testdata/reports.json` are longer and each has a trap, such as
a suspected cause that is later ruled out. Measure them with
`-data testdata/reports.json`.

Free text is right when it contains the expected keywords, so a long answer can
pass by accident. Failed extractions are counted separately and are not part of
precision and recall. Twelve incidents are too few to predict the accuracy on real
summaries.
