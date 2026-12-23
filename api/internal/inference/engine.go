// Package inference menjalankan model BuntuFace (ONNX) lewat onnxruntime.
package inference

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"

	ort "github.com/yalue/onnxruntime_go"
)

const (
	InputSize = 112
	channels  = 3
)

type Info struct {
	Path         string `json:"path"`
	SHA256       string `json:"sha256"`
	SizeBytes    int64  `json:"size_bytes"`
	InputName    string `json:"input_name"`
	InputShape   string `json:"input_shape"`
	OutputName   string `json:"output_name"`
	OutputShape  string `json:"output_shape"`
	EmbeddingDim int    `json:"embedding_dim"`
	ORTVersion   string `json:"onnxruntime_version"`
	Workers      int    `json:"workers"`
	IntraThreads int    `json:"intra_op_threads"`
}

type Engine struct {
	session *ort.DynamicAdvancedSession
	sem     chan struct{}
	dim     int
	info    Info
}

// New memuat model. workers membatasi berapa inferensi yang boleh berjalan bersamaan.
func New(libPath, modelPath string, workers, intraThreads int) (*Engine, error) {
	ort.SetSharedLibraryPath(libPath)
	if !ort.IsInitialized() {
		if err := ort.InitializeEnvironment(); err != nil {
			return nil, fmt.Errorf("inisialisasi onnxruntime (%s): %w", libPath, err)
		}
	}

	inputs, outputs, err := ort.GetInputOutputInfo(modelPath)
	if err != nil {
		return nil, fmt.Errorf("baca model %s: %w", modelPath, err)
	}
	if len(inputs) != 1 || len(outputs) != 1 {
		return nil, fmt.Errorf("model harus punya 1 input dan 1 output, dapat %d dan %d", len(inputs), len(outputs))
	}
	in, out := inputs[0], outputs[0]
	if len(in.Dimensions) != 4 || in.Dimensions[1] != channels || in.Dimensions[2] != InputSize || in.Dimensions[3] != InputSize {
		return nil, fmt.Errorf("input %q berbentuk %v, diharapkan [1 3 112 112]", in.Name, in.Dimensions)
	}
	if len(out.Dimensions) != 2 || out.Dimensions[1] <= 0 {
		return nil, fmt.Errorf("output %q berbentuk %v, diharapkan [1 D]", out.Name, out.Dimensions)
	}

	opts, err := ort.NewSessionOptions()
	if err != nil {
		return nil, err
	}
	defer opts.Destroy()
	if err := opts.SetIntraOpNumThreads(intraThreads); err != nil {
		return nil, err
	}
	if err := opts.SetInterOpNumThreads(1); err != nil {
		return nil, err
	}
	session, err := ort.NewDynamicAdvancedSession(modelPath, []string{in.Name}, []string{out.Name}, opts)
	if err != nil {
		return nil, fmt.Errorf("buat sesi onnxruntime: %w", err)
	}

	sum, size, err := fileSHA256(modelPath)
	if err != nil {
		session.Destroy()
		return nil, err
	}
	e := &Engine{
		session: session,
		sem:     make(chan struct{}, workers),
		dim:     int(out.Dimensions[1]),
		info: Info{
			Path:         modelPath,
			SHA256:       sum,
			SizeBytes:    size,
			InputName:    in.Name,
			InputShape:   in.Dimensions.String(),
			OutputName:   out.Name,
			OutputShape:  out.Dimensions.String(),
			EmbeddingDim: int(out.Dimensions[1]),
			ORTVersion:   ort.GetVersion(),
			Workers:      workers,
			IntraThreads: intraThreads,
		},
	}
	return e, nil
}

func (e *Engine) Info() Info { return e.info }
func (e *Engine) Dim() int   { return e.dim }

// Embed menerima tensor CHW [3*112*112] yang sudah dinormalisasi dan
// mengembalikan embedding (sudah dinormalisasi L2 oleh model).
func (e *Engine) Embed(ctx context.Context, pixels []float32) ([]float32, error) {
	if len(pixels) != channels*InputSize*InputSize {
		return nil, errors.New("ukuran tensor input salah")
	}
	select {
	case e.sem <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	defer func() { <-e.sem }()

	input, err := ort.NewTensor(ort.NewShape(1, channels, InputSize, InputSize), pixels)
	if err != nil {
		return nil, err
	}
	defer input.Destroy()
	output, err := ort.NewEmptyTensor[float32](ort.NewShape(1, int64(e.dim)))
	if err != nil {
		return nil, err
	}
	defer output.Destroy()
	if err := e.session.Run([]ort.Value{input}, []ort.Value{output}); err != nil {
		return nil, fmt.Errorf("inferensi: %w", err)
	}
	return append([]float32(nil), output.GetData()...), nil
}

func (e *Engine) Close() {
	e.session.Destroy()
	_ = ort.DestroyEnvironment()
}

// Similarity adalah dot product dua embedding yang sudah dinormalisasi L2.
func Similarity(a, b []float32) float32 {
	var s float32
	for i := range a {
		s += a[i] * b[i]
	}
	return s
}

func fileSHA256(path string) (string, int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(h.Sum(nil)), n, nil
}
