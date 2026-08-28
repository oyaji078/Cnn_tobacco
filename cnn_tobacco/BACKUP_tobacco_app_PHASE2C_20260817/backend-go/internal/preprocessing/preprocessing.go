package preprocessing

import (
	"fmt"
	"image"
	"image/color"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"os"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

const InputSize = 224

// Dataset TLA dinormalisasi dengan Shades-of-Gray colour constancy
// (Finlayson & Trezzi 2004) sebelum training. Inference wajib memakai
// normalisasi yang sama, kalau tidak gambar masuk dalam distribusi berbeda
// dari data latih dan akurasinya turun.
const shadesOfGrayPower = 6.0

// Estimasi iluminan adalah statistik global, jadi cukup diambil dari sampel
// bergaris supaya foto belasan megapiksel tidak memperlambat request.
const maxIlluminantSamples = 200000

func ImageToNHWCTensor(path string) ([]float32, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	source, _, err := image.Decode(file)
	if err != nil {
		return nil, fmt.Errorf("gambar tidak bisa didecode: %w", err)
	}

	// Iluminan diukur pada gambar resolusi penuh, sama seperti pipeline
	// dataset yang menerapkan white balance sebelum resize.
	gain := estimateShadesOfGrayGain(source)

	dst := image.NewRGBA(image.Rect(0, 0, InputSize, InputSize))
	draw.ApproxBiLinear.Scale(dst, dst.Bounds(), source, source.Bounds(), draw.Over, nil)

	tensor := make([]float32, 0, InputSize*InputSize*3)
	for y := 0; y < InputSize; y++ {
		for x := 0; x < InputSize; x++ {
			rgba := color.RGBAModel.Convert(dst.At(x, y)).(color.RGBA)
			tensor = append(
				tensor,
				clampToByteRange(float64(rgba.R)*gain[0]),
				clampToByteRange(float64(rgba.G)*gain[1]),
				clampToByteRange(float64(rgba.B)*gain[2]),
			)
		}
	}
	return tensor, nil
}

// estimateShadesOfGrayGain menghitung faktor pengali per kanal RGB.
//
//	illuminant_c = (rata-rata(I_c^p))^(1/p)
//	illuminant   = illuminant / ||illuminant||
//	gain_c       = 1 / (illuminant_c * sqrt(3))
//
// Gambar yang sudah ter-normalisasi menghasilkan gain mendekati 1, jadi
// menerapkannya dua kali tidak merusak gambar.
func estimateShadesOfGrayGain(img image.Image) [3]float64 {
	neutral := [3]float64{1, 1, 1}
	bounds := img.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	if width <= 0 || height <= 0 {
		return neutral
	}

	stride := 1
	for (width/stride)*(height/stride) > maxIlluminantSamples {
		stride++
	}

	var sums [3]float64
	samples := 0.0
	for y := bounds.Min.Y; y < bounds.Max.Y; y += stride {
		for x := bounds.Min.X; x < bounds.Max.X; x += stride {
			rgba := color.RGBAModel.Convert(img.At(x, y)).(color.RGBA)
			sums[0] += math.Pow(float64(rgba.R), shadesOfGrayPower)
			sums[1] += math.Pow(float64(rgba.G), shadesOfGrayPower)
			sums[2] += math.Pow(float64(rgba.B), shadesOfGrayPower)
			samples++
		}
	}
	if samples == 0 {
		return neutral
	}

	var illuminant [3]float64
	var norm float64
	for i := range illuminant {
		illuminant[i] = math.Pow(sums[i]/samples, 1.0/shadesOfGrayPower)
		norm += illuminant[i] * illuminant[i]
	}
	norm = math.Sqrt(norm)
	if norm == 0 {
		return neutral
	}

	var gain [3]float64
	for i := range gain {
		normalized := illuminant[i] / norm
		if normalized <= 0 {
			gain[i] = 1
			continue
		}
		gain[i] = 1.0 / (normalized * math.Sqrt(3))
	}
	return gain
}

func clampToByteRange(value float64) float32 {
	if value < 0 {
		return 0
	}
	if value > 255 {
		return 255
	}
	return float32(value)
}
