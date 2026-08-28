package database

import (
	"os"
	"testing"
)

// Pemeriksaan read-only terhadap grafik dashboard pada database produksi.
//
// Tidak ikut berjalan pada `go test ./...`; aktif hanya dengan DB_AUDIT=1.
// Menjalankan jalur yang sama dengan endpoint analytics, sehingga yang tampil
// di sini adalah persis yang akan dilihat admin.
//
//	DB_AUDIT=1 go test ./internal/database -run TestProductionAnalytics -v
func TestProductionAnalytics(t *testing.T) {
	if os.Getenv("DB_AUDIT") != "1" {
		t.Skip("audit dilewati; jalankan dengan DB_AUDIT=1")
	}

	path := os.Getenv("DB_AUDIT_PATH")
	if path == "" {
		path = "../../data/app.db"
	}

	store, err := Open(path, "../../migrations")
	if err != nil {
		t.Fatalf("gagal membuka database: %v", err)
	}
	defer store.Close()

	analytics, err := store.GetAnalytics(365)
	if err != nil {
		t.Fatalf("gagal membaca analytics: %v", err)
	}

	t.Log("== GRAFIK DASHBOARD (365 hari) ==")
	t.Logf("  hasil dihitung        : %d", analytics.Total)
	t.Logf("  hasil lama dikecualikan: %d", analytics.ExcludedLegacy)
	t.Log("  distribusi kelas:")

	valid := map[string]bool{
		"brown_spot": true, "cmv": true, "frog_eye": true,
		"healthy": true, "tmv": true, "wildfire": true,
	}
	var totalKelas int64
	for _, item := range analytics.Classes {
		t.Logf("    %-12s %-28s %d", item.ClassName, item.DisplayName, item.Total)
		if !valid[item.ClassName] {
			t.Errorf("kelas %q bukan salah satu dari enam kelas model", item.ClassName)
		}
		totalKelas += item.Total
	}
	if totalKelas != analytics.Total {
		t.Errorf("jumlah distribusi kelas (%d) tidak sama dengan total (%d)", totalKelas, analytics.Total)
	}

	t.Log("  tingkat keyakinan:")
	var totalLevel int64
	for _, item := range analytics.ConfidenceLevels {
		t.Logf("    %-8s %d", item.Level, item.Total)
		totalLevel += item.Total
	}
	if totalLevel != analytics.Total {
		t.Errorf("jumlah grafik keyakinan (%d) tidak sama dengan total (%d)", totalLevel, analytics.Total)
	}
}
