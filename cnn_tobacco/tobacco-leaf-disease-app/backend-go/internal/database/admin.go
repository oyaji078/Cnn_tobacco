package database

import (
	"database/sql"
	"errors"
	"time"
)

var ErrNotFound = errors.New("data tidak ditemukan")

const medicineColumns = `
	id, name, COALESCE(active_ingredient, ''), COALESCE(category, ''),
	COALESCE(dosage, ''), COALESCE(description, ''), COALESCE(photo_path, ''),
	COALESCE(created_at, ''), COALESCE(updated_at, '')
`

func scanMedicine(scanner interface{ Scan(...any) error }) (Medicine, error) {
	var item Medicine
	err := scanner.Scan(
		&item.ID, &item.Name, &item.ActiveIngredient, &item.Category,
		&item.Dosage, &item.Description, &item.PhotoPath,
		&item.CreatedAt, &item.UpdatedAt,
	)
	return item, err
}

func nowStamp() string {
	return time.Now().UTC().Format(time.RFC3339)
}

// --------------------------------------------------------------------------
// Obat
// --------------------------------------------------------------------------

func (s *Store) GetMedicines() ([]Medicine, error) {
	rows, err := s.DB.Query(`SELECT ` + medicineColumns + ` FROM medicines ORDER BY name ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := []Medicine{}
	for rows.Next() {
		item, err := scanMedicine(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

func (s *Store) GetMedicine(id int64) (Medicine, error) {
	row := s.DB.QueryRow(`SELECT `+medicineColumns+` FROM medicines WHERE id = ?`, id)
	item, err := scanMedicine(row)
	if errors.Is(err, sql.ErrNoRows) {
		return item, ErrNotFound
	}
	return item, err
}

func (s *Store) GetMedicinesForDisease(diseaseID int64) ([]Medicine, error) {
	rows, err := s.DB.Query(`
		SELECT m.id, m.name, COALESCE(m.active_ingredient, ''), COALESCE(m.category, ''),
		       COALESCE(m.dosage, ''), COALESCE(m.description, ''), COALESCE(m.photo_path, ''),
		       COALESCE(dm.usage_note, '')
		FROM disease_medicines dm
		JOIN medicines m ON m.id = dm.medicine_id
		WHERE dm.disease_class_id = ?
		ORDER BY m.name ASC
	`, diseaseID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := []Medicine{}
	for rows.Next() {
		var item Medicine
		if err := rows.Scan(&item.ID, &item.Name, &item.ActiveIngredient, &item.Category,
			&item.Dosage, &item.Description, &item.PhotoPath, &item.UsageNote); err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

func (s *Store) CreateMedicine(item Medicine) (int64, error) {
	result, err := s.DB.Exec(`
		INSERT INTO medicines (name, active_ingredient, category, dosage, description, photo_path, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
	`, item.Name, item.ActiveIngredient, item.Category, item.Dosage, item.Description, item.PhotoPath, nowStamp(), nowStamp())
	if err != nil {
		return 0, err
	}
	return result.LastInsertId()
}

func (s *Store) UpdateMedicine(id int64, item Medicine) error {
	result, err := s.DB.Exec(`
		UPDATE medicines
		SET name = ?, active_ingredient = ?, category = ?, dosage = ?, description = ?, updated_at = ?
		WHERE id = ?
	`, item.Name, item.ActiveIngredient, item.Category, item.Dosage, item.Description, nowStamp(), id)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) UpdateMedicinePhoto(id int64, photoPath string) error {
	result, err := s.DB.Exec(`UPDATE medicines SET photo_path = ?, updated_at = ? WHERE id = ?`, photoPath, nowStamp(), id)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) DeleteMedicine(id int64) error {
	result, err := s.DB.Exec(`DELETE FROM medicines WHERE id = ?`, id)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

// --------------------------------------------------------------------------
// Konten penyakit
// --------------------------------------------------------------------------

// UpdateDiseaseClass memperbarui teks penyakit saja.
//
// image_path SENGAJA tidak ikut ditulis di sini. Sebelumnya kolom itu ikut
// di-set dari payload, dan karena form teks di halaman admin tidak pernah
// mengirim image_path, setiap penyimpanan teks menimpanya dengan string kosong
// — foto yang sudah diunggah lenyap tanpa pesan apa pun. Foto punya jalurnya
// sendiri lewat UpdateDiseaseImage dan ClearDiseaseImage.
func (s *Store) UpdateDiseaseClass(id int64, item DiseaseClass) error {
	result, err := s.DB.Exec(`
		UPDATE disease_classes
		SET display_name = ?, scientific_name = ?, super_category = ?,
		    description = ?, symptoms = ?, treatment = ?, recommendation = ?, updated_at = ?
		WHERE id = ?
	`, item.DisplayName, item.ScientificName, item.SuperCategory,
		item.Description, item.Symptoms, item.Treatment, item.Recommendation, nowStamp(), id)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

// DiseaseImagePath mengembalikan foto yang sedang terpasang. Dipakai handler
// upload dan hapus untuk mengetahui berkas lama mana yang perlu dibuang, supaya
// folder storage tidak menumpuk gambar yatim.
func (s *Store) DiseaseImagePath(id int64) (string, error) {
	var path sql.NullString
	err := s.DB.QueryRow(`SELECT image_path FROM disease_classes WHERE id = ?`, id).Scan(&path)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", err
	}
	return path.String, nil
}

// UpdateDiseaseImage memasang foto acuan. Kirim string kosong untuk melepasnya.
func (s *Store) UpdateDiseaseImage(id int64, imagePath string) error {
	result, err := s.DB.Exec(
		`UPDATE disease_classes SET image_path = ?, updated_at = ? WHERE id = ?`,
		nullIfEmpty(imagePath), nowStamp(), id)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

// --------------------------------------------------------------------------
// Gambar milik halaman
// --------------------------------------------------------------------------

// AppAsset adalah satu slot gambar yang menempel pada halaman, bukan pada satu
// baris data. Slug-nya ditetapkan lewat migration, jadi admin hanya mengisi
// atau mengosongkan slot yang memang sudah dikenal halaman.
type AppAsset struct {
	Slug        string  `json:"slug"`
	Label       string  `json:"label"`
	Description string  `json:"description"`
	ImagePath   string  `json:"image_path"`
	UpdatedAt   *string `json:"updated_at"`
}

func (s *Store) GetAppAssets() ([]AppAsset, error) {
	rows, err := s.DB.Query(`
		SELECT slug, label, description, COALESCE(image_path, ''), updated_at
		FROM app_assets
		ORDER BY slug
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	assets := make([]AppAsset, 0, 4)
	for rows.Next() {
		var item AppAsset
		if err := rows.Scan(&item.Slug, &item.Label, &item.Description, &item.ImagePath, &item.UpdatedAt); err != nil {
			return nil, err
		}
		assets = append(assets, item)
	}
	return assets, rows.Err()
}

func (s *Store) AppAssetImagePath(slug string) (string, error) {
	var path sql.NullString
	err := s.DB.QueryRow(`SELECT image_path FROM app_assets WHERE slug = ?`, slug).Scan(&path)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", err
	}
	return path.String, nil
}

// UpdateAppAssetImage memasang gambar pada slot yang sudah ada. Slot baru tidak
// pernah dibuat di sini: slug yang tidak dikenal berarti halaman tidak akan
// pernah menampilkannya, jadi lebih baik ditolak daripada tersimpan diam-diam.
func (s *Store) UpdateAppAssetImage(slug string, imagePath string) error {
	result, err := s.DB.Exec(
		`UPDATE app_assets SET image_path = ?, updated_at = ? WHERE slug = ?`,
		nullIfEmpty(imagePath), nowStamp(), slug)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

// SetDiseaseMedicines mengganti seluruh tautan obat untuk satu penyakit.
type DiseaseMedicineLink struct {
	MedicineID int64  `json:"medicine_id"`
	UsageNote  string `json:"usage_note"`
}

func (s *Store) SetDiseaseMedicines(diseaseID int64, links []DiseaseMedicineLink) error {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.Exec(`DELETE FROM disease_medicines WHERE disease_class_id = ?`, diseaseID); err != nil {
		return err
	}
	for _, link := range links {
		if _, err := tx.Exec(`
			INSERT INTO disease_medicines (disease_class_id, medicine_id, usage_note)
			VALUES (?, ?, ?)
		`, diseaseID, link.MedicineID, link.UsageNote); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// --------------------------------------------------------------------------
// Pengguna dan sesi
// --------------------------------------------------------------------------

func (s *Store) GetUserPasswordHash(email string) (User, string, error) {
	var user User
	var hash string
	err := s.DB.QueryRow(`
		SELECT id, COALESCE(name, ''), email, COALESCE(password_hash, ''), COALESCE(role, 'admin')
		FROM users WHERE email = ?
	`, email).Scan(&user.ID, &user.Name, &user.Email, &hash, &user.Role)
	if errors.Is(err, sql.ErrNoRows) {
		return user, "", ErrNotFound
	}
	return user, hash, err
}

func (s *Store) CountUsers() (int64, error) {
	var count int64
	err := s.DB.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&count)
	return count, err
}

func (s *Store) CreateUser(name string, email string, passwordHash string, role string) (int64, error) {
	result, err := s.DB.Exec(`
		INSERT INTO users (name, email, password_hash, role, created_at)
		VALUES (?, ?, ?, ?, ?)
	`, name, email, passwordHash, role, nowStamp())
	if err != nil {
		return 0, err
	}
	return result.LastInsertId()
}

func (s *Store) UpdateUserPassword(id int64, passwordHash string) error {
	_, err := s.DB.Exec(`UPDATE users SET password_hash = ? WHERE id = ?`, passwordHash, id)
	return err
}

func (s *Store) CreateSession(token string, userID int64, expiresAt time.Time) error {
	_, err := s.DB.Exec(`
		INSERT INTO sessions (token, user_id, expires_at, created_at)
		VALUES (?, ?, ?, ?)
	`, token, userID, expiresAt.UTC().Format(time.RFC3339), nowStamp())
	return err
}

// GetSessionUser mengembalikan pemilik token yang masih berlaku.
func (s *Store) GetSessionUser(token string) (User, error) {
	var user User
	var expiresAt string
	err := s.DB.QueryRow(`
		SELECT u.id, COALESCE(u.name, ''), u.email, COALESCE(u.role, 'admin'), s.expires_at
		FROM sessions s
		JOIN users u ON u.id = s.user_id
		WHERE s.token = ?
	`, token).Scan(&user.ID, &user.Name, &user.Email, &user.Role, &expiresAt)
	if errors.Is(err, sql.ErrNoRows) {
		return user, ErrNotFound
	}
	if err != nil {
		return user, err
	}

	deadline, err := time.Parse(time.RFC3339, expiresAt)
	if err != nil {
		return user, err
	}
	if time.Now().UTC().After(deadline) {
		_ = s.DeleteSession(token)
		return User{}, ErrNotFound
	}
	return user, nil
}

func (s *Store) DeleteSession(token string) error {
	_, err := s.DB.Exec(`DELETE FROM sessions WHERE token = ?`, token)
	return err
}

func (s *Store) DeleteExpiredSessions() error {
	_, err := s.DB.Exec(`DELETE FROM sessions WHERE expires_at < ?`, nowStamp())
	return err
}
