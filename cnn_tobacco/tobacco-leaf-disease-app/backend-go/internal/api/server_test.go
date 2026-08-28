package api

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"math"
	"math/rand"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
	"time"

	"tobacco-leaf-disease-app/backend-go/internal/config"
	"tobacco-leaf-disease-app/backend-go/internal/database"
	"tobacco-leaf-disease-app/backend-go/internal/disease"
	"tobacco-leaf-disease-app/backend-go/internal/inference"
	"tobacco-leaf-disease-app/backend-go/internal/quality"
)

// Test HTTP untuk gerbang kualitas.
//
// Seluruh test memakai database sementara dan direktori penyimpanan sementara
// milik test, sehingga database dan storage aplikasi yang sebenarnya tidak
// pernah tersentuh.

// newTestServer menyiapkan server dengan konfigurasi produksi apa adanya,
// hanya jalur penyimpanan dan database yang diarahkan ke folder sementara.
func newTestServer(t *testing.T, inferenceService *inference.Service) (*Server, *database.Store, string) {
	t.Helper()

	tempDir := t.TempDir()
	uploadDir := filepath.Join(tempDir, "uploads")
	visualizationDir := filepath.Join(tempDir, "visualizations")

	for _, dir := range []string{uploadDir, visualizationDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("gagal menyiapkan direktori uji: %v", err)
		}
	}

	store, err := database.Open(filepath.Join(tempDir, "test.db"), "../../migrations")
	if err != nil {
		t.Skipf("database uji tidak dapat dibuka (butuh sqlite/cgo): %v", err)
	}
	t.Cleanup(func() { store.Close() })

	cfg := config.Config{
		AppPort:             "0",
		DBPath:              filepath.Join(tempDir, "test.db"),
		UploadDir:           uploadDir,
		VisualizationDir:    visualizationDir,
		MaxUploadMB:         5,
		ConfidenceThreshold: 0.60,
		ModelVersion:        "test-model",
		Quality:             quality.DefaultConfig(),
	}

	return NewServer(cfg, store, inferenceService), store, uploadDir
}

// realInferenceService memuat model ONNX yang sebenarnya.
//
// Lingkungan ONNX Runtime bersifat global dan hanya boleh diinisialisasi sekali
// per proses, jadi service-nya dibuat satu kali lalu dipakai bersama oleh semua
// test. Tanpa ini, test kedua yang memerlukan model akan gagal dengan
// "the onnxruntime has already been initialized".
//
// Kalau runtime atau modelnya tidak tersedia di mesin ini, test yang
// membutuhkannya dilewati alih-alih gagal.
var (
	sharedInferenceOnce    sync.Once
	sharedInferenceService *inference.Service
)

func realInferenceService(t *testing.T) *inference.Service {
	t.Helper()

	sharedInferenceOnce.Do(func() {
		sharedInferenceService = inference.NewService(
			"../../models/best_model.onnx",
			"../../runtime/onnxruntime.dll",
			"test-model",
			disease.Classes,
		)
	})

	if sharedInferenceService == nil || !sharedInferenceService.Ready() {
		reason := "model atau runtime ONNX tidak tersedia"
		if sharedInferenceService != nil {
			reason = sharedInferenceService.InitError()
		}
		t.Skipf("model ONNX belum siap di lingkungan test: %s", reason)
	}
	return sharedInferenceService
}

// --------------------------------------------------------------------------
// Gambar uji, semuanya dibangun di memori
// --------------------------------------------------------------------------

func texturedJPEG(t *testing.T, width, height int) []byte {
	t.Helper()

	random := rand.New(rand.NewSource(7))
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			checker := 0.0
			if (x/3+y/3)%2 == 0 {
				checker = 0.18
			}
			value := (0.45 + checker + (random.Float64()-0.5)*0.05) * 255
			gray := clampByte(value)
			img.Set(x, y, color.RGBA{R: gray, G: gray, B: gray, A: 255})
		}
	}
	return encodeJPEG(t, img)
}

