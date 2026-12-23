<script setup lang="ts">
import type { Admin, SystemInfo } from "@/types"
import { LoaderCircleIcon, PlusIcon, Trash2Icon } from "@lucide/vue"
import { onMounted, ref } from "vue"
import { toast } from "vue-sonner"
import ConfirmDialog from "@/components/app/ConfirmDialog.vue"
import ConfigForm from "@/components/settings/ConfigForm.vue"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Card, CardAction, CardContent, CardDescription, CardFooter, CardHeader, CardTitle } from "@/components/ui/card"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import { Field, FieldDescription, FieldGroup, FieldLabel } from "@/components/ui/field"
import { Input } from "@/components/ui/input"
import { Item, ItemContent, ItemDescription, ItemGroup, ItemTitle } from "@/components/ui/item"
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table"
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs"
import { api, errorMessage } from "@/lib/api"
import { useAuth } from "@/lib/auth"
import { bytes, dateTime, duration, num, quotaLabel, rateLabel, relative } from "@/lib/format"

const { admin } = useAuth()

// Password
const currentPassword = ref("")
const newPassword = ref("")
const confirmPassword = ref("")
const savingPassword = ref(false)

async function changePassword() {
  if (newPassword.value !== confirmPassword.value) {
    toast.error("Konfirmasi password tidak sama")
    return
  }
  savingPassword.value = true
  try {
    await api.post("/auth/password", { current_password: currentPassword.value, new_password: newPassword.value })
    currentPassword.value = newPassword.value = confirmPassword.value = ""
    toast.success("Password diganti")
  }
  catch (e) {
    toast.error("Gagal mengganti password", { description: errorMessage(e) })
  }
  finally {
    savingPassword.value = false
  }
}

// Admin
const admins = ref<Admin[]>([])
const addOpen = ref(false)
const form = ref({ email: "", name: "", password: "" })
const adding = ref(false)
const deleteOpen = ref(false)
const toDelete = ref<Admin | null>(null)

async function loadAdmins() {
  admins.value = await api.get<Admin[]>("/admins").catch(() => [])
}

async function addAdmin() {
  adding.value = true
  try {
    const created = await api.post<Admin>("/admins", form.value)
    admins.value.push(created)
    addOpen.value = false
    form.value = { email: "", name: "", password: "" }
    toast.success(`Admin ${created.email} ditambahkan`)
  }
  catch (e) {
    toast.error("Gagal menambah admin", { description: errorMessage(e) })
  }
  finally {
    adding.value = false
  }
}

async function deleteAdmin() {
  if (!toDelete.value)
    return
  try {
    await api.del(`/admins/${toDelete.value.id}`)
    admins.value = admins.value.filter(a => a.id !== toDelete.value?.id)
    toast.success("Admin dihapus")
  }
  catch (e) {
    toast.error("Gagal menghapus admin", { description: errorMessage(e) })
  }
}

// Sistem
const system = ref<SystemInfo | null>(null)
onMounted(async () => {
  loadAdmins()
  system.value = await api.get<SystemInfo>("/system").catch(() => null)
})
</script>

