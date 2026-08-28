"""Ganti model terpilih dari ensemble ke satu snapshot, lalu export ulang ONNX.

Kenapa ini ada: `select_best_model` memilih kandidat dengan macro F1 validation
tertinggi. Kalau ensemble menang dengan selisih yang sebenarnya nol koma nol
sekian ribu — angka sekecil itu adalah derau pada validation set 132 gambar,
bukan keunggulan nyata — biaya produksinya tetap penuh: file ONNX dua kali
lebih besar dan setiap permintaan menjalankan tiga backbone, bukan satu.

Script ini TIDAK menjalankan inferensi ulang. Metrik test setiap snapshot sudah
tersimpan lengkap di `reports/metrics.json` saat pipeline berjalan, jadi laporan
dan confusion matrix ditulis ulang dari angka yang sama persis, bukan dari
evaluasi baru yang bisa berbeda karena urutan batch.

PENTING soal metodologi: snapshot dipilih dari `validation`, tidak pernah dari
`test`. Memilih snapshot yang kebetulan terbaik di test adalah kebocoran test
set dan angkanya tidak sah dipakai sebagai hasil skripsi.

Pemakaian::

    python src/use_single_snapshot.py                    # pilih otomatis dari validation
    python src/use_single_snapshot.py --name snapshot_2.keras
"""

from __future__ import annotations

import argparse
import json
import shutil
import sys
from pathlib import Path

from dataset import load_config, load_image_datasets, set_global_seed
from evaluate import classification_report_from_dict, save_confusion_matrix
from export_onnx import export_best_model_to_onnx


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--config", default=None)
    parser.add_argument(
        "--name",
        default=None,
        help="nama snapshot yang dipakai; default: macro F1 validation tertinggi",
    )
    args = parser.parse_args()

    training_root = Path(__file__).resolve().parent.parent
    config_path = Path(args.config) if args.config else training_root / "configs" / "train_config.yaml"
    config = load_config(config_path)
    set_global_seed(int(config["training"]["random_seed"]))

    reports_dir = training_root / "reports"
    best_dir = training_root / "models" / "best"
    metrics_path = reports_dir / "metrics.json"

    metrics = json.loads(metrics_path.read_text(encoding="utf-8"))
    snapshots = [item for item in metrics["candidates"] if item["kind"] == "snapshot"]
    if not snapshots:
        print("Tidak ada kandidat snapshot di metrics.json.", file=sys.stderr)
        return 1

    if args.name:
        chosen = next((item for item in snapshots if item["name"] == args.name), None)
        if chosen is None:
            print(f"Snapshot '{args.name}' tidak ada. Pilihan: "
                  f"{[item['name'] for item in snapshots]}", file=sys.stderr)
            return 1
    else:
        chosen = max(
            snapshots,
            key=lambda item: (item["validation"]["macro_f1"], -item["validation"]["loss"]),
        )

    previous = metrics.get("best_model", "?")
    source = Path(chosen["path"])
    if not source.exists():
        print(f"File snapshot tidak ditemukan: {source}", file=sys.stderr)
        return 1

    print(f"Model sebelumnya : {previous} ({metrics.get('best_model_kind')})")
    print(f"Model dipilih    : {chosen['name']}")
    print(f"  validation     : macro_f1={chosen['validation']['macro_f1']:.4f} "
          f"loss={chosen['validation']['loss']:.4f}")
    print(f"  test           : macro_f1={chosen['test']['macro_f1']:.4f} "
          f"accuracy={chosen['test']['accuracy']:.4f}")

    best_keras_path = best_dir / "best_model.keras"
    shutil.copy2(source, best_keras_path)
    print(f"\nDisalin ke {best_keras_path}")

    print("\n========== ONNX EXPORT ==========")
    _, _, test_ds = load_image_datasets(config)
    export_result = export_best_model_to_onnx(config, best_keras_path, test_ds, training_root)
    print(json.dumps(export_result, indent=2))

    # Laporan ditulis ulang dari metrik snapshot yang sudah tersimpan, supaya
    # angka di skripsi selalu menggambarkan model yang benar-benar dipakai.
    report_text = classification_report_from_dict(chosen["test"]["classification_report"])
    (reports_dir / "classification_report.txt").write_text(report_text, encoding="utf-8")
    save_confusion_matrix(
        chosen["test"]["confusion_matrix"],
        list(config["model"]["classes"]),
        reports_dir / "confusion_matrix.png",
    )

    metrics["best_model"] = chosen["name"]
    metrics["best_model_kind"] = chosen["kind"]
    metrics["best_model_path"] = str(best_keras_path)
    metrics["onnx_export"] = export_result
    metrics["manual_override"] = {
        "sebelumnya": previous,
        "alasan": (
            "Ensemble menang atas snapshot terbaik dengan selisih macro F1 validation "
            "yang berada di taraf derau, sementara biayanya nyata: ONNX dua kali lebih "
            "besar dan inferensi menjalankan tiga backbone. Snapshot dipilih dari "
            "validation, bukan test."
        ),
        "dijalankan_oleh": "src/use_single_snapshot.py",
    }
    metrics_path.write_text(json.dumps(metrics, indent=2), encoding="utf-8")

    print("\nDiperbarui:")
    print(f"  {metrics_path}")
    print(f"  {reports_dir / 'classification_report.txt'}")
    print(f"  {reports_dir / 'confusion_matrix.png'}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
