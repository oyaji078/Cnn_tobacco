package database

import (
	"path/filepath"
	"testing"
)

// Seluruh test memakai database sementara. app.db produksi tidak pernah
// disentuh.

const migrationsDir = "../../migrations"

func openTestStore(t *testing.T) (*Store, string) {
	t.Helper()

	path := filepath.Join(t.TempDir(), "test.db")
	store, err := Open(path, migrationsDir)
	if err != nil {
		t.Skipf("database uji tidak dapat dibuka (butuh sqlite/cgo): %v", err)
	}
	t.Cleanup(func() { store.Close() })
	return store, path
}

func insertTestPrediction(t *testing.T, store *Store, modelPrediction string) int64 {
	t.Helper()

	id, err := store.InsertPrediction(PredictionRecord{
		ImagePath:         "storage/uploaded_images/uji.jpg",
		VisualizationPath: "/storage/visualizations/uji.png",
		PredictedClass:    modelPrediction,
		ModelPrediction:   modelPrediction,
		Confidence:        0.91,
		ConfidenceLevel:   "high",
		ResultStatus:      "high_confidence",
		ProbabilitiesJSON: `[0.02,0.91,0.03,0.02,0.01,0.01]`,
		UncertaintyJSON:   `{"top1":0.91,"top2":0.03,"margin":0.88,"entropy":0.42,"normalized_entropy":0.23}`,
		ModelVersion:      "test-model",
	})
	if err != nil {
		t.Fatalf("gagal menyimpan prediksi uji: %v", err)
	}
	return id
}

func insertTestAdmin(t *testing.T, store *Store) int64 {
	t.Helper()

	id, err := store.CreateUser("Administrator", "admin@uji.local", "hash-uji", "admin")
	if err != nil {
		t.Fatalf("gagal membuat admin uji: %v", err)
	}
	return id
}

// --------------------------------------------------------------------------
// Penyimpanan prediksi
// --------------------------------------------------------------------------

func TestPredictionStoresModelPredictionAndProbabilities(t *testing.T) {
	store, _ := openTestStore(t)
	id := insertTestPrediction(t, store, "cmv")

	prediction, err := store.GetPrediction(id)
	if err != nil {
		t.Fatalf("gagal membaca prediksi: %v", err)
	}

	if prediction.ModelPrediction != "cmv" {
		t.Errorf("model_prediction = %q, harusnya cmv", prediction.ModelPrediction)
	}
	if len(prediction.Probabilities) != 6 {
		t.Fatalf("probabilities tersimpan %d nilai, harusnya 6", len(prediction.Probabilities))
	}
	if prediction.Probabilities[1] != 0.91 {
		t.Errorf("probabilitas index 1 = %v, harusnya 0.91", prediction.Probabilities[1])
	}
	if len(prediction.Uncertainty) == 0 {
		t.Error("uncertainty tidak tersimpan")
	}
	if prediction.LegacyPredictionUnrecoverable {
		t.Error("prediksi baru tidak boleh ditandai legacy")
	}
}

// Baris lama tanpa kolom Phase 2B tidak boleh membuat pembacaan gagal.
func TestLegacyRowWithoutProbabilitiesIsSafe(t *testing.T) {
	store, _ := openTestStore(t)

	_, err := store.DB.Exec(`
		INSERT INTO prediction_history (image_path, predicted_class, confidence, confidence_level, model_version, created_at)
		VALUES ('lama.jpg', 'unknown', 0.42, 'low', 'model-lama', '2026-01-01T00:00:00Z')
	`)
	if err != nil {
		t.Fatalf("gagal menyiapkan baris lama: %v", err)
	}

	history, err := store.GetHistory(10)
	if err != nil {
		t.Fatalf("membaca riwayat gagal: %v", err)
	}
	if len(history) != 1 {
		t.Fatalf("riwayat = %d baris, harusnya 1", len(history))
	}

	item := history[0]
	if item.Probabilities != nil {
		t.Errorf("probabilities harus nil (JSON null) untuk baris lama, dapat %v", item.Probabilities)
	}
	if item.Uncertainty != nil {
		t.Errorf("uncertainty harus nil untuk baris lama, dapat %s", item.Uncertainty)
	}
	if !item.LegacyPredictionUnrecoverable {
		t.Error("baris lama tanpa model_prediction harus ditandai unrecoverable")
	}
}

