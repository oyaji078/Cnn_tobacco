-- =============================================================================
-- 003: turunkan taksonomi dari 16 kelas TLA menjadi 6 kelas final.
--
-- Model EfficientNetV2-B0 dilatih ulang dengan output Dense(6). Urutan kelas
-- (alfabetis) menentukan index softmax, dan id baris di sini WAJIB mengikuti
-- urutan itu: id = index + 1.
--
--   index 0 -> id 1  brown_spot   (Alternaria alternata        - jamur udara)
--   index 1 -> id 2  cmv          (Cucumber mosaic virus       - virus)
--   index 2 -> id 3  frog_eye     (Cercospora nicotianae       - jamur udara)
--   index 3 -> id 4  healthy      (daun sehat)
--   index 4 -> id 5  tmv          (Tobacco mosaic virus        - virus)
--   index 5 -> id 6  wildfire     (Pseudomonas syringae tabaci - bakteri)
--
-- Harus sama persis dengan:
--   - training-python/configs/train_config.yaml  -> model.classes
--   - backend-go/internal/disease/disease.go     -> disease.Classes
--
-- CATATAN PENTING soal id lama vs id baru. Sepuluh kelas dibuang, sehingga id
-- lama TIDAK sama dengan id baru:
--
--   brown_spot  3 -> 1     healthy   7 -> 4
--   cmv         4 -> 2     tmv      13 -> 5
--   frog_eye    5 -> 3     wildfire 16 -> 6
--
-- Migration ini me-RENUMBER baris yang sudah ada, bukan menghapus lalu
-- menyisipkan ulang. Tujuannya agar description/symptoms/treatment/
-- recommendation (termasuk yang sudah diedit lewat halaman admin) tetap utuh,
-- sejalan dengan alasan migration 002 dijalankan tepat sekali.
-- =============================================================================

BEGIN;

-- --------------------------------------------------------------------------
-- 1. Kosongkan seluruh relasi obat.
--
-- Dihapus semua lebih dulu, bukan sebagian, supaya tidak ada baris anak yang
-- masih menunjuk id lama saat id induk di-renumber di langkah 3 (FK
-- disease_medicines -> disease_classes tidak punya ON UPDATE CASCADE).
-- Relasi untuk enam kelas final dibangun ulang di langkah 4.
-- --------------------------------------------------------------------------
DELETE FROM disease_medicines;

-- --------------------------------------------------------------------------
-- 2. Buang 10 kelas yang tidak dipakai lagi.
--
-- anthracnose, black_shank, genetic_abnormality, nematodes, potato_tuber_moth,
-- pvy, sunscald, target_spot, tswv, weather_fleck
-- --------------------------------------------------------------------------
DELETE FROM disease_classes
WHERE class_name NOT IN ('brown_spot', 'cmv', 'frog_eye', 'healthy', 'tmv', 'wildfire');

-- --------------------------------------------------------------------------
-- 3. Renumber id agar cocok dengan index output model.
--
-- Digeser +1000 dulu supaya tidak pernah bentrok dengan primary key 1..6 yang
-- masih dipakai baris lain di tengah proses (mis. frog_eye 5 -> 3 sementara
-- id 3 masih milik brown_spot).
-- --------------------------------------------------------------------------
UPDATE disease_classes SET id = id + 1000;

UPDATE disease_classes SET id = 1 WHERE class_name = 'brown_spot';
UPDATE disease_classes SET id = 2 WHERE class_name = 'cmv';
UPDATE disease_classes SET id = 3 WHERE class_name = 'frog_eye';
UPDATE disease_classes SET id = 4 WHERE class_name = 'healthy';
UPDATE disease_classes SET id = 5 WHERE class_name = 'tmv';
UPDATE disease_classes SET id = 6 WHERE class_name = 'wildfire';

