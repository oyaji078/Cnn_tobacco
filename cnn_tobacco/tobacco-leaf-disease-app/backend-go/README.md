# Backend Go

Backend menyediakan REST API untuk inference lokal. Backend tidak memakai TensorFlow dan hanya menjalankan model ONNX melalui ONNX Runtime.

## Setup

```powershell
cd D:\cnn_tobacco\cnn_tobacco\tobacco-leaf-disease-app
Copy-Item .env.example .env
```

Siapkan ONNX Runtime CPU DLL:

```powershell
cd D:\cnn_tobacco\cnn_tobacco\tobacco-leaf-disease-app\backend-go
.\scripts\setup_onnxruntime.ps1
```

Jalankan:

```powershell
cd D:\cnn_tobacco\cnn_tobacco\tobacco-leaf-disease-app\backend-go
go mod tidy
go run .\cmd\server
```

## Model

Backend membaca model dari:

```text
models\best_model.onnx
```

File ini dihasilkan oleh pipeline training Python. Jika file belum ada, backend tetap bisa start dengan peringatan, tetapi `POST /api/predict` akan mengembalikan error model belum siap.

## API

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

## Upload

`POST /api/predict` memakai multipart form:

```text
image=<file>
```

Format yang diterima: `jpg`, `jpeg`, `png`, `webp`.

Response prediksi juga menyertakan detail penyakit dan visualisasi:

```json
{
  "status": "success",
  "prediction": "alternaria_alternata",
  "display_name": "Alternaria Alternata",
  "confidence": 0.91,
  "confidence_level": "high",
  "description": "Penyakit bercak daun...",
  "symptoms": "Bercak coklat...",
  "treatment": "Pisahkan daun terinfeksi...",
  "visualization_image_url": "/storage/visualizations/example_overlay.png",
  "visualization_note": "Overlay ini adalah indikasi area yang paling berpengaruh terhadap prediksi model klasifikasi, bukan segmentasi lesi presisi."
}
```

## Visualisasi Area

Model utama adalah classification model. Backend membuat heatmap indikatif berbasis warna dan kontras area daun sebagai solusi v1 yang praktis. Inference utama tetap memakai Go + ONNX Runtime; visualisasi ini bukan Grad-CAM presisi dari segmentation model dan bukan diagnosis lokasi lesi yang pasti.
