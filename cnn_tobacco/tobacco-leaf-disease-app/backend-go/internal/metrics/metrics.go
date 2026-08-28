// Package metrics menghitung performa model dari hasil verifikasi lapangan.
//
// Paket ini murni perhitungan: ia menerima pasangan (label aktual, prediksi
// model) dan tidak tahu apa pun tentang database maupun HTTP. Dengan begitu
// angkanya dapat diuji secara deterministik.
//
// Prinsip yang dipegang:
//
//   - Metrik yang tidak terdefinisi dikembalikan sebagai nil (JSON null),
//     BUKAN 0. Nol berarti "performanya nol", sedangkan null berarti "tidak
//     dapat dihitung" - dua hal yang sangat berbeda ketika sampelnya sedikit.
//   - Sampel dengan label out_of_scope tidak pernah masuk confusion matrix
//     enam kelas. out_of_scope adalah penilaian ahli, bukan kelas model.
//   - Jumlah sampel selalu ikut dilaporkan supaya angka kecil tidak terbaca
//     seolah-olah hasil pengujian yang mapan.
package metrics

import "math"

// Classes menetapkan urutan baris dan kolom confusion matrix. Urutannya wajib
// sama dengan urutan kelas model.
var Classes = []string{"brown_spot", "cmv", "frog_eye", "healthy", "tmv", "wildfire"}

const healthyClass = "healthy"

// OutOfScopeLabel adalah label ahli untuk gambar yang berada di luar cakupan
// model. Bukan kelas ketujuh.
const OutOfScopeLabel = "out_of_scope"

// Sample adalah satu hasil prediksi yang sudah punya label ahli.
type Sample struct {
	// Actual berasal dari feedback ahli terbaru.
	Actual string
	// Predicted adalah argmax asli model.
	Predicted string
}

// Status evaluasi. Sengaja sederhana dan bukan klaim kecukupan statistik.
const (
	StatusNoData      = "no_data"
	StatusPreliminary = "preliminary"
	StatusUsable      = "usable"
)

type ClassReport struct {
	Class         string   `json:"class"`
	Support       int      `json:"support"`
	Predicted     int      `json:"predicted"`
	TruePositive  int      `json:"true_positive"`
	FalsePositive int      `json:"false_positive"`
	FalseNegative int      `json:"false_negative"`
	Precision     *float64 `json:"precision"`
	Recall        *float64 `json:"recall"`
	F1            *float64 `json:"f1"`
}

type Averages struct {
	Precision *float64 `json:"precision"`
	Recall    *float64 `json:"recall"`
	F1        *float64 `json:"f1"`
	// ClassCount dan Classes menyatakan kelas mana saja yang ikut
	// dirata-ratakan, supaya angkanya tidak pernah terbaca lepas dari
	// cakupannya.
	ClassCount int      `json:"class_count"`
	Classes    []string `json:"classes"`
}

type DiseaseAsHealthy struct {
	Total   int            `json:"total"`
	ByClass map[string]int `json:"by_class"`
}

type Report struct {
	Classes     []string `json:"classes"`
	SampleCount int      `json:"sample_count"`

	Accuracy *float64 `json:"accuracy"`

	// MacroFixed6 adalah macro UTAMA untuk mengevaluasi model.
	//
	// Selalu dirata-ratakan atas keenam kelas model, termasuk kelas yang belum
	// punya sampel lapangan. Nilai yang tidak terdefinisi diperlakukan sebagai
	// 0 (konvensi zero_division=0 scikit-learn). Inilah angka yang sebanding
	// dengan evaluasi internal enam kelas dan yang sebaiknya dikutip sebagai
	// Macro Precision/Recall/F1 pada laporan.
	MacroFixed6 Averages `json:"macro_fixed_6"`

	// MacroObserved hanya dirata-ratakan atas kelas yang benar-benar muncul
	// pada label ahli (support > 0).
	//
	// Berguna untuk membaca kohort lapangan yang belum mewakili seluruh kelas,
	// TETAPI bukan pengganti MacroFixed6 dan tidak sebanding dengannya. Kedua
	// angka menjawab pertanyaan berbeda dan tidak boleh disebut sama.
	MacroObserved Averages `json:"macro_observed"`

	// Macro dipertahankan sebagai alias MacroFixed6 demi klien yang sudah
	// membaca field ini. Klien baru sebaiknya memakai nama yang eksplisit.
	Macro Averages `json:"macro"`

	// Weighted memakai bobot support. Kelas tanpa sampel berbobot nol,
	// sehingga hasilnya sama saja dihitung atas enam kelas maupun atas kelas
	// teramati - tidak perlu dua varian.
	Weighted Averages `json:"weighted"`

	PerClass        []ClassReport `json:"per_class"`
	ConfusionMatrix [][]int       `json:"confusion_matrix"`

	// Kekeliruan yang paling merugikan petani: penyakit terbaca sehat.
	DiseaseAsHealthy DiseaseAsHealthy `json:"disease_as_healthy"`
	HealthyAsDisease int              `json:"healthy_as_disease"`

	// Sampel di luar enam kelas, dihitung terpisah dari accuracy.
	OutOfScopeCount       int            `json:"out_of_scope_count"`
	OutOfScopePredictions map[string]int `json:"out_of_scope_predictions"`

	EvaluationStatus   string   `json:"evaluation_status"`
	TargetPerClass     int      `json:"target_per_class"`
	ClassesBelowTarget []string `json:"classes_below_target"`
	// ClassesRepresented adalah jumlah kelas yang sudah punya sampel ahli.
	// Dipakai antarmuka untuk memperingatkan bahwa data belum mencakup
	// seluruh kelas.
	ClassesRepresented int `json:"classes_represented"`
}

