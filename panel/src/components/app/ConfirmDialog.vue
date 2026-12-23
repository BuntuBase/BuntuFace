<script setup lang="ts">
import { LoaderCircleIcon } from "@lucide/vue"
import { ref } from "vue"
import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@/components/ui/alert-dialog"
import { Button } from "@/components/ui/button"

const props = defineProps<{
  title: string
  description: string
  confirmLabel: string
  destructive?: boolean
  action: () => Promise<void>
}>()
const open = defineModel<boolean>("open", { default: false })
const busy = ref(false)

async function confirm() {
  busy.value = true
  try {
    await props.action()
    open.value = false
  }
  finally {
    busy.value = false
  }
}
</script>

<template>
  <AlertDialog v-model:open="open">
    <AlertDialogContent>
      <AlertDialogHeader>
        <AlertDialogTitle>{{ title }}</AlertDialogTitle>
        <AlertDialogDescription>{{ description }}</AlertDialogDescription>
      </AlertDialogHeader>
      <AlertDialogFooter>
        <AlertDialogCancel :disabled="busy">
          Batal
        </AlertDialogCancel>
        <Button :variant="destructive ? 'destructive' : 'default'" :disabled="busy" @click="confirm">
          <LoaderCircleIcon v-if="busy" class="animate-spin" />
          {{ confirmLabel }}
        </Button>
      </AlertDialogFooter>
    </AlertDialogContent>
  </AlertDialog>
</template>