// flatJPEG menghasilkan bidang rata tanpa tepi: skor ketajamannya mendekati
// nol sehingga selalu ditolak sebagai blur.
func flatJPEG(t *testing.T, width, height int) []byte {
	t.Helper()

	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			img.Set(x, y, color.RGBA{R: 115, G: 115, B: 115, A: 255})
		}
	}
	return encodeJPEG(t, img)
}

// darkJPEG menghasilkan foto bertekstur tetapi hampir hitam.
func darkJPEG(t *testing.T, width, height int) []byte {
	t.Helper()

	random := rand.New(rand.NewSource(11))
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			checker := 0.0
			if (x/3+y/3)%2 == 0 {
				checker = 0.03
			}
			value := (0.01 + checker + (random.Float64()-0.5)*0.01) * 255
			gray := clampByte(value)
			img.Set(x, y, color.RGBA{R: gray, G: gray, B: gray, A: 255})
		}
	}
	return encodeJPEG(t, img)
}

func encodeJPEG(t *testing.T, img image.Image) []byte {
	t.Helper()

	var buffer bytes.Buffer
	if err := jpeg.Encode(&buffer, img, &jpeg.Options{Quality: 95}); err != nil {
		t.Fatalf("gagal menyandikan JPEG uji: %v", err)
	}
	return buffer.Bytes()
}

func clampByte(value float64) uint8 {
	if value < 0 {
		return 0
	}
	if value > 255 {
		return 255
	}
	return uint8(math.Round(value))
}

func multipartImageRequest(t *testing.T, target, filename string, content []byte) *http.Request {
	t.Helper()

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("image", filename)
	if err != nil {
		t.Fatalf("gagal menyiapkan multipart: %v", err)
	}
	if _, err := part.Write(content); err != nil {
		t.Fatalf("gagal menulis isi multipart: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("gagal menutup multipart: %v", err)
	}

	request := httptest.NewRequest(http.MethodPost, target, &body)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	return request
}

func countFiles(t *testing.T, dir string) int {
	t.Helper()

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("gagal membaca direktori %s: %v", dir, err)
	}
	return len(entries)
}

// --------------------------------------------------------------------------
// A. quality-check gambar valid
// --------------------------------------------------------------------------

func TestQualityCheckAcceptsValidImage(t *testing.T) {
	server, _, uploadDir := newTestServer(t, inference.NewService("", "", "test-model", disease.Classes))

	request := multipartImageRequest(t, "/api/predict/quality-check", "valid.jpg", texturedJPEG(t, 400, 300))
	recorder := httptest.NewRecorder()
	server.Routes().ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, harusnya 200. body: %s", recorder.Code, recorder.Body.String())
	}

	var result quality.Result
	if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil {
		t.Fatalf("response bukan JSON yang valid: %v", err)
	}
	if !result.Supported {
		t.Error("supported = false, harusnya true")
	}
	if !result.OK {
		t.Errorf("ok = false, harusnya true. alasan: %q, metrik: %+v", result.Reason, result.Metrics)
	}
	if result.Metrics == nil || result.Metrics.Width != 400 || result.Metrics.Height != 300 {
		t.Errorf("metrik dimensi salah: %+v", result.Metrics)
	}

	// Endpoint pemeriksaan tidak boleh menyimpan berkas apa pun.
	if count := countFiles(t, uploadDir); count != 0 {
		t.Errorf("quality-check menyimpan %d berkas, harusnya 0", count)
	}
}

// --------------------------------------------------------------------------
// B. quality-check berkas yang bukan gambar
// --------------------------------------------------------------------------

func TestQualityCheckRejectsInvalidImage(t *testing.T) {
	server, _, uploadDir := newTestServer(t, inference.NewService("", "", "test-model", disease.Classes))

	// Ekstensi .jpg lolos validasi unggahan, tetapi isinya bukan gambar.
	request := multipartImageRequest(t, "/api/predict/quality-check", "palsu.jpg", []byte("ini hanya teks biasa"))
	recorder := httptest.NewRecorder()
	server.Routes().ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, harusnya 200 dengan ok=false. body: %s", recorder.Code, recorder.Body.String())
	}

	var result quality.Result
	if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil {
		t.Fatalf("response bukan JSON yang valid: %v", err)
	}
	if result.OK {
		t.Error("berkas non-gambar harus ditolak")
	}
	if result.Reason != quality.ReasonInvalidImage {
		t.Errorf("alasan = %q, harusnya %q", result.Reason, quality.ReasonInvalidImage)
	}
	if result.Message == "" {
		t.Error("pesan untuk pengguna tidak boleh kosong")
	}
	if count := countFiles(t, uploadDir); count != 0 {
		t.Errorf("quality-check menyimpan %d berkas, harusnya 0", count)
	}
}

