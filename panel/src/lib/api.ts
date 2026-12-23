import { useAuth } from "@/lib/auth"
import router from "@/router"

export class ApiError extends Error {
  constructor(public status: number, public code: string, message: string) {
    super(message)
  }
}

type Query = Record<string, string | number | undefined | null>

async function request<T>(method: string, path: string, body?: unknown, query?: Query): Promise<T> {
  const { token, logout } = useAuth()
  let url = `/api/admin${path}`
  if (query) {
    const params = new URLSearchParams()
    for (const [k, v] of Object.entries(query)) {
      if (v !== undefined && v !== null && v !== "")
        params.set(k, String(v))
    }
    const qs = params.toString()
    if (qs)
      url += `?${qs}`
  }
  const headers: Record<string, string> = { Accept: "application/json" }
  if (body !== undefined)
    headers["Content-Type"] = "application/json"
  if (token.value)
    headers.Authorization = `Bearer ${token.value}`

  let res: Response
  try {
    res = await fetch(url, { method, headers, body: body === undefined ? undefined : JSON.stringify(body) })
  }
  catch {
    throw new ApiError(0, "network", "Tidak bisa menghubungi server")
  }
  const data = await res.json().catch(() => null)
  if (!res.ok) {
    const err = data?.error ?? {}
    if (res.status === 401 && path !== "/auth/login") {
      logout()
      router.replace({ name: "login", query: { redirect: router.currentRoute.value.fullPath } })
    }
    throw new ApiError(res.status, err.code ?? "error", err.message ?? `Permintaan gagal (${res.status})`)
  }
  return data as T
}

export const api = {
  get: <T>(path: string, query?: Query) => request<T>("GET", path, undefined, query),
  post: <T>(path: string, body?: unknown) => request<T>("POST", path, body ?? {}),
  patch: <T>(path: string, body: unknown) => request<T>("PATCH", path, body),
  del: <T>(path: string) => request<T>("DELETE", path),
}

export function errorMessage(e: unknown): string {
  return e instanceof Error ? e.message : String(e)
}
