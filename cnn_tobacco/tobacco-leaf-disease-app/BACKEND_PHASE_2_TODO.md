# BACKEND PHASE 2 TODO

Daftar pekerjaan backend beserta statusnya.

- **Phase 2A — SELESAI:** quality validation, endpoint quality-check, quality gate, uncertainty
  statistics, dan protokol `result_status`.
- **Phase 2B — SELESAI:** penyimpanan hasil model lengkap (probabilities + uncertainty), Top-3
  riwayat, verifikasi admin persisten, dan identitas pemverifikasi.
- **Phase 2C — SELESAI:** penyaringan label ahli, mesin metrik lapangan, confusion matrix lapangan,
  hitungan penyakit-terbaca-sehat, dan ekspor data evaluasi.
- **Sisanya belum dikerjakan** dan menunggu fase berikutnya.

---

## 1. Quality validation foto — ✅ SELESAI (Phase 2A)

Terpasang sebagai package `backend-go/internal/quality`, dipakai bersama oleh
`POST /api/predict/quality-check` dan gerbang kualitas di `POST /api/predict`.

**Yang benar-benar diukur:** lebar, tinggi, rata-rata luma (Rec. 601), simpangan baku luma,
variance of Laplacian (ketajaman), rasio piksel gelap, dan rasio piksel jenuh terang.

**Alasan penolakan yang aktif:** `blur`, `too_dark`, `overexposed`, `resolution_too_low`,
`invalid_image`.

**Ambang** dikalibrasi terhadap **320 gambar sah**: 240 dari Dataset_citra1/train (40 per kelas ×
6 kelas) + 80 foto unggahan nyata dari `storage/uploaded_images`. Nol penolakan palsu (0,00%).
Hasilnya lalu diuji terhadap versi yang sengaja dirusak. Angka ini dicetak otomatis oleh
`TestCalibrationReport`, jangan ditulis manual. Semua ambang dapat diubah lewat environment
(`QUALITY_ENABLED`, `QUALITY_MIN_WIDTH`, `QUALITY_MIN_HEIGHT`, `QUALITY_MIN_BRIGHTNESS`,
`QUALITY_MAX_BRIGHTNESS`, `QUALITY_MIN_BLUR_SCORE`, `QUALITY_MAX_DARK_RATIO`,
`QUALITY_MAX_BRIGHT_RATIO`).

**Masih terbuka untuk fase berikutnya:**

- Deteksi keberadaan dan dominasi daun (`no_leaf_detected`, `leaf_too_far`, `leaf_not_dominant`).
  Ini **belum ada dan belum boleh diklaim**: dibutuhkan detektor objek atau segmentasi yang
  sungguhan, bukan heuristik warna.
- Penyimpanan metrik kualitas ke database (butuh migration, ditunda ke Phase 2B).

---

## 2. Mekanisme unknown / reject (open-set) — ❌ BELUM SELESAI

**Jangan dianggap selesai oleh pekerjaan Phase 2A.** Yang sudah ada hanyalah protokol
`result_status` dan statistik ketidakpastian; keduanya **bukan** mekanisme open-set.

**Status backend sekarang:** `result_status` hanya pernah bernilai `high_confidence`,
`review_required`, atau `quality_error`. Nilai `unknown` **tidak pernah dikirim**.

**Kenapa tidak diselesaikan dengan ambang confidence:** classifier ini closed-set enam kelas.
Softmax selalu menjumlah 1 pada keenam kelas, sehingga gambar di luar keenam kelas pun tetap
mendapat kelas dengan probabilitas tinggi. Model ini juga pernah salah dengan keyakinan tinggi.
Karena itu:

> Keyakinan rendah berarti **perlu verifikasi**, bukan **di luar enam kelas**.
> Ambang confidence sederhana tidak dapat dan tidak boleh dipakai sebagai deteksi unknown.

**Yang sebenarnya dibutuhkan** (salah satu atau kombinasi, dan semuanya perlu data + evaluasi
tersendiri, bukan sekadar kode):

- Data OOD/negatif (daun tanaman lain, tanah, tangan, langit, objek non-daun) untuk mengukur
  seberapa baik pemisahan bekerja.
- Metode OOD yang teruji: energy-based score, Mahalanobis distance pada fitur penultimate,
  ODIN, MSP dengan temperature scaling, atau kepala klasifikasi tambahan.
