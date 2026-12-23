<script setup lang="ts">
import { CheckIcon, ChevronsUpDownIcon } from "@lucide/vue"
import { Button } from "@/components/ui/button"
import {
  Combobox,
  ComboboxAnchor,
  ComboboxEmpty,
  ComboboxGroup,
  ComboboxInput,
  ComboboxItem,
  ComboboxItemIndicator,
  ComboboxList,
  ComboboxTrigger,
} from "@/components/ui/combobox"

defineProps<{ id?: string }>()
const model = defineModel<string>({ required: true })

const common = ["Asia/Jakarta", "Asia/Makassar", "Asia/Jayapura", "UTC"]
const zones = (() => {
  const all = typeof Intl.supportedValuesOf === "function" ? Intl.supportedValuesOf("timeZone") : []
  return [...common, ...all.filter(z => !common.includes(z))]
})()
const label: Record<string, string> = {
  "Asia/Jakarta": "Asia/Jakarta (WIB)",
  "Asia/Makassar": "Asia/Makassar (WITA)",
  "Asia/Jayapura": "Asia/Jayapura (WIT)",
}
</script>

<template>
  <Combobox v-model="model">
    <ComboboxAnchor as-child>
      <ComboboxTrigger as-child>
        <Button :id="id" variant="outline" class="w-full justify-between font-normal sm:w-72">
          {{ label[model] ?? model }}
          <ChevronsUpDownIcon class="text-muted-foreground" />
        </Button>
      </ComboboxTrigger>
    </ComboboxAnchor>
    <ComboboxList class="w-72">
      <ComboboxInput placeholder="Cari zona waktu" :display-value="() => ''" />
      <ComboboxEmpty>Zona waktu tidak ditemukan.</ComboboxEmpty>
      <ComboboxGroup class="max-h-72 overflow-y-auto">
        <ComboboxItem v-for="z in zones" :key="z" :value="z">
          {{ label[z] ?? z }}
          <ComboboxItemIndicator>
            <CheckIcon />
          </ComboboxItemIndicator>
        </ComboboxItem>
      </ComboboxGroup>
    </ComboboxList>
  </Combobox>
</template>
