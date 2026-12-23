// Command evalpairs mengukur akurasi pencocokan pada kumpulan foto berlabel,
// memakai jalur pemrosesan yang sama dengan API (deteksi, pelurusan, cermin).
//
//	go run ./cmd/evalpairs -dir foto/ -pairs pairs.csv
//
// pairs.csv berisi kolom file_x,file_y,Decision (Yes = orang sama, No = beda).
// Pasangan "Yes" dipakai untuk mengelompokkan foto per orang, lalu semua kombinasi
// foto dinilai.
package main

import (
	"context"
	"encoding/csv"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/BuntuBase/BuntuFace/api/internal/inference"
)

type variant struct {
	name string
	opt  inference.Options
}

func main() {
	dir := flag.String("dir", "", "folder foto")
	pairsPath := flag.String("pairs", "", "CSV file_x,file_y,Decision")
	model := flag.String("model", "../models/buntuface.onnx", "model pengenal wajah")
	detector := flag.String("detector", "../models/face_detection_yunet_2023mar.onnx", "model detektor wajah")
	lib := flag.String("ort", "/usr/local/lib/libonnxruntime.so", "libonnxruntime")
	flag.Parse()
	if *dir == "" || *pairsPath == "" {
		flag.Usage()
		os.Exit(2)
	}

	ids, err := identities(*pairsPath)
	if err != nil {
		fail(err)
	}
	engine, err := inference.New(*lib, *model, *detector, 4, 1)
	if err != nil {
		fail(err)
	}
	defer engine.Close()

	files := make([]string, 0, len(ids))
	for f := range ids {
		files = append(files, f)
	}
	sort.Strings(files)
	fmt.Printf("%d foto, %d orang\n\n", len(files), countDistinct(ids))

	variants := []variant{
		{"tanpa deteksi (resize)", inference.Options{}},
		{"deteksi + pelurusan", inference.Options{Detect: true, MinScore: 0.6}},
		{"deteksi + pelurusan + cermin", inference.Options{Detect: true, MinScore: 0.6, Flip: true}},
	}
	var lastEmb map[string][]float32
	for _, v := range variants {
		emb := map[string][]float32{}
		var skipped []string
		for _, f := range files {
			data, err := os.ReadFile(filepath.Join(*dir, f))
			if err != nil {
				fail(err)
			}
			res, err := engine.EmbedImage(context.Background(), data, v.opt)
			if err != nil {
				skipped = append(skipped, f)
				continue
			}
			emb[f] = res.Embedding
		}
		same, diff := scores(files, ids, emb)
		report(v.name, same, diff, skipped)
		lastEmb = emb
	}
	enrollment(files, ids, lastEmb)
}

func scores(files []string, ids map[string]int, emb map[string][]float32) (same, diff []float64) {
	for i := 0; i < len(files); i++ {
		for j := i + 1; j < len(files); j++ {
			a, okA := emb[files[i]]
			b, okB := emb[files[j]]
			if !okA || !okB {
				continue
			}
			s := float64(inference.Similarity(a, b))
			if ids[files[i]] == ids[files[j]] {
				same = append(same, s)
			} else {
				diff = append(diff, s)
			}
		}
	}
	return same, diff
}

func report(name string, same, diff []float64, skipped []string) {
	ms, ss := meanStd(same)
	md, sd := meanStd(diff)
	var wins float64
	for _, s := range same {
		for _, d := range diff {
			if s > d {
				wins++
			} else if s == d {
				wins += 0.5
			}
		}
	}
	auc := wins / float64(len(same)*len(diff))
	fmt.Printf("== %s\n", name)
	if len(skipped) > 0 {
		fmt.Printf("   wajah tidak ditemukan: %s\n", strings.Join(skipped, ", "))
	}
	fmt.Printf("   pasangan sama %d, beda %d\n", len(same), len(diff))
	fmt.Printf("   skor orang sama  %.3f ± %.3f (min %.3f)\n", ms, ss, minOf(same))
	fmt.Printf("   skor orang beda  %.3f ± %.3f (maks %.3f)\n", md, sd, maxOf(diff))
	fmt.Printf("   AUC %.3f\n", auc)
	fmt.Printf("   ambang  salah tolak (FRR)  salah terima (FAR)\n")
	for _, t := range []float64{0.3, 0.35, 0.4, 0.45, 0.5, 0.6} {
		fmt.Printf("   %.2f    %5.1f%%             %5.2f%%\n", t, pct(same, func(s float64) bool { return s < t }), pct(diff, func(s float64) bool { return s >= t }))
	}
	fmt.Println()
}

