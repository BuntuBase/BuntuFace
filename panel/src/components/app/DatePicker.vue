<script setup lang="ts">
import type { DateValue } from "@internationalized/date"
import { getLocalTimeZone, today } from "@internationalized/date"
import { CalendarIcon, XIcon } from "@lucide/vue"
import { computed, ref } from "vue"
import { Button } from "@/components/ui/button"
import { Calendar } from "@/components/ui/calendar"
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover"

defineProps<{ id?: string, placeholder?: string }>()
const model = defineModel<DateValue | undefined>()
const open = ref(false)

const label = computed(() =>
  model.value
    ? new Intl.DateTimeFormat("id-ID", { dateStyle: "long" }).format(model.value.toDate(getLocalTimeZone()))
    : "",
)
const minDate = today(getLocalTimeZone()).add({ days: 1 })

function pick(v: DateValue | undefined) {
  model.value = v
  open.value = false
}
</script>

<template>
  <div class="flex gap-2">
    <Popover v-model:open="open">
      <PopoverTrigger as-child>
        <Button :id="id" variant="outline" class="flex-1 justify-start font-normal" :class="{ 'text-muted-foreground': !model }">
          <CalendarIcon />
          {{ label || placeholder || "Pilih tanggal" }}
        </Button>
      </PopoverTrigger>
      <PopoverContent class="w-auto p-0" align="start">
        <Calendar :model-value="model" :min-value="minDate" locale="id-ID" initial-focus @update:model-value="pick" />
      </PopoverContent>
    </Popover>
    <Button v-if="model" variant="ghost" size="icon" aria-label="Hapus tanggal" @click="model = undefined">
      <XIcon />
    </Button>
  </div>
</template>
