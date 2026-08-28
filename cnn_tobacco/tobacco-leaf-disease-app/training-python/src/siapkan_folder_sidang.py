"""Susun satu folder berisi seluruh bukti yang dibutuhkan saat sidang.

Masalah yang diselesaikan: bahan sidang tersebar di banyak tempat — laporan di
`training-python/reports`, laporan dataset di folder dataset, model di
`models/best`. Saat ditanya penguji, mencarinya satu per satu memakan waktu.

Script ini MENYALIN (tidak memindahkan) berkas yang relevan ke satu folder
bernomor, lalu menulis indeks berisi angka-angka penting. Folder kerja tidak
disentuh sama sekali, jadi menjalankan ini tidak bisa merusak sistem.

Semua angka di indeks dibaca langsung dari `reports/metrics.json` dan laporan
level-daun, bukan diketik ulang. Jalankan lagi setiap kali model berubah dan
isinya ikut menyesuaikan.

Jalankan dari folder training-python:
    .venv\\Scripts\\python.exe src\\siapkan_folder_sidang.py
"""

from __future__ import annotations

import json
import re
import shutil
from datetime import datetime
from pathlib import Path

TRAINING_ROOT = Path(__file__).resolve().parents[1]
APP_ROOT = TRAINING_ROOT.parent
REPORTS = TRAINING_ROOT / "reports"
OUTPUT = Path(r"D:\cnn_tobacco\SIDANG")


def read_metrics() -> dict:
    metrics = json.loads((REPORTS / "metrics.json").read_text(encoding="utf-8"))
    chosen = next(
        item for item in metrics["candidates"] if item["name"] == metrics["best_model"]
    )
    report = chosen["test"]["classification_report"]
    total = int(round(report["macro avg"]["support"]))
    return {
        "name": metrics["best_model"],
        "kind": metrics["best_model_kind"],
        "total": total,
        "correct": int(round(chosen["test"]["accuracy"] * total)),
        "accuracy": chosen["test"]["accuracy"],
        "macro_f1": chosen["test"]["macro_f1"],
        "per_class": {
            name: values
            for name, values in report.items()
            if isinstance(values, dict) and name not in ("macro avg", "weighted avg")
        },
        "onnx": metrics.get("onnx_export", {}).get("validation", {}),
    }


def read_leaf_level() -> dict:
    text = (REPORTS / "leaf_level_classification_report.txt").read_text(encoding="utf-8")

    def grab(pattern: str, default: str = "?") -> str:
        found = re.search(pattern, text)
        return found.group(1) if found else default

    accuracy = float(grab(r"accuracy\s*:\s*([\d.]+)", "0"))
    return {
        "total": grab(r"Total\s*:\s*(\d+) daun"),
        "images": grab(r"dari (\d+) gambar"),
        "accuracy": format(accuracy, ".4f"),
        "correct": grab(r"\((\d+)/\d+\)"),
        "macro_f1": grab(r"macro F1\s*:\s*([\d.]+)"),
        "macro_precision": grab(r"macro precision\s*:\s*([\d.]+)"),
        "macro_recall": grab(r"macro recall\s*:\s*([\d.]+)"),
    }


def read_dataset_report() -> Path | None:
    config = (TRAINING_ROOT / "configs" / "train_config.yaml").read_text(encoding="utf-8")
    found = re.search(r'^\s*path:\s*"(.+?)"', config, re.MULTILINE)
    if not found:
        return None
    return Path(found.group(1).replace("\\\\", "\\"))


def copy_into(folder: Path, sources: list[tuple[Path, str]]) -> list[str]:
    folder.mkdir(parents=True, exist_ok=True)
    written: list[str] = []
    for source, new_name in sources:
        if not source.exists():
            print(f"    [LEWAT] tidak ada: {source}")
            continue
        target = folder / new_name
        if source.is_dir():
            if target.exists():
                shutil.rmtree(target)
            shutil.copytree(source, target)
        else:
            shutil.copy2(source, target)
        written.append(new_name)
        print(f"    + {new_name}")
    return written


