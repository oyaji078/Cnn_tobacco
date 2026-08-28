from __future__ import annotations

from pathlib import Path
from typing import Any

import tensorflow as tf

from model import compile_model, unfreeze_last_backbone_layers
from resume import STAGE_2, ResumeCheckpoint, TrainingState, guard_stage_finished


def run_fine_tuning(
    model: tf.keras.Model,
    backbone: tf.keras.Model,
    train_ds: tf.data.Dataset,
    valid_ds: tf.data.Dataset,
    class_weights: dict[int, float] | None,
    config: dict[str, Any],
    output_dir: Path,
    state: TrainingState,
) -> tf.keras.callbacks.History:
    stage_config = config["stage_2_fine_tuning"]
    output_dir.mkdir(parents=True, exist_ok=True)

    unfreeze_last_backbone_layers(backbone, float(stage_config["unfreeze_ratio"]))
    compile_model(model, config, float(stage_config["learning_rate"]))

    epochs = int(stage_config["epochs"])
    initial_epoch = state.initial_epoch_for(STAGE_2)
    if initial_epoch:
        print(f"[RESUME] Stage 2 dilanjutkan dari epoch {initial_epoch}/{epochs}.")

    best_weights_path = output_dir / "stage_2_best.weights.h5"

    # Lihat catatan yang sama di train_head.py: bobot final tetap diambil dari
    # best_weights_path, bukan dari restore_best_weights, supaya rekor terbaik
    # selamat melewati pause/resume.
    early_stopping = tf.keras.callbacks.EarlyStopping(
        monitor="val_loss",
        patience=5,
        restore_best_weights=True,
        verbose=1,
    )
    # ReduceLROnPlateau memakai patience lebih pendek dari EarlyStopping, jadi
    # learning rate diturunkan dulu sebelum stage benar-benar dihentikan.
    # Catatan resume: penurunan LR tidak ikut tersimpan di checkpoint, sehingga
    # setelah resume LR kembali ke nilai stage_2 di config.
    reduce_lr = tf.keras.callbacks.ReduceLROnPlateau(
        monitor="val_loss",
        factor=0.2,
        patience=2,
        min_lr=1e-7,
        verbose=1,
    )
    callbacks = [
        tf.keras.callbacks.ModelCheckpoint(
            filepath=str(best_weights_path),
            monitor="val_loss",
            save_best_only=True,
            save_weights_only=True,
            initial_value_threshold=state.best_threshold_for(STAGE_2),
        ),
        reduce_lr,
        early_stopping,
        tf.keras.callbacks.CSVLogger(
            str(output_dir / "stage_2_history.csv"), append=initial_epoch > 0
        ),
        ResumeCheckpoint(state, STAGE_2, epochs),
    ]

    history = model.fit(
        train_ds,
        validation_data=valid_ds,
        epochs=epochs,
        initial_epoch=initial_epoch,
        class_weight=class_weights,
        callbacks=callbacks,
    )
    guard_stage_finished(state, STAGE_2, epochs, early_stopping)

    # Stage 3 harus mulai dari bobot val_loss terbaik, bukan bobot epoch terakhir.
    if best_weights_path.exists():
        model.load_weights(str(best_weights_path))
        print(f"[OK] Stage 2 selesai. Bobot terbaik dimuat (val_loss={state.best_val_loss.get(STAGE_2):.4f}).")
    return history
