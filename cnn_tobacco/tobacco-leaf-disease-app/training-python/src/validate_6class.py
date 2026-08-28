"""Validasi konsistensi sistem 6 kelas sebelum training panjang dijalankan.

Skrip ini TIDAK melatih model. Yang dilakukan hanya membangun arsitektur,
menghitung file dataset, dan membaca kode backend untuk memastikan urutan kelas
di training, di disease.go, dan di migration database benar-benar sama.

Jalankan dari folder training-python:
    .venv\\Scripts\\python.exe src\\validate_6class.py
"""

from __future__ import annotations

import platform
import re
import sys
from pathlib import Path

import numpy as np
import tensorflow as tf

from dataset import (
    IMAGE_EXTENSIONS,
    build_augmentation,
    compute_class_weights,
    load_config,
    validate_dataset,
)
from model import build_model, freeze_backbone


TRAINING_ROOT = Path(__file__).resolve().parents[1]
APP_ROOT = TRAINING_ROOT.parent

# Kontrak taksonomi final. Urutan = index output softmax/ONNX.
EXPECTED_CLASSES = ["brown_spot", "cmv", "frog_eye", "healthy", "tmv", "wildfire"]

# Angka Dataset_citra1_balanced, hasil src/rebalance_dataset.py.
# Split dibangun per unit (1 daun / 1 gambar asli), sehingga jumlah FILE per
# kelas tidak rata walaupun jumlah UNIT-nya rata: satu daun bisa menyumbang
# dua tampilan (TV3 + TV6). Yang disamakan adalah unit di val dan test,
# masing-masing 15 dan 20 unit per kelas.
EXPECTED_COUNTS = {
    "train": {"brown_spot": 107, "cmv": 82, "frog_eye": 120, "healthy": 174, "tmv": 182, "wildfire": 165},
    "valid": {"brown_spot": 22, "cmv": 24, "frog_eye": 21, "healthy": 20, "tmv": 20, "wildfire": 25},
    "test": {"brown_spot": 29, "cmv": 32, "frog_eye": 29, "healthy": 27, "tmv": 28, "wildfire": 33},
}
EXPECTED_TOTALS = {"train": 830, "valid": 132, "test": 178}


class Report:
    def __init__(self) -> None:
        self.failures: list[str] = []

    def section(self, title: str) -> None:
        print()
        print("=" * 74)
        print(title)
        print("=" * 74)

    def info(self, label: str, value) -> None:
        print(f"  {label:.<40} {value}")

    def check(self, label: str, ok: bool, detail: str = "") -> bool:
        mark = "PASS" if ok else "GAGAL"
        print(f"  [{mark}] {label}" + (f" -> {detail}" if detail else ""))
        if not ok:
            self.failures.append(label)
        return ok


def count_images(class_dir: Path) -> int:
    if not class_dir.exists():
        return 0
    return sum(
        1
        for p in class_dir.rglob("*")
        if p.is_file() and p.suffix.lower() in IMAGE_EXTENSIONS
    )


def parameter_counts(model: tf.keras.Model) -> tuple[int, int]:
    trainable = int(sum(np.prod(w.shape) for w in model.trainable_weights))
    non_trainable = int(sum(np.prod(w.shape) for w in model.non_trainable_weights))
    return trainable, non_trainable


def check_environment(report: Report) -> None:
    report.section("1. ENVIRONMENT")
    report.info("Python", platform.python_version())
    report.info("Executable", sys.executable)
    report.info("Platform", f"{platform.system()} {platform.release()}")
    report.info("TensorFlow", tf.__version__)
    # tf.keras di TF 2.15 adalah lazy loader tanpa __version__, jadi versi Keras
    # diambil dari paket keras langsung.
    try:
        import keras

        report.info("Keras", keras.__version__)
    except Exception as error:
        report.info("Keras", f"(tidak terbaca: {error})")

    build_info = tf.sysconfig.get_build_info()
    report.info("Dibangun dengan CUDA", build_info.get("is_cuda_build", "tidak diketahui"))
    report.info("CUDA version", build_info.get("cuda_version", "-"))
    report.info("cuDNN version", build_info.get("cudnn_version", "-"))

    gpus = tf.config.list_physical_devices("GPU")
    cpus = tf.config.list_physical_devices("CPU")
    report.info("Physical GPU devices", len(gpus))
    report.info("Physical CPU devices", len(cpus))
    if gpus:
        for gpu in gpus:
            report.info("  GPU", gpu.name)
            try:
                report.info("  detail", tf.config.experimental.get_device_details(gpu))
            except Exception:
                pass
        print("\n  Training akan memakai GPU.")
    else:
        print(
            "\n  CATATAN: tidak ada GPU terdeteksi, training akan berjalan di CPU.\n"
            "  Ini bukan kegagalan validasi, hanya berpengaruh ke lama training."
        )


