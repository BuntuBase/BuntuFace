<script setup lang="ts">
import type { Stats } from "@/types"
import { RefreshCwIcon } from "@lucide/vue"
import { computed, onMounted, ref, watch } from "vue"
import { toast } from "vue-sonner"
import StatCard from "@/components/dashboard/StatCard.vue"
import TrafficChart from "@/components/dashboard/TrafficChart.vue"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Card, CardAction, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from "@/components/ui/empty"
import { Progress } from "@/components/ui/progress"
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select"
import { Skeleton } from "@/components/ui/skeleton"
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table"
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group"
import { api, errorMessage } from "@/lib/api"
import { num, percent, quotaLabel } from "@/lib/format"

const days = ref("30")
const stats = ref<Stats | null>(null)
const loading = ref(false)

async function load() {
  loading.value = true
  try {
    stats.value = await api.get<Stats>("/stats", { days: days.value })
  }
  catch (e) {
    toast.error("Gagal memuat statistik", { description: errorMessage(e) })
  }
  finally {
    loading.value = false
  }
}

onMounted(load)
watch(days, load)

const successRate = computed(() => {
  const s = stats.value?.summary
  if (!s || s.total === 0)
    return "—"
  return `${((s.success / s.total) * 100).toFixed(1)}%`
})
const rejected = computed(() => {
  const s = stats.value?.summary
  return s ? s.rate_limited + s.quota_blocked : 0
})
const rangeLabel = computed(() => `${days.value} hari terakhir`)
const endpointLabel: Record<string, string> = { embed: "POST /v1/embed", compare: "POST /v1/compare", enroll: "POST /v1/enroll", usage: "GET /v1/usage" }
</script>

