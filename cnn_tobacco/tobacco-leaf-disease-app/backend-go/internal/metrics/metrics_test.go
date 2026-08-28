package metrics

import (
	"math"
	"testing"
)

const tolerance = 1e-9

func approx(t *testing.T, label string, got *float64, want float64) {
	t.Helper()
	if got == nil {
		t.Fatalf("%s = null, harusnya %v", label, want)
	}
	if math.Abs(*got-want) > tolerance {
		t.Errorf("%s = %v, harusnya %v", label, *got, want)
	}
}

func mustBeNil(t *testing.T, label string, got *float64) {
	t.Helper()
	if got != nil {
		t.Errorf("%s = %v, harusnya null (tidak terdefinisi)", label, *got)
	}
}

// Contoh deterministik dari spesifikasi Phase 2C.
//
//	aktual  : cmv, cmv,     healthy, tmv, wildfire
//	prediksi: cmv, healthy, healthy, tmv, frog_eye
//
// Benar: cmv, healthy, tmv -> 3 dari 5.
func TestComputeDeterministicExample(t *testing.T) {
	samples := []Sample{
		{Actual: "cmv", Predicted: "cmv"},
		{Actual: "cmv", Predicted: "healthy"},
		{Actual: "healthy", Predicted: "healthy"},
		{Actual: "tmv", Predicted: "tmv"},
		{Actual: "wildfire", Predicted: "frog_eye"},
	}

	report := Compute(samples, 20)

	if report.SampleCount != 5 {
		t.Fatalf("sample_count = %d, harusnya 5", report.SampleCount)
	}
	approx(t, "accuracy", report.Accuracy, 3.0/5.0)

	// Confusion matrix: baris = aktual, kolom = prediksi.
	want := map[[2]string]int{
		{"cmv", "cmv"}:           1,
		{"cmv", "healthy"}:       1,
		{"healthy", "healthy"}:   1,
		{"tmv", "tmv"}:           1,
		{"wildfire", "frog_eye"}: 1,
	}
	total := 0
	for i, actual := range Classes {
		for j, predicted := range Classes {
			got := report.ConfusionMatrix[i][j]
			total += got
			if expected := want[[2]string{actual, predicted}]; got != expected {
				t.Errorf("confusion[%s][%s] = %d, harusnya %d", actual, predicted, got, expected)
			}
		}
	}
	if total != 5 {
		t.Errorf("total confusion matrix = %d, harusnya 5", total)
	}

	byClass := map[string]ClassReport{}
	for _, entry := range report.PerClass {
		byClass[entry.Class] = entry
	}

	// support = jumlah sampel dengan label aktual tersebut
	supports := map[string]int{"brown_spot": 0, "cmv": 2, "frog_eye": 0, "healthy": 1, "tmv": 1, "wildfire": 1}
	for class, expected := range supports {
		if got := byClass[class].Support; got != expected {
			t.Errorf("support %s = %d, harusnya %d", class, got, expected)
		}
	}

	// cmv: 1 dari 2 benar, dan hanya cmv yang pernah diprediksi sebagai cmv.
	approx(t, "precision cmv", byClass["cmv"].Precision, 1.0)
	approx(t, "recall cmv", byClass["cmv"].Recall, 0.5)
	approx(t, "f1 cmv", byClass["cmv"].F1, 2.0/3.0)

	// healthy: diprediksi 2 kali, benar 1 kali.
	approx(t, "precision healthy", byClass["healthy"].Precision, 0.5)
	approx(t, "recall healthy", byClass["healthy"].Recall, 1.0)

	// tmv: sempurna pada sampel ini.
	approx(t, "precision tmv", byClass["tmv"].Precision, 1.0)
	approx(t, "recall tmv", byClass["tmv"].Recall, 1.0)

	// wildfire: ada 1 sampel, tidak pernah diprediksi benar.
	approx(t, "recall wildfire", byClass["wildfire"].Recall, 0.0)
	// wildfire tidak pernah diprediksi sama sekali -> presisi tidak terdefinisi.
	mustBeNil(t, "precision wildfire", byClass["wildfire"].Precision)

	// frog_eye diprediksi sekali tetapi tidak pernah menjadi label aktual.
	approx(t, "precision frog_eye", byClass["frog_eye"].Precision, 0.0)
	mustBeNil(t, "recall frog_eye", byClass["frog_eye"].Recall)

	// brown_spot tidak muncul sama sekali.
	mustBeNil(t, "precision brown_spot", byClass["brown_spot"].Precision)
	mustBeNil(t, "recall brown_spot", byClass["brown_spot"].Recall)

	// Penyakit terbaca sehat: hanya cmv -> healthy.
	if report.DiseaseAsHealthy.Total != 1 {
		t.Errorf("disease_as_healthy = %d, harusnya 1", report.DiseaseAsHealthy.Total)
	}
	if report.DiseaseAsHealthy.ByClass["cmv"] != 1 {
		t.Errorf("disease_as_healthy cmv = %d, harusnya 1", report.DiseaseAsHealthy.ByClass["cmv"])
	}
	// Sehat terbaca penyakit: tidak ada pada contoh ini.
	if report.HealthyAsDisease != 0 {
		t.Errorf("healthy_as_disease = %d, harusnya 0", report.HealthyAsDisease)
	}

	// ---------------------------------------------------------------------
	// macro_fixed_6: dirata-ratakan atas SELURUH enam kelas.
	//
	// Nilai per kelas dengan konvensi zero_division=0:
	//
	//   kelas        precision  recall  f1
	//   brown_spot   0 (n/a)    0 (n/a) 0 (n/a)
	//   cmv          1.0        0.5     2/3
	//   frog_eye     0.0        0 (n/a) 0
	//   healthy      0.5        1.0     2/3
	//   tmv          1.0        1.0     1.0
	//   wildfire     0 (n/a)    0.0     0
	// ---------------------------------------------------------------------
	if report.MacroFixed6.ClassCount != 6 {
		t.Errorf("macro_fixed_6 class_count = %d, harusnya 6", report.MacroFixed6.ClassCount)
	}
	approx(t, "macro_fixed_6 precision", report.MacroFixed6.Precision, (0.0+1.0+0.0+0.5+1.0+0.0)/6.0)
	approx(t, "macro_fixed_6 recall", report.MacroFixed6.Recall, (0.0+0.5+0.0+1.0+1.0+0.0)/6.0)
	approx(t, "macro_fixed_6 f1", report.MacroFixed6.F1, (0.0+2.0/3.0+0.0+2.0/3.0+1.0+0.0)/6.0)

	// Kesalahan prediksi frog_eye (false positive) HARUS ikut menekan macro
	// enam kelas meskipun frog_eye tidak pernah menjadi label aktual.
	if byClass["frog_eye"].FalsePositive != 1 {
		t.Errorf("false positive frog_eye = %d, harusnya 1", byClass["frog_eye"].FalsePositive)
	}

	// ---------------------------------------------------------------------
	// macro_observed: hanya 4 kelas yang muncul sebagai label aktual.
	// ---------------------------------------------------------------------
	if report.MacroObserved.ClassCount != 4 {
		t.Errorf("macro_observed class_count = %d, harusnya 4", report.MacroObserved.ClassCount)
	}
	expectedObserved := []string{"cmv", "healthy", "tmv", "wildfire"}
	for i, class := range expectedObserved {
		if report.MacroObserved.Classes[i] != class {
			t.Errorf("macro_observed kelas index %d = %q, harusnya %q",
				i, report.MacroObserved.Classes[i], class)
		}
	}
	approx(t, "macro_observed precision", report.MacroObserved.Precision, (1.0+0.5+1.0+0.0)/4.0)
	approx(t, "macro_observed recall", report.MacroObserved.Recall, (0.5+1.0+1.0+0.0)/4.0)
	approx(t, "macro_observed f1", report.MacroObserved.F1, (2.0/3.0+2.0/3.0+1.0+0.0)/4.0)

	// Kedua macro TIDAK boleh menghasilkan angka yang sama pada data ini;
	// kalau sama, berarti salah satunya tidak dihitung sesuai definisinya.
	if math.Abs(*report.MacroFixed6.F1-*report.MacroObserved.F1) < tolerance {
		t.Error("macro_fixed_6 dan macro_observed tidak boleh identik pada kohort ini")
	}

	// `macro` dipertahankan sebagai alias macro_fixed_6.
	approx(t, "macro (alias) f1", report.Macro.F1, *report.MacroFixed6.F1)

	// Weighted memakai bobot support: cmv 2, healthy 1, tmv 1, wildfire 1.
	approx(t, "weighted recall", report.Weighted.Recall, (0.5*2+1.0*1+1.0*1+0.0*1)/5.0)

	// Baru 4 dari 6 kelas terwakili.
	if report.ClassesRepresented != 4 {
		t.Errorf("classes_represented = %d, harusnya 4", report.ClassesRepresented)
	}
	if report.EvaluationStatus != StatusPreliminary {
		t.Errorf("evaluation_status = %q, harusnya preliminary", report.EvaluationStatus)
	}
}

