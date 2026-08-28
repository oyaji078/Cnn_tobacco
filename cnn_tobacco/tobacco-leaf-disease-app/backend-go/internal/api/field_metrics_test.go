package api

import (
	"encoding/csv"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"tobacco-leaf-disease-app/backend-go/internal/database"
	"tobacco-leaf-disease-app/backend-go/internal/disease"
	"tobacco-leaf-disease-app/backend-go/internal/inference"
	"tobacco-leaf-disease-app/backend-go/internal/metrics"
)

// Endpoint evaluasi lapangan. Seluruh test memakai database sementara; data
// produksi tidak pernah disentuh dan tidak ada feedback ahli buatan yang
// ditulis ke sana.

func seedPredictionForMetrics(t *testing.T, store *database.Store, modelPrediction string) int64 {
	t.Helper()

	id, err := store.InsertPrediction(database.PredictionRecord{
		ImagePath:         "storage/uploaded_images/" + modelPrediction + ".jpg",
		PredictedClass:    modelPrediction,
		ModelPrediction:   modelPrediction,
		Confidence:        0.9,
		ConfidenceLevel:   "high",
		ResultStatus:      ResultStatusHighConfidence,
		ProbabilitiesJSON: `[0.01,0.9,0.03,0.03,0.02,0.01]`,
		ModelVersion:      "test-model",
	})
	if err != nil {
		t.Fatalf("gagal menyimpan prediksi: %v", err)
	}
	return id
}

func fetchFieldMetrics(t *testing.T, server *Server, token string) FieldMetricsResponse {
	t.Helper()

	request := httptest.NewRequest(http.MethodGet, "/api/admin/model/field-metrics", nil)
	request.Header.Set("Authorization", "Bearer "+token)
	recorder := httptest.NewRecorder()
	server.Routes().ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, harusnya 200. body: %s", recorder.Code, recorder.Body.String())
	}

	var payload FieldMetricsResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
		t.Fatalf("response bukan JSON: %v", err)
	}
	return payload
}

// Tanpa data ahli, metrik harus null - bukan 0.00 yang terbaca seperti
// performa nol.
func TestFieldMetricsWithoutExpertDataReturnsNull(t *testing.T) {
	server, store, _ := newTestServer(t, inference.NewService("", "", "test-model", disease.Classes))
	token, adminID := loginAdmin(t, store)

	// Ada prediksi dan ada tinjauan admin, tetapi tidak ada label ahli.
	predictionID := seedPredictionForMetrics(t, store, "cmv")
	if _, err := store.InsertFeedback(database.FeedbackInput{
		PredictionID: predictionID, CorrectLabel: "brown_spot", VerifiedByUserID: adminID,
	}); err != nil {
		t.Fatalf("gagal: %v", err)
	}

	report := fetchFieldMetrics(t, server, token)

	if report.SampleCount != 0 {
		t.Errorf("sample_count = %d, harusnya 0", report.SampleCount)
	}
	if report.ExpertVerifiedCount != 0 {
		t.Errorf("expert_verified_count = %d, harusnya 0", report.ExpertVerifiedCount)
	}
	if report.Accuracy != nil {
		t.Errorf("accuracy = %v, harusnya null", *report.Accuracy)
	}
	if report.Macro.F1 != nil {
		t.Errorf("macro f1 = %v, harusnya null", *report.Macro.F1)
	}
	if report.EvaluationStatus != metrics.StatusNoData {
		t.Errorf("evaluation_status = %q, harusnya no_data", report.EvaluationStatus)
	}
	// Konteksnya tetap dilaporkan supaya admin tahu datanya memang ada.
	if report.TotalFeedback != 1 {
		t.Errorf("total_feedback = %d, harusnya 1", report.TotalFeedback)
	}
}

