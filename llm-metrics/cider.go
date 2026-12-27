package metrics

import "math"

const ciderSigma = 6.0

// CIDEr holds the document frequency of n-grams over all reference sets.
type CIDEr struct {
	df   [maxN]map[string]int
	docs int
}

// NewCIDEr counts, for each n-gram, how many samples have it in their refs.
func NewCIDEr(allRefs [][][]string) *CIDEr {
	c := &CIDEr{docs: len(allRefs)}
	for n := range maxN {
		c.df[n] = map[string]int{}
		for _, refs := range allRefs {
			seen := map[string]bool{}
			for _, ref := range refs {
				for g := range ngrams(ref, n+1) {
					seen[g] = true
				}
			}
			for g := range seen {
				c.df[n][g]++
			}
		}
	}
	return c
}

// tfidf returns the TF-IDF vector of the n-grams of words and its norm.
func (c *CIDEr) tfidf(words []string, n int) (map[string]float64, float64) {
	vec, sum := map[string]float64{}, 0.0
	for g, tf := range ngrams(words, n+1) {
		idf := math.Log(float64(c.docs)) - math.Log(float64(max(1, c.df[n][g])))
		vec[g] = float64(tf) * idf
		sum += vec[g] * vec[g]
	}
	return vec, math.Sqrt(sum)
}

// Score is the CIDEr-D score of hyp in [0, 10].
func (c *CIDEr) Score(hyp []string, refs [][]string) float64 {
	var total float64
	for _, ref := range refs {
		d := float64(len(hyp) - len(ref))
		lengthPenalty := math.Exp(-d * d / (2 * ciderSigma * ciderSigma))
		for n := range maxN {
			h, hNorm := c.tfidf(hyp, n)
			r, rNorm := c.tfidf(ref, n)
			if hNorm == 0 || rNorm == 0 {
				continue
			}
			var dot float64
			for g, v := range h {
				dot += min(v, r[g]) * r[g] // clipping
			}
			total += lengthPenalty * dot / (hNorm * rNorm)
		}
	}
	return 10 * total / float64(maxN*len(refs))
}
