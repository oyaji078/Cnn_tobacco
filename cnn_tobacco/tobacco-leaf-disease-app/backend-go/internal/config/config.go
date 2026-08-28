package config

import (
	"log"
	"os"
	"path/filepath"
	"strconv"

	"github.com/joho/godotenv"

	"tobacco-leaf-disease-app/backend-go/internal/quality"
)

type Config struct {
	AppPort             string
	DBPath              string
	ModelPath           string
	UploadDir           string
	VisualizationDir    string
	MaxUploadMB         int64
	ConfidenceThreshold float64
	ModelVersion        string
	OnnxRuntimeDLLPath  string

	// Ambang pemeriksaan kualitas foto. Semua default berasal dari
	// quality.DefaultConfig() yang dikalibrasi terhadap dataset dan foto
	// unggahan nyata; nilai di sini hanya menimpa kalau env-nya diisi.
	Quality quality.Config

	// FieldMetricsTargetPerClass adalah target jumlah sampel berlabel ahli per
	// kelas untuk dashboard evaluasi lapangan.
	//
	// Angka ini HANYA penanda kelengkapan data di antarmuka, bukan syarat
	// kecukupan statistik. Metrik tetap dihitung berapa pun sampelnya, dan
	// jumlah sampel selalu ikut ditampilkan.
	FieldMetricsTargetPerClass int
}

func Load() Config {
	if err := godotenv.Load(".env", "../.env"); err != nil {
		log.Printf("env file tidak ditemukan, memakai environment/default: %v", err)
	}

	return Config{
		AppPort:             getEnv("APP_PORT", "8080"),
		DBPath:              getEnv("DB_PATH", "./data/app.db"),
		ModelPath:           getEnv("MODEL_PATH", "./models/best_model.onnx"),
		UploadDir:           getEnv("UPLOAD_DIR", "./storage/uploaded_images"),
		VisualizationDir:    getEnv("VISUALIZATION_DIR", "./storage/visualizations"),
		MaxUploadMB:         getEnvInt64("MAX_UPLOAD_MB", 5),
		ConfidenceThreshold: getEnvFloat("CONFIDENCE_THRESHOLD", 0.60),
		ModelVersion:        getEnv("MODEL_VERSION", "efficientnetv2b0-snapshot-v1"),
		OnnxRuntimeDLLPath:  getEnv("ONNXRUNTIME_DLL_PATH", "./runtime/onnxruntime.dll"),
		Quality:             loadQualityConfig(),

		FieldMetricsTargetPerClass: int(getEnvInt64("FIELD_METRICS_TARGET_PER_CLASS", 20)),
	}
}

// loadQualityConfig memakai hasil kalibrasi sebagai default dan hanya menimpa
// nilai yang benar-benar diisi lewat environment.
func loadQualityConfig() quality.Config {
	defaults := quality.DefaultConfig()

	return quality.Config{
		Enabled:        getEnvBool("QUALITY_ENABLED", defaults.Enabled),
		MinWidth:       int(getEnvInt64("QUALITY_MIN_WIDTH", int64(defaults.MinWidth))),
		MinHeight:      int(getEnvInt64("QUALITY_MIN_HEIGHT", int64(defaults.MinHeight))),
		MinBrightness:  getEnvFloat("QUALITY_MIN_BRIGHTNESS", defaults.MinBrightness),
		MaxBrightness:  getEnvFloat("QUALITY_MAX_BRIGHTNESS", defaults.MaxBrightness),
		MinBlurScore:   getEnvFloat("QUALITY_MIN_BLUR_SCORE", defaults.MinBlurScore),
		MaxDarkRatio:   getEnvFloat("QUALITY_MAX_DARK_RATIO", defaults.MaxDarkRatio),
		MaxBrightRatio: getEnvFloat("QUALITY_MAX_BRIGHT_RATIO", defaults.MaxBrightRatio),
	}
}

func (c Config) MaxUploadBytes() int64 {
	return c.MaxUploadMB * 1024 * 1024
}

func (c Config) EnsureDirectories() error {
	paths := []string{
		filepath.Dir(c.DBPath),
		c.UploadDir,
		c.VisualizationDir,
		filepath.Dir(c.ModelPath),
		filepath.Dir(c.OnnxRuntimeDLLPath),
	}
	for _, path := range paths {
		if path == "." || path == "" {
			continue
		}
		if err := os.MkdirAll(path, 0o755); err != nil {
			return err
		}
	}
	return nil
}

func getEnv(key string, fallback string) string {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	return value
}

func getEnvInt64(key string, fallback int64) int64 {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	parsed, err := strconv.ParseInt(value, 10, 64)
	if err != nil {
		return fallback
	}
	return parsed
}

func getEnvBool(key string, fallback bool) bool {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	parsed, err := strconv.ParseBool(value)
	if err != nil {
		return fallback
	}
	return parsed
}

func getEnvFloat(key string, fallback float64) float64 {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	parsed, err := strconv.ParseFloat(value, 64)
	if err != nil {
		return fallback
	}
	return parsed
}
