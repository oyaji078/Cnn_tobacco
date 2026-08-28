# Frontend SvelteKit

Frontend menyediakan dashboard mobile-first, kamera browser, upload gambar, animasi scan, overlay heatmap indikatif, riwayat prediksi, informasi penyakit, panduan foto, dan halaman admin developer.

## Setup

```powershell
cd D:\cnn_tobacco\cnn_tobacco\tobacco-leaf-disease-app\frontend
npm install
npm run dev
```

Backend saat development dipanggil lewat proxy Vite same-origin:

```text
frontend /api, /health, /storage -> http://127.0.0.1:8080
```

Override hanya jika perlu memanggil backend lain secara langsung:

```powershell
$env:VITE_API_BASE_URL="http://localhost:8080"
```

Halaman:

- `/`
- `/scan`
- `/predict`
- `/history`
- `/diseases`
- `/guide`
- `/admin`

## Catatan Kamera

Halaman `/scan` memakai `navigator.mediaDevices.getUserMedia`. Browser bisa meminta izin kamera. Pada beberapa HP, kamera hanya berjalan di `localhost` atau HTTPS. Jika kamera diblokir, gunakan `/predict` untuk unggah gambar dari galeri.

Halaman `/scan` dibuat sebagai scanner full-screen. Layout ini sengaja memakai `100dvh`, `position: fixed`, dan mematikan scroll halaman selama route aktif supaya kamera, tombol capture, upload galeri, animasi scan, dan result sheet selalu berada dalam satu viewport.

Untuk uji dari HP dengan kamera aktif, gunakan tunnel HTTPS dari project root:

```powershell
cd D:\cnn_tobacco\cnn_tobacco\tobacco-leaf-disease-app
.\run-tunnel.ps1
```

Buka URL `https://*.trycloudflare.com` yang muncul.

Untuk uji dari HP di jaringan lokal tanpa HTTPS:

```powershell
cd D:\cnn_tobacco\cnn_tobacco\tobacco-leaf-disease-app\frontend
npm run dev -- --host 0.0.0.0
```

Buka alamat Vite yang muncul, misalnya:

```text
http://IP-LAPTOP-ANDA:5173
```

## Visualisasi Heatmap

Overlay yang tampil di atas gambar adalah indikasi area yang paling berpengaruh terhadap prediksi model klasifikasi. Ini bukan segmentasi lesi yang presisi.