func TestFieldMetricsComputedFromExpertLabels(t *testing.T) {
	server, store, _ := newTestServer(t, inference.NewService("", "", "test-model", disease.Classes))
	token, adminID := loginAdmin(t, store)

	// Tiga sampel ahli: dua benar, satu penyakit terbaca sehat.
	cases := []struct {
		modelPrediction string
		actual          string
	}{
		{"cmv", "cmv"},
		{"tmv", "tmv"},
		{"healthy", "wildfire"}, // wildfire terbaca sehat
	}
	for _, testCase := range cases {
		id := seedPredictionForMetrics(t, store, testCase.modelPrediction)
		if _, err := store.InsertFeedback(database.FeedbackInput{
			PredictionID: id, CorrectLabel: testCase.actual,
			IsValidatedByExpert: true, VerifiedByUserID: adminID,
		}); err != nil {
			t.Fatalf("gagal: %v", err)
		}
	}

	// Satu sampel out_of_scope: tidak boleh memengaruhi accuracy.
	outOfScopeID := seedPredictionForMetrics(t, store, "wildfire")
	if _, err := store.InsertFeedback(database.FeedbackInput{
		PredictionID: outOfScopeID, CorrectLabel: "out_of_scope",
		IsValidatedByExpert: true, VerifiedByUserID: adminID,
	}); err != nil {
		t.Fatalf("gagal: %v", err)
	}

	report := fetchFieldMetrics(t, server, token)

	if report.SampleCount != 3 {
		t.Fatalf("sample_count = %d, harusnya 3", report.SampleCount)
	}
	if report.Accuracy == nil || *report.Accuracy < 0.666 || *report.Accuracy > 0.667 {
		t.Errorf("accuracy = %v, harusnya 2/3", report.Accuracy)
	}
	if report.OutOfScopeCount != 1 {
		t.Errorf("out_of_scope_count = %d, harusnya 1", report.OutOfScopeCount)
	}
	if report.OutOfScopePredictions["wildfire"] != 1 {
		t.Errorf("sebaran prediksi out_of_scope salah: %v", report.OutOfScopePredictions)
	}
	if report.DiseaseAsHealthy.Total != 1 || report.DiseaseAsHealthy.ByClass["wildfire"] != 1 {
		t.Errorf("disease_as_healthy salah: %+v", report.DiseaseAsHealthy)
	}
	if report.EvaluationStatus != metrics.StatusPreliminary {
		t.Errorf("evaluation_status = %q, harusnya preliminary", report.EvaluationStatus)
	}
	// Confusion matrix tetap 6x6 dengan urutan kelas yang dikunci.
	if len(report.Classes) != 6 || report.Classes[0] != "brown_spot" || report.Classes[5] != "wildfire" {
		t.Errorf("urutan kelas berubah: %v", report.Classes)
	}
	if len(report.ConfusionMatrix) != 6 {
		t.Fatalf("confusion matrix %d baris, harusnya 6", len(report.ConfusionMatrix))
	}
}

func TestFieldMetricsRequiresSession(t *testing.T) {
	server, _, _ := newTestServer(t, inference.NewService("", "", "test-model", disease.Classes))

	for _, path := range []string{
		"/api/admin/model/field-metrics",
		"/api/admin/model/field-evaluation.csv",
		"/api/admin/model/retraining-candidates.csv",
	} {
		request := httptest.NewRequest(http.MethodGet, path, nil)
		recorder := httptest.NewRecorder()
		server.Routes().ServeHTTP(recorder, request)

		if recorder.Code != http.StatusUnauthorized {
			t.Errorf("%s: status = %d, harusnya 401", path, recorder.Code)
		}
	}
}

func readCSV(t *testing.T, server *Server, token, path string) [][]string {
	t.Helper()

	request := httptest.NewRequest(http.MethodGet, path, nil)
	request.Header.Set("Authorization", "Bearer "+token)
	recorder := httptest.NewRecorder()
	server.Routes().ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("%s: status = %d", path, recorder.Code)
	}
	records, err := csv.NewReader(strings.NewReader(recorder.Body.String())).ReadAll()
	if err != nil {
		t.Fatalf("CSV tidak dapat dibaca: %v", err)
	}
	return records
}