// Saat seluruh enam kelas terwakili dan sempurna, kedua macro bertemu di 1.0.
func TestBothMacrosAgreeWhenAllClassesCovered(t *testing.T) {
	var samples []Sample
	for _, class := range Classes {
		samples = append(samples, Sample{Actual: class, Predicted: class})
	}

	report := Compute(samples, 1)

	approx(t, "macro_fixed_6 f1", report.MacroFixed6.F1, 1.0)
	approx(t, "macro_observed f1", report.MacroObserved.F1, 1.0)
	if report.MacroFixed6.ClassCount != 6 || report.MacroObserved.ClassCount != 6 {
		t.Errorf("keduanya harus mencakup 6 kelas, dapat %d dan %d",
			report.MacroFixed6.ClassCount, report.MacroObserved.ClassCount)
	}
	if report.ClassesRepresented != 6 {
		t.Errorf("classes_represented = %d, harusnya 6", report.ClassesRepresented)
	}
}

// Satu kelas saja: macro enam kelas jauh lebih kecil daripada macro teramati.
// Perbedaan inilah alasan keduanya tidak boleh disebut sama.
func TestMacroFixedPenalisesMissingClasses(t *testing.T) {
	samples := []Sample{
		{Actual: "cmv", Predicted: "cmv"},
		{Actual: "cmv", Predicted: "cmv"},
	}

	report := Compute(samples, 20)

	// Hanya cmv yang sempurna; lima kelas lain tidak terwakili -> 1/6.
	approx(t, "macro_fixed_6 f1", report.MacroFixed6.F1, 1.0/6.0)
	// Pada kelas teramati, modelnya sempurna.
	approx(t, "macro_observed f1", report.MacroObserved.F1, 1.0)
	if report.MacroObserved.ClassCount != 1 {
		t.Errorf("macro_observed class_count = %d, harusnya 1", report.MacroObserved.ClassCount)
	}
	if report.EvaluationStatus != StatusPreliminary {
		t.Errorf("evaluation_status = %q, harusnya preliminary", report.EvaluationStatus)
	}
}

