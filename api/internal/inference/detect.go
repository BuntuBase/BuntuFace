package inference

import (
	"fmt"
	"image"
	"math"
	"sort"

	ort "github.com/yalue/onnxruntime_go"
	"golang.org/x/image/draw"
)

// Detektor wajah YuNet (OpenCV Zoo, lisensi MIT): input BGR 640x640 tanpa
// normalisasi, output skor, kotak, dan 5 titik wajah per sel grid stride 8/16/32.
const detSize = 640

var detStrides = []int{8, 16, 32}

func detOutputNames() []string {
	var names []string
	for _, prefix := range []string{"cls", "obj", "bbox", "kps"} {
		for _, s := range detStrides {
			names = append(names, fmt.Sprintf("%s_%d", prefix, s))
		}
	}
	return names
}

// Face adalah wajah yang ditemukan, dalam koordinat gambar asli (setelah rotasi EXIF).
type Face struct {
	Box       [4]float32    `json:"box"` // x, y, lebar, tinggi
	Score     float32       `json:"score"`
	Landmarks [5][2]float32 `json:"landmarks"`
}

func (f Face) area() float32 { return f.Box[2] * f.Box[3] }

func newDetectorSession(path string, intraThreads int) (*ort.DynamicAdvancedSession, error) {
	return newSessionNames(path, []string{"input"}, detOutputNames(), intraThreads)
}

// detectFaces menjalankan detektor dan mengembalikan wajah setelah NMS, terbesar dulu.
func detectFaces(session *ort.DynamicAdvancedSession, img *image.RGBA, minScore float32) ([]Face, error) {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	scale := float64(detSize) / float64(max(w, h))
	nw, nh := max(1, int(math.Round(float64(w)*scale))), max(1, int(math.Round(float64(h)*scale)))

	canvas := image.NewRGBA(image.Rect(0, 0, detSize, detSize)) // sisa area tetap hitam
	draw.BiLinear.Scale(canvas, image.Rect(0, 0, nw, nh), img, b, draw.Src, nil)

	const plane = detSize * detSize
	input := make([]float32, 3*plane)
	for y := 0; y < detSize; y++ {
		for x := 0; x < detSize; x++ {
			i := y*canvas.Stride + x*4
			p := y*detSize + x
			input[p] = float32(canvas.Pix[i+2]) // B
			input[plane+p] = float32(canvas.Pix[i+1])
			input[2*plane+p] = float32(canvas.Pix[i]) // R
		}
	}
	in, err := ort.NewTensor(ort.NewShape(1, 3, detSize, detSize), input)
	if err != nil {
		return nil, err
	}
	defer in.Destroy()

	outputs := make([]ort.Value, 12)
	tensors := make([]*ort.Tensor[float32], 12)
	widths := []int64{1, 1, 4, 10} // cls, obj, bbox, kps
	for pi, wdt := range widths {
		for si, s := range detStrides {
			n := int64((detSize / s) * (detSize / s))
			t, err := ort.NewEmptyTensor[float32](ort.NewShape(1, n, wdt))
			if err != nil {
				return nil, err
			}
			defer t.Destroy()
			tensors[pi*3+si] = t
			outputs[pi*3+si] = t
		}
	}
	if err := session.Run([]ort.Value{in}, outputs); err != nil {
		return nil, fmt.Errorf("deteksi wajah: %w", err)
	}

	var faces []Face
	inv := float32(1 / scale)
	for si, s := range detStrides {
		cols := detSize / s
		cls, obj := tensors[si].GetData(), tensors[3+si].GetData()
		bbox, kps := tensors[6+si].GetData(), tensors[9+si].GetData()
		sf := float32(s)
		for idx := range cls {
			score := float32(math.Sqrt(float64(clamp01(cls[idx]) * clamp01(obj[idx]))))
			if score < minScore {
				continue
			}
			r, c := float32(idx/cols), float32(idx%cols)
			bb := bbox[idx*4 : idx*4+4]
			cx, cy := (c+bb[0])*sf, (r+bb[1])*sf
			bw := float32(math.Exp(float64(bb[2]))) * sf
			bh := float32(math.Exp(float64(bb[3]))) * sf
			f := Face{Score: score, Box: [4]float32{(cx - bw/2) * inv, (cy - bh/2) * inv, bw * inv, bh * inv}}
			k := kps[idx*10 : idx*10+10]
			for n := 0; n < 5; n++ {
				f.Landmarks[n] = [2]float32{(k[2*n] + c) * sf * inv, (k[2*n+1] + r) * sf * inv}
			}
			faces = append(faces, f)
		}
	}
	faces = nms(faces, 0.3)
	sort.SliceStable(faces, func(i, j int) bool { return faces[i].area() > faces[j].area() })
	return faces, nil
}

func clamp01(v float32) float32 { return min(max(v, 0), 1) }

func nms(faces []Face, iouThreshold float32) []Face {
	sort.Slice(faces, func(i, j int) bool { return faces[i].Score > faces[j].Score })
	var keep []Face
	for _, f := range faces {
		ok := true
		for _, k := range keep {
			if iou(f.Box, k.Box) > iouThreshold {
				ok = false
				break
			}
		}
		if ok {
			keep = append(keep, f)
		}
	}
	return keep
}

func iou(a, b [4]float32) float32 {
	x1, y1 := max(a[0], b[0]), max(a[1], b[1])
	x2, y2 := min(a[0]+a[2], b[0]+b[2]), min(a[1]+a[3], b[1]+b[3])
	inter := max(0, x2-x1) * max(0, y2-y1)
	union := a[2]*a[3] + b[2]*b[3] - inter
	if union <= 0 {
		return 0
	}
	return inter / union
}
