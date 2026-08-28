package quality

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// Audit kualitas terhadap foto lapangan.
//
// Test ini TIDAK ikut berjalan pada `go test ./...`; aktif hanya kalau
// dijalankan dengan QUALITY_FIELD_AUDIT=1. Tujuannya melihat berapa banyak
// foto lapangan sungguhan yang akan ditolak gerbang kualitas dengan ambang
// yang berlaku sekarang.
//
// Sifatnya BACA-SAJA: tidak ada berkas yang ditulis, diubah, dipindahkan,
// atau diberi label. Label penyakit memang tidak diperlukan untuk menguji
// kualitas gambar.
//
// Direktori yang diaudit dapat ditimpa lewat QUALITY_FIELD_DIRS (dipisah `;`).
//
//	QUALITY_FIELD_AUDIT=1 go test ./internal/quality -run TestFieldQualityAudit -v
func TestFieldQualityAudit(t *testing.T) {
	if os.Getenv("QUALITY_FIELD_AUDIT") != "1" {
		t.Skip("audit lapangan dilewati; jalankan dengan QUALITY_FIELD_AUDIT=1")
	}

	dirs := []string{
		`D:\dataset baru\Citra 1`,
		`D:\dataset baru\citra 2`,
		`D:\dataset baru\citra 3`,
		`D:\dataset baru\citra 4`,
	}
	if override := os.Getenv("QUALITY_FIELD_DIRS"); override != "" {
		dirs = strings.Split(override, ";")
	}

	analyzer := New(DefaultConfig())

	var (
		total    int
		passed   int
		rejected = map[string]int{}
		missing  []string
		// Contoh berkas yang ditolak, untuk ditelusuri manual bila perlu.
		examples = map[string][]string{}
	)

	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			missing = append(missing, dir)
			t.Logf("[tidak tersedia] %s: %v", dir, err)
			continue
		}

		dirTotal, dirPassed := 0, 0
		dirRejected := map[string]int{}

		for _, entry := range entries {
			if entry.IsDir() || !isImageFile(entry.Name()) {
				continue
			}
			dirTotal++

			result := analyzer.AnalyzeFile(filepath.Join(dir, entry.Name()))
			if result.OK {
				dirPassed++
				continue
			}

			dirRejected[result.Reason]++
			if len(examples[result.Reason]) < 3 {
				examples[result.Reason] = append(examples[result.Reason], entry.Name())
			}
		}

		total += dirTotal
		passed += dirPassed
		mergeCounts(rejected, dirRejected)

		rate := 0.0
		if dirTotal > 0 {
			rate = float64(dirTotal-dirPassed) / float64(dirTotal) * 100
		}
		t.Logf("== %s ==", dir)
		t.Logf("   total %d, lolos %d, ditolak %d (%.2f%%) %v",
			dirTotal, dirPassed, dirTotal-dirPassed, rate, dirRejected)
	}

	if total == 0 {
		t.Skip("Full field quality audit belum dapat dilakukan karena file tidak tersedia.")
	}

	t.Log("== RINGKASAN AUDIT LAPANGAN ==")
	t.Logf("   total foto        : %d", total)
	t.Logf("   total lolos       : %d", passed)
	t.Logf("   total ditolak     : %d", total-passed)
	t.Logf("   rejection rate    : %.2f%%", float64(total-passed)/float64(total)*100)

	// Semua alasan dicetak, termasuk yang nol, supaya laporan tidak menyisakan
	// pertanyaan "kategori ini tidak muncul atau memang nol?".
	reasons := []string{
		ReasonBlur, ReasonTooDark, ReasonOverexposed,
		ReasonResolutionTooLow, ReasonInvalidImage,
	}
	for _, reason := range reasons {
		t.Logf("   %-20s: %d", reason, rejected[reason])
	}

	other := make([]string, 0)
	for reason := range rejected {
		if !contains(reasons, reason) {
			other = append(other, reason)
		}
	}
	sort.Strings(other)
	for _, reason := range other {
		t.Logf("   %-20s: %d (di luar daftar)", reason, rejected[reason])
	}

	for reason, names := range examples {
		t.Logf("   contoh %s: %v", reason, names)
	}

	if len(missing) > 0 {
		t.Logf("   direktori tidak tersedia: %v", missing)
	}
}

func contains(list []string, value string) bool {
	for _, item := range list {
		if item == value {
			return true
		}
	}
	return false
}
