# Bahan Sidang — Deteksi Penyakit Daun Tembakau

Disusun otomatis 25 August 2026, 14:56 oleh
`training-python/src/siapkan_folder_sidang.py`.
Seluruh angka di bawah dibaca langsung dari berkas hasil, bukan diketik ulang.

## Angka utama

| | Per gambar | Per daun |
|---|---|---|
| Accuracy | 0.9213 (164/178) | 0.9333 (112/120) |
| Macro F1 | 0.9234 | 0.9319 |
| Macro Precision | — | 0.9337 |
| Macro Recall | — | 0.9333 |

Evaluasi per daun menggabungkan beberapa foto dari daun yang sama menjadi satu
penilaian, karena dua tampilan daun yang sama bukan dua sampel independen.

## Hasil per kelas (per gambar)

| Kelas | Precision | Recall | F1 | Jumlah |
|---|---|---|---|---|
| brown_spot | 0.9062 | 1.0000 | 0.9508 | 29 |
| cmv | 0.9630 | 0.8125 | 0.8814 | 32 |
| frog_eye | 0.9032 | 0.9655 | 0.9333 | 29 |
| healthy | 1.0000 | 1.0000 | 1.0000 | 27 |
| tmv | 0.9000 | 0.9643 | 0.9310 | 28 |
| wildfire | 0.8710 | 0.8182 | 0.8438 | 33 |

## Yang paling mungkin ditanya penguji

**"Apakah ada penyakit yang terbaca sehat?"**
Tidak ada. Precision dan recall kelas `healthy` sama-sama 1,0000 di kedua level
evaluasi. Dari 14 prediksi salah, tidak
satu pun berakhir di kelas `healthy`. Bukti per gambar ada di
`4_ANALISIS_ERROR/daftar_gambar_salah.csv`.

**"Bagaimana memastikan data uji tidak bocor ke data latih?"**
Pembagian dilakukan per unit, bukan per file. Satu unit berarti satu daun atau
satu gambar asli; semua tampilan dan augmentasinya selalu berada di split yang
sama. Pengelompokan memakai id daun, nama dasar augmentasi, md5, dan perceptual
hash sekaligus. Hasilnya nol kebocoran, terverifikasi ulang secara independen.
Rinciannya di `3_DATASET/laporan_penyeimbangan_dataset.txt`.

**"Kenapa jumlah gambar tiap kelas tidak sama persis?"**
Yang disamakan adalah jumlah DAUN pada data validasi dan uji — 15 dan 20 unit
per kelas. Jumlah file tetap berbeda karena sebagian daun difoto dua kali.
Menyamakan jumlah file justru akan memecah daun yang sama ke split berbeda.

**"Data latih tidak diseimbangkan?"**
Tidak dipangkas, karena membuang citra sah dari dataset sekecil ini lebih
merugikan daripada ketimpangannya. Ketimpangan ditangani lewat class weight
yang dihitung otomatis dari isi folder.

**"Apakah model di aplikasi sama dengan yang dievaluasi?"**
Sama. Model terpilih `snapshot_2.keras` (snapshot) diekspor ke ONNX
dan diverifikasi terhadap versi Keras-nya: selisih maksimum 6.18e-07, kecocokan kelas 100%.
File ONNX yang dipakai backend ada di `6_MODEL/best_model.onnx`.

## Isi folder

| Folder | Isi |
|---|---|
| `1_HASIL_MODEL` | classification report dan confusion matrix, per gambar dan per daun |
| `2_GRAFIK_TRAINING` | kurva akurasi dan loss untuk ketiga tahap training |
| `3_DATASET` | laporan penyeimbangan dan manifest lengkap tiap berkas |
| `4_ANALISIS_ERROR` | seluruh gambar yang salah diprediksi, beserta confidence-nya |
| `5_DIAGRAM_SISTEM` | activity diagram alur sistem |
| `6_MODEL` | file ONNX yang dipakai backend dan konfigurasi training |

## Sumber asli

Folder ini berisi SALINAN. Berkas aslinya ada di:

- `tobacco-leaf-disease-app/training-python/reports/`
- `D:\cnn_tobacco\cnn_tobacco\tobacco_dataset_project\Dataset_citra1_balanced`

Untuk menyusun ulang setelah model berubah:

```powershell
cd D:\cnn_tobacco\cnn_tobacco\tobacco-leaf-disease-app\training-python
.venv\Scripts\python.exe src\siapkan_folder_sidang.py
```
