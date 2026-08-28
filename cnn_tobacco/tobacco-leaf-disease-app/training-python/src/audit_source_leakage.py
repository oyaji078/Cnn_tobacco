"""Audit data leakage berdasarkan ID daun sumber (source leaf).

Dataset TLA punya dua tampilan untuk daun yang sama: TV3 (daun utuh) dan TV6
(crop fragmen penyakit). Keduanya file berbeda dengan hash berbeda, tetapi
berasal dari DAUN yang sama. Kalau satu daun tersebar antara train dan test,
model bisa "mengenali" daun itu dan skornya jadi terlalu optimis.

Karena itu pemeriksaan di sini memakai source leaf ID dari nama file
(regex IMG_\\d+), BUKAN hash file.

Skrip ini hanya MEMBACA. Tidak memindahkan, mengganti nama, atau mengubah
satu pun file dataset.

Jalankan dari folder training-python:
    .venv\\Scripts\\python.exe src\\audit_source_leakage.py
"""

from __future__ import annotations

import csv
import re
import sys
from collections import defaultdict
from pathlib import Path

import yaml


TRAINING_ROOT = Path(__file__).resolve().parents[1]
REPORTS_DIR = TRAINING_ROOT / "reports"
AUDIT_CSV = REPORTS_DIR / "source_leaf_split_audit.csv"
OVERLAP_TXT = REPORTS_DIR / "source_leaf_overlap_report.txt"

SPLITS = ("train", "val", "test")
IMAGE_EXTENSIONS = {".jpg", ".jpeg", ".png", ".webp", ".bmp"}
# Dataset ini memakai DUA pola penamaan sumber:
#   IMG_9301            -> penghitung kamera biasa
#   IMG20210719155120   -> timestamp, tanpa underscore (dipakai sebagian file tmv)
# Underscore dibuat opsional supaya kedua pola ikut teraudit. Kalau pola kedua
# dilewatkan, 6 file tmv tidak akan pernah dicek overlap-nya.
SOURCE_ID_PATTERN = re.compile(r"IMG_?\d+")
VIEW_PATTERN = re.compile(r"^(TV\d+)")

lines: list[str] = []


def emit(text: str = "") -> None:
    print(text)
    lines.append(text)


def load_dataset_root() -> tuple[Path, list[str]]:
    config_path = TRAINING_ROOT / "configs" / "train_config.yaml"
    config = yaml.safe_load(config_path.read_text(encoding="utf-8"))
    return Path(config["dataset"]["path"]), list(config["model"]["classes"])


def scan(root: Path, classes: list[str]):
    """Kumpulkan semua file, kelompokkan per (class, source_id, split)."""
    # (class, source_id) -> split -> [filenames]
    groups: dict[tuple[str, str], dict[str, list[str]]] = defaultdict(
        lambda: defaultdict(list)
    )
    unmatched: list[tuple[str, str, str]] = []  # (split, class, filename)
    per_split_files: dict[str, int] = defaultdict(int)
    per_split_class_files: dict[tuple[str, str], int] = defaultdict(int)
    per_split_class_sources: dict[tuple[str, str], set[str]] = defaultdict(set)

    for split in SPLITS:
        split_dir = root / split
        for class_name in classes:
            class_dir = split_dir / class_name
            if not class_dir.exists():
                continue
            for path in sorted(class_dir.iterdir()):
                if not path.is_file() or path.suffix.lower() not in IMAGE_EXTENSIONS:
                    continue

                per_split_files[split] += 1
                per_split_class_files[(split, class_name)] += 1

                match = SOURCE_ID_PATTERN.search(path.name)
                if not match:
                    unmatched.append((split, class_name, path.name))
                    continue

                source_id = match.group(0)
                groups[(class_name, source_id)][split].append(path.name)
                per_split_class_sources[(split, class_name)].add(source_id)

    return groups, unmatched, per_split_files, per_split_class_files, per_split_class_sources


