from __future__ import annotations

from pathlib import Path
from typing import Any

import tensorflow as tf


# Layer classifier (head). Bobotnya TIDAK PERNAH diambil dari model lama:
# head lama berukuran 16 kelas, head baru 6 kelas, dan meski dua layer di
# bawah ini kebetulan sama bentuknya, keduanya sudah terlanjur menyesuaikan
# diri ke tugas 16 kelas. Head selalu dilatih dari nol.
CLASSIFIER_LAYERS = ("classifier_batch_norm", "classifier_dense", "probabilities")


def build_model(config: dict[str, Any]) -> tuple[tf.keras.Model, tf.keras.Model]:
    if config["model"]["backbone"] != "EfficientNetV2B0":
        raise ValueError("Versi v1 hanya mendukung EfficientNetV2B0.")

    input_size = int(config["model"]["input_size"])
    num_classes = int(config["model"]["num_classes"])
    dropout_1 = float(config["regularization"]["dropout_1"])
    dropout_2 = float(config["regularization"]["dropout_2"])
    pretrained = config["model"].get("pretrained", "imagenet")

    class_names = config["model"]["classes"]
    if len(class_names) != num_classes:
        raise ValueError(
            f"num_classes ({num_classes}) tidak sama dengan jumlah entri classes "
            f"({len(class_names)}) di config: {class_names}"
        )

    inputs = tf.keras.Input(shape=(input_size, input_size, 3), name="input_image")
    backbone = tf.keras.applications.EfficientNetV2B0(
        include_top=False,
        weights=pretrained,
        include_preprocessing=True,
        input_tensor=inputs,
    )
    x = tf.keras.layers.GlobalAveragePooling2D(name="global_average_pooling")(backbone.output)
    x = tf.keras.layers.BatchNormalization(name="classifier_batch_norm")(x)
    x = tf.keras.layers.Dropout(dropout_1, name="classifier_dropout_1")(x)
    x = tf.keras.layers.Dense(256, activation="relu", name="classifier_dense")(x)
    x = tf.keras.layers.Dropout(dropout_2, name="classifier_dropout_2")(x)
    outputs = tf.keras.layers.Dense(num_classes, activation="softmax", name="probabilities")(x)

    model = tf.keras.Model(inputs=inputs, outputs=outputs, name="tobacco_efficientnetv2b0")

    source = config["model"].get("init_backbone_from")
    if source:
        load_backbone_weights(model, source)

    return model, backbone


def load_backbone_weights(model: tf.keras.Model, source_path: str | Path) -> dict[str, Any]:
    """Muat bobot backbone dari model lama, tanpa classifier-nya.

    Dipakai untuk memindahkan backbone EfficientNetV2-B0 yang sudah ter-fine-tune
    pada citra daun tembakau ke model 6 kelas yang baru. Pencocokan dilakukan per
    nama layer dan bentuk bobot, jadi head dengan jumlah kelas berbeda otomatis
    tidak ikut termuat.
    """
    path = Path(source_path)
    if not path.exists():
        raise FileNotFoundError(
            f"init_backbone_from menunjuk file yang tidak ada: {path}. "
            "Perbaiki path di config, atau set null untuk mulai dari ImageNet."
        )

    print(f"[INIT] Memuat bobot backbone dari model lama: {path}")
    source_model = tf.keras.models.load_model(path, compile=False)
    source_layers = {layer.name: layer for layer in source_model.layers}

    loaded: list[str] = []
    skipped_head: list[str] = []
    shape_mismatch: list[str] = []
    not_found: list[str] = []

    for layer in model.layers:
        if not layer.weights:
            continue
        if layer.name in CLASSIFIER_LAYERS:
            skipped_head.append(layer.name)
            continue

        source_layer = source_layers.get(layer.name)
        if source_layer is None:
            not_found.append(layer.name)
            continue

        target_shapes = [tuple(w.shape) for w in layer.weights]
        source_shapes = [tuple(w.shape) for w in source_layer.weights]
        if target_shapes != source_shapes:
            shape_mismatch.append(layer.name)
            continue

        layer.set_weights(source_layer.get_weights())
        loaded.append(layer.name)

    del source_model

    summary = {
        "source": str(path),
        "loaded_layers": len(loaded),
        "skipped_classifier": skipped_head,
        "shape_mismatch": shape_mismatch,
        "not_found_in_source": not_found,
    }
    print(
        f"[INIT] Backbone dimuat: {len(loaded)} layer. "
        f"Classifier dilewati (dibuat baru): {skipped_head}."
    )
    if shape_mismatch:
        print(f"[INIT] Bentuk tidak cocok, dilewati: {shape_mismatch}")
    if not_found:
        print(f"[INIT] Tidak ada di model sumber, dilewati: {not_found}")
    if not loaded:
        raise RuntimeError(
            "Tidak ada satu pun layer backbone yang berhasil dimuat dari "
            f"{path}. Arsitektur model sumber kemungkinan berbeda."
        )
    return summary


def compile_model(model: tf.keras.Model, config: dict[str, Any], learning_rate: float) -> None:
    optimizer_name = config["training"].get("optimizer", "AdamW")
    if optimizer_name != "AdamW":
        raise ValueError("Versi v1 hanya mendukung optimizer AdamW.")

    optimizer = tf.keras.optimizers.AdamW(learning_rate=learning_rate)
    loss = tf.keras.losses.CategoricalCrossentropy(
        label_smoothing=float(config["training"].get("label_smoothing", 0.0))
    )
    model.compile(
        optimizer=optimizer,
        loss=loss,
        metrics=[tf.keras.metrics.CategoricalAccuracy(name="accuracy")],
    )


def freeze_backbone(backbone: tf.keras.Model) -> None:
    backbone.trainable = False


def unfreeze_last_backbone_layers(backbone: tf.keras.Model, unfreeze_ratio: float) -> None:
    backbone.trainable = True
    layer_count = len(backbone.layers)
    trainable_from = max(0, int(layer_count * (1.0 - unfreeze_ratio)))

    for index, layer in enumerate(backbone.layers):
        should_train = index >= trainable_from
        if isinstance(layer, tf.keras.layers.BatchNormalization):
            layer.trainable = False
        else:
            layer.trainable = should_train
