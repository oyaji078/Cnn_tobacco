"""Checkpoint per-epoch supaya training bisa di-pause dan dilanjutkan.

Training penuh di CPU makan waktu belasan jam, jadi setiap akhir epoch bobot
model dan posisi training disimpan. Kalau proses dihentikan (Ctrl+C, listrik
mati, atau lewat file STOP), menjalankan ulang perintah yang sama akan
melanjutkan dari epoch terakhir yang selesai.

Catatan: yang disimpan hanya bobot model, bukan state optimizer. Setelah resume
momentum AdamW mulai dari nol lagi; efeknya kecil dan hanya terasa 1-2 epoch.
"""

from __future__ import annotations

import hashlib
import json
import os
from pathlib import Path
from typing import Any

import tensorflow as tf


STAGE_1 = "stage_1"
STAGE_2 = "stage_2"
STAGE_3 = "stage_3"
STAGE_DONE = "done"
STAGE_ORDER = [STAGE_1, STAGE_2, STAGE_3, STAGE_DONE]

STOP_FILE_NAME = "STOP"


class TrainingPaused(Exception):
    """Training berhenti sebelum stage selesai; progress sudah tersimpan."""


def stage_index(stage: str) -> int:
    return STAGE_ORDER.index(stage)


def config_fingerprint(config: dict[str, Any]) -> str:
    """Sidik jari config. Kalau config berubah, checkpoint lama tidak dipakai."""
    payload = json.dumps(
        {
            "backbone": config["model"]["backbone"],
            "classes": config["model"]["classes"],
            "input_size": config["model"]["input_size"],
            "dataset": config["dataset"],
            "batch_size": config["training"]["batch_size"],
            "stage_1_epochs": config["stage_1_transfer_learning"]["epochs"],
            "stage_2_epochs": config["stage_2_fine_tuning"]["epochs"],
            "stage_3": config["stage_3_snapshot"],
        },
        sort_keys=True,
    )
    return hashlib.sha256(payload.encode("utf-8")).hexdigest()[:16]


class TrainingState:
    def __init__(self, checkpoint_dir: Path, fingerprint: str) -> None:
        self.checkpoint_dir = checkpoint_dir
        self.fingerprint = fingerprint
        self.state_path = checkpoint_dir / "resume_state.json"
        self.weights_path = checkpoint_dir / "resume.weights.h5"
        self.stop_file = checkpoint_dir / STOP_FILE_NAME

        self.stage = STAGE_1
        self.epoch = 0
        self.snapshot_index = 0
        self.snapshot_paths: list[str] = []
        # val_loss terbaik per stage. Ikut disimpan supaya ModelCheckpoint tidak
        # mulai ulang dari inf setelah resume dan menimpa bobot terbaik.
        self.best_val_loss: dict[str, float] = {}

    # ---------- persistence ----------

    def load(self) -> bool:
        """Kembalikan True kalau checkpoint valid berhasil dimuat."""
        if not self.state_path.exists() or not self.weights_path.exists():
            return False

        data = json.loads(self.state_path.read_text(encoding="utf-8"))
        if data.get("fingerprint") != self.fingerprint:
            print(
                "[WARN] Checkpoint lama dibuat dengan config berbeda "
                "(dataset/kelas/epoch berubah) sehingga diabaikan. "
                "Training dimulai dari awal."
            )
            return False

        self.stage = data.get("stage", STAGE_1)
        self.epoch = int(data.get("epoch", 0))
        self.snapshot_index = int(data.get("snapshot_index", 0))
        self.snapshot_paths = list(data.get("snapshot_paths", []))
        self.best_val_loss = {
            key: float(value) for key, value in dict(data.get("best_val_loss", {})).items()
        }
        return True

    def save(self) -> None:
        self.checkpoint_dir.mkdir(parents=True, exist_ok=True)
        payload = {
            "fingerprint": self.fingerprint,
            "stage": self.stage,
            "epoch": self.epoch,
            "snapshot_index": self.snapshot_index,
            "snapshot_paths": self.snapshot_paths,
            "best_val_loss": self.best_val_loss,
        }
        temp_path = self.state_path.with_suffix(".json.tmp")
        temp_path.write_text(json.dumps(payload, indent=2), encoding="utf-8")
        os.replace(temp_path, self.state_path)

    def save_weights(self, model: tf.keras.Model) -> None:
        """Tulis ke file sementara dulu supaya checkpoint tidak korup kalau
        proses dimatikan tepat saat penyimpanan berlangsung."""
        self.checkpoint_dir.mkdir(parents=True, exist_ok=True)
        temp_path = self.checkpoint_dir / "resume.tmp.weights.h5"
        model.save_weights(str(temp_path))
        os.replace(temp_path, self.weights_path)

    def advance_to(self, stage: str) -> None:
        self.stage = stage
        self.epoch = 0
        self.save()

    def clear(self) -> None:
        for path in (self.state_path, self.weights_path, self.stop_file):
            path.unlink(missing_ok=True)

    # ---------- helper ----------

    def initial_epoch_for(self, stage: str) -> int:
        """Epoch awal untuk stage tertentu; 0 kalau stage itu belum tersentuh."""
        return self.epoch if self.stage == stage else 0

    def best_threshold_for(self, stage: str) -> float | None:
        """Ambang awal ModelCheckpoint supaya bobot terbaik selamat dari resume."""
        return self.best_val_loss.get(stage)

    def should_run(self, stage: str) -> bool:
        return stage_index(self.stage) <= stage_index(stage)

    def consume_stop_request(self) -> bool:
        if self.stop_file.exists():
            self.stop_file.unlink(missing_ok=True)
            return True
        return False