// --------------------------------------------------------------------------
// Semantik status verifikasi
// --------------------------------------------------------------------------

func TestComputeVerificationStatus(t *testing.T) {
	cases := []struct {
		modelPrediction string
		correctLabel    string
		want            string
	}{
		{"cmv", "cmv", VerificationConfirmed},
		{"cmv", "brown_spot", VerificationIncorrect},
		{"cmv", "out_of_scope", VerificationOutOfScope},
		{"healthy", "healthy", VerificationConfirmed},
		// Baris lama tanpa prediksi model: benar/salahnya tidak dapat ditentukan.
		{"", "brown_spot", VerificationIndeterminate},
		{"", "out_of_scope", VerificationOutOfScope},
	}

	for _, testCase := range cases {
		got := ComputeVerificationStatus(testCase.modelPrediction, testCase.correctLabel)
		if got != testCase.want {
			t.Errorf("ComputeVerificationStatus(%q, %q) = %q, harusnya %q",
				testCase.modelPrediction, testCase.correctLabel, got, testCase.want)
		}
	}
}

func TestFeedbackRejectsInvalidLabel(t *testing.T) {
	store, _ := openTestStore(t)
	predictionID := insertTestPrediction(t, store, "cmv")
	adminID := insertTestAdmin(t, store)

	_, err := store.InsertFeedback(FeedbackInput{
		PredictionID:     predictionID,
		CorrectLabel:     "penyakit_karangan",
		VerifiedByUserID: adminID,
	})
	if err == nil {
		t.Fatal("label di luar daftar harus ditolak")
	}
}

func TestFeedbackRejectsMissingPrediction(t *testing.T) {
	store, _ := openTestStore(t)
	adminID := insertTestAdmin(t, store)

	_, err := store.InsertFeedback(FeedbackInput{
		PredictionID:     999999,
		CorrectLabel:     "cmv",
		VerifiedByUserID: adminID,
	})
	if err == nil {
		t.Fatal("prediction_id yang tidak ada harus ditolak")
	}
}

func TestFeedbackRecordsVerifierIdentity(t *testing.T) {
	store, _ := openTestStore(t)
	predictionID := insertTestPrediction(t, store, "cmv")
	adminID := insertTestAdmin(t, store)

	if _, err := store.InsertFeedback(FeedbackInput{
		PredictionID:     predictionID,
		CorrectLabel:     "cmv",
		UserNote:         "dicek langsung di lahan",
		VerifiedByUserID: adminID,
	}); err != nil {
		t.Fatalf("gagal menyimpan feedback: %v", err)
	}

	latest, err := store.GetLatestFeedbackByPrediction()
	if err != nil {
		t.Fatalf("gagal membaca feedback: %v", err)
	}

	feedback, ok := latest[predictionID]
	if !ok {
		t.Fatal("feedback tidak ditemukan")
	}
	if feedback.VerificationStatus != VerificationConfirmed {
		t.Errorf("status = %q, harusnya confirmed", feedback.VerificationStatus)
	}
	if feedback.VerifiedBy == nil {
		t.Fatal("identitas pemverifikasi tidak tersimpan")
	}
	if feedback.VerifiedBy.ID != adminID {
		t.Errorf("verified_by.id = %d, harusnya %d", feedback.VerifiedBy.ID, adminID)
	}
	if feedback.VerifiedBy.Email != "admin@uji.local" {
		t.Errorf("verified_by.email = %q", feedback.VerifiedBy.Email)
	}
}

