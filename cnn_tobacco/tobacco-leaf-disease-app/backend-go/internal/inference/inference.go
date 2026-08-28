package inference

import (
	"fmt"
	"log"
	"math"
	"os"
	"sync"

	ort "github.com/yalue/onnxruntime_go"
)

type Service struct {
	modelPath    string
	dllPath      string
	modelVersion string
	classes      []string
	inputName    string
	outputName   string
	ready        bool
	initError    string
	session      *ort.DynamicAdvancedSession
	mu           sync.Mutex
}

type Result struct {
	ClassName   string
	Confidence  float64
	Probability []float64
}

func NewService(modelPath string, dllPath string, modelVersion string, classes []string) *Service {
	service := &Service{
		modelPath:    modelPath,
		dllPath:      dllPath,
		modelVersion: modelVersion,
		classes:      classes,
		inputName:    "input_image",
		outputName:   "probabilities",
	}
	if err := service.initialize(); err != nil {
		service.ready = false
		service.initError = err.Error()
		log.Printf("ONNX model belum siap: %v", err)
	}
	return service
}

func (s *Service) initialize() error {
	if _, err := os.Stat(s.modelPath); err != nil {
		return fmt.Errorf("model ONNX tidak ditemukan di %s", s.modelPath)
	}
	if _, err := os.Stat(s.dllPath); err != nil {
		return fmt.Errorf("onnxruntime.dll tidak ditemukan di %s", s.dllPath)
	}

	ort.SetSharedLibraryPath(s.dllPath)
	if err := ort.InitializeEnvironment(ort.WithLogLevelWarning()); err != nil {
		return err
	}

	inputs, outputs, err := ort.GetInputOutputInfo(s.modelPath)
	if err == nil {
		if len(inputs) > 0 {
			s.inputName = inputs[0].Name
		}
		if len(outputs) > 0 {
			s.outputName = outputs[0].Name
		}
	}

	session, err := ort.NewDynamicAdvancedSession(
		s.modelPath,
		[]string{s.inputName},
		[]string{s.outputName},
		nil,
	)
	if err != nil {
		_ = ort.DestroyEnvironment()
		return err
	}
	s.session = session
	s.ready = true
	return nil
}

func (s *Service) Close() {
	if s.session != nil {
		_ = s.session.Destroy()
	}
	if ort.IsInitialized() {
		_ = ort.DestroyEnvironment()
	}
}

func (s *Service) Ready() bool {
	return s.ready
}

func (s *Service) InitError() string {
	return s.initError
}

func (s *Service) ModelVersion() string {
	return s.modelVersion
}

func (s *Service) ModelPath() string {
	return s.modelPath
}

func (s *Service) InputName() string {
	return s.inputName
}

func (s *Service) OutputName() string {
	return s.outputName
}

func (s *Service) Predict(input []float32) (Result, error) {
	if !s.ready || s.session == nil {
		return Result{}, fmt.Errorf("model belum siap: %s", s.initError)
	}
	expected := 1 * 224 * 224 * 3
	if len(input) != expected {
		return Result{}, fmt.Errorf("ukuran tensor salah: got %d want %d", len(input), expected)
	}

	inputTensor, err := ort.NewTensor(ort.NewShape(1, 224, 224, 3), input)
	if err != nil {
		return Result{}, err
	}
	defer inputTensor.Destroy()

	outputTensor, err := ort.NewEmptyTensor[float32](ort.NewShape(1, int64(len(s.classes))))
	if err != nil {
		return Result{}, err
	}
	defer outputTensor.Destroy()

	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.session.Run([]ort.Value{inputTensor}, []ort.Value{outputTensor}); err != nil {
		return Result{}, err
	}

	output := outputTensor.GetData()
	probabilities := make([]float64, len(output))
	bestIndex := 0
	bestConfidence := math.Inf(-1)
	for i, value := range output {
		probabilities[i] = float64(value)
		if probabilities[i] > bestConfidence {
			bestConfidence = probabilities[i]
			bestIndex = i
		}
	}

	return Result{
		ClassName:   s.classes[bestIndex],
		Confidence:  bestConfidence,
		Probability: probabilities,
	}, nil
}