- Kalibrasi probabilitas (temperature scaling / Platt scaling) dengan validation set terpisah.
- Metrik evaluasi OOD yang dilaporkan apa adanya (AUROC, FPR@95TPR), bukan asumsi.

**Status frontend:** state `unknown` ("Tidak Dapat Dipastikan") sudah tersedia lengkap dengan
tampilannya di `frontend/src/lib/analysis.js` dan `ResultPanel.svelte`, dan **belum pernah aktif**.
Begitu backend benar-benar mampu mengirim `result_status: "unknown"`, UI langsung memakainya tanpa
perubahan tampilan.

---

## 3. Top-3 pada riwayat — ✅ SELESAI (Phase 2B)

`prediction_history` kini menyimpan `probabilities_json` (6 nilai, urutan = urutan kelas model)
dan `uncertainty_json`. `GET /api/history` dan `GET /api/admin/predictions` mengirimkannya, dan
Top-3 diturunkan dari array itu memakai mapping yang sama.

Baris riwayat lama tidak punya probabilities dan mengirim `null` apa adanya; UI menampilkan
"Top-3 tidak tersedia untuk prediksi lama." Tidak ada Top-3 yang direkayasa.

---

## 4. Membaca kembali data verifikasi — ✅ SELESAI (Phase 2B)

Verifikasi kini persisten dan dapat dibaca ulang setelah halaman dimuat ulang:

- `POST /api/feedback` — **sekarang memerlukan sesi admin**. Identitas pemverifikasi diambil dari
  token, tidak pernah dari body permintaan. `correct_label` divalidasi terhadap daftar tertutup
  (6 kelas + `out_of_scope`), dan `prediction_id` harus benar-benar ada.
- `GET /api/admin/predictions` — riwayat lengkap dengan `verification_status` dan
  `latest_feedback` (termasuk `verified_by`: id, nama, email; tidak pernah `password_hash`).
- `GET /api/admin/predictions/{id}/feedback` — seluruh jejak verifikasi, terbaru lebih dulu.

Verifikasi ulang **tidak menimpa** penilaian lama: setiap penilaian menjadi baris baru sehingga
riwayat koreksi tetap utuh. Status dihitung backend, bukan frontend.

**Catatan tentang status kelima.** Selain `unverified`/`confirmed`/`incorrect`/`out_of_scope`,
backend dapat mengembalikan `indeterminate`. Ini diperlukan karena **172 dari 244** baris riwayat
pra-Phase 2B tidak memiliki `model_prediction` yang dapat dipulihkan:

| Kelompok | Jumlah | Keterangan |
| --- | ---: | --- |
| `predicted_class` salah satu 6 kelas final | 72 | dipulihkan oleh migration 004 |
| `predicted_class = "unknown"` | 89 | hasil keyakinan rendah mekanisme lama |
| taksonomi 16 kelas lama (`pvy`, `black_shank`, …) | 83 | keluaran model berbeda |
| **tidak dapat dipulihkan** | **172** | 89 + 83 |

Kelas asli model pada 172 baris itu tidak tersimpan, sehingga benar atau salahnya model **tidak
dapat ditentukan** — dan menebaknya sama dengan mengarang data. Labelnya tetap dicatat karena
berguna untuk evaluasi berikutnya.

### Dua dimensi yang tidak boleh dicampur

`verification_status` menjawab "apakah prediksi model cocok dengan label", sedangkan
`is_validated_by_expert` menjawab "seberapa kuat label itu sendiri". Keduanya terpisah:

```
verification_status: "incorrect"      -> admin menilai prediksi salah
is_validated_by_expert: false         -> tetapi belum dikonfirmasi ahli
```

Nilai default `is_validated_by_expert` adalah **false**. Masuk sebagai admin bukan bukti keahlian,
jadi flag ini hanya menjadi true kalau dinyatakan secara sadar lewat centang
"Label ini telah dikonfirmasi oleh ahli/penyuluh".

---

## 5. Metrik performa model

**Status sekarang:** baris `model_versions` hasil seed memiliki `accuracy`, `macro_f1`, dan
`recall_average` bernilai kosong (status `pending_training`), dan `training_runs` masih kosong.
Halaman `/admin/model` menampilkan "Belum tersedia" untuk nilai yang kosong — tidak ada angka
performa yang ditulis tetap di antarmuka.

