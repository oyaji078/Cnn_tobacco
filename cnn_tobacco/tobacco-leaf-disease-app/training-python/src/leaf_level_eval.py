"""Evaluasi test set pada level DAUN SUMBER, bukan per gambar.

Sebagian daun difoto lebih dari sekali — citra TV3 (daun utuh) dan TV6 (crop
fragmen penyakit) berasal dari daun yang sama. Menilai per gambar
memperlakukan dua tampilan dari daun yang sama sebagai dua sampel independen,
padahal bukan. Skrip ini menggabungkan tampilan-tampilan itu lebih dulu.

Pengelompokan dibaca dari `manifest.csv` di folder dataset, bukan ditebak dari
nama file, sehingga sumber gambar apa pun ikut tergabung dengan benar.

Metode utama: rata-rata vektor probability seluruh tampilan, lalu argmax.
Majority voting ikut dihitung sebagai pembanding saja.

Hanya MEMBACA model dan dataset. Tidak melatih, tidak mengubah apa pun.

Jalankan dari folder training-python:
    .venv\\Scripts\\python.exe src\\leaf_level_eval.py
"""

from __future__ import annotations

import csv
import json
import re
import sys
from collections import defaultdict
from pathlib import Path

import matplotlib

matplotlib.use("Agg")

import matplotlib.pyplot as plt
import numpy as np
import tensorflow as tf
from sklearn.metrics import (
    accuracy_score,
    classification_report,
    confusion_matrix,
    f1_score,
    precision_recall_fscore_support,
)

from dataset import _cast_images, load_config, validate_dataset


TRAINING_ROOT = Path(__file__).resolve().parents[1]
REPORTS_DIR = TRAINING_ROOT / "reports"
MODEL_PATH = TRAINING_ROOT / "models" / "best" / "best_model.keras"

CONFUSION_PNG = REPORTS_DIR / "leaf_level_confusion_matrix.png"
REPORT_TXT = REPORTS_DIR / "leaf_level_classification_report.txt"
PREDICTIONS_CSV = REPORTS_DIR / "leaf_level_predictions.csv"

METRICS_JSON = REPORTS_DIR / "metrics.json"

# Pola lama `IMG_?\d+` hanya cocok untuk nama file TV3/TV6. Setelah dataset
# ditambah, pola itu berbahaya: foto kamera bernama IMG_20260822_140720_196
# ikut tercocok dan seluruh foto satu tanggal akan dianggap SATU daun,
# sedangkan file Lepak dan Roboflow tidak cocok sama sekali. Pengelompokan
# sekarang diambil dari manifest.csv yang ditulis src/rebalance_dataset.py,
# yang menggabungkan berdasarkan id daun, nama dasar augmentasi, md5, dan
# perceptual hash sekaligus.
SOURCE_ID_PATTERN = re.compile(r"IMG_?\d+")


def load_unit_map(config) -> tuple[dict[tuple[str, str], str], dict[str, int]]:
    """Peta (kelas, nama file) -> id unit untuk split test, plus jumlah unit
    per kelas sebagai angka harapan support."""
    manifest = Path(config["dataset"]["path"]) / "manifest.csv"
    if not manifest.exists():
        raise SystemExit(
            f"manifest.csv tidak ada di {manifest}.\n"
            "Jalankan src/rebalance_dataset.py lebih dulu, atau arahkan dataset.path "
            "ke folder hasil script itu."
        )

    unit_of: dict[tuple[str, str], str] = {}
    units_per_class: dict[str, set[str]] = defaultdict(set)
    with manifest.open("r", encoding="utf-8", newline="") as handle:
        for row in csv.DictReader(handle):
            if row["split_baru"] != "test":
                continue
            key = (row["kelas"], row["nama_file"])
            unit_of[key] = row["unit_id"]
            units_per_class[row["kelas"]].add(row["unit_id"])

    if not unit_of:
        raise SystemExit(f"Tidak ada baris split test di {manifest}.")
    return unit_of, {name: len(ids) for name, ids in units_per_class.items()}


