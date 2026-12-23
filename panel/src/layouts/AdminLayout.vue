<script setup lang="ts">
import type { Admin } from "@/types"
import { onMounted } from "vue"
import { useRoute } from "vue-router"
import AppSidebar from "@/components/app/AppSidebar.vue"
import ThemeToggle from "@/components/app/ThemeToggle.vue"
import { Separator } from "@/components/ui/separator"
import { SidebarInset, SidebarProvider, SidebarTrigger } from "@/components/ui/sidebar"
import { api } from "@/lib/api"
import { useAuth } from "@/lib/auth"

const route = useRoute()
const { admin } = useAuth()

onMounted(async () => {
  if (!admin.value) {
    try {
      admin.value = await api.get<Admin>("/auth/me")
    }
    catch {
      // api.ts sudah mengarahkan ke halaman login kalau sesi habis.
    }
  }
})
</script>

<template>
  <SidebarProvider
    :style="{
      '--sidebar-width': 'calc(var(--spacing) * 64)',
      '--header-height': 'calc(var(--spacing) * 12)',
    }"
  >
    <AppSidebar variant="inset" />
    <SidebarInset>
      <header class="flex h-(--header-height) shrink-0 items-center gap-2 border-b">
        <div class="flex w-full items-center gap-1 px-4 lg:gap-2 lg:px-6">
          <SidebarTrigger class="-ml-1" />
          <Separator orientation="vertical" class="mx-2 data-[orientation=vertical]:h-4" />
          <h1 class="text-base font-medium">
            {{ route.meta.title }}
          </h1>
          <div class="ml-auto flex items-center gap-2">
            <ThemeToggle />
          </div>
        </div>
      </header>
      <main class="@container/main flex flex-1 flex-col gap-4 p-4 md:gap-6 md:p-6">
        <RouterView />
      </main>
    </SidebarInset>
  </SidebarProvider>
</template>
