package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"mime/multipart"
	"net/http"
	"os"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"tobacco-leaf-disease-app/backend-go/internal/config"
	"tobacco-leaf-disease-app/backend-go/internal/database"
	"tobacco-leaf-disease-app/backend-go/internal/disease"
	"tobacco-leaf-disease-app/backend-go/internal/inference"
	"tobacco-leaf-disease-app/backend-go/internal/preprocessing"
	"tobacco-leaf-disease-app/backend-go/internal/quality"
	"tobacco-leaf-disease-app/backend-go/internal/storage"
	"tobacco-leaf-disease-app/backend-go/internal/visualization"
)

type Server struct {
	config    config.Config
	store     *database.Store
	inference *inference.Service
	// quality dipakai bersama oleh /api/predict/quality-check dan gerbang
	// kualitas di /api/predict, supaya tidak ada dua implementasi pemeriksaan
	// yang bisa berbeda hasil.
	quality *quality.Analyzer
}

type ErrorResponse struct {
	Status  string `json:"status"`
	Message string `json:"message"`
}

// Nilai result_status. `unknown` sengaja TIDAK dipakai di sini: penolakan
// open-set yang sebenarnya butuh metode OOD tersendiri, dan keyakinan rendah
// pada classifier closed-set hanya berarti hasilnya perlu diverifikasi.
const (
	ResultStatusHighConfidence = "high_confidence"
	ResultStatusReviewRequired = "review_required"
	ResultStatusQualityError   = "quality_error"
)

// QualityRejectedResponse dikirim saat foto tidak lolos gerbang kualitas.
// Bentuknya sengaja berbeda dari PredictResponse supaya frontend dapat
// membedakan penolakan kualitas dari kegagalan server maupun kegagalan
// inference.
type QualityRejectedResponse struct {
	Status       string         `json:"status"`
	ResultStatus string         `json:"result_status"`
	Reason       string         `json:"reason"`
	Message      string         `json:"message"`
	Quality      quality.Result `json:"quality"`
}

type PredictResponse struct {
	Status                string    `json:"status"`
	Prediction            string    `json:"prediction"`
	DisplayName           string    `json:"display_name,omitempty"`
	Confidence            float64   `json:"confidence,omitempty"`
	ConfidencePercent     string    `json:"confidence_percent,omitempty"`
	ConfidenceLevel       string    `json:"confidence_level,omitempty"`
	ScientificName        string    `json:"scientific_name,omitempty"`
	SuperCategory         string    `json:"super_category,omitempty"`
	Description           string    `json:"description,omitempty"`
	Symptoms              string    `json:"symptoms,omitempty"`
	Treatment             string    `json:"treatment,omitempty"`
	Recommendation        string    `json:"recommendation,omitempty"`
	ModelVersion          string    `json:"model_version,omitempty"`
	Message               string    `json:"message,omitempty"`
	PredictionID          int64     `json:"prediction_id,omitempty"`
	Probabilities         []float64 `json:"probabilities,omitempty"`
	VisualizationImageURL string    `json:"visualization_image_url,omitempty"`
	VisualizationNote     string    `json:"visualization_note,omitempty"`
	Medicines             []database.Medicine `json:"medicines,omitempty"`

	// Field baru Phase 2A. Semua field lama di atas dipertahankan apa adanya
	// supaya klien lama tetap berjalan.
	ResultStatus string                `json:"result_status,omitempty"`
	Uncertainty  *inference.Uncertainty `json:"uncertainty,omitempty"`
	Quality      *quality.Result        `json:"quality,omitempty"`

	// Field baru Phase 2B: argmax asli model, selalu salah satu dari enam
	// kelas. Berbeda dengan `prediction` yang tetap bernilai "unknown" pada
	// hasil berkeyakinan rendah demi kompatibilitas.
	ModelPrediction string `json:"model_prediction,omitempty"`
}

