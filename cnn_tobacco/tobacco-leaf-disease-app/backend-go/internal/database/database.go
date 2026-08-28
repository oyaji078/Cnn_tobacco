package database

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

type Store struct {
	DB *sql.DB
}

type DiseaseClass struct {
	ID             int64      `json:"id"`
	ClassName      string     `json:"class_name"`
	DisplayName    string     `json:"display_name"`
	ScientificName string     `json:"scientific_name"`
	SuperCategory  string     `json:"super_category"`
	Description    string     `json:"description"`
	Symptoms       string     `json:"symptoms"`
	Treatment      string     `json:"treatment"`
	Recommendation string     `json:"recommendation"`
	ImagePath      string     `json:"image_path"`
	CreatedAt      string     `json:"created_at"`
	UpdatedAt      string     `json:"updated_at"`
	Medicines      []Medicine `json:"medicines,omitempty"`
}

type Medicine struct {
	ID               int64  `json:"id"`
	Name             string `json:"name"`
	ActiveIngredient string `json:"active_ingredient"`
	Category         string `json:"category"`
	Dosage           string `json:"dosage"`
	Description      string `json:"description"`
	PhotoPath        string `json:"photo_path"`
	UsageNote        string `json:"usage_note,omitempty"`
	CreatedAt        string `json:"created_at"`
	UpdatedAt        string `json:"updated_at"`
}

type User struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email"`
	Role  string `json:"role"`
}

type PredictionHistory struct {
	ID                int64   `json:"id"`
	ImagePath         string  `json:"image_path"`
	VisualizationPath string  `json:"visualization_path,omitempty"`
	PredictedClass    string  `json:"predicted_class"`
	DisplayName       string  `json:"display_name,omitempty"`
	Confidence        float64 `json:"confidence"`
	ConfidenceLevel   string  `json:"confidence_level"`
	ModelVersion      string  `json:"model_version"`
	CreatedAt         string  `json:"created_at"`

	// Kolom Phase 2B. Field lama di atas dipertahankan apa adanya.
	//
	// ModelPrediction adalah argmax asli model dan menjadi sumber kebenaran
	// yang baru. Kosong hanya untuk baris lama yang kelasnya tidak dapat
	// dipulihkan.
	ModelPrediction string `json:"model_prediction,omitempty"`
	ResultStatus    string `json:"result_status,omitempty"`

	// nil (bukan array kosong) untuk baris lama, sehingga di JSON menjadi null
	// dan frontend tahu bahwa datanya memang tidak ada - bukan nol.
	Probabilities []float64       `json:"probabilities"`
	Uncertainty   json.RawMessage `json:"uncertainty"`

	// Penanda baris lama yang kelas aslinya tidak tersimpan. Dihitung, bukan
	// disimpan, supaya tidak ada kolom yang bisa basi.
	LegacyPredictionUnrecoverable bool `json:"legacy_prediction_unrecoverable,omitempty"`
}

// PredictionRecord adalah data satu prediksi yang akan disimpan.
type PredictionRecord struct {
	ImagePath         string
	VisualizationPath string
	// PredictedClass dipertahankan untuk kompatibilitas klien lama dan sejak
	// Phase 2B selalu diisi kelas asli, tidak pernah lagi "unknown".
	PredictedClass    string
	ModelPrediction   string
	Confidence        float64
	ConfidenceLevel   string
	ResultStatus      string
	ProbabilitiesJSON string
	UncertaintyJSON   string
	ModelVersion      string
}

type TrainingRun struct {
	ID             int64   `json:"id"`
	DatasetPath    string  `json:"dataset_path"`
	DatasetVersion string  `json:"dataset_version"`
	ModelName      string  `json:"model_name"`
	Backbone       string  `json:"backbone"`
	Epochs         int64   `json:"epochs"`
	SnapshotCount  int64   `json:"snapshot_count"`
	BestSnapshot   string  `json:"best_snapshot"`
	Accuracy       float64 `json:"accuracy"`
	MacroF1        float64 `json:"macro_f1"`
	Status         string  `json:"status"`
	CreatedAt      string  `json:"created_at"`
}

