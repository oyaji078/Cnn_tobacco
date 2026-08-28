# Cara Menjalankan Aplikasi di Windows

Dokumen ini menjelaskan cara menjalankan aplikasi lokal tanpa retraining setiap kali laptop dinyalakan.

## Setup Pertama Kali

Jalankan ini sekali setelah project dipindahkan ke laptop/PC baru:

```powershell
cd D:\cnn_tobacco\cnn_tobacco\tobacco-leaf-disease-app
Set-ExecutionPolicy -Scope Process -ExecutionPolicy Bypass
.\setup-project.ps1
```

Script ini menyiapkan `.env`, folder runtime/storage, ONNX Runtime DLL, dependency Go backend, dan dependency npm frontend.

Jika ingin sekaligus menyiapkan environment training Python:

```powershell
.\setup-project.ps1 -IncludeTraining
```

Jika Node.js, Go, Python, atau MSYS2/GCC belum terinstall dan ingin script mencoba install lewat `winget`:

```powershell
.\setup-project.ps1 -InstallSystemDependencies -IncludeTraining
```

Untuk menyiapkan binary tunnel Cloudflare dari awal:

```powershell
.\setup-project.ps1 -IncludeTunnelTool
```

Untuk hanya mengecek apa yang akan dilakukan tanpa mengubah file:

```powershell
.\setup-project.ps1 -CheckOnly -IncludeTraining -IncludeTunnelTool
```

## Menjalankan Aplikasi Normal

Jalankan dari project root:

```powershell
cd D:\cnn_tobacco\cnn_tobacco\tobacco-leaf-disease-app
Set-ExecutionPolicy -Scope Process -ExecutionPolicy Bypass
.\run-app.ps1
```

Script ini akan membuka window backend dan frontend secara terpisah.

URL aplikasi:

```text
http://localhost:5173
```

Halaman utama untuk kamera:

```text
http://localhost:5173/scan
```

URL backend:

```text
http://127.0.0.1:8080
```

## Menjalankan dengan Tunnel HTTPS

Gunakan ini jika ingin membuka aplikasi dari HP atau jaringan luar dengan kamera aktif:

```powershell
cd D:\cnn_tobacco\cnn_tobacco\tobacco-leaf-disease-app
Set-ExecutionPolicy -Scope Process -ExecutionPolicy Bypass
.\run-tunnel.ps1
```

Alternatif:

```powershell
.\run-app.ps1 -Tunnel
```

Script akan menjalankan backend, frontend, lalu tunnel HTTPS Cloudflare. Jika `cloudflared` belum ada, script akan mengunduhnya ke:

```text
tools\cloudflared.exe
```

Tunggu sampai muncul URL seperti:

```text
https://nama-random.trycloudflare.com
```

Buka URL HTTPS itu dari HP. Biarkan window `run-tunnel.ps1` tetap terbuka selama aplikasi dipakai.

## Akses dari HP lewat Wi-Fi Lokal (tanpa Cloudflare)

Pakai cara ini kalau quick tunnel Cloudflare gagal dengan pesan
`failed to request quick Tunnel: context deadline exceeded`. Itu artinya
jaringan Anda memblokir `api.trycloudflare.com`, bukan konfigurasi yang salah.

```powershell
cd D:\cnn_tobacco\cnn_tobacco\tobacco-leaf-disease-app
Set-ExecutionPolicy -Scope Process -ExecutionPolicy Bypass
.\run-tunnel.ps1 -Lan
```

Alternatif: `.\run-app.ps1 -Lan`

Script akan menampilkan URL seperti:

```text
http://10.25.106.142:5173
```

Buka URL itu dari HP. Syaratnya HP berada di Wi-Fi yang sama dengan laptop.

Ini bekerja tanpa mengubah apa pun karena Vite sudah listen di `0.0.0.0`
(lihat `frontend/vite.config.js`) dan Vite selalu mengizinkan Host berupa
alamat IP, sehingga `allowedHosts` tidak perlu diubah. Permintaan `/api`,
`/health`, dan `/storage` di-proxy Vite ke backend di `127.0.0.1:8080`,
jadi backend tidak perlu diekspos sendiri.

Kalau HP tidak bisa membuka halaman:

| Penyebab                                   | Cara cek                                                   |
| ------------------------------------------ | ---------------------------------------------------------- |
| Firewall memblokir port 5173               | Script akan memberi tahu kalau aturan `node.exe` belum ada |
| Hotspot HP mengaktifkan _client isolation_ | Coba pakai Wi-Fi router biasa, bukan hotspot               |
| HP beda jaringan                           | Pastikan SSID-nya sama persis                              |

