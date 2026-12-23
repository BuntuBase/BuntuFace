# BuntuFace

Face recognition ringan untuk absensi. Target: berjalan di perangkat dengan RAM 100 MB dan 1 vCPU.

- **Training** (folder `training/`): Python dan PyTorch, dijalankan di GPU. Model dilatih dari nol.
- **Aplikasi di perangkat**: Rust, menjalankan model hasil ekspor ONNX. **Belum dibuat.**
- **API dan panel admin** (folder `api/`, `panel/`, `models/`): Go + onnxruntime, panel Vue 3 + shadcn-vue, jalan dengan Docker Compose. Lihat [API dan panel admin](#api-dan-panel-admin).

Model: MobileFaceNet (sekitar 1 juta parameter) dengan loss ArcFace. Deteksi wajah belum ada.

## Status pengujian

| Hal | Status |
|---|---|
| Training, resume, dan ekspor ONNX di CPU dengan HSFace10K asli | Jalan (subset 10 identitas) |
| Output ONNX dibanding PyTorch | Sama (selisih sekitar 1e-7) |
| Model ONNX dimuat dengan `tract` (Rust) | Jalan |
| Training di GPU | **Belum dicoba** |
| Akurasi pada wajah asli | Diukur awal pada 25 foto publik, lihat [Akurasi](#akurasi) |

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

## API dan panel admin

Layanan HTTP untuk menjalankan model dari aplikasi lain (misalnya aplikasi absensi), dengan API key, rate limiter, kuota bulanan, log request, dan panel admin.

```
docker compose
├── panel  nginx: panel admin (Vue 3 + shadcn-vue) dan proxy /v1, /api ke service api   → http://localhost:8080
├── api    Go + onnxruntime 1.31: inferensi, API key, rate limit, kuota, API admin
└── db     PostgreSQL 17: admin, API key, pemakaian kuota, log request
```

### Menjalankan

```sh
cp .env.example .env
# isi minimal: POSTGRES_PASSWORD dan ADMIN_PASSWORD
docker compose up -d --build
```

Buka http://localhost:8080 dan masuk dengan `ADMIN_EMAIL` / `ADMIN_PASSWORD`. Admin pertama hanya dibuat kalau tabel admin masih kosong. Kalau `ADMIN_PASSWORD` dikosongkan, password acak dicetak sekali di log:

```sh
docker compose logs api | grep "admin pertama"
```

Model `models/buntuface.onnx` dan detektor wajah `models/face_detection_yunet_2023mar.onnx` ikut dimasukkan ke image API saat build (sumber dan lisensi di `models/NOTICE.md`). Di `docker-compose.yml` folder `models/` juga di-mount read-only, jadi model bisa diganti dengan menimpa file itu lalu `docker compose restart api` tanpa build ulang. Model harus punya input `[1, 3, 112, 112]` dan output `[1, D]`; server menolak start kalau bentuknya lain.

### Deploy di Dokploy

Pakai `docker-compose.dokploy.yml`. Bedanya dengan `docker-compose.yml`: tidak ada port yang dibuka ke host (domain diatur Traefik milik Dokploy), nama service diberi awalan `buntuface-` supaya tidak bentrok dengan aplikasi lain di `dokploy-network`, model diambil dari image (bukan volume repo), dan `POSTGRES_PASSWORD` wajib diisi.

1. Buat service baru bertipe **Docker Compose**, sumber dari repo GitHub ini, branch `main`.
2. Isi **Compose Path** dengan `./docker-compose.dokploy.yml`.
3. Di tab **Environment**, isi minimal:
   ```
   POSTGRES_PASSWORD=<password database>
   ADMIN_EMAIL=admin@domainmu.com
   ADMIN_PASSWORD=<password admin pertama>
   ```
   `JWT_SECRET` boleh dikosongkan. Pengaturan lain diubah dari panel setelah deploy.
4. Di tab **Domains**, tambah domain dengan service `buntuface-panel` dan container port `80`. Nyalakan HTTPS kalau domain sudah mengarah ke server. Panel dan API (`/v1`) ada di domain yang sama.
5. Klik **Deploy**. Build pertama agak lama karena mengunduh onnxruntime dan dependensi npm.

Data PostgreSQL ada di volume `buntuface-pgdata`, jadi bisa dicadangkan lewat **Volume Backups** Dokploy. IP klien asli dari Traefik diteruskan nginx ke API, sehingga log dan rate limit login memakai IP pengunjung, bukan IP Traefik. Kalau server Dokploy menjalankan beberapa aplikasi, menyalakan **Isolated Deployments** juga aman untuk compose ini.

Untuk mengganti model, commit file baru ke `models/buntuface.onnx` lalu deploy ulang.

### Endpoint publik

Semua endpoint `/v1` butuh API key di header `X-API-Key` (atau `Authorization: Bearer`). Key dibuat di panel dan hanya ditampilkan sekali; server hanya menyimpan hash SHA-256-nya.

| Endpoint | Isi | Kuota |
|---|---|---|
| `POST /v1/embed` | `image` (multipart) atau JSON `{"image": "<base64>"}` → `embedding` 128 angka | 1 unit |
| `POST /v1/compare` | `image_a`, `image_b` (multipart), atau JSON dengan `image_*` / `embedding_*` → `similarity`, `match` | 1 unit |
| `POST /v1/enroll` | 1 sampai 5 foto orang yang sama di field `images` (multipart berulang) atau JSON `{"images": [...]}` → satu `embedding` rata-rata | 1 unit |
| `GET /v1/usage` | Sisa kuota key sendiri | gratis |

```sh
curl -X POST http://localhost:8080/v1/embed -H "X-API-Key: bf_xxx" -F image=@wajah.jpg
curl -X POST http://localhost:8080/v1/compare -H "X-API-Key: bf_xxx" -F image_a=@daftar.jpg -F image_b=@absen.jpg
```

Foto biasa (JPEG/PNG/WebP) bisa langsung dikirim. Sebelum masuk model, API:

1. memutar foto sesuai tag EXIF (foto kamera HP),
2. mencari wajah dengan detektor YuNet dan mengambil wajah terbesar,
3. meluruskan wajah ke posisi 5 titik standar ArcFace 112×112 (posisi mata, hidung, dan mulut sama seperti data training),
4. menghitung embedding foto asli dan versi cerminnya, lalu merata-ratakannya.

Respons `/v1/embed` dan `/v1/compare` menyertakan `face` (`detected`, `faces_found`, `box`, `score`). Foto tanpa wajah ditolak dengan `422 no_face`. Foto 112×112 yang tidak terdeteksi wajahnya dianggap sudah dipotong klien. Langkah 2 sampai 4 bisa dimatikan di panel.

Untuk absensi, daftarkan tiap orang dengan `/v1/enroll` memakai 3 sampai 5 foto, simpan `embedding` hasilnya, lalu saat absen kirim `embedding_a` (tersimpan) dan `image_b` (foto baru) ke `/v1/compare`. Kalau ada foto pendaftaran yang tidak mirip dengan foto lain, pendaftaran ditolak dengan `422 inconsistent_photos` supaya embedding tidak tercampur orang lain.

Error selalu berbentuk `{"error": {"code": "...", "message": "..."}}`: `401 missing_api_key/invalid_api_key`, `403 key_disabled/key_expired`, `422 bad_image`, `422 no_face`, `422 inconsistent_photos`, `429 rate_limited` (dengan `Retry-After`), `429 quota_exceeded`. Contoh lengkap ada di menu **Dokumentasi API** di panel.

### Rate limit dan kuota

- **Rate limit** per key, token bucket: N request per menit dengan burst N. Header `X-RateLimit-Limit` dan `X-RateLimit-Remaining`. Disimpan di memori proses API, jadi kalau API dijalankan lebih dari satu replika, batas efektifnya dikali jumlah replika.
- **Kuota** per key per bulan kalender (zona waktu dari pengaturan panel), disimpan di PostgreSQL dan dipotong secara atomik. Hanya request yang berhasil yang dihitung; request yang gagal dikembalikan kuotanya. Header `X-Quota-Limit` dan `X-Quota-Remaining`.
- Nilai 0 berarti tanpa batas. Nilai awal untuk key baru diatur di panel.
- Percobaan login admin dibatasi per IP (bawaan 10 per menit, bisa diubah di panel).

### Panel admin

Hanya untuk admin (tidak ada akun pengguna biasa). Isinya:

- **Dashboard**: total request, tingkat berhasil, latensi rata-rata dan p95, grafik request per hari, key paling aktif dengan pemakaian kuota, statistik per endpoint.
- **API Keys**: buat, ubah rate limit/kuota/masa berlaku, nonaktifkan, rotasi, reset pemakaian bulan ini, hapus.
- **Log Request**: semua panggilan `/v1` termasuk yang ditolak, dengan filter key, endpoint, dan status. Log yang lebih tua dari masa simpan (bawaan 90 hari) dihapus otomatis.
- **Pengaturan**: konfigurasi API (lihat di bawah), ganti password, tambah/hapus admin lain, info model dan server.

Semua komponen shadcn-vue (style new-york-v4, 68 komponen) ada di `panel/src/components/ui`. Komponen disalin dari [repo shadcn-vue](https://github.com/unovue/shadcn-vue) (commit `834601f`), dengan import `@/registry/new-york-v4/ui` diganti ke `@/components/ui` dan satu perbaikan tipe di `sonner/Sonner.vue`. Komponen baru bisa ditambah dengan `npx shadcn-vue@latest add <nama>` dari folder `panel/`.

### Konfigurasi

Hampir semua pengaturan diubah dari panel, di **Pengaturan > Konfigurasi**. Perubahan disimpan di database dan langsung berlaku tanpa restart:

| Pengaturan | Bawaan | Catatan |
|---|---|---|
| Ambang kecocokan | `0.4` | Batas `match` di `/v1/compare` dan batas foto tidak konsisten di `/v1/enroll`. Lihat bagian [Akurasi](#akurasi) |
| Deteksi dan luruskan wajah | aktif | Matikan hanya kalau klien sudah mengirim wajah 112×112 yang diluruskan |
| Keyakinan deteksi minimal | `0.6` | Skor minimal detektor agar area dianggap wajah |
| Rata-rata dengan foto cermin | aktif | Skor lebih stabil, inferensi dua kali |
| Rate limit dan kuota awal | `60`/menit, `10000`/bulan | Hanya untuk key yang baru dibuat |
| Ukuran gambar maksimal | `5` MB | Per gambar, maksimal 20 MB |
| Batas percobaan login | `10`/menit | Per IP |
| Origin CORS | kosong | Origin yang boleh memanggil `/v1` dari browser |
| Inferensi bersamaan, thread per inferensi | `2`, `1` | Mengubah thread memuat ulang model tanpa memutus request yang sedang jalan |
| Zona waktu | `Asia/Jakarta` | Untuk grafik dan pergantian kuota bulanan |
| Simpan log request | `90` hari | `0` = tidak pernah dihapus |

Nilai yang belum pernah diubah di panel memakai nilai bawaan di atas. Kalau environment variable lama (`MATCH_THRESHOLD`, `DEFAULT_RATE_LIMIT_PER_MINUTE`, `APP_TIMEZONE`, dan seterusnya) masih diisi, nilainya dipakai sebagai nilai awal, tapi nilai dari panel selalu menang. Tombol reset di samping setiap pengaturan mengembalikannya ke nilai awal.

Yang tetap di environment, karena dibutuhkan sebelum API bisa membaca database:

| Variabel | Wajib | Kenapa di env |
|---|---|---|
| `POSTGRES_PASSWORD` | Ya | Password untuk menyambung ke database, tempat pengaturan lain disimpan |
| `ADMIN_EMAIL`, `ADMIN_PASSWORD` | Tidak | Hanya untuk membuat admin pertama. Setelah itu admin dikelola dari panel |
| `JWT_SECRET` | Tidak | Kalau kosong, server membuat secret sendiri dan menyimpannya di database. Isi hanya kalau ingin mengaturnya sendiri |
| `PANEL_PORT` | Tidak | Port host untuk `docker-compose.yml`; tidak dipakai di Dokploy |

Port database dan API tidak dibuka ke host; semuanya lewat nginx di port `PANEL_PORT`. Pasang HTTPS di reverse proxy depan (misalnya Caddy atau Traefik) sebelum dibuka ke internet.

### Akurasi

Diukur dengan `api/cmd/evalpairs` pada 25 foto publik dari 9 orang (dataset uji [deepface](https://github.com/serengil/deepface/tree/master/tests/unit/dataset), foto tidak dipotong), 38 pasangan orang sama dan 262 pasangan orang beda:

| Pemrosesan | Skor orang sama | Skor orang beda | AUC |
|---|---|---|---|
| Foto langsung di-resize ke 112×112 (versi lama) | 0,36 ± 0,16 | 0,31 ± 0,14 | 0,60 |
| Deteksi + pelurusan | 0,64 ± 0,09 | 0,05 ± 0,10 | 1,00 |
| Deteksi + pelurusan + cermin | 0,66 ± 0,09 | 0,05 ± 0,10 | 1,00 |

Dengan deteksi, pelurusan, dan cermin, ambang 0,35 sampai 0,5 memisahkan kedua kelompok (skor orang sama terendah 0,37, orang beda tertinggi 0,31). Pendaftaran 3 foto menaikkan skor orang yang sama dari 0,57 (1 foto) menjadi 0,74, sementara skor orang lain tetap sekitar 0,07. Ambang bawaan 0,4 dipilih supaya salah terima tetap nol dengan sedikit ruang.

Data uji ini kecil dan fotonya berkualitas baik. Sebelum dipakai untuk absensi, ukur ulang dengan foto dari kamera dan kondisi cahaya yang sebenarnya:

```sh
cd api
go run ./cmd/evalpairs -dir /path/foto -pairs pairs.csv -ort /path/libonnxruntime.so
```

`pairs.csv` berisi kolom `file_x,file_y,Decision` (`Yes` untuk orang sama, `No` untuk beda). Hasilnya berupa skor rata-rata, AUC, dan tabel salah tolak/salah terima untuk beberapa ambang.

### Pengembangan

```sh
# API (butuh Go 1.26, PostgreSQL, dan libonnxruntime 1.31)
# Image Docker dibangun dari root repo: docker build -f api/Dockerfile .
cd api
DATABASE_URL=postgres://... MODEL_PATH=../models/buntuface.onnx ORT_LIB_PATH=/path/libonnxruntime.so go run ./cmd/server
go test ./...

# Panel (proxy /api dan /v1 ke localhost:8000)
cd panel
npm install
npm run dev
```

Versi onnxruntime di `api/Dockerfile` (`ORT_VERSION`) harus cocok dengan versi header C di `github.com/yalue/onnxruntime_go`. Kalau library Go itu dinaikkan, naikkan `ORT_VERSION` juga.