type FeedbackRequest struct {
	PredictionID int64  `json:"prediction_id"`
	CorrectLabel string `json:"correct_label"`
	UserNote     string `json:"user_note"`
	// IsValidatedByExpert wajib dinyatakan secara sadar oleh pengirim dan
	// default-nya false. Status admin tidak otomatis berarti validasi ahli.
	//
	// Identitas pemverifikasi TIDAK diambil dari sini: verified_by_user_id
	// selalu berasal dari sesi login.
	IsValidatedByExpert bool `json:"is_validated_by_expert"`
}

func NewServer(cfg config.Config, store *database.Store, inferenceService *inference.Service) *Server {
	return &Server{
		config:    cfg,
		store:     store,
		inference: inferenceService,
		quality:   quality.New(cfg.Quality),
	}
}

func (s *Server) Routes() http.Handler {
	router := chi.NewRouter()
	router.Use(middleware.RequestID)
	router.Use(middleware.RealIP)
	router.Use(middleware.Logger)
	router.Use(middleware.Recoverer)
	router.Use(corsMiddleware)

	// Publik: petani tidak perlu login untuk scan dan membaca info penyakit.
	router.Get("/health", s.handleHealth)
	router.Get("/api/model-info", s.handleModelInfo)
	router.Get("/api/diseases", s.handleDiseases)
	router.Get("/api/diseases/{className}", s.handleDiseaseDetail)
	// Gambar milik halaman (contoh foto di Panduan). Publik: halaman
	// Panduan dibaca tanpa login.
	router.Get("/api/app-assets", s.handleAppAssets)
	router.Post("/api/predict", s.handlePredict)
	router.Post("/api/predict/quality-check", s.handleQualityCheck)
	router.Get("/api/history", s.handleHistory)
	router.Post("/api/auth/login", s.handleLogin)

	// Verifikasi hasil prediksi memerlukan sesi admin sejak Phase 2B.
	//
	// Sebelumnya endpoint ini terbuka untuk umum, tetapi identitas
	// pemverifikasi tidak dapat dipertanggungjawabkan kalau siapa pun boleh
	// mengirimkannya. Audit pemanggil: satu-satunya yang memakai endpoint ini
	// adalah halaman verifikasi admin, jadi perubahan ini tidak memutus alur
	// pengguna biasa. Path-nya sengaja dipertahankan agar klien yang sudah
	// menyimpan URL ini cukup menambahkan header Authorization.
	router.With(s.requireAuth).Post("/api/feedback", s.handleFeedback)
	router.Handle("/storage/*", http.StripPrefix("/storage/", http.FileServer(http.Dir("./storage"))))

	// Semua yang di bawah ini butuh token sesi admin.
	router.Route("/api/admin", func(r chi.Router) {
		r.Use(s.requireAuth)

		r.Get("/stats", s.handleAdminStats)
		r.Get("/analytics", s.handleAdminAnalytics)

		// Riwayat prediksi lengkap dengan status verifikasi persisten.
		r.Get("/predictions", s.handleAdminPredictions)
		r.Get("/predictions/{id}/feedback", s.handleAdminPredictionFeedback)
		r.Delete("/predictions/{id}", s.handleDeletePrediction)

		// Evaluasi lapangan, dihitung dari feedback terverifikasi ahli.
		r.Get("/model/field-metrics", s.handleFieldMetrics)
		r.Get("/model/field-evaluation.csv", s.handleFieldEvaluationCSV)
		r.Get("/model/retraining-candidates.csv", s.handleRetrainingCandidatesCSV)

		r.Get("/training-runs", s.handleTrainingRuns)
		r.Get("/model-versions", s.handleModelVersions)

		r.Get("/me", s.handleMe)
		r.Post("/logout", s.handleLogout)
		r.Post("/change-password", s.handleChangePassword)

		r.Put("/diseases/{id}", s.handleUpdateDisease)
		r.Put("/diseases/{id}/medicines", s.handleSetDiseaseMedicines)
		r.Post("/diseases/{id}/photo", s.handleUploadDiseasePhoto)
		r.Delete("/diseases/{id}/photo", s.handleDeleteDiseasePhoto)

		r.Post("/app-assets/{slug}/photo", s.handleUploadAppAssetPhoto)
		r.Delete("/app-assets/{slug}/photo", s.handleDeleteAppAssetPhoto)

		r.Get("/medicines", s.handleListMedicines)
		r.Post("/medicines", s.handleCreateMedicine)
		r.Put("/medicines/{id}", s.handleUpdateMedicine)
		r.Delete("/medicines/{id}", s.handleDeleteMedicine)
		r.Post("/medicines/{id}/photo", s.handleUploadMedicinePhoto)
	})

	return router
}

func corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status":                   "ok",
		"model_ready":              s.inference.Ready(),
		"model_error":              s.inference.InitError(),
		"model_version":            s.config.ModelVersion,
		"quality_validation_ready": s.quality.Enabled(),
	})
}

func (s *Server) handleModelInfo(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"model_name":           "EfficientNetV2B0 Snapshot Ensemble",
		"model_version":        s.config.ModelVersion,
		"model_path":           s.config.ModelPath,
		"model_ready":          s.inference.Ready(),
		"model_error":          s.inference.InitError(),
		"input_name":           s.inference.InputName(),
		"output_name":          s.inference.OutputName(),
		"classes":              disease.Classes,
		"confidence_threshold": s.config.ConfidenceThreshold,
	})
}

func (s *Server) handleDiseases(w http.ResponseWriter, r *http.Request) {
	classes, err := s.store.GetDiseaseClasses()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, classes)
}

func (s *Server) handleDiseaseDetail(w http.ResponseWriter, r *http.Request) {
	className := chi.URLParam(r, "className")
	item, err := s.store.GetDiseaseClass(className)
	if err != nil {
		writeError(w, http.StatusNotFound, "Penyakit tidak ditemukan: "+className)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

// openUploadedImage menjalankan seluruh validasi unggahan yang sudah ada:
// batas ukuran body, batas ukuran berkas, dan daftar ekstensi yang diizinkan.
// Dipakai bersama oleh /api/predict dan /api/predict/quality-check supaya
// aturan unggahan kedua endpoint tidak pernah berbeda.
//
// Mengembalikan false kalau permintaan sudah dijawab dengan error.
func (s *Server) openUploadedImage(w http.ResponseWriter, r *http.Request) (multipart.File, *multipart.FileHeader, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, s.config.MaxUploadBytes()+1024)
	if err := r.ParseMultipartForm(s.config.MaxUploadBytes()); err != nil {
		writeError(w, http.StatusBadRequest, "Upload gagal atau file melebihi batas ukuran.")
		return nil, nil, false
	}

	file, header, err := r.FormFile("image")
	if err != nil {
		writeError(w, http.StatusBadRequest, "Field multipart 'image' wajib diisi.")
		return nil, nil, false
	}

	if header.Size > s.config.MaxUploadBytes() {
		file.Close()
		writeError(w, http.StatusBadRequest, fmt.Sprintf("Ukuran file maksimal %d MB.", s.config.MaxUploadMB))
		return nil, nil, false
	}
	if err := storage.ValidateExtension(header.Filename); err != nil {
		file.Close()
		writeError(w, http.StatusBadRequest, err.Error())
		return nil, nil, false
	}

	return file, header, true
}

// handleQualityCheck memeriksa kualitas foto tanpa menjalankan model dan tanpa
// menyimpan berkas apa pun. Frontend memanggilnya sebelum meminta prediksi.
func (s *Server) handleQualityCheck(w http.ResponseWriter, r *http.Request) {
	file, _, ok := s.openUploadedImage(w, r)
	if !ok {
		return
	}
	defer file.Close()

	// Ekstensi berkas hanya petunjuk; keputusan akhir ada pada decoder.
	result := s.quality.Analyze(file)
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) handlePredict(w http.ResponseWriter, r *http.Request) {
	if !s.inference.Ready() {
		writeError(w, http.StatusServiceUnavailable, "Model ONNX belum siap. Jalankan training dan pastikan onnxruntime.dll tersedia.")
		return
	}

	file, header, ok := s.openUploadedImage(w, r)
	if !ok {
		return
	}
	defer file.Close()

	// Gerbang kualitas dijalankan SEBELUM berkas disimpan.
	//
	// Urutan ini dipilih supaya foto yang ditolak tidak pernah meninggalkan
	// berkas yatim di storage. Alternatifnya adalah menyimpan dulu lalu
	// menghapus saat ditolak, tetapi itu berarti menaruh operasi hapus berkas
	// di jalur permintaan - risiko yang tidak perlu diambil untuk sesuatu yang
	// bisa dicegah sejak awal.
	//
	// Pemeriksaan ini hanya MEMBACA aliran unggahan. Piksel yang nanti masuk
	// ke model tetap diproses preprocessing dari berkas tersimpan, tanpa
	// perubahan apa pun.
	qualityResult := s.quality.Analyze(file)
	if qualityResult.Supported && !qualityResult.OK {
		writeJSON(w, http.StatusUnprocessableEntity, QualityRejectedResponse{
			Status:       "quality_rejected",
			ResultStatus: ResultStatusQualityError,
			Reason:       qualityResult.Reason,
			Message:      qualityResult.Message,
			Quality:      qualityResult,
		})
		return
	}

	// Decoder di atas sudah memajukan penunjuk baca, jadi harus dikembalikan
	// ke awal sebelum berkas disalin. Kalau ini gagal, berkas yang tersimpan
	// akan terpotong, sehingga permintaan dihentikan alih-alih menyimpan data
	// rusak.
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		writeError(w, http.StatusInternalServerError, "Berkas unggahan tidak dapat dibaca ulang. Silakan coba lagi.")
		return
	}

	savedPath, err := storage.SaveUploadedFile(file, header, s.config.UploadDir)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	inputTensor, err := preprocessing.ImageToNHWCTensor(savedPath)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	result, err := s.inference.Predict(inputTensor)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	level := disease.ConfidenceLevel(result.Confidence)
	uncertainty := inference.ComputeUncertainty(result.Probability)

	// Probabilities dan uncertainty disimpan sebagai JSON. Nilainya divalidasi
	// lebih dulu, tetapi TIDAK diubah atau dinormalisasi ulang: yang tersimpan
	// harus sama persis dengan keluaran model.
	probabilitiesJSON := encodeProbabilities(result.Probability)
	uncertaintyJSON := encodeJSON(uncertainty)

	// Hasil pemeriksaan kualitas ikut dikirim sebagai bahan pemantauan. Nilai
	// ini tidak mengubah prediksi.
	var qualityPayload *quality.Result
	if qualityResult.Supported {
		qualityPayload = &qualityResult
	}

	visualResult, err := visualization.GenerateIndicativeHeatmap(savedPath, s.config.VisualizationDir, result.ClassName)
	if err != nil {
		log.Printf("visualisasi heatmap gagal: %v", err)
	}
	if result.Confidence < s.config.ConfidenceThreshold {
		// Kelas asli model TETAP disimpan meskipun keyakinannya rendah.
		// Sebelum Phase 2B kolom ini diisi "unknown" sehingga informasi
		// kelasnya hilang selamanya - padahal keyakinan rendah hanya berarti
		// hasilnya perlu diverifikasi, bukan bahwa gambar di luar enam kelas.
		predictionID, _ := s.store.InsertPrediction(database.PredictionRecord{
			ImagePath:         savedPath,
			VisualizationPath: visualResult.URL,
			PredictedClass:    result.ClassName,
			ModelPrediction:   result.ClassName,
			Confidence:        result.Confidence,
			ConfidenceLevel:   "low",
			ResultStatus:      ResultStatusReviewRequired,
			ProbabilitiesJSON: probabilitiesJSON,
			UncertaintyJSON:   uncertaintyJSON,
			ModelVersion:      s.config.ModelVersion,
		})
		writeJSON(w, http.StatusOK, PredictResponse{
			Status: "low_confidence",
			// Field `prediction` dipertahankan bernilai "unknown" demi
			// kompatibilitas klien lama yang sudah membaca kontrak ini.
			// Klien baru memakai result_status dan model_prediction.
			Prediction:        "unknown",
			ModelPrediction:   result.ClassName,
			Confidence:        result.Confidence,
			ConfidencePercent: fmt.Sprintf("%.2f%%", result.Confidence*100),
			ConfidenceLevel:   "low",
			// Keyakinan rendah berarti hasilnya perlu diverifikasi, BUKAN
			// bahwa gambar berada di luar enam kelas. Penolakan open-set
			// belum tersedia, jadi status unknown tidak pernah dikirim.
			ResultStatus:          ResultStatusReviewRequired,
			Message:               "Model belum cukup yakin. Ambil ulang foto dengan pencahayaan lebih baik.",
			Recommendation:        "Pastikan daun terlihat jelas, memenuhi area foto, dan mendapat pencahayaan cukup.",
			PredictionID:          predictionID,
			Probabilities:         result.Probability,
			Uncertainty:           &uncertainty,
			Quality:               qualityPayload,
			VisualizationImageURL: visualResult.URL,
			VisualizationNote:     visualResult.Note,
		})
		return
	}

	classInfo, err := s.store.GetDiseaseClass(result.ClassName)
	if err != nil {
		// Fallback kalau kelas belum ada isinya di database.
		classInfo.DisplayName = result.ClassName
		classInfo.Treatment = disease.DefaultRecommendation(result.ClassName)
		classInfo.Recommendation = classInfo.Treatment
	}

	// result_status berasal dari confidence_level yang sudah dihitung backend.
	// Frontend tidak boleh menghitung ambangnya sendiri.
	resultStatus := ResultStatusReviewRequired
	if level == "high" {
		resultStatus = ResultStatusHighConfidence
	}

	predictionID, err := s.store.InsertPrediction(database.PredictionRecord{
		ImagePath:         savedPath,
		VisualizationPath: visualResult.URL,
		PredictedClass:    result.ClassName,
		ModelPrediction:   result.ClassName,
		Confidence:        result.Confidence,
		ConfidenceLevel:   level,
		ResultStatus:      resultStatus,
		ProbabilitiesJSON: probabilitiesJSON,
		UncertaintyJSON:   uncertaintyJSON,
		ModelVersion:      s.config.ModelVersion,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, PredictResponse{
		Status:                "success",
		Prediction:            result.ClassName,
		ModelPrediction:       result.ClassName,
		DisplayName:           classInfo.DisplayName,
		Confidence:            result.Confidence,
		ConfidencePercent:     fmt.Sprintf("%.2f%%", result.Confidence*100),
		ConfidenceLevel:       level,
		ResultStatus:          resultStatus,
		Uncertainty:           &uncertainty,
		Quality:               qualityPayload,
		ScientificName:        classInfo.ScientificName,
		SuperCategory:         classInfo.SuperCategory,
		Description:           classInfo.Description,
		Symptoms:              classInfo.Symptoms,
		Treatment:             classInfo.Treatment,
		Recommendation:        classInfo.Recommendation,
		ModelVersion:          s.config.ModelVersion,
		PredictionID:          predictionID,
		Probabilities:         result.Probability,
		VisualizationImageURL: visualResult.URL,
		VisualizationNote:     visualResult.Note,
		Medicines:             classInfo.Medicines,
	})
}

func (s *Server) handleHistory(w http.ResponseWriter, r *http.Request) {
	limit := 50
	if value := r.URL.Query().Get("limit"); value != "" {
		parsed, err := strconv.Atoi(value)
		if err == nil && parsed > 0 && parsed <= 200 {
			limit = parsed
		}
	}
	history, err := s.store.GetHistory(limit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, history)
}

// encodeProbabilities memvalidasi lalu menyandikan probabilities apa adanya.
//
// Yang diperiksa: panjangnya harus sama dengan jumlah kelas model, dan semua
// nilainya harus berhingga serta berada di rentang 0..1. Nilai TIDAK pernah
// dinormalisasi ulang - kalau tidak lolos pemeriksaan, yang disimpan kosong
// sehingga tidak ada angka meragukan yang mengendap di database.
func encodeProbabilities(probabilities []float64) string {
	if len(probabilities) != len(disease.Classes) {
		log.Printf("probabilities tidak disimpan: panjang %d, seharusnya %d", len(probabilities), len(disease.Classes))
		return ""
	}

	sum := 0.0
	for _, value := range probabilities {
		if math.IsNaN(value) || math.IsInf(value, 0) || value < 0 || value > 1 {
			log.Printf("probabilities tidak disimpan: nilai di luar rentang (%v)", value)
			return ""
		}
		sum += value
	}
	// Toleransi longgar; hanya menjaring keluaran yang jelas bukan distribusi.
	if math.Abs(sum-1.0) > 0.05 {
		log.Printf("probabilities tidak disimpan: jumlahnya %v, seharusnya mendekati 1", sum)
		return ""
	}

	return encodeJSON(probabilities)
}

func encodeJSON(value any) string {
	encoded, err := json.Marshal(value)
	if err != nil {
		log.Printf("gagal menyandikan JSON: %v", err)
		return ""
	}
	return string(encoded)
}

// handleFeedback menyimpan verifikasi admin.
//
// Endpoint ini kini memerlukan sesi admin. Sebelum Phase 2B ia terbuka untuk
// umum, tetapi satu-satunya pemanggilnya adalah halaman verifikasi admin, dan
// identitas pemverifikasi tidak mungkin dipercaya kalau siapa pun boleh
// mengirimnya.
func (s *Server) handleFeedback(w http.ResponseWriter, r *http.Request) {
	user, ok := userFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "Sesi tidak valid.")
		return
	}

	var request FeedbackRequest
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		writeError(w, http.StatusBadRequest, "Body JSON tidak valid.")
		return
	}
	if request.PredictionID <= 0 {
		writeError(w, http.StatusBadRequest, "prediction_id wajib valid.")
		return
	}
	if !database.ValidCorrectLabels[request.CorrectLabel] {
		writeError(w, http.StatusBadRequest, "Label aktual tidak dikenali. Pilih salah satu kelas model atau 'Di Luar 6 Kelas'.")
		return
	}

	// Identitas pemverifikasi diambil dari sesi login, tidak pernah dari body
	// permintaan.
	id, err := s.store.InsertFeedback(database.FeedbackInput{
		PredictionID:        request.PredictionID,
		CorrectLabel:        request.CorrectLabel,
		UserNote:            request.UserNote,
		IsValidatedByExpert: request.IsValidatedByExpert,
		VerifiedByUserID:    user.ID,
	})
	if err != nil {
		if errors.Is(err, database.ErrNotFound) {
			writeError(w, http.StatusNotFound, "Prediksi tidak ditemukan.")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	prediction, err := s.store.GetPrediction(request.PredictionID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusCreated, map[string]any{
		"status":              "success",
		"feedback_id":         id,
		"verification_status": database.ComputeVerificationStatus(prediction.ModelPrediction, request.CorrectLabel),
	})
}

// handleAdminPredictions mengirim riwayat prediksi lengkap dengan status
// verifikasinya, sehingga halaman admin dapat memuat ulang status yang sudah
// tersimpan.
func (s *Server) handleAdminPredictions(w http.ResponseWriter, r *http.Request) {
	limit := 200
	if value := r.URL.Query().Get("limit"); value != "" {
		parsed, err := strconv.Atoi(value)
		if err == nil && parsed > 0 && parsed <= 500 {
			limit = parsed
		}
	}

	items, err := s.store.GetAdminPredictions(limit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, items)
}

// handleDeletePrediction menghapus satu hasil identifikasi beserta
// verifikasi dan berkas fotonya.
//
// Urutannya disengaja: baris database dihapus lebih dulu, berkas menyusul.
// Kalau dibalik dan penghapusan database gagal, riwayat akan menunjuk ke foto
// yang sudah tidak ada.
func (s *Server) handleDeletePrediction(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	prediction, err := s.store.DeletePrediction(id)
	if err != nil {
		if errors.Is(err, database.ErrNotFound) {
			writeError(w, http.StatusNotFound, "Hasil identifikasi tidak ditemukan.")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	removed := s.removePredictionFiles(prediction)

	writeJSON(w, http.StatusOK, map[string]any{
		"status":        "success",
		"prediction_id": id,
		"files_removed": removed,
	})
}

// removePredictionFiles menghapus foto dan visualisasi milik satu prediksi.
//
// Berkas yang masih dipakai baris riwayat lain sengaja dibiarkan. Kegagalan
// menghapus berkas TIDAK menggagalkan permintaan: barisnya sudah terhapus,
// dan berkas sisa hanya memakan ruang, bukan merusak data.
func (s *Server) removePredictionFiles(prediction database.PredictionHistory) int {
	shared, err := s.store.IsStoredFileShared(prediction.ImagePath, prediction.VisualizationPath)
	if err != nil {
		log.Printf("gagal memeriksa pemakaian berkas prediksi %d: %v", prediction.ID, err)
		return 0
	}
	if shared {
		log.Printf("berkas prediksi %d masih dipakai baris lain, tidak dihapus", prediction.ID)
		return 0
	}

	// Tiap berkas dicari di direktori yang memang menyimpannya, sesuai
	// konfigurasi. Dengan begitu penghapusan tidak pernah menyentuh berkas di
	// luar folder penyimpanan.
	targets := []string{
		storage.ResolveStoredFile(s.config.UploadDir, prediction.ImagePath),
		storage.ResolveStoredFile(s.config.VisualizationDir, prediction.VisualizationPath),
	}

	removed := 0
	for _, path := range targets {
		if path == "" {
			continue
		}
		if err := os.Remove(path); err != nil {
			if !os.IsNotExist(err) {
				log.Printf("gagal menghapus berkas %s: %v", path, err)
			}
			continue
		}
		removed++
	}
	return removed
}

// handleAdminPredictionFeedback mengirim seluruh jejak verifikasi satu
// prediksi, terbaru lebih dulu.
func (s *Server) handleAdminPredictionFeedback(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	items, err := s.store.GetFeedbackHistory(id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (s *Server) handleAdminStats(w http.ResponseWriter, r *http.Request) {
	stats, err := s.store.GetAdminStats()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"prediction_count": stats.PredictionCount,
		"feedback_count":   stats.FeedbackCount,
		"class_count":      stats.ClassCount,
		"model_ready":      s.inference.Ready(),
		"model_version":    s.config.ModelVersion,
	})
}

// handleAdminAnalytics memasok agregasi untuk grafik halaman admin. Rentang
// hari dipakai bersama oleh semua grafik di tab tersebut.
func (s *Server) handleAdminAnalytics(w http.ResponseWriter, r *http.Request) {
	days := 30
	if value := r.URL.Query().Get("days"); value != "" {
		parsed, err := strconv.Atoi(value)
		if err == nil && parsed > 0 {
			days = parsed
		}
	}

	data, err := s.store.GetAnalytics(days)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, data)
}

func (s *Server) handleTrainingRuns(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.GetTrainingRuns()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (s *Server) handleModelVersions(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.GetModelVersions()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, ErrorResponse{Status: "error", Message: message})
}
