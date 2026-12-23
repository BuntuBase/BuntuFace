<script setup lang="ts">
import type { ApiKey, KeyWithSecret } from "@/types"
import {
  EllipsisVerticalIcon,
  KeyRoundIcon,
  PencilIcon,
  PlusIcon,
  PowerIcon,
  RotateCcwIcon,
  RotateCwIcon,
  ScrollTextIcon,
  SearchIcon,
  Trash2Icon,
} from "@lucide/vue"
import { computed, onMounted, ref } from "vue"
import { useRouter } from "vue-router"
import { toast } from "vue-sonner"
import ConfirmDialog from "@/components/app/ConfirmDialog.vue"
import KeyFormDialog from "@/components/keys/KeyFormDialog.vue"
import SecretDialog from "@/components/keys/SecretDialog.vue"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Card, CardContent } from "@/components/ui/card"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import { Empty, EmptyContent, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from "@/components/ui/empty"
import { InputGroup, InputGroupAddon, InputGroupInput } from "@/components/ui/input-group"
import { Progress } from "@/components/ui/progress"
import { Skeleton } from "@/components/ui/skeleton"
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table"
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip"
import { api, errorMessage } from "@/lib/api"
import { dateTime, num, percent, quotaLabel, rateLabel, relative } from "@/lib/format"

const router = useRouter()
const keys = ref<ApiKey[] | null>(null)
const search = ref("")

const formOpen = ref(false)
const editing = ref<ApiKey | null>(null)
const secretOpen = ref(false)
const secret = ref({ value: "", name: "" })

const confirmOpen = ref(false)
const confirm = ref<{ title: string, description: string, label: string, destructive: boolean, action: () => Promise<void> }>({
  title: "",
  description: "",
  label: "",
  destructive: false,
  action: async () => {},
})

async function load() {
  try {
    keys.value = await api.get<ApiKey[]>("/keys")
  }
  catch (e) {
    toast.error("Gagal memuat API key", { description: errorMessage(e) })
  }
}
onMounted(load)

const filtered = computed(() => {
  const q = search.value.trim().toLowerCase()
  if (!keys.value)
    return []
  if (!q)
    return keys.value
  return keys.value.filter(k => k.name.toLowerCase().includes(q) || k.prefix.toLowerCase().includes(q) || k.note.toLowerCase().includes(q))
})

function status(k: ApiKey): { label: string, variant: "default" | "secondary" | "destructive" | "outline" } {
  if (!k.active)
    return { label: "Nonaktif", variant: "secondary" }
  if (k.expires_at && new Date(k.expires_at) <= new Date())
    return { label: "Kedaluwarsa", variant: "destructive" }
  if (k.monthly_quota > 0 && k.used_this_period >= k.monthly_quota)
    return { label: "Kuota habis", variant: "destructive" }
  return { label: "Aktif", variant: "default" }
}

function replace(updated: ApiKey) {
  if (!keys.value)
    return
  const i = keys.value.findIndex(k => k.id === updated.id)
  if (i >= 0)
    keys.value[i] = updated
}

function openCreate() {
  editing.value = null
  formOpen.value = true
}

function openEdit(k: ApiKey) {
  editing.value = k
  formOpen.value = true
}

function onCreated(res: KeyWithSecret) {
  keys.value = [res.key, ...(keys.value ?? [])]
  secret.value = { value: res.secret, name: res.key.name }
  secretOpen.value = true
  toast.success(`API key "${res.key.name}" dibuat`)
}

function onUpdated(k: ApiKey) {
  replace(k)
  toast.success("Perubahan disimpan")
}

function ask(opts: typeof confirm.value) {
  confirm.value = opts
  confirmOpen.value = true
}

async function toggleActive(k: ApiKey) {
  try {
    replace(await api.patch<ApiKey>(`/keys/${k.id}`, { active: !k.active }))
    toast.success(k.active ? "Key dinonaktifkan" : "Key diaktifkan")
  }
  catch (e) {
    toast.error("Gagal mengubah status", { description: errorMessage(e) })
  }
}

function askRotate(k: ApiKey) {
  ask({
    title: `Rotasi key "${k.name}"?`,
    description: "Key lama langsung tidak berlaku. Aplikasi yang memakainya harus diganti ke key baru.",
    label: "Rotasi",
    destructive: false,
    action: async () => {
      try {
        const res = await api.post<KeyWithSecret>(`/keys/${k.id}/rotate`)
        replace(res.key)
        secret.value = { value: res.secret, name: res.key.name }
        secretOpen.value = true
      }
      catch (e) {
        toast.error("Gagal merotasi key", { description: errorMessage(e) })
      }
    },
  })
}

function askReset(k: ApiKey) {
  ask({
    title: `Reset pemakaian "${k.name}"?`,
    description: `Pemakaian bulan ini (${num(k.used_this_period)}) kembali ke 0. Log request tidak terhapus.`,
    label: "Reset",
    destructive: false,
    action: async () => {
      try {
        replace(await api.post<ApiKey>(`/keys/${k.id}/reset-usage`))
        toast.success("Pemakaian direset")
      }
      catch (e) {
        toast.error("Gagal mereset pemakaian", { description: errorMessage(e) })
      }
    },
  })
}

function askDelete(k: ApiKey) {
  ask({
    title: `Hapus key "${k.name}"?`,
    description: "Key langsung tidak berlaku dan tidak bisa dikembalikan. Log lama tetap ada tanpa nama key.",
    label: "Hapus",
    destructive: true,
    action: async () => {
      try {
        await api.del(`/keys/${k.id}`)
        keys.value = (keys.value ?? []).filter(x => x.id !== k.id)
        toast.success("Key dihapus")
      }
      catch (e) {
        toast.error("Gagal menghapus key", { description: errorMessage(e) })
      }
    },
  })
}
</script>

<template>
  <div class="flex flex-wrap items-center justify-between gap-3">
    <div>
      <h2 class="text-2xl font-semibold tracking-tight">
        API Keys
      </h2>
      <p class="text-muted-foreground text-sm">
        Setiap key punya rate limit per menit dan kuota bulanan sendiri.
      </p>
    </div>
    <div class="flex w-full items-center gap-2 sm:w-auto">
      <InputGroup class="sm:w-64">
        <InputGroupInput v-model="search" placeholder="Cari nama atau prefix" />
        <InputGroupAddon>
          <SearchIcon />
        </InputGroupAddon>
      </InputGroup>
      <Button @click="openCreate">
        <PlusIcon /> Buat key
      </Button>
    </div>
  </div>

  <Card class="py-0">
    <CardContent class="px-0">
      <div v-if="!keys" class="flex flex-col gap-2 p-4">
        <Skeleton v-for="i in 4" :key="i" class="h-12" />
      </div>
      <Empty v-else-if="keys.length === 0" class="py-16">
        <EmptyHeader>
          <EmptyMedia variant="icon">
            <KeyRoundIcon />
          </EmptyMedia>
          <EmptyTitle>Belum ada API key</EmptyTitle>
          <EmptyDescription>Buat key pertama untuk aplikasi yang akan memanggil API BuntuFace.</EmptyDescription>
        </EmptyHeader>
        <EmptyContent>
          <Button @click="openCreate">
            <PlusIcon /> Buat key
          </Button>
        </EmptyContent>
      </Empty>
      <Table v-else>
        <TableHeader>
          <TableRow>
            <TableHead class="pl-4">
              Nama
            </TableHead>
            <TableHead>Status</TableHead>
            <TableHead>Rate limit</TableHead>
            <TableHead class="w-52">
              Kuota bulan ini
            </TableHead>
            <TableHead>Terakhir dipakai</TableHead>
            <TableHead class="w-12" />
          </TableRow>
        </TableHeader>
        <TableBody>
          <TableRow v-if="filtered.length === 0">
            <TableCell colspan="6" class="text-muted-foreground h-24 text-center">
              Tidak ada key yang cocok dengan "{{ search }}".
            </TableCell>
          </TableRow>
          <TableRow v-for="k in filtered" :key="k.id">
            <TableCell class="pl-4">
              <div class="font-medium">
                {{ k.name }}
              </div>
              <div class="text-muted-foreground flex items-center gap-2 text-xs">
                <code>{{ k.prefix }}…</code>
                <span v-if="k.note" class="max-w-56 truncate">· {{ k.note }}</span>
              </div>
            </TableCell>
            <TableCell>
              <Badge :variant="status(k).variant">
                {{ status(k).label }}
              </Badge>
              <div v-if="k.expires_at" class="text-muted-foreground mt-1 text-xs">
                s/d {{ dateTime(k.expires_at) }}
              </div>
            </TableCell>
            <TableCell class="tabular-nums">
              {{ rateLabel(k.rate_limit_per_minute) }}
            </TableCell>
            <TableCell>
              <div class="flex flex-col gap-1">
                <span class="text-xs tabular-nums">{{ num(k.used_this_period) }} / {{ quotaLabel(k.monthly_quota) }}</span>
                <Progress v-if="k.monthly_quota > 0" :model-value="percent(k.used_this_period, k.monthly_quota)" class="h-1.5" />
              </div>
            </TableCell>
            <TableCell>
              <Tooltip>
                <TooltipTrigger as-child>
                  <span class="text-sm">{{ relative(k.last_used_at) }}</span>
                </TooltipTrigger>
                <TooltipContent>Dibuat {{ dateTime(k.created_at) }}</TooltipContent>
              </Tooltip>
            </TableCell>
            <TableCell class="pr-4">
              <DropdownMenu>
                <DropdownMenuTrigger as-child>
                  <Button variant="ghost" size="icon" class="size-8" :aria-label="`Aksi untuk ${k.name}`">
                    <EllipsisVerticalIcon />
                  </Button>
                </DropdownMenuTrigger>
                <DropdownMenuContent align="end" class="w-48">
                  <DropdownMenuItem @click="openEdit(k)">
                    <PencilIcon /> Ubah
                  </DropdownMenuItem>
                  <DropdownMenuItem @click="toggleActive(k)">
                    <PowerIcon /> {{ k.active ? "Nonaktifkan" : "Aktifkan" }}
                  </DropdownMenuItem>
                  <DropdownMenuItem @click="router.push({ name: 'logs', query: { key_id: k.id } })">
                    <ScrollTextIcon /> Lihat log
                  </DropdownMenuItem>
                  <DropdownMenuSeparator />
                  <DropdownMenuItem @click="askReset(k)">
                    <RotateCcwIcon /> Reset pemakaian
                  </DropdownMenuItem>
                  <DropdownMenuItem @click="askRotate(k)">
                    <RotateCwIcon /> Rotasi key
                  </DropdownMenuItem>
                  <DropdownMenuSeparator />
                  <DropdownMenuItem variant="destructive" @click="askDelete(k)">
                    <Trash2Icon /> Hapus
                  </DropdownMenuItem>
                </DropdownMenuContent>
              </DropdownMenu>
            </TableCell>
          </TableRow>
        </TableBody>
      </Table>
    </CardContent>
  </Card>

  <KeyFormDialog v-model:open="formOpen" :api-key="editing" @created="onCreated" @updated="onUpdated" />
  <SecretDialog v-model:open="secretOpen" :secret="secret.value" :key-name="secret.name" />
  <ConfirmDialog
    v-model:open="confirmOpen"
    :title="confirm.title"
    :description="confirm.description"
    :confirm-label="confirm.label"
    :destructive="confirm.destructive"
    :action="confirm.action"
  />
</template>