func classIndex(name string) int {
	for i, class := range Classes {
		if class == name {
			return i
		}
	}
	return -1
}

// Compute menghitung seluruh metrik.
//
// Sampel yang labelnya out_of_scope dipisahkan lebih dulu; sisanya harus
// memiliki label aktual DAN prediksi yang keduanya termasuk enam kelas.
// Sampel yang tidak memenuhi syarat itu diabaikan diam-diam di sini karena
// penyaringannya sudah dilakukan di lapisan basis data.
//
// targetPerClass hanya dipakai untuk menentukan evaluation_status pada
// dashboard; ia BUKAN syarat kecukupan statistik.
func Compute(samples []Sample, targetPerClass int) Report {
	report := Report{
		Classes:               Classes,
		ConfusionMatrix:       newMatrix(len(Classes)),
		PerClass:              make([]ClassReport, len(Classes)),
		DiseaseAsHealthy:      DiseaseAsHealthy{ByClass: map[string]int{}},
		OutOfScopePredictions: map[string]int{},
		TargetPerClass:        targetPerClass,
		EvaluationStatus:      StatusNoData,
		ClassesBelowTarget:    []string{},

		// Tanpa sampel, seluruh rata-rata tetap null: tidak ada data bukan
		// berarti performanya nol.
		MacroFixed6:   Averages{Classes: []string{}},
		MacroObserved: Averages{Classes: []string{}},
		Macro:         Averages{Classes: []string{}},
		Weighted:      Averages{Classes: []string{}},
	}
	for i, class := range Classes {
		report.PerClass[i] = ClassReport{Class: class}
	}

	correct := 0
	for _, sample := range samples {
		if sample.Actual == OutOfScopeLabel {
			report.OutOfScopeCount++
			// Prediksi model terhadap gambar di luar cakupan. Angka ini bahan
			// perancangan penolakan open-set, BUKAN ukuran akurasi.
			if classIndex(sample.Predicted) >= 0 {
				report.OutOfScopePredictions[sample.Predicted]++
			}
			continue
		}

		actualIndex := classIndex(sample.Actual)
		predictedIndex := classIndex(sample.Predicted)
		if actualIndex < 0 || predictedIndex < 0 {
			continue
		}

		report.SampleCount++
		report.ConfusionMatrix[actualIndex][predictedIndex]++
		if actualIndex == predictedIndex {
			correct++
		}

		if sample.Actual != healthyClass && sample.Predicted == healthyClass {
			report.DiseaseAsHealthy.Total++
			report.DiseaseAsHealthy.ByClass[sample.Actual]++
		}
		if sample.Actual == healthyClass && sample.Predicted != healthyClass {
			report.HealthyAsDisease++
		}
	}

	if report.SampleCount == 0 {
		return report
	}

	accuracy := float64(correct) / float64(report.SampleCount)
	report.Accuracy = &accuracy

	for i := range Classes {
		entry := &report.PerClass[i]
		entry.TruePositive = report.ConfusionMatrix[i][i]

		for j := range Classes {
			entry.Support += report.ConfusionMatrix[i][j]   // baris = label aktual
			entry.Predicted += report.ConfusionMatrix[j][i] // kolom = prediksi
		}
		entry.FalseNegative = entry.Support - entry.TruePositive
		entry.FalsePositive = entry.Predicted - entry.TruePositive

		entry.Precision = ratio(entry.TruePositive, entry.Predicted)
		entry.Recall = ratio(entry.TruePositive, entry.Support)
		entry.F1 = harmonicMean(entry.Precision, entry.Recall)
	}

	report.MacroFixed6 = averageOverAllClasses(report.PerClass)
	report.MacroObserved = averageOverObservedClasses(report.PerClass, false)
	report.Macro = report.MacroFixed6 // alias, lihat komentar pada struct
	report.Weighted = averageOverObservedClasses(report.PerClass, true)

	for _, entry := range report.PerClass {
		if entry.Support > 0 {
			report.ClassesRepresented++
		}
	}

	// Status hanya membandingkan jumlah sampel per kelas dengan target
	// dashboard. Kelas tanpa sampel ikut terhitung di bawah target.
	if targetPerClass > 0 {
		for _, entry := range report.PerClass {
			if entry.Support < targetPerClass {
				report.ClassesBelowTarget = append(report.ClassesBelowTarget, entry.Class)
			}
		}
	}
	if len(report.ClassesBelowTarget) == 0 && targetPerClass > 0 {
		report.EvaluationStatus = StatusUsable
	} else {
		report.EvaluationStatus = StatusPreliminary
	}

	return report
}

