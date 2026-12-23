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

var ErrBadImage = errors.New("gambar tidak bisa dibaca (format yang didukung: JPEG, PNG, WebP)")

// maxPixels menolak gambar raksasa sebelum di-decode penuh.
const maxPixels = 4096 * 4096

// Preprocess mengubah gambar wajah (sudah dipotong dan diluruskan) menjadi
// tensor CHW RGB 112x112 dengan normalisasi (x - 127.5) / 128, sama seperti training.
func Preprocess(data []byte) ([]float32, error) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, ErrBadImage
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width*cfg.Height > maxPixels {
		return nil, fmt.Errorf("ukuran gambar %dx%d di luar batas", cfg.Width, cfg.Height)
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, ErrBadImage
	}

	dst := image.NewRGBA(image.Rect(0, 0, InputSize, InputSize))
	b := img.Bounds()
	if b.Dx() == InputSize && b.Dy() == InputSize {
		draw.Draw(dst, dst.Bounds(), img, b.Min, draw.Src)
	} else {
		draw.CatmullRom.Scale(dst, dst.Bounds(), img, b, draw.Src, nil)
	}

	const plane = InputSize * InputSize
	out := make([]float32, channels*plane)
	for y := 0; y < InputSize; y++ {
		for x := 0; x < InputSize; x++ {
			i := y*dst.Stride + x*4
			p := y*InputSize + x
			out[p] = (float32(dst.Pix[i]) - 127.5) / 128
			out[plane+p] = (float32(dst.Pix[i+1]) - 127.5) / 128
			out[2*plane+p] = (float32(dst.Pix[i+2]) - 127.5) / 128
		}
	}
	return out, nil
}
