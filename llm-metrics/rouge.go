package metrics

// ROUGEL is the ROUGE-L F-score. beta > 1 weights recall over precision.
// With several refs it takes the best precision and the best recall.
func ROUGEL(hyp []string, refs [][]string, beta float64) float64 {
	var p, r float64
	for _, ref := range refs {
		l := float64(lcs(hyp, ref))
		if l == 0 {
			continue
		}
		p = max(p, l/float64(len(hyp)))
		r = max(r, l/float64(len(ref)))
	}
	if p == 0 || r == 0 {
		return 0
	}
	b2 := beta * beta
	return (1 + b2) * p * r / (r + b2*p)
}

// lcs is the length of the longest common subsequence of a and b.
func lcs(a, b []string) int {
	prev := make([]int, len(b)+1)
	for _, x := range a {
		cur := make([]int, len(b)+1)
		for j, y := range b {
			if x == y {
				cur[j+1] = prev[j] + 1
			} else {
				cur[j+1] = max(prev[j+1], cur[j])
			}
		}
		prev = cur
	}
	return prev[len(b)]
}
