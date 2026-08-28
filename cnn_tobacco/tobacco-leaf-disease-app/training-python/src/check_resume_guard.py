"""Uji ringan logika guard_stage_finished. Tidak menyentuh dataset atau model.

Menjawab satu pertanyaan: setelah fit() berhenti, apakah pipeline boleh lanjut
ke stage berikutnya atau harus berhenti sebagai pause?

Jalankan:
    .venv\\Scripts\\python.exe src\\check_resume_guard.py
"""

from __future__ import annotations

import sys
import tempfile
from pathlib import Path

from resume import STAGE_1, TrainingPaused, TrainingState, guard_stage_finished


class FakeEarlyStopping:
    """Menirukan atribut EarlyStopping yang dibaca guard_stage_finished.

    Keras menyetel stopped_epoch ke nomor epoch saat callback menghentikan
    training, dan membiarkannya 0 kalau tidak pernah aktif.
    """

    def __init__(self, stopped_epoch: int = 0) -> None:
        self.stopped_epoch = stopped_epoch


def make_state(tmp: Path, stage: str, epoch: int) -> TrainingState:
    state = TrainingState(tmp, "fingerprint-uji")
    state.stage = stage
    state.epoch = epoch
    return state


def run_case(name: str, expectation: str, fn) -> bool:
    try:
        fn()
        actual = "lanjut"
    except TrainingPaused as error:
        actual = "pause"
        detail = str(error)
    else:
        detail = "tidak ada exception"

    ok = actual == expectation
    mark = "PASS" if ok else "GAGAL"
    print(f"  [{mark}] {name}")
    print(f"         harapan={expectation} hasil={actual} ({detail})")
    return ok


def main() -> int:
    total_epochs = 15
    results: list[bool] = []

    print("=" * 74)
    print("UJI guard_stage_finished  (EarlyStopping vs pause)")
    print("=" * 74)

    with tempfile.TemporaryDirectory() as raw_tmp:
        tmp = Path(raw_tmp)

        # ---- Kasus A: epoch mencapai maksimum ----------------------------
        # Tidak ada EarlyStopping, epoch penuh -> stage selesai wajar.
        state_a = make_state(tmp / "a", STAGE_1, total_epochs)
        results.append(
            run_case(
                "A. epoch penuh (15/15), tanpa EarlyStopping",
                "lanjut",
                lambda: guard_stage_finished(state_a, STAGE_1, total_epochs, None),
            )
        )

        # ---- Kasus B: dihentikan EarlyStopping ---------------------------
        # Epoch belum penuh TAPI EarlyStopping yang menghentikan -> sah selesai.
        state_b = make_state(tmp / "b", STAGE_1, 9)
        results.append(
            run_case(
                "B. berhenti di 9/15 karena EarlyStopping",
                "lanjut",
                lambda: guard_stage_finished(
                    state_b, STAGE_1, total_epochs, FakeEarlyStopping(stopped_epoch=8)
                ),
            )
        )
        # Stage yang selesai lewat EarlyStopping harus ditandai penuh, supaya
        # tidak diulang kalau proses mati sebelum advance_to stage berikutnya.
        epoch_b_ok = state_b.epoch == total_epochs
        print(
            f"  [{'PASS' if epoch_b_ok else 'GAGAL'}] B. state.epoch ditandai penuh "
            f"setelah EarlyStopping (epoch={state_b.epoch}, harusnya {total_epochs})"
        )
        results.append(epoch_b_ok)

        # ---- Kasus C: pause oleh user ------------------------------------
        # Epoch belum penuh, tidak ada EarlyStopping -> pause.
        state_c = make_state(tmp / "c", STAGE_1, 6)
        results.append(
            run_case(
                "C. berhenti di 6/15 karena Ctrl+C / STOP",
                "pause",
                lambda: guard_stage_finished(state_c, STAGE_1, total_epochs, None),
            )
        )

        # ---- Kasus D: STOP menang atas EarlyStopping ---------------------
        # Kalau user menekan STOP tepat saat EarlyStopping juga aktif, permintaan
        # user harus menang supaya progress tersimpan sebagai pause biasa.
        state_d = make_state(tmp / "d", STAGE_1, 7)
        state_d.checkpoint_dir.mkdir(parents=True, exist_ok=True)
        state_d.stop_file.touch()
        results.append(
            run_case(
                "D. EarlyStopping aktif TAPI file STOP ada -> user menang",
                "pause",
                lambda: guard_stage_finished(
                    state_d, STAGE_1, total_epochs, FakeEarlyStopping(stopped_epoch=6)
                ),
            )
        )

    print("-" * 74)
    passed = sum(1 for r in results if r)
    print(f"HASIL: {passed}/{len(results)} pemeriksaan lolos")
    print("=" * 74)
    return 0 if passed == len(results) else 1


if __name__ == "__main__":
    sys.exit(main())
