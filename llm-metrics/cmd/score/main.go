// score prints every metric for the incident summaries in testdata.
// usage: go run ./cmd/score [-model dir]
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"

	metrics "github.com/jedipunkz/go-playground/llm-metrics"
)

type incident struct {
	ID         string            `json:"id"`
	Reference  string            `json:"reference"`
	Paraphrase string            `json:"paraphrase"`
	Wrong      string            `json:"wrong"`
	Facts      map[string]string `json:"facts"`
	WrongFacts map[string]string `json:"wrong_facts"`
}

type fact struct{ field, value string }

func facts(m map[string]string) []fact {
	var out []fact
	for k, v := range m {
		out = append(out, fact{k, v})
	}
	return out
}

func main() {
	model := flag.String("model", "", "directory of the ONNX model for BERTScore")
	flag.Parse()
	if err := run(context.Background(), *model); err != nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context, model string) error {
	b, err := os.ReadFile("testdata/incidents.json")
	if err != nil {
		return err
	}
	var incidents []incident
	if err := json.Unmarshal(b, &incidents); err != nil {
		return err
	}
	tok, err := metrics.NewTokenizer()
	if err != nil {
		return err
	}
	var emb *metrics.Embedder
	if model != "" {
		if emb, err = metrics.NewEmbedder(ctx, model); err != nil {
			return err
		}
		defer emb.Close()
	}

	var allRefs [][][]string
	for _, in := range incidents {
		allRefs = append(allRefs, [][]string{metrics.Surfaces(tok.Tokenize(in.Reference))})
	}
	cider := metrics.NewCIDEr(allRefs)

	names := []string{"BLEU", "ROUGE-L", "METEOR", "CIDEr-D", "BERTScore", "FactF1"}
	sum := map[string][]float64{}
	overWrong, overOther := make([]int, len(names)), make([]int, len(names))
	fmt.Printf("%-8s %-10s", "id", "kind")
	for _, n := range names {
		fmt.Printf(" %9s", n)
	}
	fmt.Println()

	for i, in := range incidents {
		next := incidents[(i+1)%len(incidents)]
		ref := tok.Tokenize(in.Reference)
		score := map[string][]float64{}
		for _, c := range []struct {
			kind, text string
			facts      map[string]string
		}{
			{"paraphrase", in.Paraphrase, in.Facts},
			{"wrong", in.Wrong, in.WrongFacts},
			{"other", next.Reference, next.Facts},
		} {
			hyp := tok.Tokenize(c.text)
			h, r := metrics.Surfaces(hyp), [][]string{metrics.Surfaces(ref)}
			var bs float64
			if emb != nil {
				hv, err := emb.Embed(ctx, c.text)
				if err != nil {
					return err
				}
				rv, err := emb.Embed(ctx, in.Reference)
				if err != nil {
					return err
				}
				bs = metrics.BERTScore(hv, rv)
			}
			s := []float64{
				metrics.BLEU(h, r), metrics.ROUGEL(h, r, 1),
				metrics.METEOR(hyp, [][]metrics.Token{ref}), cider.Score(h, r),
				bs, metrics.TupleF1(facts(c.facts), facts(in.Facts)),
			}
			score[c.kind] = s
			fmt.Printf("%-8s %-10s", in.ID, c.kind)
			if sum[c.kind] == nil {
				sum[c.kind] = make([]float64, len(s))
			}
			for k, v := range s {
				fmt.Printf(" %9.3f", v)
				sum[c.kind][k] += v
			}
			fmt.Println()
		}
		for k := range names {
			if score["paraphrase"][k] > score["wrong"][k] {
				overWrong[k]++
			}
			if score["paraphrase"][k] > score["other"][k] {
				overOther[k]++
			}
		}
	}

	for _, kind := range []string{"paraphrase", "wrong", "other"} {
		fmt.Printf("%-8s %-10s", "mean", kind)
		for _, v := range sum[kind] {
			fmt.Printf(" %9.3f", v/float64(len(incidents)))
		}
		fmt.Println()
	}
	printCount := func(label string, xs []int) {
		fmt.Printf("%-19s", label)
		for _, x := range xs {
			fmt.Printf(" %7d/%d", x, len(incidents))
		}
		fmt.Println()
	}
	printCount("paraphrase > wrong", overWrong)
	printCount("paraphrase > other", overOther)
	return nil
}
