from __future__ import annotations

import shutil
from pathlib import Path
from typing import Any

import numpy as np
import onnxruntime as ort
import tensorflow as tf
import tf2onnx

from dataset import resolve_path


def export_best_model_to_onnx(
    config: dict[str, Any],
    best_model_path: str | Path,
    test_ds: tf.data.Dataset,
    training_root: Path,
) -> dict[str, Any]:
    model = tf.keras.models.load_model(best_model_path)
    input_size = int(config["model"]["input_size"])
    opset = int(config["export"]["opset"])
    output_path = resolve_path(config["export"]["output_path"], training_root)
    output_path.parent.mkdir(parents=True, exist_ok=True)

    signature = (tf.TensorSpec((None, input_size, input_size, 3), tf.float32, name="input_image"),)
    tf2onnx.convert.from_keras(
        model,
        input_signature=signature,
        opset=opset,
        output_path=str(output_path),
    )

    validation = validate_onnx_against_keras(model, output_path, test_ds)
    local_best = training_root / "models" / "best" / "best_model.onnx"
    local_best.parent.mkdir(parents=True, exist_ok=True)
    if output_path.resolve() != local_best.resolve():
        shutil.copy2(output_path, local_best)

    return {
        "onnx_output_path": str(output_path),
        "local_best_onnx": str(local_best),
        "validation": validation,
    }


def validate_onnx_against_keras(
    keras_model: tf.keras.Model,
    onnx_path: Path,
    test_ds: tf.data.Dataset,
    sample_count: int = 8,
) -> dict[str, Any]:
    sample_images = []
    for images, _ in test_ds:
        sample_images.append(images.numpy())
        if sum(batch.shape[0] for batch in sample_images) >= sample_count:
            break

    if not sample_images:
        raise ValueError("Test dataset kosong, ONNX tidak bisa divalidasi.")

    x = np.concatenate(sample_images, axis=0)[:sample_count].astype(np.float32)
    keras_output = keras_model.predict(x, verbose=0)

    session = ort.InferenceSession(str(onnx_path), providers=["CPUExecutionProvider"])
    input_name = session.get_inputs()[0].name
    output_name = session.get_outputs()[0].name
    onnx_output = session.run([output_name], {input_name: x})[0]

    max_abs_diff = float(np.max(np.abs(keras_output - onnx_output)))
    keras_classes = np.argmax(keras_output, axis=1)
    onnx_classes = np.argmax(onnx_output, axis=1)
    class_match_rate = float(np.mean(keras_classes == onnx_classes))

    return {
        "input_name": input_name,
        "output_name": output_name,
        "sample_count": int(x.shape[0]),
        "max_abs_diff": max_abs_diff,
        "class_match_rate": class_match_rate,
    }
