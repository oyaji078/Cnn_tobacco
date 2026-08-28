package quality

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"sort"
	"testing"
)

// Kalibrasi ambang batas.
//
// Test ini TIDAK ikut berjalan pada `go test ./...`; ia hanya aktif kalau
// dijalankan dengan QUALITY_CALIBRATE=1. Tujuannya mengukur sebaran metrik
// pada gambar yang memang sah, supaya ambang di DefaultConfig dipilih dari
// data, bukan dikira-kira.
//
// Sifatnya baca-saja: tidak ada berkas dataset yang ditulis, diubah, atau
// dipindahkan.
//
//	QUALITY_CALIBRATE=1 go test ./internal/quality -run TestCalibrationReport -v
func TestCalibrationReport(t *testing.T) {
	if os.Getenv("QUALITY_CALIBRATE") != "1" {
		t.Skip("kalibrasi dilewati; jalankan dengan QUALITY_CALIBRATE=1")
	}

	analyzer := New(DefaultConfig())

	sources := []struct {
		label   string
		dir     string
		perDir  int
		classes []string
	}{
		{
			label:   "Dataset_citra1/train",
			dir:     `D:\cnn_tobacco\cnn_tobacco\tobacco_dataset_project\Dataset_citra1\train`,
			perDir:  40,
			classes: []string{"brown_spot", "cmv", "frog_eye", "healthy", "tmv", "wildfire"},
		},
		{
			label:  "storage/uploaded_images (foto unggahan nyata)",
			dir:    `..\..\storage\uploaded_images`,
			perDir: 80,
		},
	}

	// Jumlah dihitung dari berkas yang benar-benar terbaca, lalu dilaporkan di
	// akhir. Angka inilah yang boleh dikutip di dokumentasi; jangan menulis
	// total secara manual karena batas per direktori bisa berubah.
	totals := map[string]int{}
	rejectedTotal := map[string]int{}

	for _, source := range sources {
		if source.classes == nil {
			counted, rejected := reportDirectory(t, analyzer, source.label, source.dir, source.perDir)
			totals[source.label] += counted
			mergeCounts(rejectedTotal, rejected)
			continue
		}
		for _, class := range source.classes {
			counted, rejected := reportDirectory(t, analyzer, source.label+"/"+class,
				filepath.Join(source.dir, class), source.perDir)
			totals[source.label] += counted
			mergeCounts(rejectedTotal, rejected)
		}
	}

	grandTotal := 0
	t.Log("== TOTAL SAMPEL KALIBRASI ==")
	for _, source := range sources {
		t.Logf("  %-45s %d gambar", source.label, totals[source.label])
		grandTotal += totals[source.label]
	}
	t.Logf("  %-45s %d gambar", "TOTAL", grandTotal)

	if len(rejectedTotal) == 0 {
		t.Logf("  ditolak: 0 dari %d (0.00%%)", grandTotal)
	} else {
		rejected := 0
		for _, count := range rejectedTotal {
			rejected += count
		}
		t.Logf("  ditolak: %d dari %d (%.2f%%) rincian %v",
			rejected, grandTotal, float64(rejected)/float64(grandTotal)*100, rejectedTotal)
	}
}

func mergeCounts(into, from map[string]int) {
	for key, value := range from {
		into[key] += value
	}
}