class ResumeCheckpoint(tf.keras.callbacks.Callback):
    """Simpan bobot + posisi training setiap akhir epoch, dan hormati file STOP."""

    def __init__(self, state: TrainingState, stage: str, total_epochs: int) -> None:
        super().__init__()
        self.state = state
        self.stage = stage
        self.total_epochs = total_epochs

    def on_epoch_end(self, epoch: int, logs: dict | None = None) -> None:
        self.state.save_weights(self.model)
        self.state.stage = self.stage
        self.state.epoch = epoch + 1

        val_loss = (logs or {}).get("val_loss")
        if val_loss is not None:
            previous = self.state.best_val_loss.get(self.stage)
            if previous is None or float(val_loss) < previous:
                self.state.best_val_loss[self.stage] = float(val_loss)

        self.state.save()

        if self.state.stop_file.exists():
            print(
                f"\n[PAUSE] File STOP terdeteksi. Berhenti di {self.stage} "
                f"epoch {epoch + 1}/{self.total_epochs}."
            )
            self.model.stop_training = True


def guard_stage_finished(
    state: TrainingState,
    stage: str,
    total_epochs: int,
    early_stopping: tf.keras.callbacks.EarlyStopping | None = None,
) -> None:
    """Dipanggil setelah fit(). Kalau epoch belum penuh berarti training
    dihentikan lebih awal, jadi pipeline tidak boleh lanjut ke stage berikutnya.

    Ada DUA sebab berbeda kenapa fit() bisa berhenti sebelum epoch penuh, dan
    keduanya tidak boleh diperlakukan sama:

    1. User menekan pause (Ctrl+C atau file STOP)  -> stage memang belum
       selesai, pipeline harus berhenti dan bisa dilanjutkan nanti.
    2. EarlyStopping memutuskan val_loss sudah tidak membaik -> stage SELESAI
       secara sah, pipeline harus lanjut ke stage berikutnya.

    Tanpa pembedaan ini, EarlyStopping akan selalu dibaca sebagai pause: setiap
    kali dijalankan ulang, stage berhenti lagi di titik yang sama dan pipeline
    tidak pernah sampai ke stage berikutnya.
    """
    stopped_by_early_stopping = (
        early_stopping is not None and getattr(early_stopping, "stopped_epoch", 0) > 0
    )

    # Permintaan pause dari user selalu menang atas EarlyStopping, supaya
    # menekan STOP tepat saat konvergen tetap menyimpan progress seperti biasa.
    if stopped_by_early_stopping and not state.stop_file.exists():
        print(
            f"[OK] {stage} dihentikan EarlyStopping di epoch {state.epoch}/{total_epochs} "
            "(val_loss tidak membaik lagi). Stage dianggap selesai."
        )
        # Tandai penuh supaya stage ini tidak diulang kalau proses mati setelah
        # titik ini tapi sebelum advance_to(stage berikutnya).
        state.epoch = total_epochs
        state.save()
        return

    if state.stage == stage and state.epoch < total_epochs:
        state.consume_stop_request()
        raise TrainingPaused(
            f"{stage} berhenti di epoch {state.epoch}/{total_epochs}"
        )