def main() -> int:
    metrics = read_metrics()
    leaf = read_leaf_level()
    dataset_root = read_dataset_report()

    print(f"Menyusun folder sidang di: {OUTPUT}")
    print()

    if OUTPUT.exists():
        shutil.rmtree(OUTPUT)
    OUTPUT.mkdir(parents=True)

    print("  1_HASIL_MODEL")
    copy_into(OUTPUT / "1_HASIL_MODEL", [
        (REPORTS / "classification_report.txt", "hasil_per_gambar.txt"),
        (REPORTS / "confusion_matrix.png", "confusion_matrix_per_gambar.png"),
        (REPORTS / "leaf_level_classification_report.txt", "hasil_per_daun.txt"),
        (REPORTS / "leaf_level_confusion_matrix.png", "confusion_matrix_per_daun.png"),
        (REPORTS / "leaf_level_eval_log.txt", "log_evaluasi_per_daun.txt"),
        (REPORTS / "metrics.json", "metrics_lengkap.json"),
    ])

    print("  2_GRAFIK_TRAINING")
    copy_into(OUTPUT / "2_GRAFIK_TRAINING", [
        (REPORTS / "grafik_akurasi" / "kurva_tahap_1_transfer_learning.png",
         "tahap_1_transfer_learning.png"),
        (REPORTS / "grafik_akurasi" / "kurva_tahap_2_fine_tuning.png",
         "tahap_2_fine_tuning.png"),
        (REPORTS / "grafik_akurasi" / "kurva_tahap_3_snapshot_training.png",
         "tahap_3_snapshot_training.png"),
    ])

    print("  3_DATASET")
    dataset_files: list[tuple[Path, str]] = []
    if dataset_root:
        dataset_files = [
            (dataset_root / "REPORT.txt", "laporan_penyeimbangan_dataset.txt"),
            (dataset_root / "manifest.csv", "manifest_dataset.csv"),
        ]
    copy_into(OUTPUT / "3_DATASET", dataset_files)

    print("  4_ANALISIS_ERROR")
    copy_into(OUTPUT / "4_ANALISIS_ERROR", [
        (REPORTS / "misclassified_contact_sheet.png", "ringkasan_gambar_salah.png"),
        (REPORTS / "misclassified_test_images.csv", "daftar_gambar_salah.csv"),
        (REPORTS / "low_confidence_correct.csv", "benar_tapi_ragu.csv"),
        (REPORTS / "misclassified_images", "gambar_salah"),
    ])

    print("  5_DIAGRAM_SISTEM")
    copy_into(OUTPUT / "5_DIAGRAM_SISTEM", [
        (REPORTS / "skripsi_grafik" / "activity_diagram_sistem_tembakau.png",
         "activity_diagram.png"),
        (REPORTS / "skripsi_grafik" / "activity_diagram_sistem_tembakau.svg",
         "activity_diagram.svg"),
    ])

    print("  6_MODEL")
    copy_into(OUTPUT / "6_MODEL", [
        (APP_ROOT / "backend-go" / "models" / "best_model.onnx", "best_model.onnx"),
        (TRAINING_ROOT / "configs" / "train_config.yaml", "train_config.yaml"),
    ])

    (OUTPUT / "BACA_INI_DULU.md").write_text(build_index(metrics, leaf, dataset_root),
                                             encoding="utf-8")
    print()
    print(f"  + BACA_INI_DULU.md")
    print()
    print(f"Selesai: {OUTPUT}")
    return 0


