import os
import shutil
import hashlib
from pathlib import Path
from roboflow import Roboflow
from PIL import Image
from tqdm import tqdm


API_KEY = os.getenv("ROBOFLOW_API_KEY")

if not API_KEY:
    raise RuntimeError(
        "ROBOFLOW_API_KEY belum diset. Jalankan di PowerShell: "
        "$env:ROBOFLOW_API_KEY='ISI_API_KEY_KAMU'"
    )


ROOT = Path("tobacco_data")
RAW = ROOT / "raw_roboflow"
FINAL_CLASSIFICATION = ROOT / "classification_final"
DETECTION_DIR = ROOT / "object_detection_optional"

ROOT.mkdir(exist_ok=True)
RAW.mkdir(parents=True, exist_ok=True)
FINAL_CLASSIFICATION.mkdir(parents=True, exist_ok=True)
DETECTION_DIR.mkdir(parents=True, exist_ok=True)


# ===============================
# DATASET CLASSIFICATION
# Cocok untuk EfficientNetV2B0
# ===============================
CLASSIFICATION_DATASETS = [
    {
        "alias": "kunyadini_main",
        "workspace": "kunyadini-oqbq0",
        "project": "tobacco-leaf-disease-detection-j3awg",
        "version": 1,
        "format": "folder",
    },
    {
        "alias": "arth_solanki_extra",
        "workspace": "arth-solanki-3mcqv",
        "project": "tobacco-plant-disease-detection",
        "version": 1,
        "format": "folder",
    },
]


# ===============================
# DATASET OBJECT DETECTION
# Opsional, tidak digabung ke klasifikasi
# ===============================
OBJECT_DETECTION_DATASETS = [
    {
        "alias": "daniel_bilibio_detection",
        "workspace": "my-work-pzjth",
        "project": "tobacco-leaf-disease-detection-cibmy",
        "version": 1,
        "format": "yolov8",
    },
]


def safe_download(version, dataset_format, location):
    """
    Roboflow SDK kadang berbeda versi signature.
    Fungsi ini mencoba beberapa cara download.
    """
    try:
        return version.download(
            model_format=dataset_format,
            location=str(location),
            overwrite=True,
        )
    except TypeError:
        try:
            return version.download(
                dataset_format,
                location=str(location),
                overwrite=True,
            )
        except TypeError:
            return version.download(dataset_format, location=str(location))


def normalize_label(label: str):
    """
    Samakan nama kelas supaya dataset gabungan rapi.
    """
    raw = label.strip().lower()
    key = raw.replace("-", " ").replace("_", " ")
    key = " ".join(key.split())

    # Abaikan label yang tidak valid untuk training
    if "unlabeled" in key or "unlabelled" in key:
        return None

    # Healthy / tidak ada penyakit
    if "no cercospora" in key:
        return "healthy"
    if "healthy" in key:
        return "healthy"
    if "sehat" in key:
        return "healthy"

    # Penyakit utama
    if "alternaria" in key:
        return "alternaria_alternata"

    if "cercospora" in key:
        return "cercospora_nicotianae"

    # Fallback kalau ada kelas lain
    return key.replace(" ", "_")


def file_hash(path: Path):
    h = hashlib.sha256()
    with open(path, "rb") as f:
        for chunk in iter(lambda: f.read(1024 * 1024), b""):
            h.update(chunk)
    return h.hexdigest()


def is_valid_image(path: Path):
    try:
        with Image.open(path) as img:
            img.verify()
        return True
    except Exception:
        return False


def find_split_dirs(dataset_root: Path):
    found = []
    for split_name in ["train", "valid", "val", "test"]:
        for p in dataset_root.rglob(split_name):
            if p.is_dir():
                normalized_split = "valid" if split_name == "val" else split_name
                found.append((normalized_split, p))
    return found


def download_classification_datasets():
    print("\n========== DOWNLOAD CLASSIFICATION DATASETS ==========")
    rf = Roboflow(api_key=API_KEY)

    for item in CLASSIFICATION_DATASETS:
        target = RAW / item["alias"]

        print(f"\n[DOWNLOAD] {item['alias']}")
        print(f"Workspace : {item['workspace']}")
        print(f"Project   : {item['project']}")
        print(f"Version   : {item['version']}")
        print(f"Format    : {item['format']}")

        project = rf.workspace(item["workspace"]).project(item["project"])
        version = project.version(item["version"])

        safe_download(version, item["format"], target)

        print(f"[OK] Downloaded to: {target}")


