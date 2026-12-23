<script setup lang="ts">
import type { Admin } from "@/types"
import { LoaderCircleIcon, ScanFaceIcon } from "@lucide/vue"
import { ref } from "vue"
import { useRoute, useRouter } from "vue-router"
import ThemeToggle from "@/components/app/ThemeToggle.vue"
import { Alert, AlertDescription } from "@/components/ui/alert"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { api, errorMessage } from "@/lib/api"
import { useAuth } from "@/lib/auth"

const router = useRouter()
const route = useRoute()
const { setSession } = useAuth()

const email = ref("")
const password = ref("")
const loading = ref(false)
const error = ref("")

async function submit() {
  loading.value = true
  error.value = ""
  try {
    const res = await api.post<{ token: string, admin: Admin }>("/auth/login", {
      email: email.value,
      password: password.value,
    })
    setSession(res.token, res.admin)
    const redirect = typeof route.query.redirect === "string" && route.query.redirect.startsWith("/") ? route.query.redirect : "/"
    router.replace(redirect)
  }
  catch (e) {
    error.value = errorMessage(e)
  }
  finally {
    loading.value = false
  }
}
</script>

<template>
  <div class="bg-muted relative flex min-h-svh flex-col items-center justify-center gap-6 p-6 md:p-10">
    <div class="absolute top-4 right-4">
      <ThemeToggle />
    </div>
    <div class="flex w-full max-w-sm flex-col gap-6">
      <div class="flex items-center gap-2 self-center font-medium">
        <div class="bg-primary text-primary-foreground flex size-7 items-center justify-center rounded-md">
          <ScanFaceIcon class="size-4" />
        </div>
        BuntuFace
      </div>
      <Card>
        <CardHeader class="text-center">
          <CardTitle class="text-xl">
            Masuk panel admin
          </CardTitle>
          <CardDescription>Khusus admin. Gunakan email dan password admin.</CardDescription>
        </CardHeader>
        <CardContent>
          <form class="grid gap-5" @submit.prevent="submit">
            <Alert v-if="error" variant="destructive">
              <AlertDescription>{{ error }}</AlertDescription>
            </Alert>
            <div class="grid gap-2">
              <Label for="email">Email</Label>
              <Input id="email" v-model="email" type="email" autocomplete="username" placeholder="admin@buntuface.local" required />
            </div>
            <div class="grid gap-2">
              <Label for="password">Password</Label>
              <Input id="password" v-model="password" type="password" autocomplete="current-password" required />
            </div>
            <Button type="submit" class="w-full" :disabled="loading">
              <LoaderCircleIcon v-if="loading" class="animate-spin" />
              Masuk
            </Button>
          </form>
        </CardContent>
      </Card>
    </div>
  </div>
</template>