type ModelVersion struct {
	ID            int64   `json:"id"`
	ModelName     string  `json:"model_name"`
	Version       string  `json:"version"`
	Format        string  `json:"format"`
	FilePath      string  `json:"file_path"`
	Accuracy      float64 `json:"accuracy"`
	MacroF1       float64 `json:"macro_f1"`
	RecallAverage float64 `json:"recall_average"`
	Status        string  `json:"status"`
	CreatedAt     string  `json:"created_at"`
}

type AdminStats struct {
	PredictionCount int64 `json:"prediction_count"`
	FeedbackCount   int64 `json:"feedback_count"`
	ClassCount      int64 `json:"class_count"`
}

func Open(dbPath string, migrationsDir string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil && filepath.Dir(dbPath) != "." {
		return nil, err
	}

	db, err := sql.Open("sqlite3", dbPath)
	if err != nil {
		return nil, err
	}

	store := &Store{DB: db}
	if _, err := db.Exec("PRAGMA foreign_keys = ON;"); err != nil {
		return nil, err
	}
	if err := store.RunMigrations(migrationsDir); err != nil {
		return nil, err
	}
	if err := store.EnsureCompatibilityColumns(); err != nil {
		return nil, err
	}
	return store, nil
}

func (s *Store) Close() error {
	if s.DB == nil {
		return nil
	}
	return s.DB.Close()
}

// RunMigrations menjalankan tiap file SQL tepat sekali dan mencatatnya di
// schema_migrations. Tanpa pencatatan ini, seed konten penyakit akan
// menimpa editan admin setiap backend dinyalakan ulang.
func (s *Store) RunMigrations(migrationsDir string) error {
	files, err := filepath.Glob(filepath.Join(migrationsDir, "*.sql"))
	if err != nil {
		return err
	}
	sort.Strings(files)
	if len(files) == 0 {
		return errors.New("tidak ada file migration SQL")
	}

	if _, err := s.DB.Exec(`
		CREATE TABLE IF NOT EXISTS schema_migrations (
			filename TEXT PRIMARY KEY,
			applied_at DATETIME DEFAULT CURRENT_TIMESTAMP
		)
	`); err != nil {
		return err
	}

	for _, file := range files {
		name := filepath.Base(file)

		var applied int
		if err := s.DB.QueryRow(`SELECT COUNT(*) FROM schema_migrations WHERE filename = ?`, name).Scan(&applied); err != nil {
			return err
		}
		if applied > 0 {
			continue
		}

		content, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		if _, err := s.DB.Exec(string(content)); err != nil {
			return fmt.Errorf("migration gagal %s: %w", name, err)
		}
		if _, err := s.DB.Exec(`INSERT INTO schema_migrations (filename) VALUES (?)`, name); err != nil {
			return err
		}
		log.Printf("migration diterapkan: %s", name)
	}
	return nil
}

