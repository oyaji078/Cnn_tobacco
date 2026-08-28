package inference

import (
	"math"
	"testing"
)

const epsilon = 1e-9

func TestComputeUncertaintyConfidentPrediction(t *testing.T) {
	probabilities := []float64{0.02, 0.86, 0.03, 0.04, 0.03, 0.02}
	result := ComputeUncertainty(probabilities)

	if math.Abs(result.Top1-0.86) > epsilon {
		t.Errorf("top1 = %v, harusnya 0.86", result.Top1)
	}
	if math.Abs(result.Top2-0.04) > epsilon {
		t.Errorf("top2 = %v, harusnya 0.04", result.Top2)
	}
	if math.Abs(result.Margin-0.82) > epsilon {
		t.Errorf("margin = %v, harusnya 0.82", result.Margin)
	}
	if result.NormalizedEntropy < 0 || result.NormalizedEntropy > 1 {
		t.Errorf("normalized_entropy = %v, harus berada di 0..1", result.NormalizedEntropy)
	}
}

// Sebaran rata adalah kondisi paling tidak pasti: entropi ternormalisasi = 1.
func TestComputeUncertaintyUniformDistribution(t *testing.T) {
	probabilities := make([]float64, 6)
	for i := range probabilities {
		probabilities[i] = 1.0 / 6.0
	}

	result := ComputeUncertainty(probabilities)
	if math.Abs(result.NormalizedEntropy-1.0) > 1e-9 {
		t.Errorf("normalized_entropy = %v, harusnya 1.0", result.NormalizedEntropy)
	}
	if math.Abs(result.Margin) > epsilon {
		t.Errorf("margin = %v, harusnya 0", result.Margin)
	}
}

// Sebaran yang sepenuhnya yakin: entropi 0.
func TestComputeUncertaintyCertainDistribution(t *testing.T) {
	result := ComputeUncertainty([]float64{0, 0, 1, 0, 0, 0})

	if math.Abs(result.Entropy) > epsilon {
		t.Errorf("entropy = %v, harusnya 0", result.Entropy)
	}
	if math.Abs(result.NormalizedEntropy) > epsilon {
		t.Errorf("normalized_entropy = %v, harusnya 0", result.NormalizedEntropy)
	}
	if math.Abs(result.Margin-1.0) > epsilon {
		t.Errorf("margin = %v, harusnya 1.0", result.Margin)
	}
}

// Urutan kelas asli tidak boleh ikut berubah saat statistik dihitung, karena
// index probabilities menentukan pemetaan kelas model.
func TestComputeUncertaintyDoesNotMutateInput(t *testing.T) {
	probabilities := []float64{0.1, 0.5, 0.2, 0.05, 0.1, 0.05}
	original := append([]float64(nil), probabilities...)

	ComputeUncertainty(probabilities)

	for i := range probabilities {
		if probabilities[i] != original[i] {
			t.Fatalf("probabilities berubah pada index %d: %v -> %v", i, original[i], probabilities[i])
		}
	}
}

func TestComputeUncertaintyEmptyInput(t *testing.T) {
	result := ComputeUncertainty(nil)
	if result != (Uncertainty{}) {
		t.Errorf("input kosong harus menghasilkan struct kosong, dapat %+v", result)
	}
}

// Prediksi yang lebih tegas harus punya entropi lebih rendah.
func TestEntropyOrdering(t *testing.T) {
	confident := ComputeUncertainty([]float64{0.9, 0.04, 0.02, 0.02, 0.01, 0.01})
	unsure := ComputeUncertainty([]float64{0.3, 0.25, 0.2, 0.1, 0.1, 0.05})

	if confident.Entropy >= unsure.Entropy {
		t.Errorf("entropi prediksi tegas (%v) harus lebih kecil daripada yang ragu (%v)",
			confident.Entropy, unsure.Entropy)
	}
}
