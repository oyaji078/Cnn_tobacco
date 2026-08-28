package visualization

import (
	"fmt"
	"image"
	"image/color"
	_ "image/jpeg"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

const maxVisualizationSize = 960

type Result struct {
	Path string
	URL  string
	Note string
}

func GenerateIndicativeHeatmap(sourcePath string, outputDir string, className string) (Result, error) {
	sourceFile, err := os.Open(sourcePath)
	if err != nil {
		return Result{}, err
	}
	defer sourceFile.Close()

	sourceImage, _, err := image.Decode(sourceFile)
	if err != nil {
		return Result{}, fmt.Errorf("gambar tidak bisa didecode untuk visualisasi: %w", err)
	}

	resized := resizeForVisualization(sourceImage)
	bounds := resized.Bounds()
	width := bounds.Dx()
	height := bounds.Dy()
	if width <= 0 || height <= 0 {
		return Result{}, fmt.Errorf("ukuran gambar tidak valid")
	}

	scores := make([]float64, width*height)
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			rgba := color.RGBAModel.Convert(resized.At(bounds.Min.X+x, bounds.Min.Y+y)).(color.RGBA)
			scores[y*width+x] = pixelScore(rgba, className)
		}
	}

	for i := 0; i < 3; i++ {
		scores = blur3x3(scores, width, height)
	}

	maxScore := 0.0
	for _, score := range scores {
		if score > maxScore {
			maxScore = score
		}
	}
	if maxScore < 0.001 {
		maxScore = 1
	}

	overlay := image.NewRGBA(image.Rect(0, 0, width, height))
	healthyMode := className == "healthy"
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			normalized := clamp(scores[y*width+x]/maxScore, 0, 1)
			if normalized < 0.16 {
				continue
			}

			alpha := uint8(45 + normalized*145)
			if healthyMode {
				alpha = uint8(float64(alpha) * 0.58)
				overlay.SetRGBA(x, y, color.RGBA{R: 28, G: 210, B: 122, A: alpha})
			} else {
				green := uint8(45 + (1-normalized)*130)
				overlay.SetRGBA(x, y, color.RGBA{R: 255, G: green, B: 28, A: alpha})
			}
		}
	}

	if err := os.MkdirAll(outputDir, 0o755); err != nil {
		return Result{}, err
	}

	baseName := strings.TrimSuffix(filepath.Base(sourcePath), filepath.Ext(sourcePath))
	filename := fmt.Sprintf("%s_%s_overlay.png", baseName, time.Now().UTC().Format("150405"))
	outputPath := filepath.Join(outputDir, filename)

	outputFile, err := os.Create(outputPath)
	if err != nil {
		return Result{}, err
	}
	defer outputFile.Close()

	if err := png.Encode(outputFile, overlay); err != nil {
		return Result{}, err
	}

	return Result{
		Path: outputPath,
		URL:  "/storage/visualizations/" + filename,
		Note: "Overlay ini adalah indikasi area yang paling berpengaruh terhadap prediksi model klasifikasi, bukan segmentasi lesi presisi.",
	}, nil
}

func resizeForVisualization(source image.Image) *image.RGBA {
	bounds := source.Bounds()
	width := bounds.Dx()
	height := bounds.Dy()
	scale := math.Min(float64(maxVisualizationSize)/float64(width), float64(maxVisualizationSize)/float64(height))
	if scale > 1 {
		scale = 1
	}
	targetWidth := max(1, int(math.Round(float64(width)*scale)))
	targetHeight := max(1, int(math.Round(float64(height)*scale)))

	target := image.NewRGBA(image.Rect(0, 0, targetWidth, targetHeight))
	draw.CatmullRom.Scale(target, target.Bounds(), source, bounds, draw.Over, nil)
	return target
}

func pixelScore(pixel color.RGBA, className string) float64 {
	r := float64(pixel.R) / 255.0
	g := float64(pixel.G) / 255.0
	b := float64(pixel.B) / 255.0

	maxChannel := math.Max(r, math.Max(g, b))
	minChannel := math.Min(r, math.Min(g, b))
	brightness := (r + g + b) / 3.0
	saturation := 0.0
	if maxChannel > 0 {
		saturation = (maxChannel - minChannel) / maxChannel
	}

	greenDominance := clamp((g-math.Max(r, b))*2.4, 0, 1)
	yellowBrown := clamp(((r+g)/2.0)-b-0.08, 0, 1) * clamp(saturation*1.6, 0, 1)
	darkSpot := clamp((0.48-brightness)*2.2, 0, 1) * clamp(saturation*1.4, 0, 1)
	redBrown := clamp(r*0.95+g*0.45-b*1.35-0.06, 0, 1)
	lowGreen := clamp(0.62-greenDominance, 0, 1)
	leafMask := clamp(g*1.05+saturation*0.7+yellowBrown+redBrown-0.18, 0, 1)

	if className == "healthy" {
		return clamp((greenDominance*0.75+saturation*0.2)*leafMask, 0, 1)
	}

	return clamp((yellowBrown*0.34+darkSpot*0.28+redBrown*0.24+lowGreen*0.14)*leafMask, 0, 1)
}

func blur3x3(input []float64, width int, height int) []float64 {
	output := make([]float64, len(input))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			sum := 0.0
			count := 0.0
			for dy := -1; dy <= 1; dy++ {
				yy := y + dy
				if yy < 0 || yy >= height {
					continue
				}
				for dx := -1; dx <= 1; dx++ {
					xx := x + dx
					if xx < 0 || xx >= width {
						continue
					}
					sum += input[yy*width+xx]
					count++
				}
			}
			output[y*width+x] = sum / count
		}
	}
	return output
}

func clamp(value float64, minValue float64, maxValue float64) float64 {
	if value < minValue {
		return minValue
	}
	if value > maxValue {
		return maxValue
	}
	return value
}
