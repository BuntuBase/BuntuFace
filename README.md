# BuntuFace

Face recognition ringan untuk absensi. Target: berjalan di perangkat dengan RAM 100 MB dan 1 vCPU.

- **Training** (folder `training/`): Python dan PyTorch, dijalankan di GPU. Model dilatih dari nol.
- **Aplikasi di perangkat**: Rust, menjalankan model hasil ekspor ONNX. **Belum dibuat.**

Model: MobileFaceNet (sekitar 1 juta parameter) dengan loss ArcFace. Deteksi wajah belum ada.

## Status pengujian

| Hal | Status |
|---|---|
| Training, resume, dan ekspor ONNX di CPU dengan HSFace10K asli | Jalan (subset 10 identitas) |
| Output ONNX dibanding PyTorch | Sama (selisih sekitar 1e-7) |
| Model ONNX dimuat dengan `tract` (Rust) | Jalan |
| Training di GPU | **Belum dicoba** |
| Akurasi pada wajah asli | **Belum diukur** |

## Lisensi data

[HSFace10K](https://huggingface.co/datasets/BooBooWu/Vec2Face) (468.603 foto, 1,7 GB) berlisensi MIT, tetapi generatornya dilatih dari WebFace4M. **Konsultasikan dengan ahli hukum sebelum model hasil training dipakai secara komersial.**

## Training di Kaggle

Pilih accelerator **GPU T4**, nyalakan Internet, mulai dari sesi baru.

```python
!git clone -b claude/project-thread-vqe0vt https://github.com/BuntuBase/BuntuFace.git /kaggle/temp/BuntuFace
!pip install -q lmdb msgpack onnx onnxscript onnxruntime
from huggingface_hub import hf_hub_download
hf_hub_download("BooBooWu/Vec2Face", "HSFaces/hsface10k.lmdb", repo_type="dataset", local_dir="/kaggle/temp")
```

```python
%cd /kaggle/temp/BuntuFace/training
!python train.py bench --data /kaggle/temp/HSFaces/hsface10k.lmdb
!python train.py train --data /kaggle/temp/HSFaces/hsface10k.lmdb --out /kaggle/working/run1
!python train.py export --checkpoint /kaggle/working/run1/last.pt --onnx /kaggle/working/buntuface.onnx
```

Checkpoint disimpan tiap epoch. Kalau sesi terputus, simpan `/kaggle/working/run1`, lalu jalankan `train` dengan `--resume`.

Akurasi uji yang dicetak tiap epoch dihitung dari 200 identitas sintetis yang tidak dilatih. Angka itu berguna untuk memantau training, **bukan** ukuran akurasi pada wajah asli.

## Format model

Input `image` berukuran `[1, 3, 112, 112]`, wajah yang sudah dipotong dan diluruskan, urutan RGB, dinormalisasi `(x - 127.5) / 128`. Output `embedding` berisi 128 angka yang sudah dinormalisasi L2; kemiripan dua wajah adalah dot product keduanya.

## Test

```sh
cd training && pip install -r requirements.txt pytest && pytest
```
