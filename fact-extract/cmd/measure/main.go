// measure extracts the facts of every summary in the data file n times and prints
// how accurate the answers are. It calls the Claude API, which costs money.
// Answers already in the results file are reused, not requested again.
// With -cli it runs the claude command instead, which needs no API key.
// usage: go run ./cmd/measure [-cli] [-n 1] [-data testdata/reports.json] [-out results.jsonl] [-model id]
package main

import (
	"bufio"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"os"
	"os/signal"
	"sync"

	"github.com/anthropics/anthropic-sdk-go/v2"

	facts "github.com/jedipunkz/go-playground/fact-extract"
)

const workers = 4

type key struct {
	Model string `json:"model"`
	ID    string `json:"id"`
	Kind  string `json:"kind"`
	Run   int    `json:"run"`
}

type record struct {
	key
	Facts   *facts.Facts `json:"facts"`
	Failure string       `json:"failure,omitempty"` // refusal, truncated or schema
	Usage   facts.Usage  `json:"usage"`
}

func main() {
	n := flag.Int("n", 1, "how many times to extract from each summary")
	data := flag.String("data", "testdata/incidents.json", "summaries and their right answers")
	out := flag.String("out", "results.jsonl", "file to keep the answers in")
	model := flag.String("model", string(anthropic.ModelClaudeOpus5_6), "model ID")
	cli := flag.Bool("cli", false, "use the claude command instead of the API")
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := run(ctx, *n, *data, *out, *model, *cli); err != nil {
		log.Fatal(err)
	}
}

type extractFunc func(ctx context.Context, text string) (*facts.Facts, facts.Usage, error)

func run(ctx context.Context, n int, data, out, model string, cli bool) error {
	var do extractFunc
	name := model // name keeps the results of the API and the command apart
	if cli {
		name = "cli:" + model
		do = func(ctx context.Context, text string) (*facts.Facts, facts.Usage, error) {
			return facts.ExtractCLI(ctx, model, text)
		}
	} else {
		e := &facts.Extractor{
			Client: anthropic.NewClient(), Model: anthropic.Model(model), MaxTokens: 4096, MaxAttempts: 3,
		}
		do = e.Extract
	}
	incidents, err := facts.LoadIncidents(data)
	if err != nil {
		return err
	}
	records, err := load(out)
	if err != nil {
		return err
	}
	if err := extract(ctx, do, incidents, records, n, out, name); err != nil {
		return err
	}
	report(incidents, records, n, name)
	return nil
}

func load(path string) (map[key]record, error) {
	records := map[key]record{}
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return records, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	s := bufio.NewScanner(f)
	for s.Scan() {
		var r record
		if err := json.Unmarshal(s.Bytes(), &r); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		records[r.key] = r
	}
	return records, s.Err()
}

// extract requests the answers that records does not have yet. It writes each
// answer at once, so a run that stops halfway can be continued.
func extract(ctx context.Context, do extractFunc, incidents []facts.Incident, records map[key]record, n int, out, model string) error {
	type job struct {
		key
		text string
	}
	var jobs []job
	for run := range n {
		for _, in := range incidents {
			for i, s := range in.Summaries() {
				k := key{model, in.ID, facts.Kinds[i], run}
				if _, ok := records[k]; !ok && s.Text != "" {
					jobs = append(jobs, job{k, s.Text})
				}
			}
		}
	}
	if len(jobs) == 0 {
		return nil
	}
	log.Printf("extracting %d summaries with %s", len(jobs), model)

	f, err := os.OpenFile(out, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	enc := json.NewEncoder(f)
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)

	queue := make(chan job)
	var mu sync.Mutex
	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			for j := range queue {
				got, usage, err := do(ctx, j.text)
				r := record{key: j.key, Facts: got, Usage: usage, Failure: failure(err)}
				if err != nil && r.Failure == "" {
					cancel(err) // for example a bad API key: the other jobs would fail too
					continue
				}
				mu.Lock()
				records[j.key] = r
				err = enc.Encode(r)
				mu.Unlock()
				if err != nil {
					cancel(err)
				}
			}
		})
	}
send:
	for _, j := range jobs {
		select {
		case queue <- j:
		case <-ctx.Done():
			break send
		}
	}
	close(queue)
	wg.Wait()
	return context.Cause(ctx)
}

// failure names the failures that are part of the measurement.
func failure(err error) string {
	if _, ok := errors.AsType[*facts.RefusalError](err); ok {
		return "refusal"
	}
	if _, ok := errors.AsType[*facts.TruncatedError](err); ok {
		return "truncated"
	}
	if _, ok := errors.AsType[*facts.SchemaError](err); ok {
		return "schema"
	}
	return ""
}

func report(incidents []facts.Incident, records map[key]record, n int, model string) {
	var counts [len(facts.Fields)]facts.Count
	var invented, nulls, agree, groups [len(facts.Fields)]int
	failures := map[string]int{}
	var usage facts.Usage

	fmt.Println("answers that contradict the reference, and dropped fields answered with null")
	for _, in := range incidents {
		fmt.Printf("%-12s", in.ID)
		for i, s := range in.Summaries() {
			if s.Text == "" {
				continue
			}
			var contradicts, null, ok int
			var seen [len(facts.Fields)]map[string]int
			for run := range n {
				r := records[key{model, in.ID, facts.Kinds[i], run}]
				usage.Calls += r.Usage.Calls
				usage.Input += r.Usage.Input
				usage.Output += r.Usage.Output
				if r.Facts == nil {
					failures[r.Failure]++
					continue
				}
				ok++
				if facts.Contradicts(in.Reference.Gold, *r.Facts) {
					contradicts++
				}
				values := r.Facts.Strings()
				for k, res := range facts.Compare(s.Gold, *r.Facts) {
					counts[k].Add(res)
					switch res {
					case facts.Invented:
						invented[k]++
						nulls[k]++
					case facts.TrueNull:
						nulls[k]++
						if facts.Fields[k] == s.Dropped {
							null++
						}
					}
					if seen[k] == nil {
						seen[k] = map[string]int{}
					}
					seen[k][values[k]]++
				}
			}
			fmt.Printf("  %s %d/%d", facts.Kinds[i], contradicts, ok)
			if s.Dropped != "" {
				fmt.Printf("  null(%s) %d/%d", s.Dropped, null, ok)
			}
			for k, m := range seen {
				most := 0
				for _, c := range m {
					most = max(most, c)
				}
				agree[k] += most
				groups[k] += ok
			}
		}
		fmt.Println()
	}

	fmt.Printf("\n%-10s %9s %9s %12s %9s\n", "field", "precision", "recall", "invented", "agreement")
	for k, name := range facts.Fields {
		fmt.Printf("%-10s %9s %9s %12s %9s\n", name,
			percent(counts[k].Precision()), percent(counts[k].Recall()),
			fmt.Sprintf("%d/%d", invented[k], nulls[k]),
			percent(float64(agree[k])/float64(cmp.Or(groups[k], 1)), groups[k] > 0))
	}
	fmt.Printf("\nfailures: %v\ncalls: %d, input tokens: %d, output tokens: %d\n",
		failures, usage.Calls, usage.Input, usage.Output)
}

func percent(v float64, ok bool) string {
	if !ok {
		return "-"
	}
	return fmt.Sprintf("%.1f%%", v*100)
}
