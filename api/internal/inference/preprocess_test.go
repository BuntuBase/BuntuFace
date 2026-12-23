package inference

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"
)

func encodePNG(t *testing.T, w, h int, c color.RGBA) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestPreprocessNormalizesCHW(t *testing.T) {
	out, err := Preprocess(encodePNG(t, 112, 112, color.RGBA{255, 0, 128, 255}))
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 3*112*112 {
		t.Fatalf("panjang %d", len(out))
	}
	plane := 112 * 112
	want := []float32{(255 - 127.5) / 128, (0 - 127.5) / 128, (128 - 127.5) / 128}
	for c := 0; c < 3; c++ {
		if got := out[c*plane+500]; got != want[c] {
			t.Fatalf("channel %d: %v, ingin %v", c, got, want[c])
		}
	}
}

func TestPreprocessResizes(t *testing.T) {
	out, err := Preprocess(encodePNG(t, 300, 200, color.RGBA{10, 20, 30, 255}))
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 3*112*112 {
		t.Fatalf("panjang %d", len(out))
	}
}

func TestPreprocessRejectsGarbage(t *testing.T) {
	if _, err := Preprocess([]byte("bukan gambar")); err == nil {
		t.Fatal("seharusnya error")
	}
}
