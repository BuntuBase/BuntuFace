package inference

import (
	"image"
	"math"
	"testing"
)

func TestSimilarityRecoversTransform(t *testing.T) {
	// Titik template diputar 30 derajat, diskala 2,5x, lalu digeser.
	theta, scale := math.Pi/6, 2.5
	var src [5][2]float32
	for i, p := range arcfaceTemplate {
		x := scale*(math.Cos(theta)*p[0]-math.Sin(theta)*p[1]) + 300
		y := scale*(math.Sin(theta)*p[0]+math.Cos(theta)*p[1]) + 120
		src[i] = [2]float32{float32(x), float32(y)}
	}
	a, b, tx, ty := similarity(src, arcfaceTemplate)
	for i, p := range src {
		x := a*float64(p[0]) - b*float64(p[1]) + tx
		y := b*float64(p[0]) + a*float64(p[1]) + ty
		if math.Abs(x-arcfaceTemplate[i][0]) > 1e-3 || math.Abs(y-arcfaceTemplate[i][1]) > 1e-3 {
			t.Fatalf("titik %d dipetakan ke (%.3f, %.3f), ingin %v", i, x, y, arcfaceTemplate[i])
		}
	}
}

func TestAlignFaceIdentity(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, InputSize, InputSize))
	for i := range img.Pix {
		img.Pix[i] = uint8(i * 7)
	}
	var lm [5][2]float32
	for i, p := range arcfaceTemplate {
		lm[i] = [2]float32{float32(p[0]), float32(p[1])}
	}
	out := alignFace(img, lm)
	for i := 0; i < len(out.Pix); i += 4 {
		for c := 0; c < 3; c++ {
			if d := int(out.Pix[i+c]) - int(img.Pix[i+c]); d < -1 || d > 1 {
				t.Fatalf("piksel %d berubah: %d vs %d", i/4, out.Pix[i+c], img.Pix[i+c])
			}
		}
	}
}

func TestApplyOrientationRotates(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 3, 2))
	img.Pix[0] = 200                // piksel kiri atas
	out := applyOrientation(img, 6) // putar 90 derajat searah jarum jam
	if out.Bounds().Dx() != 2 || out.Bounds().Dy() != 3 {
		t.Fatalf("ukuran %v", out.Bounds())
	}
	// Kiri atas pindah ke kanan atas.
	if out.Pix[(0*out.Stride)+1*4] != 200 {
		t.Fatal("rotasi salah")
	}
}

func TestNMSKeepsBest(t *testing.T) {
	faces := []Face{
		{Box: [4]float32{0, 0, 100, 100}, Score: 0.8},
		{Box: [4]float32{5, 5, 100, 100}, Score: 0.9},
		{Box: [4]float32{300, 300, 50, 50}, Score: 0.7},
	}
	got := nms(faces, 0.3)
	if len(got) != 2 || got[0].Score != 0.9 {
		t.Fatalf("hasil NMS %+v", got)
	}
}

func TestExifOrientationMissing(t *testing.T) {
	if exifOrientation([]byte("bukan jpeg")) != 1 {
		t.Fatal("tanpa EXIF harus 1")
	}
}
