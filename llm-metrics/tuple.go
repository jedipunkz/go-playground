package metrics

// TupleF1 is the F1 of two sets of facts. It borrows the scoring step of
// SPICE, but takes facts as given instead of parsing them from text.
func TupleF1[T comparable](hyp, ref []T) float64 {
	h, r := toSet(hyp), toSet(ref)
	matched := 0
	for t := range h {
		if r[t] {
			matched++
		}
	}
	if matched == 0 {
		return 0
	}
	return 2 * float64(matched) / float64(len(h)+len(r))
}

func toSet[T comparable](xs []T) map[T]bool {
	s := make(map[T]bool, len(xs))
	for _, x := range xs {
		s[x] = true
	}
	return s
}
