<script setup lang="ts">
import type { SystemInfo } from "@/types"
import { InfoIcon } from "@lucide/vue"
import { computed, onMounted, ref } from "vue"
import Snippet from "@/components/app/Snippet.vue"
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert"
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table"
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs"
import { api } from "@/lib/api"

const base = window.location.origin
const system = ref<SystemInfo | null>(null)
onMounted(async () => {
  system.value = await api.get<SystemInfo>("/system").catch(() => null)
})
const threshold = computed(() => system.value?.match_threshold ?? 0.5)
const maxMB = computed(() => system.value?.max_upload_mb ?? 5)

const embedCurl = `curl -X POST ${base}/v1/embed \\
  -H "X-API-Key: bf_xxx" \\
  -F image=@wajah.jpg`

const compareCurl = `curl -X POST ${base}/v1/compare \\
  -H "X-API-Key: bf_xxx" \\
  -F image_a=@foto_terdaftar.jpg \\
  -F image_b=@foto_absen.jpg`

const compareJson = `curl -X POST ${base}/v1/compare \\
  -H "X-API-Key: bf_xxx" \\
  -H "Content-Type: application/json" \\
  -d '{"embedding_a": [0.012, -0.034, ...128 angka], "image_b": "<base64 JPEG/PNG>"}'`

const usageCurl = `curl ${base}/v1/usage -H "X-API-Key: bf_xxx"`

const enrollCurl = `curl -X POST ${base}/v1/enroll \\
  -H "X-API-Key: bf_xxx" \\
  -F images=@foto1.jpg \\
  -F images=@foto2.jpg \\
  -F images=@foto3.jpg`

const enrollResponse = `{
  "embedding": [0.0213, -0.0378, ...],
  "dim": 128,
  "images": 3,
  "consistency": [0.81, 0.78, 0.84],
  "warnings": [],
  "faces": [{ "detected": true, "aligned": true, "faces_found": 1, "box": [212, 140, 380, 470], "score": 0.93 }, ...],
  "latency_ms": 96
}`

const embedResponse = `{
  "embedding": [0.0123, -0.0456, ...],
  "dim": 128,
  "face": { "detected": true, "aligned": true, "faces_found": 1, "box": [212, 140, 380, 470], "score": 0.93 },
  "latency_ms": 32
}`

const compareResponse = computed(() => `{
  "similarity": 0.71,
  "match": true,
  "threshold": ${threshold.value},
  "face_a": { "detected": true, "aligned": true, "faces_found": 1, ... },
  "face_b": { "detected": true, "aligned": true, "faces_found": 1, ... },
  "latency_ms": 58
}`)

const errorResponse = `{
  "error": { "code": "rate_limited", "message": "batas 60 request per menit terlampaui" }
}`

const errors = [
  ["400", "bad_request", "Field wajib tidak ada atau body tidak valid"],
  ["401", "missing_api_key / invalid_api_key", "Header API key kosong atau key tidak dikenal"],
  ["403", "key_disabled / key_expired", "Key dinonaktifkan admin atau sudah lewat masa berlaku"],
  ["422", "bad_image", "Gambar tidak bisa dibaca (dukung JPEG, PNG, WebP)"],
  ["422", "no_face", "Tidak ada wajah yang terdeteksi di foto"],
  ["422", "inconsistent_photos", "Di /v1/enroll, ada foto yang tidak mirip dengan foto lain"],
  ["429", "rate_limited", "Melewati batas per menit; lihat header Retry-After"],
  ["429", "quota_exceeded", "Kuota bulan ini habis; reset otomatis tiap tanggal 1"],
]
</script>