def check_config(report: Report, config: dict) -> None:
    report.section("2. CONFIG")
    classes = list(config["model"]["classes"])
    num_classes = int(config["model"]["num_classes"])

    report.info("Backbone", config["model"]["backbone"])
    report.info("Pretrained", config["model"]["pretrained"])
    report.info("Input size", config["model"]["input_size"])
    report.info("num_classes", num_classes)
    report.info("Dataset path", config["dataset"]["path"])
    report.info("init_backbone_from", config["model"].get("init_backbone_from") or "(tidak dipakai)")

    print()
    report.check("num_classes == 6", num_classes == 6, str(num_classes))
    report.check("jumlah entri classes == 6", len(classes) == 6, str(len(classes)))
    report.check(
        "urutan classes sesuai kontrak", classes == EXPECTED_CLASSES, str(classes)
    )
    report.check(
        "classes terurut alfabetis (harus sama dengan urutan folder)",
        classes == sorted(classes),
    )

    print("\n  Hyperparameter training:")
    report.info("batch_size", config["training"]["batch_size"])
    report.info("optimizer", config["training"]["optimizer"])
    report.info("loss", config["training"]["loss"])
    report.info("label_smoothing", config["training"]["label_smoothing"])
    report.info("primary_metric", config["training"]["primary_metric"])
    report.info("random_seed", config["training"]["random_seed"])

    s1 = config["stage_1_transfer_learning"]
    s2 = config["stage_2_fine_tuning"]
    s3 = config["stage_3_snapshot"]
    print("\n  Stage 1 (transfer learning):")
    report.info("epochs", s1["epochs"])
    report.info("learning_rate", s1["learning_rate"])
    report.info("freeze_backbone", s1["freeze_backbone"])
    print("\n  Stage 2 (fine tuning):")
    report.info("epochs", s2["epochs"])
    report.info("learning_rate", s2["learning_rate"])
    report.info("unfreeze_ratio", s2["unfreeze_ratio"])
    print("\n  Stage 3 (snapshot):")
    report.info("enabled", s3["enabled"])
    report.info("snapshot_count", s3["snapshot_count"])
    report.info("epoch_per_snapshot", s3["epoch_per_snapshot"])
    report.info("total_epoch", s3["total_epoch"])
    report.info("lr_max", s3["lr_max"])
    report.info("lr_min", s3["lr_min"])
    report.info("scheduler", s3["scheduler"])

    print("\n  Regularisasi:")
    report.info("dropout_1", config["regularization"]["dropout_1"])
    report.info("dropout_2", config["regularization"]["dropout_2"])
    report.info("class_weight", config["regularization"]["class_weight"])


