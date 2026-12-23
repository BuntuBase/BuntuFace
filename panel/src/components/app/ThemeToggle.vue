<script setup lang="ts">
import { MonitorIcon, MoonIcon, SunIcon } from "@lucide/vue"
import { useColorMode } from "@vueuse/core"
import { Button } from "@/components/ui/button"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"

const mode = useColorMode()
</script>

<template>
  <DropdownMenu>
    <DropdownMenuTrigger as-child>
      <Button variant="ghost" size="icon" aria-label="Ganti tema">
        <SunIcon class="size-4 scale-100 rotate-0 transition-all dark:scale-0 dark:-rotate-90" />
        <MoonIcon class="absolute size-4 scale-0 rotate-90 transition-all dark:scale-100 dark:rotate-0" />
      </Button>
    </DropdownMenuTrigger>
    <DropdownMenuContent align="end">
      <DropdownMenuItem @click="mode = 'light'">
        <SunIcon /> Terang
      </DropdownMenuItem>
      <DropdownMenuItem @click="mode = 'dark'">
        <MoonIcon /> Gelap
      </DropdownMenuItem>
      <DropdownMenuItem @click="mode = 'auto'">
        <MonitorIcon /> Ikuti sistem
      </DropdownMenuItem>
    </DropdownMenuContent>
  </DropdownMenu>
</template>
