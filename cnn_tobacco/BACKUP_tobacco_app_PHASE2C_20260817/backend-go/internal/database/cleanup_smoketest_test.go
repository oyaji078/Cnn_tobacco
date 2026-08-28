package database

import (
	"database/sql"
	"os"
	"strconv"
	"testing"
)

// Pembersihan data smoke test dari database produksi.
//
// TIDAK ikut berjalan pada `go test ./...`. Harus dinyalakan dengan dua
// variabel sekaligus, dan id prediksinya wajib disebut eksplisit:
//
//	SMOKE_CLEANUP=1 SMOKE_PREDICTION_ID=245 go test ./internal/database \
//	    -run TestCleanupSmokeTestData -v
//
// Seluruh penghapusan berjalan dalam satu transaksi dan dibatalkan kalau ada
// SATU saja prasyarat yang tidak terpenuhi. Prasyaratnya sengaja ketat supaya
// perkakas ini tidak dapat dipakai menghapus data pengguna:
//
//  1. baris prediksi dengan id tersebut harus ada
//  2. SELURUH feedback yang menempel padanya harus bercatatan smoke test
//  3. tidak boleh ada baris lain yang memakai berkas gambar yang sama
//
// Berkas gambar dan visualisasinya dihapus terakhir, hanya setelah transaksi
// database berhasil.
func TestCleanupSmokeTestData(t *testing.T) {
	if os.Getenv("SMOKE_CLEANUP") != "1" {
		t.Skip("pembersihan dilewati; jalankan dengan SMOKE_CLEANUP=1")
	}

	rawID := os.Getenv("SMOKE_PREDICTION_ID")
	if rawID == "" {
		t.Fatal("SMOKE_PREDICTION_ID wajib diisi secara eksplisit")
	}
	predictionID, err := strconv.ParseInt(rawID, 10, 64)
	if err != nil || predictionID <= 0 {
		t.Fatalf("SMOKE_PREDICTION_ID tidak valid: %q", rawID)
	}

	const smokeNotePrefix = "SMOKE TEST Phase 2B"

	path := os.Getenv("DB_AUDIT_PATH")
	if path == "" {
		path = "../../data/app.db"
	}

	db, err := sql.Open("sqlite3", path)
	if err != nil {
		t.Fatalf("gagal membuka database: %v", err)
	}
	defer db.Close()

	countBefore := func(table string) int {
		var value int
		if err := db.QueryRow("SELECT COUNT(*) FROM " + table).Scan(&value); err != nil {
			t.Fatalf("gagal menghitung %s: %v", table, err)
		}
		return value
	}

	predictionsBefore := countBefore("prediction_history")
	feedbackBefore := countBefore("feedback")
	t.Logf("SEBELUM: prediction_history=%d feedback=%d", predictionsBefore, feedbackBefore)

	// --- Prasyarat 1: baris prediksi ada ---
	var imagePath, visualizationPath string
	err = db.QueryRow(`
		SELECT image_path, COALESCE(visualization_path, '')
		FROM prediction_history WHERE id = ?
	`, predictionID).Scan(&imagePath, &visualizationPath)
	if err != nil {
		t.Fatalf("prediksi %d tidak ditemukan, pembersihan dibatalkan: %v", predictionID, err)
	}

	// --- Prasyarat 2: seluruh feedback terkait adalah smoke test ---
	var totalFeedback, smokeFeedback int
	if err := db.QueryRow(`SELECT COUNT(*) FROM feedback WHERE prediction_id = ?`, predictionID).Scan(&totalFeedback); err != nil {
		t.Fatalf("gagal menghitung feedback: %v", err)
	}
	if err := db.QueryRow(`
		SELECT COUNT(*) FROM feedback WHERE prediction_id = ? AND user_note LIKE ?
	`, predictionID, smokeNotePrefix+"%").Scan(&smokeFeedback); err != nil {
		t.Fatalf("gagal menghitung feedback smoke test: %v", err)
	}
	if totalFeedback != smokeFeedback {
		t.Fatalf("prediksi %d punya %d feedback tetapi hanya %d bercatatan smoke test; "+
			"ada penilaian pengguna di sana, pembersihan DIBATALKAN", predictionID, totalFeedback, smokeFeedback)
	}

	// --- Prasyarat 3: berkas gambar tidak dipakai baris lain ---
	var sharedImage int
	if err := db.QueryRow(`
		SELECT COUNT(*) FROM prediction_history WHERE id <> ? AND image_path = ?
	`, predictionID, imagePath).Scan(&sharedImage); err != nil {
		t.Fatalf("gagal memeriksa pemakaian berkas: %v", err)
	}
	if sharedImage != 0 {
		t.Fatalf("berkas %s juga dipakai %d baris lain, pembersihan DIBATALKAN", imagePath, sharedImage)
	}

	t.Logf("prasyarat terpenuhi: %d feedback smoke test, berkas tidak dipakai baris lain", smokeFeedback)

	// --- Penghapusan dalam satu transaksi ---
	tx, err := db.Begin()
	if err != nil {
		t.Fatalf("gagal memulai transaksi: %v", err)
	}

	feedbackResult, err := tx.Exec(`
		DELETE FROM feedback WHERE prediction_id = ? AND user_note LIKE ?
	`, predictionID, smokeNotePrefix+"%")
	if err != nil {
		tx.Rollback()
		t.Fatalf("gagal menghapus feedback: %v", err)
	}
	feedbackDeleted, _ := feedbackResult.RowsAffected()

	predictionResult, err := tx.Exec(`DELETE FROM prediction_history WHERE id = ?`, predictionID)
	if err != nil {
		tx.Rollback()
		t.Fatalf("gagal menghapus prediksi: %v", err)
	}
	predictionDeleted, _ := predictionResult.RowsAffected()

	// Hanya satu baris prediksi dan feedback smoke test yang boleh terhapus.
	if predictionDeleted != 1 || feedbackDeleted != int64(smokeFeedback) {
		tx.Rollback()
		t.Fatalf("jumlah baris terhapus tidak sesuai (prediksi %d, feedback %d), transaksi dibatalkan",
			predictionDeleted, feedbackDeleted)
	}

	if err := tx.Commit(); err != nil {
		t.Fatalf("gagal commit: %v", err)
	}
	t.Logf("terhapus: %d prediksi, %d feedback", predictionDeleted, feedbackDeleted)

	// --- Berkas, setelah database bersih ---
	for _, file := range []struct {
		label string
		path  string
	}{
		{"gambar", filesystemPath(imagePath)},
		{"visualisasi", filesystemPath(visualizationPath)},
	} {
		if file.path == "" {
			continue
		}
		if err := os.Remove(file.path); err != nil {
			t.Logf("berkas %s tidak dihapus (%s): %v", file.label, file.path, err)
			continue
		}
		t.Logf("berkas %s dihapus: %s", file.label, file.path)
	}

	predictionsAfter := countBefore("prediction_history")
	feedbackAfter := countBefore("feedback")
	t.Logf("SESUDAH: prediction_history=%d feedback=%d", predictionsAfter, feedbackAfter)

	// --- Data pengguna harus tetap utuh ---
	var userFeedback int
	if err := db.QueryRow(`SELECT COUNT(*) FROM feedback WHERE prediction_id = 237`).Scan(&userFeedback); err != nil {
		t.Fatalf("gagal memeriksa feedback pengguna: %v", err)
	}
	if userFeedback != 2 {
		t.Errorf("feedback pengguna pada prediksi 237 = %d, harusnya tetap 2", userFeedback)
	}
	var prediction237 int
	if err := db.QueryRow(`SELECT COUNT(*) FROM prediction_history WHERE id = 237`).Scan(&prediction237); err != nil {
		t.Fatalf("gagal memeriksa prediksi 237: %v", err)
	}
	if prediction237 != 1 {
		t.Error("prediksi 237 milik pengguna hilang")
	}
	t.Log("data pengguna (prediksi 237 dan 2 feedback-nya) tetap utuh")
}

// filesystemPath menyeragamkan path tersimpan menjadi path relatif terhadap
// direktori kerja backend. image_path memakai pemisah Windows, sedangkan
// visualization_path berupa URL /storage/...
func filesystemPath(stored string) string {
	if stored == "" {
		return ""
	}
	normalized := stored
	for i := 0; i < len(normalized); i++ {
		if normalized[i] == '\\' {
			normalized = normalized[:i] + "/" + normalized[i+1:]
		}
	}
	if len(normalized) > 0 && normalized[0] == '/' {
		normalized = normalized[1:]
	}
	return "../../" + normalized
}
