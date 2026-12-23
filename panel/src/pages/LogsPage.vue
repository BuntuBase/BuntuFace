<script setup lang="ts">
import type { ApiKey, LogPage } from "@/types"
import { RefreshCwIcon } from "@lucide/vue"
import { onMounted, ref, watch } from "vue"
import { useRoute, useRouter } from "vue-router"
import { toast } from "vue-sonner"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardFooter } from "@/components/ui/card"
import {
  Pagination,
  PaginationContent,
  PaginationEllipsis,
  PaginationItem,
  PaginationNext,
  PaginationPrevious,
} from "@/components/ui/pagination"
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select"
import { Skeleton } from "@/components/ui/skeleton"
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table"
import { api, errorMessage } from "@/lib/api"
import { dateTime, num } from "@/lib/format"

const route = useRoute()
const router = useRouter()
const ALL = "all"
const PAGE_SIZE = 25

const keys = ref<ApiKey[]>([])
const data = ref<LogPage | null>(null)
const loading = ref(false)
const keyId = ref<string>(typeof route.query.key_id === "string" ? route.query.key_id : ALL)
const endpoint = ref<string>(ALL)
const status = ref<string>(ALL)
const page = ref(1)

async function load() {
  loading.value = true
  try {
    data.value = await api.get<LogPage>("/logs", {
      key_id: keyId.value === ALL ? undefined : keyId.value,
      endpoint: endpoint.value === ALL ? undefined : endpoint.value,
      status: status.value === ALL ? undefined : status.value,
      page: page.value,
      page_size: PAGE_SIZE,
    })
  }
  catch (e) {
    toast.error("Gagal memuat log", { description: errorMessage(e) })
  }
  finally {
    loading.value = false
  }
}

onMounted(async () => {
  load()
  keys.value = await api.get<ApiKey[]>("/keys").catch(() => [])
})
watch([keyId, endpoint, status], () => {
  router.replace({ query: keyId.value === ALL ? {} : { key_id: keyId.value } })
  if (page.value !== 1)
    page.value = 1
  else
    load()
})
watch(page, load)

function statusVariant(code: number): "default" | "secondary" | "destructive" | "outline" {
  if (code < 400)
    return "default"
  if (code === 429)
    return "outline"
  return "destructive"
}

const errorText: Record<string, string> = {
  missing_api_key: "Tanpa API key",
  invalid_api_key: "Key tidak dikenal",
  key_disabled: "Key nonaktif",
  key_expired: "Key kedaluwarsa",
  rate_limited: "Rate limit",
  quota_exceeded: "Kuota habis",
  bad_image: "Gambar tidak valid",
  no_face: "Wajah tidak ditemukan",
  inconsistent_photos: "Foto pendaftaran tidak konsisten",
  bad_request: "Request tidak valid",
  inference_failed: "Inferensi gagal",
  internal_error: "Error server",
  canceled: "Dibatalkan klien",
}
</script>

