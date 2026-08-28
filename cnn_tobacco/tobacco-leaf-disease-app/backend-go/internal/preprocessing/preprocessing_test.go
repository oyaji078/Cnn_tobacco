package preprocessing

import (
	"image"
	"image/color"
	"math"
	"testing"
)

// Gambar abu-abu netral sudah seimbang, jadi gain-nya harus 1 di semua kanal.
func TestShadesOfGrayGainNeutralOnGrayImage(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 32, 32))
	for y := 0; y < 32; y++ {
		for x := 0; x < 32; x++ {
			img.Set(x, y, color.RGBA{R: 128, G: 128, B: 128, A: 255})
		}
	}

	gain := estimateShadesOfGrayGain(img)
	for i, value := range gain {
		if math.Abs(value-1.0) > 1e-9 {
			t.Errorf("kanal %d: gain = %v, harusnya 1.0", i, value)
		}
	}
}

// Gambar dengan semburat merah harus dikoreksi turun di kanal merah dan naik
// di kanal biru.
func TestShadesOfGrayGainCorrectsColourCast(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 32, 32))
	for y := 0; y < 32; y++ {
		for x := 0; x < 32; x++ {
			img.Set(x, y, color.RGBA{R: 200, G: 120, B: 80, A: 255})
		}
	}

	gain := estimateShadesOfGrayGain(img)
	if gain[0] >= 1.0 {
		t.Errorf("kanal merah dominan harus diredam, gain = %v", gain[0])
	}
	if gain[2] <= 1.0 {
		t.Errorf("kanal biru lemah harus dinaikkan, gain = %v", gain[2])
	}

	// Setelah dikoreksi, ketiga kanal harus jauh lebih seimbang.
	corrected := [3]float64{200 * gain[0], 120 * gain[1], 80 * gain[2]}
	spreadBefore := 200.0 - 80.0
	spreadAfter := math.Max(corrected[0], math.Max(corrected[1], corrected[2])) -
		math.Min(corrected[0], math.Min(corrected[1], corrected[2]))
	if spreadAfter >= spreadBefore {
		t.Errorf("selisih antar kanal tidak mengecil: sebelum %v, sesudah %v", spreadBefore, spreadAfter)
	}
}

func TestShadesOfGrayGainHandlesDegenerateImages(t *testing.T) {
	black := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for _, value := range estimateShadesOfGrayGain(black) {
		if value != 1.0 {
			t.Errorf("gambar hitam harus menghasilkan gain netral, dapat %v", value)
		}
	}

	empty := image.NewRGBA(image.Rect(0, 0, 0, 0))
	for _, value := range estimateShadesOfGrayGain(empty) {
		if value != 1.0 {
			t.Errorf("gambar kosong harus menghasilkan gain netral, dapat %v", value)
		}
	}
}
