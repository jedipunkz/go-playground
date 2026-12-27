package metrics

import (
	"math"
	"strings"
	"testing"
)

func words(s string) []string { return strings.Fields(strings.ToLower(s)) }

func tokens(s string) []Token {
	var out []Token
	for _, w := range words(s) {
		out = append(out, Token{Surface: w, Base: w})
	}
	return out
}

func check(t *testing.T, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 1e-4 {
		t.Errorf("got %.4f, want %.4f", got, want)
	}
}

// Expected values come from sacrebleu, rouge-score, nltk and pycocoevalcap.
func TestAgainstPython(t *testing.T) {
	t.Run("BLEU", func(t *testing.T) {
		check(t, BLEU(words("The cat is on the mat"), [][]string{words("The cat sat on the mat")}), 0.3799)
	})
	t.Run("ROUGE-L", func(t *testing.T) {
		check(t, ROUGEL(words("The cat was under the bed"), [][]string{words("The tiny little cat was found under the big funny bed")}, 1), 0.7059)
	})
	t.Run("METEOR", func(t *testing.T) {
		check(t, METEOR(tokens("The dog happily ran under the tree"), [][]Token{tokens("The happy dog ran under a tree")}), 0.5314)
	})
	t.Run("CIDEr-D", func(t *testing.T) {
		refs := [][][]string{
			{words("a man riding a bike on the street"), words("a person cycling down a road")},
			{words("a cat sleeping on a sofa")},
		}
		check(t, NewCIDEr(refs).Score(words("a man cycling on a street"), refs[0]), 1.1713)
	})
}

func TestIdenticalTextGetsFullScore(t *testing.T) {
	tok, err := NewTokenizer()
	if err != nil {
		t.Fatal(err)
	}
	ts := tok.Tokenize("検索 API の Pod がメモリ不足で落ちた。")
	ws := Surfaces(ts)
	check(t, BLEU(ws, [][]string{ws}), 1)
	check(t, ROUGEL(ws, [][]string{ws}, 1), 1)
}

func TestEmptyHypothesisScoresZero(t *testing.T) {
	ref := [][]string{{"a", "b"}}
	check(t, BLEU(nil, ref), 0)
	check(t, ROUGEL(nil, ref, 1), 0)
	check(t, METEOR(nil, [][]Token{tokens("a b")}), 0)
	check(t, NewCIDEr([][][]string{ref, {{"c"}}}).Score(nil, ref), 0)
}

func TestTupleF1(t *testing.T) {
	// The example of the Zenn article: 4 of 6 and 4 of 5 elements match.
	hyp := []string{"apple", "banana", "table", "red(apple)", "on(apple,table)", "on(banana,table)"}
	ref := []string{"apple", "table", "red(apple)", "wooden(table)", "on(apple,table)"}
	check(t, TupleF1(hyp, ref), 0.7273)
}