// Catatan yang terlalu panjang dipotong, bukan ditolak diam-diam.
func TestFeedbackTruncatesLongNote(t *testing.T) {
	store, _ := openTestStore(t)
	predictionID := insertTestPrediction(t, store, "cmv")
	adminID := insertTestAdmin(t, store)

	long := make([]byte, MaxUserNoteLength+500)
	for i := range long {
		long[i] = 'a'
	}

	if _, err := store.InsertFeedback(FeedbackInput{
		PredictionID:     predictionID,
		CorrectLabel:     "cmv",
		UserNote:         string(long),
		VerifiedByUserID: adminID,
	}); err != nil {
		t.Fatalf("gagal menyimpan feedback: %v", err)
	}

	latest, _ := store.GetLatestFeedbackByPrediction()
	if got := len(latest[predictionID].UserNote); got != MaxUserNoteLength {
		t.Errorf("panjang catatan = %d, harusnya dipotong ke %d", got, MaxUserNoteLength)
	}
}

// --------------------------------------------------------------------------
// Validasi ahli: dimensi terpisah dari status verifikasi
// --------------------------------------------------------------------------

// Tanpa pernyataan eksplisit, feedback TIDAK boleh dianggap tervalidasi ahli.
// Login sebagai admin bukan bukti keahlian.
func TestFeedbackDefaultsToNotExpertValidated(t *testing.T) {
	store, _ := openTestStore(t)
	predictionID := insertTestPrediction(t, store, "cmv")
	adminID := insertTestAdmin(t, store)

	if _, err := store.InsertFeedback(FeedbackInput{
		PredictionID:     predictionID,
		CorrectLabel:     "cmv",
		VerifiedByUserID: adminID,
	}); err != nil {
		t.Fatalf("gagal menyimpan feedback: %v", err)
	}

	latest, _ := store.GetLatestFeedbackByPrediction()
	if latest[predictionID].IsValidatedByExpert {
		t.Error("is_validated_by_expert harus false kalau tidak dinyatakan")
	}
}

func TestFeedbackStoresExpertFlagAsGiven(t *testing.T) {
	cases := []struct {
		name  string
		given bool
	}{
		{"tidak dikonfirmasi ahli", false},
		{"dikonfirmasi ahli", true},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			store, _ := openTestStore(t)
			predictionID := insertTestPrediction(t, store, "cmv")
			adminID := insertTestAdmin(t, store)

			if _, err := store.InsertFeedback(FeedbackInput{
				PredictionID:        predictionID,
				CorrectLabel:        "cmv",
				IsValidatedByExpert: testCase.given,
				VerifiedByUserID:    adminID,
			}); err != nil {
				t.Fatalf("gagal menyimpan feedback: %v", err)
			}

			latest, _ := store.GetLatestFeedbackByPrediction()
			if got := latest[predictionID].IsValidatedByExpert; got != testCase.given {
				t.Errorf("is_validated_by_expert = %v, harusnya %v", got, testCase.given)
			}
			// Identitas pemverifikasi tetap dari sesi, apa pun nilai flag-nya.
			if latest[predictionID].VerifiedBy == nil || latest[predictionID].VerifiedBy.ID != adminID {
				t.Error("identitas pemverifikasi harus tetap berasal dari sesi")
			}
		})
	}
}

// Flag ahli TIDAK boleh memengaruhi status verifikasi: keduanya menjawab
// pertanyaan yang berbeda.
func TestExpertFlagDoesNotChangeVerificationStatus(t *testing.T) {
	for _, expert := range []bool{false, true} {
		store, _ := openTestStore(t)
		predictionID := insertTestPrediction(t, store, "cmv")
		adminID := insertTestAdmin(t, store)

		if _, err := store.InsertFeedback(FeedbackInput{
			PredictionID:        predictionID,
			CorrectLabel:        "brown_spot",
			IsValidatedByExpert: expert,
			VerifiedByUserID:    adminID,
		}); err != nil {
			t.Fatalf("gagal menyimpan feedback: %v", err)
		}

		latest, _ := store.GetLatestFeedbackByPrediction()
		if latest[predictionID].VerificationStatus != VerificationIncorrect {
			t.Errorf("expert=%v: status = %q, harusnya tetap incorrect",
				expert, latest[predictionID].VerificationStatus)
		}
		if latest[predictionID].IsValidatedByExpert != expert {
			t.Errorf("expert flag tidak tersimpan sesuai masukan")
		}
	}
}