Menambah aturan firewall (jalankan PowerShell **sebagai Administrator**):

```powershell
New-NetFirewallRule -DisplayName "Vite 5173" -Direction Inbound -Protocol TCP -LocalPort 5173 -Action Allow
```

> Catatan: kamera HP hanya aktif pada HTTPS atau `localhost`. Lewat HTTP di IP
> lokal, fitur kamera langsung kemungkinan diblokir browser — upload file dari
> galeri tetap berfungsi. Kalau butuh kamera, gunakan tunnel HTTPS Cloudflare.

Training tidak dijalankan oleh `run-app.ps1`. Backend langsung memakai model yang sudah ada:

```text
backend-go\models\best_model.onnx
```

Hasil prediksi menyertakan heatmap indikatif di:

```text
backend-go\storage\visualizations
```

Heatmap tersebut adalah indikasi area yang paling berpengaruh terhadap prediksi, bukan segmentasi lesi presisi.

## Halaman Admin

Buka `http://localhost:5173/admin`. Kalau belum login, halaman otomatis
diarahkan ke `/login`.

**Kredensial bawaan** (dibuat otomatis saat backend pertama kali dijalankan
dan tabel `users` masih kosong):

```text
Email    : admin@tobacco.local
Password : admin12345
```

> ⚠️ **Ganti password ini sebelum aplikasi diakses dari jaringan.** Buka tab
> **Akun** di halaman admin. Password bawaan tercetak di log backend, jadi
> siapa pun yang bisa membuka window backend bisa melihatnya.

Kredensial awal bisa diatur lewat `ADMIN_EMAIL` dan `ADMIN_PASSWORD` di file
`.env` — tapi hanya berlaku saat akun pertama dibuat.

### Yang bisa diatur dari admin

| Tab          | Isi                                                                                                             |
| ------------ | --------------------------------------------------------------------------------------------------------------- |
| **Status**   | Kesehatan backend, jumlah prediksi, versi model, riwayat training                                               |
| **Penyakit** | 16 kelas: nama tampilan, nama ilmiah, kategori, penjelasan, gejala, penanganan, rekomendasi, dan daftar obatnya |
| **Obat**     | Tambah/ubah/hapus obat beserta bahan aktif, kategori, dosis, deskripsi, dan **foto obat**                       |
| **Akun**     | Ganti password                                                                                                  |

Perubahan langsung tampil di halaman publik `/diseases` dan pada hasil
prediksi, tanpa perlu restart backend.

### Siapa yang perlu login

Petani **tidak perlu login**. Halaman `/`, `/scan`, `/predict`, `/history`,
dan `/diseases` tetap terbuka untuk umum. Login hanya melindungi `/admin` dan
seluruh endpoint `/api/admin/*`.

Sesi berlaku 12 jam, disimpan sebagai token acak di tabel `sessions`. Menekan
**Keluar** langsung menghapus token itu dari database.

## Menjalankan Backend Saja

```powershell
cd D:\cnn_tobacco\cnn_tobacco\tobacco-leaf-disease-app
Set-ExecutionPolicy -Scope Process -ExecutionPolicy Bypass
.\run-backend.ps1
```

Backend membutuhkan:

- Go
- `CGO_ENABLED=1`
- GCC dari MSYS2 di `C:\msys64\ucrt64\bin`
- `backend-go\runtime\onnxruntime.dll`
- `backend-go\models\best_model.onnx`

`run-backend.ps1` otomatis menambahkan path umum Go dan GCC:

```powershell
C:\Program Files\Go\bin
C:\msys64\ucrt64\bin
```

## Menjalankan Frontend Saja

```powershell
cd D:\cnn_tobacco\cnn_tobacco\tobacco-leaf-disease-app
Set-ExecutionPolicy -Scope Process -ExecutionPolicy Bypass
.\run-frontend.ps1
```

Frontend membutuhkan:

- Node.js
- npm
- dependency di `frontend\node_modules`

Jika `node_modules` belum ada, script akan menjalankan:

```powershell
npm install
```

## Mengecek Status Proyek

```powershell
cd D:\cnn_tobacco\cnn_tobacco\tobacco-leaf-disease-app
Set-ExecutionPolicy -Scope Process -ExecutionPolicy Bypass
.\check-project.ps1
```

Script ini mengecek folder, model ONNX, ONNX Runtime DLL, Go, GCC, Node.js, npm, database SQLite, backend health, dan frontend.

## Menghentikan Aplikasi

Dengan konfirmasi:

```powershell
.\stop-app.ps1
```

Tanpa konfirmasi:

```powershell
.\stop-app.ps1 -Force
```

