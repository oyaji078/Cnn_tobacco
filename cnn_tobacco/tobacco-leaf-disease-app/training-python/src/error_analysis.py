"""Error analysis test set untuk model 6 kelas yang sedang terpilih.

Hanya MEMBACA model dan dataset. Tidak melatih, tidak mengubah dataset, tidak
memindahkan atau mengganti nama satu pun file test asli.

Preprocessing dibuat identik dengan pipeline test saat training: dataset dibaca
lewat image_dataset_from_directory dengan class_names dari config, shuffle=False,
lalu di-cast ke float32. Normalisasi piksel terjadi di dalam model karena
EfficientNetV2B0 dibangun dengan include_preprocessing=True. Tidak ada
augmentasi - augmentasi memang hanya dipasang di split train.

Jalankan dari folder training-python:
    .venv\\Scripts\\python.exe src\\error_analysis.py
"""

from __future__ import annotations

import csv
import hashlib
import json
import shutil
import sys
from pathlib import Path

import matplotlib

matplotlib.use("Agg")

import matplotlib.pyplot as plt
import numpy as np
import tensorflow as tf
from PIL import Image

from dataset import _cast_images, load_config, validate_dataset


TRAINING_ROOT = Path(__file__).resolve().parents[1]
REPORTS_DIR = TRAINING_ROOT / "reports"
MODEL_PATH = TRAINING_ROOT / "models" / "best" / "best_model.keras"
SNAPSHOT_DIR = TRAINING_ROOT / "models" / "snapshots"

MISCLASSIFIED_CSV = REPORTS_DIR / "misclassified_test_images.csv"
LOW_CONF_CSV = REPORTS_DIR / "low_confidence_correct.csv"
MISCLASSIFIED_DIR = REPORTS_DIR / "misclassified_images"
CONTACT_SHEET = REPORTS_DIR / "misclassified_contact_sheet.png"

METRICS_JSON = REPORTS_DIR / "metrics.json"

# Dulu di sini ada daftar pasangan error yang ditulis tangan (cmv->healthy = 1,
# tmv->healthy = 2, wildfire->frog_eye = 2) beserta total 72/67/5. Angka itu
# milik satu model tertentu, jadi setiap kali model dilatih ulang gate-nya
# GAGAL walaupun tidak ada yang salah. Lebih buruk lagi, gate seperti itu
# mendorong orang menyesuaikan angka harapan supaya lolos.
#
# Prinsipnya tetap: diverifikasi, bukan diasumsikan. Yang dibandingkan
# sekarang adalah metrik yang dicatat pipeline di metrics.json, sehingga
# pemeriksaan ini membuktikan analisis error dan evaluasi resmi berbicara
# tentang model yang sama.


def file_sha256(path: Path) -> str:
    digest = hashlib.sha256()
    with path.open("rb") as handle:
        for chunk in iter(lambda: handle.read(1024 * 1024), b""):
            digest.update(chunk)
    return digest.hexdigest()


def header(title: str) -> None:
    print()
    print("=" * 78)
    print(title)
    print("=" * 78)


def verify_model_identity() -> str:
    """Pastikan file yang dianalisis benar-benar model yang dipilih pipeline.

    Nama snapshot tidak lagi ditulis mati. Yang dijadikan acuan adalah
    `best_model` di metrics.json, sehingga pemeriksaan ini tetap sah berapa
    kali pun model dilatih ulang dan snapshot mana pun yang menang.
    """
    header("0. VERIFIKASI MODEL YANG DIPAKAI")
    metrics = json.loads(METRICS_JSON.read_text(encoding="utf-8"))
    chosen_name = metrics["best_model"]

    print(f"  best_model menurut pipeline : {chosen_name}")
    print(f"  best_model_kind             : {metrics['best_model_kind']}")
    print(f"  File yang dimuat            : {MODEL_PATH}")

    if metrics["best_model_kind"] != "snapshot":
        raise SystemExit(
            f"best_model_kind = {metrics['best_model_kind']}, bukan snapshot tunggal. "
            "Analisis error per-gambar hanya sah untuk satu model."
        )

    source = SNAPSHOT_DIR / chosen_name
    if not source.exists():
        raise SystemExit(f"Snapshot terpilih tidak ditemukan: {source}")

    best_hash = file_sha256(MODEL_PATH)
    source_hash = file_sha256(source)
    print(f"  sha256 best_model.keras     : {best_hash}")
    print(f"  sha256 {chosen_name:<20} : {source_hash}")

    same = best_hash == source_hash
    print(f"  [{'PASS' if same else 'GAGAL'}] best_model.keras adalah salinan {chosen_name}")
    if not same:
        raise SystemExit(
            f"best_model.keras BUKAN {chosen_name}. Hentikan analisis: model yang "
            "dianalisis harus model yang benar-benar terpilih pipeline."
        )
    return chosen_name


