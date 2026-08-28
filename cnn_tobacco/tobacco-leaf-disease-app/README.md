# Tobacco Leaf Disease App

Aplikasi lokal untuk deteksi penyakit daun tembakau berbasis image classification. Training dilakukan dengan Python dan TensorFlow/Keras, sedangkan inference produksi memakai backend Go dengan ONNX Runtime tanpa TensorFlow.

## Arsitektur

Alur inference:

```text
Frontend SvelteKit
-> Golang REST API
-> validasi upload
-> preprocessing RGB 224x224
-> ONNX Runtime
-> EfficientNetV2B0 ONNX
-> SQLite
-> hasil prediksi di frontend
```

Alur training:

```text
Dataset classification_final
-> transfer learning EfficientNetV2B0
-> fine-tuning
-> snapshot training
-> evaluasi macro_f1
-> export best_model.onnx
-> backend-go/models/best_model.onnx
```

## Stack

- Training: Python, TensorFlow/Keras, EfficientNetV2B0, tf2onnx, ONNX Runtime Python.
- Backend: Go, chi, SQLite, `github.com/yalue/onnxruntime_go`.
- Frontend: SvelteKit, fetch API, lucide-svelte.
- Database default: SQLite. Desain tabel disiapkan agar mudah dipindahkan ke PostgreSQL.

## Setup Cepat

Untuk setup project pertama kali di Windows:

```powershell
cd D:\cnn_tobacco\cnn_tobacco\tobacco-leaf-disease-app
Set-ExecutionPolicy -Scope Process -ExecutionPolicy Bypass
.\setup-project.ps1
```

Tambahkan `-IncludeTraining` jika ingin membuat `.venv` dan menginstall dependency training Python. Tambahkan `-InstallSystemDependencies` jika ingin script mencoba memasang Node.js, Go, Python, dan MSYS2/GCC lewat `winget`.

## Struktur Folder

```text
tobacco-leaf-disease-app/
â”œâ”€â”€ frontend/
â”œâ”€â”€ backend-go/
â”œâ”€â”€ training-python/
â”œâ”€â”€ data/
â”œâ”€â”€ docker-compose.yml
â”œâ”€â”€ README.md
â””â”€â”€ .env.example
```

Dataset default:

```text
D:\cnn_tobacco\cnn_tobacco\tobacco_dataset_project\TPDD_Honglin_CLS
```

Kelas model v1:

- `alternaria_alternata`
- `cercospora_nicotianae`
- `healthy`

## Training Model

Konfigurasi training ada di:

```text
training-python\configs\train_config.yaml
```

Perintah PowerShell:

```powershell
cd D:\cnn_tobacco\cnn_tobacco\tobacco-leaf-disease-app\training-python
python -m venv .venv
.\.venv\Scripts\Activate.ps1
pip install -r requirements.txt
python src\train_pipeline.py
```

Output utama:

- `training-python\models\snapshots\snapshot_1.keras` sampai `snapshot_5.keras`
- `training-python\models\best\best_model.keras`
- `training-python\models\best\best_model.onnx`
- `backend-go\models\best_model.onnx`
- `training-python\reports\metrics.json`
- `training-python\reports\classification_report.txt`
- `training-python\reports\confusion_matrix.png`

## Fitur Scanner Mobile

Aplikasi sekarang mendukung pengalaman mobile-first:

- `Buka Kamera` melalui halaman `/scan`.
- `Unggah Gambar` melalui halaman `/predict`.
- Preview gambar sebelum analisis.
- Animasi garis scan saat backend memproses gambar.
- Overlay heatmap di atas gambar hasil.
- Bottom sheet hasil berisi nama penyakit, confidence, deskripsi, gejala, dan penanganan.

Catatan visualisasi: overlay adalah `indikasi area yang paling berpengaruh terhadap prediksi model klasifikasi`, bukan segmentasi lesi yang presisi. Model utama tetap EfficientNetV2B0 classification ONNX.

## Backend

Salin konfigurasi:

```powershell
cd D:\cnn_tobacco\cnn_tobacco\tobacco-leaf-disease-app
Copy-Item .env.example .env
```

Siapkan ONNX Runtime CPU DLL:

```powershell
cd D:\cnn_tobacco\cnn_tobacco\tobacco-leaf-disease-app\backend-go
.\scripts\setup_onnxruntime.ps1
```

Jalankan backend:

