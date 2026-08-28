"""Gambar kurva akurasi dan loss untuk ketiga tahap training.

Sebelumnya grafik ini dibuat manual, sehingga isinya diam-diam tertinggal
setiap kali model dilatih ulang — grafik dari run lama tetap tersimpan dengan
nama yang sama dan tampak seperti hasil terbaru. Script ini membacanya
langsung dari file history yang ditulis pipeline, jadi grafik selalu
menggambarkan model yang benar-benar ada di disk.

Sumber data:
    models/best/stage_1_history.csv       transfer learning
    models/best/stage_2_history.csv       fine tuning
    models/snapshots/snapshot_*_history.csv   snapshot training

Hanya MEMBACA. Tidak melatih, tidak menyentuh model.

Jalankan dari folder training-python:
    .venv\\Scripts\\python.exe src\\plot_training_curves.py
"""

from __future__ import annotations

import csv
from pathlib import Path

import matplotlib

matplotlib.use("Agg")

import matplotlib.pyplot as plt

TRAINING_ROOT = Path(__file__).resolve().parents[1]
BEST_DIR = TRAINING_ROOT / "models" / "best"
SNAPSHOT_DIR = TRAINING_ROOT / "models" / "snapshots"
OUTPUT_DIR = TRAINING_ROOT / "reports" / "grafik_akurasi"

ACCURACY_COLOR = "#1f77b4"
VAL_COLOR = "#d62728"


def read_history(path: Path) -> list[dict[str, float]]:
    with path.open("r", encoding="utf-8", newline="") as handle:
        return [
            {key: float(value) for key, value in row.items() if value not in ("", None)}
            for row in csv.DictReader(handle)
        ]


def plot_stage(rows: list[dict[str, float]], title: str, subtitle: str, output: Path) -> None:
    epochs = [int(row["epoch"]) + 1 for row in rows]
    figure, (axis_acc, axis_loss) = plt.subplots(1, 2, figsize=(12, 4.6))

    axis_acc.plot(epochs, [r["accuracy"] for r in rows], "o-", color=ACCURACY_COLOR, label="train")
    axis_acc.plot(epochs, [r["val_accuracy"] for r in rows], "s--", color=VAL_COLOR, label="validation")
    axis_acc.set_title("Akurasi")
    axis_acc.set_xlabel("epoch")
    axis_acc.set_ylabel("accuracy")
    axis_acc.set_ylim(0, 1.02)
    axis_acc.grid(alpha=0.3)
    axis_acc.legend(loc="lower right")

    axis_loss.plot(epochs, [r["loss"] for r in rows], "o-", color=ACCURACY_COLOR, label="train")
    axis_loss.plot(epochs, [r["val_loss"] for r in rows], "s--", color=VAL_COLOR, label="validation")
    axis_loss.set_title("Loss")
    axis_loss.set_xlabel("epoch")
    axis_loss.set_ylabel("loss")
    axis_loss.grid(alpha=0.3)
    axis_loss.legend(loc="upper right")

    # Sumbu x memakai bilangan bulat: "epoch 1,5" tidak berarti apa-apa.
    for axis in (axis_acc, axis_loss):
        axis.set_xticks(epochs)

    figure.suptitle(title, fontsize=13, fontweight="bold")
    figure.text(0.5, 0.925, subtitle, ha="center", fontsize=9, color="#555555")
    figure.tight_layout(rect=(0, 0, 1, 0.93))
    output.parent.mkdir(parents=True, exist_ok=True)
    figure.savefig(output, dpi=140)
    plt.close(figure)
    print(f"  {output.name:<45} {len(rows)} epoch")


def main() -> int:
    print("Menggambar kurva dari file history di disk...")
    print()

    stage_1 = read_history(BEST_DIR / "stage_1_history.csv")
    plot_stage(
        stage_1,
        "Tahap 1 — Transfer Learning",
        "Backbone dibekukan, hanya classifier yang dilatih",
        OUTPUT_DIR / "kurva_tahap_1_transfer_learning.png",
    )

    stage_2 = read_history(BEST_DIR / "stage_2_history.csv")
    plot_stage(
        stage_2,
        "Tahap 2 — Fine Tuning",
        "25% lapisan teratas backbone dibuka, learning rate diturunkan",
        OUTPUT_DIR / "kurva_tahap_2_fine_tuning.png",
    )

    # Snapshot ditulis sebagai file terpisah per snapshot. Disambung berurutan
    # supaya terlihat sebagai satu tahap yang utuh, dengan penanda di tiap
    # titik restart cosine annealing.
    snapshot_files = sorted(SNAPSHOT_DIR.glob("snapshot_*_history.csv"))
    if snapshot_files:
        combined: list[dict[str, float]] = []
        boundaries: list[int] = []
        for path in snapshot_files:
            rows = read_history(path)
            boundaries.append(len(combined) + len(rows))
            for row in rows:
                combined.append({**row, "epoch": float(len(combined))})

        plot_stage(
            combined,
            "Tahap 3 — Snapshot Training",
            f"{len(snapshot_files)} snapshot, cosine annealing restart",
            OUTPUT_DIR / "kurva_tahap_3_snapshot_training.png",
        )
    else:
        print("  [LEWAT] tidak ada file snapshot_*_history.csv")

    print()
    print(f"Tersimpan di: {OUTPUT_DIR}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
