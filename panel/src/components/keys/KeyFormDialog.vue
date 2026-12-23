<script setup lang="ts">
import type { DateValue } from "@internationalized/date"
import type { ApiKey, KeyWithSecret } from "@/types"
import { fromDate, getLocalTimeZone, toCalendarDate } from "@internationalized/date"
import { LoaderCircleIcon } from "@lucide/vue"
import { computed, ref, watch } from "vue"
import DatePicker from "@/components/app/DatePicker.vue"
import { Alert, AlertDescription } from "@/components/ui/alert"
import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import { Field, FieldContent, FieldDescription, FieldGroup, FieldLabel } from "@/components/ui/field"
import { Input } from "@/components/ui/input"
import { Switch } from "@/components/ui/switch"
import { Textarea } from "@/components/ui/textarea"
import { api, errorMessage } from "@/lib/api"

const props = defineProps<{ apiKey?: ApiKey | null }>()
const emit = defineEmits<{
  created: [result: KeyWithSecret]
  updated: [key: ApiKey]
}>()
const open = defineModel<boolean>("open", { default: false })

const isEdit = computed(() => !!props.apiKey)
const name = ref("")
const rateLimit = ref<number | string>(60)
const quota = ref<number | string>(10000)
const note = ref("")
const active = ref(true)
const expires = ref<DateValue | undefined>()
const saving = ref(false)
const error = ref("")

watch(open, (isOpen) => {
  if (!isOpen)
    return
  error.value = ""
  const k = props.apiKey
  name.value = k?.name ?? ""
  rateLimit.value = k?.rate_limit_per_minute ?? 60
  quota.value = k?.monthly_quota ?? 10000
  note.value = k?.note ?? ""
  active.value = k?.active ?? true
  expires.value = k?.expires_at ? toCalendarDate(fromDate(new Date(k.expires_at), getLocalTimeZone())) : undefined
})

function toInt(v: number | string): number {
  const n = Number(v)
  return Number.isFinite(n) ? Math.max(0, Math.floor(n)) : 0
}

async function submit() {
  saving.value = true
  error.value = ""
  const body: Record<string, unknown> = {
    name: name.value,
    rate_limit_per_minute: toInt(rateLimit.value),
    monthly_quota: toInt(quota.value),
    note: note.value,
  }
  if (expires.value)
    body.expires_at = expires.value.toDate(getLocalTimeZone()).toISOString()
  try {
    if (isEdit.value && props.apiKey) {
      body.active = active.value
      if (!expires.value)
        body.clear_expiry = true
      emit("updated", await api.patch<ApiKey>(`/keys/${props.apiKey.id}`, body))
    }
    else {
      emit("created", await api.post<KeyWithSecret>("/keys", body))
    }
    open.value = false
  }
  catch (e) {
    error.value = errorMessage(e)
  }
  finally {
    saving.value = false
  }
}
</script>

<template>
  <Dialog v-model:open="open">
    <DialogContent class="sm:max-w-lg">
      <form class="grid gap-6" @submit.prevent="submit">
        <DialogHeader>
          <DialogTitle>{{ isEdit ? "Ubah API key" : "Buat API key" }}</DialogTitle>
          <DialogDescription>
            Atur batas request per menit dan kuota bulanan. Isi 0 untuk tanpa batas.
          </DialogDescription>
        </DialogHeader>
        <Alert v-if="error" variant="destructive">
          <AlertDescription>{{ error }}</AlertDescription>
        </Alert>
        <FieldGroup>
          <Field>
            <FieldLabel for="key-name">
              Nama
            </FieldLabel>
            <Input id="key-name" v-model="name" placeholder="Contoh: Aplikasi absensi SMPN 1" required maxlength="100" />
          </Field>
          <div class="grid gap-4 sm:grid-cols-2">
            <Field>
              <FieldLabel for="key-rate">
                Rate limit (per menit)
              </FieldLabel>
              <Input id="key-rate" v-model="rateLimit" type="number" min="0" max="100000" required />
            </Field>
            <Field>
              <FieldLabel for="key-quota">
                Kuota per bulan
              </FieldLabel>
              <Input id="key-quota" v-model="quota" type="number" min="0" required />
            </Field>
          </div>
          <Field>
            <FieldLabel for="key-expires">
              Kedaluwarsa
            </FieldLabel>
            <DatePicker id="key-expires" v-model="expires" placeholder="Tidak kedaluwarsa" />
            <FieldDescription>Kosongkan kalau key tidak punya masa berlaku.</FieldDescription>
          </Field>
          <Field>
            <FieldLabel for="key-note">
              Catatan
            </FieldLabel>
            <Textarea id="key-note" v-model="note" placeholder="Opsional, misalnya pemilik atau kontak" maxlength="500" />
          </Field>
          <Field v-if="isEdit" orientation="horizontal">
            <FieldContent>
              <FieldLabel for="key-active">
                Aktif
              </FieldLabel>
              <FieldDescription>Key nonaktif langsung ditolak dengan status 403.</FieldDescription>
            </FieldContent>
            <Switch id="key-active" v-model="active" />
          </Field>
        </FieldGroup>
        <DialogFooter>
          <Button type="button" variant="outline" :disabled="saving" @click="open = false">
            Batal
          </Button>
          <Button type="submit" :disabled="saving">
            <LoaderCircleIcon v-if="saving" class="animate-spin" />
            {{ isEdit ? "Simpan" : "Buat key" }}
          </Button>
        </DialogFooter>
      </form>
    </DialogContent>
  </Dialog>
</template>
