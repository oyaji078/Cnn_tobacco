"""Bangun ulang Dataset_citra1 menjadi split yang seimbang dan bersih.

Script ini TIDAK mengubah dataset sumber. Semua hasil ditulis ke folder output
baru, sehingga setiap keputusan di bawah bisa dibatalkan dengan menghapus
folder output saja.

Masalah yang ditangani, berurutan:

1.  Gambar tambahan seluruhnya masuk ke ``val`` dan ``test``, sedangkan
    ``train`` tidak bertambah. Split dibangun ulang dari nol.

2.  Satu daun difoto lebih dari sekali (TV3 dan TV6 adalah dua tampilan daun
    yang sama) dan satu gambar Roboflow disimpan sebagai puluhan file hasil
    augmentasi. Semua file yang berasal dari objek fisik yang sama digabung
    menjadi satu *unit* dan tidak pernah dipecah antar split.

3.  Augmentasi yang tersimpan sebagai file dibuang; augmentasi dilakukan
    saat training, bukan diawetkan di disk.

4.  Gambar yang labelnya bertentangan (file yang sama ada di dua kelas)
    dikarantina, tidak ditebak.

5.  Gambar lama sudah dinormalisasi Shades-of-Gray colour constancy di disk,
    gambar baru belum. Normalisasi diterapkan ke SEMUA gambar output supaya
    satu distribusi warna. Gambar yang sudah normal menghasilkan gain ~1,0
    sehingga tidak rusak diproses ulang.

Pemakaian::

    python src/rebalance_dataset.py                 # tulis dataset baru
    python src/rebalance_dataset.py --dry-run       # laporan saja, tanpa menulis
"""

from __future__ import annotations

import argparse
import collections
import csv
import hashlib
import random
import re
import shutil
import sys
from pathlib import Path

import numpy as np
from PIL import Image

CLASSES = ["brown_spot", "cmv", "frog_eye", "healthy", "tmv", "wildfire"]
SPLITS = ("train", "val", "test")
IMAGE_SUFFIXES = {".jpg", ".jpeg", ".png", ".webp", ".bmp"}

DEFAULT_SOURCE = Path(r"D:\cnn_tobacco\cnn_tobacco\tobacco_dataset_project\Dataset_citra1")
DEFAULT_OUTPUT = Path(r"D:\cnn_tobacco\cnn_tobacco\tobacco_dataset_project\Dataset_citra1_balanced")

# Jumlah unit per kelas untuk val dan test. Dibuat sama rata supaya confusion
# matrix dan macro F1 tidak dibobot diam-diam oleh kelas yang kebetulan punya
# lebih banyak foto. Sisanya masuk train.
VAL_UNITS_PER_CLASS = 15
TEST_UNITS_PER_CLASS = 20

# Ambang jarak Hamming dHash untuk menyatakan dua file "gambar yang sama".
# TV3 dan TV6 dari daun yang sama berjarak minimal 15, jadi ambang 6 tidak
# akan salah menggabungkan dua tampilan yang sah menjadi satu file.
NEAR_DUPLICATE_DISTANCE = 6

SHADES_OF_GRAY_POWER = 6.0  # sama dengan backend-go/internal/preprocessing
RANDOM_SEED = 42


# --------------------------------------------------------------------------
# pembacaan dataset
# --------------------------------------------------------------------------


def detect_source(filename: str) -> str:
    """Kelompok asal gambar. Dipakai agar tiap split mewakili semua sumber."""
    if re.match(r"^TV3_", filename):
        return "TV3"
    if re.match(r"^TV6_", filename):
        return "TV6"
    if ".rf." in filename:
        return "roboflow"
    if filename.startswith("Lepak_dataset"):
        return "lepak"
    if re.match(r"^IMG_2026", filename):
        return "kamera_hp"
    return "lain"


def difference_hash(image: Image.Image) -> int:
    grayscale = np.asarray(image.convert("L").resize((9, 8), Image.LANCZOS), dtype=np.int16)
    bits = (grayscale[:, 1:] > grayscale[:, :-1]).flatten()
    value = 0
    for bit in bits:
        value = (value << 1) | int(bit)
    return value


def hamming(left: int, right: int) -> int:
    return bin(left ^ right).count("1")