func TestComputeEmptyReturnsNullMetrics(t *testing.T) {
	report := Compute(nil, 20)

	if report.SampleCount != 0 {
		t.Errorf("sample_count = %d, harusnya 0", report.SampleCount)
	}
	// Nol sampel bukan berarti performanya nol. Kedua macro wajib null.
	mustBeNil(t, "accuracy", report.Accuracy)
	mustBeNil(t, "macro_fixed_6 precision", report.MacroFixed6.Precision)
	mustBeNil(t, "macro_fixed_6 recall", report.MacroFixed6.Recall)
	mustBeNil(t, "macro_fixed_6 f1", report.MacroFixed6.F1)
	mustBeNil(t, "macro_observed precision", report.MacroObserved.Precision)
	mustBeNil(t, "macro_observed recall", report.MacroObserved.Recall)
	mustBeNil(t, "macro_observed f1", report.MacroObserved.F1)
	mustBeNil(t, "macro (alias) f1", report.Macro.F1)
	mustBeNil(t, "weighted f1", report.Weighted.F1)
	if report.ClassesRepresented != 0 {
		t.Errorf("classes_represented = %d, harusnya 0", report.ClassesRepresented)
	}
	if report.EvaluationStatus != StatusNoData {
		t.Errorf("evaluation_status = %q, harusnya no_data", report.EvaluationStatus)
	}
	if len(report.ConfusionMatrix) != 6 || len(report.ConfusionMatrix[0]) != 6 {
		t.Error("confusion matrix harus tetap 6x6 meski kosong")
	}
	for _, entry := range report.PerClass {
		mustBeNil(t, "precision "+entry.Class, entry.Precision)
		mustBeNil(t, "recall "+entry.Class, entry.Recall)
	}
}

