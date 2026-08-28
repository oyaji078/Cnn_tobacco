// Package auth menyediakan hashing password dan pembuatan token sesi.
//
// Sesi memakai token opaque yang disimpan di database, bukan JWT. Alasannya
// token seperti ini bisa dicabut kapan saja (cukup hapus barisnya) dan tidak
// perlu mengelola secret key yang kalau bocor membuat semua token valid.
package auth

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"strings"

	"golang.org/x/crypto/bcrypt"
)

// SessionDuration adalah masa berlaku token sesi admin.
const SessionDuration = 12 * 60 * 60 // detik (12 jam)

var ErrPasswordTooShort = errors.New("password minimal 8 karakter")

func HashPassword(password string) (string, error) {
	if len(password) < 8 {
		return "", ErrPasswordTooShort
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return string(hash), nil
}

func CheckPassword(hash string, password string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}

// GenerateToken menghasilkan token sesi acak 256-bit.
func GenerateToken() (string, error) {
	buffer := make([]byte, 32)
	if _, err := rand.Read(buffer); err != nil {
		return "", err
	}
	return hex.EncodeToString(buffer), nil
}

// BearerToken mengambil token dari header "Authorization: Bearer <token>".
func BearerToken(header string) string {
	const prefix = "Bearer "
	if len(header) <= len(prefix) || !strings.EqualFold(header[:len(prefix)], prefix) {
		return ""
	}
	return strings.TrimSpace(header[len(prefix):])
}
