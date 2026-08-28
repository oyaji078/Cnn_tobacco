from __future__ import annotations

import math
from pathlib import Path
from typing import Any

import tensorflow as tf

from model import compile_model, unfreeze_last_backbone_layers
from resume import STAGE_3, ResumeCheckpoint, TrainingPaused, TrainingState


class CosineAnnealingSnapshot(tf.keras.callbacks.Callback):
    def __init__(self, lr_max: float, lr_min: float, epochs_per_snapshot: int) -> None:
        super().__init__()
        self.lr_max = lr_max
        self.lr_min = lr_min
        self.epochs_per_snapshot = epochs_per_snapshot

    def on_epoch_begin(self, epoch: int, logs: dict | None = None) -> None:
        cycle_position = epoch % self.epochs_per_snapshot
        cosine = math.cos(math.pi * cycle_position / self.epochs_per_snapshot)
        learning_rate = self.lr_min + 0.5 * (self.lr_max - self.lr_min) * (1.0 + cosine)
        tf.keras.backend.set_value(self.model.optimizer.learning_rate, learning_rate)


def run_snapshot_training(
    model: tf.keras.Model,
    backbone: tf.keras.Model,
    train_ds: tf.data.Dataset,
    valid_ds: tf.data.Dataset,
    class_weights: dict[int, float] | None,
    config: dict[str, Any],
    snapshot_dir: Path,
    state: TrainingState,
) -> list[Path]:
    stage_config = config["stage_3_snapshot"]
    snapshot_dir.mkdir(parents=True, exist_ok=True)

    # Saat resume langsung ke stage 3, proses baru tidak mewarisi status
    # trainable dari stage 2, jadi pola unfreeze-nya dipasang ulang di sini.
    unfreeze_last_backbone_layers(
        backbone, float(config["stage_2_fine_tuning"]["unfreeze_ratio"])
    )

    if not bool(stage_config.get("enabled", True)):
        final_path = snapshot_dir / "snapshot_1.keras"
        model.save(final_path)
        return [final_path]

    snapshot_count = int(stage_config["snapshot_count"])
    epochs_per_snapshot = int(stage_config["epoch_per_snapshot"])
    lr_max = float(stage_config["lr_max"])
    lr_min = float(stage_config["lr_min"])

    compile_model(model, config, lr_max)

    for snapshot_index in range(1, snapshot_count + 1):
        if snapshot_index <= state.snapshot_index:
            continue

        initial_epoch = state.epoch
        if initial_epoch:
            print(
                f"[RESUME] Snapshot {snapshot_index} dilanjutkan dari epoch "
                f"{initial_epoch}/{epochs_per_snapshot}."
            )
        else:
            print(f"--- Snapshot {snapshot_index}/{snapshot_count} ---")

        callbacks = [
            CosineAnnealingSnapshot(
                lr_max=lr_max, lr_min=lr_min, epochs_per_snapshot=epochs_per_snapshot
            ),
            tf.keras.callbacks.CSVLogger(
                str(snapshot_dir / f"snapshot_{snapshot_index}_history.csv"),
                append=initial_epoch > 0,
            ),
            ResumeCheckpoint(state, STAGE_3, epochs_per_snapshot),
        ]
        model.fit(
            train_ds,
            validation_data=valid_ds,
            epochs=epochs_per_snapshot,
            initial_epoch=initial_epoch,
            class_weight=class_weights,
            callbacks=callbacks,
        )

        if state.epoch < epochs_per_snapshot:
            state.consume_stop_request()
            raise TrainingPaused(
                f"stage_3 snapshot {snapshot_index} berhenti di epoch "
                f"{state.epoch}/{epochs_per_snapshot}"
            )

        snapshot_path = snapshot_dir / f"snapshot_{snapshot_index}.keras"
        model.save(snapshot_path)
        state.snapshot_index = snapshot_index
        state.epoch = 0
        state.snapshot_paths.append(str(snapshot_path))
        state.save()

    return [Path(path) for path in state.snapshot_paths]