def scan_dataset(root: Path) -> list[dict]:
    records: list[dict] = []
    for split in SPLITS:
        for class_name in CLASSES:
            directory = root / split / class_name
            if not directory.exists():
                continue
            for path in sorted(directory.iterdir()):
                if path.suffix.lower() not in IMAGE_SUFFIXES:
                    continue
                with Image.open(path) as handle:
                    handle.load()
                    records.append(
                        {
                            "path": path,
                            "filename": path.name,
                            "split": split,
                            "class": class_name,
                            "source": detect_source(path.name),
                            "md5": hashlib.md5(path.read_bytes()).hexdigest(),
                            "dhash": difference_hash(handle),
                            "pixels": handle.width * handle.height,
                        }
                    )
    return records


# --------------------------------------------------------------------------
# pengelompokan unit
# --------------------------------------------------------------------------


class UnionFind:
    def __init__(self, size: int) -> None:
        self._parent = list(range(size))

    def find(self, item: int) -> int:
        while self._parent[item] != item:
            self._parent[item] = self._parent[self._parent[item]]
            item = self._parent[item]
        return item

    def union(self, left: int, right: int) -> None:
        left, right = self.find(left), self.find(right)
        if left != right:
            self._parent[right] = left


def group_units(records: list[dict]) -> list[list[dict]]:
    """Gabungkan file yang berasal dari objek fisik yang sama.

    Tiga aturan penggabungan, dari yang paling dapat dipercaya:

    * ``TVn_x_IMG_1234`` -> id daun ``IMG_1234``. TV3 dan TV6 adalah dua
      tampilan daun yang sama, terbukti dari jarak dHash-nya yang besar
      (minimal 15) padahal id daunnya identik.
    * ``nama_jpg.rf.<hash>`` -> nama dasar sebelum ``.rf.``. Roboflow menyimpan
      tiap augmentasi sebagai file terpisah dari satu gambar asli.
    * md5 identik, atau dHash berjarak <= NEAR_DUPLICATE_DISTANCE.
    """
    union = UnionFind(len(records))
    buckets: dict[str, list[int]] = collections.defaultdict(list)

    for index, record in enumerate(records):
        leaf = re.match(r"^TV\d+_\d+_(IMG.*?)\.[^.]+$", record["filename"], re.IGNORECASE)
        if leaf:
            buckets["leaf:" + leaf.group(1)].append(index)
        elif ".rf." in record["filename"]:
            base = re.sub(r"_jpg$", "", record["filename"].split(".rf.")[0])
            buckets["roboflow:" + base].append(index)
        buckets["md5:" + record["md5"]].append(index)

    for member_indexes in buckets.values():
        for other in member_indexes[1:]:
            union.union(member_indexes[0], other)

    for i in range(len(records)):
        for j in range(i + 1, len(records)):
            if hamming(records[i]["dhash"], records[j]["dhash"]) <= NEAR_DUPLICATE_DISTANCE:
                union.union(i, j)

    grouped: dict[int, list[dict]] = collections.defaultdict(list)
    for index, record in enumerate(records):
        grouped[union.find(index)].append(record)
    return list(grouped.values())


def select_files(unit: list[dict]) -> list[dict]:
    """Pilih file yang layak disimpan dari satu unit.

    Tampilan yang benar-benar berbeda dari daun yang sama (TV3 vs TV6)
    dipertahankan keduanya karena membawa informasi baru. Salinan identik dan
    augmentasi buatan dibuang: augmentasi dikerjakan saat training.
    """
    kept: list[dict] = []
    roboflow_bases: set[str] = set()

    # Resolusi terbesar lebih dulu supaya versi terbaik yang bertahan.
    for record in sorted(unit, key=lambda item: (-item["pixels"], item["filename"])):
        if ".rf." in record["filename"]:
            base = re.sub(r"_jpg$", "", record["filename"].split(".rf.")[0])
            if base in roboflow_bases:
                continue
            roboflow_bases.add(base)
        if any(other["md5"] == record["md5"] for other in kept):
            continue
        if any(hamming(other["dhash"], record["dhash"]) <= NEAR_DUPLICATE_DISTANCE for other in kept):
            continue
        kept.append(record)
    return kept


# --------------------------------------------------------------------------
# pembagian split
# --------------------------------------------------------------------------


