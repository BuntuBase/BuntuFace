# BuntuFace

Face recognition ringan untuk absensi. Target: berjalan di perangkat dengan RAM 100 MB dan 1 vCPU. Ditulis dalam Rust ([Burn](https://github.com/tracel-ai/burn) 0.22.1), model dilatih dari nol.

Saat ini baru ada **training model pengenalan**: MobileFaceNet (sekitar 1 juta parameter) dengan loss ArcFace. Deteksi wajah, inference int8, dan aplikasi absensi belum ada.

## Status pengujian

| Jalur | Status |
|---|---|
| CPU, backend `flex` | Training, resume, dan evaluasi jalan dengan data buatan |
| CPU, backend LibTorch | Training jalan dengan data buatan |
| GPU, backend LibTorch | **Belum dicoba** |
| GPU, backend CUDA murni Rust (`--features cuda`) | Gagal build dengan LLVM 18; butuh LLVM yang lebih baru, belum dicoba |
| Membaca file HSFace10K asli (468.603 foto, 1,7 GB) | Terbaca; 1 epoch pendek dengan 10 identitas jalan di CPU |

## Lisensi data

[HSFace10K](https://huggingface.co/datasets/BooBooWu/Vec2Face) berlisensi MIT, tetapi generatornya dilatih dari WebFace4M. **Konsultasikan dengan ahli hukum sebelum model hasil training dipakai secara komersial.**

## Coba di komputer sendiri (CPU)

```sh
cargo test --release
cargo run --release -p buntuface-train -- train --data faces/ --holdout 4 --batch 32
```

`faces/` berisi satu folder per orang, berisi foto wajah yang sudah dipotong (idealnya 112x112).

## Training di GPU gratis (Kaggle)

Belum dicoba di Kaggle. Pilih accelerator **GPU T4** dan nyalakan Internet, lalu jalankan di notebook:

```sh
%%bash
curl -sSf https://sh.rustup.rs | sh -s -- -y --profile minimal
pip install -q torch==2.9.0 huggingface_hub
```

```python
import os, glob, site
libs = [p for s in site.getsitepackages() for p in glob.glob(s + "/torch/lib") + glob.glob(s + "/nvidia/*/lib")]
os.environ["LD_LIBRARY_PATH"] = ":".join(libs)
os.environ["LIBTORCH_USE_PYTORCH"] = "1"
os.environ["PATH"] += ":/root/.cargo/bin"
```

```sh
%%bash
git clone -b claude/project-thread-vqe0vt https://github.com/BuntuBase/BuntuFace.git
cd BuntuFace
cargo build --release --no-default-features --features libtorch -p buntuface-train
python -c "from huggingface_hub import hf_hub_download as d; d('BooBooWu/Vec2Face', 'HSFaces/hsface10k.lmdb', repo_type='dataset', local_dir='/kaggle/temp')"

BIN=target/release/buntuface-train
$BIN inspect /kaggle/temp/HSFaces/hsface10k.lmdb   # pastikan gambar dan label terbaca
$BIN bench                                          # ukur kecepatan GPU
$BIN train --data /kaggle/temp/HSFaces/hsface10k.lmdb --out /kaggle/working/run1
```

Repo privat perlu token untuk `git clone`. Kalau sesi terputus, simpan `/kaggle/working/run1`, lalu jalankan perintah yang sama dengan `--resume`.

Akurasi uji yang dicetak tiap epoch dihitung dari 200 identitas sintetis yang tidak dilatih. Angka itu berguna untuk memantau training, **bukan** ukuran akurasi pada wajah asli.

## Catatan

Burn menandai backend LibTorch sebagai *deprecated*. Versi Burn dikunci di 0.22.1 supaya tetap tersedia.
