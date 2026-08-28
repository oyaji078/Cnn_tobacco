package database

import (
	"encoding/json"
)

// Pengambilan sampel evaluasi lapangan.
//
// Aturan yang dipegang di sini menentukan sah tidaknya seluruh angka metrik,
// jadi penyaringannya dilakukan di satu tempat dan tidak diulang di lapisan
// lain.

// FieldSample adalah satu prediksi yang sudah punya label ahli.
type FieldSample struct {
	PredictionID    int64     `json:"prediction_id"`
	CreatedAt       string    `json:"created_at"`
	ModelVersion    string    `json:"model_version"`
	ImagePath       string    `json:"image_path"`
	ModelPrediction string    `json:"model_prediction"`
	Confidence      float64   `json:"confidence"`
	ResultStatus    string    `json:"result_status"`
	Probabilities   []float64 `json:"probabilities"`

	ActualLabel         string `json:"actual_label"`
	VerificationStatus  string `json:"verification_status"`
	IsValidatedByExpert bool   `json:"is_validated_by_expert"`
	VerifiedAt          string `json:"verified_at"`
	VerifiedByUserID    int64  `json:"verified_by_user_id"`
}

// latestExpertFeedbackSubquery memilih feedback ahli TERBARU per prediksi.
//
// Perbedaannya dengan feedback terbaru biasa penting: tinjauan admin biasa
// yang datang belakangan TIDAK boleh menggeser label ahli yang sudah ada.
// Untuk evaluasi ilmiah, yang berlaku adalah penilaian ahli paling akhir.
const latestExpertFeedbackSubquery = `
	SELECT MAX(id) FROM feedback WHERE is_validated_by_expert = 1 GROUP BY prediction_id
`

// GetLatestExpertFeedbackByPrediction mengembalikan feedback ahli terbaru
// untuk tiap prediksi yang memilikinya.
func (s *Store) GetLatestExpertFeedbackByPrediction() (map[int64]Feedback, error) {
	rows, err := s.DB.Query(`
		SELECT ` + feedbackColumns + `
		FROM feedback f
		LEFT JOIN users u ON u.id = f.verified_by_user_id
		WHERE f.id IN (` + latestExpertFeedbackSubquery + `)
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := map[int64]Feedback{}
	for rows.Next() {
		item, err := scanFeedbackRow(rows)
		if err != nil {
			return nil, err
		}
		result[item.PredictionID] = item
	}
	return result, rows.Err()
}

// GetFieldEvaluationSamples mengambil prediksi yang layak dievaluasi.
//
// Syarat yang diberlakukan query ini:
//
//  1. model_prediction tersedia dan termasuk enam kelas final. Baris lama yang
//     kelasnya tidak dapat dipulihkan otomatis gugur di sini.
//  2. ada feedback dengan is_validated_by_expert = 1. Tinjauan admin biasa
//     TIDAK pernah dianggap label kebenaran.
//  3. dipakai feedback ahli TERBARU untuk prediksi tersebut.
//
// Label out_of_scope ikut terbawa dan disaring oleh package metrics, karena
// jumlahnya tetap perlu dilaporkan terpisah.
//
// modelVersion kosong berarti seluruh versi; biasanya pemanggil mengisinya
// dengan versi model yang sedang aktif supaya metrik model berbeda tidak
// tercampur.
func (s *Store) GetFieldEvaluationSamples(modelVersion string) ([]FieldSample, error) {
	query := `
		SELECT ph.id, ph.created_at, COALESCE(ph.model_version, ''), ph.image_path,
		       ph.model_prediction, ph.confidence, COALESCE(ph.result_status, ''),
		       ph.probabilities_json,
		       f.correct_label, COALESCE(f.verification_status, ''),
		       COALESCE(f.is_validated_by_expert, 0), COALESCE(f.verified_at, ''),
		       COALESCE(f.verified_by_user_id, 0)
		FROM prediction_history ph
		JOIN feedback f ON f.prediction_id = ph.id
		WHERE f.id IN (` + latestExpertFeedbackSubquery + `)
		  AND ph.model_prediction IN ('brown_spot', 'cmv', 'frog_eye', 'healthy', 'tmv', 'wildfire')
	`
	arguments := []any{}
	if modelVersion != "" {
		query += " AND ph.model_version = ?"
		arguments = append(arguments, modelVersion)
	}
	query += " ORDER BY ph.id ASC"

	rows, err := s.DB.Query(query, arguments...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := []FieldSample{}
	for rows.Next() {
		var item FieldSample
		var probabilitiesJSON *string

		if err := rows.Scan(
			&item.PredictionID, &item.CreatedAt, &item.ModelVersion, &item.ImagePath,
			&item.ModelPrediction, &item.Confidence, &item.ResultStatus,
			&probabilitiesJSON,
			&item.ActualLabel, &item.VerificationStatus,
			&item.IsValidatedByExpert, &item.VerifiedAt, &item.VerifiedByUserID,
		); err != nil {
			return nil, err
		}

		if probabilitiesJSON != nil && *probabilitiesJSON != "" {
			var values []float64
			if err := json.Unmarshal([]byte(*probabilitiesJSON), &values); err == nil {
				item.Probabilities = values
			}
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

// FieldEvaluationSummary adalah hitungan mentah untuk konteks dashboard.
type FieldEvaluationSummary struct {
	PredictionCount     int `json:"prediction_count"`
	FeedbackCount       int `json:"feedback_count"`
	ExpertFeedbackCount int `json:"expert_feedback_count"`
	// ExpertVerifiedPredictions adalah jumlah prediksi berbeda yang punya
	// label ahli, bukan jumlah baris feedback.
	ExpertVerifiedPredictions int `json:"expert_verified_predictions"`
}

func (s *Store) GetFieldEvaluationSummary() (FieldEvaluationSummary, error) {
	var summary FieldEvaluationSummary

	queries := []struct {
		target *int
		query  string
	}{
		{&summary.PredictionCount, `SELECT COUNT(*) FROM prediction_history`},
		{&summary.FeedbackCount, `SELECT COUNT(*) FROM feedback`},
		{&summary.ExpertFeedbackCount, `SELECT COUNT(*) FROM feedback WHERE is_validated_by_expert = 1`},
		{&summary.ExpertVerifiedPredictions, `SELECT COUNT(DISTINCT prediction_id) FROM feedback WHERE is_validated_by_expert = 1`},
	}
	for _, item := range queries {
		if err := s.DB.QueryRow(item.query).Scan(item.target); err != nil {
			return summary, err
		}
	}
	return summary, nil
}
