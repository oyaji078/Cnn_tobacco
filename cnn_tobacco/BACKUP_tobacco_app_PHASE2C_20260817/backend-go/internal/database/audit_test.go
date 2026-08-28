package database

import (
	"database/sql"
	"os"
	"testing"
)

// Audit read-only terhadap database produksi.
//
// Tidak ikut berjalan pada `go test ./...`; aktif hanya dengan DB_AUDIT=1.
// Semua query di sini SELECT/PRAGMA saja - tidak ada penulisan.
//
//	DB_AUDIT=1 go test ./internal/database -run TestProductionAudit -v
func TestProductionAudit(t *testing.T) {
	if os.Getenv("DB_AUDIT") != "1" {
		t.Skip("audit dilewati; jalankan dengan DB_AUDIT=1")
	}

	path := os.Getenv("DB_AUDIT_PATH")
	if path == "" {
		path = "../../data/app.db"
	}

	// mode=ro memastikan koneksi ini benar-benar tidak dapat menulis.
	db, err := sql.Open("sqlite3", "file:"+path+"?mode=ro")
	if err != nil {
		t.Fatalf("gagal membuka database: %v", err)
	}
	defer db.Close()

	t.Log("== SKEMA TABEL ==")
	for _, table := range []string{"prediction_history", "feedback", "users", "sessions"} {
		rows, err := db.Query("PRAGMA table_info(" + table + ")")
		if err != nil {
			t.Logf("  %s: %v", table, err)
			continue
		}
		t.Logf("  -- %s --", table)
		for rows.Next() {
			var cid, notNull, primaryKey int
			var name, columnType string
			var defaultValue any
			if err := rows.Scan(&cid, &name, &columnType, &notNull, &defaultValue, &primaryKey); err != nil {
				t.Fatalf("scan gagal: %v", err)
			}
			t.Logf("     %-24s %-10s notnull=%d pk=%d", name, columnType, notNull, primaryKey)
		}
		rows.Close()
	}

	t.Log("== JUMLAH BARIS ==")
	counts := map[string]string{
		"prediction_history":         "SELECT COUNT(*) FROM prediction_history",
		"feedback":                   "SELECT COUNT(*) FROM feedback",
		"users":                      "SELECT COUNT(*) FROM users",
		"disease_classes":            "SELECT COUNT(*) FROM disease_classes",
		"schema_migrations":          "SELECT COUNT(*) FROM schema_migrations",
		"history predicted_class=unknown": "SELECT COUNT(*) FROM prediction_history WHERE predicted_class = 'unknown'",
		"history kelas sah":          "SELECT COUNT(*) FROM prediction_history WHERE predicted_class IN ('brown_spot','cmv','frog_eye','healthy','tmv','wildfire')",
	}
	for label, query := range counts {
		var value int
		if err := db.QueryRow(query).Scan(&value); err != nil {
			t.Logf("  %-34s ERROR %v", label, err)
			continue
		}
		t.Logf("  %-34s %d", label, value)
	}

	t.Log("== MIGRATION YANG SUDAH DITERAPKAN ==")
	rows, err := db.Query("SELECT filename FROM schema_migrations ORDER BY filename")
	if err != nil {
		t.Fatalf("gagal membaca schema_migrations: %v", err)
	}
	defer rows.Close()
	for rows.Next() {
		var filename string
		if err := rows.Scan(&filename); err != nil {
			t.Fatalf("scan gagal: %v", err)
		}
		t.Logf("  %s", filename)
	}

	t.Log("== ISI TABEL FEEDBACK ==")
	fbRows, err := db.Query(`
		SELECT id, prediction_id, correct_label, COALESCE(user_note,''),
		       COALESCE(is_validated_by_expert, 0), COALESCE(verified_by_user_id, 0),
		       COALESCE(verification_status, ''), created_at
		FROM feedback ORDER BY id
	`)
	if err != nil {
		t.Logf("  gagal membaca feedback: %v", err)
	} else {
		for fbRows.Next() {
			var id, predictionID, expert, verifiedBy int64
			var label, note, status, createdAt string
			if err := fbRows.Scan(&id, &predictionID, &label, &note, &expert, &verifiedBy, &status, &createdAt); err != nil {
				t.Fatalf("scan gagal: %v", err)
			}
			t.Logf("  id=%d prediction=%d label=%q expert=%d verified_by=%d status=%q created=%s",
				id, predictionID, label, expert, verifiedBy, status, createdAt)
			t.Logf("      note=%q", note)
		}
		fbRows.Close()
	}

	t.Log("== KESIAPAN EVALUASI LAPANGAN (Phase 2C) ==")
	evaluationQueries := []struct {
		label string
		query string
	}{
		{"feedback expert=true", `SELECT COUNT(*) FROM feedback WHERE is_validated_by_expert = 1`},
		{"feedback expert=false", `SELECT COUNT(*) FROM feedback WHERE COALESCE(is_validated_by_expert,0) = 0`},
		{"prediksi punya feedback expert", `
			SELECT COUNT(DISTINCT prediction_id) FROM feedback WHERE is_validated_by_expert = 1`},
		{"prediksi punya model_prediction", `
			SELECT COUNT(*) FROM prediction_history WHERE model_prediction IS NOT NULL AND model_prediction <> ''`},
		{"prediksi punya probabilities", `
			SELECT COUNT(*) FROM prediction_history WHERE probabilities_json IS NOT NULL`},
		{"EVALUABLE 6 kelas", `
			SELECT COUNT(*) FROM prediction_history ph
			JOIN feedback f ON f.prediction_id = ph.id
			WHERE f.id IN (SELECT MAX(id) FROM feedback WHERE is_validated_by_expert = 1 GROUP BY prediction_id)
			  AND ph.model_prediction IN ('brown_spot','cmv','frog_eye','healthy','tmv','wildfire')
			  AND f.correct_label IN ('brown_spot','cmv','frog_eye','healthy','tmv','wildfire')`},
		{"expert out_of_scope", `
			SELECT COUNT(*) FROM feedback f
			WHERE f.id IN (SELECT MAX(id) FROM feedback WHERE is_validated_by_expert = 1 GROUP BY prediction_id)
			  AND f.correct_label = 'out_of_scope'`},
	}
	for _, item := range evaluationQueries {
		var value int
		if err := db.QueryRow(item.query).Scan(&value); err != nil {
			t.Logf("  %-32s ERROR %v", item.label, err)
			continue
		}
		t.Logf("  %-32s %d", item.label, value)
	}

	t.Log("== SEBARAN model_version ==")
	versionRows, err := db.Query(`
		SELECT COALESCE(model_version,''), COUNT(*) FROM prediction_history
		GROUP BY model_version ORDER BY COUNT(*) DESC
	`)
	if err == nil {
		for versionRows.Next() {
			var version string
			var total int
			if err := versionRows.Scan(&version, &total); err != nil {
				t.Fatalf("scan gagal: %v", err)
			}
			t.Logf("  %-34s %d", version, total)
		}
		versionRows.Close()
	}

	t.Log("== SEBARAN correct_label pada feedback ==")
	labelRows, err := db.Query(`
		SELECT correct_label, COALESCE(is_validated_by_expert,0), COUNT(*)
		FROM feedback GROUP BY correct_label, is_validated_by_expert
	`)
	if err == nil {
		for labelRows.Next() {
			var label string
			var expert, total int
			if err := labelRows.Scan(&label, &expert, &total); err != nil {
				t.Fatalf("scan gagal: %v", err)
			}
			t.Logf("  %-18s expert=%d  %d", label, expert, total)
		}
		labelRows.Close()
	}

	t.Log("== KANDIDAT DATA SMOKE TEST ==")
	smokeRows, err := db.Query(`
		SELECT ph.id, ph.image_path, COALESCE(ph.visualization_path, ''), ph.predicted_class, ph.created_at
		FROM prediction_history ph WHERE ph.id = 245
	`)
	if err != nil {
		t.Logf("  gagal: %v", err)
	} else {
		found := false
		for smokeRows.Next() {
			var id int64
			var imagePath, visualizationPath, class, createdAt string
			if err := smokeRows.Scan(&id, &imagePath, &visualizationPath, &class, &createdAt); err != nil {
				t.Fatalf("scan gagal: %v", err)
			}
			found = true
			t.Logf("  prediction 245 ADA: class=%s created=%s", class, createdAt)
			t.Logf("      image_path        = %s", imagePath)
			t.Logf("      visualization_path= %s", visualizationPath)
		}
		smokeRows.Close()
		if !found {
			t.Log("  prediction 245 TIDAK ADA")
		}
	}

	var smokeFeedback int
	if err := db.QueryRow(`SELECT COUNT(*) FROM feedback WHERE prediction_id = 245`).Scan(&smokeFeedback); err == nil {
		t.Logf("  feedback terkait prediction 245: %d", smokeFeedback)
	}
	var otherFeedback int
	if err := db.QueryRow(`
		SELECT COUNT(*) FROM feedback
		WHERE prediction_id = 245 AND user_note NOT LIKE 'SMOKE TEST Phase 2B%'
	`).Scan(&otherFeedback); err == nil {
		t.Logf("  feedback prediction 245 yang BUKAN smoke test: %d", otherFeedback)
	}
	// Berkas gambar yang dipakai bersama baris lain tidak boleh ikut terhapus.
	var sharedImage int
	if err := db.QueryRow(`
		SELECT COUNT(*) FROM prediction_history
		WHERE id <> 245 AND image_path = (SELECT image_path FROM prediction_history WHERE id = 245)
	`).Scan(&sharedImage); err == nil {
		t.Logf("  baris lain memakai image_path yang sama: %d", sharedImage)
	}

	t.Log("== SEBARAN predicted_class ==")
	classRows, err := db.Query(`
		SELECT COALESCE(predicted_class,''), COUNT(*)
		FROM prediction_history GROUP BY predicted_class ORDER BY COUNT(*) DESC
	`)
	if err != nil {
		t.Fatalf("gagal membaca predicted_class: %v", err)
	}
	for classRows.Next() {
		var class string
		var total int
		if err := classRows.Scan(&class, &total); err != nil {
			t.Fatalf("scan gagal: %v", err)
		}
		t.Logf("  %-28s %d", class, total)
	}
	classRows.Close()

	t.Log("== SEBARAN confidence_level ==")
	levelRows, err := db.Query("SELECT COALESCE(confidence_level,''), COUNT(*) FROM prediction_history GROUP BY confidence_level")
	if err != nil {
		t.Fatalf("gagal membaca confidence_level: %v", err)
	}
	defer levelRows.Close()
	for levelRows.Next() {
		var level string
		var total int
		if err := levelRows.Scan(&level, &total); err != nil {
			t.Fatalf("scan gagal: %v", err)
		}
		t.Logf("  %-10s %d", level, total)
	}
}
