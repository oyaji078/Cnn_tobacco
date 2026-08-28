package quality

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"math"
	"math/rand"
	"strings"
	"testing"
)

// Semua gambar uji dibangun di memori. Tidak ada fixture di disk dan tidak ada
// akses jaringan, supaya test dapat berjalan di mana saja.

// texturedImage membuat gambar bertekstur acak namun deterministic. Tekstur
// halus menghasilkan banyak tepi, sehingga mewakili foto yang tajam.
func texturedImage(width, height int, baseLuma float64) image.Image {
	return texturedImageContrast(width, height, baseLuma, 0.18)
}

// texturedImageContrast memisahkan amplitudo tekstur dari kecerahan dasar.
// Pemisahan ini perlu supaya gambar uji yang gelap benar-benar gelap: tekstur
// beramplitudo besar ikut menaikkan rata-rata luma dan bisa membuat gambar
// "gelap" justru lolos ambang kecerahan.
func texturedImageContrast(width, height int, baseLuma, checkerAmplitude float64) image.Image {
	random := rand.New(rand.NewSource(42))
	img := image.NewRGBA(image.Rect(0, 0, width, height))

	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			// Pola papan catur halus ditambah derau kecil: tepi tajam yang
			// stabil antar-run.
			checker := 0.0
			if (x/3+y/3)%2 == 0 {
				checker = checkerAmplitude
			}
			value := (baseLuma + checker + (random.Float64()-0.5)*0.05) * 255
			gray := clampUint8(value)
			img.Set(x, y, color.RGBA{R: gray, G: gray, B: gray, A: 255})
		}
	}
	return img
}

// flatImage membuat gambar polos tanpa tepi sama sekali: mewakili foto blur total.
func flatImage(width, height int, luma float64) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	gray := clampUint8(luma * 255)
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			img.Set(x, y, color.RGBA{R: gray, G: gray, B: gray, A: 255})
		}
	}
	return img
}

func clampUint8(value float64) uint8 {
	if value < 0 {
		return 0
	}
	if value > 255 {
		return 255
	}
	return uint8(math.Round(value))
}

func TestValidImagePasses(t *testing.T) {
	analyzer := New(DefaultConfig())
	result := analyzer.AnalyzeImage(texturedImage(400, 300, 0.45))

	if !result.Supported {
		t.Fatal("pemeriksaan harus aktif pada konfigurasi default")
	}
	if !result.OK {
		t.Fatalf("gambar valid ditolak: alasan %q, metrik %+v", result.Reason, result.Metrics)
	}
	if result.Metrics == nil {
		t.Fatal("metrik wajib ikut pada hasil yang lolos")
	}
	if result.Metrics.Width != 400 || result.Metrics.Height != 300 {
		t.Errorf("dimensi salah: %dx%d", result.Metrics.Width, result.Metrics.Height)
	}
	for name, status := range result.Checks {
		if status != "pass" {
			t.Errorf("pemeriksaan %s harusnya pass, dapat %s", name, status)
		}
	}
}

func TestVeryDarkImageRejected(t *testing.T) {
	analyzer := New(DefaultConfig())
	// Tetap bertekstur (jadi bukan ditolak karena blur), tetapi hampir hitam.
	result := analyzer.AnalyzeImage(texturedImageContrast(400, 300, 0.01, 0.03))

	if result.OK {
		t.Fatalf("gambar sangat gelap harus ditolak, metrik %+v", result.Metrics)
	}
	if result.Reason != ReasonTooDark {
		t.Errorf("alasan = %q, harusnya %q", result.Reason, ReasonTooDark)
	}
	if result.Message == "" {
		t.Error("pesan untuk pengguna tidak boleh kosong")
	}
	if result.Checks["brightness"] != "fail" {
		t.Errorf("pemeriksaan brightness harusnya fail, dapat %q", result.Checks["brightness"])
	}
}

func TestOverexposedImageRejected(t *testing.T) {
	analyzer := New(DefaultConfig())
	// Hampir putih penuh: kecerahan di atas ambang sekaligus rasio piksel jenuh tinggi.
	result := analyzer.AnalyzeImage(texturedImage(400, 300, 0.99))

	if result.OK {
		t.Fatalf("gambar overexposed harus ditolak, metrik %+v", result.Metrics)
	}
	if result.Reason != ReasonOverexposed {
		t.Errorf("alasan = %q, harusnya %q", result.Reason, ReasonOverexposed)
	}
}

func TestBlurredImageRejected(t *testing.T) {
	analyzer := New(DefaultConfig())
	// Bidang rata tanpa tepi: variance of Laplacian mendekati nol.
	result := analyzer.AnalyzeImage(flatImage(400, 300, 0.45))

	if result.OK {
		t.Fatalf("gambar tanpa tepi harus ditolak sebagai blur, metrik %+v", result.Metrics)
	}
	if result.Reason != ReasonBlur {
		t.Errorf("alasan = %q, harusnya %q", result.Reason, ReasonBlur)
	}
	if result.Metrics.BlurScore >= DefaultConfig().MinBlurScore {
		t.Errorf("blur_score = %v, harusnya di bawah ambang", result.Metrics.BlurScore)
	}
}