<template>
  <div class="flex flex-wrap items-center justify-between gap-3">
    <div>
      <h2 class="text-2xl font-semibold tracking-tight">
        Ringkasan
      </h2>
      <p class="text-muted-foreground text-sm">
        Lalu lintas API {{ rangeLabel }}<span v-if="stats">, zona waktu {{ stats.timezone }}</span>.
      </p>
    </div>
    <div class="flex items-center gap-2">
      <ToggleGroup :model-value="days" type="single" variant="outline" class="hidden sm:flex" @update:model-value="(v) => { if (v) days = String(v) }">
        <ToggleGroupItem value="7">
          7 hari
        </ToggleGroupItem>
        <ToggleGroupItem value="30">
          30 hari
        </ToggleGroupItem>
        <ToggleGroupItem value="90">
          90 hari
        </ToggleGroupItem>
      </ToggleGroup>
      <Select v-model="days">
        <SelectTrigger class="w-32 sm:hidden" size="sm">
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          <SelectItem value="7">
            7 hari
          </SelectItem>
          <SelectItem value="30">
            30 hari
          </SelectItem>
          <SelectItem value="90">
            90 hari
          </SelectItem>
        </SelectContent>
      </Select>
      <Button variant="outline" size="icon" aria-label="Muat ulang" :disabled="loading" @click="load">
        <RefreshCwIcon :class="{ 'animate-spin': loading }" />
      </Button>
    </div>
  </div>

  <div v-if="!stats" class="grid gap-4 md:grid-cols-2 xl:grid-cols-4">
    <Skeleton v-for="i in 4" :key="i" class="h-32 rounded-xl" />
    <Skeleton class="h-80 rounded-xl md:col-span-2 xl:col-span-4" />
  </div>

  <template v-else>
    <div class="grid gap-4 md:grid-cols-2 xl:grid-cols-4">
      <StatCard label="Total request" :value="num(stats.summary.total)">
        Hari ini {{ num(stats.today.total) }} request
      </StatCard>
      <StatCard label="Tingkat berhasil" :value="successRate">
        <span>{{ num(stats.summary.errors) }} error<template v-if="stats.summary.unauthorized">, {{ num(stats.summary.unauthorized) }} karena key tidak valid</template></span>
      </StatCard>
      <StatCard label="Latensi rata-rata" :value="`${Math.round(stats.summary.avg_latency_ms)} ms`">
        p95 {{ Math.round(stats.summary.p95_latency_ms) }} ms untuk request berhasil
      </StatCard>
      <StatCard label="API key aktif" :value="`${num(stats.keys_active)} / ${num(stats.keys_total)}`">
        {{ num(stats.quota_used_this_period) }} unit kuota terpakai bulan ini
      </StatCard>
    </div>

    <Card class="min-w-0">
      <CardHeader>
        <CardTitle>Request per hari</CardTitle>
        <CardDescription>
          {{ num(rejected) }} request ditolak rate limit atau kuota dalam {{ rangeLabel }}
        </CardDescription>
      </CardHeader>
      <CardContent class="px-2 sm:px-6">
        <TrafficChart :series="stats.series" />
      </CardContent>
    </Card>

    <div class="grid gap-4 xl:grid-cols-5">
      <Card class="min-w-0 xl:col-span-3">
        <CardHeader>
          <CardTitle>API key paling aktif</CardTitle>
          <CardDescription>Berdasarkan jumlah request {{ rangeLabel }}</CardDescription>
          <CardAction>
            <Button variant="outline" size="sm" as-child>
              <RouterLink to="/keys">
                Kelola key
              </RouterLink>
            </Button>
          </CardAction>
        </CardHeader>
        <CardContent>
          <Empty v-if="stats.top_keys.length === 0" class="border">
            <EmptyHeader>
              <EmptyTitle>Belum ada request</EmptyTitle>
              <EmptyDescription>Buat API key lalu panggil /v1/embed untuk mulai.</EmptyDescription>
            </EmptyHeader>
          </Empty>
          <Table v-else>
            <TableHeader>
              <TableRow>
                <TableHead>Key</TableHead>
                <TableHead class="text-right">
                  Request
                </TableHead>
                <TableHead class="text-right">
                  Error
                </TableHead>
                <TableHead class="w-48">
                  Kuota bulan ini
                </TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              <TableRow v-for="k in stats.top_keys" :key="k.id">
                <TableCell>
                  <div class="font-medium">
                    {{ k.name }}
                  </div>
                  <code class="text-muted-foreground text-xs">{{ k.prefix }}…</code>
                </TableCell>
                <TableCell class="text-right tabular-nums">
                  {{ num(k.total) }}
                </TableCell>
                <TableCell class="text-right tabular-nums">
                  {{ num(k.errors) }}
                </TableCell>
                <TableCell>
                  <div class="flex flex-col gap-1">
                    <span class="text-xs tabular-nums">{{ num(k.used_this_period) }} / {{ quotaLabel(k.monthly_quota) }}</span>
                    <Progress v-if="k.monthly_quota > 0" :model-value="percent(k.used_this_period, k.monthly_quota)" class="h-1.5" />
                  </div>
                </TableCell>
              </TableRow>
            </TableBody>
          </Table>
        </CardContent>
      </Card>

      <Card class="min-w-0 xl:col-span-2">
        <CardHeader>
          <CardTitle>Per endpoint</CardTitle>
          <CardDescription>{{ rangeLabel }}</CardDescription>
        </CardHeader>
        <CardContent>
          <Empty v-if="stats.endpoints.length === 0" class="border">
            <EmptyHeader>
              <EmptyTitle>Belum ada data</EmptyTitle>
            </EmptyHeader>
          </Empty>
          <div v-else class="flex flex-col gap-4">
            <div v-for="e in stats.endpoints" :key="e.endpoint" class="flex flex-col gap-1.5">
              <div class="flex items-center justify-between gap-2 text-sm">
                <code class="font-medium">{{ endpointLabel[e.endpoint] ?? e.endpoint }}</code>
                <Badge variant="secondary" class="tabular-nums">
                  {{ num(e.total) }}
                </Badge>
              </div>
              <Progress :model-value="percent(e.success, e.total)" class="h-1.5" />
              <p class="text-muted-foreground text-xs">
                {{ percent(e.success, e.total) }}% berhasil, rata-rata {{ Math.round(e.avg_latency_ms) }} ms
              </p>
            </div>
          </div>
        </CardContent>
      </Card>
    </div>
  </template>
</template>