func (s *Store) EnsureCompatibilityColumns() error {
	exists, err := s.columnExists("prediction_history", "visualization_path")
	if err != nil {
		return err
	}
	if !exists {
		if _, err := s.DB.Exec(`ALTER TABLE prediction_history ADD COLUMN visualization_path TEXT`); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) columnExists(tableName string, columnName string) (bool, error) {
	rows, err := s.DB.Query(`PRAGMA table_info(` + tableName + `)`)
	if err != nil {
		return false, err
	}
	defer rows.Close()

	for rows.Next() {
		var cid int
		var name string
		var columnType string
		var notNull int
		var defaultValue any
		var primaryKey int
		if err := rows.Scan(&cid, &name, &columnType, &notNull, &defaultValue, &primaryKey); err != nil {
			return false, err
		}
		if name == columnName {
			return true, nil
		}
	}
	return false, rows.Err()
}

const diseaseColumns = `
	id, class_name, display_name,
	COALESCE(scientific_name, ''), COALESCE(super_category, ''),
	COALESCE(description, ''), COALESCE(symptoms, ''),
	COALESCE(treatment, ''), COALESCE(recommendation, ''),
	COALESCE(image_path, ''),
	COALESCE(created_at, ''), COALESCE(updated_at, '')
`

func scanDiseaseClass(scanner interface{ Scan(...any) error }) (DiseaseClass, error) {
	var item DiseaseClass
	err := scanner.Scan(
		&item.ID, &item.ClassName, &item.DisplayName,
		&item.ScientificName, &item.SuperCategory,
		&item.Description, &item.Symptoms,
		&item.Treatment, &item.Recommendation,
		&item.ImagePath,
		&item.CreatedAt, &item.UpdatedAt,
	)
	return item, err
}

func (s *Store) GetDiseaseClasses() ([]DiseaseClass, error) {
	rows, err := s.DB.Query(`SELECT ` + diseaseColumns + ` FROM disease_classes ORDER BY display_name ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := []DiseaseClass{}
	for rows.Next() {
		item, err := scanDiseaseClass(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return s.attachMedicines(result)
}

func (s *Store) GetDiseaseClass(className string) (DiseaseClass, error) {
	row := s.DB.QueryRow(`SELECT `+diseaseColumns+` FROM disease_classes WHERE class_name = ?`, className)
	item, err := scanDiseaseClass(row)
	if err != nil {
		return item, err
	}
	medicines, err := s.GetMedicinesForDisease(item.ID)
	if err != nil {
		return item, err
	}
	item.Medicines = medicines
	return item, nil
}

// attachMedicines mengisi daftar obat untuk tiap penyakit dalam satu query,
// menghindari N+1 saat halaman daftar penyakit dimuat.
func (s *Store) attachMedicines(classes []DiseaseClass) ([]DiseaseClass, error) {
	if len(classes) == 0 {
		return classes, nil
	}

	rows, err := s.DB.Query(`
		SELECT dm.disease_class_id, m.id, m.name, COALESCE(m.active_ingredient, ''),
		       COALESCE(m.category, ''), COALESCE(m.dosage, ''), COALESCE(m.description, ''),
		       COALESCE(m.photo_path, ''), COALESCE(dm.usage_note, '')
		FROM disease_medicines dm
		JOIN medicines m ON m.id = dm.medicine_id
		ORDER BY m.name ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	grouped := map[int64][]Medicine{}
	for rows.Next() {
		var diseaseID int64
		var item Medicine
		if err := rows.Scan(&diseaseID, &item.ID, &item.Name, &item.ActiveIngredient,
			&item.Category, &item.Dosage, &item.Description, &item.PhotoPath, &item.UsageNote); err != nil {
			return nil, err
		}
		grouped[diseaseID] = append(grouped[diseaseID], item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	for i := range classes {
		classes[i].Medicines = grouped[classes[i].ID]
	}
	return classes, nil
}

func (s *Store) InsertPrediction(record PredictionRecord) (int64, error) {
	result, err := s.DB.Exec(`
		INSERT INTO prediction_history (
			image_path, visualization_path, predicted_class, model_prediction,
			confidence, confidence_level, result_status,
			probabilities_json, uncertainty_json, model_version, created_at
		)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`,
		record.ImagePath, record.VisualizationPath, record.PredictedClass, nullIfEmpty(record.ModelPrediction),
		record.Confidence, record.ConfidenceLevel, record.ResultStatus,
		nullIfEmpty(record.ProbabilitiesJSON), nullIfEmpty(record.UncertaintyJSON),
		record.ModelVersion, time.Now().UTC().Format(time.RFC3339),
	)
	if err != nil {
		return 0, err
	}
	return result.LastInsertId()
}

// nullIfEmpty menjaga kolom baru tetap NULL untuk data yang memang tidak ada,
// sehingga baris tanpa data dapat dibedakan dari baris berisi string kosong.
func nullIfEmpty(value string) any {
	if value == "" {
		return nil
	}
	return value
}

const historyColumns = `
	ph.id, ph.image_path, ph.predicted_class,
	COALESCE(dc.display_name, ph.predicted_class) AS display_name,
	ph.confidence, ph.confidence_level, ph.model_version, ph.created_at,
	COALESCE(ph.visualization_path, ''),
	ph.model_prediction, COALESCE(ph.result_status, ''),
	ph.probabilities_json, ph.uncertainty_json
`

// scanHistoryRow membaca satu baris riwayat, termasuk kolom Phase 2B yang
// masih NULL pada baris lama.
func scanHistoryRow(scanner interface{ Scan(...any) error }) (PredictionHistory, error) {
	var item PredictionHistory
	var modelPrediction, probabilitiesJSON, uncertaintyJSON sql.NullString

	err := scanner.Scan(
		&item.ID, &item.ImagePath, &item.PredictedClass, &item.DisplayName,
		&item.Confidence, &item.ConfidenceLevel, &item.ModelVersion, &item.CreatedAt,
		&item.VisualizationPath,
		&modelPrediction, &item.ResultStatus,
		&probabilitiesJSON, &uncertaintyJSON,
	)
	if err != nil {
		return item, err
	}

	item.ModelPrediction = modelPrediction.String
	// Baris lama tidak punya kelas asli yang dapat dipulihkan. Ditandai
	// eksplisit supaya UI menjelaskannya, bukan menebak.
	item.LegacyPredictionUnrecoverable = !modelPrediction.Valid || modelPrediction.String == ""

	// JSON tersimpan diteruskan apa adanya. Kalau isinya rusak, field-nya
	// dibiarkan kosong daripada menggagalkan seluruh permintaan riwayat.
	if probabilitiesJSON.Valid && probabilitiesJSON.String != "" {
		var values []float64
		if err := json.Unmarshal([]byte(probabilitiesJSON.String), &values); err == nil {
			item.Probabilities = values
		}
	}
	if uncertaintyJSON.Valid && json.Valid([]byte(uncertaintyJSON.String)) {
		item.Uncertainty = json.RawMessage(uncertaintyJSON.String)
	}

	return item, nil
}

func (s *Store) GetHistory(limit int) ([]PredictionHistory, error) {
	rows, err := s.DB.Query(`
		SELECT `+historyColumns+`
		FROM prediction_history ph
		LEFT JOIN disease_classes dc ON dc.class_name = ph.predicted_class
		ORDER BY ph.created_at DESC, ph.id DESC
		LIMIT ?
	`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	// Harus slice kosong, bukan nil. Slice nil di-marshal jadi JSON null dan
	// membuat frontend gagal saat memanggil .length pada daftar kosong.
	result := []PredictionHistory{}
	for rows.Next() {
		item, err := scanHistoryRow(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

// DeletePrediction menghapus satu hasil identifikasi beserta seluruh
// verifikasinya.
//
// Baris feedback dihapus lebih dulu karena foreign key-nya menunjuk ke
// prediction_history; tanpa itu penghapusan ditolak. Keduanya berada dalam
// satu transaksi supaya tidak pernah ada feedback yang menggantung tanpa
// prediksi induk.
//
// Data prediksi dikembalikan agar pemanggil tahu berkas mana yang perlu
// dibersihkan setelah transaksi berhasil.
func (s *Store) DeletePrediction(id int64) (PredictionHistory, error) {
	prediction, err := s.GetPrediction(id)
	if err != nil {
		return prediction, err
	}

	tx, err := s.DB.Begin()
	if err != nil {
		return prediction, err
	}
	defer tx.Rollback()

	if _, err := tx.Exec(`DELETE FROM feedback WHERE prediction_id = ?`, id); err != nil {
		return prediction, err
	}

	result, err := tx.Exec(`DELETE FROM prediction_history WHERE id = ?`, id)
	if err != nil {
		return prediction, err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return prediction, err
	}
	if affected != 1 {
		return prediction, fmt.Errorf("penghapusan membatalkan %d baris, seharusnya 1", affected)
	}

	if err := tx.Commit(); err != nil {
		return prediction, err
	}
	return prediction, nil
}

// IsStoredFileShared memberi tahu apakah sebuah berkas masih dipakai baris
// riwayat lain. Dipakai sebelum menghapus berkas dari disk supaya foto milik
// prediksi lain tidak ikut hilang.
func (s *Store) IsStoredFileShared(imagePath string, visualizationPath string) (bool, error) {
	var total int
	err := s.DB.QueryRow(`
		SELECT COUNT(*) FROM prediction_history
		WHERE (? <> '' AND image_path = ?) OR (? <> '' AND visualization_path = ?)
	`, imagePath, imagePath, visualizationPath, visualizationPath).Scan(&total)
	return total > 0, err
}

// GetPrediction mengambil satu baris riwayat, dipakai untuk memastikan
// prediction_id pada feedback benar-benar ada.
func (s *Store) GetPrediction(id int64) (PredictionHistory, error) {
	row := s.DB.QueryRow(`
		SELECT `+historyColumns+`
		FROM prediction_history ph
		LEFT JOIN disease_classes dc ON dc.class_name = ph.predicted_class
		WHERE ph.id = ?
	`, id)

	item, err := scanHistoryRow(row)
	if errors.Is(err, sql.ErrNoRows) {
		return item, ErrNotFound
	}
	return item, err
}

func (s *Store) GetAdminStats() (AdminStats, error) {
	var stats AdminStats
	if err := s.DB.QueryRow(`SELECT COUNT(*) FROM prediction_history`).Scan(&stats.PredictionCount); err != nil {
		return stats, err
	}
	if err := s.DB.QueryRow(`SELECT COUNT(*) FROM feedback`).Scan(&stats.FeedbackCount); err != nil {
		return stats, err
	}
	if err := s.DB.QueryRow(`SELECT COUNT(*) FROM disease_classes`).Scan(&stats.ClassCount); err != nil {
		return stats, err
	}
	return stats, nil
}

func (s *Store) GetTrainingRuns() ([]TrainingRun, error) {
	rows, err := s.DB.Query(`
		SELECT id, COALESCE(dataset_path, ''), COALESCE(dataset_version, ''), COALESCE(model_name, ''),
		       COALESCE(backbone, ''), COALESCE(epochs, 0), COALESCE(snapshot_count, 0),
		       COALESCE(best_snapshot, ''), COALESCE(accuracy, 0), COALESCE(macro_f1, 0),
		       COALESCE(status, ''), created_at
		FROM training_runs
		ORDER BY created_at DESC, id DESC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := []TrainingRun{}
	for rows.Next() {
		var item TrainingRun
		if err := rows.Scan(&item.ID, &item.DatasetPath, &item.DatasetVersion, &item.ModelName, &item.Backbone, &item.Epochs, &item.SnapshotCount, &item.BestSnapshot, &item.Accuracy, &item.MacroF1, &item.Status, &item.CreatedAt); err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

func (s *Store) GetModelVersions() ([]ModelVersion, error) {
	rows, err := s.DB.Query(`
		SELECT id, COALESCE(model_name, ''), COALESCE(version, ''), COALESCE(format, ''),
		       COALESCE(file_path, ''), COALESCE(accuracy, 0), COALESCE(macro_f1, 0),
		       COALESCE(recall_average, 0), COALESCE(status, ''), created_at
		FROM model_versions
		ORDER BY created_at DESC, id DESC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := []ModelVersion{}
	for rows.Next() {
		var item ModelVersion
		if err := rows.Scan(&item.ID, &item.ModelName, &item.Version, &item.Format, &item.FilePath, &item.Accuracy, &item.MacroF1, &item.RecallAverage, &item.Status, &item.CreatedAt); err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, rows.Err()
}