**Dibutuhkan:**

- Pengisian metrik test internal yang sebenarnya: Accuracy, Macro Precision, Macro Recall, Macro F1.
  **Macro Precision belum punya kolom sama sekali** di `model_versions` maupun `training_runs`.
- Penyimpanan metrik uji lapangan (Accuracy dan Macro F1), yang saat ini ditampilkan sebagai
  "Belum diuji".

---

## 6. Hapus riwayat identifikasi

**Status sekarang:** tidak ada endpoint DELETE untuk `prediction_history`. Sesuai keputusan, tombol
hapus **tidak ditampilkan** di halaman Riwayat agar tidak ada tombol yang pura-pura bekerja.

**Dibutuhkan:** `DELETE /api/history/{id}` (dan/atau penghapusan massal), termasuk penanganan berkas
foto dan visualisasi yang terkait.

---

## 7. Filter riwayat di sisi server

**Status sekarang:** `GET /api/history` hanya menerima `limit` (maksimal 200). Filter tanggal,
kelas, dan status dijalankan di frontend atas data yang sudah diambil.

**Dibutuhkan (saat data membesar):** parameter `from`, `to`, `class`, `status`, serta paginasi,
supaya halaman riwayat tidak dibatasi 200 baris terakhir.

---

## 8. Manajemen akun admin

**Status sekarang:** hanya tersedia `GET /api/admin/me` dan `POST /api/admin/change-password`.
Halaman `/admin/users` menampilkan akun yang sedang masuk dan menyatakan sisanya belum tersedia.

**Dibutuhkan:** daftar admin, tambah admin, ubah peran, nonaktifkan/hapus admin.

---

## 9. Menyimpan statistik ketidakpastian — ✅ SELESAI (Phase 2B)

`uncertainty_json` (`top1`, `top2`, `margin`, `entropy`, `normalized_entropy`) tersimpan bersama
setiap prediksi baru. Nilainya tidak pernah dipakai untuk mengubah kelas prediksi.

Probabilities divalidasi sebelum disimpan (panjang 6, semua berhingga, 0..1, jumlah mendekati 1)
tetapi **tidak dinormalisasi ulang** — yang tersimpan sama persis dengan keluaran model.

**Masih terbuka:** memakai data ini untuk kalibrasi (temperature scaling) dan evaluasi OOD. Itu
bagian dari item 2, dan membutuhkan data negatif serta evaluasi tersendiri.

---

## 10. Optimasi: pipeline unggah tunggal — ❌ BELUM (future optimization)

**Kondisi sekarang:** frontend mengirim gambar **dua kali** untuk satu identifikasi:

1. `POST /api/predict/quality-check` — memeriksa kualitas
2. `POST /api/predict` — inference (yang juga menjalankan gerbang kualitas yang sama)

Pada jaringan lapangan yang lambat, unggahan kedua menambah waktu tunggu secara nyata, apalagi
untuk foto ponsel belasan megapiksel.

**Yang bisa dikerjakan nanti:** pipeline unggah tunggal — misalnya endpoint gabungan
quality + inference, atau mekanisme upload token: gambar diunggah sekali, server mengembalikan
token, lalu permintaan inference cukup mengirim token itu.

**Sengaja tidak dikerjakan sekarang** supaya kontrak API tidak berubah pada fase hardening.
Gerbang kualitas di `/api/predict` tetap dipertahankan apa pun bentuk optimasinya, karena ia
adalah lapisan pertahanan terakhir yang tidak boleh bergantung pada klien.

---

## 11. Semantik `predicted_class` lama — ⚠️ SEBAGIAN

**Sudah diperbaiki (Phase 2B):** prediksi baru selalu menyimpan argmax asli model pada
`model_prediction` **dan** `predicted_class`. Kolom itu tidak pernah lagi diisi `"unknown"`.
Keraguan dinyatakan lewat `result_status = review_required`.

**Sengaja dipertahankan:** field JSON `prediction` pada response `/api/predict` tetap bernilai
`"unknown"` untuk hasil berkeyakinan rendah, demi klien lama yang sudah membaca kontrak itu.
Klien baru memakai `model_prediction` dan `result_status`.