def allocate_by_source(units: list[list[dict]], wanted: int, rng: random.Random) -> list[int]:
    """Ambil ``wanted`` unit, proporsional terhadap komposisi sumbernya.

    Kalau val dan test diisi acak begitu saja, satu sumber bisa mendominasi dan
    metriknya berhenti mewakili kondisi nyata. Metode sisa terbesar dipakai
    supaya pembulatan tidak selalu menguntungkan sumber yang sama.
    """
    by_source: dict[str, list[int]] = collections.defaultdict(list)
    for index, unit in enumerate(units):
        by_source[unit[0]["source"]].append(index)

    total = len(units)
    exact = {source: len(members) * wanted / total for source, members in by_source.items()}
    quota = {source: int(value) for source, value in exact.items()}

    remaining = wanted - sum(quota.values())
    for source, _ in sorted(exact.items(), key=lambda item: (-(item[1] - int(item[1])), item[0])):
        if remaining <= 0:
            break
        if quota[source] < len(by_source[source]):
            quota[source] += 1
            remaining -= 1

    chosen: list[int] = []
    for source in sorted(by_source):
        members = by_source[source][:]
        rng.shuffle(members)
        chosen.extend(members[: quota[source]])

    # Kalau kuota belum penuh karena sumber kecil kehabisan anggota, sisanya
    # diambil dari unit mana pun yang belum terpilih.
    if len(chosen) < wanted:
        leftover = [i for i in range(total) if i not in set(chosen)]
        rng.shuffle(leftover)
        chosen.extend(leftover[: wanted - len(chosen)])
    return chosen


def split_units(units_by_class: dict[str, list[list[dict]]], rng: random.Random) -> dict:
    assignment: dict[str, list[tuple[str, list[dict]]]] = {split: [] for split in SPLITS}
    for class_name in CLASSES:
        units = units_by_class[class_name]
        if len(units) < VAL_UNITS_PER_CLASS + TEST_UNITS_PER_CLASS + 1:
            raise ValueError(
                f"Kelas '{class_name}' hanya punya {len(units)} unit, tidak cukup untuk "
                f"val {VAL_UNITS_PER_CLASS} + test {TEST_UNITS_PER_CLASS} + sisa train."
            )

        order = list(range(len(units)))
        rng.shuffle(order)
        shuffled = [units[i] for i in order]

        test_index = set(allocate_by_source(shuffled, TEST_UNITS_PER_CLASS, rng))
        rest = [unit for i, unit in enumerate(shuffled) if i not in test_index]
        val_index = set(allocate_by_source(rest, VAL_UNITS_PER_CLASS, rng))

        for i, unit in enumerate(shuffled):
            if i in test_index:
                assignment["test"].append((class_name, unit))
        for i, unit in enumerate(rest):
            target = "val" if i in val_index else "train"
            assignment[target].append((class_name, unit))
    return assignment


# --------------------------------------------------------------------------
# normalisasi warna
# --------------------------------------------------------------------------


def shades_of_gray_gain(array: np.ndarray) -> np.ndarray:
    """Gain per kanal, identik dengan estimateShadesOfGrayGain di backend Go."""
    flat = array.reshape(-1, 3).astype(np.float64)
    illuminant = np.power(np.power(flat, SHADES_OF_GRAY_POWER).mean(axis=0), 1.0 / SHADES_OF_GRAY_POWER)
    norm = float(np.sqrt((illuminant**2).sum()))
    if norm == 0:
        return np.ones(3)
    normalized = illuminant / norm
    return np.where(normalized > 0, 1.0 / (normalized * np.sqrt(3.0)), 1.0)


def write_normalized(source: Path, destination: Path) -> np.ndarray:
    with Image.open(source) as handle:
        array = np.asarray(handle.convert("RGB"), dtype=np.float64)
    gain = shades_of_gray_gain(array)
    corrected = np.clip(array * gain, 0, 255).astype(np.uint8)
    destination.parent.mkdir(parents=True, exist_ok=True)
    Image.fromarray(corrected).save(destination, quality=95, subsampling=0)
    return gain


# --------------------------------------------------------------------------
# laporan
# --------------------------------------------------------------------------


