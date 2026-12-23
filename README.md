# BuntuFace

Face recognition ringan untuk absensi. Target: berjalan di perangkat dengan RAM 100 MB dan 1 vCPU. Ditulis dalam Rust ([Burn](https://github.com/tracel-ai/burn) 0.22.1), model dilatih dari nol.

Saat ini baru ada **training model pengenalan**: MobileFaceNet (sekitar 1 juta parameter) dengan loss ArcFace. Deteksi wajah, inference int8, dan aplikasi absensi belum ada.

## Status pengujian

| Jalur | Status |
|---|---|
| CPU, backend `flex` | Training, resume, dan evaluasi jalan |
| GPU, backend CUDA (`--features cuda`) | Build berhasil, **belum dijalankan di GPU** |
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

Pilih accelerator **GPU T4** dan nyalakan Internet.

```python
!curl -sSf https://sh.rustup.rs | sh -s -- -y --profile minimal
import os
os.environ["PATH"] = "/root/.cargo/bin:" + os.environ["PATH"]
os.environ["CARGO_TARGET_DIR"] = "/kaggle/temp/target"
!git clone -b claude/project-thread-vqe0vt https://github.com/BuntuBase/BuntuFace.git /kaggle/temp/BuntuFace
!cd /kaggle/temp/BuntuFace && cargo build --locked --release --no-default-features --features cuda -p buntuface-train
```

```python
from huggingface_hub import hf_hub_download
data = hf_hub_download("BooBooWu/Vec2Face", "HSFaces/hsface10k.lmdb", repo_type="dataset", local_dir="/kaggle/temp")
BIN = "/kaggle/temp/target/release/buntuface-train"
!{BIN} inspect {data}
!{BIN} bench --batch 256
!{BIN} train --data {data} --out /kaggle/working/run1
```

Kalau sesi terputus, simpan `/kaggle/working/run1`, lalu jalankan perintah yang sama dengan `--resume`.

`llvm-sys` sengaja dikunci di 231.0.5 lewat `Cargo.lock`: versi 231.0.6 membuat backend CUDA gagal build. Jangan hilangkan `--locked`.

Akurasi uji yang dicetak tiap epoch dihitung dari 200 identitas sintetis yang tidak dilatih. Angka itu berguna untuk memantau training, **bukan** ukuran akurasi pada wajah asli.
