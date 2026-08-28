# Training Python

Pipeline ini melatih EfficientNetV2B0 untuk klasifikasi daun tembakau
**16 kelas** (dataset TLA / TPDD Honglin).

Tahapan:

1. Load dataset dari `configs/train_config.yaml`.
2. Transfer learning dengan backbone frozen.
3. Fine-tuning 25 persen layer terakhir backbone.
4. Snapshot training dengan cosine annealing restart.
5. Evaluasi snapshot memakai `macro_f1`.
6. Export best snapshot ke ONNX.
7. Validasi output ONNX terhadap output Keras.

## Menjalankan training

Cara termudah, dari folder `tobacco-leaf-disease-app`:

```powershell
.\train-model.ps1
```

Script itu otomatis membuat `.venv`, install requirements, lalu menjalankan
pipeline. Untuk membuang progress lama dan mulai dari nol:

```powershell
.\train-model.ps1 -Fresh
```

Cara manual:

```powershell
cd D:\cnn_tobacco\cnn_tobacco\tobacco-leaf-disease-app\training-python
& "$env:LOCALAPPDATA\Programs\Python\Python311\python.exe" -m venv .venv
.\.venv\Scripts\python.exe -m pip install -r requirements.txt
.\.venv\Scripts\python.exe src\train_pipeline.py
```

> **Python 3.11 wajib.** TensorFlow 2.15 tidak punya wheel untuk Python 3.12
> ke atas. Install dengan `winget install -e --id Python.Python.3.11 --scope user`.

## Pause dan lanjutkan

Training penuh di CPU makan waktu belasan jam, jadi setiap akhir epoch bobot
model dan posisi training disimpan ke `models/checkpoints/`.

| Aksi | Cara |
|---|---|
| Pause sekarang | `Ctrl+C` (progress epoch berjalan hilang) |
| Pause rapi | Buat file `models\checkpoints\STOP`, training berhenti di akhir epoch |
| Lanjutkan | Jalankan lagi perintah yang sama |
| Mulai dari nol | `.\train-model.ps1 -Fresh` |

Pause rapi lewat PowerShell:

```powershell
New-Item -ItemType File training-python\models\checkpoints\STOP
```

File `STOP` dihapus otomatis setelah dipakai, jadi run berikutnya langsung
lanjut. Setelah resume, momentum optimizer AdamW mulai dari nol lagi —
efeknya kecil dan hanya terasa 1-2 epoch.

Checkpoint terikat ke sidik jari config (kelas, ukuran input, dataset, jumlah
epoch). Kalau `train_config.yaml` diubah, checkpoint lama diabaikan dan
training mulai dari awal.

## Dataset

```text
D:\cnn_tobacco\cnn_tobacco\tobacco_dataset_project\TPDD_Honglin_CLS
```

Layout `train/`, `val/`, `test/` berisi 16 folder kelas
(1295 / 138 / 138 gambar). Ubah path dan daftar kelas di:

```text
configs\train_config.yaml
```

> Urutan `model.classes` di config menentukan index output ONNX, jadi harus
> sama persis dengan `Classes` di `backend-go/internal/disease/disease.go`.

Model 3 kelas yang lama diarsipkan di `models_3class_backup/`.

## Output

```text
models/checkpoints/        checkpoint resume (bobot + posisi training)
models/best/best_model.keras
models/snapshots/          snapshot_1..5
reports/metrics.json       metrik semua snapshot
reports/classification_report.txt
reports/confusion_matrix.png
../backend-go/models/best_model.onnx
```