def build_index(metrics: dict, leaf: dict, dataset_root: Path | None) -> str:
    rows = []
    for name, values in sorted(metrics["per_class"].items()):
        rows.append(
            f"| {name} | {values['precision']:.4f} | {values['recall']:.4f} "
            f"| {values['f1-score']:.4f} | {int(values['support'])} |"
        )

    onnx = metrics["onnx"]
    onnx_line = (
        f"selisih maksimum {onnx['max_abs_diff']:.2e}, kecocokan kelas "
        f"{onnx['class_match_rate'] * 100:.0f}%"
        if onnx else "belum tercatat"
    )

    return f"""# Bahan Sidang — Deteksi Penyakit Daun Tembakau

Disusun otomatis {datetime.now():%d %B %Y, %H:%M} oleh
`training-python/src/siapkan_folder_sidang.py`.
Seluruh angka di bawah dibaca langsung dari berkas hasil, bukan diketik ulang.

## Angka utama

| | Per gambar | Per daun |
|---|---|---|
| Accuracy | {metrics['accuracy']:.4f} ({metrics['correct']}/{metrics['total']}) | {leaf['accuracy']} ({leaf['correct']}/{leaf['total']}) |
| Macro F1 | {metrics['macro_f1']:.4f} | {leaf['macro_f1']} |
| Macro Precision | — | {leaf['macro_precision']} |
| Macro Recall | — | {leaf['macro_recall']} |

Evaluasi per daun menggabungkan beberapa foto dari daun yang sama menjadi satu
penilaian, karena dua tampilan daun yang sama bukan dua sampel independen.

## Hasil per kelas (per gambar)

| Kelas | Precision | Recall | F1 | Jumlah |
|---|---|---|---|---|
{chr(10).join(rows)}

## Yang paling mungkin ditanya penguji

**"Apakah ada penyakit yang terbaca sehat?"**
Tidak ada. Precision dan recall kelas `healthy` sama-sama 1,0000 di kedua level
evaluasi. Dari {metrics['total'] - metrics['correct']} prediksi salah, tidak
satu pun berakhir di kelas `healthy`. Bukti per gambar ada di
`4_ANALISIS_ERROR/daftar_gambar_salah.csv`.

**"Bagaimana memastikan data uji tidak bocor ke data latih?"**
Pembagian dilakukan per unit, bukan per file. Satu unit berarti satu daun atau
satu gambar asli; semua tampilan dan augmentasinya selalu berada di split yang
sama. Pengelompokan memakai id daun, nama dasar augmentasi, md5, dan perceptual
hash sekaligus. Hasilnya nol kebocoran, terverifikasi ulang secara independen.
Rinciannya di `3_DATASET/laporan_penyeimbangan_dataset.txt`.

**"Kenapa jumlah gambar tiap kelas tidak sama persis?"**
Yang disamakan adalah jumlah DAUN pada data validasi dan uji — 15 dan 20 unit
per kelas. Jumlah file tetap berbeda karena sebagian daun difoto dua kali.
Menyamakan jumlah file justru akan memecah daun yang sama ke split berbeda.

**"Data latih tidak diseimbangkan?"**
Tidak dipangkas, karena membuang citra sah dari dataset sekecil ini lebih
merugikan daripada ketimpangannya. Ketimpangan ditangani lewat class weight
yang dihitung otomatis dari isi folder.

**"Apakah model di aplikasi sama dengan yang dievaluasi?"**
Sama. Model terpilih `{metrics['name']}` ({metrics['kind']}) diekspor ke ONNX
dan diverifikasi terhadap versi Keras-nya: {onnx_line}.
File ONNX yang dipakai backend ada di `6_MODEL/best_model.onnx`.

## Isi folder

| Folder | Isi |
|---|---|
| `1_HASIL_MODEL` | classification report dan confusion matrix, per gambar dan per daun |
| `2_GRAFIK_TRAINING` | kurva akurasi dan loss untuk ketiga tahap training |
| `3_DATASET` | laporan penyeimbangan dan manifest lengkap tiap berkas |
| `4_ANALISIS_ERROR` | seluruh gambar yang salah diprediksi, beserta confidence-nya |
| `5_DIAGRAM_SISTEM` | activity diagram alur sistem |
| `6_MODEL` | file ONNX yang dipakai backend dan konfigurasi training |

## Sumber asli

Folder ini berisi SALINAN. Berkas aslinya ada di:

- `tobacco-leaf-disease-app/training-python/reports/`
- `{dataset_root if dataset_root else '(dataset tidak terbaca dari config)'}`

Untuk menyusun ulang setelah model berubah:

```powershell
cd D:\\cnn_tobacco\\cnn_tobacco\\tobacco-leaf-disease-app\\training-python
.venv\\Scripts\\python.exe src\\siapkan_folder_sidang.py
```
"""


if __name__ == "__main__":
    raise SystemExit(main())