def build_report(
    records: list[dict],
    units: list[list[dict]],
    conflicts: list[list[dict]],
    assignment: dict,
    dropped: list[dict],
    gains: list[np.ndarray],
) -> str:
    lines: list[str] = []
    add = lines.append

    add("=" * 78)
    add("LAPORAN PENYEIMBANGAN DATASET")
    add("=" * 78)
    add("")
    add(f"File dibaca dari sumber       : {len(records)}")
    add(f"Unit independen ditemukan     : {len(units)}")
    add(f"Unit dikarantina konflik label: {len(conflicts)}")
    add(f"File dibuang (salinan/augment): {len(dropped)}")
    written = sum(len(unit) for pairs in assignment.values() for _, unit in pairs)
    add(f"File ditulis ke dataset baru  : {written}")
    add("")

    add("-" * 78)
    add("1. UNIT PER KELAS PER SPLIT (1 unit = 1 daun / 1 gambar asli)")
    add("-" * 78)
    add("%-12s %8s %8s %8s %8s" % ("kelas", "train", "val", "test", "total"))
    for class_name in CLASSES:
        counts = {
            split: sum(1 for name, _ in assignment[split] if name == class_name) for split in SPLITS
        }
        add(
            "%-12s %8d %8d %8d %8d"
            % (class_name, counts["train"], counts["val"], counts["test"], sum(counts.values()))
        )
    add("")
    add("val dan test dibuat sama rata per kelas, sehingga macro F1 dan confusion")
    add("matrix tidak dibobot diam-diam oleh kelas yang kebetulan punya lebih")
    add("banyak foto.")
    add("")

    add("-" * 78)
    add("2. FILE PER KELAS PER SPLIT")
    add("-" * 78)
    add("%-12s %8s %8s %8s %8s" % ("kelas", "train", "val", "test", "total"))
    train_files: dict[str, int] = {}
    for class_name in CLASSES:
        counts = {
            split: sum(len(unit) for name, unit in assignment[split] if name == class_name)
            for split in SPLITS
        }
        train_files[class_name] = counts["train"]
        add(
            "%-12s %8d %8d %8d %8d"
            % (class_name, counts["train"], counts["val"], counts["test"], sum(counts.values()))
        )
    add("")

    add("-" * 78)
    add("3. CLASS WEIGHT UNTUK TRAIN")
    add("-" * 78)
    add("Data train sengaja TIDAK dipangkas agar tidak ada gambar sah yang dibuang.")
    add("Ketimpangan yang tersisa ditangani lewat class weight, bukan penghapusan.")
    add("")
    total_train = sum(train_files.values())
    add("%-12s %8s %10s   %s" % ("kelas", "file", "bobot", "index"))
    for index, class_name in enumerate(CLASSES):
        weight = total_train / (len(CLASSES) * train_files[class_name]) if train_files[class_name] else 0.0
        add("%-12s %8d %10.4f   %d" % (class_name, train_files[class_name], weight, index))
    add("")
    weights = {
        index: round(total_train / (len(CLASSES) * train_files[name]), 4) if train_files[name] else 0.0
        for index, name in enumerate(CLASSES)
    }
    add("Nilai siap pakai untuk Keras (class_weight=...):")
    add("  " + repr(weights))
    add("")

    add("-" * 78)
    add("4. SEBARAN SUMBER PER SPLIT")
    add("-" * 78)
    def unit_source(unit: list[dict]) -> str:
        found = {record["source"] for record in unit}
        return "TV3+TV6" if {"TV3", "TV6"} & found else sorted(found)[0]

    sources = sorted({unit_source(unit) for pairs in assignment.values() for _, unit in pairs})
    add("%-12s " % "split" + " ".join("%10s" % s for s in sources))
    for split in SPLITS:
        counter = collections.Counter(unit_source(unit) for _, unit in assignment[split])
        add("%-12s " % split + " ".join("%10d" % counter[s] for s in sources))
    add("")
    add("Tiap split dibuat mewakili semua sumber secara proporsional. Kalau test")
    add("hanya diisi satu sumber, angkanya berhenti mewakili kondisi lapangan.")
    add("")

    add("-" * 78)
    add("5. NORMALISASI WARNA SHADES-OF-GRAY")
    add("-" * 78)
    add("Semua gambar output dinormalisasi dengan parameter yang sama persis")
    add("dengan backend-go/internal/preprocessing (Minkowski p=6).")
    add("")
    if gains:
        deviation = np.abs(np.array(gains) - 1.0).max(axis=1)
        add(f"  gain ~1,0 (sudah normal sebelumnya, simpangan < 0,05) : {int((deviation < 0.05).sum())} file")
        add(f"  gain dikoreksi nyata (simpangan >= 0,05)              : {int((deviation >= 0.05).sum())} file")
    else:
        add("  (tidak diukur: mode --dry-run tidak membaca ulang piksel)")
    add("")

    if conflicts:
        add("-" * 78)
        add("6. DIKARANTINA: LABEL BERTENTANGAN")
        add("-" * 78)
        add("Gambar yang sama muncul di lebih dari satu kelas. Labelnya tidak")
        add("ditebak. File disalin ke _review/label_conflict/ dan TIDAK dipakai")
        add("training sampai Anda menentukan kelas yang benar.")
        add("")
        for unit in conflicts:
            for record in unit:
                add(f"  {record['split']}/{record['class']}/{record['filename']}")
            add("  " + "-" * 40)
        add("")

    add("=" * 78)
    return "\n".join(lines)


