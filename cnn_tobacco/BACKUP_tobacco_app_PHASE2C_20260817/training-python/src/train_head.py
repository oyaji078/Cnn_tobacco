from __future__ import annotations

from pathlib import Path
from typing import Any

import tensorflow as tf

from model import compile_model, freeze_backbone
from resume import STAGE_1, ResumeCheckpoint, TrainingState, guard_stage_finished


def run_transfer_learning(
    model: tf.keras.Model,
    backbone: tf.keras.Model,
    train_ds: tf.data.Dataset,
    valid_ds: tf.data.Dataset,
    class_weights: dict[int, float] | None,
    config: dict[str, Any],
    output_dir: Path,
    state: TrainingState,
) -> tf.keras.callbacks.History:
    stage_config = config["stage_1_transfer_learning"]
    output_dir.mkdir(parents=True, exist_ok=True)
    freeze_backbone(backbone)
    compile_model(model, config, float(stage_config["learning_rate"]))

    epochs = int(stage_config["epochs"])
    initial_epoch = state.initial_epoch_for(STAGE_1)
    if initial_epoch:
        print(f"[RESUME] Stage 1 dilanjutkan dari epoch {initial_epoch}/{epochs}.")

    best_weights_path = output_dir / "stage_1_best.weights.h5"

    # restore_best_weights hanya memulihkan bobot terbaik SELAMA satu proses
    # fit(). Setelah resume, EarlyStopping mulai lagi dengan best=inf sehingga
    # "terbaik" versinya bisa lebih buruk dari rekor sebelum pause. Karena itu
    # bobot final tetap diambil dari best_weights_path di bawah, yang sadar
    # riwayat lewat initial_value_threshold.
    early_stopping = tf.keras.callbacks.EarlyStopping(
        monitor="val_loss",
        patience=5,
        restore_best_weights=True,
        verbose=1,
    )
    callbacks = [
        tf.keras.callbacks.ModelCheckpoint(
            filepath=str(best_weights_path),
            monitor="val_loss",
            save_best_only=True,
            save_weights_only=True,
            initial_value_threshold=state.best_threshold_for(STAGE_1),
        ),
        early_stopping,
        tf.keras.callbacks.CSVLogger(
            str(output_dir / "stage_1_history.csv"), append=initial_epoch > 0
        ),
        ResumeCheckpoint(state, STAGE_1, epochs),
    ]

    history = model.fit(
        train_ds,
        validation_data=valid_ds,
        epochs=epochs,
        initial_epoch=initial_epoch,
        class_weight=class_weights,
        callbacks=callbacks,
    )
    guard_stage_finished(state, STAGE_1, epochs, early_stopping)

    # Stage 2 harus mulai dari bobot val_loss terbaik, bukan bobot epoch terakhir.
    if best_weights_path.exists():
        model.load_weights(str(best_weights_path))
        print(f"[OK] Stage 1 selesai. Bobot terbaik dimuat (val_loss={state.best_val_loss.get(STAGE_1):.4f}).")
    return history
