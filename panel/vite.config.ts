import { fileURLToPath, URL } from "node:url"
import tailwindcss from "@tailwindcss/vite"
import vue from "@vitejs/plugin-vue"
import { defineConfig } from "vite"

export default defineConfig({
  plugins: [vue(), tailwindcss()],
  resolve: {
    alias: {
      "@": fileURLToPath(new URL("./src", import.meta.url)),
    },
  },
  server: {
    proxy: {
      // Saat `npm run dev`, teruskan API ke server Go lokal.
      "/api": process.env.VITE_API_PROXY ?? "http://localhost:8000",
      "/v1": process.env.VITE_API_PROXY ?? "http://localhost:8000",
    },
  },
  build: {
    chunkSizeWarningLimit: 1500,
  },
})
