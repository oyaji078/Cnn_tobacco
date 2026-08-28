from __future__ import annotations

import json
import shutil
from pathlib import Path
from typing import Any

import matplotlib.pyplot as plt
import numpy as np
import tensorflow as tf
from sklearn.metrics import accuracy_score, classification_report, confusion_matrix, f1_score


def collect_probabilities(model: tf.keras.Model, dataset: tf.data.Dataset) -> tuple[np.ndarray, np.ndarray]:
    labels: list[np.ndarray] = []
    probabilities: list[np.ndarray] = []
    for images, batch_labels in dataset:
        probabilities.append(model.predict(images, verbose=0))
        labels.append(batch_labels.numpy())

    y_true_one_hot = np.concatenate(labels, axis=0)
    y_prob = np.concatenate(probabilities, axis=0)
    return np.argmax(y_true_one_hot, axis=1), y_prob


def metrics_from_probabilities(
    y_true: np.ndarray,
    y_prob: np.ndarray,
    class_names: list[str],
) -> dict[str, Any]:
    """Metrik dihitung dari probabilitas supaya snapshot tunggal dan ensemble
    (yang tidak punya optimizer) bisa dibandingkan dengan cara yang sama."""
    label_ids = np.arange(len(class_names))
    y_pred = np.argmax(y_prob, axis=1)

    # Cross-entropy tanpa label smoothing, jadi angkanya tidak persis sama
    # dengan loss saat training (yang pakai label_smoothing 0.05).
    clipped = np.clip(y_prob, 1e-7, 1.0)
    loss = float(-np.mean(np.log(clipped[np.arange(len(y_true)), y_true])))

    report = classification_report(
        y_true, y_pred, labels=label_ids, target_names=class_names, output_dict=True, zero_division=0
    )
    matrix = confusion_matrix(y_true, y_pred, labels=label_ids)
    return {
        "loss": loss,
        "accuracy": float(accuracy_score(y_true, y_pred)),
        "macro_f1": float(f1_score(y_true, y_pred, average="macro", labels=label_ids, zero_division=0)),
        "classification_report": report,
        "confusion_matrix": matrix.tolist(),
    }


def build_snapshot_ensemble(snapshot_paths: list[Path], input_size: int) -> tf.keras.Model:
    """Gabungkan snapshot jadi satu model yang merata-ratakan probabilitasnya.

    Inilah tujuan asli snapshot training: rata-rata beberapa minimum lebih
    stabil daripada memilih satu snapshot lewat val set yang cuma 138 gambar.
    """
    inputs = tf.keras.Input(shape=(input_size, input_size, 3), name="input_image")
    branch_outputs = []
    for index, snapshot_path in enumerate(snapshot_paths, start=1):
        member = tf.keras.models.load_model(snapshot_path)
        # Nama tiap sub-model harus unik supaya graf gabungan valid.
        member._name = f"snapshot_{index}"
        member.trainable = False
        branch_outputs.append(member(inputs))

    averaged = tf.keras.layers.Average(name="probabilities")(branch_outputs)
    return tf.keras.Model(inputs=inputs, outputs=averaged, name="snapshot_ensemble")


