package api

import (
	"encoding/csv"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"tobacco-leaf-disease-app/backend-go/internal/database"
	"tobacco-leaf-disease-app/backend-go/internal/metrics"
)

// Evaluasi lapangan: performa model dihitung dari prediksi nyata yang sudah
// diberi label oleh ahli.
//
// Ini TERPISAH dari evaluasi internal (hasil pengujian dataset resmi). Kedua
// angka menjawab pertanyaan berbeda dan tidak boleh dicampur.

// FieldMetricsResponse membungkus laporan metrik beserta konteksnya.
type FieldMetricsResponse struct {
	ModelVersion string `json:"model_version"`
	// GeneratedAt menegaskan bahwa angka ini dihitung saat permintaan datang,
	// bukan nilai tersimpan yang bisa basi.
	GeneratedAt string `json:"generated_at"`

	ExpertVerifiedCount int `json:"expert_verified_count"`
	TotalPredictions    int `json:"total_predictions"`
	TotalFeedback       int `json:"total_feedback"`

	metrics.Report
}

func (s *Server) handleFieldMetrics(w http.ResponseWriter, r *http.Request) {
	// Default memakai versi model yang sedang dilayani, supaya metrik model
	// lama tidak tercampur. Bisa ditimpa untuk menelaah versi tertentu, dan
	// `all` untuk sengaja menggabungkan semuanya.
	modelVersion := s.config.ModelVersion
	if requested := r.URL.Query().Get("model_version"); requested != "" {
		if requested == "all" {
			modelVersion = ""
		} else {
			modelVersion = requested
		}
	}

	samples, err := s.store.GetFieldEvaluationSamples(modelVersion)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	summary, err := s.store.GetFieldEvaluationSummary()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	report := metrics.Compute(toMetricSamples(samples), s.config.FieldMetricsTargetPerClass)

	writeJSON(w, http.StatusOK, FieldMetricsResponse{
		ModelVersion:        modelVersion,
		GeneratedAt:         time.Now().UTC().Format(time.RFC3339),
		ExpertVerifiedCount: len(samples),
		TotalPredictions:    summary.PredictionCount,
		TotalFeedback:       summary.FeedbackCount,
		Report:              report,
	})
}

func toMetricSamples(samples []database.FieldSample) []metrics.Sample {
	result := make([]metrics.Sample, 0, len(samples))
	for _, item := range samples {
		result = append(result, metrics.Sample{
			Actual:    item.ActualLabel,
			Predicted: item.ModelPrediction,
		})
	}
	return result
}

// handleFieldEvaluationCSV mengekspor seluruh sampel berlabel ahli, termasuk
// yang berlabel out_of_scope, untuk ditelaah di luar aplikasi.
func (s *Server) handleFieldEvaluationCSV(w http.ResponseWriter, r *http.Request) {
	modelVersion := s.config.ModelVersion
	if requested := r.URL.Query().Get("model_version"); requested != "" {
		if requested == "all" {
			modelVersion = ""
		} else {
			modelVersion = requested
		}
	}

	samples, err := s.store.GetFieldEvaluationSamples(modelVersion)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeSampleCSV(w, "field-evaluation.csv", samples, false)
}

// handleRetrainingCandidatesCSV mengekspor kandidat label untuk dataset
// berikutnya.
//
// Hanya sampel berlabel ahli dengan kelas di dalam enam kelas final yang ikut.
// Berkas ini BUKAN dataset training final: ia masih harus ditinjau manual
// (kualitas foto, duplikasi antar-daun, keseimbangan kelas).
func (s *Server) handleRetrainingCandidatesCSV(w http.ResponseWriter, r *http.Request) {
	samples, err := s.store.GetFieldEvaluationSamples(s.config.ModelVersion)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	candidates := make([]database.FieldSample, 0, len(samples))
	for _, item := range samples {
		// out_of_scope bukan kelas model, jadi tidak boleh menjadi label
		// training.
		if item.ActualLabel == metrics.OutOfScopeLabel {
			continue
		}
		if !database.ValidCorrectLabels[item.ActualLabel] {
			continue
		}
		candidates = append(candidates, item)
	}

	writeSampleCSV(w, "retraining-candidates.csv", candidates, true)
}

// writeSampleCSV menulis sampel sebagai CSV.
//
// Identitas pemverifikasi hanya disertakan sebagai id, bukan nama atau email,
// supaya berkas ekspor tidak membawa data pribadi lebih dari yang diperlukan.
func writeSampleCSV(w http.ResponseWriter, filename string, samples []database.FieldSample, forTraining bool) {
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))

	writer := csv.NewWriter(w)
	defer writer.Flush()

	header := []string{
		"prediction_id", "created_at", "model_version", "image_path",
		"model_prediction", "confidence", "result_status",
		"p_brown_spot", "p_cmv", "p_frog_eye", "p_healthy", "p_tmv", "p_wildfire",
		"actual_label", "verification_status", "is_validated_by_expert",
		"verified_at", "verified_by_user_id",
	}
	if err := writer.Write(header); err != nil {
		return
	}

	for _, item := range samples {
		record := []string{
			strconv.FormatInt(item.PredictionID, 10),
			item.CreatedAt,
			item.ModelVersion,
			item.ImagePath,
			item.ModelPrediction,
			strconv.FormatFloat(item.Confidence, 'f', 6, 64),
			item.ResultStatus,
		}
		record = append(record, probabilityColumns(item.Probabilities)...)
		record = append(record,
			item.ActualLabel,
			item.VerificationStatus,
			strconv.FormatBool(item.IsValidatedByExpert),
			item.VerifiedAt,
			strconv.FormatInt(item.VerifiedByUserID, 10),
		)

		if err := writer.Write(record); err != nil {
			return
		}
	}
}

// probabilityColumns mengembalikan enam kolom probabilitas sesuai urutan
// kelas model. Baris tanpa probabilities tersimpan menghasilkan sel kosong,
// bukan angka nol yang menyesatkan.
func probabilityColumns(probabilities []float64) []string {
	columns := make([]string, len(metrics.Classes))
	if len(probabilities) != len(metrics.Classes) {
		return columns
	}
	for i, value := range probabilities {
		columns[i] = strconv.FormatFloat(value, 'f', 6, 64)
	}
	return columns
}