def load_image_level_metrics() -> dict:
    """Angka image-level diambil dari metrics.json hasil run terakhir, supaya
    pembanding di bagian 9 tidak pernah tertinggal dari model yang dipakai."""
    if not METRICS_JSON.exists():
        raise SystemExit(f"{METRICS_JSON} tidak ada. Jalankan training lebih dulu.")
    metrics = json.loads(METRICS_JSON.read_text(encoding="utf-8"))
    chosen = next(
        (item for item in metrics["candidates"] if item["name"] == metrics["best_model"]),
        None,
    )
    if chosen is None:
        raise SystemExit(
            f"Kandidat '{metrics['best_model']}' tidak ada di metrics.json."
        )
    report = chosen["test"]["classification_report"]
    total = int(round(report["macro avg"]["support"]))
    return {
        "name": metrics["best_model"],
        "total": total,
        "accuracy": float(chosen["test"]["accuracy"]),
        "correct": int(round(chosen["test"]["accuracy"] * total)),
        "macro_f1": float(chosen["test"]["macro_f1"]),
    }


FOCUS_LEAVES = {"IMG_9301": "cmv", "IMG_7904": "tmv", "IMG_8977": "wildfire"}

lines: list[str] = []


def emit(text: str = "") -> None:
    print(text)
    lines.append(text)


def header(title: str) -> None:
    emit()
    emit("=" * 78)
    emit(title)
    emit("=" * 78)


def run_inference(config):
    """Inference test set dengan preprocessing identik pipeline evaluasi."""
    split_paths = validate_dataset(config)
    classes = list(config["model"]["classes"])
    input_size = int(config["model"]["input_size"])
    batch_size = int(config["training"]["batch_size"])

    raw = tf.keras.utils.image_dataset_from_directory(
        split_paths["test"],
        label_mode="categorical",
        class_names=classes,
        image_size=(input_size, input_size),
        batch_size=batch_size,
        shuffle=False,
    )
    file_paths = list(raw.file_paths)
    dataset = raw.map(_cast_images)

    model = tf.keras.models.load_model(MODEL_PATH, compile=False)

    probabilities, truths = [], []
    for images, labels in dataset:
        probabilities.append(model.predict(images, verbose=0))
        truths.append(labels.numpy())

    y_prob = np.concatenate(probabilities, axis=0)
    y_true = np.argmax(np.concatenate(truths, axis=0), axis=1)
    return file_paths, y_prob, y_true, classes, model


def group_by_leaf(file_paths, y_prob, y_true, classes, unit_of):
    leaves: dict[str, dict] = defaultdict(
        lambda: {"probs": [], "files": [], "true": set()}
    )
    for index, path in enumerate(file_paths):
        file = Path(path)
        name = file.name
        unit_id = unit_of.get((file.parent.name, name))
        if unit_id is None:
            raise SystemExit(
                f"File tidak ada di manifest.csv, tidak bisa dikelompokkan: "
                f"{file.parent.name}/{name}"
            )
        # Untuk citra TV3/TV6, id daun aslinya dipakai sebagai label supaya
        # laporan tetap terbaca seperti sebelumnya. Sumber lain memakai id unit
        # dari manifest, karena namanya memang tidak memuat id daun.
        match = SOURCE_ID_PATTERN.search(name) if name.startswith("TV") else None
        entry = leaves[match.group(0) if match else f"unit_{unit_id}"]
        entry["probs"].append(y_prob[index])
        entry["files"].append(name)
        entry["true"].add(int(y_true[index]))

    # Gate: satu daun tidak boleh punya lebih dari satu true class.
    inconsistent = {sid: e["true"] for sid, e in leaves.items() if len(e["true"]) > 1}
    if inconsistent:
        raise SystemExit(f"Daun dengan true class tidak konsisten: {inconsistent}")

    return leaves


def majority_vote(view_preds: list[int], view_confs: list[float]) -> tuple[int, str]:
    """Voting mayoritas. Seri dipecah lewat confidence tertinggi antar view."""
    counts: dict[int, int] = defaultdict(int)
    for pred in view_preds:
        counts[pred] += 1
    top = max(counts.values())
    winners = [cls for cls, count in counts.items() if count == top]
    if len(winners) == 1:
        return winners[0], "mayoritas"
    best_index = int(np.argmax(view_confs))
    return view_preds[best_index], "seri -> confidence tertinggi"