def main() -> int:
    root, classes = load_dataset_root()
    REPORTS_DIR.mkdir(parents=True, exist_ok=True)

    emit("=" * 78)
    emit("AUDIT DATA LEAKAGE BERDASARKAN SOURCE LEAF ID")
    emit("=" * 78)
    emit(f"Dataset : {root}")
    emit(f"Kelas   : {classes}")
    emit(f"Metode  : regex {SOURCE_ID_PATTERN.pattern} pada nama file (BUKAN hash file, karena")
    emit("          TV3 dan TV6 adalah file berbeda dari daun yang sama)")
    emit("Sifat   : read-only, tidak ada file dataset yang diubah")

    groups, unmatched, per_split_files, per_split_class_files, per_split_class_sources = scan(
        root, classes
    )

    # ---------------- 4. Hitungan per split ----------------
    emit()
    emit("=" * 78)
    emit("1-4. HITUNGAN PER SPLIT")
    emit("=" * 78)
    emit(f"  {'split':<8} {'file':>8} {'daun unik':>12} {'daun >1 tampilan':>20}")
    emit("  " + "-" * 52)

    split_sources: dict[str, set[tuple[str, str]]] = {s: set() for s in SPLITS}
    for key, by_split in groups.items():
        for split in by_split:
            split_sources[split].add(key)

    for split in SPLITS:
        multi = sum(1 for key in split_sources[split] if len(groups[key][split]) > 1)
        emit(
            f"  {split:<8} {per_split_files[split]:>8} {len(split_sources[split]):>12} {multi:>20}"
        )

    total_files = sum(per_split_files.values())
    total_sources = len(groups)
    emit("  " + "-" * 52)
    emit(f"  {'TOTAL':<8} {total_files:>8} {total_sources:>12}")

    if unmatched:
        emit()
        emit(f"  PERHATIAN: {len(unmatched)} file TIDAK cocok pola {SOURCE_ID_PATTERN.pattern}")
        emit("  sehingga tidak bisa diaudit lewat source ID:")
        for split, class_name, name in unmatched[:20]:
            emit(f"      [{split}] {class_name}/{name}")
        if len(unmatched) > 20:
            emit(f"      ... dan {len(unmatched) - 20} lainnya")
    else:
        emit()
        emit(
            f"  Semua {total_files} file cocok pola {SOURCE_ID_PATTERN.pattern}. "
            "Tidak ada file yang luput dari audit."
        )

    # ---------------- 8. Per kelas ----------------
    emit()
    emit("=" * 78)
    emit("8. HITUNGAN PER KELAS PER SPLIT")
    emit("=" * 78)
    emit(
        f"  {'kelas':<12} "
        f"{'train img':>10} {'train leaf':>11} "
        f"{'val img':>8} {'val leaf':>9} "
        f"{'test img':>9} {'test leaf':>10}"
    )
    emit("  " + "-" * 74)
    for class_name in classes:
        row = [f"  {class_name:<12}"]
        for split in SPLITS:
            files = per_split_class_files[(split, class_name)]
            leaves = len(per_split_class_sources[(split, class_name)])
            width_f, width_l = (10, 11) if split == "train" else ((8, 9) if split == "val" else (9, 10))
            row.append(f"{files:>{width_f}} {leaves:>{width_l}}")
        emit(" ".join(row))

    # ---------------- 5 & 7. Overlap ----------------
    emit()
    emit("=" * 78)
    emit("5-7. PEMERIKSAAN OVERLAP SOURCE LEAF ANTAR SPLIT")
    emit("=" * 78)

    pairs = (("train", "val"), ("train", "test"), ("val", "test"))
    leaks: dict[tuple[str, str], list[tuple[str, str]]] = {}

    for left, right in pairs:
        overlap = sorted(split_sources[left] & split_sources[right])
        leaks[(left, right)] = overlap
        emit()
        emit(f"  {left.upper()} n {right.upper()}: {len(overlap)} daun sumber")
        if overlap:
            for class_name, source_id in overlap:
                by_split = groups[(class_name, source_id)]
                emit(f"      source_id={source_id}  class={class_name}")
                for split in SPLITS:
                    if by_split.get(split):
                        emit(f"         {split:<6}: {by_split[split]}")

    # ---------------- 9. Konsistensi label ----------------
    emit()
    emit("=" * 78)
    emit("9. SATU SOURCE_ID DENGAN LABEL KELAS BERBEDA")
    emit("=" * 78)

    id_to_classes: dict[str, set[str]] = defaultdict(set)
    for class_name, source_id in groups:
        id_to_classes[source_id].add(class_name)
    cross_class = {sid: cls for sid, cls in id_to_classes.items() if len(cls) > 1}

    if not cross_class:
        emit("  Tidak ada source_id yang muncul di lebih dari satu kelas.")
    else:
        emit(f"  {len(cross_class)} source_id muncul di lebih dari satu kelas:")
        emit()
        for source_id, class_set in sorted(cross_class.items()):
            emit(f"    {source_id} -> {sorted(class_set)}")
            for class_name in sorted(class_set):
                by_split = groups[(class_name, source_id)]
                for split in SPLITS:
                    if by_split.get(split):
                        emit(f"        [{class_name}][{split}] {by_split[split]}")
        emit()
        emit("  CATATAN PENTING soal temuan ini:")
        emit("  Nomor IMG berasal dari penghitung kamera dan bisa terulang antar sesi")
        emit("  pemotretan. Jadi ID yang sama di kelas berbeda BELUM TENTU salah label -")
        emit("  bisa saja dua daun yang benar-benar berbeda dengan nomor urut kebetulan")
        emit("  sama. Yang perlu diperiksa manual adalah apakah gambarnya memang daun")
        emit("  yang sama. Untuk audit leakage, pengelompokan tetap memakai")
        emit("  (kelas + source_id) sesuai sifat dataset ini.")

    # ---------------- 10. CSV ----------------
    with AUDIT_CSV.open("w", newline="", encoding="utf-8") as handle:
        writer = csv.writer(handle)
        writer.writerow(
            [
                "class", "source_id", "n_train", "n_val", "n_test", "n_total",
                "splits_present", "n_splits", "is_leak", "views",
                "train_files", "val_files", "test_files",
            ]
        )
        for (class_name, source_id) in sorted(groups):
            by_split = groups[(class_name, source_id)]
            n = {s: len(by_split.get(s, [])) for s in SPLITS}
            present = [s for s in SPLITS if n[s] > 0]
            all_files = [f for s in SPLITS for f in by_split.get(s, [])]
            views = sorted({
                m.group(1) for f in all_files if (m := VIEW_PATTERN.match(f))
            })
            writer.writerow(
                [
                    class_name, source_id, n["train"], n["val"], n["test"],
                    sum(n.values()), "|".join(present), len(present),
                    "YES" if len(present) > 1 else "NO",
                    "|".join(views),
                    "|".join(by_split.get("train", [])),
                    "|".join(by_split.get("val", [])),
                    "|".join(by_split.get("test", [])),
                ]
            )

    # ---------------- Kesimpulan ----------------
    emit()
    emit("=" * 78)
    emit("KESIMPULAN")
    emit("=" * 78)
    tv = len(leaks[("train", "val")])
    tt = len(leaks[("train", "test")])
    vt = len(leaks[("val", "test")])
    emit(f"  TRAIN-VAL LEAKAGE  = {tv} source leaves")
    emit(f"  TRAIN-TEST LEAKAGE = {tt} source leaves")
    emit(f"  VAL-TEST LEAKAGE   = {vt} source leaves")
    emit()
    clean = (tv + tt + vt) == 0
    if clean:
        emit("  SOURCE-LEVEL SPLIT CLEAN.")
    else:
        emit("  LEAKAGE TERDETEKSI.")
        emit("  Jangan training. Split perlu dibuat ulang berbasis source leaf/group.")

    emit()
    emit(f"  Laporan CSV : {AUDIT_CSV}")
    emit(f"  Laporan TXT : {OVERLAP_TXT}")
    emit()
    emit("  Dataset tidak diubah sama sekali oleh skrip ini.")

    OVERLAP_TXT.write_text("\n".join(lines) + "\n", encoding="utf-8")
    return 0 if clean else 1


if __name__ == "__main__":
    sys.exit(main())
