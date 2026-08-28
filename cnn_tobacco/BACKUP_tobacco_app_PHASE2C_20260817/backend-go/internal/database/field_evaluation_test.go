package database

import (
	"testing"
)

// Penyaringan sampel evaluasi lapangan. Salah di sini berarti seluruh angka
// metrik ikut salah, jadi setiap aturannya diuji terpisah.

func insertPredictionWithVersion(t *testing.T, store *Store, modelPrediction, modelVersion string) int64 {
	t.Helper()

	id, err := store.InsertPrediction(PredictionRecord{
		ImagePath:         "storage/uploaded_images/" + modelPrediction + ".jpg",
		PredictedClass:    modelPrediction,
		ModelPrediction:   modelPrediction,
		Confidence:        0.88,
		ConfidenceLevel:   "high",
		ResultStatus:      "high_confidence",
		ProbabilitiesJSON: `[0.02,0.88,0.04,0.03,0.02,0.01]`,
		UncertaintyJSON:   `{"top1":0.88,"top2":0.04,"margin":0.84,"entropy":0.5,"normalized_entropy":0.28}`,
		ModelVersion:      modelVersion,
	})
	if err != nil {
		t.Fatalf("gagal menyimpan prediksi: %v", err)
	}
	return id
}

// Aturan inti: hanya feedback berlabel ahli yang boleh masuk evaluasi.
func TestFieldSamplesOnlyIncludeExpertVerified(t *testing.T) {
	store, _ := openTestStore(t)
	adminID := insertTestAdmin(t, store)

	// A: tinjauan admin biasa, bukan ahli -> tidak boleh masuk.
	adminOnly := insertPredictionWithVersion(t, store, "cmv", "test-model")
	if _, err := store.InsertFeedback(FeedbackInput{
		PredictionID: adminOnly, CorrectLabel: "brown_spot", VerifiedByUserID: adminID,
	}); err != nil {
		t.Fatalf("gagal: %v", err)
	}

	// B: berlabel ahli -> masuk.
	expertVerified := insertPredictionWithVersion(t, store, "tmv", "test-model")
	if _, err := store.InsertFeedback(FeedbackInput{
		PredictionID: expertVerified, CorrectLabel: "tmv",
		IsValidatedByExpert: true, VerifiedByUserID: adminID,
	}); err != nil {
		t.Fatalf("gagal: %v", err)
	}

	// C: berlabel ahli tetapi di luar enam kelas -> tetap terbawa, nanti
	// dipisahkan package metrics sebagai out_of_scope.
	outOfScope := insertPredictionWithVersion(t, store, "wildfire", "test-model")
	if _, err := store.InsertFeedback(FeedbackInput{
		PredictionID: outOfScope, CorrectLabel: "out_of_scope",
		IsValidatedByExpert: true, VerifiedByUserID: adminID,
	}); err != nil {
		t.Fatalf("gagal: %v", err)
	}

	// D: baris lama tanpa model_prediction -> dikecualikan walau berlabel ahli.
	result, err := store.DB.Exec(`
		INSERT INTO prediction_history (image_path, predicted_class, confidence, confidence_level, model_version, created_at)
		VALUES ('lama.jpg', 'unknown', 0.4, 'low', 'test-model', '2026-01-01T00:00:00Z')
	`)
	if err != nil {
		t.Fatalf("gagal menyiapkan baris lama: %v", err)
	}
	legacyID, _ := result.LastInsertId()
	if _, err := store.InsertFeedback(FeedbackInput{
		PredictionID: legacyID, CorrectLabel: "cmv",
		IsValidatedByExpert: true, VerifiedByUserID: adminID,
	}); err != nil {
		t.Fatalf("gagal: %v", err)
	}

	// E: tanpa feedback sama sekali -> tidak masuk.
	insertPredictionWithVersion(t, store, "healthy", "test-model")

	samples, err := store.GetFieldEvaluationSamples("test-model")
	if err != nil {
		t.Fatalf("gagal mengambil sampel: %v", err)
	}

	included := map[int64]FieldSample{}
	for _, item := range samples {
		included[item.PredictionID] = item
	}

	if _, ok := included[adminOnly]; ok {
		t.Error("tinjauan admin biasa tidak boleh masuk evaluasi lapangan")
	}
	if _, ok := included[expertVerified]; !ok {
		t.Error("sampel berlabel ahli harus masuk")
	}
	if _, ok := included[outOfScope]; !ok {
		t.Error("sampel out_of_scope berlabel ahli harus terbawa untuk dihitung terpisah")
	}
	if _, ok := included[legacyID]; ok {
		t.Error("baris lama tanpa model_prediction harus dikecualikan")
	}
	if len(samples) != 2 {
		t.Errorf("jumlah sampel = %d, harusnya 2", len(samples))
	}

	// Probabilities ikut terbawa untuk keperluan ekspor.
	if len(included[expertVerified].Probabilities) != 6 {
		t.Errorf("probabilities = %d nilai, harusnya 6", len(included[expertVerified].Probabilities))
	}
}

