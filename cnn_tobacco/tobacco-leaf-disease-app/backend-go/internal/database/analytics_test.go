package database

import (
	"testing"
	"time"
)

// Grafik dashboard hanya boleh menggambarkan keluaran model enam kelas yang
// aktif. Baris riwayat lama berasal dari mekanisme dan bahkan model yang
// berbeda, sehingga menampilkannya membuat dashboard salah dibaca.

// insertLegacyRow meniru baris riwayat sebelum Phase 2B: model_prediction
// masih kosong karena kelas aslinya tidak tersimpan.
func insertLegacyRow(t *testing.T, store *Store, predictedClass string, confidenceLevel string) {
	t.Helper()

	_, err := store.DB.Exec(`
		INSERT INTO prediction_history (image_path, predicted_class, confidence, confidence_level, model_version, created_at)
		VALUES (?, ?, 0.7, ?, 'model-lama', ?)
	`, "lama_"+predictedClass+".jpg", predictedClass, confidenceLevel, time.Now().UTC().Format(time.RFC3339))
	if err != nil {
		t.Fatalf("gagal menyiapkan baris lama: %v", err)
	}
}

func TestAnalyticsExcludesLegacyClasses(t *testing.T) {
	store, _ := openTestStore(t)

	// Keluaran model sekarang.
	insertTestPrediction(t, store, "cmv")
	insertTestPrediction(t, store, "cmv")
	insertTestPrediction(t, store, "wildfire")

	// Baris lama: hasil "unknown" dan nama taksonomi 16 kelas.
	insertLegacyRow(t, store, "unknown", "low")
	insertLegacyRow(t, store, "pvy", "high")
	insertLegacyRow(t, store, "black_shank", "high")
	insertLegacyRow(t, store, "alternaria_alternata", "medium")

	analytics, err := store.GetAnalytics(30)
	if err != nil {
		t.Fatalf("gagal membaca analytics: %v", err)
	}

	if analytics.Total != 3 {
		t.Errorf("total = %d, harusnya 3 (hanya keluaran model enam kelas)", analytics.Total)
	}
	if analytics.ExcludedLegacy != 4 {
		t.Errorf("excluded_legacy = %d, harusnya 4", analytics.ExcludedLegacy)
	}

	// Nama kelas lama tidak boleh muncul sama sekali pada distribusi kelas.
	terlarang := map[string]bool{
		"unknown": true, "pvy": true, "black_shank": true,
		"alternaria_alternata": true, "cercospora_nicotianae": true,
		"anthracnose": true, "target_spot": true, "nematodes": true,
	}
	sah := map[string]bool{
		"brown_spot": true, "cmv": true, "frog_eye": true,
		"healthy": true, "tmv": true, "wildfire": true,
	}

	totalKelas := int64(0)
	for _, item := range analytics.Classes {
		if terlarang[item.ClassName] {
			t.Errorf("kelas lama %q masih muncul di distribusi kelas", item.ClassName)
		}
		if !sah[item.ClassName] {
			t.Errorf("kelas %q bukan salah satu dari enam kelas model", item.ClassName)
		}
		totalKelas += item.Total
	}
	if totalKelas != 3 {
		t.Errorf("jumlah pada distribusi kelas = %d, harusnya 3", totalKelas)
	}

	// Grafik tingkat keyakinan juga tidak boleh menghitung baris lama.
	totalLevel := int64(0)
	for _, item := range analytics.ConfidenceLevels {
		totalLevel += item.Total
	}
	if totalLevel != 3 {
		t.Errorf("jumlah pada grafik keyakinan = %d, harusnya 3", totalLevel)
	}

	// Begitu pula tren harian.
	totalDaily := int64(0)
	for _, item := range analytics.Daily {
		totalDaily += item.Total
	}
	if totalDaily != 3 {
		t.Errorf("jumlah pada tren harian = %d, harusnya 3", totalDaily)
	}
}

// Database yang hanya berisi baris lama harus menghasilkan grafik kosong,
// bukan grafik berisi kelas yang tidak dikenal model.
func TestAnalyticsWithOnlyLegacyRows(t *testing.T) {
	store, _ := openTestStore(t)

	insertLegacyRow(t, store, "unknown", "low")
	insertLegacyRow(t, store, "pvy", "high")

	analytics, err := store.GetAnalytics(30)
	if err != nil {
		t.Fatalf("gagal: %v", err)
	}

	if analytics.Total != 0 {
		t.Errorf("total = %d, harusnya 0", analytics.Total)
	}
	if analytics.ExcludedLegacy != 2 {
		t.Errorf("excluded_legacy = %d, harusnya 2", analytics.ExcludedLegacy)
	}
	if len(analytics.Classes) != 0 {
		t.Errorf("distribusi kelas harus kosong, dapat %d entri", len(analytics.Classes))
	}
	// Segmen tingkat keyakinan tetap ada strukturnya, tetapi seluruhnya nol.
	for _, item := range analytics.ConfidenceLevels {
		if item.Total != 0 {
			t.Errorf("level %q = %d, harusnya 0", item.Level, item.Total)
		}
	}
}

// Prediksi baru harus langsung ikut terhitung.
func TestAnalyticsCountsNewPredictions(t *testing.T) {
	store, _ := openTestStore(t)

	for _, class := range []string{"brown_spot", "cmv", "frog_eye", "healthy", "tmv", "wildfire"} {
		insertTestPrediction(t, store, class)
	}

	analytics, err := store.GetAnalytics(30)
	if err != nil {
		t.Fatalf("gagal: %v", err)
	}

	if analytics.Total != 6 {
		t.Errorf("total = %d, harusnya 6", analytics.Total)
	}
	if len(analytics.Classes) != 6 {
		t.Errorf("distribusi kelas = %d entri, harusnya 6", len(analytics.Classes))
	}
	if analytics.ExcludedLegacy != 0 {
		t.Errorf("excluded_legacy = %d, harusnya 0", analytics.ExcludedLegacy)
	}
}