<template>
  <div>
    <h2 class="text-2xl font-semibold tracking-tight">
      Dokumentasi API
    </h2>
    <p class="text-muted-foreground text-sm">
      Contoh pemanggilan untuk aplikasi yang memakai API key.
    </p>
  </div>

  <Alert>
    <InfoIcon />
    <AlertTitle>Foto biasa bisa langsung dikirim</AlertTitle>
    <AlertDescription>
      API mencari wajah di foto, meluruskannya ke posisi standar, lalu menghitung embedding. Kalau ada beberapa wajah, yang dipakai wajah terbesar.
      Foto yang tidak berisi wajah ditolak dengan kode <code>no_face</code>. Ukuran maksimal {{ maxMB }} MB per gambar.
    </AlertDescription>
  </Alert>

  <div class="grid gap-4 xl:grid-cols-2">
    <Card>
      <CardHeader>
        <CardTitle>Autentikasi dan batas</CardTitle>
        <CardDescription>Semua endpoint /v1 memakai API key.</CardDescription>
      </CardHeader>
      <CardContent class="text-muted-foreground flex flex-col gap-3 text-sm">
        <p>
          Kirim key di header <code class="text-foreground">X-API-Key</code> atau <code class="text-foreground">Authorization: Bearer</code>.
        </p>
        <p>
          Respons membawa <code class="text-foreground">X-RateLimit-Limit</code>, <code class="text-foreground">X-RateLimit-Remaining</code>,
          <code class="text-foreground">X-Quota-Limit</code> dan <code class="text-foreground">X-Quota-Remaining</code>.
        </p>
        <p>
          Kuota hanya terpotong untuk request /v1/embed, /v1/compare, dan /v1/enroll yang berhasil (1 unit per request). Request yang gagal tidak dihitung.
        </p>
        <p>
          Kemiripan adalah dot product dua embedding (rentang -1 sampai 1). Nilai <code class="text-foreground">match</code> memakai ambang {{ threshold }},
          yang bisa diatur lewat <code class="text-foreground">MATCH_THRESHOLD</code>.
        </p>
      </CardContent>
    </Card>
    <Card>
      <CardHeader>
        <CardTitle>Kode error</CardTitle>
        <CardDescription>Format error selalu sama.</CardDescription>
      </CardHeader>
      <CardContent class="flex flex-col gap-4">
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>Status</TableHead>
              <TableHead>Kode</TableHead>
              <TableHead>Arti</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            <TableRow v-for="([s, c, d]) in errors" :key="c">
              <TableCell class="tabular-nums">
                {{ s }}
              </TableCell>
              <TableCell><code class="text-xs">{{ c }}</code></TableCell>
              <TableCell class="text-muted-foreground text-sm whitespace-normal">
                {{ d }}
              </TableCell>
            </TableRow>
          </TableBody>
        </Table>
        <Snippet title="Contoh error" :code="errorResponse" />
      </CardContent>
    </Card>
  </div>

  <Card>
    <CardHeader>
      <CardTitle>Endpoint</CardTitle>
    </CardHeader>
    <CardContent>
      <Tabs default-value="embed">
        <TabsList>
          <TabsTrigger value="embed">
            /v1/embed
          </TabsTrigger>
          <TabsTrigger value="compare">
            /v1/compare
          </TabsTrigger>
          <TabsTrigger value="enroll">
            /v1/enroll
          </TabsTrigger>
          <TabsTrigger value="usage">
            /v1/usage
          </TabsTrigger>
        </TabsList>
        <TabsContent value="embed" class="flex flex-col gap-3 pt-2">
          <p class="text-muted-foreground text-sm">
            Mengubah satu foto wajah menjadi embedding 128 angka. Simpan embedding saat pendaftaran, lalu bandingkan saat absen.
          </p>
          <Snippet title="Request (multipart)" :code="embedCurl" />
          <Snippet title="Respons" :code="embedResponse" />
        </TabsContent>
        <TabsContent value="compare" class="flex flex-col gap-3 pt-2">
          <p class="text-muted-foreground text-sm">
            Membandingkan dua wajah. Tiap sisi boleh berupa gambar (<code>image_a</code>, <code>image_b</code>) atau, lewat JSON, embedding yang sudah disimpan (<code>embedding_a</code>, <code>embedding_b</code>).
          </p>
          <Snippet title="Request (multipart)" :code="compareCurl" />
          <Snippet title="Request (JSON, embedding tersimpan)" :code="compareJson" />
          <Snippet title="Respons" :code="compareResponse" />
        </TabsContent>
        <TabsContent value="enroll" class="flex flex-col gap-3 pt-2">
          <p class="text-muted-foreground text-sm">
            Mendaftarkan satu orang dengan 1 sampai 5 foto (disarankan 3 sampai 5, sudut dan cahaya sedikit berbeda). Hasilnya satu embedding rata-rata;
            simpan di aplikasi dan kirim sebagai <code>embedding_a</code> ke /v1/compare saat absen. Kalau ada foto yang tidak mirip dengan foto lain, pendaftaran ditolak dengan kode <code>inconsistent_photos</code> dan nomor fotonya ada di <code>outliers</code>.
            Lewat JSON, kirim <code>{"images": ["&lt;base64&gt;", ...]}</code>.
          </p>
          <Snippet title="Request (multipart)" :code="enrollCurl" />
          <Snippet title="Respons" :code="enrollResponse" />
        </TabsContent>
        <TabsContent value="usage" class="flex flex-col gap-3 pt-2">
          <p class="text-muted-foreground text-sm">
            Melihat sisa kuota key sendiri. Tidak memotong kuota, tetapi tetap kena rate limit.
          </p>
          <Snippet title="Request" :code="usageCurl" />
        </TabsContent>
      </Tabs>
    </CardContent>
  </Card>
</template>
