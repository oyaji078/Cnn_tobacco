package database

import (
	"os"
	"testing"

	"tobacco-leaf-disease-app/backend-go/internal/metrics"
)

// Perhitungan metrik lapangan terhadap database produksi, READ-ONLY.
//
// Tidak ikut berjalan pada `go test ./...`; aktif hanya dengan DB_AUDIT=1.
// Test ini menjalankan jalur yang sama persis dengan endpoint admin
// (GetFieldEvaluationSamples -> metrics.Compute), sehingga angka yang keluar
// adalah angka yang akan dilihat admin - tanpa perlu sesi login dan tanpa
// menulis apa pun ke database.
//
//	DB_AUDIT=1 go test ./internal/database -run TestProductionFieldMetrics -v
func TestProductionFieldMetrics(t *testing.T) {
	if os.Getenv("DB_AUDIT") != "1" {
		t.Skip("audit dilewati; jalankan dengan DB_AUDIT=1")
	}

	path := os.Getenv("DB_AUDIT_PATH")
	if path == "" {
		path = "../../data/app.db"
	}
	modelVersion := os.Getenv("DB_AUDIT_MODEL_VERSION")
	if modelVersion == "" {
		modelVersion = "efficientnetv2b0-snapshot-v1"
	}

	// Dibuka lewat Store agar jalurnya sama dengan aplikasi. Migration sudah
	// tercatat diterapkan, jadi tidak ada perubahan skema yang terjadi di sini.
	store, err := Open(path, "../../migrations")
	if err != nil {
		t.Fatalf("gagal membuka database: %v", err)
	}
	defer store.Close()

	summary, err := store.GetFieldEvaluationSummary()
	if err != nil {
		t.Fatalf("gagal membaca ringkasan: %v", err)
	}

	samples, err := store.GetFieldEvaluationSamples(modelVersion)
	if err != nil {
		t.Fatalf("gagal membaca sampel: %v", err)
	}

	report := metrics.Compute(toSamples(samples), 20)

	t.Log("== METRIK LAPANGAN PRODUKSI ==")
	t.Logf("  model_version              : %s", modelVersion)
	t.Logf("  prediction_history         : %d", summary.PredictionCount)
	t.Logf("  feedback (semua)           : %d", summary.FeedbackCount)
	t.Logf("  feedback expert=true       : %d", summary.ExpertFeedbackCount)
	t.Logf("  prediksi berlabel ahli     : %d", summary.ExpertVerifiedPredictions)
	t.Logf("  sampel dapat dievaluasi    : %d", report.SampleCount)
	t.Logf("  out_of_scope               : %d", report.OutOfScopeCount)
	t.Logf("  accuracy                   : %s", formatOptional(report.Accuracy))
	t.Logf("  macro f1                   : %s", formatOptional(report.Macro.F1))
	t.Logf("  penyakit terbaca sehat     : %d", report.DiseaseAsHealthy.Total)
	t.Logf("  sehat terbaca penyakit     : %d", report.HealthyAsDisease)
	t.Logf("  evaluation_status          : %s", report.EvaluationStatus)

	// Konsistensi: sampel yang dievaluasi tidak mungkin lebih banyak daripada
	// prediksi yang punya label ahli.
	if report.SampleCount+report.OutOfScopeCount > summary.ExpertVerifiedPredictions {
		t.Errorf("sampel evaluasi (%d + %d) melebihi prediksi berlabel ahli (%d)",
			report.SampleCount, report.OutOfScopeCount, summary.ExpertVerifiedPredictions)
	}
	// Tanpa sampel, metrik wajib null - bukan nol.
	if report.SampleCount == 0 {
		if report.Accuracy != nil {
			t.Errorf("accuracy = %v padahal tidak ada sampel; harus null", *report.Accuracy)
		}
		if report.EvaluationStatus != metrics.StatusNoData {
			t.Errorf("evaluation_status = %q, harusnya no_data", report.EvaluationStatus)
		}
		t.Log("  -> belum ada data terverifikasi ahli; ini hasil yang benar, bukan kegagalan")
	}
}

func toSamples(samples []FieldSample) []metrics.Sample {
	result := make([]metrics.Sample, 0, len(samples))
	for _, item := range samples {
		result = append(result, metrics.Sample{Actual: item.ActualLabel, Predicted: item.ModelPrediction})
	}
	return result
}

func formatOptional(value *float64) string {
	if value == nil {
		return "null (tidak dapat dihitung)"
	}
	return formatFloat(*value)
}

func formatFloat(value float64) string {
	const digits = "0123456789"
	whole := int(value * 10000)
	if whole == 0 {
		return "0.0000"
	}
	buffer := []byte{}
	for whole > 0 {
		buffer = append([]byte{digits[whole%10]}, buffer...)
		whole /= 10
	}
	for len(buffer) < 5 {
		buffer = append([]byte{'0'}, buffer...)
	}
	return string(buffer[:len(buffer)-4]) + "." + string(buffer[len(buffer)-4:])
}
