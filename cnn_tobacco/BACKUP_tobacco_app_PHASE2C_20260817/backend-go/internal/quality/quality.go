// Package quality memeriksa kelayakan teknis sebuah foto SEBELUM foto itu
// dikirim ke model.
//
// Batas tegas paket ini:
//
//   - Yang diukur hanya properti yang benar-benar dapat dihitung dari piksel:
//     resolusi, kecerahan, kontras, ketajaman, dan proporsi piksel gelap/terang.
//   - Paket ini TIDAK tahu apakah gambar berisi daun. Tidak ada detektor objek
//     maupun segmentasi di sini, jadi tidak ada kesimpulan "ada daun",
//     "daun dominan", atau "daun terlalu jauh" yang boleh dikeluarkan.
//   - Paket ini hanya MEMBACA. Piksel yang masuk ke model tetap diproses oleh
//     package preprocessing tanpa perubahan apa pun.
package quality

import (
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"math"
	"os"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

// Alasan penolakan. Sengaja terbatas pada hal yang memang terukur.
const (
	ReasonBlur             = "blur"
	ReasonTooDark          = "too_dark"
	ReasonOverexposed      = "overexposed"
	ReasonResolutionTooLow = "resolution_too_low"
	ReasonInvalidImage     = "invalid_image"
)

// Pesan untuk pengguna akhir. Tidak memuat angka metrik supaya petani tidak
// dibebani istilah teknis; metrik tetap ikut di response untuk admin/debug.
var messages = map[string]string{
	ReasonBlur:             "Gambar terlalu blur. Silakan mengambil foto ulang.",
	ReasonTooDark:          "Foto terlalu gelap. Silakan ambil gambar dengan pencahayaan yang lebih baik.",
	ReasonOverexposed:      "Foto terlalu terang. Hindari cahaya langsung yang berlebihan.",
	ReasonResolutionTooLow: "Resolusi foto terlalu rendah. Silakan mengambil foto dengan kualitas lebih tinggi.",
	ReasonInvalidImage:     "File tidak dapat dibaca sebagai gambar.",
}

// Message mengembalikan pesan siap tampil untuk sebuah alasan penolakan.
func Message(reason string) string {
	if text, ok := messages[reason]; ok {
		return text
	}
	return "Foto belum dapat dianalisis. Silakan mengambil foto ulang."
}

// Ambang piksel gelap dan terang, dalam skala luma 0..1.
//
// 0.08 setara nilai 20/255 dan 0.96 setara 245/255. Keduanya sengaja ekstrem:
// yang dicari adalah piksel yang benar-benar mati (tanpa detail) atau benar-benar
// jenuh, bukan sekadar area bayangan pada daun hijau tua.
const (
	darkPixelLuma   = 0.08
	brightPixelLuma = 0.96
)

// blurWorkSize adalah panjang sisi terpanjang saat menghitung ketajaman.
//
// Variance of Laplacian bergantung pada resolusi: foto ponsel 4000 piksel dan
// foto dataset 384 piksel tidak bisa dibandingkan langsung. Gambar besar
// karena itu diperkecil dulu ke ukuran kerja yang sama. Gambar yang sudah
// lebih kecil TIDAK diperbesar, karena interpolasi hanya akan melembutkan tepi
// dan membuat gambar tajam terbaca seolah blur.
const blurWorkSize = 512

// Metrics adalah hasil pengukuran mentah.
type Metrics struct {
	Width       int     `json:"width"`
	Height      int     `json:"height"`
	Brightness  float64 `json:"brightness"`   // rata-rata luma, 0..1
	Contrast    float64 `json:"contrast"`     // simpangan baku luma, 0..1
	BlurScore   float64 `json:"blur_score"`   // variance of Laplacian, satuan luma 0..255
	DarkRatio   float64 `json:"dark_ratio"`   // proporsi piksel sangat gelap
	BrightRatio float64 `json:"bright_ratio"` // proporsi piksel jenuh terang
}

// Result adalah kontrak yang dikirim ke frontend.
type Result struct {
	// Supported bernilai false kalau pemeriksaan dimatikan lewat konfigurasi.
	// Frontend memakai ini untuk memutuskan apakah langkah "memeriksa kualitas
	// foto" boleh ditampilkan.
	Supported bool              `json:"supported"`
	OK        bool              `json:"ok"`
	Reason    string            `json:"reason,omitempty"`
	Message   string            `json:"message,omitempty"`
	Metrics   *Metrics          `json:"metrics,omitempty"`
	Checks    map[string]string `json:"checks,omitempty"`
}

// Config memuat seluruh ambang batas. Tidak ada magic number yang tersebar di
// file lain; semua default berasal dari DefaultConfig dan dapat ditimpa lewat
// environment (lihat internal/config).
type Config struct {
	Enabled        bool
	MinWidth       int
	MinHeight      int
	MinBrightness  float64
	MaxBrightness  float64
	MinBlurScore   float64
	MaxDarkRatio   float64
	MaxBrightRatio float64
}

// DefaultConfig memuat ambang hasil kalibrasi terhadap 320 gambar sah:
// 240 dari Dataset_citra1/train (40 per kelas x 6 kelas) dan 80 foto unggahan
// nyata dari storage/uploaded_images. Hasilnya lalu diuji terhadap versi yang
// sengaja dirusak.
//
// Angka di atas dicetak sendiri oleh TestCalibrationReport; jalankan ulang
// kalau batas sampel per direktori diubah, jangan menyunting angkanya di sini
// secara manual.
//
// Rentang yang terukur pada gambar SAH:
//
//	brightness    0.252 .. 0.655
//	blur_score    63.4  .. 5203
//	dark_ratio    0.000 .. 0.300
//	bright_ratio  0.000 .. 0.182
//
// Ambang dipilih dengan jarak aman di bawah/di atas rentang tersebut. Prinsip
// yang dipakai: lebih baik meloloskan foto borderline daripada menolak foto
// yang sebenarnya masih bisa dianalisis.
func DefaultConfig() Config {
	return Config{
		Enabled: true,

		// Jauh di bawah semua sampel nyata. Hanya menjaring gambar mini
		// seperti ikon atau thumbnail yang tidak mungkin berisi daun terukur.
		MinWidth:  120,
		MinHeight: 120,

		// Gambar sah paling gelap ada di 0.252. Ambang 0.10 memberi jarak 2,5x
		// sehingga daun hijau tua dan foto sore hari tetap lolos, sementara
		// foto yang hampir hitam (terukur <= 0.061) tertolak.
		MinBrightness: 0.10,

		// Gambar sah paling terang ada di 0.655. Ambang 0.88 menjaring foto
		// yang benar-benar terbakar cahaya tanpa menyentuh foto siang biasa.
		MaxBrightness: 0.88,

		// Gambar sah paling tumpul ada di 63.4, sedangkan blur berat terukur
		// <= 5.1 dan blur ringan <= 29. Ambang 20 menolak seluruh blur berat
		// dan sebagian besar blur ringan, dengan jarak lebih dari 3x di bawah
		// gambar sah terburuk.
		MinBlurScore: 20.0,

		// Jaring pengaman kedua untuk foto yang rata-ratanya masih wajar tetapi
		// sebagian besar bidangnya mati atau jenuh. Gambar sah tercatat maksimum
		// 0.300 (gelap) dan 0.182 (terang).
		MaxDarkRatio:   0.75,
		MaxBrightRatio: 0.45,
	}
}

// Analyzer memeriksa gambar memakai satu konfigurasi ambang.
type Analyzer struct {
	cfg Config
}

func New(cfg Config) *Analyzer {
	return &Analyzer{cfg: cfg}
}

func (a *Analyzer) Config() Config {
	return a.cfg
}

func (a *Analyzer) Enabled() bool {
	return a.cfg.Enabled
}

// unsupported dipakai saat pemeriksaan dimatikan. OK sengaja true supaya alur
// pemanggil tidak pernah menolak foto ketika fitur ini nonaktif.
func unsupported() Result {
	return Result{Supported: false, OK: true}
}

// AnalyzeFile memeriksa berkas yang sudah tersimpan. Berkas hanya dibaca.
func (a *Analyzer) AnalyzeFile(path string) Result {
	if !a.cfg.Enabled {
		return unsupported()
	}

	file, err := os.Open(path)
	if err != nil {
		return a.reject(ReasonInvalidImage, nil, nil)
	}
	defer file.Close()

	return a.Analyze(file)
}

// Analyze mendecode gambar dari reader lalu mengukurnya.
func (a *Analyzer) Analyze(reader io.Reader) Result {
	if !a.cfg.Enabled {
		return unsupported()
	}

	// Decode sungguhan, bukan sekadar percaya header MIME atau ekstensi berkas.
	source, _, err := image.Decode(reader)
	if err != nil {
		return a.reject(ReasonInvalidImage, nil, nil)
	}
	return a.AnalyzeImage(source)
}

// AnalyzeImage mengukur gambar yang sudah didecode.
func (a *Analyzer) AnalyzeImage(source image.Image) Result {
	if !a.cfg.Enabled {
		return unsupported()
	}
	if source == nil {
		return a.reject(ReasonInvalidImage, nil, nil)
	}

	bounds := source.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	if width <= 0 || height <= 0 {
		return a.reject(ReasonInvalidImage, nil, nil)
	}

	// Satu kali konversi ke luma dipakai bersama oleh semua pengukuran.
	luma, lumaWidth, lumaHeight := grayscale(source)
	metrics := &Metrics{Width: width, Height: height}

	metrics.Brightness, metrics.Contrast, metrics.DarkRatio, metrics.BrightRatio = lumaStatistics(luma)
	metrics.BlurScore = varianceOfLaplacian(luma, lumaWidth, lumaHeight)

	checks := map[string]string{
		"resolution": pass(width >= a.cfg.MinWidth && height >= a.cfg.MinHeight),
		"brightness": pass(a.brightnessOK(metrics)),
		"blur":       pass(metrics.BlurScore >= a.cfg.MinBlurScore),
	}

	// Urutan penolakan: masalah yang paling mendasar dilaporkan lebih dulu,
	// supaya pesan yang diterima pengguna adalah akar masalahnya. Foto gelap
	// gulita juga selalu terbaca blur, dan menyuruh pengguna "jangan blur"
	// tidak menolong kalau sebenarnya ruangannya yang kurang cahaya.
	switch {
	case checks["resolution"] == "fail":
		return a.reject(ReasonResolutionTooLow, metrics, checks)
	case metrics.Brightness < a.cfg.MinBrightness || metrics.DarkRatio > a.cfg.MaxDarkRatio:
		return a.reject(ReasonTooDark, metrics, checks)
	case metrics.Brightness > a.cfg.MaxBrightness || metrics.BrightRatio > a.cfg.MaxBrightRatio:
		return a.reject(ReasonOverexposed, metrics, checks)
	case checks["blur"] == "fail":
		return a.reject(ReasonBlur, metrics, checks)
	}

	return Result{Supported: true, OK: true, Metrics: metrics, Checks: checks}
}

func (a *Analyzer) brightnessOK(m *Metrics) bool {
	if m.Brightness < a.cfg.MinBrightness || m.Brightness > a.cfg.MaxBrightness {
		return false
	}
	return m.DarkRatio <= a.cfg.MaxDarkRatio && m.BrightRatio <= a.cfg.MaxBrightRatio
}

func (a *Analyzer) reject(reason string, metrics *Metrics, checks map[string]string) Result {
	return Result{
		Supported: true,
		OK:        false,
		Reason:    reason,
		Message:   Message(reason),
		Metrics:   metrics,
		Checks:    checks,
	}
}

func pass(ok bool) string {
	if ok {
		return "pass"
	}
	return "fail"
}

// grayscale mengubah gambar menjadi peta luma 0..1.
//
// Luma memakai koefisien Rec. 601 (0.299 R + 0.587 G + 0.114 B), sama dengan
// definisi yang dipakai image/color.GrayModel, sehingga hasilnya konsisten
// dengan konversi standar pustaka Go.
//
// Gambar yang sisi terpanjangnya melebihi blurWorkSize diperkecil lebih dulu
// agar skor ketajaman antar resolusi dapat dibandingkan.
func grayscale(source image.Image) ([]float64, int, int) {
	working := downscaleIfLarger(source, blurWorkSize)
	bounds := working.Bounds()
	width, height := bounds.Dx(), bounds.Dy()

	luma := make([]float64, 0, width*height)
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			r, g, b, _ := working.At(x, y).RGBA()
			// RGBA() mengembalikan nilai 16 bit; dibagi 257 menjadi skala 0..255.
			value := 0.299*float64(r/257) + 0.587*float64(g/257) + 0.114*float64(b/257)
			luma = append(luma, value/255.0)
		}
	}
	return luma, width, height
}