def main() -> int:
    config = load_config(TRAINING_ROOT / "configs" / "train_config.yaml")
    REPORTS_DIR.mkdir(parents=True, exist_ok=True)

    emit("=" * 78)
    emit("EVALUASI LEVEL SOURCE LEAF - MODEL 6 KELAS (snapshot_2.keras)")
    emit("=" * 78)
    emit(f"Model    : {MODEL_PATH}")
    emit(f"Metode   : rata-rata vektor probability antar view, lalu argmax")
    emit(f"Pembanding: majority voting")

    header("1. INFERENCE TEST SET")
    file_paths, y_prob, y_true, classes, model = run_inference(config)
    emit(f"  Urutan kelas  : {classes}")
    emit(f"  Output shape  : {model.output_shape}")
    emit(f"  Jumlah gambar : {len(file_paths)}")
    emit("  Shuffle=False, tanpa augmentasi, normalisasi di dalam model.")

    header("2. PENGELOMPOKAN PER SOURCE LEAF")
    unit_of, expected_leaf_support = load_unit_map(config)
    image_level = load_image_level_metrics()
    leaves = group_by_leaf(file_paths, y_prob, y_true, classes, unit_of)
    view_counts = defaultdict(int)
    for entry in leaves.values():
        view_counts[len(entry["probs"])] += 1
    emit(f"  Total daun sumber : {len(leaves)}")
    emit(f"  Sebaran jumlah view per daun: {dict(sorted(view_counts.items()))}")
    emit("  [PASS] setiap daun punya true class yang konsisten di semua view")

    # ---------- 3. Agregasi ----------
    header("3. PREDIKSI LEAF-LEVEL (probability averaging)")
    records = []
    for source_id in sorted(leaves):
        entry = leaves[source_id]
        stacked = np.stack(entry["probs"], axis=0)
        mean_probs = stacked.mean(axis=0)
        pred = int(np.argmax(mean_probs))
        true = next(iter(entry["true"]))

        view_preds = [int(np.argmax(p)) for p in entry["probs"]]
        view_confs = [float(np.max(p)) for p in entry["probs"]]
        vote_pred, vote_note = majority_vote(view_preds, view_confs)

        records.append(
            {
                "source_id": source_id,
                "true": true,
                "true_class": classes[true],
                "pred": pred,
                "predicted_class": classes[pred],
                "confidence": float(mean_probs[pred]),
                "correct": pred == true,
                "num_views": len(entry["probs"]),
                "files": entry["files"],
                "view_preds": [classes[p] for p in view_preds],
                "view_confs": view_confs,
                "mean_probs": mean_probs,
                "vote_pred": vote_pred,
                "vote_class": classes[vote_pred],
                "vote_correct": vote_pred == true,
                "vote_note": vote_note,
            }
        )

    leaf_true = np.array([r["true"] for r in records])
    leaf_pred = np.array([r["pred"] for r in records])
    vote_pred_all = np.array([r["vote_pred"] for r in records])

    correct = int((leaf_true == leaf_pred).sum())
    total = len(records)
    wrong = [r for r in records if not r["correct"]]

    emit(f"  Total daun   : {total}")
    emit(f"  Benar        : {correct}")
    emit(f"  Salah        : {len(wrong)}")
    emit(f"  Accuracy     : {correct / total:.6f}  ({correct}/{total})")

    vote_correct = int((leaf_true == vote_pred_all).sum())
    emit()
    emit(f"  Pembanding majority voting: {vote_correct}/{total} = {vote_correct / total:.6f}")
    ties = sum(1 for r in records if r["vote_note"].startswith("seri"))
    emit(f"  Kasus seri pada voting    : {ties} dari {total}")
    emit("  Dengan hanya 2 view per daun, voting hampir selalu seri 1-1 dan")
    emit("  terpaksa jatuh ke confidence tertinggi. Itu sebabnya probability")
    emit("  averaging dipakai sebagai metode utama, bukan voting.")

    if wrong:
        emit()
        emit("  Daun yang salah setelah penggabungan:")
        for r in wrong:
            emit(
                f"     {r['source_id']:<20} {r['true_class']} -> {r['predicted_class']} "
                f"(conf rata-rata {r['confidence']:.4f})"
            )

    # ---------- 4. Metrik ----------
    header("4. METRIK LEAF-LEVEL")
    label_ids = list(range(len(classes)))
    precision, recall, f1, support = precision_recall_fscore_support(
        leaf_true, leaf_pred, labels=label_ids, zero_division=0
    )

    emit(f"  {'kelas':<12} {'precision':>10} {'recall':>9} {'f1':>9} {'support':>9} {'harapan':>9}")
    emit("  " + "-" * 62)
    support_ok = True
    for index, name in enumerate(classes):
        expected = expected_leaf_support[name]
        good = int(support[index]) == expected
        support_ok = support_ok and good
        emit(
            f"  {name:<12} {precision[index]:>10.4f} {recall[index]:>9.4f} "
            f"{f1[index]:>9.4f} {int(support[index]):>9} {expected:>9}"
            + ("" if good else "  <-- TIDAK COCOK")
        )

    macro_p, macro_r, macro_f1, _ = precision_recall_fscore_support(
        leaf_true, leaf_pred, labels=label_ids, average="macro", zero_division=0
    )
    weighted_f1 = f1_score(leaf_true, leaf_pred, labels=label_ids, average="weighted", zero_division=0)
    accuracy = accuracy_score(leaf_true, leaf_pred)

    emit("  " + "-" * 62)
    emit(f"  {'macro avg':<12} {macro_p:>10.4f} {macro_r:>9.4f} {macro_f1:>9.4f} {total:>9}")
    emit(f"  {'weighted F1':<12} {weighted_f1:>30.4f}")
    emit(f"  {'accuracy':<12} {accuracy:>30.4f}")
    emit()
    harapan_ringkas = "/".join(str(expected_leaf_support[name]) for name in classes)
    emit(f"  [{'PASS' if support_ok else 'GAGAL'}] support daun sesuai harapan "
         f"({harapan_ringkas} = {sum(expected_leaf_support.values())})")

    # ---------- 5. Confusion matrix ----------
    matrix = confusion_matrix(leaf_true, leaf_pred, labels=label_ids)
    header("5. CONFUSION MATRIX LEAF-LEVEL")
    emit("      " + "".join(f"{c[:9]:>11}" for c in classes))
    for i, name in enumerate(classes):
        emit(f"  {name:<10}" + "".join(f"{matrix[i][j]:>11}" for j in range(len(classes))))

    figure, axis = plt.subplots(figsize=(8.5, 7.2))
    image = axis.imshow(matrix, cmap="Blues")
    axis.set_xticks(range(len(classes)), classes, rotation=45, ha="right")
    axis.set_yticks(range(len(classes)), classes)
    axis.set_xlabel("Predicted leaf class")
    axis.set_ylabel("True leaf class")
    axis.set_title(
        f"Confusion matrix level source leaf\n"
        f"{total} daun, accuracy {accuracy:.4f} ({correct}/{total}), macro F1 {macro_f1:.4f}"
    )
    threshold = matrix.max() / 2 if matrix.max() else 0
    for i in range(len(classes)):
        for j in range(len(classes)):
            axis.text(
                j, i, str(matrix[i][j]), ha="center", va="center",
                color="white" if matrix[i][j] > threshold else "black",
                fontsize=12,
            )
    figure.colorbar(image, ax=axis, shrink=0.8)
    figure.tight_layout()
    figure.savefig(CONFUSION_PNG, dpi=140)
    plt.close(figure)

    # ---------- 6. Classification report ----------
    text_report = classification_report(
        leaf_true, leaf_pred, labels=label_ids, target_names=classes, digits=4, zero_division=0
    )
    REPORT_TXT.write_text(
        "Classification report level SOURCE LEAF (bukan per gambar)\n"
        f"Model    : {MODEL_PATH.name} (snapshot_2)\n"
        f"Agregasi : rata-rata vektor probability antar view, lalu argmax\n"
        f"Total    : {total} daun dari {len(file_paths)} gambar\n"
        f"Support dihitung dalam JUMLAH DAUN.\n\n"
        + text_report
        + f"\nmacro precision : {macro_p:.4f}\n"
        f"macro recall    : {macro_r:.4f}\n"
        f"macro F1        : {macro_f1:.4f}\n"
        f"weighted F1     : {weighted_f1:.4f}\n"
        f"accuracy        : {accuracy:.6f} ({correct}/{total})\n",
        encoding="utf-8",
    )

    # ---------- 7. CSV ----------
    with PREDICTIONS_CSV.open("w", newline="", encoding="utf-8") as handle:
        writer = csv.writer(handle)
        writer.writerow(
            [
                "source_id", "true_class", "predicted_class", "confidence", "correct",
                "num_views", "view_filenames", "view_predictions", "view_confidences",
                "majority_vote_class", "majority_vote_correct", "majority_vote_note",
            ]
            + [f"prob_{c}" for c in classes]
        )
        for r in records:
            writer.writerow(
                [
                    r["source_id"], r["true_class"], r["predicted_class"],
                    f"{r['confidence']:.6f}", r["correct"], r["num_views"],
                    "|".join(r["files"]), "|".join(r["view_preds"]),
                    "|".join(f"{c:.6f}" for c in r["view_confs"]),
                    r["vote_class"], r["vote_correct"], r["vote_note"],
                ]
                + [f"{p:.6f}" for p in r["mean_probs"]]
            )

    # ---------- 8. Tiga daun bermasalah ----------
    header("8. TIGA DAUN YANG SEBELUMNYA BERMASALAH")
    by_id = {r["source_id"]: r for r in records}
    for source_id, expected_class in FOCUS_LEAVES.items():
        r = by_id.get(source_id)
        if r is None:
            emit(f"  {source_id}: tidak ditemukan di test set.")
            continue

        emit()
        emit(f"  {source_id}  (true class: {r['true_class']}, harapan: {expected_class})")
        entry = leaves[source_id]
        for name, probs in zip(entry["files"], entry["probs"]):
            pred_index = int(np.argmax(probs))
            view = "TV3" if name.startswith("TV3") else ("TV6" if name.startswith("TV6") else "?")
            mark = "BENAR" if pred_index == r["true"] else "SALAH"
            emit(f"     [{view}] {name}")
            emit(
                f"           prediksi = {classes[pred_index]:<11} conf = {probs[pred_index]:.4f}  "
                f"p(true={r['true_class']}) = {probs[r['true']]:.4f}   -> {mark}"
            )
        emit("           " + "  ".join(f"{c}={p:.4f}" for c, p in zip(classes, r["mean_probs"])))
        emit(
            f"     RATA-RATA -> prediksi final = {r['predicted_class']} "
            f"(conf {r['confidence']:.4f})  => {'BENAR' if r['correct'] else 'SALAH'}"
        )
        if r["correct"]:
            emit("     Penggabungan dua view MENYELAMATKAN daun ini.")
        else:
            emit("     Penggabungan dua view TIDAK menolong: kedua view sama-sama salah.")

    # ---------- 9. Perbandingan ----------
    header("9. PERBANDINGAN IMAGE LEVEL vs LEAF LEVEL")
    emit("  IMAGE LEVEL")
    emit(f"    model: {image_level['name']}")
    emit(f"    {image_level['total']} gambar")
    emit(f"    accuracy = {image_level['correct']}/{image_level['total']} = {image_level['accuracy'] * 100:.4f}%")
    emit(f"    macro F1 = {image_level['macro_f1']:.4f}")
    emit()
    emit("  LEAF LEVEL")
    emit(f"    {total} daun")
    emit(f"    accuracy = {correct}/{total} = {accuracy * 100:.4f}%")
    emit(f"    macro F1 = {macro_f1:.4f}")

    header("FILE LAPORAN")
    emit(f"  {CONFUSION_PNG}")
    emit(f"  {REPORT_TXT}")
    emit(f"  {PREDICTIONS_CSV}")
    emit()
    emit("  Tidak ada training, tidak ada perubahan dataset/model/config.")

    (REPORTS_DIR / "leaf_level_eval_log.txt").write_text("\n".join(lines) + "\n", encoding="utf-8")
    return 0


if __name__ == "__main__":
    sys.exit(main())