// Ekstensi di luar daftar izin ditolak lebih dulu oleh validasi unggahan.
func TestQualityCheckRejectsDisallowedExtension(t *testing.T) {
	server, _, _ := newTestServer(t, inference.NewService("", "", "test-model", disease.Classes))

	request := multipartImageRequest(t, "/api/predict/quality-check", "berkas.txt", []byte("bukan gambar"))
	recorder := httptest.NewRecorder()
	server.Routes().ServeHTTP(recorder, request)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, harusnya 400", recorder.Code)
	}
	if bytes.Contains(recorder.Body.Bytes(), []byte("panic")) {
		t.Error("response tidak boleh membocorkan detail teknis")
	}
}

// --------------------------------------------------------------------------
// C dan D. predict dengan foto yang ditolak gerbang kualitas
// --------------------------------------------------------------------------

func TestPredictRejectsLowQualityWithoutRunningInference(t *testing.T) {
	server, store, uploadDir := newTestServer(t, realInferenceService(t))

	cases := []struct {
		name    string
		content []byte
		reason  string
	}{
		{"blur", flatJPEG(t, 400, 300), quality.ReasonBlur},
		{"gelap", darkJPEG(t, 400, 300), quality.ReasonTooDark},
		{"resolusi rendah", texturedJPEG(t, 64, 64), quality.ReasonResolutionTooLow},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			filesBefore := countFiles(t, uploadDir)

			request := multipartImageRequest(t, "/api/predict", "uji.jpg", testCase.content)
			recorder := httptest.NewRecorder()
			server.Routes().ServeHTTP(recorder, request)

			if recorder.Code != http.StatusUnprocessableEntity {
				t.Fatalf("status = %d, harusnya 422. body: %s", recorder.Code, recorder.Body.String())
			}

			var payload QualityRejectedResponse
			if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
				t.Fatalf("response bukan JSON yang valid: %v", err)
			}
			if payload.Status != "quality_rejected" {
				t.Errorf("status = %q, harusnya quality_rejected", payload.Status)
			}
			if payload.ResultStatus != ResultStatusQualityError {
				t.Errorf("result_status = %q, harusnya %q", payload.ResultStatus, ResultStatusQualityError)
			}
			if payload.Reason != testCase.reason {
				t.Errorf("reason = %q, harusnya %q", payload.Reason, testCase.reason)
			}
			if payload.Message == "" {
				t.Error("pesan untuk pengguna tidak boleh kosong")
			}

			// Tidak ada berkas yatim yang tertinggal di storage.
			if filesAfter := countFiles(t, uploadDir); filesAfter != filesBefore {
				t.Errorf("jumlah berkas berubah dari %d menjadi %d, harusnya tetap", filesBefore, filesAfter)
			}

			// Inference tidak dijalankan, jadi tidak ada riwayat yang ditulis.
			history, err := store.GetHistory(10)
			if err != nil {
				t.Fatalf("gagal membaca riwayat: %v", err)
			}
			if len(history) != 0 {
				t.Errorf("riwayat bertambah %d baris, harusnya tetap kosong", len(history))
			}
		})
	}
}

