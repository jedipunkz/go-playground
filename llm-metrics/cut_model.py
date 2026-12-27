# usage: python cut_model.py full.onnx model/model.onnx
# Keeps the first 9 of the 12 layers, which is what bert_score uses.
import sys

import onnx
from onnx import TensorProto, helper
from onnx.utils import extract_model

src, dst = sys.argv[1:]
inputs = ["input_ids", "attention_mask", "token_type_ids"]
layer9 = "/bert/encoder/layer.8/output/LayerNorm/Add_1_output_0"  # 0-based
extract_model(src, dst, inputs, [layer9], check_model=False)

# hugot needs the output shape, which extract_model leaves out.
model = onnx.load(dst)
del model.graph.output[:]
model.graph.output.append(
    helper.make_tensor_value_info(layer9, TensorProto.FLOAT, ["batch", "sequence", 768])
)
onnx.save(model, dst)