-- --------------------------------------------------------------------------
-- 4. Bangun ulang relasi obat memakai id BARU.
--
-- Isi dan catatan pemakaian dipertahankan sama dengan migration 002, hanya
-- disease_class_id-nya yang dipetakan ulang.
--
-- tmv (id 5) sengaja TIDAK ditautkan ke obat apa pun. TMV menular lewat kontak
-- mekanis (tangan, alat, sisa tembakau), bukan lewat serangga vektor, sehingga
-- tidak ada insektisida yang relevan dan tidak ada bahan kimia yang
-- menyembuhkan. Pengendaliannya murni sanitasi - sudah tercakup di kolom
-- treatment/recommendation kelas tersebut. Ini mengikuti keputusan yang sama
-- di migration 002.
-- --------------------------------------------------------------------------
INSERT INTO disease_medicines (disease_class_id, medicine_id, usage_note) VALUES
-- brown_spot (lama id 3 -> baru id 1)
(1, 1, 'Aplikasi dimulai dari daun bawah yang paling dulu terserang.'),
(1, 2, 'Rotasikan dengan Mankozeb agar patogen tidak cepat resisten.'),
-- cmv (lama id 4 -> baru id 2), vektor kutu daun
(2, 8, 'Menekan kutu daun sebagai vektor. Tidak menyembuhkan tanaman yang sudah terinfeksi.'),
-- frog_eye (lama id 5 -> baru id 3)
(3, 2, 'Semprot merata termasuk permukaan bawah daun.'),
(3, 3, 'Maksimal dua kali per musim untuk mencegah resistensi strobilurin.'),
-- wildfire (lama id 16 -> baru id 6)
(6, 6, 'Aplikasi saat cuaca lembap, hindari penyemprotan di bawah terik matahari.'),
(6, 7, 'Batasi maksimal tiga kali per musim untuk mencegah resistensi bakteri.');

-- --------------------------------------------------------------------------
-- 5. Gate konsistensi.
--
-- CHECK (ok = 1) membuat migration GAGAL dan seluruh transaksi ter-rollback
-- kalau hasil akhirnya bukan tepat enam kelas dengan id dan nama yang benar.
-- Lebih baik backend menolak start daripada jalan dengan mapping kelas yang
-- meleset dari output model.
-- --------------------------------------------------------------------------
CREATE TABLE _migration_003_gate (ok INTEGER NOT NULL CHECK (ok = 1));

INSERT INTO _migration_003_gate (ok)
SELECT CASE WHEN
        (SELECT COUNT(*) FROM disease_classes) = 6
    AND (SELECT COUNT(*) FROM disease_classes WHERE id = 1 AND class_name = 'brown_spot') = 1
    AND (SELECT COUNT(*) FROM disease_classes WHERE id = 2 AND class_name = 'cmv') = 1
    AND (SELECT COUNT(*) FROM disease_classes WHERE id = 3 AND class_name = 'frog_eye') = 1
    AND (SELECT COUNT(*) FROM disease_classes WHERE id = 4 AND class_name = 'healthy') = 1
    AND (SELECT COUNT(*) FROM disease_classes WHERE id = 5 AND class_name = 'tmv') = 1
    AND (SELECT COUNT(*) FROM disease_classes WHERE id = 6 AND class_name = 'wildfire') = 1
    AND (SELECT COUNT(*) FROM disease_medicines WHERE disease_class_id NOT BETWEEN 1 AND 6) = 0
    THEN 1 ELSE 0 END;

DROP TABLE _migration_003_gate;

COMMIT;

-- =============================================================================
-- Catatan lanjutan (tidak dieksekusi):
--
-- 1. Tabel medicines SENGAJA tidak diubah. Beberapa obat kini tidak tertaut ke
--    kelas mana pun karena kelas pemakainya dibuang:
--      id 4  Metalaksil 25 WP          (dulu black_shank)
--      id 5  Fosetil-Aluminium 80 WP   (dulu black_shank)
--      id 9  Spinetoram 60 SC          (dulu tswv)
--      id 10 Abamektin 18 EC           (dulu potato_tuber_moth)
--      id 11 Fluopiram 400 SC          (dulu nematodes)
--      id 12 Trichoderma harzianum     (dulu black_shank, nematodes)
--      id 13 Perangkap Feromon PTM     (dulu potato_tuber_moth)
--    Baris ini dibiarkan karena tabel obat adalah data master yang dikelola
--    lewat halaman admin - menghapusnya bukan bagian dari perubahan taksonomi.
--    Hapus lewat halaman admin bila memang tidak diperlukan.
--
-- 2. prediction_history TIDAK disentuh. Kolom predicted_class bertipe TEXT dan
--    tidak punya foreign key ke disease_classes, jadi tidak ada relasi yang
--    menggantung. Baris riwayat lama yang kelasnya sudah dibuang tetap
--    tersimpan sebagai catatan historis, tetapi tautan ke halaman detail
--    penyakitnya akan kosong karena kelas itu sudah tidak ada.
-- =============================================================================