// downscaleIfLarger memperkecil gambar sehingga sisi terpanjangnya sama dengan
// target. Gambar yang sudah lebih kecil dikembalikan apa adanya.
func downscaleIfLarger(source image.Image, target int) image.Image {
	bounds := source.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	longest := width
	if height > longest {
		longest = height
	}
	if longest <= target || longest == 0 {
		return source
	}

	scale := float64(target) / float64(longest)
	newWidth := int(math.Round(float64(width) * scale))
	newHeight := int(math.Round(float64(height) * scale))
	if newWidth < 1 {
		newWidth = 1
	}
	if newHeight < 1 {
		newHeight = 1
	}

	// CatmullRom dipakai karena penyusutan besar dengan interpolasi kasar
	// menimbulkan aliasing, dan tepi palsu hasil aliasing akan menaikkan skor
	// ketajaman secara keliru.
	dst := image.NewRGBA(image.Rect(0, 0, newWidth, newHeight))
	draw.CatmullRom.Scale(dst, dst.Bounds(), source, bounds, draw.Over, nil)
	return dst
}

// lumaStatistics menghitung rata-rata, simpangan baku, serta proporsi piksel
// yang sangat gelap dan sangat terang.
func lumaStatistics(luma []float64) (mean, stddev, darkRatio, brightRatio float64) {
	if len(luma) == 0 {
		return 0, 0, 0, 0
	}

	var sum, darkCount, brightCount float64
	for _, value := range luma {
		sum += value
		if value < darkPixelLuma {
			darkCount++
		}
		if value > brightPixelLuma {
			brightCount++
		}
	}
	count := float64(len(luma))
	mean = sum / count

	var variance float64
	for _, value := range luma {
		diff := value - mean
		variance += diff * diff
	}
	stddev = math.Sqrt(variance / count)

	return mean, stddev, darkCount / count, brightCount / count
}

