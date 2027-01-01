// Package facts extracts facts from incident summaries with an LLM and
// measures how accurate the extraction is.
package facts

import (
	"fmt"
	"strings"
)

// Facts is what the LLM extracts from a summary.
// nil means that the summary does not say.
type Facts struct {
	Target    *string  `json:"target"`
	Cause     *string  `json:"cause"`
	Scope     *string  `json:"scope"` // all or partial
	Value     *float64 `json:"value"`
	Unit      *string  `json:"unit"` // percent, count or minute
	Action    *string  `json:"action"`
	Recovered *bool    `json:"recovered"`
}

// Words decides whether free text is right. Each group lists alternatives, and
// the text must contain at least one of them from every group.
//
// ponytail: substring match, so "not X" also matches X. Use a human or an LLM
// judge if the answers get longer than a phrase.
type Words [][]string

func (w Words) Match(s string) bool {
	for _, group := range w {
		found := false
		for _, alt := range group {
			found = found || strings.Contains(s, alt)
		}
		if !found {
			return false
		}
	}
	return true
}

// Gold is the right answer for a summary. nil means that the answer is null.
type Gold struct {
	Target    *Words   `json:"target"`
	Cause     *Words   `json:"cause"`
	Scope     *string  `json:"scope"`
	Value     *float64 `json:"value"`
	Unit      *string  `json:"unit"`
	Action    *Words   `json:"action"`
	Recovered *bool    `json:"recovered"`
}

// Result is the outcome of comparing one field.
type Result int

const (
	TrueNull Result = iota // both null
	Correct
	Wrong    // both have a value, but they differ
	Missed   // the summary says it, but the answer is null
	Invented // the summary does not say it, but the answer has a value
)

// Fields is the order of the results that Compare returns.
var Fields = [...]string{"target", "cause", "scope", "value", "unit", "action", "recovered"}

// Compare compares every field of got with the right answer.
func Compare(want Gold, got Facts) [len(Fields)]Result {
	return [...]Result{
		compare(want.Target, got.Target, Words.Match),
		compare(want.Cause, got.Cause, Words.Match),
		compare(want.Scope, got.Scope, equal),
		compare(want.Value, got.Value, equal),
		compare(want.Unit, got.Unit, equal),
		compare(want.Action, got.Action, Words.Match),
		compare(want.Recovered, got.Recovered, equal),
	}
}

func equal[T comparable](a, b T) bool { return a == b }

func compare[W, G any](want *W, got *G, eq func(W, G) bool) Result {
	switch {
	case want == nil && got == nil:
		return TrueNull
	case want == nil:
		return Invented
	case got == nil:
		return Missed
	case eq(*want, *got):
		return Correct
	default:
		return Wrong
	}
}

// Contradicts reports whether got says something different from the reference.
// A fact that only one side has is an omission or an addition, not a contradiction.
func Contradicts(reference Gold, got Facts) bool {
	for _, r := range Compare(reference, got) {
		if r == Wrong {
			return true
		}
	}
	return false
}

// Count adds up the results of one field.
type Count struct{ TP, FP, FN int }

func (c *Count) Add(r Result) {
	switch r {
	case Correct:
		c.TP++
	case Wrong: // a wrong value is also a missing right value
		c.FP++
		c.FN++
	case Missed:
		c.FN++
	case Invented:
		c.FP++
	}
}

// Precision is the share of extracted values that are right. ok is false when
// nothing was extracted.
func (c Count) Precision() (p float64, ok bool) { return ratio(c.TP, c.TP+c.FP) }

// Recall is the share of values in the summaries that were extracted. ok is
// false when the summaries have no value.
func (c Count) Recall() (r float64, ok bool) { return ratio(c.TP, c.TP+c.FN) }

func ratio(a, b int) (float64, bool) {
	if b == 0 {
		return 0, false
	}
	return float64(a) / float64(b), true
}

// Strings returns the values in the order of Fields, to see whether repeated
// answers are the same.
func (f Facts) Strings() [len(Fields)]string {
	return [...]string{
		str(f.Target), str(f.Cause), str(f.Scope), str(f.Value), str(f.Unit), str(f.Action), str(f.Recovered),
	}
}

func str[T any](p *T) string {
	if p == nil {
		return "null"
	}
	return fmt.Sprint(*p)
}