// enrollment membandingkan pendaftaran 1 foto dengan rata-rata 3 foto: setiap foto
// orang yang punya minimal 4 foto dicocokkan dengan foto lain orang itu.
func enrollment(files []string, ids map[string]int, emb map[string][]float32) {
	byID := map[int][]string{}
	for _, f := range files {
		if _, ok := emb[f]; ok {
			byID[ids[f]] = append(byID[ids[f]], f)
		}
	}
	var one, three, impOne, impThree []float64
	for id, fs := range byID {
		if len(fs) < 4 {
			continue
		}
		for i, probe := range fs {
			var others [][]float32
			for j, f := range fs {
				if j != i {
					others = append(others, emb[f])
				}
			}
			gal1 := others[0]
			gal3 := inference.Mean(others[:3])
			one = append(one, float64(inference.Similarity(emb[probe], gal1)))
			three = append(three, float64(inference.Similarity(emb[probe], gal3)))
			for oid, ofs := range byID {
				if oid == id {
					continue
				}
				for _, f := range ofs {
					impOne = append(impOne, float64(inference.Similarity(emb[f], gal1)))
					impThree = append(impThree, float64(inference.Similarity(emb[f], gal3)))
				}
			}
		}
	}
	if len(one) == 0 {
		return
	}
	m1, s1 := meanStd(one)
	m3, s3 := meanStd(three)
	i1, _ := meanStd(impOne)
	i3, _ := meanStd(impThree)
	fmt.Printf("== pendaftaran (deteksi + pelurusan + cermin), %d foto uji dari orang yang punya minimal 4 foto\n", len(one))
	fmt.Printf("   1 foto terdaftar : orang sama %.3f ± %.3f (min %.3f), orang lain %.3f\n", m1, s1, minOf(one), i1)
	fmt.Printf("   3 foto terdaftar : orang sama %.3f ± %.3f (min %.3f), orang lain %.3f\n", m3, s3, minOf(three), i3)
}

// identities mengelompokkan foto per orang dari pasangan "Yes" (union-find).
func identities(path string) (map[string]int, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	rows, err := csv.NewReader(f).ReadAll()
	if err != nil {
		return nil, err
	}
	parent := map[string]string{}
	var find func(string) string
	find = func(x string) string {
		if parent[x] != x {
			parent[x] = find(parent[x])
		}
		return parent[x]
	}
	add := func(x string) {
		if _, ok := parent[x]; !ok {
			parent[x] = x
		}
	}
	for i, r := range rows {
		if i == 0 || len(r) < 3 {
			continue
		}
		add(r[0])
		add(r[1])
		if strings.EqualFold(strings.TrimSpace(r[2]), "yes") {
			parent[find(r[0])] = find(r[1])
		}
	}
	ids := map[string]int{}
	roots := map[string]int{}
	for x := range parent {
		root := find(x)
		if _, ok := roots[root]; !ok {
			roots[root] = len(roots)
		}
		ids[x] = roots[root]
	}
	return ids, nil
}

func countDistinct(m map[string]int) int {
	s := map[int]bool{}
	for _, v := range m {
		s[v] = true
	}
	return len(s)
}

func meanStd(v []float64) (float64, float64) {
	if len(v) == 0 {
		return 0, 0
	}
	var m float64
	for _, x := range v {
		m += x
	}
	m /= float64(len(v))
	var s float64
	for _, x := range v {
		s += (x - m) * (x - m)
	}
	return m, math.Sqrt(s / float64(len(v)))
}

func minOf(v []float64) float64 {
	m := math.Inf(1)
	for _, x := range v {
		m = math.Min(m, x)
	}
	return m
}

func maxOf(v []float64) float64 {
	m := math.Inf(-1)
	for _, x := range v {
		m = math.Max(m, x)
	}
	return m
}

func pct(v []float64, pred func(float64) bool) float64 {
	if len(v) == 0 {
		return 0
	}
	n := 0
	for _, x := range v {
		if pred(x) {
			n++
		}
	}
	return 100 * float64(n) / float64(len(v))
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