def build_test_dataset(config: dict):
    """Bangun test dataset persis seperti load_image_datasets(), plus file_paths."""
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
        shuffle=False,  # urutan harus stabil supaya file_paths sejajar dengan prediksi
    )
    file_paths = list(raw.file_paths)
    return raw.map(_cast_images), file_paths, classes


def run_inference(model, dataset, file_paths, classes):
    probabilities = []
    truths = []
    for images, labels in dataset:
        probabilities.append(model.predict(images, verbose=0))
        truths.append(labels.numpy())

    y_prob = np.concatenate(probabilities, axis=0)
    y_true = np.argmax(np.concatenate(truths, axis=0), axis=1)
    y_pred = np.argmax(y_prob, axis=1)

    if len(file_paths) != len(y_true):
        raise SystemExit(
            f"Jumlah file_paths ({len(file_paths)}) tidak sama dengan jumlah label "
            f"({len(y_true)}). Urutan tidak bisa dipercaya."
        )

    records = []
    for index, path in enumerate(file_paths):
        probs = y_prob[index]
        order = np.argsort(probs)[::-1]
        top3 = [(classes[i], float(probs[i])) for i in order[:3]]
        records.append(
            {
                "filename": Path(path).name,
                "filepath": str(Path(path).resolve()),
                "true_class": classes[y_true[index]],
                "predicted_class": classes[y_pred[index]],
                "correct": bool(y_true[index] == y_pred[index]),
                "predicted_confidence": float(probs[y_pred[index]]),
                "true_class_probability": float(probs[y_true[index]]),
                "top3": top3,
                "margin": float(probs[order[0]] - probs[order[1]]),
                "probs": probs,
            }
        )
    return records, y_true, y_pred


def load_reference_metrics() -> dict | None:
    """Metrik test model terpilih, dibaca dari catatan resmi pipeline."""
    if not METRICS_JSON.exists():
        return None
    metrics = json.loads(METRICS_JSON.read_text(encoding="utf-8"))
    chosen = next(
        (item for item in metrics["candidates"] if item["name"] == metrics["best_model"]),
        None,
    )
    if chosen is None:
        return None
    total = int(round(chosen["test"]["classification_report"]["macro avg"]["support"]))
    return {
        "name": metrics["best_model"],
        "total": total,
        "correct": int(round(chosen["test"]["accuracy"] * total)),
    }


def verify_confusion(records, classes, y_true, y_pred) -> bool:
    header("3. VERIFIKASI CONFUSION MATRIX")
    total = len(records)
    wrong = [r for r in records if not r["correct"]]
    correct = total - len(wrong)

    print("  Confusion matrix (baris = true, kolom = predicted):")
    print("      " + "".join(f"{c[:9]:>11}" for c in classes))
    matrix = np.zeros((len(classes), len(classes)), dtype=int)
    for t, p in zip(y_true, y_pred):
        matrix[t][p] += 1
    for i, name in enumerate(classes):
        row = "".join(f"{matrix[i][j]:>11}" for j in range(len(classes)))
        print(f"  {name:<10}{row}")

    pairs: dict[tuple[str, str], int] = {}
    for r in wrong:
        key = (r["true_class"], r["predicted_class"])
        pairs[key] = pairs.get(key, 0) + 1

    print("\n  Pasangan error yang muncul:")
    if pairs:
        for (true_class, pred_class), count in sorted(pairs.items(), key=lambda kv: -kv[1]):
            print(f"    {true_class} -> {pred_class:<12} = {count}")
    else:
        print("    (tidak ada, semua tebakan benar)")

    print("\n  Pemeriksaan silang dengan reports/metrics.json:")
    ok = True
    reference = load_reference_metrics()
    if reference is None:
        ok = False
        print("    [GAGAL] metrics.json tidak terbaca, tidak ada pembanding")
    else:
        print(f"    model tercatat : {reference['name']}")
        for label, actual, expected in (
            ("total test", total, reference["total"]),
            ("total benar", correct, reference["correct"]),
            ("total salah", len(wrong), reference["total"] - reference["correct"]),
        ):
            good = actual == expected
            ok = ok and good
            print(f"    [{'PASS' if good else 'GAGAL'}] {label:<12} = {actual} (metrics.json {expected})")

    print(f"\n  Accuracy = {correct}/{total} = {correct / total:.6f}")
    return ok