// Ekspor evaluasi memuat semua sampel ahli; kandidat retraining hanya yang
// berlabel salah satu enam kelas.
func TestFieldEvaluationAndRetrainingExports(t *testing.T) {
	server, store, _ := newTestServer(t, inference.NewService("", "", "test-model", disease.Classes))
	token, adminID := loginAdmin(t, store)

	expertID := seedPredictionForMetrics(t, store, "cmv")
	if _, err := store.InsertFeedback(database.FeedbackInput{
		PredictionID: expertID, CorrectLabel: "cmv",
		IsValidatedByExpert: true, VerifiedByUserID: adminID,
	}); err != nil {
		t.Fatalf("gagal: %v", err)
	}

	outOfScopeID := seedPredictionForMetrics(t, store, "tmv")
	if _, err := store.InsertFeedback(database.FeedbackInput{
		PredictionID: outOfScopeID, CorrectLabel: "out_of_scope",
		IsValidatedByExpert: true, VerifiedByUserID: adminID,
	}); err != nil {
		t.Fatalf("gagal: %v", err)
	}

	// Tinjauan admin biasa tidak boleh muncul di kedua berkas.
	adminOnlyID := seedPredictionForMetrics(t, store, "healthy")
	if _, err := store.InsertFeedback(database.FeedbackInput{
		PredictionID: adminOnlyID, CorrectLabel: "healthy", VerifiedByUserID: adminID,
	}); err != nil {
		t.Fatalf("gagal: %v", err)
	}

	evaluation := readCSV(t, server, token, "/api/admin/model/field-evaluation.csv")
	if len(evaluation) != 3 {
		t.Fatalf("field-evaluation.csv = %d baris (termasuk header), harusnya 3", len(evaluation))
	}

	header := evaluation[0]
	expectedColumns := []string{
		"prediction_id", "created_at", "model_version", "image_path",
		"model_prediction", "confidence", "result_status",
		"p_brown_spot", "p_cmv", "p_frog_eye", "p_healthy", "p_tmv", "p_wildfire",
		"actual_label", "verification_status", "is_validated_by_expert",
		"verified_at", "verified_by_user_id",
	}
	if len(header) != len(expectedColumns) {
		t.Fatalf("jumlah kolom = %d, harusnya %d", len(header), len(expectedColumns))
	}
	for i, column := range expectedColumns {
		if header[i] != column {
			t.Errorf("kolom %d = %q, harusnya %q", i, header[i], column)
		}
	}
	// Tidak boleh membawa data pribadi selain id pemverifikasi.
	for _, column := range header {
		if strings.Contains(column, "email") || strings.Contains(column, "password") {
			t.Errorf("kolom %q tidak boleh ada di ekspor", column)
		}
	}

	candidates := readCSV(t, server, token, "/api/admin/model/retraining-candidates.csv")
	if len(candidates) != 2 {
		t.Fatalf("retraining-candidates.csv = %d baris (termasuk header), harusnya 2", len(candidates))
	}
	// Baris satu-satunya harus sampel ahli berlabel enam kelas.
	row := candidates[1]
	if row[0] != strconv.FormatInt(expertID, 10) {
		t.Errorf("prediction_id = %q, harusnya %d", row[0], expertID)
	}
	actualLabelIndex := 13
	if row[actualLabelIndex] == metrics.OutOfScopeLabel {
		t.Error("out_of_scope tidak boleh masuk kandidat retraining")
	}
	if row[actualLabelIndex] != "cmv" {
		t.Errorf("actual_label = %q, harusnya cmv", row[actualLabelIndex])
	}
	expertIndex := 15
	if row[expertIndex] != "true" {
		t.Errorf("is_validated_by_expert = %q, harusnya true", row[expertIndex])
	}
}
