import type { Admin } from "@/types"
import { useStorage } from "@vueuse/core"
import { computed, ref } from "vue"

const token = useStorage<string>("bf-admin-token", "")
const admin = ref<Admin | null>(null)

export function useAuth() {
  return {
    token,
    admin,
    isLoggedIn: computed(() => token.value !== ""),
    setSession(newToken: string, who: Admin) {
      token.value = newToken
      admin.value = who
    },
    logout() {
      token.value = ""
      admin.value = null
    },
  }
}