// Label ahli tidak boleh digeser oleh tinjauan admin biasa yang datang
// belakangan.
func TestLatestExpertFeedbackIgnoresLaterNonExpert(t *testing.T) {
	store, _ := openTestStore(t)
	adminID := insertTestAdmin(t, store)
	predictionID := insertPredictionWithVersion(t, store, "cmv", "test-model")

	// 1. Ahli menilai: cmv.
	if _, err := store.InsertFeedback(FeedbackInput{
		PredictionID: predictionID, CorrectLabel: "cmv",
		IsValidatedByExpert: true, VerifiedByUserID: adminID,
	}); err != nil {
		t.Fatalf("gagal: %v", err)
	}

	// 2. Admin biasa menilai berbeda SETELAHNYA: tmv.
	if _, err := store.InsertFeedback(FeedbackInput{
		PredictionID: predictionID, CorrectLabel: "tmv",
		IsValidatedByExpert: false, VerifiedByUserID: adminID,
	}); err != nil {
		t.Fatalf("gagal: %v", err)
	}

	samples, err := store.GetFieldEvaluationSamples("test-model")
	if err != nil {
		t.Fatalf("gagal mengambil sampel: %v", err)
	}
	if len(samples) != 1 {
		t.Fatalf("sampel = %d, harusnya 1", len(samples))
	}
	if samples[0].ActualLabel != "cmv" {
		t.Errorf("label aktual = %q, harusnya tetap cmv dari penilaian ahli", samples[0].ActualLabel)
	}

	// 3. Ahli menilai ulang: frog_eye. Ini yang berlaku sekarang.
	if _, err := store.InsertFeedback(FeedbackInput{
		PredictionID: predictionID, CorrectLabel: "frog_eye",
		IsValidatedByExpert: true, VerifiedByUserID: adminID,
	}); err != nil {
		t.Fatalf("gagal: %v", err)
	}

	samples, err = store.GetFieldEvaluationSamples("test-model")
	if err != nil {
		t.Fatalf("gagal mengambil sampel: %v", err)
	}
	if len(samples) != 1 {
		t.Fatalf("sampel = %d, harusnya tetap 1", len(samples))
	}
	if samples[0].ActualLabel != "frog_eye" {
		t.Errorf("label aktual = %q, harusnya frog_eye dari penilaian ahli terbaru", samples[0].ActualLabel)
	}

	// Seluruh jejak tetap tersimpan.
	history, err := store.GetFeedbackHistory(predictionID)
	if err != nil {
		t.Fatalf("gagal membaca jejak: %v", err)
	}
	if len(history) != 3 {
		t.Errorf("jejak verifikasi = %d baris, harusnya 3", len(history))
	}
}

// Metrik model berbeda tidak boleh tercampur.
func TestFieldSamplesFilteredByModelVersion(t *testing.T) {
	store, _ := openTestStore(t)
	adminID := insertTestAdmin(t, store)

	current := insertPredictionWithVersion(t, store, "cmv", "efficientnetv2b0-snapshot-v1")
	older := insertPredictionWithVersion(t, store, "tmv", "model-lama")

	for _, id := range []int64{current, older} {
		if _, err := store.InsertFeedback(FeedbackInput{
			PredictionID: id, CorrectLabel: "cmv",
			IsValidatedByExpert: true, VerifiedByUserID: adminID,
		}); err != nil {
			t.Fatalf("gagal: %v", err)
		}
	}

	samples, err := store.GetFieldEvaluationSamples("efficientnetv2b0-snapshot-v1")
	if err != nil {
		t.Fatalf("gagal: %v", err)
	}
	if len(samples) != 1 || samples[0].PredictionID != current {
		t.Errorf("penyaringan versi model gagal, dapat %d sampel", len(samples))
	}

	// Versi kosong berarti seluruh versi.
	all, err := store.GetFieldEvaluationSamples("")
	if err != nil {
		t.Fatalf("gagal: %v", err)
	}
	if len(all) != 2 {
		t.Errorf("tanpa filter versi = %d sampel, harusnya 2", len(all))
	}
}

func TestFieldEvaluationSummaryCountsDistinctPredictions(t *testing.T) {
	store, _ := openTestStore(t)
	adminID := insertTestAdmin(t, store)
	predictionID := insertPredictionWithVersion(t, store, "cmv", "test-model")

	// Dua verifikasi ahli pada prediksi yang SAMA.
	for _, label := range []string{"cmv", "brown_spot"} {
		if _, err := store.InsertFeedback(FeedbackInput{
			PredictionID: predictionID, CorrectLabel: label,
			IsValidatedByExpert: true, VerifiedByUserID: adminID,
		}); err != nil {
			t.Fatalf("gagal: %v", err)
		}
	}

	summary, err := store.GetFieldEvaluationSummary()
	if err != nil {
		t.Fatalf("gagal: %v", err)
	}
	if summary.ExpertFeedbackCount != 2 {
		t.Errorf("expert_feedback_count = %d, harusnya 2", summary.ExpertFeedbackCount)
	}
	// Satu prediksi tetap satu sampel, berapa pun kali diverifikasi.
	if summary.ExpertVerifiedPredictions != 1 {
		t.Errorf("expert_verified_predictions = %d, harusnya 1", summary.ExpertVerifiedPredictions)
	}
}

// Database kosong tidak boleh membuat pengambilan sampel gagal.
func TestFieldSamplesEmptyDatabase(t *testing.T) {
	store, _ := openTestStore(t)

	samples, err := store.GetFieldEvaluationSamples("test-model")
	if err != nil {
		t.Fatalf("gagal: %v", err)
	}
	if len(samples) != 0 {
		t.Errorf("sampel = %d, harusnya 0", len(samples))
	}

	latest, err := store.GetLatestExpertFeedbackByPrediction()
	if err != nil {
		t.Fatalf("gagal: %v", err)
	}
	if len(latest) != 0 {
		t.Errorf("feedback ahli = %d, harusnya 0", len(latest))
	}
}
