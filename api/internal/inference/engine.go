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
	"sync"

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
	DetectorPath string `json:"detector_path"`
	DetectorSHA  string `json:"detector_sha256"`
}

type Engine struct {
	// mu dipegang (read) selama inferensi; Reconfigure memegang write lock
	// saat mengganti sesi atau jumlah slot.
	mu       sync.RWMutex
	session  *ort.DynamicAdvancedSession
	detector *ort.DynamicAdvancedSession
	sem      chan struct{}
	dim      int
	info     Info
}

// New memuat model pengenal wajah dan detektor wajah. workers membatasi berapa
// gambar yang boleh diproses bersamaan.
func New(libPath, modelPath, detectorPath string, workers, intraThreads int) (*Engine, error) {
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

	session, err := newSession(modelPath, in.Name, out.Name, intraThreads)
	if err != nil {
		return nil, err
	}

	sum, size, err := fileSHA256(modelPath)
	if err != nil {
		session.Destroy()
		return nil, err
	}
	detector, err := newDetectorSession(detectorPath, intraThreads)
	if err != nil {
		session.Destroy()
		return nil, fmt.Errorf("muat detektor wajah %s: %w", detectorPath, err)
	}
	detSum, _, err := fileSHA256(detectorPath)
	if err != nil {
		session.Destroy()
		detector.Destroy()
		return nil, err
	}
	e := &Engine{
		session:  session,
		detector: detector,
		sem:      make(chan struct{}, workers),
		dim:      int(out.Dimensions[1]),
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
			DetectorPath: detectorPath,
			DetectorSHA:  detSum,
		},
	}
	return e, nil
}

func newSession(modelPath, input, output string, intraThreads int) (*ort.DynamicAdvancedSession, error) {
	return newSessionNames(modelPath, []string{input}, []string{output}, intraThreads)
}

func newSessionNames(modelPath string, inputs, outputs []string, intraThreads int) (*ort.DynamicAdvancedSession, error) {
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
	session, err := ort.NewDynamicAdvancedSession(modelPath, inputs, outputs, opts)
	if err != nil {
		return nil, fmt.Errorf("buat sesi onnxruntime: %w", err)
	}
	return session, nil
}

func (e *Engine) Info() Info {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.info
}

func (e *Engine) Dim() int { return e.dim }

// Reconfigure mengubah jumlah inferensi bersamaan dan thread per inferensi tanpa restart.
// Kalau jumlah thread berubah, sesi baru dibuat dulu lalu ditukar setelah inferensi
// yang sedang berjalan selesai.
func (e *Engine) Reconfigure(workers, intraThreads int) error {
	if workers < 1 {
		workers = 1
	}
	if intraThreads < 1 {
		intraThreads = 1
	}
	info := e.Info()
	var next, nextDet *ort.DynamicAdvancedSession
	if intraThreads != info.IntraThreads {
		var err error
		next, err = newSession(info.Path, info.InputName, info.OutputName, intraThreads)
		if err != nil {
			return err
		}
		nextDet, err = newDetectorSession(info.DetectorPath, intraThreads)
		if err != nil {
			next.Destroy()
			return err
		}
	}
	if next == nil && workers == info.Workers {
		return nil
	}
	e.mu.Lock()
	old, oldDet := e.session, e.detector
	if next != nil {
		e.session, e.detector = next, nextDet
		e.info.IntraThreads = intraThreads
	}
	if workers != e.info.Workers {
		e.sem = make(chan struct{}, workers)
		e.info.Workers = workers
	}
	e.mu.Unlock()
	if next != nil {
		old.Destroy()
		oldDet.Destroy()
	}
	return nil
}

// Embed menerima tensor CHW [3*112*112] yang sudah dinormalisasi dan
// mengembalikan embedding (sudah dinormalisasi L2 oleh model).
func (e *Engine) Embed(ctx context.Context, pixels []float32) ([]float32, error) {
	if len(pixels) != channels*InputSize*InputSize {
		return nil, errors.New("ukuran tensor input salah")
	}
	release, err := e.acquire(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	return e.run(pixels)
}

// acquire memegang read lock dan satu slot inferensi.
func (e *Engine) acquire(ctx context.Context) (func(), error) {
	e.mu.RLock()
	sem := e.sem
	select {
	case sem <- struct{}{}:
		return func() { <-sem; e.mu.RUnlock() }, nil
	case <-ctx.Done():
		e.mu.RUnlock()
		return nil, ctx.Err()
	}
}

// run menjalankan model pengenal wajah; pemanggil harus memegang slot dari acquire.
func (e *Engine) run(pixels []float32) ([]float32, error) {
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
	e.detector.Destroy()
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