def print_errors(wrong, classes) -> None:
    header("2. DETAIL SETIAP PREDIKSI SALAH")
    for number, r in enumerate(wrong, start=1):
        print(f"\n  {number}.")
        print(f"     File            : {r['filename']}")
        print(f"     Full path       : {r['filepath']}")
        print(f"     True class      : {r['true_class']}")
        print(f"     Predicted class : {r['predicted_class']}")
        print(f"     Confidence      : {r['predicted_confidence']:.4f}")
        print("\n     Top-3:")
        for name, value in r["top3"]:
            print(f"       {name:<10}: {value:.4f}")
        print(f"\n     True-class probability : {r['true_class_probability']:.4f}")
        print(f"     Margin top1-top2       : {r['margin']:.4f}")


def write_misclassified_csv(wrong) -> None:
    REPORTS_DIR.mkdir(parents=True, exist_ok=True)
    with MISCLASSIFIED_CSV.open("w", newline="", encoding="utf-8") as handle:
        writer = csv.writer(handle)
        writer.writerow(
            [
                "no", "filename", "filepath", "true_class", "predicted_class",
                "predicted_confidence", "true_class_probability",
                "top1_class", "top1_probability",
                "top2_class", "top2_probability",
                "top3_class", "top3_probability",
                "top1_top2_margin",
            ]
        )
        for number, r in enumerate(wrong, start=1):
            (t1, p1), (t2, p2), (t3, p3) = r["top3"]
            writer.writerow(
                [
                    number, r["filename"], r["filepath"], r["true_class"], r["predicted_class"],
                    f"{r['predicted_confidence']:.6f}", f"{r['true_class_probability']:.6f}",
                    t1, f"{p1:.6f}", t2, f"{p2:.6f}", t3, f"{p3:.6f}",
                    f"{r['margin']:.6f}",
                ]
            )


def copy_misclassified(wrong) -> list[Path]:
    MISCLASSIFIED_DIR.mkdir(parents=True, exist_ok=True)
    copied = []
    for number, r in enumerate(wrong, start=1):
        name = (
            f"{number:02d}_TRUE-{r['true_class']}_PRED-{r['predicted_class']}"
            f"_CONF-{r['predicted_confidence']:.4f}_{r['filename']}"
        )
        target = MISCLASSIFIED_DIR / name
        # copy2, bukan move: file test asli tidak boleh berpindah atau berubah.
        shutil.copy2(r["filepath"], target)
        copied.append(target)
    return copied


def build_contact_sheet(wrong, total: int, model_name: str) -> None:
    count = len(wrong)
    columns = min(3, count)
    rows = (count + columns - 1) // columns

    figure, axes = plt.subplots(rows, columns, figsize=(5.2 * columns, 5.6 * rows))
    axes = np.atleast_1d(axes).ravel()

    for index, r in enumerate(wrong):
        axis = axes[index]
        with Image.open(r["filepath"]) as image:
            # Gambar asli, tanpa crop dan tanpa resize paksa, supaya tidak ada
            # bagian daun yang hilang. imshow mempertahankan aspect ratio.
            axis.imshow(image.convert("RGB"))
        axis.set_axis_off()
        axis.set_title(
            f"{index + 1}. TRUE: {r['true_class']}\n"
            f"PRED: {r['predicted_class']}\n"
            f"CONF: {r['predicted_confidence']:.4f}",
            fontsize=11,
            color="#b00020",
            pad=10,
        )

    for extra in axes[count:]:
        extra.set_axis_off()

    figure.suptitle(
        f"Prediksi salah pada test set - {count} dari {total} gambar "
        f"(model: {model_name})",
        fontsize=14,
    )
    figure.tight_layout(rect=(0, 0, 1, 0.96))
    figure.savefig(CONTACT_SHEET, dpi=130)
    plt.close(figure)


def write_low_confidence_csv(records, limit: int = 10):
    correct = [r for r in records if r["correct"]]
    lowest = sorted(correct, key=lambda r: r["predicted_confidence"])[:limit]

    with LOW_CONF_CSV.open("w", newline="", encoding="utf-8") as handle:
        writer = csv.writer(handle)
        writer.writerow(
            [
                "no", "filename", "filepath", "true_class", "predicted_class",
                "confidence", "top2_class", "top2_probability", "top1_top2_margin",
            ]
        )
        for number, r in enumerate(lowest, start=1):
            top2_class, top2_prob = r["top3"][1]
            writer.writerow(
                [
                    number, r["filename"], r["filepath"], r["true_class"], r["predicted_class"],
                    f"{r['predicted_confidence']:.6f}", top2_class, f"{top2_prob:.6f}",
                    f"{r['margin']:.6f}",
                ]
            )
    return lowest