<template>
  <div>
    <h2 class="text-2xl font-semibold tracking-tight">
      Pengaturan
    </h2>
    <p class="text-muted-foreground text-sm">
      Konfigurasi API, akun, admin lain, dan informasi server.
    </p>
  </div>

  <Tabs default-value="config" class="gap-4">
    <TabsList>
      <TabsTrigger value="config">
        Konfigurasi
      </TabsTrigger>
      <TabsTrigger value="account">
        Akun
      </TabsTrigger>
      <TabsTrigger value="admins">
        Admin
      </TabsTrigger>
      <TabsTrigger value="system">
        Sistem
      </TabsTrigger>
    </TabsList>

    <TabsContent value="config">
      <ConfigForm />
    </TabsContent>

    <TabsContent value="account">
      <Card class="max-w-xl">
        <form @submit.prevent="changePassword">
          <CardHeader>
            <CardTitle>Ganti password</CardTitle>
            <CardDescription>Masuk sebagai {{ admin?.email }}.</CardDescription>
          </CardHeader>
          <CardContent class="py-6">
            <FieldGroup>
              <Field>
                <FieldLabel for="pw-current">
                  Password saat ini
                </FieldLabel>
                <Input id="pw-current" v-model="currentPassword" type="password" autocomplete="current-password" required />
              </Field>
              <Field>
                <FieldLabel for="pw-new">
                  Password baru
                </FieldLabel>
                <Input id="pw-new" v-model="newPassword" type="password" autocomplete="new-password" minlength="8" maxlength="72" required />
                <FieldDescription>Minimal 8 karakter.</FieldDescription>
              </Field>
              <Field>
                <FieldLabel for="pw-confirm">
                  Ulangi password baru
                </FieldLabel>
                <Input id="pw-confirm" v-model="confirmPassword" type="password" autocomplete="new-password" required />
              </Field>
            </FieldGroup>
          </CardContent>
          <CardFooter>
            <Button type="submit" :disabled="savingPassword">
              <LoaderCircleIcon v-if="savingPassword" class="animate-spin" />
              Simpan password
            </Button>
          </CardFooter>
        </form>
      </Card>
    </TabsContent>

    <TabsContent value="admins">
      <Card>
        <CardHeader>
          <CardTitle>Admin panel</CardTitle>
          <CardDescription>Semua admin punya akses penuh. Tidak ada peran lain.</CardDescription>
          <CardAction>
            <Button size="sm" @click="addOpen = true">
              <PlusIcon /> Tambah admin
            </Button>
          </CardAction>
        </CardHeader>
        <CardContent class="px-0">
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead class="pl-6">
                  Admin
                </TableHead>
                <TableHead>Login terakhir</TableHead>
                <TableHead>Dibuat</TableHead>
                <TableHead class="w-12" />
              </TableRow>
            </TableHeader>
            <TableBody>
              <TableRow v-for="a in admins" :key="a.id">
                <TableCell class="pl-6">
                  <div class="flex items-center gap-2 font-medium">
                    {{ a.name || a.email }}
                    <Badge v-if="a.id === admin?.id" variant="secondary">
                      Anda
                    </Badge>
                  </div>
                  <div class="text-muted-foreground text-xs">
                    {{ a.email }}
                  </div>
                </TableCell>
                <TableCell>{{ relative(a.last_login_at) }}</TableCell>
                <TableCell>{{ dateTime(a.created_at) }}</TableCell>
                <TableCell class="pr-6">
                  <Button
                    v-if="a.id !== admin?.id"
                    variant="ghost"
                    size="icon"
                    class="size-8"
                    :aria-label="`Hapus ${a.email}`"
                    @click="toDelete = a; deleteOpen = true"
                  >
                    <Trash2Icon />
                  </Button>
                </TableCell>
              </TableRow>
            </TableBody>
          </Table>
        </CardContent>
      </Card>
    </TabsContent>

    <TabsContent value="system">
      <div v-if="system" class="grid gap-4 lg:grid-cols-2">
        <Card>
          <CardHeader>
            <CardTitle>Model</CardTitle>
            <CardDescription>MobileFaceNet, dijalankan dengan onnxruntime {{ system.model.onnxruntime_version }}.</CardDescription>
          </CardHeader>
          <CardContent>
            <ItemGroup class="gap-2">
              <Item variant="muted" size="sm">
                <ItemContent>
                  <ItemTitle>Input</ItemTitle>
                  <ItemDescription><code>{{ system.model.input_name }} {{ system.model.input_shape }}</code></ItemDescription>
                </ItemContent>
              </Item>
              <Item variant="muted" size="sm">
                <ItemContent>
                  <ItemTitle>Output</ItemTitle>
                  <ItemDescription><code>{{ system.model.output_name }} {{ system.model.output_shape }}</code></ItemDescription>
                </ItemContent>
              </Item>
              <Item variant="muted" size="sm">
                <ItemContent>
                  <ItemTitle>File</ItemTitle>
                  <ItemDescription class="break-all">
                    {{ system.model.path }} ({{ bytes(system.model.size_bytes) }})
                  </ItemDescription>
                </ItemContent>
              </Item>
              <Item variant="muted" size="sm">
                <ItemContent>
                  <ItemTitle>SHA-256</ItemTitle>
                  <ItemDescription class="font-mono text-xs break-all">
                    {{ system.model.sha256 }}
                  </ItemDescription>
                </ItemContent>
              </Item>
              <Item variant="muted" size="sm">
                <ItemContent>
                  <ItemTitle>Paralel</ItemTitle>
                  <ItemDescription>{{ system.model.workers }} inferensi bersamaan, {{ system.model.intra_op_threads }} thread per inferensi</ItemDescription>
                </ItemContent>
              </Item>
            </ItemGroup>
          </CardContent>
        </Card>
        <Card>
          <CardHeader>
            <CardTitle>Server</CardTitle>
            <CardDescription>Versi {{ system.version }}, {{ system.go_version }}.</CardDescription>
          </CardHeader>
          <CardContent>
            <Table>
              <TableBody>
                <TableRow>
                  <TableCell class="text-muted-foreground">
                    Berjalan sejak
                  </TableCell>
                  <TableCell>{{ dateTime(system.started_at) }} ({{ duration(system.uptime_seconds) }})</TableCell>
                </TableRow>
                <TableRow>
                  <TableCell class="text-muted-foreground">
                    Zona waktu
                  </TableCell>
                  <TableCell>{{ system.timezone }}</TableCell>
                </TableRow>
                <TableRow>
                  <TableCell class="text-muted-foreground">
                    Ambang kecocokan
                  </TableCell>
                  <TableCell>{{ system.match_threshold }}</TableCell>
                </TableRow>
                <TableRow>
                  <TableCell class="text-muted-foreground">
                    Default key baru
                  </TableCell>
                  <TableCell>{{ rateLabel(system.default_rate_limit_per_minute) }}, kuota {{ quotaLabel(system.default_monthly_quota) }}</TableCell>
                </TableRow>
                <TableRow>
                  <TableCell class="text-muted-foreground">
                    Ukuran upload maks
                  </TableCell>
                  <TableCell>{{ system.max_upload_mb }} MB</TableCell>
                </TableRow>
                <TableRow>
                  <TableCell class="text-muted-foreground">
                    Simpan log
                  </TableCell>
                  <TableCell>{{ system.log_retention_days }} hari</TableCell>
                </TableRow>
                <TableRow>
                  <TableCell class="text-muted-foreground">
                    Log terbuang
                  </TableCell>
                  <TableCell>{{ num(system.logs_dropped) }}</TableCell>
                </TableRow>
              </TableBody>
            </Table>
          </CardContent>
        </Card>
      </div>
    </TabsContent>
  </Tabs>

  <Dialog v-model:open="addOpen">
    <DialogContent class="sm:max-w-md">
      <form class="grid gap-6" @submit.prevent="addAdmin">
        <DialogHeader>
          <DialogTitle>Tambah admin</DialogTitle>
          <DialogDescription>Admin baru bisa langsung masuk dan punya akses penuh.</DialogDescription>
        </DialogHeader>
        <FieldGroup>
          <Field>
            <FieldLabel for="adm-email">
              Email
            </FieldLabel>
            <Input id="adm-email" v-model="form.email" type="email" required />
          </Field>
          <Field>
            <FieldLabel for="adm-name">
              Nama
            </FieldLabel>
            <Input id="adm-name" v-model="form.name" />
          </Field>
          <Field>
            <FieldLabel for="adm-password">
              Password awal
            </FieldLabel>
            <Input id="adm-password" v-model="form.password" type="password" autocomplete="new-password" minlength="8" maxlength="72" required />
            <FieldDescription>Minta admin baru menggantinya setelah masuk.</FieldDescription>
          </Field>
        </FieldGroup>
        <DialogFooter>
          <Button type="button" variant="outline" @click="addOpen = false">
            Batal
          </Button>
          <Button type="submit" :disabled="adding">
            <LoaderCircleIcon v-if="adding" class="animate-spin" />
            Tambah
          </Button>
        </DialogFooter>
      </form>
    </DialogContent>
  </Dialog>

  <ConfirmDialog
    v-model:open="deleteOpen"
    :title="`Hapus admin ${toDelete?.email ?? ''}?`"
    description="Admin ini tidak bisa masuk lagi. Sesi yang sedang aktif langsung ditolak."
    confirm-label="Hapus"
    destructive
    :action="deleteAdmin"
  />
</template>