def check_dataset(report: Report, config: dict) -> None:
    report.section("3. DATASET")
    root = Path(config["dataset"]["path"])
    report.info("Root", root)
    report.check("folder dataset ada", root.exists(), str(root))
    if not root.exists():
        return

    # validate_dataset juga menjalankan gate folder-kelas vs config.
    try:
        split_paths = validate_dataset(config)
        report.check("split train/val/test ada dan folder kelas cocok dengan config", True)
    except Exception as error:
        report.check("split train/val/test ada dan folder kelas cocok dengan config", False, str(error))
        return

    classes = list(config["model"]["classes"])
    grand_total = 0

    for split in ("train", "valid", "test"):
        split_dir = split_paths[split]
        folders = sorted(p.name for p in split_dir.iterdir() if p.is_dir())
        print(f"\n  [{split}] {split_dir}")

        total = 0
        for index, class_name in enumerate(classes):
            actual = count_images(split_dir / class_name)
            expected = EXPECTED_COUNTS[split][class_name]
            total += actual
            status = "ok" if actual == expected else f"HARUSNYA {expected}"
            print(f"      index {index}  {class_name:.<24} {actual:>4}  ({status})")

        grand_total += total
        report.check(
            f"total {split} == {EXPECTED_TOTALS[split]}",
            total == EXPECTED_TOTALS[split],
            str(total),
        )
        report.check(
            f"urutan folder {split} == urutan classes di config",
            folders == classes,
            str(folders),
        )

    print()
    expected_grand_total = sum(EXPECTED_TOTALS.values())
    report.check(
        f"total seluruh dataset == {expected_grand_total}",
        grand_total == expected_grand_total,
        str(grand_total),
    )
    print(
        "\n  Split train/val/test dipakai apa adanya dari folder di disk.\n"
        "  Tidak ada pemecahan ulang (re-split) di pipeline ini."
    )

    print("\n  Class mapping final (index -> nama -> id database):")
    for index, class_name in enumerate(classes):
        print(f"      {index}  {class_name:.<24} id_db={index + 1}")

    print("\n  Augmentasi (train saja, dilakukan on-the-fly):")
    augmentation = build_augmentation(int(config["model"]["input_size"]))
    for layer in augmentation.layers:
        params = {
            k: v
            for k, v in layer.get_config().items()
            if k not in ("name", "trainable", "dtype", "seed", "batch_input_shape")
        }
        print(f"      - {layer.__class__.__name__}: {params}")

    print("\n  Class weights:")
    weights = compute_class_weights(config)
    if weights is None:
        print("      Dinonaktifkan (class_weight: false). Setiap kelas berbobot sama.")
        counts = [EXPECTED_COUNTS["train"][c] for c in classes]
        print(
            f"      Rasio kelas terkecil:terbesar = {min(counts)}:{max(counts)} "
            f"({max(counts) / min(counts):.2f}:1)"
        )
    else:
        for index, class_name in enumerate(classes):
            print(f"      {index} {class_name:.<24} {weights[index]:.4f}")


def check_model(report: Report, config: dict) -> tf.keras.Model:
    report.section("4. MODEL")
    print("  Membangun arsitektur (tanpa training)...\n")
    model, backbone = build_model(config)

    print()
    report.info("Nama model", model.name)
    report.info("Backbone", config["model"]["backbone"])
    report.info("Input shape", model.input_shape)
    report.info("Output shape", model.output_shape)

    output_layer = model.layers[-1]
    report.info("Layer output", output_layer.name)
    report.info("Units", output_layer.units)
    report.info("Activation", output_layer.activation.__name__)

    print()
    report.check(
        "output shape == (None, 6)", model.output_shape == (None, 6), str(model.output_shape)
    )
    report.check("layer terakhir bernama 'probabilities'", output_layer.name == "probabilities")
    report.check("Dense units == 6", output_layer.units == 6, str(output_layer.units))
    report.check("aktivasi == softmax", output_layer.activation.__name__ == "softmax")
    report.check(
        "input shape == (None, 224, 224, 3)",
        model.input_shape == (None, 224, 224, 3),
        str(model.input_shape),
    )

    total_params = model.count_params()
    print("\n  Parameter (semua backbone terbuka):")
    trainable, non_trainable = parameter_counts(model)
    report.info("Total", f"{total_params:,}")
    report.info("Trainable", f"{trainable:,}")
    report.info("Non-trainable", f"{non_trainable:,}")

    print("\n  Parameter pada kondisi STAGE 1 (backbone dibekukan):")
    freeze_backbone(backbone)
    s1_trainable, s1_non_trainable = parameter_counts(model)
    report.info("Trainable", f"{s1_trainable:,}")
    report.info("Non-trainable", f"{s1_non_trainable:,}")
    report.check(
        "stage 1 membekukan sebagian besar parameter",
        s1_trainable < total_params * 0.10,
        f"{s1_trainable:,} dari {total_params:,}",
    )

    unfreeze_ratio = float(config["stage_2_fine_tuning"]["unfreeze_ratio"])
    layer_count = len(backbone.layers)
    print("\n  Rencana STAGE 2 (fine tuning):")
    report.info("Total layer backbone", layer_count)
    report.info("unfreeze_ratio", unfreeze_ratio)
    report.info(
        "Layer dibuka (perkiraan)",
        f"{layer_count - int(layer_count * (1.0 - unfreeze_ratio))} layer terakhir",
    )
    report.info("BatchNormalization", "tetap dibekukan")

    return model


