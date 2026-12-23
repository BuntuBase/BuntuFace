<script setup lang="ts">
import type { SidebarProps } from "@/components/ui/sidebar"
import {
  BookOpenIcon,
  ChevronsUpDownIcon,
  KeyRoundIcon,
  LayoutDashboardIcon,
  LogOutIcon,
  ScanFaceIcon,
  ScrollTextIcon,
  SettingsIcon,
} from "@lucide/vue"
import { computed } from "vue"
import { useRoute, useRouter } from "vue-router"
import { Avatar, AvatarFallback } from "@/components/ui/avatar"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import {
  Sidebar,
  SidebarContent,
  SidebarFooter,
  SidebarGroup,
  SidebarGroupContent,
  SidebarGroupLabel,
  SidebarHeader,
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
  useSidebar,
} from "@/components/ui/sidebar"
import { useAuth } from "@/lib/auth"

const props = defineProps<SidebarProps>()

const route = useRoute()
const router = useRouter()
const { admin, logout } = useAuth()
const { isMobile, setOpenMobile } = useSidebar()

const main = [
  { title: "Dashboard", to: "/", name: "dashboard", icon: LayoutDashboardIcon },
  { title: "API Keys", to: "/keys", name: "keys", icon: KeyRoundIcon },
  { title: "Log Request", to: "/logs", name: "logs", icon: ScrollTextIcon },
]
const secondary = [
  { title: "Dokumentasi API", to: "/docs", name: "docs", icon: BookOpenIcon },
  { title: "Pengaturan", to: "/settings", name: "settings", icon: SettingsIcon },
]

const initials = computed(() => {
  const source = admin.value?.name || admin.value?.email || "A"
  return source.slice(0, 2).toUpperCase()
})

function go(to: string) {
  router.push(to)
  if (isMobile.value)
    setOpenMobile(false)
}

function signOut() {
  logout()
  router.replace({ name: "login" })
}
</script>

<template>
  <Sidebar v-bind="props">
    <SidebarHeader>
      <SidebarMenu>
        <SidebarMenuItem>
          <SidebarMenuButton size="lg" as-child>
            <RouterLink to="/">
              <div class="bg-primary text-primary-foreground flex aspect-square size-8 items-center justify-center rounded-lg">
                <ScanFaceIcon class="size-4" />
              </div>
              <div class="grid flex-1 text-left text-sm leading-tight">
                <span class="truncate font-semibold">BuntuFace</span>
                <span class="text-muted-foreground truncate text-xs">Panel admin</span>
              </div>
            </RouterLink>
          </SidebarMenuButton>
        </SidebarMenuItem>
      </SidebarMenu>
    </SidebarHeader>

    <SidebarContent>
      <SidebarGroup>
        <SidebarGroupLabel>Kelola</SidebarGroupLabel>
        <SidebarGroupContent>
          <SidebarMenu>
            <SidebarMenuItem v-for="item in main" :key="item.name">
              <SidebarMenuButton :is-active="route.name === item.name" :tooltip="item.title" @click="go(item.to)">
                <component :is="item.icon" />
                <span>{{ item.title }}</span>
              </SidebarMenuButton>
            </SidebarMenuItem>
          </SidebarMenu>
        </SidebarGroupContent>
      </SidebarGroup>
      <SidebarGroup class="mt-auto">
        <SidebarGroupContent>
          <SidebarMenu>
            <SidebarMenuItem v-for="item in secondary" :key="item.name">
              <SidebarMenuButton size="sm" :is-active="route.name === item.name" @click="go(item.to)">
                <component :is="item.icon" />
                <span>{{ item.title }}</span>
              </SidebarMenuButton>
            </SidebarMenuItem>
          </SidebarMenu>
        </SidebarGroupContent>
      </SidebarGroup>
    </SidebarContent>

    <SidebarFooter>
      <SidebarMenu>
        <SidebarMenuItem>
          <DropdownMenu>
            <DropdownMenuTrigger as-child>
              <SidebarMenuButton size="lg" class="data-[state=open]:bg-sidebar-accent data-[state=open]:text-sidebar-accent-foreground">
                <Avatar class="size-8 rounded-lg">
                  <AvatarFallback class="rounded-lg">
                    {{ initials }}
                  </AvatarFallback>
                </Avatar>
                <div class="grid flex-1 text-left text-sm leading-tight">
                  <span class="truncate font-medium">{{ admin?.name || "Admin" }}</span>
                  <span class="text-muted-foreground truncate text-xs">{{ admin?.email }}</span>
                </div>
                <ChevronsUpDownIcon class="ml-auto size-4" />
              </SidebarMenuButton>
            </DropdownMenuTrigger>
            <DropdownMenuContent
              class="w-(--reka-dropdown-menu-trigger-width) min-w-56 rounded-lg"
              :side="isMobile ? 'bottom' : 'right'"
              align="end"
              :side-offset="4"
            >
              <DropdownMenuLabel class="font-normal">
                <div class="grid text-sm leading-tight">
                  <span class="truncate font-medium">{{ admin?.name || "Admin" }}</span>
                  <span class="text-muted-foreground truncate text-xs">{{ admin?.email }}</span>
                </div>
              </DropdownMenuLabel>
              <DropdownMenuSeparator />
              <DropdownMenuItem @click="go('/settings')">
                <SettingsIcon /> Pengaturan akun
              </DropdownMenuItem>
              <DropdownMenuItem variant="destructive" @click="signOut">
                <LogOutIcon /> Keluar
              </DropdownMenuItem>
            </DropdownMenuContent>
          </DropdownMenu>
        </SidebarMenuItem>
      </SidebarMenu>
    </SidebarFooter>
  </Sidebar>
</template>