# --------------------------------------------------------------------------


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--source", type=Path, default=DEFAULT_SOURCE)
    parser.add_argument("--output", type=Path, default=DEFAULT_OUTPUT)
    parser.add_argument("--dry-run", action="store_true", help="hitung dan laporkan tanpa menulis file")
    args = parser.parse_args()

    if not args.source.exists():
        print(f"Dataset sumber tidak ditemukan: {args.source}", file=sys.stderr)
        return 1

    print(f"Membaca {args.source} ...")
    records = scan_dataset(args.source)
    print(f"  {len(records)} file terbaca")

    print("Mengelompokkan file per objek fisik ...")
    units = group_units(records)
    print(f"  {len(units)} unit independen")

    conflicts = [unit for unit in units if len({r["class"] for r in unit}) > 1]
    clean = [unit for unit in units if len({r["class"] for r in unit}) == 1]

    units_by_class: dict[str, list[list[dict]]] = {name: [] for name in CLASSES}
    dropped: list[dict] = []
    for unit in clean:
        kept = select_files(unit)
        dropped.extend(record for record in unit if record not in kept)
        units_by_class[kept[0]["class"]].append(kept)

    print("Membagi ulang split per unit ...")
    rng = random.Random(RANDOM_SEED)
    assignment = split_units(units_by_class, rng)

    gains: list[np.ndarray] = []
    if args.dry_run:
        print("Mode --dry-run: tidak ada file yang ditulis.")
    else:
        if args.output.exists():
            print(f"Menghapus output lama {args.output} ...")
            shutil.rmtree(args.output)
        total = sum(len(unit) for pairs in assignment.values() for _, unit in pairs)
        done = 0
        for split in SPLITS:
            for class_name, unit in assignment[split]:
                for record in unit:
                    destination = args.output / split / class_name / record["filename"]
                    gains.append(write_normalized(record["path"], destination))
                    done += 1
                    if done % 100 == 0:
                        print(f"  {done}/{total} file ditulis")
        for class_name in CLASSES:
            for split in SPLITS:
                (args.output / split / class_name).mkdir(parents=True, exist_ok=True)
        for unit in conflicts:
            for record in unit:
                name = f"{record['class']}__{record['filename']}"
                write_normalized(record["path"], args.output / "_review" / "label_conflict" / name)
        print(f"  {done}/{total} file ditulis")

    report = build_report(records, units, conflicts, assignment, dropped, gains)
    print()
    print(report)

    if not args.dry_run:
        (args.output / "REPORT.txt").write_text(report, encoding="utf-8")

        manifest = args.output / "manifest.csv"
        with manifest.open("w", newline="", encoding="utf-8") as handle:
            writer = csv.writer(handle)
            writer.writerow(["split_baru", "kelas", "nama_file", "split_lama", "sumber", "unit_id"])
            unit_id = 0
            for split in SPLITS:
                for class_name, unit in assignment[split]:
                    unit_id += 1
                    for record in unit:
                        writer.writerow(
                            [split, class_name, record["filename"], record["split"], record["source"], unit_id]
                        )
            for record in dropped:
                writer.writerow(
                    ["DIBUANG", record["class"], record["filename"], record["split"], record["source"], ""]
                )
            for unit in conflicts:
                for record in unit:
                    writer.writerow(
                        ["_review", record["class"], record["filename"], record["split"], record["source"], ""]
                    )
        print(f"Laporan  : {args.output / 'REPORT.txt'}")
        print(f"Manifest : {manifest}")

    return 0


if __name__ == "__main__":
    raise SystemExit(main())
