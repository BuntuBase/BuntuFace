package inference

import (
	"context"
	"math"
)

// Options mengatur langkah sebelum gambar masuk model.
type Options struct {
	// Detect mencari wajah lalu meluruskannya ke posisi standar sebelum masuk model.
	Detect bool
	// MinScore adalah skor minimal detektor agar sebuah kotak dianggap wajah.
	MinScore float32
	// Flip merata-ratakan embedding gambar asli dan gambar yang dicerminkan.
	Flip bool
}

// Result adalah hasil pemrosesan satu gambar.
type Result struct {
	Embedding []float32
	// Face adalah wajah yang dipakai (terbesar), nil kalau deteksi mati atau dilewati.
	Face *Face
	// FacesFound adalah jumlah wajah yang terdeteksi di gambar.
	FacesFound int
	// Aligned bernilai true kalau wajah diluruskan dari hasil deteksi.
	Aligned bool
}

// EmbedImage memproses satu gambar mentah: decode, putar sesuai EXIF, deteksi dan
// luruskan wajah (kalau Detect), lalu hitung embedding (rata-rata dengan versi
// cermin kalau Flip).
//
// Kalau Detect aktif dan tidak ada wajah, gambar yang tepat 112x112 dianggap sudah
// dipotong dan diluruskan klien; gambar lain ditolak dengan ErrNoFace.
func (e *Engine) EmbedImage(ctx context.Context, data []byte, opt Options) (*Result, error) {
	img, err := decodeImage(data)
	if err != nil {
		return nil, err
	}
	release, err := e.acquire(ctx)
	if err != nil {
		return nil, err
	}
	defer release()

	res := &Result{}
	face := img
	if opt.Detect {
		faces, err := detectFaces(e.detector, img, opt.MinScore)
		if err != nil {
			return nil, err
		}
		res.FacesFound = len(faces)
		switch {
		case len(faces) > 0:
			f := faces[0]
			res.Face, res.Aligned = &f, true
			face = alignFace(img, f.Landmarks)
		case img.Bounds().Dx() == InputSize && img.Bounds().Dy() == InputSize:
			// Sudah berupa wajah 112x112 hasil potongan klien.
		default:
			return nil, ErrNoFace
		}
	}
	face = resizeFace(face)

	vec, err := e.run(toTensor(face, false))
	if err != nil {
		return nil, err
	}
	if opt.Flip {
		mirror, err := e.run(toTensor(face, true))
		if err != nil {
			return nil, err
		}
		for i := range vec {
			vec[i] += mirror[i]
		}
		Normalize(vec)
	}
	res.Embedding = vec
	return res, nil
}

// Normalize membuat panjang vektor menjadi 1.
func Normalize(v []float32) {
	var s float64
	for _, x := range v {
		s += float64(x) * float64(x)
	}
	if s == 0 {
		return
	}
	n := float32(math.Sqrt(s))
	for i := range v {
		v[i] /= n
	}
}

// Mean menghitung rata-rata beberapa embedding lalu menormalkannya.
func Mean(vecs [][]float32) []float32 {
	if len(vecs) == 0 {
		return nil
	}
	out := make([]float32, len(vecs[0]))
	for _, v := range vecs {
		for i := range out {
			out[i] += v[i]
		}
	}
	Normalize(out)
	return out
}
