package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"tobacco-leaf-disease-app/backend-go/internal/auth"
	"tobacco-leaf-disease-app/backend-go/internal/database"
	"tobacco-leaf-disease-app/backend-go/internal/storage"
)

// Foto obat disimpan di bawah ./storage supaya ikut terlayani oleh handler
// statis /storage/* yang sudah ada.
const (
	medicinePhotoDir       = "./storage/medicines"
	medicinePhotoURLPrefix = "/storage/medicines/"
)

type contextKey string

const userContextKey contextKey = "admin_user"

type LoginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type ChangePasswordRequest struct {
	CurrentPassword string `json:"current_password"`
	NewPassword     string `json:"new_password"`
}

// requireAuth menolak permintaan tanpa token sesi yang masih berlaku.
func (s *Server) requireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := auth.BearerToken(r.Header.Get("Authorization"))
		if token == "" {
			writeError(w, http.StatusUnauthorized, "Silakan login terlebih dahulu.")
			return
		}

		user, err := s.store.GetSessionUser(token)
		if err != nil {
			writeError(w, http.StatusUnauthorized, "Sesi tidak valid atau sudah berakhir. Silakan login ulang.")
			return
		}

		ctx := contextWithUser(r.Context(), user)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var request LoginRequest
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		writeError(w, http.StatusBadRequest, "Body JSON tidak valid.")
		return
	}

	email := strings.ToLower(strings.TrimSpace(request.Email))
	user, hash, err := s.store.GetUserPasswordHash(email)
	// Pesan error sengaja disamakan agar tidak membocorkan email mana yang terdaftar.
	if err != nil || !auth.CheckPassword(hash, request.Password) {
		writeError(w, http.StatusUnauthorized, "Email atau password salah.")
		return
	}

	token, err := auth.GenerateToken()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	expiresAt := time.Now().UTC().Add(auth.SessionDuration * time.Second)
	if err := s.store.CreateSession(token, user.ID, expiresAt); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	_ = s.store.DeleteExpiredSessions()

	writeJSON(w, http.StatusOK, map[string]any{
		"status":     "success",
		"token":      token,
		"expires_at": expiresAt.Format(time.RFC3339),
		"user":       user,
	})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	token := auth.BearerToken(r.Header.Get("Authorization"))
	if token != "" {
		_ = s.store.DeleteSession(token)
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "success"})
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	user, ok := userFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "Sesi tidak valid.")
		return
	}
	writeJSON(w, http.StatusOK, user)
}

func (s *Server) handleChangePassword(w http.ResponseWriter, r *http.Request) {
	user, ok := userFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "Sesi tidak valid.")
		return
	}

	var request ChangePasswordRequest
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		writeError(w, http.StatusBadRequest, "Body JSON tidak valid.")
		return
	}

	_, hash, err := s.store.GetUserPasswordHash(user.Email)
	if err != nil || !auth.CheckPassword(hash, request.CurrentPassword) {
		writeError(w, http.StatusUnauthorized, "Password lama salah.")
		return
	}

	newHash, err := auth.HashPassword(request.NewPassword)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.store.UpdateUserPassword(user.ID, newHash); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "success", "message": "Password berhasil diubah."})
}

// --------------------------------------------------------------------------
// Konten penyakit
// --------------------------------------------------------------------------

func (s *Server) handleUpdateDisease(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	var payload database.DiseaseClass
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeError(w, http.StatusBadRequest, "Body JSON tidak valid.")
		return
	}
	if strings.TrimSpace(payload.DisplayName) == "" {
		writeError(w, http.StatusBadRequest, "Nama tampilan wajib diisi.")
		return
	}

	if err := s.store.UpdateDiseaseClass(id, payload); err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "success"})
}

func (s *Server) handleSetDiseaseMedicines(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	var payload struct {
		Medicines []database.DiseaseMedicineLink `json:"medicines"`
	}
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeError(w, http.StatusBadRequest, "Body JSON tidak valid.")
		return
	}

	if err := s.store.SetDiseaseMedicines(id, payload.Medicines); err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "success"})
}

// --------------------------------------------------------------------------
// Obat
// --------------------------------------------------------------------------

func (s *Server) handleListMedicines(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.GetMedicines()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (s *Server) handleCreateMedicine(w http.ResponseWriter, r *http.Request) {
	var payload database.Medicine
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeError(w, http.StatusBadRequest, "Body JSON tidak valid.")
		return
	}
	if strings.TrimSpace(payload.Name) == "" {
		writeError(w, http.StatusBadRequest, "Nama obat wajib diisi.")
		return
	}

	id, err := s.store.CreateMedicine(payload)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"status": "success", "id": id})
}

func (s *Server) handleUpdateMedicine(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	var payload database.Medicine
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeError(w, http.StatusBadRequest, "Body JSON tidak valid.")
		return
	}
	if strings.TrimSpace(payload.Name) == "" {
		writeError(w, http.StatusBadRequest, "Nama obat wajib diisi.")
		return
	}

	if err := s.store.UpdateMedicine(id, payload); err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "success"})
}

func (s *Server) handleDeleteMedicine(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.store.DeleteMedicine(id); err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "success"})
}

func (s *Server) handleUploadMedicinePhoto(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if _, err := s.store.GetMedicine(id); err != nil {
		writeStoreError(w, err)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, s.config.MaxUploadBytes()+1024)
	if err := r.ParseMultipartForm(s.config.MaxUploadBytes()); err != nil {
		writeError(w, http.StatusBadRequest, "Upload gagal atau file melebihi batas ukuran.")
		return
	}

	file, header, err := r.FormFile("photo")
	if err != nil {
		writeError(w, http.StatusBadRequest, "Field multipart 'photo' wajib diisi.")
		return
	}
	defer file.Close()

	if err := storage.ValidateExtension(header.Filename); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	savedPath, err := storage.SaveUploadedFile(file, header, medicinePhotoDir)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	photoURL := medicinePhotoURLPrefix + filepath.Base(savedPath)
	if err := s.store.UpdateMedicinePhoto(id, photoURL); err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "success", "photo_path": photoURL})
}

// --------------------------------------------------------------------------
// Helper
// --------------------------------------------------------------------------

func contextWithUser(ctx context.Context, user database.User) context.Context {
	return context.WithValue(ctx, userContextKey, user)
}

func userFromContext(ctx context.Context) (database.User, bool) {
	user, ok := ctx.Value(userContextKey).(database.User)
	return user, ok
}

func pathID(r *http.Request, param string) (int64, error) {
	raw := chi.URLParam(r, param)
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return 0, errors.New("id tidak valid")
	}
	return id, nil
}

func writeStoreError(w http.ResponseWriter, err error) {
	if errors.Is(err, database.ErrNotFound) {
		writeError(w, http.StatusNotFound, "Data tidak ditemukan.")
		return
	}
	writeError(w, http.StatusInternalServerError, err.Error())
}