// TestCalibrationDegraded mengukur seberapa jauh metrik bergerak ketika foto
// yang sah dirusak dengan sengaja. Angka inilah yang menentukan apakah ambang
// yang dipilih benar-benar memisahkan foto rusak dari foto sah.
//
// Semua degradasi dikerjakan di memori. Tidak ada berkas sementara yang
// ditulis dan tidak ada berkas dataset yang disentuh.
func TestCalibrationDegraded(t *testing.T) {
	if os.Getenv("QUALITY_CALIBRATE") != "1" {
		t.Skip("kalibrasi dilewati; jalankan dengan QUALITY_CALIBRATE=1")
	}

	analyzer := New(DefaultConfig())
	samples := collectSamples(t, []string{
		`D:\cnn_tobacco\cnn_tobacco\tobacco_dataset_project\Dataset_citra1\train\healthy`,
		`D:\cnn_tobacco\cnn_tobacco\tobacco_dataset_project\Dataset_citra1\train\brown_spot`,
		`..\..\storage\uploaded_images`,
	}, 8)

	if len(samples) == 0 {
		t.Skip("tidak ada sampel gambar untuk dikalibrasi")
	}

	variants := []struct {
		label     string
		transform func(image.Image) image.Image
	}{
		{"asli", func(img image.Image) image.Image { return img }},
		{"blur ringan (r=3)", func(img image.Image) image.Image { return boxBlur(img, 3) }},
		{"blur berat (r=8)", func(img image.Image) image.Image { return boxBlur(img, 8) }},
		{"blur sangat berat (r=16)", func(img image.Image) image.Image { return boxBlur(img, 16) }},
		{"gelap (x0.30)", func(img image.Image) image.Image { return scaleBrightness(img, 0.30) }},
		{"sangat gelap (x0.12)", func(img image.Image) image.Image { return scaleBrightness(img, 0.12) }},
		{"terang (x2.2)", func(img image.Image) image.Image { return scaleBrightness(img, 2.2) }},
		{"sangat terang (x4.0)", func(img image.Image) image.Image { return scaleBrightness(img, 4.0) }},
	}

	for _, variant := range variants {
		var brightness, blur, darkRatio, brightRatio []float64
		outcomes := map[string]int{}

		for _, sample := range samples {
			result := analyzer.AnalyzeImage(variant.transform(sample))
			if result.Metrics == nil {
				outcomes["metrik kosong"]++
				continue
			}
			brightness = append(brightness, result.Metrics.Brightness)
			blur = append(blur, result.Metrics.BlurScore)
			darkRatio = append(darkRatio, result.Metrics.DarkRatio)
			brightRatio = append(brightRatio, result.Metrics.BrightRatio)

			if result.OK {
				outcomes["lolos"]++
			} else {
				outcomes["ditolak:"+result.Reason]++
			}
		}

		t.Logf("== %s (n=%d) ==", variant.label, len(samples))
		t.Logf("  brightness   %s", summarize(brightness))
		t.Logf("  blur_score   %s", summarize(blur))
		t.Logf("  dark_ratio   %s", summarize(darkRatio))
		t.Logf("  bright_ratio %s", summarize(brightRatio))
		t.Logf("  hasil        %v", outcomes)
	}
}

func collectSamples(t *testing.T, dirs []string, perDir int) []image.Image {
	t.Helper()

	var samples []image.Image
	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		taken := 0
		for _, entry := range entries {
			if taken >= perDir {
				break
			}
			if entry.IsDir() || !isImageFile(entry.Name()) {
				continue
			}
			file, err := os.Open(filepath.Join(dir, entry.Name()))
			if err != nil {
				continue
			}
			decoded, _, err := image.Decode(file)
			file.Close()
			if err != nil {
				continue
			}
			samples = append(samples, decoded)
			taken++
		}
	}
	return samples
}

// boxBlur meratakan piksel dengan jendela kotak; makin besar radius makin blur.
func boxBlur(source image.Image, radius int) image.Image {
	bounds := source.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	dst := image.NewRGBA(image.Rect(0, 0, width, height))

	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			var sumR, sumG, sumB, count float64
			for dy := -radius; dy <= radius; dy++ {
				for dx := -radius; dx <= radius; dx++ {
					sx, sy := x+dx, y+dy
					if sx < 0 || sy < 0 || sx >= width || sy >= height {
						continue
					}
					r, g, b, _ := source.At(bounds.Min.X+sx, bounds.Min.Y+sy).RGBA()
					sumR += float64(r / 257)
					sumG += float64(g / 257)
					sumB += float64(b / 257)
					count++
				}
			}
			dst.Set(x, y, color.RGBA{
				R: clampByte(sumR / count),
				G: clampByte(sumG / count),
				B: clampByte(sumB / count),
				A: 255,
			})
		}
	}
	return dst
}

