package database

import (
	"sort"
	"time"
)

// Agregasi untuk grafik halaman admin. Semua angka dihitung ulang dari
// prediction_history supaya tidak perlu tabel ringkasan terpisah.

type DailyCount struct {
	Date  string `json:"date"`
	Total int64  `json:"total"`
}

type ClassCount struct {
	ClassName     string  `json:"class_name"`
	DisplayName   string  `json:"display_name"`
	Total         int64   `json:"total"`
	AvgConfidence float64 `json:"avg_confidence"`
}

type LevelCount struct {
	Level string `json:"level"`
	Total int64  `json:"total"`
}

type Analytics struct {
	RangeDays        int          `json:"range_days"`
	StartDate        string       `json:"start_date"`
	EndDate          string       `json:"end_date"`
	Total            int64        `json:"total"`
	AvgConfidence    float64      `json:"avg_confidence"`
	Daily            []DailyCount `json:"daily"`
	Classes          []ClassCount `json:"classes"`
	ConfidenceLevels []LevelCount `json:"confidence_levels"`
}

const maxAnalyticsDays = 365

// knownLevels menjaga urutan segmen grafik keyakinan tetap tinggi -> rendah,
// termasuk ketika salah satu level belum punya data sama sekali.
var knownLevels = []string{"high", "medium", "low"}

// GetAnalytics mengembalikan ringkasan prediksi untuk rentang `days` hari
// terakhir, dihitung inklusif sampai hari ini.
func (s *Store) GetAnalytics(days int) (Analytics, error) {
	if days <= 0 {
		days = 30
	}
	if days > maxAnalyticsDays {
		days = maxAnalyticsDays
	}

	end := time.Now().UTC()
	start := end.AddDate(0, 0, -(days - 1))
	startDate := start.Format("2006-01-02")

	result := Analytics{
		RangeDays:        days,
		StartDate:        startDate,
		EndDate:          end.Format("2006-01-02"),
		Daily:            []DailyCount{},
		Classes:          []ClassCount{},
		ConfidenceLevels: []LevelCount{},
	}

	if err := s.DB.QueryRow(`
		SELECT COUNT(*), COALESCE(AVG(confidence), 0)
		FROM prediction_history
		WHERE substr(created_at, 1, 10) >= ?
	`, startDate).Scan(&result.Total, &result.AvgConfidence); err != nil {
		return result, err
	}

	daily, err := s.dailyPredictionCounts(startDate, start, days)
	if err != nil {
		return result, err
	}
	result.Daily = daily

	classes, err := s.classDistribution(startDate)
	if err != nil {
		return result, err
	}
	result.Classes = classes

	levels, err := s.confidenceLevelCounts(startDate)
	if err != nil {
		return result, err
	}
	result.ConfidenceLevels = levels

	return result, nil
}

// dailyPredictionCounts mengisi hari tanpa prediksi dengan nol supaya garis
// tren tidak melompati tanggal kosong.
func (s *Store) dailyPredictionCounts(startDate string, start time.Time, days int) ([]DailyCount, error) {
	rows, err := s.DB.Query(`
		SELECT substr(created_at, 1, 10) AS day, COUNT(*)
		FROM prediction_history
		WHERE substr(created_at, 1, 10) >= ?
		GROUP BY day
	`, startDate)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	counts := map[string]int64{}
	for rows.Next() {
		var day string
		var total int64
		if err := rows.Scan(&day, &total); err != nil {
			return nil, err
		}
		counts[day] = total
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	series := make([]DailyCount, 0, days)
	for i := 0; i < days; i++ {
		day := start.AddDate(0, 0, i).Format("2006-01-02")
		series = append(series, DailyCount{Date: day, Total: counts[day]})
	}
	return series, nil
}

func (s *Store) classDistribution(startDate string) ([]ClassCount, error) {
	rows, err := s.DB.Query(`
		SELECT ph.predicted_class, COALESCE(dc.display_name, ''), COUNT(*), COALESCE(AVG(ph.confidence), 0)
		FROM prediction_history ph
		LEFT JOIN disease_classes dc ON dc.class_name = ph.predicted_class
		WHERE substr(ph.created_at, 1, 10) >= ?
		GROUP BY ph.predicted_class
		ORDER BY COUNT(*) DESC, ph.predicted_class ASC
	`, startDate)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := []ClassCount{}
	for rows.Next() {
		var item ClassCount
		if err := rows.Scan(&item.ClassName, &item.DisplayName, &item.Total, &item.AvgConfidence); err != nil {
			return nil, err
		}
		if item.DisplayName == "" {
			// Prediksi low confidence disimpan sebagai "unknown" dan tidak
			// punya baris di disease_classes.
			if item.ClassName == "unknown" {
				item.DisplayName = "Tidak dikenali"
			} else {
				item.DisplayName = item.ClassName
			}
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

func (s *Store) confidenceLevelCounts(startDate string) ([]LevelCount, error) {
	rows, err := s.DB.Query(`
		SELECT COALESCE(confidence_level, ''), COUNT(*)
		FROM prediction_history
		WHERE substr(created_at, 1, 10) >= ?
		GROUP BY confidence_level
	`, startDate)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	counts := map[string]int64{}
	for rows.Next() {
		var level string
		var total int64
		if err := rows.Scan(&level, &total); err != nil {
			return nil, err
		}
		counts[level] = total
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	result := make([]LevelCount, 0, len(counts)+len(knownLevels))
	for _, level := range knownLevels {
		result = append(result, LevelCount{Level: level, Total: counts[level]})
		delete(counts, level)
	}
	// Nilai lain (misal string kosong dari data lama) tetap ditampilkan supaya
	// total segmen selalu sama dengan jumlah prediksi. Diurutkan agar urutan
	// segmen grafik tidak berubah-ubah antar permintaan.
	rest := make([]string, 0, len(counts))
	for level := range counts {
		rest = append(rest, level)
	}
	sort.Strings(rest)
	for _, level := range rest {
		result = append(result, LevelCount{Level: level, Total: counts[level]})
	}
	return result, nil
}