def confidence_buckets(wrong) -> None:
    header("7. ANALISIS CONFIDENCE PADA PREDIKSI SALAH")
    high = [r for r in wrong if r["predicted_confidence"] >= 0.80]
    medium = [r for r in wrong if 0.60 <= r["predicted_confidence"] < 0.80]
    low = [r for r in wrong if r["predicted_confidence"] < 0.60]

    for label, group in (
        ("TINGGI  (>= 0.80)", high),
        ("SEDANG  (0.60 - 0.7999)", medium),
        ("RENDAH  (< 0.60)", low),
    ):
        print(f"\n  {label}: {len(group)} gambar")
        for r in group:
            print(
                f"     - {r['filename']:<28} {r['true_class']} -> {r['predicted_class']:<10} "
                f"conf={r['predicted_confidence']:.4f} margin={r['margin']:.4f}"
            )
    return high, medium, low


def main() -> int:
    config = load_config(TRAINING_ROOT / "configs" / "train_config.yaml")

    print("=" * 78)
    print("ERROR ANALYSIS TEST SET - MODEL 6 KELAS")
    print("=" * 78)

    model_name = verify_model_identity()

    header("1. INFERENCE PADA SELURUH TEST SET")
    dataset, file_paths, classes = build_test_dataset(config)
    print(f"  Urutan kelas   : {classes}")
    print(f"  Jumlah gambar  : {len(file_paths)}")
    print("  Shuffle        : False (urutan file stabil)")
    print("  Augmentasi     : tidak ada (train-only)")
    print("  Normalisasi    : di dalam model (include_preprocessing=True)")
    print("\n  Memuat model dan menjalankan inference...")

    model = tf.keras.models.load_model(MODEL_PATH, compile=False)
    print(f"  Output shape   : {model.output_shape}")

    records, y_true, y_pred = run_inference(model, dataset, file_paths, classes)
    wrong = [r for r in records if not r["correct"]]
    total = len(records)
    print(f"  Selesai. {total} gambar diprediksi, {len(wrong)} salah.")

    print_errors(wrong, classes)
    consistent = verify_confusion(records, classes, y_true, y_pred)

    header("4-6. FILE LAPORAN")
    write_misclassified_csv(wrong)
    print(f"  CSV error analysis : {MISCLASSIFIED_CSV}")

    copied = copy_misclassified(wrong)
    print(f"  Folder review      : {MISCLASSIFIED_DIR}")
    for path in copied:
        print(f"     + {path.name}")

    build_contact_sheet(wrong, total, model_name)
    print(f"  Contact sheet      : {CONTACT_SHEET}")

    confidence_buckets(wrong)

    header("8. PREDIKSI BENAR DENGAN CONFIDENCE TERENDAH")
    lowest = write_low_confidence_csv(records)
    print(f"  CSV: {LOW_CONF_CSV}\n")
    print(f"  {'#':<3} {'filename':<30} {'true':<11} {'pred':<11} {'conf':>8} {'top2':<11} {'top2p':>8} {'margin':>8}")
    print("  " + "-" * 94)
    for number, r in enumerate(lowest, start=1):
        top2_class, top2_prob = r["top3"][1]
        print(
            f"  {number:<3} {r['filename'][:29]:<30} {r['true_class']:<11} {r['predicted_class']:<11} "
            f"{r['predicted_confidence']:>8.4f} {top2_class:<11} {top2_prob:>8.4f} {r['margin']:>8.4f}"
        )

    header("RINGKASAN")
    correct = total - len(wrong)
    print(f"  A. Total test    : {total}")
    print(f"  B. Total benar   : {correct}")
    print(f"  C. Total salah   : {len(wrong)}")
    print(f"  D. Accuracy      : {correct / total:.6f}  ({correct}/{total})")
    print(f"\n  Konsistensi dengan confusion matrix yang diharapkan: "
          f"{'COCOK' if consistent else 'TIDAK COCOK'}")

    if not consistent:
        print("\n  Hasil berbeda dari ekspektasi. Jangan menebak - periksa penyebabnya.")
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
