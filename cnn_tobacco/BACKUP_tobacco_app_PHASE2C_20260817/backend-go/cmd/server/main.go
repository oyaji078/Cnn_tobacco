package main

import (
	"log"
	"net/http"
	"os"
	"strings"

	"tobacco-leaf-disease-app/backend-go/internal/api"
	"tobacco-leaf-disease-app/backend-go/internal/auth"
	"tobacco-leaf-disease-app/backend-go/internal/config"
	"tobacco-leaf-disease-app/backend-go/internal/database"
	"tobacco-leaf-disease-app/backend-go/internal/disease"
	"tobacco-leaf-disease-app/backend-go/internal/inference"
)

// ensureAdminUser membuat akun admin pertama kalau tabel users masih kosong.
// Kredensialnya bisa diatur lewat ADMIN_EMAIL dan ADMIN_PASSWORD di file .env.
func ensureAdminUser(store *database.Store) error {
	count, err := store.CountUsers()
	if err != nil {
		return err
	}
	if count > 0 {
		return nil
	}

	email := strings.ToLower(strings.TrimSpace(os.Getenv("ADMIN_EMAIL")))
	if email == "" {
		email = "admin@tobacco.local"
	}
	password := os.Getenv("ADMIN_PASSWORD")
	if password == "" {
		password = "admin12345"
	}

	hash, err := auth.HashPassword(password)
	if err != nil {
		return err
	}
	if _, err := store.CreateUser("Administrator", email, hash, "admin"); err != nil {
		return err
	}

	log.Printf("=====================================================")
	log.Printf(" Akun admin dibuat: %s", email)
	log.Printf(" Password         : %s", password)
	log.Printf(" SEGERA ganti password lewat halaman admin.")
	log.Printf("=====================================================")
	return nil
}

func main() {
	cfg := config.Load()
	if err := cfg.EnsureDirectories(); err != nil {
		log.Fatalf("gagal menyiapkan direktori: %v", err)
	}

	store, err := database.Open(cfg.DBPath, "./migrations")
	if err != nil {
		log.Fatalf("database gagal dibuka: %v", err)
	}
	defer store.Close()

	if err := ensureAdminUser(store); err != nil {
		log.Fatalf("gagal menyiapkan akun admin: %v", err)
	}

	inferenceService := inference.NewService(cfg.ModelPath, cfg.OnnxRuntimeDLLPath, cfg.ModelVersion, disease.Classes)
	defer inferenceService.Close()

	server := api.NewServer(cfg, store, inferenceService)
	address := ":" + cfg.AppPort
	log.Printf("backend berjalan di http://localhost%s", address)
	log.Printf("model ready: %v", inferenceService.Ready())
	if err := http.ListenAndServe(address, server.Routes()); err != nil {
		log.Fatalf("server berhenti: %v", err)
	}
}