// Nilai lama dibaca apa adanya, tidak ditingkatkan diam-diam menjadi true.
func TestLegacyFeedbackExpertFlagPreserved(t *testing.T) {
	store, _ := openTestStore(t)
	predictionID := insertTestPrediction(t, store, "cmv")

	// Baris seperti yang ditulis kode sebelum hardening: tanpa kolom Phase 2B.
	if _, err := store.DB.Exec(`
		INSERT INTO feedback (prediction_id, correct_label, user_note, is_validated_by_expert, created_at)
		VALUES (?, 'cmv', 'catatan lama', 0, '2026-01-01T00:00:00Z')
	`, predictionID); err != nil {
		t.Fatalf("gagal menyiapkan feedback lama: %v", err)
	}

	history, err := store.GetFeedbackHistory(predictionID)
	if err != nil {
		t.Fatalf("gagal membaca feedback: %v", err)
	}
	if len(history) != 1 {
		t.Fatalf("feedback = %d baris, harusnya 1", len(history))
	}
	if history[0].IsValidatedByExpert {
		t.Error("feedback lama bernilai 0 tidak boleh berubah menjadi true")
	}
}

// --------------------------------------------------------------------------
// Verifikasi ulang sebagai jejak audit
// --------------------------------------------------------------------------

func TestReverificationKeepsAuditTrail(t *testing.T) {
	store, _ := openTestStore(t)
	predictionID := insertTestPrediction(t, store, "cmv")
	adminID := insertTestAdmin(t, store)

	// Verifikasi pertama: dinilai salah.
	if _, err := store.InsertFeedback(FeedbackInput{
		PredictionID:     predictionID,
		CorrectLabel:     "brown_spot",
		VerifiedByUserID: adminID,
	}); err != nil {
		t.Fatalf("verifikasi pertama gagal: %v", err)
	}

	// Verifikasi kedua: dikoreksi menjadi benar.
	if _, err := store.InsertFeedback(FeedbackInput{
		PredictionID:     predictionID,
		CorrectLabel:     "cmv",
		VerifiedByUserID: adminID,
	}); err != nil {
		t.Fatalf("verifikasi kedua gagal: %v", err)
	}

	latest, err := store.GetLatestFeedbackByPrediction()
	if err != nil {
		t.Fatalf("gagal membaca feedback terbaru: %v", err)
	}
	if latest[predictionID].VerificationStatus != VerificationConfirmed {
		t.Errorf("status terbaru = %q, harusnya confirmed", latest[predictionID].VerificationStatus)
	}
	if latest[predictionID].CorrectLabel != "cmv" {
		t.Errorf("label terbaru = %q, harusnya cmv", latest[predictionID].CorrectLabel)
	}

	// Penilaian pertama tetap tersimpan.
	history, err := store.GetFeedbackHistory(predictionID)
	if err != nil {
		t.Fatalf("gagal membaca jejak verifikasi: %v", err)
	}
	if len(history) != 2 {
		t.Fatalf("jejak verifikasi = %d baris, harusnya 2", len(history))
	}
	if history[0].CorrectLabel != "cmv" || history[1].CorrectLabel != "brown_spot" {
		t.Errorf("urutan jejak salah: %q lalu %q", history[0].CorrectLabel, history[1].CorrectLabel)
	}
	if history[1].VerificationStatus != VerificationIncorrect {
		t.Errorf("status penilaian pertama = %q, harusnya incorrect", history[1].VerificationStatus)
	}
}

