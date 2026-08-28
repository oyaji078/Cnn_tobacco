package database

import (
	"database/sql"
	"errors"
	"time"
)

// Verifikasi hasil prediksi oleh admin.
//
// Prinsip: status verifikasi SELALU dihitung backend dari label aktual yang
// dikirim dibandingkan dengan prediksi asli model. Frontend tidak pernah
// menentukan statusnya sendiri.

// Label aktual yang sah. Enam kelas model ditambah satu penanda bahwa objek
// pada foto berada di luar cakupan model.
//
// out_of_scope BUKAN keluaran model dan tidak pernah menjadi kelas prediksi;
// ia hanya label penilaian dari admin/ahli.
var ValidCorrectLabels = map[string]bool{
	"brown_spot":   true,
	"cmv":          true,
	"frog_eye":     true,
	"healthy":      true,
	"tmv":          true,
	"wildfire":     true,
	"out_of_scope": true,
}

const (
	VerificationUnverified = "unverified"
	VerificationConfirmed  = "confirmed"
	VerificationIncorrect  = "incorrect"
	VerificationOutOfScope = "out_of_scope"

	// VerificationIndeterminate dipakai untuk baris riwayat lama yang prediksi
	// aslinya tidak tersimpan (hasil "unknown" dari mekanisme lama, atau
	// keluaran taksonomi 16 kelas sebelum model ini). Labelnya tetap dicatat
	// karena berguna untuk evaluasi di kemudian hari, tetapi benar atau
	// salahnya model TIDAK dapat ditentukan - dan menebaknya sama dengan
	// mengarang data.
	VerificationIndeterminate = "indeterminate"
)

// MaxUserNoteLength membatasi catatan verifikasi agar satu baris feedback
// tidak dapat dipakai menitipkan data besar.
const MaxUserNoteLength = 1000

type Feedback struct {
	ID                 int64  `json:"id"`
	PredictionID       int64  `json:"prediction_id"`
	CorrectLabel       string `json:"correct_label"`
	UserNote           string `json:"user_note,omitempty"`
	VerificationStatus string `json:"verification_status"`
	VerifiedAt         string `json:"verified_at,omitempty"`
	CreatedAt          string `json:"created_at"`

	// IsValidatedByExpert adalah dimensi TERPISAH dari verification_status.
	//
	// Status menyatakan apakah prediksi model cocok dengan label; flag ini
	// menyatakan seberapa kuat label itu sendiri. Admin yang meninjau hasil
	// tidak dengan sendirinya seorang ahli, jadi nilainya harus dinyatakan
	// secara eksplisit dan default-nya false.
	IsValidatedByExpert bool `json:"is_validated_by_expert"`

	// VerifiedBy diisi dari tabel users. Tidak pernah memuat password_hash.
	VerifiedBy *User `json:"verified_by,omitempty"`
}

type FeedbackInput struct {
	PredictionID int64
	CorrectLabel string
	UserNote     string
	// IsValidatedByExpert hanya boleh true kalau admin menyatakannya secara
	// sadar. Nilai nol (false) adalah default yang benar: sekadar login
	// sebagai admin bukan bukti bahwa label sudah dikonfirmasi ahli.
	IsValidatedByExpert bool
	// VerifiedByUserID berasal dari sesi login, bukan dari body permintaan.
	VerifiedByUserID int64
}

// ComputeVerificationStatus menentukan status dari perbandingan label aktual
// dengan prediksi asli model.
//
//	label out_of_scope                      -> out_of_scope
//	prediksi model tidak diketahui (legacy)  -> indeterminate
//	label sama dengan prediksi model         -> confirmed
//	label berbeda                            -> incorrect
func ComputeVerificationStatus(modelPrediction, correctLabel string) string {
	if correctLabel == "out_of_scope" {
		return VerificationOutOfScope
	}
	if modelPrediction == "" {
		return VerificationIndeterminate
	}
	if correctLabel == modelPrediction {
		return VerificationConfirmed
	}
	return VerificationIncorrect
}

// InsertFeedback menyimpan verifikasi baru.
//
// Verifikasi ulang TIDAK menimpa baris lama: setiap penilaian disimpan sebagai
// baris baru sehingga riwayat koreksi tetap utuh sebagai jejak audit. Status
// terkini diambil dari baris feedback paling akhir.
func (s *Store) InsertFeedback(input FeedbackInput) (int64, error) {
	if !ValidCorrectLabels[input.CorrectLabel] {
		return 0, errors.New("label aktual tidak dikenali")
	}

	prediction, err := s.GetPrediction(input.PredictionID)
	if err != nil {
		return 0, err
	}

	note := input.UserNote
	if len(note) > MaxUserNoteLength {
		note = note[:MaxUserNoteLength]
	}

	status := ComputeVerificationStatus(prediction.ModelPrediction, input.CorrectLabel)
	now := time.Now().UTC().Format(time.RFC3339)

	result, err := s.DB.Exec(`
		INSERT INTO feedback (
			prediction_id, correct_label, user_note, is_validated_by_expert,
			created_at, verified_by_user_id, verification_status, verified_at
		)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
	`, input.PredictionID, input.CorrectLabel, note, input.IsValidatedByExpert, now,
		nullIfZero(input.VerifiedByUserID), status, now)
	if err != nil {
		return 0, err
	}
	return result.LastInsertId()
}

