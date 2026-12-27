# llm-metrics

Metrics that compare LLM output with a reference text, written in Go and tried
on Japanese incident summaries. This is a separate Go module, so its
dependencies stay out of the other samples.

| File | Metric | Notes |
|---|---|---|
| `bleu.go` | BLEU | Sentence level, smoothed like sacrebleu |
| `rouge.go` | ROUGE-L | `beta` is a parameter |
| `meteor.go` | METEOR | Surface and dictionary form only, no synonyms |
| `cider.go` | CIDEr-D | Needs more than one sample |
| `bertscore.go` | BERTScore | Runs an ONNX BERT model without cgo. Texts must not be empty |
| `tuple.go` | F1 over facts | The scoring step of SPICE only. Facts are given, not extracted |

## Usage

Run these commands in this directory.

```sh
go test ./...
go run ./cmd/score   # the BERTScore column is 0 without a model
```

For BERTScore, download multilingual BERT (712 MB) and keep its first 9 layers,
the default of [bert_score](https://github.com/Tiiiger/bert_score) for Japanese.

```sh
pip install onnx
mkdir -p model
BASE=https://huggingface.co/Xenova/bert-base-multilingual-cased/resolve/main
for f in config.json tokenizer.json tokenizer_config.json special_tokens_map.json; do
  curl -fL -o model/$f $BASE/$f
done
curl -fL -o full.onnx $BASE/onnx/model.onnx
python cut_model.py full.onnx model/model.onnx
go run ./cmd/score -model model
```

## Data

The six incidents in `testdata/incidents.json` are fictional. The wrong
summaries were written to be hard for these metrics, and the facts are part
of the data, not extracted by an LLM, so the counts say nothing about how often real LLM output fails.