Script ini menghentikan proses yang memakai port:

- `8080` untuk backend
- `5173` untuk frontend

## Retraining Model

Retraining tidak perlu dilakukan setiap kali menjalankan aplikasi.

Gunakan script ini hanya jika ingin membuat ulang model:

```powershell
cd D:\cnn_tobacco\cnn_tobacco\tobacco-leaf-disease-app
Set-ExecutionPolicy -Scope Process -ExecutionPolicy Bypass
.\train-model.ps1
```

Output model untuk backend:

```text
backend-go\models\best_model.onnx
```

## Error Umum

### 1. `gcc` not recognized

Penyebab: MSYS2 UCRT64 belum terpasang atau PATH belum benar.

Periksa:

```powershell
Test-Path C:\msys64\ucrt64\bin\gcc.exe
```

`run-backend.ps1` otomatis menambahkan path ini:

```powershell
C:\msys64\ucrt64\bin
```

### 2. `CGO_ENABLED` adalah `0`

Backend membutuhkan cgo karena memakai SQLite dan ONNX Runtime binding.

Fix:

```powershell
$env:CGO_ENABLED="1"
```

`run-backend.ps1` sudah mengatur ini otomatis.

### 3. `best_model.onnx` tidak ditemukan

Backend membutuhkan:

```text
backend-go\models\best_model.onnx
```

Jika file hilang, jalankan retraining:

```powershell
.\train-model.ps1
```

### 4. `onnxruntime.dll` tidak ditemukan

Backend membutuhkan:

```text
backend-go\runtime\onnxruntime.dll
```

Fix:

```powershell
cd D:\cnn_tobacco\cnn_tobacco\tobacco-leaf-disease-app\backend-go
.\scripts\setup_onnxruntime.ps1
```

### 5. Port `8080` sudah dipakai

Hentikan proses backend lama:

```powershell
.\stop-app.ps1 -Force
```

Lalu jalankan ulang:

```powershell
.\run-app.ps1
```

### 6. Port `5173` sudah dipakai

Hentikan proses frontend lama:

```powershell
.\stop-app.ps1 -Force
```

Lalu jalankan ulang:

```powershell
.\run-app.ps1
```

### 7. `cloudflared` gagal `context deadline exceeded`

Contoh error:

```text
failed to request quick Tunnel: Post "https://api.trycloudflare.com/tunnel": context deadline exceeded
```

Artinya backend dan frontend lokal sudah jalan, tetapi `cloudflared` belum berhasil meminta URL quick tunnel ke Cloudflare. Script akan mencoba ulang otomatis beberapa kali.

Jika tetap gagal, cek koneksi:

```powershell
Test-NetConnection api.trycloudflare.com -Port 443
```

Jika `TcpTestSucceeded` bernilai `True`, coba ulang beberapa menit lagi atau ganti jaringan/hotspot/VPN karena quick tunnel `trycloudflare.com` bisa timeout sementara atau diblokir jaringan/proxy.

Anda juga bisa menambah jumlah retry:

```powershell
.\run-tunnel.ps1 -TunnelRetries 5 -TunnelRetryDelaySeconds 15
```

## Ringkasan Perintah Harian

```powershell
cd D:\cnn_tobacco\cnn_tobacco\tobacco-leaf-disease-app
Set-ExecutionPolicy -Scope Process -ExecutionPolicy Bypass
.\check-project.ps1
.\run-app.ps1
```

Untuk berhenti:

```powershell
.\stop-app.ps1 -Force
```

## Uji dari HP

Untuk kamera HP, cara paling stabil adalah memakai tunnel HTTPS:

```powershell
cd D:\cnn_tobacco\cnn_tobacco\tobacco-leaf-disease-app
Set-ExecutionPolicy -Scope Process -ExecutionPolicy Bypass
.\run-tunnel.ps1
```

Buka URL `https://*.trycloudflare.com` yang muncul.

Jika hanya ingin mencoba lewat Wi-Fi lokal tanpa HTTPS, pastikan HP dan laptop berada di jaringan Wi-Fi yang sama. Cari IP laptop:

```powershell
ipconfig
```

Jalankan frontend agar bisa diakses perangkat lain:

```powershell
cd D:\cnn_tobacco\cnn_tobacco\tobacco-leaf-disease-app\frontend
npm run dev -- --host 0.0.0.0
```

Buka dari browser HP:

```text
http://IP_LAPTOP:5173
```

Catatan: akses kamera dari IP lokal bisa dibatasi browser karena bukan HTTPS. Jika kamera tidak muncul, gunakan `.\run-tunnel.ps1` atau tombol `Unggah Gambar`.