func TestAdminPredictionsReportsVerificationStatus(t *testing.T) {
	store, _ := openTestStore(t)
	confirmedID := insertTestPrediction(t, store, "cmv")
	incorrectID := insertTestPrediction(t, store, "healthy")
	untouchedID := insertTestPrediction(t, store, "tmv")
	adminID := insertTestAdmin(t, store)

	if _, err := store.InsertFeedback(FeedbackInput{PredictionID: confirmedID, CorrectLabel: "cmv", VerifiedByUserID: adminID}); err != nil {
		t.Fatalf("gagal: %v", err)
	}
	if _, err := store.InsertFeedback(FeedbackInput{PredictionID: incorrectID, CorrectLabel: "wildfire", VerifiedByUserID: adminID}); err != nil {
		t.Fatalf("gagal: %v", err)
	}

	predictions, err := store.GetAdminPredictions(50)
	if err != nil {
		t.Fatalf("gagal membaca daftar admin: %v", err)
	}

	statuses := map[int64]string{}
	for _, item := range predictions {
		statuses[item.ID] = item.VerificationStatus
	}

	if statuses[confirmedID] != VerificationConfirmed {
		t.Errorf("prediksi terkonfirmasi = %q", statuses[confirmedID])
	}
	if statuses[incorrectID] != VerificationIncorrect {
		t.Errorf("prediksi salah = %q", statuses[incorrectID])
	}
	if statuses[untouchedID] != VerificationUnverified {
		t.Errorf("prediksi tanpa feedback = %q, harusnya unverified", statuses[untouchedID])
	}
}

// --------------------------------------------------------------------------
// Persistensi: bukti bahwa verifikasi benar-benar tersimpan di disk
// --------------------------------------------------------------------------

func TestVerificationSurvivesDatabaseReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "persistence.db")

	store, err := Open(path, migrationsDir)
	if err != nil {
		t.Skipf("database uji tidak dapat dibuka: %v", err)
	}

	predictionID := insertTestPrediction(t, store, "cmv")
	adminID := insertTestAdmin(t, store)
	if _, err := store.InsertFeedback(FeedbackInput{
		PredictionID:     predictionID,
		CorrectLabel:     "brown_spot",
		UserNote:         "diperiksa penyuluh",
		VerifiedByUserID: adminID,
	}); err != nil {
		t.Fatalf("gagal menyimpan feedback: %v", err)
	}

	// Tutup koneksi sepenuhnya, lalu buka lagi dari berkas yang sama.
	if err := store.Close(); err != nil {
		t.Fatalf("gagal menutup database: %v", err)
	}

	reopened, err := Open(path, migrationsDir)
	if err != nil {
		t.Fatalf("gagal membuka ulang database: %v", err)
	}
	defer reopened.Close()

	predictions, err := reopened.GetAdminPredictions(10)
	if err != nil {
		t.Fatalf("gagal membaca setelah dibuka ulang: %v", err)
	}
	if len(predictions) != 1 {
		t.Fatalf("prediksi = %d, harusnya 1", len(predictions))
	}

	entry := predictions[0]
	if entry.VerificationStatus != VerificationIncorrect {
		t.Errorf("status setelah reopen = %q, harusnya incorrect", entry.VerificationStatus)
	}
	if entry.LatestFeedback == nil {
		t.Fatal("feedback hilang setelah database dibuka ulang")
	}
	if entry.LatestFeedback.CorrectLabel != "brown_spot" {
		t.Errorf("label = %q, harusnya brown_spot", entry.LatestFeedback.CorrectLabel)
	}
	if entry.LatestFeedback.UserNote != "diperiksa penyuluh" {
		t.Errorf("catatan = %q", entry.LatestFeedback.UserNote)
	}
	if entry.LatestFeedback.VerifiedBy == nil || entry.LatestFeedback.VerifiedBy.ID != adminID {
		t.Error("identitas pemverifikasi hilang setelah database dibuka ulang")
	}
}