// Foto yang lolos gerbang kualitas harus tetap berjalan sampai selesai:
// berkas tersimpan utuh, inference berjalan, dan riwayat bertambah.
func TestPredictAcceptsGoodQualityImage(t *testing.T) {
	server, store, uploadDir := newTestServer(t, realInferenceService(t))

	request := multipartImageRequest(t, "/api/predict", "valid.jpg", texturedJPEG(t, 400, 300))
	recorder := httptest.NewRecorder()
	server.Routes().ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, harusnya 200. body: %s", recorder.Code, recorder.Body.String())
	}

	var payload PredictResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
		t.Fatalf("response bukan JSON yang valid: %v", err)
	}

	if len(payload.Probabilities) != len(disease.Classes) {
		t.Errorf("jumlah probabilities = %d, harusnya %d", len(payload.Probabilities), len(disease.Classes))
	}
	if payload.ResultStatus != ResultStatusHighConfidence && payload.ResultStatus != ResultStatusReviewRequired {
		t.Errorf("result_status = %q, harusnya high_confidence atau review_required", payload.ResultStatus)
	}
	// unknown belum boleh aktif sampai ada mekanisme open-set yang sebenarnya.
	if payload.ResultStatus == "unknown" {
		t.Error("result_status unknown belum boleh dikirim pada fase ini")
	}
	if payload.Uncertainty == nil {
		t.Error("uncertainty wajib ikut pada hasil yang berhasil")
	}

	// Berkas yang lolos justru HARUS tersimpan.
	if count := countFiles(t, uploadDir); count != 1 {
		t.Errorf("jumlah berkas tersimpan = %d, harusnya 1", count)
	}

	history, err := store.GetHistory(10)
	if err != nil {
		t.Fatalf("gagal membaca riwayat: %v", err)
	}
	if len(history) != 1 {
		t.Fatalf("riwayat = %d baris, harusnya 1", len(history))
	}

	// Berkas tersimpan harus utuh, bukan terpotong akibat pembacaan ulang.
	entries, err := os.ReadDir(uploadDir)
	if err != nil {
		t.Fatalf("gagal membaca direktori unggahan: %v", err)
	}
	info, err := entries[0].Info()
	if err != nil {
		t.Fatalf("gagal membaca info berkas: %v", err)
	}
	expectedSize := int64(len(texturedJPEG(t, 400, 300)))
	if info.Size() != expectedSize {
		t.Errorf("ukuran berkas tersimpan = %d, harusnya %d (berkas terpotong)", info.Size(), expectedSize)
	}
}

// --------------------------------------------------------------------------
// Phase 2B: verifikasi terautentikasi dan persisten
// --------------------------------------------------------------------------

// loginAdmin membuat akun admin beserta sesinya, lalu mengembalikan token.
func loginAdmin(t *testing.T, store *database.Store) (string, int64) {
	t.Helper()

	userID, err := store.CreateUser("Administrator", "admin@uji.local", "hash-uji", "admin")
	if err != nil {
		t.Fatalf("gagal membuat admin uji: %v", err)
	}
	token := "token-uji-" + strconv.FormatInt(userID, 10)
	if err := store.CreateSession(token, userID, time.Now().UTC().Add(time.Hour)); err != nil {
		t.Fatalf("gagal membuat sesi uji: %v", err)
	}
	return token, userID
}

func seedPrediction(t *testing.T, store *database.Store, modelPrediction string) int64 {
	t.Helper()

	id, err := store.InsertPrediction(database.PredictionRecord{
		ImagePath:         "storage/uploaded_images/uji.jpg",
		PredictedClass:    modelPrediction,
		ModelPrediction:   modelPrediction,
		Confidence:        0.92,
		ConfidenceLevel:   "high",
		ResultStatus:      ResultStatusHighConfidence,
		ProbabilitiesJSON: `[0.01,0.92,0.03,0.02,0.01,0.01]`,
		UncertaintyJSON:   `{"top1":0.92,"top2":0.03,"margin":0.89,"entropy":0.4,"normalized_entropy":0.22}`,
		ModelVersion:      "test-model",
	})
	if err != nil {
		t.Fatalf("gagal menyiapkan prediksi: %v", err)
	}
	return id
}

func postFeedback(t *testing.T, server *Server, token string, body string) *httptest.ResponseRecorder {
	t.Helper()

	request := httptest.NewRequest(http.MethodPost, "/api/feedback", bytes.NewBufferString(body))
	request.Header.Set("Content-Type", "application/json")
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	recorder := httptest.NewRecorder()
	server.Routes().ServeHTTP(recorder, request)
	return recorder
}

