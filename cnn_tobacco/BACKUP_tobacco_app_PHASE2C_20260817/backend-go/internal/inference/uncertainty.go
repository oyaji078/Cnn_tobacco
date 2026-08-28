package inference

import (
	"math"
	"sort"
)

// Uncertainty adalah ringkasan sebaran probabilitas satu prediksi.
//
// Semua angka diturunkan dari array probabilities yang dikeluarkan model apa
// adanya. Tidak ada nilai yang dikalibrasi ulang, dan statistik di sini TIDAK
// dipakai untuk mengubah kelas prediksi.
//
// Perlu ditegaskan: entropi rendah bukan bukti gambar berada di dalam enam
// kelas. Classifier ini closed-set, sehingga gambar di luar enam kelas pun
// bisa menghasilkan entropi rendah. Statistik ini berguna untuk memantau dan
// menyiapkan kalibrasi, bukan sebagai mekanisme penolakan open-set.
type Uncertainty struct {
	Top1              float64 `json:"top1"`
	Top2              float64 `json:"top2"`
	Margin            float64 `json:"margin"`
	Entropy           float64 `json:"entropy"`
	NormalizedEntropy float64 `json:"normalized_entropy"`
}

// ComputeUncertainty menghitung statistik dari probabilities.
//
//	top1               probabilitas tertinggi
//	top2               probabilitas tertinggi kedua
//	margin             top1 - top2, makin besar makin tegas pemisahannya
//	entropy            entropi Shannon dalam nats: -sum(p * ln p)
//	normalized_entropy entropy / ln(jumlah kelas), berada di rentang 0..1
//
// Probabilities tidak disalin-ubah: pengurutan dilakukan pada salinan supaya
// urutan kelas asli (index 0..5) tetap utuh bagi pemanggil.
func ComputeUncertainty(probabilities []float64) Uncertainty {
	if len(probabilities) == 0 {
		return Uncertainty{}
	}

	var entropy float64
	for _, p := range probabilities {
		if p > 0 {
			entropy -= p * math.Log(p)
		}
	}

	sorted := append([]float64(nil), probabilities...)
	sort.Sort(sort.Reverse(sort.Float64Slice(sorted)))

	result := Uncertainty{
		Top1:    sorted[0],
		Entropy: entropy,
	}
	if len(sorted) > 1 {
		result.Top2 = sorted[1]
	}
	result.Margin = result.Top1 - result.Top2

	// Entropi maksimum tercapai saat semua kelas sama besar, yaitu ln(n).
	// Pembagian itu membuat angkanya sebanding antar jumlah kelas.
	if maxEntropy := math.Log(float64(len(probabilities))); maxEntropy > 0 {
		result.NormalizedEntropy = entropy / maxEntropy
	}
	return result
}