```powershell
cd D:\cnn_tobacco\cnn_tobacco\tobacco-leaf-disease-app\backend-go
go mod tidy
go run .\cmd\server
```

Endpoint:

- `GET /health`
- `GET /api/model-info`
- `GET /api/diseases`
- `POST /api/predict`
- `GET /api/history`
- `POST /api/feedback`
- `GET /api/admin/stats`
- `GET /api/admin/training-runs`
- `GET /api/admin/model-versions`
- `GET /storage/visualizations/<file>.png`

`POST /api/predict` menerima multipart form field `image` dengan format `jpg`, `jpeg`, `png`, atau `webp`.

Response prediksi menyertakan:

- `prediction`
- `display_name`
- `confidence`
- `confidence_level`
- `description`
- `symptoms`
- `treatment`
- `recommendation`
- `visualization_image_url`
- `visualization_note`

## Frontend

```powershell
cd D:\cnn_tobacco\cnn_tobacco\tobacco-leaf-disease-app\frontend
npm install
npm run dev
```

Saat development, frontend memakai proxy Vite same-origin ke backend lokal `http://127.0.0.1:8080`. Ini membuat URL tunnel HTTPS tetap bisa memanggil API backend tanpa mixed-content.

Jika perlu memanggil backend lain secara langsung, set:

```powershell
$env:VITE_API_BASE_URL="http://localhost:8080"
```

Halaman frontend:

- `/` dashboard
- `/scan` kamera mobile
- `/predict` upload dan prediksi
- `/history` riwayat prediksi
- `/diseases` informasi penyakit
- `/guide` panduan foto
- `/admin` status developer

## Uji dari HP di Jaringan Lokal

Untuk akses kamera dari HP, jalankan tunnel HTTPS:

```powershell
cd D:\cnn_tobacco\cnn_tobacco\tobacco-leaf-disease-app
Set-ExecutionPolicy -Scope Process -ExecutionPolicy Bypass
.\run-tunnel.ps1
```

Buka URL `https://*.trycloudflare.com` yang muncul di terminal.

Untuk uji jaringan lokal tanpa HTTPS:

1. Jalankan backend dan frontend di laptop.
2. Pastikan HP dan laptop memakai Wi-Fi yang sama.
3. Cari IP laptop:

```powershell
ipconfig
```

4. Jalankan frontend dengan host terbuka jika perlu:

```powershell
cd D:\cnn_tobacco\cnn_tobacco\tobacco-leaf-disease-app\frontend
npm run dev -- --host 0.0.0.0
```

5. Dari HP buka:

```text
http://IP_LAPTOP:5173
```

Catatan kamera: beberapa browser hanya mengizinkan kamera pada `localhost` atau HTTPS. Jika kamera tidak bisa dibuka dari IP lokal, gunakan `.\run-tunnel.ps1` atau tombol `Unggah Gambar`.

## Database

Migrasi SQLite ada di:

```text
backend-go\migrations\001_init.sql
```

Tabel:

- `users`
- `disease_classes`
- `prediction_history`
- `feedback`
- `model_versions`
- `training_runs`

SQLite adalah default lokal. `docker-compose.yml` menyediakan PostgreSQL untuk tahap migrasi berikutnya.

## Keterbatasan Model

- Model v1 hanya mengenali 3 kelas: `alternaria_alternata`, `cercospora_nicotianae`, dan `healthy`.
- Model belum mengenali penyakit tembakau lain.
- Hasil low confidence berarti pengguna perlu mengambil ulang foto.
- Overlay heatmap adalah indikasi visual, bukan lokasi penyakit yang pasti.
- Akurasi produksi membutuhkan lebih banyak foto lapangan nyata.
- Model perlu divalidasi dengan gambar tembakau dari kondisi kebun sebenarnya.

## Rencana Pengembangan

- Menambah dataset lapangan dan validasi ahli.
- Menambahkan autentikasi untuk halaman admin.
- Menambahkan model YOLO object detection sebagai alur terpisah untuk lokalisasi presisi.
- Migrasi SQLite ke PostgreSQL.
- Menyimpan metadata training run otomatis dari pipeline Python.
- Menambahkan monitoring drift dan review feedback.

## Catatan Environment

Saat proyek dibuat, Python dan Node tersedia. Perintah `go version` belum terdeteksi di `PATH`, sehingga Go perlu diinstal sebelum backend bisa dijalankan.
