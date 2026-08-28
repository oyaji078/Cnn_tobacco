package database

import (
	"database/sql"
	"os"
	"path/filepath"
	"sort"
	"testing"
)

// Migration 004 dijalankan terhadap database yang sudah berisi data lama,
// untuk memastikan tidak ada yang hilang dan backfill-nya benar.

// applyMigrationsUpTo menjalankan berkas migration sampai nomor tertentu,
// meniru database yang belum menerima migration terbaru.
func applyMigrationsUpTo(t *testing.T, db *sql.DB, prefix string) {
	t.Helper()

	files, err := filepath.Glob(filepath.Join(migrationsDir, "*.sql"))
	if err != nil {
		t.Fatalf("gagal membaca direktori migration: %v", err)
	}
	sort.Strings(files)

	if _, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS schema_migrations (
			filename TEXT PRIMARY KEY,
			applied_at DATETIME DEFAULT CURRENT_TIMESTAMP
		)
	`); err != nil {
		t.Fatalf("gagal menyiapkan schema_migrations: %v", err)
	}

	for _, file := range files {
		name := filepath.Base(file)
		if name > prefix {
			continue
		}
		content, err := os.ReadFile(file)
		if err != nil {
			t.Fatalf("gagal membaca %s: %v", name, err)
		}
		if _, err := db.Exec(string(content)); err != nil {
			t.Fatalf("migration %s gagal: %v", name, err)
		}
		if _, err := db.Exec(`INSERT INTO schema_migrations (filename) VALUES (?)`, name); err != nil {
			t.Fatalf("gagal mencatat migration %s: %v", name, err)
		}
	}
}

func TestMigration004PreservesLegacyData(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.db")

	db, err := sql.Open("sqlite3", path)
	if err != nil {
		t.Skipf("sqlite tidak tersedia: %v", err)
	}
	if _, err := db.Exec("PRAGMA foreign_keys = ON;"); err != nil {
		t.Fatalf("gagal menyalakan foreign keys: %v", err)
	}

	// Database seperti sebelum Phase 2B.
	applyMigrationsUpTo(t, db, "003_zzz")

	// Kolom visualization_path ditambahkan di luar migration oleh
	// EnsureCompatibilityColumns, jadi ditiru di sini juga.
	if _, err := db.Exec(`ALTER TABLE prediction_history ADD COLUMN visualization_path TEXT`); err != nil {
		t.Logf("kolom visualization_path sudah ada: %v", err)
	}

	// Tiga generasi data yang benar-benar ditemukan pada database produksi.
	legacyRows := []struct {
		predictedClass  string
		confidenceLevel string
	}{
		{"cmv", "high"},                  // kelas final, dapat dipulihkan
		{"brown_spot", "medium"},         // kelas final, dapat dipulihkan
		{"unknown", "low"},               // hasil keyakinan rendah lama
		{"pvy", "high"},                  // taksonomi 16 kelas, model berbeda
		{"alternaria_alternata", "high"}, // nama lama brown_spot, model berbeda
	}
	for _, row := range legacyRows {
		if _, err := db.Exec(`
			INSERT INTO prediction_history (image_path, predicted_class, confidence, confidence_level, model_version, created_at)
			VALUES (?, ?, 0.75, ?, 'model-lama', '2026-01-01T00:00:00Z')
		`, "lama_"+row.predictedClass+".jpg", row.predictedClass, row.confidenceLevel); err != nil {
			t.Fatalf("gagal menyiapkan baris lama: %v", err)
		}
	}

	// Pengguna dan feedback lama.
	if _, err := db.Exec(`
		INSERT INTO users (name, email, password_hash, role, created_at)
		VALUES ('Admin Lama', 'lama@uji.local', 'hash', 'admin', '2026-01-01T00:00:00Z')
	`); err != nil {
		t.Fatalf("gagal menyiapkan user lama: %v", err)
	}
	if _, err := db.Exec(`
		INSERT INTO feedback (prediction_id, correct_label, user_note, is_validated_by_expert, created_at)
		VALUES (1, 'cmv', 'catatan lama', 0, '2026-01-02T00:00:00Z')
	`); err != nil {
		t.Fatalf("gagal menyiapkan feedback lama: %v", err)
	}

	before := tableCounts(t, db)
	db.Close()

	// Jalankan seluruh migration termasuk 004 lewat jalur produksi.
	store, err := Open(path, migrationsDir)
	if err != nil {
		t.Fatalf("migration 004 gagal: %v", err)
	}
	defer store.Close()

	after := tableCounts(t, store.DB)

	for table, beforeCount := range before {
		if after[table] < beforeCount {
			t.Errorf("tabel %s kehilangan baris: %d -> %d", table, beforeCount, after[table])
		}
	}
	if after["disease_classes"] != 6 {
		t.Errorf("disease_classes = %d, harusnya tetap 6", after["disease_classes"])
	}
	if after["feedback"] != 1 {
		t.Errorf("feedback lama hilang: %d", after["feedback"])
	}
	if after["users"] != 1 {
		t.Errorf("users hilang: %d", after["users"])
	}

	// Backfill: hanya kelas final yang dipulihkan.
	expectations := map[string]string{
		"lama_cmv.jpg":                  "cmv",
		"lama_brown_spot.jpg":           "brown_spot",
		"lama_unknown.jpg":              "",
		"lama_pvy.jpg":                  "",
		"lama_alternaria_alternata.jpg": "",
	}
	for imagePath, wantModelPrediction := range expectations {
		var modelPrediction sql.NullString
		var resultStatus sql.NullString
		err := store.DB.QueryRow(`
			SELECT model_prediction, result_status FROM prediction_history WHERE image_path = ?
		`, imagePath).Scan(&modelPrediction, &resultStatus)
		if err != nil {
			t.Fatalf("baris %s hilang setelah migration: %v", imagePath, err)
		}

		if modelPrediction.String != wantModelPrediction {
			t.Errorf("%s: model_prediction = %q, harusnya %q", imagePath, modelPrediction.String, wantModelPrediction)
		}
		if !resultStatus.Valid || resultStatus.String == "" {
			t.Errorf("%s: result_status belum terisi", imagePath)
		}
		if resultStatus.String == "unknown" {
			t.Errorf("%s: result_status tidak boleh unknown", imagePath)
		}
	}

	// Aplikasi tetap dapat membaca riwayat setelah migration.
	history, err := store.GetHistory(50)
	if err != nil {
		t.Fatalf("riwayat tidak terbaca setelah migration: %v", err)
	}
	if len(history) != len(legacyRows) {
		t.Errorf("riwayat = %d baris, harusnya %d", len(history), len(legacyRows))
	}

	// Baris lama tidak boleh mendadak punya probabilities karangan.
	for _, item := range history {
		if item.Probabilities != nil {
			t.Errorf("baris lama %d punya probabilities %v, harusnya null", item.ID, item.Probabilities)
		}
	}

	// Feedback lama tetap terbaca meski belum punya kolom Phase 2B.
	feedbackHistory, err := store.GetFeedbackHistory(1)
	if err != nil {
		t.Fatalf("feedback lama tidak terbaca: %v", err)
	}
	if len(feedbackHistory) != 1 {
		t.Fatalf("feedback lama = %d baris, harusnya 1", len(feedbackHistory))
	}
	if feedbackHistory[0].UserNote != "catatan lama" {
		t.Errorf("catatan feedback lama berubah: %q", feedbackHistory[0].UserNote)
	}
	if feedbackHistory[0].VerifiedBy != nil {
		t.Error("feedback lama tidak punya pemverifikasi, harusnya nil")
	}

	// Status dihitung ulang untuk feedback lama yang belum punya kolom status.
	predictions, err := store.GetAdminPredictions(50)
	if err != nil {
		t.Fatalf("gagal membaca daftar admin: %v", err)
	}
	for _, item := range predictions {
		if item.ID == 1 && item.VerificationStatus != VerificationConfirmed {
			t.Errorf("status feedback lama = %q, harusnya dihitung ulang menjadi confirmed", item.VerificationStatus)
		}
	}
}

func tableCounts(t *testing.T, db *sql.DB) map[string]int {
	t.Helper()

	counts := map[string]int{}
	for _, table := range []string{"prediction_history", "feedback", "users", "disease_classes", "medicines"} {
		var value int
		if err := db.QueryRow("SELECT COUNT(*) FROM " + table).Scan(&value); err != nil {
			t.Fatalf("gagal menghitung %s: %v", table, err)
		}
		counts[table] = value
	}
	return counts
}