// out_of_scope dihitung terpisah dan tidak boleh memengaruhi accuracy.
func TestOutOfScopeExcludedFromClassificationMetrics(t *testing.T) {
	samples := []Sample{
		{Actual: "cmv", Predicted: "cmv"},
		{Actual: OutOfScopeLabel, Predicted: "wildfire"},
		{Actual: OutOfScopeLabel, Predicted: "wildfire"},
		{Actual: OutOfScopeLabel, Predicted: "cmv"},
	}

	report := Compute(samples, 20)

	if report.SampleCount != 1 {
		t.Errorf("sample_count = %d, harusnya 1 (out_of_scope tidak ikut)", report.SampleCount)
	}
	approx(t, "accuracy", report.Accuracy, 1.0)
	if report.OutOfScopeCount != 3 {
		t.Errorf("out_of_scope_count = %d, harusnya 3", report.OutOfScopeCount)
	}
	if report.OutOfScopePredictions["wildfire"] != 2 || report.OutOfScopePredictions["cmv"] != 1 {
		t.Errorf("sebaran prediksi out_of_scope salah: %v", report.OutOfScopePredictions)
	}
	// out_of_scope tidak boleh muncul sebagai kelas.
	for _, class := range report.Classes {
		if class == OutOfScopeLabel {
			t.Error("out_of_scope tidak boleh menjadi kelas model")
		}
	}
	total := 0
	for i := range report.ConfusionMatrix {
		for j := range report.ConfusionMatrix[i] {
			total += report.ConfusionMatrix[i][j]
		}
	}
	if total != 1 {
		t.Errorf("confusion matrix memuat %d sampel, harusnya 1", total)
	}
}

func TestHealthyAsDiseaseCounted(t *testing.T) {
	samples := []Sample{
		{Actual: "healthy", Predicted: "wildfire"},
		{Actual: "healthy", Predicted: "healthy"},
		{Actual: "tmv", Predicted: "healthy"},
		{Actual: "brown_spot", Predicted: "healthy"},
	}

	report := Compute(samples, 20)

	if report.HealthyAsDisease != 1 {
		t.Errorf("healthy_as_disease = %d, harusnya 1", report.HealthyAsDisease)
	}
	if report.DiseaseAsHealthy.Total != 2 {
		t.Errorf("disease_as_healthy = %d, harusnya 2", report.DiseaseAsHealthy.Total)
	}
	if report.DiseaseAsHealthy.ByClass["tmv"] != 1 || report.DiseaseAsHealthy.ByClass["brown_spot"] != 1 {
		t.Errorf("rincian disease_as_healthy salah: %v", report.DiseaseAsHealthy.ByClass)
	}
}

// Semua kelas memenuhi target -> status usable.
func TestEvaluationStatusUsable(t *testing.T) {
	var samples []Sample
	for _, class := range Classes {
		for i := 0; i < 2; i++ {
			samples = append(samples, Sample{Actual: class, Predicted: class})
		}
	}

	report := Compute(samples, 2)
	if report.EvaluationStatus != StatusUsable {
		t.Errorf("evaluation_status = %q, harusnya usable", report.EvaluationStatus)
	}
	if len(report.ClassesBelowTarget) != 0 {
		t.Errorf("tidak boleh ada kelas di bawah target: %v", report.ClassesBelowTarget)
	}
	approx(t, "accuracy", report.Accuracy, 1.0)
	approx(t, "macro f1", report.Macro.F1, 1.0)
}

// Urutan kelas menentukan arti confusion matrix dan tidak boleh berubah.
func TestClassOrderIsFixed(t *testing.T) {
	expected := []string{"brown_spot", "cmv", "frog_eye", "healthy", "tmv", "wildfire"}
	if len(Classes) != len(expected) {
		t.Fatalf("jumlah kelas = %d, harusnya %d", len(Classes), len(expected))
	}
	for i, class := range expected {
		if Classes[i] != class {
			t.Errorf("kelas index %d = %q, harusnya %q", i, Classes[i], class)
		}
	}
}