func TestTooSmallImageRejected(t *testing.T) {
	analyzer := New(DefaultConfig())
	result := analyzer.AnalyzeImage(texturedImage(64, 64, 0.45))

	if result.OK {
		t.Fatalf("gambar terlalu kecil harus ditolak, metrik %+v", result.Metrics)
	}
	if result.Reason != ReasonResolutionTooLow {
		t.Errorf("alasan = %q, harusnya %q", result.Reason, ReasonResolutionTooLow)
	}
}

func TestInvalidImageRejected(t *testing.T) {
	analyzer := New(DefaultConfig())

	// Berkas yang bukan gambar sama sekali, meski namanya berakhiran .jpg.
	result := analyzer.Analyze(strings.NewReader("ini bukan gambar, hanya teks biasa"))
	if result.OK {
		t.Fatal("berkas non-gambar harus ditolak")
	}
	if result.Reason != ReasonInvalidImage {
		t.Errorf("alasan = %q, harusnya %q", result.Reason, ReasonInvalidImage)
	}
	if !result.Supported {
		t.Error("penolakan tetap harus menandai pemeriksaan sebagai aktif")
	}
}

// Penolakan berdasarkan isi berkas, bukan ekstensi atau header MIME.
func TestTruncatedJPEGRejected(t *testing.T) {
	analyzer := New(DefaultConfig())

	var buffer bytes.Buffer
	if err := jpeg.Encode(&buffer, texturedImage(200, 200, 0.5), nil); err != nil {
		t.Fatalf("gagal menyiapkan JPEG uji: %v", err)
	}

	truncated := buffer.Bytes()[:len(buffer.Bytes())/3]
	result := analyzer.Analyze(bytes.NewReader(truncated))
	if result.OK {
		t.Fatal("JPEG terpotong harus ditolak")
	}
	if result.Reason != ReasonInvalidImage {
		t.Errorf("alasan = %q, harusnya %q", result.Reason, ReasonInvalidImage)
	}
}

// Saat dimatikan lewat konfigurasi, validator tidak boleh menolak apa pun dan
// harus menandai dirinya tidak aktif supaya frontend menyembunyikan langkahnya.
func TestDisabledAnalyzerNeverRejects(t *testing.T) {
	config := DefaultConfig()
	config.Enabled = false
	analyzer := New(config)

	result := analyzer.AnalyzeImage(flatImage(10, 10, 0.0))
	if result.Supported {
		t.Error("supported harus false ketika pemeriksaan dimatikan")
	}
	if !result.OK {
		t.Error("pemeriksaan yang dimatikan tidak boleh menolak gambar")
	}
	if result.Reason != "" {
		t.Errorf("tidak boleh ada alasan penolakan, dapat %q", result.Reason)
	}
}

// Skor ketajaman harus konsisten: gambar tajam selalu di atas gambar blur.
func TestBlurScoreOrdering(t *testing.T) {
	analyzer := New(DefaultConfig())

	sharp := analyzer.AnalyzeImage(texturedImage(400, 300, 0.45))
	flat := analyzer.AnalyzeImage(flatImage(400, 300, 0.45))

	if sharp.Metrics.BlurScore <= flat.Metrics.BlurScore {
		t.Errorf("gambar tajam (%.3f) harus punya skor lebih tinggi daripada gambar rata (%.3f)",
			sharp.Metrics.BlurScore, flat.Metrics.BlurScore)
	}
}

// Gambar besar diperkecil dulu supaya skor antar resolusi sebanding. Gambar
// dengan pola sama pada dua resolusi tidak boleh menghasilkan putusan berbeda.
func TestLargeImageIsDownscaledForScoring(t *testing.T) {
	analyzer := New(DefaultConfig())

	small := analyzer.AnalyzeImage(texturedImage(500, 400, 0.45))
	large := analyzer.AnalyzeImage(texturedImage(1600, 1280, 0.45))

	if !small.OK || !large.OK {
		t.Fatalf("keduanya harus lolos: kecil ok=%v, besar ok=%v", small.OK, large.OK)
	}
	// Dimensi yang dilaporkan tetap dimensi asli, bukan ukuran kerja.
	if large.Metrics.Width != 1600 || large.Metrics.Height != 1280 {
		t.Errorf("dimensi asli harus dilaporkan apa adanya: %dx%d",
			large.Metrics.Width, large.Metrics.Height)
	}
}

// Ambang wajib berasal dari konfigurasi, bukan angka tetap di dalam kode.
func TestThresholdsComeFromConfig(t *testing.T) {
	config := DefaultConfig()
	config.MinBlurScore = 0 // matikan pemeriksaan blur
	analyzer := New(config)

	result := analyzer.AnalyzeImage(flatImage(400, 300, 0.45))
	if !result.OK {
		t.Errorf("dengan ambang blur 0, gambar rata harus lolos, dapat alasan %q", result.Reason)
	}
}

func TestMessageFallback(t *testing.T) {
	if Message(ReasonBlur) == "" {
		t.Error("pesan blur tidak boleh kosong")
	}
	if Message("alasan_yang_tidak_dikenal") == "" {
		t.Error("alasan tak dikenal tetap harus punya pesan cadangan")
	}
}