def check_callbacks(report: Report, config: dict) -> None:
    report.section("5. CALLBACKS FINAL PER STAGE")
    s1 = config["stage_1_transfer_learning"]
    s2 = config["stage_2_fine_tuning"]
    s3 = config["stage_3_snapshot"]

    print(f"  STAGE 1 - transfer learning (maks {s1['epochs']} epoch, lr={s1['learning_rate']})")
    print("      1. ModelCheckpoint(monitor='val_loss', save_best_only=True,")
    print("                         save_weights_only=True, initial_value_threshold=<best sebelumnya>)")
    print("      2. EarlyStopping(monitor='val_loss', patience=5,")
    print("                       restore_best_weights=True, verbose=1)")
    print("      3. CSVLogger(stage_1_history.csv)")
    print("      4. ResumeCheckpoint(state, STAGE_1)   <- simpan bobot+epoch tiap epoch, hormati STOP")

    print(f"\n  STAGE 2 - fine tuning (maks {s2['epochs']} epoch, lr={s2['learning_rate']})")
    print("      1. ModelCheckpoint(monitor='val_loss', save_best_only=True,")
    print("                         save_weights_only=True, initial_value_threshold=<best sebelumnya>)")
    print("      2. ReduceLROnPlateau(monitor='val_loss', factor=0.2, patience=2,")
    print("                           min_lr=1e-7, verbose=1)")
    print("      3. EarlyStopping(monitor='val_loss', patience=5,")
    print("                       restore_best_weights=True, verbose=1)")
    print("      4. CSVLogger(stage_2_history.csv)")
    print("      5. ResumeCheckpoint(state, STAGE_2)")

    print(
        f"\n  STAGE 3 - snapshot ({s3['snapshot_count']} snapshot x {s3['epoch_per_snapshot']} epoch, "
        f"lr {s3['lr_max']} -> {s3['lr_min']})"
    )
    print("      1. CosineAnnealingSnapshot(lr_max, lr_min, epochs_per_snapshot)")
    print("      2. CSVLogger(snapshot_N_history.csv)")
    print("      3. ResumeCheckpoint(state, STAGE_3)")
    print("      TANPA EarlyStopping - stage 3 memang harus menghasilkan")
    print("      beberapa snapshot utuh untuk dibandingkan evaluation pipeline.")

    print("\n  Urutan pemulihan bobot setelah fit() stage 1 dan 2:")
    print("      a. EarlyStopping mengembalikan bobot terbaik DALAM proses ini")
    print("         (restore_best_weights=True).")
    print("      b. Setelah itu kode memuat ulang stage_N_best.weights.h5 dari")
    print("         ModelCheckpoint, yang sadar riwayat lintas resume lewat")
    print("         initial_value_threshold.")
    print("      Jadi stage berikutnya selalu menerima bobot val_loss TERBAIK,")
    print("      bukan bobot epoch terakhir.")


