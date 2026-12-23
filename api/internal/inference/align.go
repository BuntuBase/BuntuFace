package inference

import (
	"image"
	"math"
)

// arcfaceTemplate adalah posisi 5 titik wajah (mata kiri, mata kanan, hidung,
// sudut mulut kiri, sudut mulut kanan) pada wajah 112x112 standar ArcFace,
// sama dengan wajah di data training.
var arcfaceTemplate = [5][2]float64{
	{38.2946, 51.6963},
	{73.5318, 51.5014},
	{56.0252, 71.7366},
	{41.5493, 92.3655},
	{70.7299, 92.2041},
}

// similarity menghitung transformasi skala+rotasi+geser (tanpa cermin) yang
// memetakan src ke dst dengan kuadrat terkecil: x' = a*x - b*y + tx, y' = b*x + a*y + ty.
func similarity(src [5][2]float32, dst [5][2]float64) (a, b, tx, ty float64) {
	var msx, msy, mdx, mdy float64
	for i := 0; i < 5; i++ {
		msx += float64(src[i][0])
		msy += float64(src[i][1])
		mdx += dst[i][0]
		mdy += dst[i][1]
	}
	msx, msy, mdx, mdy = msx/5, msy/5, mdx/5, mdy/5
	var num1, num2, den float64
	for i := 0; i < 5; i++ {
		sx, sy := float64(src[i][0])-msx, float64(src[i][1])-msy
		dx, dy := dst[i][0]-mdx, dst[i][1]-mdy
		num1 += sx*dx + sy*dy
		num2 += sx*dy - sy*dx
		den += sx*sx + sy*sy
	}
	if den == 0 {
		return 1, 0, 0, 0
	}
	a, b = num1/den, num2/den
	tx = mdx - (a*msx - b*msy)
	ty = mdy - (b*msx + a*msy)
	return a, b, tx, ty
}

// alignFace memotong dan meluruskan wajah ke 112x112 sesuai template ArcFace
// (interpolasi bilinear, area di luar gambar hitam, seperti cv2.warpAffine).
func alignFace(img *image.RGBA, landmarks [5][2]float32) *image.RGBA {
	a, b, tx, ty := similarity(landmarks, arcfaceTemplate)
	det := a*a + b*b
	// Invers: x = ( a*(u-tx) + b*(v-ty)) / det, y = (-b*(u-tx) + a*(v-ty)) / det
	out := image.NewRGBA(image.Rect(0, 0, InputSize, InputSize))
	bounds := img.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	px := func(x, y int) (r, g, bl float64) {
		if x < 0 || y < 0 || x >= w || y >= h {
			return 0, 0, 0
		}
		i := y*img.Stride + x*4
		return float64(img.Pix[i]), float64(img.Pix[i+1]), float64(img.Pix[i+2])
	}
	for v := 0; v < InputSize; v++ {
		for u := 0; u < InputSize; u++ {
			du, dv := float64(u)-tx, float64(v)-ty
			sx := (a*du + b*dv) / det
			sy := (-b*du + a*dv) / det
			x0, y0 := int(math.Floor(sx)), int(math.Floor(sy))
			fx, fy := sx-float64(x0), sy-float64(y0)
			r00, g00, b00 := px(x0, y0)
			r10, g10, b10 := px(x0+1, y0)
			r01, g01, b01 := px(x0, y0+1)
			r11, g11, b11 := px(x0+1, y0+1)
			w00, w10, w01, w11 := (1-fx)*(1-fy), fx*(1-fy), (1-fx)*fy, fx*fy
			i := v*out.Stride + u*4
			out.Pix[i] = clampByte(r00*w00 + r10*w10 + r01*w01 + r11*w11)
			out.Pix[i+1] = clampByte(g00*w00 + g10*w10 + g01*w01 + g11*w11)
			out.Pix[i+2] = clampByte(b00*w00 + b10*w10 + b01*w01 + b11*w11)
			out.Pix[i+3] = 255
		}
	}
	return out
}

func clampByte(v float64) uint8 {
	v = math.Round(v)
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return uint8(v)
}