// varianceOfLaplacian mengukur ketajaman.
//
// Peta luma dikonvolusi dengan kernel Laplacian 4-tetangga:
//
//	 0  1  0
//	 1 -4  1
//	 0  1  0
//
// lalu diambil variansi responsnya. Gambar tajam punya banyak tepi sehingga
// responsnya beragam (variansi besar); gambar blur hampir rata (variansi kecil).
// Nilai dilaporkan dalam satuan luma 0..255 agar sebanding dengan angka yang
// lazim dipakai di literatur, bukan dalam skala 0..1.
//
// Piksel tepi gambar dilewati karena kernel butuh empat tetangga.
func varianceOfLaplacian(luma []float64, width, height int) float64 {
	if width < 3 || height < 3 {
		return 0
	}

	responses := make([]float64, 0, (width-2)*(height-2))
	for y := 1; y < height-1; y++ {
		for x := 1; x < width-1; x++ {
			center := luma[y*width+x]
			value := luma[(y-1)*width+x] +
				luma[(y+1)*width+x] +
				luma[y*width+(x-1)] +
				luma[y*width+(x+1)] -
				4*center
			responses = append(responses, value*255.0)
		}
	}
	if len(responses) == 0 {
		return 0
	}

	var sum float64
	for _, value := range responses {
		sum += value
	}
	mean := sum / float64(len(responses))

	var variance float64
	for _, value := range responses {
		diff := value - mean
		variance += diff * diff
	}
	return variance / float64(len(responses))
}

// String membantu logging saat menelusuri penolakan.
func (r Result) String() string {
	if !r.Supported {
		return "quality: nonaktif"
	}
	if r.OK {
		return "quality: lolos"
	}
	return fmt.Sprintf("quality: ditolak (%s)", r.Reason)
}
