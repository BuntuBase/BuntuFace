<script setup lang="ts">
import { CheckIcon, CopyIcon, TriangleAlertIcon } from "@lucide/vue"
import { useClipboard } from "@vueuse/core"
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert"
import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import { InputGroup, InputGroupAddon, InputGroupButton, InputGroupInput } from "@/components/ui/input-group"

defineProps<{ secret: string, keyName: string }>()
const open = defineModel<boolean>("open", { default: false })
const { copy, copied } = useClipboard({ legacy: true })
</script>

<template>
  <Dialog v-model:open="open">
    <DialogContent class="sm:max-w-lg" @interact-outside.prevent>
      <DialogHeader>
        <DialogTitle>Simpan API key "{{ keyName }}"</DialogTitle>
        <DialogDescription>Key ini hanya ditampilkan sekali. Setelah dialog ditutup, key tidak bisa dilihat lagi.</DialogDescription>
      </DialogHeader>
      <InputGroup>
        <InputGroupInput :model-value="secret" readonly class="font-mono text-xs" @focus="(e: FocusEvent) => (e.target as HTMLInputElement).select()" />
        <InputGroupAddon align="inline-end">
          <InputGroupButton size="icon-xs" aria-label="Salin" @click="copy(secret)">
            <CheckIcon v-if="copied" />
            <CopyIcon v-else />
          </InputGroupButton>
        </InputGroupAddon>
      </InputGroup>
      <Alert>
        <TriangleAlertIcon />
        <AlertTitle>Simpan di tempat aman</AlertTitle>
        <AlertDescription>
          Kirim lewat header <code>X-API-Key</code>. Kalau key hilang, buat ulang dengan menu Rotasi key.
        </AlertDescription>
      </Alert>
      <DialogFooter>
        <Button @click="open = false">
          Sudah saya simpan
        </Button>
      </DialogFooter>
    </DialogContent>
  </Dialog>
</template>