func nullIfZero(value int64) any {
	if value == 0 {
		return nil
	}
	return value
}

const feedbackColumns = `
	f.id, f.prediction_id, f.correct_label, COALESCE(f.user_note, ''),
	COALESCE(f.verification_status, ''), COALESCE(f.verified_at, ''), f.created_at,
	COALESCE(f.is_validated_by_expert, 0),
	f.verified_by_user_id, u.name, u.email, u.role
`

func scanFeedbackRow(scanner interface{ Scan(...any) error }) (Feedback, error) {
	var item Feedback
	var userID sql.NullInt64
	var name, email, role sql.NullString

	err := scanner.Scan(
		&item.ID, &item.PredictionID, &item.CorrectLabel, &item.UserNote,
		&item.VerificationStatus, &item.VerifiedAt, &item.CreatedAt,
		&item.IsValidatedByExpert,
		&userID, &name, &email, &role,
	)
	if err != nil {
		return item, err
	}

	if userID.Valid {
		item.VerifiedBy = &User{
			ID:    userID.Int64,
			Name:  name.String,
			Email: email.String,
			Role:  role.String,
		}
	}
	return item, nil
}

// GetLatestFeedbackByPrediction mengembalikan feedback TERBARU untuk tiap
// prediksi dalam satu query, menghindari N+1 saat halaman verifikasi dimuat.
func (s *Store) GetLatestFeedbackByPrediction() (map[int64]Feedback, error) {
	// Baris terakhir per prediction_id: id terbesar dipakai sebagai penentu
	// karena selalu naik, sehingga tidak bergantung pada resolusi detik
	// created_at ketika dua verifikasi terjadi pada detik yang sama.
	rows, err := s.DB.Query(`
		SELECT ` + feedbackColumns + `
		FROM feedback f
		LEFT JOIN users u ON u.id = f.verified_by_user_id
		WHERE f.id IN (SELECT MAX(id) FROM feedback GROUP BY prediction_id)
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

// GetFeedbackHistory mengembalikan seluruh jejak verifikasi satu prediksi,
// terbaru lebih dulu.
func (s *Store) GetFeedbackHistory(predictionID int64) ([]Feedback, error) {
	rows, err := s.DB.Query(`
		SELECT `+feedbackColumns+`
		FROM feedback f
		LEFT JOIN users u ON u.id = f.verified_by_user_id
		WHERE f.prediction_id = ?
		ORDER BY f.id DESC
	`, predictionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := []Feedback{}
	for rows.Next() {
		item, err := scanFeedbackRow(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

// AdminPrediction adalah baris riwayat lengkap dengan status verifikasinya.
type AdminPrediction struct {
	PredictionHistory
	VerificationStatus string    `json:"verification_status"`
	LatestFeedback     *Feedback `json:"latest_feedback,omitempty"`
}

// GetAdminPredictions menggabungkan riwayat prediksi dengan verifikasi
// terbarunya. Status dihitung ulang di sini dari data tersimpan, bukan diambil
// dari klien.
func (s *Store) GetAdminPredictions(limit int) ([]AdminPrediction, error) {
	history, err := s.GetHistory(limit)
	if err != nil {
		return nil, err
	}

	latest, err := s.GetLatestFeedbackByPrediction()
	if err != nil {
		return nil, err
	}

	result := make([]AdminPrediction, 0, len(history))
	for _, item := range history {
		entry := AdminPrediction{
			PredictionHistory:  item,
			VerificationStatus: VerificationUnverified,
		}

		if feedback, ok := latest[item.ID]; ok {
			copied := feedback
			entry.LatestFeedback = &copied
			entry.VerificationStatus = feedback.VerificationStatus
			// Baris feedback lama (sebelum Phase 2B) belum menyimpan status,
			// jadi dihitung ulang dari data yang ada.
			if entry.VerificationStatus == "" {
				entry.VerificationStatus = ComputeVerificationStatus(item.ModelPrediction, feedback.CorrectLabel)
			}
		}
		result = append(result, entry)
	}
	return result, nil
}
