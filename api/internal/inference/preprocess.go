package inference

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

var (
	ErrBadImage = errors.New("gambar tidak bisa dibaca (format yang didukung: JPEG, PNG, WebP)")
	ErrNoFace   = errors.New("wajah tidak ditemukan di gambar")
)

// maxPixels menolak gambar raksasa sebelum di-decode penuh.
const maxPixels = 4096 * 4096

// decodeImage membaca gambar dan memutarnya sesuai tag EXIF (foto kamera HP).
func decodeImage(data []byte) (*image.RGBA, error) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, ErrBadImage
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width*cfg.Height > maxPixels {
		return nil, fmt.Errorf("ukuran gambar %dx%d di luar batas (maks %d piksel)", cfg.Width, cfg.Height, maxPixels)
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, ErrBadImage
	}
	return applyOrientation(img, exifOrientation(data)), nil
}

func resizeFace(img *image.RGBA) *image.RGBA {
	b := img.Bounds()
	if b.Dx() == InputSize && b.Dy() == InputSize {
		return img
	}
	dst := image.NewRGBA(image.Rect(0, 0, InputSize, InputSize))
	draw.CatmullRom.Scale(dst, dst.Bounds(), img, b, draw.Src, nil)
	return dst
}

// toTensor mengubah wajah 112x112 menjadi tensor CHW RGB dengan normalisasi
// (x - 127.5) / 128, sama seperti training. flip mencerminkan gambar ke samping.
func toTensor(face *image.RGBA, flip bool) []float32 {
	const plane = InputSize * InputSize
	out := make([]float32, channels*plane)
	for y := 0; y < InputSize; y++ {
		for x := 0; x < InputSize; x++ {
			sx := x
			if flip {
				sx = InputSize - 1 - x
			}
			i := y*face.Stride + sx*4
			p := y*InputSize + x
			out[p] = (float32(face.Pix[i]) - 127.5) / 128
			out[plane+p] = (float32(face.Pix[i+1]) - 127.5) / 128
			out[2*plane+p] = (float32(face.Pix[i+2]) - 127.5) / 128
		}
	}
	return out
}

// Preprocess mengubah gambar wajah yang sudah dipotong menjadi tensor tanpa deteksi wajah.
func Preprocess(data []byte) ([]float32, error) {
	img, err := decodeImage(data)
	if err != nil {
		return nil, err
	}
	return toTensor(resizeFace(img), false), nil
}