<template>
  <div class="flex flex-wrap items-end justify-between gap-3">
    <div>
      <h2 class="text-2xl font-semibold tracking-tight">
        Log Request
      </h2>
      <p class="text-muted-foreground text-sm">
        Semua panggilan ke /v1, termasuk yang ditolak. <span v-if="data">{{ num(data.total) }} entri.</span>
      </p>
    </div>
    <div class="flex flex-wrap items-center gap-2">
      <Select v-model="keyId">
        <SelectTrigger class="w-48" size="sm">
          <SelectValue placeholder="Semua key" />
        </SelectTrigger>
        <SelectContent>
          <SelectItem :value="ALL">
            Semua key
          </SelectItem>
          <SelectItem v-for="k in keys" :key="k.id" :value="String(k.id)">
            {{ k.name }}
          </SelectItem>
        </SelectContent>
      </Select>
      <Select v-model="endpoint">
        <SelectTrigger class="w-40" size="sm">
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          <SelectItem :value="ALL">
            Semua endpoint
          </SelectItem>
          <SelectItem value="embed">
            embed
          </SelectItem>
          <SelectItem value="compare">
            compare
          </SelectItem>
          <SelectItem value="enroll">
            enroll
          </SelectItem>
          <SelectItem value="usage">
            usage
          </SelectItem>
        </SelectContent>
      </Select>
      <Select v-model="status">
        <SelectTrigger class="w-40" size="sm">
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          <SelectItem :value="ALL">
            Semua status
          </SelectItem>
          <SelectItem value="success">
            Berhasil
          </SelectItem>
          <SelectItem value="error">
            Error
          </SelectItem>
          <SelectItem value="unauthorized">
            Key tidak valid (401)
          </SelectItem>
          <SelectItem value="rate_limited">
            Kena rate limit
          </SelectItem>
          <SelectItem value="quota">
            Kuota habis
          </SelectItem>
        </SelectContent>
      </Select>
      <Button variant="outline" size="icon" class="size-8" aria-label="Muat ulang" :disabled="loading" @click="load">
        <RefreshCwIcon :class="{ 'animate-spin': loading }" />
      </Button>
    </div>
  </div>

  <Card class="gap-0 py-0">
    <CardContent class="px-0">
      <div v-if="!data" class="flex flex-col gap-2 p-4">
        <Skeleton v-for="i in 8" :key="i" class="h-9" />
      </div>
      <Table v-else>
        <TableHeader>
          <TableRow>
            <TableHead class="pl-4">
              Waktu
            </TableHead>
            <TableHead>Key</TableHead>
            <TableHead>Endpoint</TableHead>
            <TableHead>Status</TableHead>
            <TableHead class="text-right">
              Latensi
            </TableHead>
            <TableHead class="pr-4">
              IP
            </TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          <TableRow v-if="data.items.length === 0">
            <TableCell colspan="6" class="text-muted-foreground h-24 text-center">
              Belum ada log yang cocok.
            </TableCell>
          </TableRow>
          <TableRow v-for="l in data.items" :key="l.id">
            <TableCell class="pl-4 whitespace-nowrap">
              {{ dateTime(l.created_at) }}
            </TableCell>
            <TableCell>
              <span v-if="l.key_name">{{ l.key_name }}</span>
              <span v-else class="text-muted-foreground">{{ l.api_key_id ? "Key terhapus" : "—" }}</span>
            </TableCell>
            <TableCell>
              <code class="text-xs">{{ l.endpoint }}</code>
            </TableCell>
            <TableCell>
              <div class="flex items-center gap-2">
                <Badge :variant="statusVariant(l.status)" class="tabular-nums">
                  {{ l.status }}
                </Badge>
                <span v-if="l.error" class="text-muted-foreground text-xs">{{ errorText[l.error] ?? l.error }}</span>
              </div>
            </TableCell>
            <TableCell class="text-right tabular-nums">
              {{ l.latency_ms }} ms
            </TableCell>
            <TableCell class="text-muted-foreground pr-4 font-mono text-xs">
              {{ l.ip }}
            </TableCell>
          </TableRow>
        </TableBody>
      </Table>
    </CardContent>
    <CardFooter v-if="data && data.total > PAGE_SIZE" class="border-t py-3">
      <Pagination v-slot="{ page: current }" v-model:page="page" :items-per-page="PAGE_SIZE" :total="data.total" :sibling-count="1" show-edges>
        <PaginationContent v-slot="{ items }">
          <PaginationPrevious />
          <template v-for="(item, index) in items" :key="index">
            <PaginationItem v-if="item.type === 'page'" :value="item.value" :is-active="item.value === current">
              {{ item.value }}
            </PaginationItem>
            <PaginationEllipsis v-else :index="index" />
          </template>
          <PaginationNext />
        </PaginationContent>
      </Pagination>
    </CardFooter>
  </Card>
</template>
