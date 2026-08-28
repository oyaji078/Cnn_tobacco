-- =============================================================================
-- 006: Gambar milik halaman, bukan milik satu baris data.
--
-- Foto acuan penyakit sudah punya tempat sendiri di disease_classes.image_path
-- (migration 005). Yang belum punya tempat adalah gambar yang menempel pada
-- HALAMAN, misalnya dua contoh foto di halaman Panduan: "contoh foto yang baik"
-- dan "contoh foto yang dihindari". Keduanya bukan properti penyakit mana pun,
-- jadi menaruhnya di disease_classes akan salah tempat.
--
-- Tabel ini sengaja dibuat sesederhana mungkin: satu slug, satu path gambar.
-- Slug ditentukan di kode, BUKAN dibuat bebas oleh admin, supaya halaman selalu
-- tahu persis gambar mana yang harus dicari. Admin hanya boleh mengisi,
-- mengganti, dan mengosongkan slot yang sudah dikenal.
--
-- Baris di-seed kosong supaya halaman admin punya slot yang bisa ditampilkan
-- walaupun belum ada satu pun gambar yang diunggah.
-- =============================================================================

BEGIN;

CREATE TABLE IF NOT EXISTS app_assets (
    slug        TEXT PRIMARY KEY,
    label       TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    image_path  TEXT,
    updated_at  DATETIME
);

INSERT OR IGNORE INTO app_assets (slug, label, description) VALUES
    ('guide_example_good',
     'Contoh foto yang baik',
     'Ditampilkan di halaman Panduan. Satu daun dominan, tajam, cahaya cukup.'),
    ('guide_example_bad',
     'Contoh foto yang dihindari',
     'Ditampilkan di halaman Panduan. Daun jauh, bertumpuk, gelap, atau blur.');

COMMIT;
