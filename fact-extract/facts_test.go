package facts

import "testing"

func TestCompare(t *testing.T) {
	tests := []struct {
		name      string
		want, got *float64
		result    Result
		count     Count
	}{
		{"same", new(50000.0), new(50000.0), Correct, Count{TP: 1}},
		{"wrong", new(50000.0), new(5000.0), Wrong, Count{FP: 1, FN: 1}},
		{"missed", new(50000.0), nil, Missed, Count{FN: 1}},
		{"invented", nil, new(5.0), Invented, Count{FP: 1}},
		{"both null", nil, nil, TrueNull, Count{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := Compare(Gold{Value: tt.want}, Facts{Value: tt.got})[3]
			var c Count
			c.Add(r)
			if r != tt.result || c != tt.count {
				t.Errorf("got %v %+v, want %v %+v", r, c, tt.result, tt.count)
			}
		})
	}
}

func TestWords(t *testing.T) {
	w := Words{{"プール", "接続"}, {"枯渇", "使い切"}}
	for s, want := range map[string]bool{
		"DB コネクションプールの枯渇": true,
		"DB への接続を使い切った":   true,
		"DB コネクションプールの設定": false,
	} {
		if got := w.Match(s); got != want {
			t.Errorf("Match(%q) = %v, want %v", s, got, want)
		}
	}
}

// The right answers are written by hand, so check them against the summaries.
func TestIncidents(t *testing.T) {
	var incidents []Incident
	for _, path := range []string{"testdata/incidents.json", "testdata/reports.json"} {
		in, err := LoadIncidents(path)
		if err != nil {
			t.Fatal(err)
		}
		if len(in) != 6 {
			t.Fatalf("%s: got %d incidents, want 6", path, len(in))
		}
		incidents = append(incidents, in...)
	}
	for _, in := range incidents {
		for i, s := range in.Summaries() {
			if s.Text == "" {
				continue
			}
			for _, w := range []*Words{s.Gold.Target, s.Gold.Cause, s.Gold.Action} {
				if w != nil && !w.Match(s.Text) {
					t.Errorf("%s %s: %v is not in the summary", in.ID, Kinds[i], *w)
				}
			}
			if (s.Gold.Value == nil) != (s.Gold.Unit == nil) {
				t.Errorf("%s %s: value and unit must come together", in.ID, Kinds[i])
			}
			// The whole summary as the free text, with the right other values.
			f := Facts{&s.Text, &s.Text, s.Gold.Scope, s.Gold.Value, s.Gold.Unit, &s.Text, s.Gold.Recovered}
			if Kinds[i] == "paraphrase" && Contradicts(in.Reference.Gold, f) {
				t.Errorf("%s: the paraphrase contradicts the reference", in.ID)
			}
		}
	}
}