**Masih terbuka:** menghapus keanehan `prediction: "unknown"` dari response memerlukan perubahan
kontrak API dan pembaruan semua klien secara terkoordinasi.

---

## 12. Menjalankan ulang model terhadap riwayat lama — ❌ BELUM

**172 dari 244** baris riwayat pra-Phase 2B tidak memiliki kelas model yang dapat dipulihkan
(89 `unknown` + 83 taksonomi lama). Kelasnya **tidak ditebak** oleh migration 004.

Foto aslinya masih ada di `storage/uploaded_images`, jadi secara teknis model sekarang bisa
dijalankan ulang terhadap baris-baris itu untuk mengisi `model_prediction`. Ini **belum
dikerjakan** karena merupakan operasi tulis massal terhadap data historis dan memerlukan
instruksi tersendiri.

---

## 14. Metrik evaluasi lapangan — ✅ SELESAI (Phase 2C)

Package `internal/metrics` menghitung performa model dari prediksi nyata yang labelnya sudah
dikonfirmasi ahli. Endpoint admin:

- `GET /api/admin/model/field-metrics` — accuracy, macro/weighted precision-recall-F1, rincian per
  kelas, confusion matrix 6×6, penyakit-terbaca-sehat, sehat-terbaca-penyakit, dan hitungan
  out_of_scope.
- `GET /api/admin/model/field-evaluation.csv` — seluruh sampel berlabel ahli.
- `GET /api/admin/model/retraining-candidates.csv` — hanya LEVEL A dengan label enam kelas.

### DUA MACRO YANG BERBEDA — jangan tertukar saat menulis laporan

Model ini classifier enam kelas tetap, sedangkan kohort lapangan bisa saja belum mewakili semua
kelas. Karena itu response memuat dua rata-rata macro yang **tidak boleh disebut sama**:

| Field | Cakupan | Dipakai untuk |
| --- | --- | --- |
| `macro_fixed_6` | **selalu 6 kelas** model | **angka utama laporan**, sebanding dengan evaluasi internal 6 kelas |
| `macro_observed` | hanya kelas dengan `support > 0` | membaca kohort lapangan yang belum lengkap |

- `macro_fixed_6` merata-ratakan atas keenam kelas; nilai tak terdefinisi dihitung 0 mengikuti
  `zero_division=0` scikit-learn. Kelas yang belum punya sampel **ikut menekan** angkanya — itu
  memang perilaku yang benar untuk classifier enam kelas.
- `macro_observed` menyertakan `class_count` dan daftar `classes` yang ikut dirata-ratakan.
- Field `macro` dipertahankan sebagai **alias `macro_fixed_6`** demi klien lama.
- Contoh selisihnya: pada kohort dengan hanya `cmv` (2 sampel, semuanya benar),
  `macro_observed.f1 = 1.0` sedangkan `macro_fixed_6.f1 = 1/6 ≈ 0.1667`.

**Untuk skripsi, kutip `macro_fixed_6` sebagai Macro Precision / Recall / F1 lapangan**, dan
sebutkan `n` serta jumlah kelas yang terwakili.

**Keputusan perhitungan lain:**

- Metrik yang tidak terdefinisi dikirim sebagai `null`, bukan `0`. Nol berarti performanya nol;
  null berarti belum dapat dihitung. Ini berlaku juga untuk kedua macro saat `sample_count = 0`.
- Nilai `per_class` tetap `null` ketika tidak terdefinisi. Substitusi nol hanya terjadi di dalam
  agregasi macro, sehingga antarmuka masih bisa membedakan "belum dapat dihitung" dari "nol".
- `weighted` memakai bobot support, jadi kelas tanpa sampel berbobot nol dan hasilnya sama saja
  dihitung atas enam kelas maupun kelas teramati — tidak perlu dua varian.
- `out_of_scope` tidak pernah masuk confusion matrix; sebaran prediksi AI terhadapnya dilaporkan
  terpisah sebagai bahan perancangan open-set (item 2).
- Metrik disaring per `model_version` supaya keluaran model lama tidak tercampur.
- `evaluation_status` (`no_data` / `preliminary` / `usable`), `classes_represented`, dan
  `FIELD_METRICS_TARGET_PER_CLASS` (default 20) hanya penanda kelengkapan data di dashboard —
  **bukan** klaim kecukupan statistik.