// Identitas pemverifikasi harus berasal dari sesi, jadi permintaan tanpa token
// ditolak - termasuk kalau body-nya mencoba menyebut pemverifikasi sendiri.
func TestFeedbackRequiresAdminSession(t *testing.T) {
	server, store, _ := newTestServer(t, inference.NewService("", "", "test-model", disease.Classes))
	predictionID := seedPrediction(t, store, "cmv")

	body := `{"prediction_id":` + strconv.FormatInt(predictionID, 10) +
		`,"correct_label":"cmv","user_note":"tanpa login","verified_by":"orang lain"}`
	recorder := postFeedback(t, server, "", body)

	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, harusnya 401", recorder.Code)
	}

	feedback, err := store.GetFeedbackHistory(predictionID)
	if err != nil {
		t.Fatalf("gagal membaca feedback: %v", err)
	}
	if len(feedback) != 0 {
		t.Error("feedback tanpa sesi tidak boleh tersimpan")
	}
}

func TestFeedbackRejectsInvalidLabelOverHTTP(t *testing.T) {
	server, store, _ := newTestServer(t, inference.NewService("", "", "test-model", disease.Classes))
	token, _ := loginAdmin(t, store)
	predictionID := seedPrediction(t, store, "cmv")

	body := `{"prediction_id":` + strconv.FormatInt(predictionID, 10) + `,"correct_label":"penyakit_karangan"}`
	recorder := postFeedback(t, server, token, body)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, harusnya 400. body: %s", recorder.Code, recorder.Body.String())
	}
}

func TestFeedbackRejectsUnknownPrediction(t *testing.T) {
	server, store, _ := newTestServer(t, inference.NewService("", "", "test-model", disease.Classes))
	token, _ := loginAdmin(t, store)

	recorder := postFeedback(t, server, token, `{"prediction_id":999999,"correct_label":"cmv"}`)
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("status = %d, harusnya 404. body: %s", recorder.Code, recorder.Body.String())
	}
}

// Alur lengkap: kirim verifikasi, baca kembali lewat endpoint admin, ubah
// penilaian, lalu pastikan penilaian lama tetap ada sebagai jejak audit.
func TestVerificationRoundTripOverHTTP(t *testing.T) {
	server, store, _ := newTestServer(t, inference.NewService("", "", "test-model", disease.Classes))
	token, userID := loginAdmin(t, store)
	predictionID := seedPrediction(t, store, "cmv")
	idText := strconv.FormatInt(predictionID, 10)

	// Penilaian pertama: berbeda dari prediksi model.
	recorder := postFeedback(t, server, token,
		`{"prediction_id":`+idText+`,"correct_label":"brown_spot","user_note":"dicek di lahan"}`)
	if recorder.Code != http.StatusCreated {
		t.Fatalf("status = %d, harusnya 201. body: %s", recorder.Code, recorder.Body.String())
	}

	var created map[string]any
	if err := json.Unmarshal(recorder.Body.Bytes(), &created); err != nil {
		t.Fatalf("response bukan JSON: %v", err)
	}
	if created["verification_status"] != database.VerificationIncorrect {
		t.Errorf("verification_status = %v, harusnya incorrect", created["verification_status"])
	}

	// Dibaca kembali lewat endpoint admin.
	entry := fetchAdminPrediction(t, server, token, predictionID)
	if entry.VerificationStatus != database.VerificationIncorrect {
		t.Errorf("status dari endpoint admin = %q, harusnya incorrect", entry.VerificationStatus)
	}
	if entry.LatestFeedback == nil {
		t.Fatal("latest_feedback tidak dikirim")
	}
	if entry.LatestFeedback.VerifiedBy == nil || entry.LatestFeedback.VerifiedBy.ID != userID {
		t.Error("identitas pemverifikasi tidak berasal dari sesi login")
	}
	if len(entry.Probabilities) != 6 {
		t.Errorf("probabilities = %d nilai, harusnya 6", len(entry.Probabilities))
	}

	// Penilaian dikoreksi menjadi sama dengan prediksi model.
	recorder = postFeedback(t, server, token, `{"prediction_id":`+idText+`,"correct_label":"cmv"}`)
	if recorder.Code != http.StatusCreated {
		t.Fatalf("koreksi gagal, status = %d", recorder.Code)
	}

	entry = fetchAdminPrediction(t, server, token, predictionID)
	if entry.VerificationStatus != database.VerificationConfirmed {
		t.Errorf("status setelah koreksi = %q, harusnya confirmed", entry.VerificationStatus)
	}

	// Jejak audit: dua penilaian, terbaru lebih dulu.
	request := httptest.NewRequest(http.MethodGet, "/api/admin/predictions/"+idText+"/feedback", nil)
	request.Header.Set("Authorization", "Bearer "+token)
	trail := httptest.NewRecorder()
	server.Routes().ServeHTTP(trail, request)

	if trail.Code != http.StatusOK {
		t.Fatalf("status jejak = %d, harusnya 200", trail.Code)
	}
	var feedbackTrail []database.Feedback
	if err := json.Unmarshal(trail.Body.Bytes(), &feedbackTrail); err != nil {
		t.Fatalf("jejak bukan JSON: %v", err)
	}
	if len(feedbackTrail) != 2 {
		t.Fatalf("jejak = %d baris, harusnya 2", len(feedbackTrail))
	}
	if feedbackTrail[1].CorrectLabel != "brown_spot" {
		t.Errorf("penilaian pertama hilang dari jejak: %q", feedbackTrail[1].CorrectLabel)
	}
}