def select_best_model(
    snapshot_paths: list[Path],
    valid_ds: tf.data.Dataset,
    test_ds: tf.data.Dataset,
    class_names: list[str],
    reports_dir: Path,
    best_dir: Path,
    input_size: int,
) -> dict[str, Any]:
    reports_dir.mkdir(parents=True, exist_ok=True)
    best_dir.mkdir(parents=True, exist_ok=True)

    candidates: list[dict[str, Any]] = []
    valid_prob_stack: list[np.ndarray] = []
    test_prob_stack: list[np.ndarray] = []
    y_valid: np.ndarray | None = None
    y_test: np.ndarray | None = None

    for snapshot_path in snapshot_paths:
        model = tf.keras.models.load_model(snapshot_path)
        y_valid, valid_prob = collect_probabilities(model, valid_ds)
        y_test, test_prob = collect_probabilities(model, test_ds)
        del model

        valid_prob_stack.append(valid_prob)
        test_prob_stack.append(test_prob)
        candidates.append({
            "name": snapshot_path.name,
            "kind": "snapshot",
            "path": str(snapshot_path),
            "validation": metrics_from_probabilities(y_valid, valid_prob, class_names),
            "test": metrics_from_probabilities(y_test, test_prob, class_names),
        })
        print(
            f"  {snapshot_path.name}: val macro_f1="
            f"{candidates[-1]['validation']['macro_f1']:.4f} "
            f"test macro_f1={candidates[-1]['test']['macro_f1']:.4f}"
        )

    if not candidates or y_valid is None or y_test is None:
        raise ValueError("Tidak ada snapshot yang bisa dievaluasi.")

    ensemble_candidate: dict[str, Any] | None = None
    if len(snapshot_paths) > 1:
        ensemble_valid = np.mean(valid_prob_stack, axis=0)
        ensemble_test = np.mean(test_prob_stack, axis=0)
        ensemble_candidate = {
            "name": "ensemble",
            "kind": "ensemble",
            "path": None,
            "members": [path.name for path in snapshot_paths],
            "validation": metrics_from_probabilities(y_valid, ensemble_valid, class_names),
            "test": metrics_from_probabilities(y_test, ensemble_test, class_names),
        }
        candidates.append(ensemble_candidate)
        print(
            f"  ensemble ({len(snapshot_paths)} snapshot): val macro_f1="
            f"{ensemble_candidate['validation']['macro_f1']:.4f} "
            f"test macro_f1={ensemble_candidate['test']['macro_f1']:.4f}"
        )

    best = max(
        candidates,
        key=lambda item: (item["validation"]["macro_f1"], -item["validation"]["loss"]),
    )
    best_keras_path = best_dir / "best_model.keras"

    if best["kind"] == "ensemble":
        try:
            ensemble_model = build_snapshot_ensemble(snapshot_paths, input_size)
            ensemble_model.save(best_keras_path)
            print(f"Model terpilih: ENSEMBLE dari {len(snapshot_paths)} snapshot.")
        except Exception as error:  # noqa: BLE001
            # Lebih baik turun ke snapshot terbaik daripada menggagalkan
            # pipeline setelah training belasan jam.
            print(f"[WARN] Gagal membangun model ensemble: {error}")
            print("[WARN] Fallback ke snapshot tunggal terbaik.")
            best = max(
                (item for item in candidates if item["kind"] == "snapshot"),
                key=lambda item: (item["validation"]["macro_f1"], -item["validation"]["loss"]),
            )
            shutil.copy2(Path(best["path"]), best_keras_path)
    else:
        shutil.copy2(Path(best["path"]), best_keras_path)
        print(f"Model terpilih: {best['name']} (snapshot tunggal).")

    metrics = {
        "best_model": best["name"],
        "best_model_kind": best["kind"],
        "best_model_path": str(best_keras_path),
        "candidates": candidates,
    }
    (reports_dir / "metrics.json").write_text(json.dumps(metrics, indent=2), encoding="utf-8")

    report_text = classification_report_from_dict(best["test"]["classification_report"])
    (reports_dir / "classification_report.txt").write_text(report_text, encoding="utf-8")
    save_confusion_matrix(best["test"]["confusion_matrix"], class_names, reports_dir / "confusion_matrix.png")

    return metrics


def classification_report_from_dict(report: dict[str, Any]) -> str:
    lines = ["Classification report untuk model terbaik pada test set", ""]
    for label, values in report.items():
        if isinstance(values, dict):
            lines.append(
                f"{label}: precision={values.get('precision', 0):.4f}, "
                f"recall={values.get('recall', 0):.4f}, "
                f"f1-score={values.get('f1-score', 0):.4f}, "
                f"support={values.get('support', 0)}"
            )
        else:
            lines.append(f"{label}: {values}")
    return "\n".join(lines)


def save_confusion_matrix(matrix: list[list[int]], class_names: list[str], output_path: Path) -> None:
    array = np.array(matrix)
    # Skala figur mengikuti jumlah kelas supaya 16 label tetap terbaca.
    side = max(6.0, 0.55 * len(class_names) + 4.0)
    cell_fontsize = 8 if len(class_names) > 8 else 10
    fig, ax = plt.subplots(figsize=(side + 1.0, side))
    image = ax.imshow(array, interpolation="nearest", cmap=plt.cm.Blues)
    ax.figure.colorbar(image, ax=ax)
    ax.set(
        xticks=np.arange(array.shape[1]),
        yticks=np.arange(array.shape[0]),
        xticklabels=class_names,
        yticklabels=class_names,
        ylabel="True label",
        xlabel="Predicted label",
        title="Confusion Matrix",
    )
    plt.setp(ax.get_xticklabels(), rotation=30, ha="right", rotation_mode="anchor")

    threshold = array.max() / 2.0 if array.size else 0
    for i in range(array.shape[0]):
        for j in range(array.shape[1]):
            ax.text(
                j,
                i,
                format(array[i, j], "d"),
                ha="center",
                va="center",
                fontsize=cell_fontsize,
                color="white" if array[i, j] > threshold else "black",
            )

    fig.tight_layout()
    fig.savefig(output_path, dpi=160)
    plt.close(fig)