def download_object_detection_datasets():
    print("\n========== DOWNLOAD OBJECT DETECTION DATASETS ==========")
    rf = Roboflow(api_key=API_KEY)

    for item in OBJECT_DETECTION_DATASETS:
        target = DETECTION_DIR / item["alias"]

        print(f"\n[DOWNLOAD OPTIONAL] {item['alias']}")
        print(f"Workspace : {item['workspace']}")
        print(f"Project   : {item['project']}")
        print(f"Version   : {item['version']}")
        print(f"Format    : {item['format']}")

        try:
            project = rf.workspace(item["workspace"]).project(item["project"])
            version = project.version(item["version"])
            safe_download(version, item["format"], target)
            print(f"[OK] Downloaded to: {target}")
        except Exception as e:
            print(f"[WARNING] Object detection dataset gagal didownload: {e}")
            print("[INFO] Dataset ini opsional. Dataset klasifikasi tetap bisa dipakai.")


def merge_classification_datasets():
    print("\n========== MERGE CLASSIFICATION DATASETS ==========")

    for split in ["train", "valid", "test"]:
        for cls in ["healthy", "alternaria_alternata", "cercospora_nicotianae"]:
            (FINAL_CLASSIFICATION / split / cls).mkdir(parents=True, exist_ok=True)

    used_hashes = set()
    copied = 0
    skipped_duplicate = 0
    skipped_unlabeled = 0
    skipped_invalid = 0
    skipped_non_image = 0

    for item in CLASSIFICATION_DATASETS:
        dataset_root = RAW / item["alias"]
        split_dirs = find_split_dirs(dataset_root)

        if not split_dirs:
            print(f"[WARNING] Tidak menemukan train/valid/test di {dataset_root}")
            continue

        for split, split_dir in split_dirs:
            print(f"[INFO] Processing split {split}: {split_dir}")

            for class_dir in split_dir.iterdir():
                if not class_dir.is_dir():
                    continue

                normalized_class = normalize_label(class_dir.name)

                if normalized_class is None:
                    skipped_unlabeled += len(list(class_dir.rglob("*")))
                    continue

                target_class_dir = FINAL_CLASSIFICATION / split / normalized_class
                target_class_dir.mkdir(parents=True, exist_ok=True)

                images = [
                    p for p in class_dir.rglob("*")
                    if p.suffix.lower() in [".jpg", ".jpeg", ".png", ".webp", ".bmp"]
                ]

                for img_path in tqdm(images, desc=f"{item['alias']} {split} {normalized_class}"):
                    if not img_path.is_file():
                        continue

                    if img_path.suffix.lower() not in [".jpg", ".jpeg", ".png", ".webp", ".bmp"]:
                        skipped_non_image += 1
                        continue

                    if not is_valid_image(img_path):
                        skipped_invalid += 1
                        continue

                    h = file_hash(img_path)
                    if h in used_hashes:
                        skipped_duplicate += 1
                        continue

                    used_hashes.add(h)

                    ext = img_path.suffix.lower()
                    output_name = f"{item['alias']}__{h[:16]}{ext}"
                    output_path = target_class_dir / output_name

                    shutil.copy2(img_path, output_path)
                    copied += 1

    print("\n[MERGE DONE]")
    print(f"Copied images       : {copied}")
    print(f"Skipped duplicates  : {skipped_duplicate}")
    print(f"Skipped unlabeled   : {skipped_unlabeled}")
    print(f"Skipped invalid     : {skipped_invalid}")
    print(f"Skipped non-image   : {skipped_non_image}")
    print(f"Final dataset       : {FINAL_CLASSIFICATION}")


def print_summary():
    print("\n========== FINAL DATASET SUMMARY ==========")

    total_all = 0

    for split in ["train", "valid", "test"]:
        split_dir = FINAL_CLASSIFICATION / split

        if not split_dir.exists():
            continue

        print(f"\n{split.upper()}")
        split_total = 0

        for cls_dir in sorted(split_dir.iterdir()):
            if not cls_dir.is_dir():
                continue

            count = len([
                p for p in cls_dir.rglob("*")
                if p.suffix.lower() in [".jpg", ".jpeg", ".png", ".webp", ".bmp"]
            ])

            split_total += count
            print(f"  {cls_dir.name}: {count}")

        total_all += split_total
        print(f"  TOTAL {split}: {split_total}")

    print(f"\nTOTAL ALL IMAGES: {total_all}")

    print("\nFolder siap training:")
    print(FINAL_CLASSIFICATION.resolve())

    print("\nKelas final untuk model EfficientNetV2B0:")
    print("1. healthy")
    print("2. alternaria_alternata")
    print("3. cercospora_nicotianae")


if __name__ == "__main__":
    download_classification_datasets()
    download_object_detection_datasets()
    merge_classification_datasets()
    print_summary()