// Flag validasi ahli lewat HTTP: default false, dan tidak pernah mengubah
// status verifikasi.
func TestExpertFlagOverHTTP(t *testing.T) {
	cases := []struct {
		name       string
		bodyExtra  string
		wantExpert bool
	}{
		{"tanpa field", "", false},
		{"eksplisit false", `,"is_validated_by_expert":false`, false},
		{"eksplisit true", `,"is_validated_by_expert":true`, true},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			server, store, _ := newTestServer(t, inference.NewService("", "", "test-model", disease.Classes))
			token, userID := loginAdmin(t, store)
			predictionID := seedPrediction(t, store, "cmv")

			body := `{"prediction_id":` + strconv.FormatInt(predictionID, 10) +
				`,"correct_label":"brown_spot"` + testCase.bodyExtra + `}`
			recorder := postFeedback(t, server, token, body)
			if recorder.Code != http.StatusCreated {
				t.Fatalf("status = %d, harusnya 201. body: %s", recorder.Code, recorder.Body.String())
			}

			entry := fetchAdminPrediction(t, server, token, predictionID)
			if entry.LatestFeedback == nil {
				t.Fatal("latest_feedback tidak dikirim")
			}
			if entry.LatestFeedback.IsValidatedByExpert != testCase.wantExpert {
				t.Errorf("is_validated_by_expert = %v, harusnya %v",
					entry.LatestFeedback.IsValidatedByExpert, testCase.wantExpert)
			}
			// Status verifikasi tidak boleh terpengaruh flag ahli.
			if entry.VerificationStatus != database.VerificationIncorrect {
				t.Errorf("verification_status = %q, harusnya tetap incorrect", entry.VerificationStatus)
			}
			// Identitas pemverifikasi tetap dari sesi.
			if entry.LatestFeedback.VerifiedBy == nil || entry.LatestFeedback.VerifiedBy.ID != userID {
				t.Error("identitas pemverifikasi harus berasal dari sesi login")
			}
		})
	}
}

// Body permintaan tidak boleh dapat menentukan siapa pemverifikasinya.
func TestFeedbackIgnoresVerifierFromRequestBody(t *testing.T) {
	server, store, _ := newTestServer(t, inference.NewService("", "", "test-model", disease.Classes))
	token, userID := loginAdmin(t, store)
	predictionID := seedPrediction(t, store, "cmv")

	// Coba menyuntikkan identitas lain lewat body.
	body := `{"prediction_id":` + strconv.FormatInt(predictionID, 10) +
		`,"correct_label":"cmv","verified_by_user_id":9999,"verified_by":{"id":9999,"email":"palsu@uji.local"}}`
	if recorder := postFeedback(t, server, token, body); recorder.Code != http.StatusCreated {
		t.Fatalf("status = %d, harusnya 201", recorder.Code)
	}

	entry := fetchAdminPrediction(t, server, token, predictionID)
	if entry.LatestFeedback.VerifiedBy == nil {
		t.Fatal("identitas pemverifikasi hilang")
	}
	if entry.LatestFeedback.VerifiedBy.ID != userID {
		t.Errorf("verified_by.id = %d, harusnya %d dari sesi", entry.LatestFeedback.VerifiedBy.ID, userID)
	}
	if entry.LatestFeedback.VerifiedBy.Email == "palsu@uji.local" {
		t.Error("identitas dari body permintaan tidak boleh dipakai")
	}
}

