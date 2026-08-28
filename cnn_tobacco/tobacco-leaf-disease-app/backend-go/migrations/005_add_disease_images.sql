-- =============================================================================
-- 005: Tambahkan kolom image_path untuk menyimpan foto acuan setiap penyakit.
--
-- Photo path menyimpan path relatif ke folder storage, misal:
-- "disease_images/brown_spot.jpg"
-- "disease_images/cmv.png"
-- dsb.
--
-- Kolom ini optional (dapat NULL) agar data lama tetap valid tanpa migration
-- yang kompleks.
-- =============================================================================

BEGIN;

ALTER TABLE disease_classes
ADD COLUMN image_path TEXT;

COMMIT;