// scaleBrightness mengalikan setiap kanal; faktor < 1 menggelapkan, > 1 membuat
// gambar jenuh terang.
func scaleBrightness(source image.Image, factor float64) image.Image {
	bounds := source.Bounds()
	dst := image.NewRGBA(image.Rect(0, 0, bounds.Dx(), bounds.Dy()))
	for y := 0; y < bounds.Dy(); y++ {
		for x := 0; x < bounds.Dx(); x++ {
			r, g, b, _ := source.At(bounds.Min.X+x, bounds.Min.Y+y).RGBA()
			dst.Set(x, y, color.RGBA{
				R: clampByte(float64(r/257) * factor),
				G: clampByte(float64(g/257) * factor),
				B: clampByte(float64(b/257) * factor),
				A: 255,
			})
		}
	}
	return dst
}

func clampByte(value float64) uint8 {
	if value < 0 {
		return 0
	}
	if value > 255 {
		return 255
	}
	return uint8(value)
}

// reportDirectory mengembalikan jumlah gambar yang benar-benar terukur dan
// rincian penolakannya, supaya pemanggil dapat menjumlahkan totalnya sendiri.
func reportDirectory(t *testing.T, analyzer *Analyzer, label, dir string, limit int) (int, map[string]int) {
	t.Helper()

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Logf("[lewati] %s: %v", label, err)
		return 0, nil
	}

	var (
		brightness  []float64
		contrast    []float64
		blur        []float64
		darkRatio   []float64
		brightRatio []float64
		rejected    = map[string]int{}
		counted     int
	)

	for _, entry := range entries {
		if counted >= limit {
			break
		}
		if entry.IsDir() || !isImageFile(entry.Name()) {
			continue
		}

		result := analyzer.AnalyzeFile(filepath.Join(dir, entry.Name()))
		if result.Metrics == nil {
			rejected[result.Reason]++
			continue
		}
		counted++

		brightness = append(brightness, result.Metrics.Brightness)
		contrast = append(contrast, result.Metrics.Contrast)
		blur = append(blur, result.Metrics.BlurScore)
		darkRatio = append(darkRatio, result.Metrics.DarkRatio)
		brightRatio = append(brightRatio, result.Metrics.BrightRatio)

		if !result.OK {
			rejected[result.Reason]++
		}
	}

	if counted == 0 {
		t.Logf("[kosong] %s", label)
		return 0, rejected
	}

	t.Logf("== %s (n=%d) ==", label, counted)
	t.Logf("  brightness   %s", summarize(brightness))
	t.Logf("  contrast     %s", summarize(contrast))
	t.Logf("  blur_score   %s", summarize(blur))
	t.Logf("  dark_ratio   %s", summarize(darkRatio))
	t.Logf("  bright_ratio %s", summarize(brightRatio))
	if len(rejected) == 0 {
		t.Logf("  ditolak      tidak ada")
	} else {
		t.Logf("  ditolak      %v", rejected)
	}
	return counted, rejected
}

// summarize menampilkan minimum, beberapa persentil, dan maksimum. Persentil
// bawah yang penting untuk memilih ambang: ambang harus berada di bawah
// gambar sah yang paling buruk sekalipun.
func summarize(values []float64) string {
	if len(values) == 0 {
		return "-"
	}
	sorted := append([]float64(nil), values...)
	sort.Float64s(sorted)

	return fmt.Sprintf(
		"min=%.3f p01=%.3f p05=%.3f median=%.3f p95=%.3f max=%.3f",
		sorted[0],
		percentile(sorted, 0.01),
		percentile(sorted, 0.05),
		percentile(sorted, 0.50),
		percentile(sorted, 0.95),
		sorted[len(sorted)-1],
	)
}

func percentile(sorted []float64, p float64) float64 {
	if len(sorted) == 0 {
		return 0
	}
	index := int(math.Round(p * float64(len(sorted)-1)))
	if index < 0 {
		index = 0
	}
	if index >= len(sorted) {
		index = len(sorted) - 1
	}
	return sorted[index]
}

func isImageFile(name string) bool {
	switch filepath.Ext(name) {
	case ".jpg", ".jpeg", ".png", ".webp", ".JPG", ".JPEG", ".PNG":
		return true
	}
	return false
}
