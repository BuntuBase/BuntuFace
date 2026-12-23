import { createRouter, createWebHistory } from "vue-router"
import { useAuth } from "@/lib/auth"

const router = createRouter({
  history: createWebHistory(),
  routes: [
    { path: "/login", name: "login", component: () => import("@/pages/LoginPage.vue"), meta: { public: true } },
    {
      path: "/",
      component: () => import("@/layouts/AdminLayout.vue"),
      children: [
        { path: "", name: "dashboard", component: () => import("@/pages/DashboardPage.vue"), meta: { title: "Dashboard" } },
        { path: "keys", name: "keys", component: () => import("@/pages/KeysPage.vue"), meta: { title: "API Keys" } },
        { path: "logs", name: "logs", component: () => import("@/pages/LogsPage.vue"), meta: { title: "Log Request" } },
        { path: "docs", name: "docs", component: () => import("@/pages/DocsPage.vue"), meta: { title: "Dokumentasi API" } },
        { path: "settings", name: "settings", component: () => import("@/pages/SettingsPage.vue"), meta: { title: "Pengaturan" } },
      ],
    },
    { path: "/:pathMatch(.*)*", redirect: "/" },
  ],
})

router.beforeEach((to) => {
  const { isLoggedIn } = useAuth()
  if (!to.meta.public && !isLoggedIn.value)
    return { name: "login", query: to.fullPath !== "/" ? { redirect: to.fullPath } : {} }
  if (to.name === "login" && isLoggedIn.value)
    return { name: "dashboard" }
})

router.afterEach((to) => {
  document.title = to.meta.title ? `${to.meta.title} · BuntuFace Admin` : "BuntuFace Admin"
})

export default router
