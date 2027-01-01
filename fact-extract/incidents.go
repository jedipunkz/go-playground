package facts

import (
	"encoding/json"
	"os"
)

// Summary is a text and the facts it states.
type Summary struct {
	Text    string `json:"text"`
	Dropped string `json:"dropped"` // the field left out on purpose, if any
	Gold    Gold   `json:"gold"`
}

// Incident has up to four summaries of one fictional incident. The long reports
// in testdata/reports.json have only the reference.
type Incident struct {
	ID         string  `json:"id"`
	Trap       string  `json:"trap"` // what makes a long report hard
	Reference  Summary `json:"reference"`
	Paraphrase Summary `json:"paraphrase"` // same facts, other words
	Wrong      Summary `json:"wrong"`      // one fact changed
	Missing    Summary `json:"missing"`    // one fact left out
}

// Kinds is the order of the summaries that Summaries returns. Skip those
// without text.
var Kinds = [...]string{"reference", "paraphrase", "wrong", "missing"}

func (in Incident) Summaries() [len(Kinds)]Summary {
	return [...]Summary{in.Reference, in.Paraphrase, in.Wrong, in.Missing}
}

func LoadIncidents(path string) ([]Incident, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var incidents []Incident
	return incidents, json.Unmarshal(b, &incidents)
}