// --------------------------------------------------------------------------
// Hapus hasil identifikasi
// --------------------------------------------------------------------------

func deletePrediction(t *testing.T, server *Server, token string, id int64) *httptest.ResponseRecorder {
	t.Helper()

	request := httptest.NewRequest(http.MethodDelete, "/api/admin/predictions/"+strconv.FormatInt(id, 10), nil)
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	recorder := httptest.NewRecorder()
	server.Routes().ServeHTTP(recorder, request)
	return recorder
}

func TestDeletePredictionRequiresSession(t *testing.T) {
	server, store, _ := newTestServer(t, inference.NewService("", "", "test-model", disease.Classes))
	predictionID := seedPrediction(t, store, "cmv")

	if recorder := deletePrediction(t, server, "", predictionID); recorder.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, harusnya 401", recorder.Code)
	}

	// Barisnya harus tetap ada.
	if _, err := store.GetPrediction(predictionID); err != nil {
		t.Error("prediksi terhapus padahal permintaan tidak berwenang")
	}
}

func TestDeletePredictionRemovesRowAndFeedback(t *testing.T) {
	server, store, _ := newTestServer(t, inference.NewService("", "", "test-model", disease.Classes))
	token, adminID := loginAdmin(t, store)

	target := seedPrediction(t, store, "cmv")
	other := seedPrediction(t, store, "tmv")

	// Prediksi yang akan dihapus punya dua verifikasi.
	for _, label := range []string{"brown_spot", "cmv"} {
		if _, err := store.InsertFeedback(database.FeedbackInput{
			PredictionID: target, CorrectLabel: label, VerifiedByUserID: adminID,
		}); err != nil {
			t.Fatalf("gagal menyiapkan feedback: %v", err)
		}
	}
	// Prediksi lain juga punya verifikasi; tidak boleh ikut terhapus.
	if _, err := store.InsertFeedback(database.FeedbackInput{
		PredictionID: other, CorrectLabel: "tmv", VerifiedByUserID: adminID,
	}); err != nil {
		t.Fatalf("gagal: %v", err)
	}

	recorder := deletePrediction(t, server, token, target)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, harusnya 200. body: %s", recorder.Code, recorder.Body.String())
	}

	if _, err := store.GetPrediction(target); err == nil {
		t.Error("prediksi masih ada setelah dihapus")
	}
	feedback, err := store.GetFeedbackHistory(target)
	if err != nil {
		t.Fatalf("gagal membaca feedback: %v", err)
	}
	if len(feedback) != 0 {
		t.Errorf("feedback tersisa %d baris, harusnya ikut terhapus", len(feedback))
	}

	// Data prediksi lain tetap utuh.
	if _, err := store.GetPrediction(other); err != nil {
		t.Error("prediksi lain ikut terhapus")
	}
	otherFeedback, err := store.GetFeedbackHistory(other)
	if err != nil {
		t.Fatalf("gagal: %v", err)
	}
	if len(otherFeedback) != 1 {
		t.Errorf("feedback prediksi lain = %d, harusnya tetap 1", len(otherFeedback))
	}
}

func TestDeletePredictionNotFound(t *testing.T) {
	server, store, _ := newTestServer(t, inference.NewService("", "", "test-model", disease.Classes))
	token, _ := loginAdmin(t, store)

	if recorder := deletePrediction(t, server, token, 999999); recorder.Code != http.StatusNotFound {
		t.Fatalf("status = %d, harusnya 404", recorder.Code)
	}
}