**Kondisi produksi saat Phase 2C selesai:** 244 prediksi, 2 feedback, **0** berlabel ahli →
`sample_count = 0`, seluruh metrik `null`, status `no_data`. Ini hasil yang benar, bukan kegagalan.

**Cakupan pengujian Phase 2C:** 17 test yang berjalan pada `go test ./...` — 8 di
`internal/metrics`, 5 di `internal/database/field_evaluation_test.go`, 4 di
`internal/api/field_metrics_test.go` — ditambah 1 test audit produksi read-only yang sengaja
dilewati kecuali dijalankan dengan `DB_AUDIT=1`.

---

## 13. Aturan pemakaian feedback untuk dataset V2 — WAJIB DIBACA SEBELUM RETRAINING

**Jangan pernah memperlakukan seluruh isi tabel `feedback` sebagai label training.** Tabel itu
berisi dua hal yang kekuatannya sangat berbeda, dan membedakannya adalah kolom
`is_validated_by_expert`.

### LEVEL A — `is_validated_by_expert = true`

Label sudah dinyatakan dikonfirmasi ahli/penyuluh. **Boleh** menjadi kandidat label terverifikasi
untuk dataset V2, setelah tetap melalui peninjauan biasa (kualitas foto, duplikasi, keseimbangan
kelas).

### LEVEL B — `is_validated_by_expert = false`

Hanya anotasi/tinjauan admin. **Jangan** dipakai otomatis sebagai ground truth training. Berguna
untuk memantau perilaku model dan memilih kandidat yang perlu ditinjau ahli, bukan sebagai
kebenaran.

### Aturan tambahan

- `correct_label = out_of_scope` **bukan kelas model** dan tidak boleh menjadi kelas ketujuh.
  Nilainya berguna untuk mengumpulkan data OOD (lihat item 2), bukan untuk menambah keluaran
  classifier.
- Baris dengan `verification_status = indeterminate` tidak dapat dipakai menilai model, karena
  prediksi aslinya tidak tersimpan. Labelnya sendiri masih berguna sebagai anotasi gambar.
- Verifikasi ulang menghasilkan baris baru. Untuk membangun dataset, ambil **feedback terbaru**
  per `prediction_id`, bukan seluruh baris.
- Feedback lama (sebelum Phase 2B) tidak menyimpan identitas pemverifikasi dan nilai
  `is_validated_by_expert`-nya dibaca apa adanya. Nilai itu **tidak pernah** dinaikkan menjadi
  true secara otomatis.

---

## 15. Independensi daun (source-leaf grouping) — ❌ BELUM

**Masalah yang harus disadari sebelum melaporkan angka apa pun.** 498 foto lapangan **bukan** 498
daun independen: beberapa foto berasal dari daun/tanaman yang sama. Memperlakukan tiap foto
sebagai sampel bebas akan membuat interval kepercayaan terlihat lebih sempit daripada yang
sebenarnya, dan berisiko kebocoran antar-split kalau foto dari daun yang sama tersebar ke train
dan test.

**Dibutuhkan:** penanda kelompok sumber, misalnya kolom `source_leaf_id` atau `field_source_group`
pada `prediction_history` (butuh migration, jadi bukan Phase 2C).

**Sengaja tidak dikerjakan:** mengisi kelompok secara otomatis dari pola nama berkas. Pemetaan
yang sahih belum ada, dan menebaknya akan menghasilkan pengelompokan yang salah — lebih buruk
daripada tidak ada pengelompokan sama sekali. Pengelompokan harus datang dari catatan pengambilan
foto di lapangan.

**Sampai itu tersedia:** laporkan metrik lapangan sebagai per-foto, dan sebutkan batasan ini
secara eksplisit.

---

## Catatan batasan yang disengaja

- Mapping 6 kelas (`0 brown_spot`, `1 cmv`, `2 frog_eye`, `3 healthy`, `4 tmv`, `5 wildfire`)
  **tidak dapat diubah dari UI** dan tidak ada fitur "Tambah Kelas AI". Halaman Manajemen Kelas
  bersifat baca-saja untuk mapping; admin hanya mengubah konten kelas.
- Setiap hasil identifikasi sudah otomatis tersimpan oleh backend, sehingga tidak ada endpoint
  "simpan hasil" terpisah yang dibutuhkan.
