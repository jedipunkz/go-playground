package metrics

import (
	"context"
	"math"

	"github.com/knights-analytics/hugot"
	"github.com/knights-analytics/hugot/pipelines"
)

// Embedder turns text into one vector per token with an ONNX BERT model.
type Embedder struct {
	session  *hugot.Session
	pipeline *pipelines.FeatureExtractionPipeline
}

// NewEmbedder loads model.onnx and tokenizer.json from dir.
func NewEmbedder(ctx context.Context, dir string) (*Embedder, error) {
	s, err := hugot.NewGoSession(ctx)
	if err != nil {
		return nil, err
	}
	p, err := hugot.NewPipeline(s, hugot.FeatureExtractionConfig{
		ModelPath: dir, Name: "bertscore", OnnxFilename: "model.onnx",
	})
	if err != nil {
		s.Destroy()
		return nil, err
	}
	return &Embedder{s, p}, nil
}

func (e *Embedder) Close() error { return e.session.Destroy() }

// Embed returns unit-length token vectors, with [CLS] first and [SEP] last.
func (e *Embedder) Embed(ctx context.Context, text string) ([][]float32, error) {
	// One text per call, so the output has no padding tokens.
	out, err := e.pipeline.RunRaw(ctx, []string{text})
	if err != nil {
		return nil, err
	}
	vecs := out.HiddenStates[0]
	for _, v := range vecs {
		norm := float32(math.Sqrt(dot(v, v)))
		for i := range v {
			v[i] /= norm
		}
	}
	return vecs, nil
}

// BERTScore is the F1 of greedy token matching by cosine similarity.
func BERTScore(hyp, ref [][]float32) float64 {
	p, r := meanBestMatch(hyp, ref), meanBestMatch(ref, hyp)
	return 2 * p * r / (p + r)
}

// meanBestMatch averages, over the tokens of a, the similarity to the closest
// token of b. [CLS] and [SEP] of a are left out of the average.
func meanBestMatch(a, b [][]float32) float64 {
	words := a[1 : len(a)-1]
	var sum float64
	for _, x := range words {
		best := -1.0
		for _, y := range b {
			best = max(best, dot(x, y))
		}
		sum += best
	}
	return sum / float64(len(words))
}

func dot(a, b []float32) float64 {
	var s float64
	for i := range a {
		s += float64(a[i]) * float64(b[i])
	}
	return s
}