// Berkas foto ikut terhapus, tetapi hanya kalau tidak dipakai baris lain.
func TestDeletePredictionRemovesOwnFilesOnly(t *testing.T) {
	server, store, uploadDir := newTestServer(t, realInferenceService(t))
	token, _ := loginAdmin(t, store)

	// Satu prediksi nyata lewat endpoint, supaya berkasnya benar-benar ada.
	request := multipartImageRequest(t, "/api/predict", "hapus.jpg", texturedJPEG(t, 400, 300))
	recorder := httptest.NewRecorder()
	server.Routes().ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("persiapan gagal, status = %d", recorder.Code)
	}

	var payload PredictResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
		t.Fatalf("response bukan JSON: %v", err)
	}
	if countFiles(t, uploadDir) != 1 {
		t.Fatalf("berkas unggahan = %d, harusnya 1", countFiles(t, uploadDir))
	}

	if recorder := deletePrediction(t, server, token, payload.PredictionID); recorder.Code != http.StatusOK {
		t.Fatalf("penghapusan gagal, status = %d. body: %s", recorder.Code, recorder.Body.String())
	}

	if count := countFiles(t, uploadDir); count != 0 {
		t.Errorf("berkas tersisa %d, harusnya ikut terhapus", count)
	}
}

func TestOutOfScopeVerification(t *testing.T) {
	server, store, _ := newTestServer(t, inference.NewService("", "", "test-model", disease.Classes))
	token, _ := loginAdmin(t, store)
	predictionID := seedPrediction(t, store, "cmv")

	recorder := postFeedback(t, server, token,
		`{"prediction_id":`+strconv.FormatInt(predictionID, 10)+`,"correct_label":"out_of_scope"}`)
	if recorder.Code != http.StatusCreated {
		t.Fatalf("status = %d, harusnya 201", recorder.Code)
	}

	entry := fetchAdminPrediction(t, server, token, predictionID)
	if entry.VerificationStatus != database.VerificationOutOfScope {
		t.Errorf("status = %q, harusnya out_of_scope", entry.VerificationStatus)
	}
}

// Endpoint admin memerlukan sesi.
func TestAdminPredictionsRequireSession(t *testing.T) {
	server, _, _ := newTestServer(t, inference.NewService("", "", "test-model", disease.Classes))

	request := httptest.NewRequest(http.MethodGet, "/api/admin/predictions", nil)
	recorder := httptest.NewRecorder()
	server.Routes().ServeHTTP(recorder, request)

	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, harusnya 401", recorder.Code)
	}
}

func fetchAdminPrediction(t *testing.T, server *Server, token string, predictionID int64) database.AdminPrediction {
	t.Helper()

	request := httptest.NewRequest(http.MethodGet, "/api/admin/predictions", nil)
	request.Header.Set("Authorization", "Bearer "+token)
	recorder := httptest.NewRecorder()
	server.Routes().ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, harusnya 200. body: %s", recorder.Code, recorder.Body.String())
	}

	var items []database.AdminPrediction
	if err := json.Unmarshal(recorder.Body.Bytes(), &items); err != nil {
		t.Fatalf("response bukan JSON: %v", err)
	}
	for _, item := range items {
		if item.ID == predictionID {
			return item
		}
	}
	t.Fatalf("prediksi %d tidak ada pada response admin", predictionID)
	return database.AdminPrediction{}
}

// /health tetap memuat field lama dan menambahkan penanda kesiapan
// pemeriksaan kualitas.
func TestHealthReportsQualityReadiness(t *testing.T) {
	server, _, _ := newTestServer(t, inference.NewService("", "", "test-model", disease.Classes))

	request := httptest.NewRequest(http.MethodGet, "/health", nil)
	recorder := httptest.NewRecorder()
	server.Routes().ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, harusnya 200", recorder.Code)
	}

	var payload map[string]any
	if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
		t.Fatalf("response bukan JSON yang valid: %v", err)
	}
	for _, key := range []string{"status", "model_ready", "model_version", "quality_validation_ready"} {
		if _, ok := payload[key]; !ok {
			t.Errorf("field %q hilang dari /health", key)
		}
	}
	if payload["quality_validation_ready"] != true {
		t.Errorf("quality_validation_ready = %v, harusnya true", payload["quality_validation_ready"])
	}
}