// averageOverAllClasses merata-ratakan atas SELURUH enam kelas model.
//
// Kelas yang metriknya tidak terdefinisi (tidak pernah muncul sebagai label
// aktual maupun sebagai prediksi) dihitung sebagai 0, mengikuti konvensi
// zero_division=0 pada scikit-learn. Dengan begitu angkanya dapat langsung
// dibandingkan dengan evaluasi internal yang juga memakai enam kelas tetap.
//
// Perhatikan bahwa nilai per kelas pada per_class TETAP null ketika tidak
// terdefinisi; substitusi nol hanya terjadi di dalam agregasi ini, supaya
// antarmuka masih dapat membedakan "belum dapat dihitung" dari "nol".
//
// F1 dirata-ratakan dari F1 tiap kelas, bukan dihitung ulang dari rata-rata
// precision dan recall - sama seperti perilaku sklearn average='macro'.
func averageOverAllClasses(perClass []ClassReport) Averages {
	var sumPrecision, sumRecall, sumF1 float64

	for _, entry := range perClass {
		sumPrecision += valueOrZero(entry.Precision)
		sumRecall += valueOrZero(entry.Recall)
		sumF1 += valueOrZero(entry.F1)
	}

	count := float64(len(perClass))
	if count == 0 {
		return Averages{Classes: []string{}}
	}

	precision := sumPrecision / count
	recall := sumRecall / count
	f1 := sumF1 / count
	return Averages{
		Precision:  &precision,
		Recall:     &recall,
		F1:         &f1,
		ClassCount: len(perClass),
		Classes:    append([]string(nil), Classes...),
	}
}

// averageOverObservedClasses merata-ratakan hanya pada kelas yang BENAR-BENAR
// muncul pada label ahli (support > 0).
//
// Kelas tanpa sampel sengaja tidak dihitung sebagai nol, karena tidak ada
// bukti apa pun tentang performa model pada kelas tersebut - memasukkannya
// sebagai nol akan menekan rata-rata tanpa dasar. Presisi yang tidak
// terdefinisi (kelas tidak pernah diprediksi) dihitung sebagai 0, mengikuti
// konvensi zero_division=0 pada scikit-learn agar hasilnya dapat dibandingkan
// dengan evaluasi Python.
func averageOverObservedClasses(perClass []ClassReport, weighted bool) Averages {
	var sumPrecision, sumRecall, sumF1, totalWeight float64
	observed := []string{}

	for _, entry := range perClass {
		if entry.Support == 0 {
			continue
		}
		weight := 1.0
		if weighted {
			weight = float64(entry.Support)
		}

		sumPrecision += valueOrZero(entry.Precision) * weight
		sumRecall += valueOrZero(entry.Recall) * weight
		sumF1 += valueOrZero(entry.F1) * weight
		totalWeight += weight
		observed = append(observed, entry.Class)
	}

	if len(observed) == 0 || totalWeight == 0 {
		return Averages{Classes: []string{}}
	}

	precision := sumPrecision / totalWeight
	recall := sumRecall / totalWeight
	f1 := sumF1 / totalWeight
	return Averages{
		Precision:  &precision,
		Recall:     &recall,
		F1:         &f1,
		ClassCount: len(observed),
		Classes:    observed,
	}
}

func ratio(numerator, denominator int) *float64 {
	if denominator == 0 {
		return nil // tidak terdefinisi, bukan nol
	}
	value := float64(numerator) / float64(denominator)
	return &value
}

func harmonicMean(precision, recall *float64) *float64 {
	if precision == nil || recall == nil {
		return nil
	}
	if *precision+*recall == 0 {
		zero := 0.0
		return &zero
	}
	value := 2 * (*precision) * (*recall) / (*precision + *recall)
	if math.IsNaN(value) {
		return nil
	}
	return &value
}

func valueOrZero(value *float64) float64 {
	if value == nil {
		return 0
	}
	return *value
}

func newMatrix(size int) [][]int {
	matrix := make([][]int, size)
	for i := range matrix {
		matrix[i] = make([]int, size)
	}
	return matrix
}
