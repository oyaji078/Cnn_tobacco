from __future__ import annotations

import argparse
import json
import sys
from pathlib import Path

from dataset import compute_class_weights, load_config, load_image_datasets, set_global_seed, validate_dataset
from evaluate import select_best_model
from export_onnx import export_best_model_to_onnx
from fine_tune import run_fine_tuning
from model import build_model
from resume import (
    STAGE_1,
    STAGE_2,
    STAGE_3,
    STAGE_DONE,
    TrainingPaused,
    TrainingState,
    config_fingerprint,
)
from snapshot_train import run_snapshot_training
from train_head import run_transfer_learning


def parse_args() -> argparse.Namespace:
    parser = argparse.ArgumentParser(
        description="Training pipeline klasifikasi penyakit daun tembakau (3 stage, bisa di-pause)."
    )
    parser.add_argument(
        "--fresh",
        action="store_true",
        help="Abaikan checkpoint dan mulai training dari nol.",
    )
    parser.add_argument(
        "--config",
        default=None,
        help="Path config YAML (default: configs/train_config.yaml).",
    )
    return parser.parse_args()


def main() -> int:
    args = parse_args()
    training_root = Path(__file__).resolve().parents[1]
    config_path = Path(args.config) if args.config else training_root / "configs" / "train_config.yaml"
    config = load_config(config_path)
    set_global_seed(int(config["training"]["random_seed"]))

    models_dir = training_root / "models"
    snapshots_dir = models_dir / "snapshots"
    best_dir = models_dir / "best"
    checkpoint_dir = models_dir / "checkpoints"
    reports_dir = training_root / "reports"

    state = TrainingState(checkpoint_dir, config_fingerprint(config))
    if args.fresh:
        state.clear()
        print("[INFO] Mode --fresh: checkpoint lama dihapus, training mulai dari nol.")
        resumed = False
    else:
        resumed = state.load()

    validate_dataset(config)
    train_ds, valid_ds, test_ds = load_image_datasets(config)
    class_weights = compute_class_weights(config)
    model, backbone = build_model(config)

    if resumed:
        model.load_weights(str(state.weights_path))
        print(
            f"\n[RESUME] Melanjutkan dari stage={state.stage} epoch={state.epoch} "
            f"snapshot_selesai={state.snapshot_index}\n"
        )
    state.consume_stop_request()

    print("========== TRAINING CONFIG ==========")
    print(json.dumps({
        "dataset": config["dataset"]["path"],
        "classes": config["model"]["classes"],
        "class_weights": class_weights,
        "input_size": config["model"]["input_size"],
        "batch_size": config["training"]["batch_size"],
    }, indent=2))
    print(
        "\nUntuk pause: tekan Ctrl+C, atau buat file "
        f"{checkpoint_dir / 'STOP'} (berhenti rapi di akhir epoch).\n"
        "Untuk lanjut: jalankan ulang perintah yang sama."
    )

    try:
        if state.should_run(STAGE_1):
            print("\n========== STAGE 1: TRANSFER LEARNING ==========")
            run_transfer_learning(model, backbone, train_ds, valid_ds, class_weights, config, best_dir, state)
            state.advance_to(STAGE_2)

        if state.should_run(STAGE_2):
            print("\n========== STAGE 2: FINE TUNING ==========")
            run_fine_tuning(model, backbone, train_ds, valid_ds, class_weights, config, best_dir, state)
            state.advance_to(STAGE_3)

        if state.should_run(STAGE_3):
            print("\n========== STAGE 3: SNAPSHOT TRAINING ==========")
            snapshot_paths = run_snapshot_training(
                model, backbone, train_ds, valid_ds, class_weights, config, snapshots_dir, state
            )
            state.advance_to(STAGE_DONE)
        else:
            snapshot_paths = [Path(path) for path in state.snapshot_paths]
    except (TrainingPaused, KeyboardInterrupt) as error:
        detail = str(error) or "dihentikan lewat Ctrl+C"
        print(f"\n\n========== TRAINING DI-PAUSE ==========\n{detail}")
        print(f"Progress tersimpan di: {checkpoint_dir}")
        print("Jalankan ulang perintah yang sama untuk melanjutkan.")
        return 130

    print("\n========== SNAPSHOT EVALUATION ==========")
    metrics = select_best_model(
        snapshot_paths,
        valid_ds,
        test_ds,
        config["model"]["classes"],
        reports_dir,
        best_dir,
        int(config["model"]["input_size"]),
    )
    best_model_path = metrics["best_model_path"]

    print("\n========== ONNX EXPORT ==========")
    export_result = export_best_model_to_onnx(config, best_model_path, test_ds, training_root)
    metrics["onnx_export"] = export_result
    (reports_dir / "metrics.json").write_text(json.dumps(metrics, indent=2), encoding="utf-8")
    print(json.dumps(export_result, indent=2))

    print("\nPipeline selesai.")
    return 0


if __name__ == "__main__":
    sys.exit(main())
