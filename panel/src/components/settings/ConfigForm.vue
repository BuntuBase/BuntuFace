<script setup lang="ts">
import type { SettingField } from "@/types"
import { LoaderCircleIcon, RotateCcwIcon, SaveIcon } from "@lucide/vue"
import { computed, onMounted, ref } from "vue"
import { toast } from "vue-sonner"
import TimezonePicker from "@/components/settings/TimezonePicker.vue"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import { Field, FieldContent, FieldDescription, FieldGroup, FieldLabel, FieldSeparator } from "@/components/ui/field"
import { InputGroup, InputGroupAddon, InputGroupInput, InputGroupText } from "@/components/ui/input-group"
import { Skeleton } from "@/components/ui/skeleton"
import { Switch } from "@/components/ui/switch"
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip"
import { api, errorMessage } from "@/lib/api"
import { dateTime } from "@/lib/format"

const fields = ref<SettingField[] | null>(null)
const draft = ref<Record<string, string>>({})
const saving = ref(false)
const resetting = ref("")

function apply(list: SettingField[]) {
  fields.value = list
  draft.value = Object.fromEntries(list.map(f => [f.key, f.value]))
}

async function load() {
  try {
    apply((await api.get<{ fields: SettingField[] }>("/settings")).fields)
  }
  catch (e) {
    toast.error("Gagal memuat pengaturan", { description: errorMessage(e) })
  }
}
onMounted(load)

const groups = computed(() => {
  const out: { name: string, items: SettingField[] }[] = []
  for (const f of fields.value ?? []) {
    let g = out.find(x => x.name === f.group)
    if (!g) {
      g = { name: f.group, items: [] }
      out.push(g)
    }
    g.items.push(f)
  }
  return out
})

const changed = computed(() =>
  (fields.value ?? []).filter(f => String(draft.value[f.key] ?? "").trim() !== f.value),
)

async function save() {
  if (changed.value.length === 0)
    return
  saving.value = true
  try {
    const values = Object.fromEntries(changed.value.map(f => [f.key, String(draft.value[f.key] ?? "").trim()]))
    apply((await api.patch<{ fields: SettingField[] }>("/settings", { values })).fields)
    toast.success("Pengaturan disimpan dan langsung berlaku")
  }
  catch (e) {
    toast.error("Gagal menyimpan", { description: errorMessage(e) })
  }
  finally {
    saving.value = false
  }
}

async function reset(f: SettingField) {
  resetting.value = f.key
  try {
    const res = await api.del<{ fields: SettingField[] }>(`/settings/${f.key}`)
    // Pertahankan perubahan lain yang belum disimpan.
    const pending = { ...draft.value }
    apply(res.fields)
    for (const c of res.fields) {
      if (c.key !== f.key && pending[c.key] !== undefined)
        draft.value[c.key] = pending[c.key]!
    }
    toast.success(`${f.label} kembali ke nilai awal`)
  }
  catch (e) {
    toast.error("Gagal mengembalikan nilai", { description: errorMessage(e) })
  }
  finally {
    resetting.value = ""
  }
}

function defaultLabel(f: SettingField) {
  const v = f.default === "" ? "kosong" : f.kind === "bool" ? (f.default === "true" ? "aktif" : "mati") : f.default
  return f.default_source === "env" ? `${v} (dari env ${f.env})` : v
}
</script>

<template>
  <div v-if="!fields" class="grid gap-4">
    <Skeleton v-for="i in 3" :key="i" class="h-48 rounded-xl" />
  </div>
  <form v-else class="grid gap-4" @submit.prevent="save">
    <Card v-for="g in groups" :key="g.name">
      <CardHeader>
        <CardTitle>{{ g.name }}</CardTitle>
        <CardDescription v-if="g.name === 'Pencocokan wajah'">
          Foto dicari wajahnya, diluruskan, lalu dibandingkan. Uji dengan foto orang yang sama dan orang berbeda, lalu pilih ambang di antara kedua skor itu.
        </CardDescription>
      </CardHeader>
      <CardContent>
        <FieldGroup>
          <template v-for="(f, i) in g.items" :key="f.key">
            <FieldSeparator v-if="i > 0" />
            <Field orientation="responsive">
              <FieldContent>
                <FieldLabel :for="`set-${f.key}`" class="flex flex-wrap items-center gap-2">
                  {{ f.label }}
                  <Badge v-if="f.overridden" variant="secondary">
                    Diubah di panel
                  </Badge>
                </FieldLabel>
                <FieldDescription>
                  {{ f.description }}
                  <span class="block">
                    Nilai awal: {{ defaultLabel(f) }}<template v-if="f.updated_at">. Diubah {{ dateTime(f.updated_at) }}</template>.
                  </span>
                </FieldDescription>
              </FieldContent>
              <div class="flex items-center gap-2">
                <TimezonePicker v-if="f.kind === 'timezone'" :id="`set-${f.key}`" v-model="draft[f.key]!" />
                <div v-else-if="f.kind === 'bool'" class="flex h-9 w-full items-center sm:w-72">
                  <Switch
                    :id="`set-${f.key}`"
                    :model-value="draft[f.key] === 'true'"
                    @update:model-value="(v: boolean) => (draft[f.key] = v ? 'true' : 'false')"
                  />
                  <span class="text-muted-foreground ml-3 text-sm">{{ draft[f.key] === "true" ? "Aktif" : "Mati" }}</span>
                </div>
                <InputGroup v-else class="w-full sm:w-72">
                  <InputGroupInput
                    :id="`set-${f.key}`"
                    v-model="draft[f.key]"
                    :type="f.kind === 'list' ? 'text' : 'number'"
                    :min="f.kind === 'list' ? undefined : f.min"
                    :max="f.kind === 'list' ? undefined : f.max"
                    :step="f.kind === 'float' ? (f.step ?? 0.01) : f.kind === 'int' ? 1 : undefined"
                    :placeholder="f.kind === 'list' ? 'https://app.contoh.id' : undefined"
                  />
                  <InputGroupAddon v-if="f.unit" align="inline-end">
                    <InputGroupText>{{ f.unit }}</InputGroupText>
                  </InputGroupAddon>
                </InputGroup>
                <Tooltip v-if="f.overridden">
                  <TooltipTrigger as-child>
                    <Button
                      type="button"
                      variant="ghost"
                      size="icon"
                      :aria-label="`Kembalikan ${f.label} ke nilai awal`"
                      :disabled="resetting === f.key"
                      @click="reset(f)"
                    >
                      <RotateCcwIcon />
                    </Button>
                  </TooltipTrigger>
                  <TooltipContent>Kembalikan ke nilai awal</TooltipContent>
                </Tooltip>
                <div v-else class="size-9 shrink-0" />
              </div>
            </Field>
          </template>
        </FieldGroup>
      </CardContent>
    </Card>

    <div class="bg-background/95 supports-[backdrop-filter]:bg-background/80 sticky bottom-0 flex items-center justify-end gap-3 border-t py-3 backdrop-blur">
      <span class="text-muted-foreground text-sm">
        {{ changed.length ? `${changed.length} perubahan belum disimpan` : "Semua perubahan langsung berlaku tanpa restart." }}
      </span>
      <Button type="button" variant="outline" :disabled="!changed.length || saving" @click="load">
        Batalkan
      </Button>
      <Button type="submit" :disabled="!changed.length || saving">
        <LoaderCircleIcon v-if="saving" class="animate-spin" />
        <SaveIcon v-else />
        Simpan
      </Button>
    </div>
  </form>
</template>
