-- =============================================================================
-- 004: simpan hasil model secara lengkap dan buat verifikasi admin persisten.
--
-- Migration ini ADDITIVE. Tidak ada kolom yang dihapus atau diubah tipenya,
-- tidak ada baris yang dihapus, dan seluruh kolom lama tetap terisi seperti
-- sebelumnya supaya klien lama tidak rusak.
--
-- Dua masalah yang diselesaikan:
--
-- 1. prediction_history hanya menyimpan Top-1 dan, untuk hasil berkeyakinan
--    rendah, menuliskan predicted_class = 'unknown'. Kelas asli dari model
--    ikut hilang padahal mekanisme open-set/OOD BELUM ada. Kolom
--    model_prediction menjadi sumber kebenaran baru yang selalu berisi argmax
--    asli model, sedangkan keraguan dinyatakan lewat result_status.
--
-- 2. feedback tidak menyimpan siapa yang memverifikasi dan tidak punya status
--    terhitung, sehingga hasil verifikasi tidak dapat dibaca ulang.
-- =============================================================================

BEGIN;

-- --------------------------------------------------------------------------
-- 1. Kolom baru prediction_history.
--
-- probabilities_json dan uncertainty_json disimpan sebagai TEXT berisi JSON.
-- Enam kolom probabilitas terpisah sengaja dihindari: urutan kelas sudah
-- dijamin oleh mapping model, dan bentuk array membuat penambahan statistik
-- baru tidak memerlukan perubahan skema lagi.
-- --------------------------------------------------------------------------
ALTER TABLE prediction_history ADD COLUMN model_prediction TEXT;
ALTER TABLE prediction_history ADD COLUMN result_status TEXT;
ALTER TABLE prediction_history ADD COLUMN probabilities_json TEXT;
ALTER TABLE prediction_history ADD COLUMN uncertainty_json TEXT;

-- --------------------------------------------------------------------------
-- 2. Kolom baru feedback.
--
-- verified_by_user_id sengaja NULLABLE supaya baris feedback lama (yang tidak
-- punya identitas pemverifikasi) tetap sah. SQLite mengizinkan penambahan
-- kolom dengan REFERENCES selama nilai defaultnya NULL.
-- --------------------------------------------------------------------------
ALTER TABLE feedback ADD COLUMN verified_by_user_id INTEGER REFERENCES users(id);
ALTER TABLE feedback ADD COLUMN verification_status TEXT;
ALTER TABLE feedback ADD COLUMN verified_at DATETIME;

-- --------------------------------------------------------------------------
-- 3. Backfill model_prediction untuk baris lama.
--
-- HANYA baris yang kelasnya benar-benar termasuk enam kelas model sekarang
-- yang diisi. Sisanya sengaja dibiarkan NULL karena tidak dapat dipulihkan
-- tanpa menjalankan ulang model, dan menebak isinya sama dengan mengarang
-- data:
--
--   - predicted_class = 'unknown'
--     Hasil berkeyakinan rendah dari mekanisme lama. Kelas aslinya sudah
--     tidak tersimpan di mana pun.
--
--   - nama taksonomi 16 kelas lama (pvy, black_shank, anthracnose,
--     target_spot, nematodes, potato_tuber_moth, sunscald, weather_fleck,
--     genetic_abnormality, alternaria_alternata, cercospora_nicotianae)
--     Baris ini berasal dari MODEL YANG BERBEDA. Meskipun
--     alternaria_alternata dan cercospora_nicotianae kini bernama brown_spot
--     dan frog_eye, prediksinya bukan keluaran model enam kelas yang
--     sekarang, jadi tidak boleh diperlakukan seolah-olah sama.
-- --------------------------------------------------------------------------
UPDATE prediction_history
SET model_prediction = predicted_class
WHERE model_prediction IS NULL
  AND predicted_class IN ('brown_spot', 'cmv', 'frog_eye', 'healthy', 'tmv', 'wildfire');

-- --------------------------------------------------------------------------
-- 4. Backfill result_status untuk baris lama.
--
-- Diturunkan dari confidence_level yang memang sudah tersimpan. Tidak ada
-- ambang baru yang diperkenalkan di sini, dan nilai 'unknown' tidak pernah
-- dipakai karena penolakan open-set belum tersedia.
-- --------------------------------------------------------------------------
UPDATE prediction_history
SET result_status = CASE
        WHEN confidence_level = 'high' THEN 'high_confidence'
        ELSE 'review_required'
    END
WHERE result_status IS NULL;

-- --------------------------------------------------------------------------
-- 5. Index.
--
-- Halaman verifikasi admin selalu mencari feedback berdasarkan prediction_id
-- dan mengambil yang terbaru, jadi dua index itulah yang benar-benar dipakai.
-- verified_by_user_id diindeks untuk penelusuran per pemverifikasi.
-- --------------------------------------------------------------------------
CREATE INDEX IF NOT EXISTS idx_feedback_prediction_id ON feedback(prediction_id);
CREATE INDEX IF NOT EXISTS idx_feedback_created_at ON feedback(created_at);
CREATE INDEX IF NOT EXISTS idx_feedback_verified_by ON feedback(verified_by_user_id);

-- --------------------------------------------------------------------------
-- 6. Gate konsistensi.
--
-- Migration dibatalkan seluruhnya kalau hasil akhirnya tidak masuk akal:
-- jumlah kelas harus tetap enam, setiap baris harus punya result_status, dan
-- model_prediction tidak boleh berisi nilai di luar enam kelas.
-- --------------------------------------------------------------------------
CREATE TABLE _migration_004_gate (ok INTEGER NOT NULL CHECK (ok = 1));

INSERT INTO _migration_004_gate (ok)
SELECT CASE WHEN
        (SELECT COUNT(*) FROM disease_classes) = 6
    AND (SELECT COUNT(*) FROM prediction_history WHERE result_status IS NULL) = 0
    AND (SELECT COUNT(*) FROM prediction_history
         WHERE model_prediction IS NOT NULL
           AND model_prediction NOT IN ('brown_spot', 'cmv', 'frog_eye', 'healthy', 'tmv', 'wildfire')) = 0
    THEN 1 ELSE 0 END;

DROP TABLE _migration_004_gate;

COMMIT;
