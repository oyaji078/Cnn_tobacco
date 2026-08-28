from __future__ import annotations

import json
import random
from pathlib import Path
from typing import Any

import numpy as np
import tensorflow as tf
import yaml


AUTOTUNE = tf.data.AUTOTUNE
IMAGE_EXTENSIONS = {".jpg", ".jpeg", ".png", ".webp", ".bmp"}


def load_config(config_path: str | Path) -> dict[str, Any]:
    path = Path(config_path)
    with path.open("r", encoding="utf-8") as handle:
        config = yaml.safe_load(handle)
    return config


def set_global_seed(seed: int) -> None:
    random.seed(seed)
    np.random.seed(seed)
    tf.keras.utils.set_random_seed(seed)


def resolve_path(path_value: str | Path, base_dir: str | Path) -> Path:
    path = Path(path_value)
    if path.is_absolute():
        return path
    return Path(base_dir).resolve() / path


def validate_dataset(config: dict[str, Any]) -> dict[str, Path]:
    root = Path(config["dataset"]["path"])
    split_paths = {
        "train": root / config["dataset"]["train_dir"],
        "valid": root / config["dataset"]["valid_dir"],
        "test": root / config["dataset"]["test_dir"],
    }
    missing = [str(path) for path in split_paths.values() if not path.exists()]
    if missing:
        raise FileNotFoundError(f"Dataset split tidak ditemukan: {json.dumps(missing, indent=2)}")

    validate_class_folders(config, split_paths)
    return split_paths


def validate_class_folders(config: dict[str, Any], split_paths: dict[str, Path]) -> None:
    """Pastikan folder kelas di disk sama persis dengan classes di config.

    image_dataset_from_directory dipanggil dengan class_names=classes, sehingga
    folder kelas yang TIDAK terdaftar di config akan diabaikan diam-diam. Pada
    perpindahan 16 -> 6 kelas itu berbahaya: dataset yang salah tunjuk akan
    tetap jalan dan melatih model dengan data yang tidak diharapkan. Gate ini
    membuat ketidakcocokan langsung gagal, bukan lolos tanpa suara.
    """
    expected = list(config["model"]["classes"])
    expected_set = set(expected)
    problems: list[str] = []

    for split_name, split_dir in split_paths.items():
        actual = sorted(p.name for p in split_dir.iterdir() if p.is_dir())
        actual_set = set(actual)

        for extra in sorted(actual_set - expected_set):
            problems.append(
                f"  [{split_name}] folder '{extra}' ada di disk tapi tidak terdaftar di config "
                "(akan diabaikan diam-diam)"
            )
        for absent in sorted(expected_set - actual_set):
            problems.append(f"  [{split_name}] kelas '{absent}' ada di config tapi folder-nya tidak ada")

    if problems:
        raise ValueError(
            "Folder kelas di dataset tidak cocok dengan config:\n"
            + "\n".join(problems)
            + f"\n\nclasses di config ({len(expected)}): {expected}"
        )


def _cast_images(images: tf.Tensor, labels: tf.Tensor) -> tuple[tf.Tensor, tf.Tensor]:
    return tf.cast(images, tf.float32), labels


def build_augmentation(input_size: int) -> tf.keras.Sequential:
    return tf.keras.Sequential(
        [
            tf.keras.layers.RandomFlip("horizontal"),
            tf.keras.layers.RandomRotation(0.15),
            tf.keras.layers.RandomZoom(0.15),
            tf.keras.layers.RandomContrast(0.1),
        ],
        name="training_augmentation",
    )


def load_image_datasets(config: dict[str, Any]) -> tuple[tf.data.Dataset, tf.data.Dataset, tf.data.Dataset]:
    split_paths = validate_dataset(config)
    classes = config["model"]["classes"]
    input_size = int(config["model"]["input_size"])
    batch_size = int(config["training"]["batch_size"])
    seed = int(config["training"]["random_seed"])

    common_kwargs = {
        "label_mode": "categorical",
        "class_names": classes,
        "image_size": (input_size, input_size),
        "batch_size": batch_size,
    }

    train_ds = tf.keras.utils.image_dataset_from_directory(
        split_paths["train"],
        shuffle=True,
        seed=seed,
        **common_kwargs,
    )
    valid_ds = tf.keras.utils.image_dataset_from_directory(
        split_paths["valid"],
        shuffle=False,
        **common_kwargs,
    )
    test_ds = tf.keras.utils.image_dataset_from_directory(
        split_paths["test"],
        shuffle=False,
        **common_kwargs,
    )

    augmentation = build_augmentation(input_size)
    train_ds = train_ds.map(_cast_images, num_parallel_calls=AUTOTUNE)
    train_ds = train_ds.map(
        lambda images, labels: (augmentation(images, training=True), labels),
        num_parallel_calls=AUTOTUNE,
    )
    valid_ds = valid_ds.map(_cast_images, num_parallel_calls=AUTOTUNE)
    test_ds = test_ds.map(_cast_images, num_parallel_calls=AUTOTUNE)

    return train_ds.prefetch(AUTOTUNE), valid_ds.prefetch(AUTOTUNE), test_ds.prefetch(AUTOTUNE)


def count_images_by_class(split_dir: Path, classes: list[str]) -> dict[str, int]:
    counts: dict[str, int] = {}
    for class_name in classes:
        class_dir = split_dir / class_name
        counts[class_name] = sum(
            1
            for path in class_dir.rglob("*")
            if path.is_file() and path.suffix.lower() in IMAGE_EXTENSIONS
        )
    return counts


def compute_class_weights(config: dict[str, Any]) -> dict[int, float] | None:
    if not bool(config["regularization"].get("class_weight", True)):
        return None

    split_paths = validate_dataset(config)
    classes = config["model"]["classes"]
    counts = count_images_by_class(split_paths["train"], classes)
    total = sum(counts.values())
    class_count = len(classes)
    if total == 0:
        raise ValueError("Training dataset kosong.")

    weights = {}
    for index, class_name in enumerate(classes):
        count = counts[class_name]
        if count == 0:
            raise ValueError(f"Kelas training kosong: {class_name}")
        weights[index] = total / (class_count * count)
    return weights