def check_backend(report: Report, config: dict) -> None:
    report.section("6. BACKEND GO + DATABASE")
    classes = list(config["model"]["classes"])

    disease_go = APP_ROOT / "backend-go" / "internal" / "disease" / "disease.go"
    report.info("disease.go", disease_go)
    if not disease_go.exists():
        report.check("disease.go ada", False, str(disease_go))
        return

    text = disease_go.read_text(encoding="utf-8")
    match = re.search(r"var Classes = \[\]string\{(.*?)\n\}", text, re.S)
    go_classes = re.findall(r'"([^"]+)"', match.group(1)) if match else []

    print("\n  disease.Classes:")
    for index, name in enumerate(go_classes):
        print(f"      {index}  {name}")

    print()
    report.check("disease.Classes berjumlah 6", len(go_classes) == 6, str(len(go_classes)))
    report.check(
        "urutan disease.Classes == urutan classes training",
        go_classes == classes,
        f"go={go_classes}",
    )

    migration = APP_ROOT / "backend-go" / "migrations" / "003_six_class_model.sql"
    print()
    report.info("Migration 003", migration)
    report.check("migration 003 ada", migration.exists())
    if migration.exists():
        sql = migration.read_text(encoding="utf-8")
        pairs = re.findall(
            r"UPDATE disease_classes SET id = (\d+) WHERE class_name = '([^']+)'", sql
        )
        mapping = {name: int(new_id) for new_id, name in pairs}
        print("\n  Pemetaan id database di migration:")
        for index, class_name in enumerate(classes):
            got = mapping.get(class_name)
            want = index + 1
            status = "ok" if got == want else f"HARUSNYA {want}"
            print(f"      id {got}  {class_name:.<24} ({status})")

        expected_mapping = {name: i + 1 for i, name in enumerate(classes)}
        report.check(
            "id database == index model + 1", mapping == expected_mapping, str(mapping)
        )
        report.check(
            "migration menghapus relasi obat lama",
            "DELETE FROM disease_medicines" in sql,
        )
        report.check(
            "migration membuang 10 kelas lama",
            "DELETE FROM disease_classes" in sql,
        )
        report.check("migration dibungkus transaksi", "BEGIN;" in sql and "COMMIT;" in sql)

    onnx_path = APP_ROOT / "backend-go" / "models" / "best_model.onnx"
    print()
    report.info("ONNX backend", onnx_path)
    report.check(
        "ONNX 16 kelas lama TIDAK aktif lagi",
        not onnx_path.exists(),
        "sudah tidak ada" if not onnx_path.exists() else "MASIH ADA - harus dipindah",
    )

    backup = TRAINING_ROOT / "models_16class_backup"
    report.check("backup artefak 16 kelas tersimpan", backup.exists(), str(backup))


def check_checkpoint_state(report: Report, config: dict) -> None:
    report.section("7. STATE CHECKPOINT")
    from resume import config_fingerprint

    checkpoint_dir = TRAINING_ROOT / "models" / "checkpoints"
    state_path = checkpoint_dir / "resume_state.json"
    weights_path = checkpoint_dir / "resume.weights.h5"

    report.info("Folder checkpoint", checkpoint_dir)
    report.info("Fingerprint config 6 kelas", config_fingerprint(config))

    report.check("tidak ada resume_state.json aktif", not state_path.exists())
    report.check("tidak ada resume.weights.h5 aktif", not weights_path.exists())
    print(
        "\n  Dua lapis pengaman agar checkpoint 16 kelas tidak pernah di-resume:\n"
        "    1. File checkpoint lama sudah dipindah ke models_16class_backup/.\n"
        "    2. config_fingerprint ikut menghitung classes dan dataset. Karena\n"
        "       keduanya berubah, checkpoint lama otomatis ditolak walau file-nya\n"
        "       dikembalikan ke tempat semula."
    )

    print(
        "\n  Batasan yang perlu diketahui soal EarlyStopping dan resume:\n"
        "    State EarlyStopping (best, wait, stopped_epoch) TIDAK ikut disimpan\n"
        "    ke resume_state.json. Bobot dan epoch dapat di-resume, tetapi\n"
        "    patience EarlyStopping akan reset setelah restart proses.\n"
        "    Dampaknya terbatas: bobot terbaik tetap aman karena ModelCheckpoint\n"
        "    menyimpan best_val_loss lintas resume lewat initial_value_threshold."
    )


def main() -> int:
    report = Report()
    config_path = TRAINING_ROOT / "configs" / "train_config.yaml"

    print("=" * 74)
    print("VALIDASI SISTEM 6 KELAS - TANPA TRAINING")
    print("=" * 74)
    print(f"  Config: {config_path}")

    config = load_config(config_path)

    check_environment(report)
    check_config(report, config)
    check_dataset(report, config)
    check_model(report, config)
    check_callbacks(report, config)
    check_backend(report, config)
    check_checkpoint_state(report, config)

    report.section("RINGKASAN")
    if report.failures:
        print(f"  {len(report.failures)} pemeriksaan GAGAL:")
        for item in report.failures:
            print(f"    - {item}")
        print("\n  Perbaiki dulu sebelum menjalankan training.")
        return 1

    print("  Semua pemeriksaan lolos. Sistem konsisten di 6 kelas.")
    print("\n  Training BELUM dijalankan. Untuk memulai:")
    print("      .\\train-model.ps1 -Fresh")
    return 0


if __name__ == "__main__":
    sys.exit(main())
