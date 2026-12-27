package metrics

import "math"

// METEOR parameters, the same defaults as nltk.
const (
	meteorAlpha = 0.9
	meteorBeta  = 3.0
	meteorGamma = 0.5
)

// METEOR matches words by surface first, then by dictionary form. It has no
// synonym stage. With several refs it takes the best score.
func METEOR(hyp []Token, refs [][]Token) float64 {
	var best float64
	for _, ref := range refs {
		best = max(best, meteor(hyp, ref))
	}
	return best
}

func meteor(hyp, ref []Token) float64 {
	align := make([]int, len(hyp)) // hyp index -> ref index
	for i := range align {
		align[i] = -1
	}
	used := make([]bool, len(ref))
	match := func(key func(Token) string) {
		for i := len(hyp) - 1; i >= 0; i-- {
			for j := len(ref) - 1; j >= 0 && align[i] < 0; j-- {
				if !used[j] && key(hyp[i]) == key(ref[j]) {
					align[i], used[j] = j, true
				}
			}
		}
	}
	match(func(t Token) string { return t.Surface })
	match(func(t Token) string { return t.Base })

	m, chunks := 0, 0
	for i, j := range align {
		if j < 0 {
			continue
		}
		m++
		if i == 0 || align[i-1] < 0 || align[i-1]+1 != j {
			chunks++
		}
	}
	if m == 0 {
		return 0
	}
	p, r := float64(m)/float64(len(hyp)), float64(m)/float64(len(ref))
	fmean := p * r / (meteorAlpha*p + (1-meteorAlpha)*r)
	penalty := meteorGamma * math.Pow(float64(chunks)/float64(m), meteorBeta)
	return fmean * (1 - penalty)
}
