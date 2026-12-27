package metrics

import "math"

const maxN = 4

// BLEU is the sentence-level BLEU-4 of hyp in [0, 1]. It smooths zero counts
// the way sacrebleu's sentence_bleu does (exponential smoothing).
func BLEU(hyp []string, refs [][]string) float64 {
	if len(hyp) == 0 || len(refs) == 0 {
		return 0
	}
	var logSum float64
	order, smooth, matchedAny := 0, 1.0, false
	for n := 1; n <= maxN; n++ {
		total := len(hyp) - n + 1
		if total <= 0 {
			break // hyp is too short to have n-grams of this order
		}
		matched := 0
		maxRef := map[string]int{}
		for _, ref := range refs {
			for g, c := range ngrams(ref, n) {
				maxRef[g] = max(maxRef[g], c)
			}
		}
		for g, c := range ngrams(hyp, n) {
			matched += min(c, maxRef[g]) // clipping
		}
		p := float64(matched) / float64(total)
		if matched == 0 {
			smooth *= 2
			p = 1 / (smooth * float64(total))
		} else {
			matchedAny = true
		}
		logSum += math.Log(p)
		order++
	}
	if !matchedAny {
		return 0
	}
	return brevityPenalty(len(hyp), refs) * math.Exp(logSum/float64(order))
}

// brevityPenalty lowers the score when hyp is shorter than the closest ref.
func brevityPenalty(hypLen int, refs [][]string) float64 {
	closest := len(refs[0])
	for _, ref := range refs[1:] {
		d, best := abs(len(ref)-hypLen), abs(closest-hypLen)
		if d < best || (d == best && len(ref) < closest) {
			closest = len(ref)
		}
	}
	if hypLen >= closest {
		return 1
	}
	return math.Exp(1 - float64(closest)/float64(hypLen))
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}
