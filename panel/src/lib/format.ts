const nf = new Intl.NumberFormat("id-ID")
const dtf = new Intl.DateTimeFormat("id-ID", { dateStyle: "medium", timeStyle: "short" })
const df = new Intl.DateTimeFormat("id-ID", { day: "numeric", month: "short" })
const rtf = new Intl.RelativeTimeFormat("id-ID", { numeric: "auto" })

export const num = (n: number) => nf.format(n)

export const dateTime = (s: string | null | undefined) => (s ? dateTimeFmt(new Date(s)) : "—")
const dateTimeFmt = (d: Date) => dtf.format(d)

export const shortDate = (s: string) => df.format(new Date(`${s}T00:00:00`))

export function relative(s: string | null | undefined): string {
  if (!s)
    return "Belum pernah"
  const diff = (new Date(s).getTime() - Date.now()) / 1000
  const abs = Math.abs(diff)
  if (abs < 60)
    return rtf.format(Math.round(diff), "second")
  if (abs < 3600)
    return rtf.format(Math.round(diff / 60), "minute")
  if (abs < 86400)
    return rtf.format(Math.round(diff / 3600), "hour")
  return rtf.format(Math.round(diff / 86400), "day")
}

export const quotaLabel = (q: number) => (q === 0 ? "Tanpa batas" : num(q))
export const rateLabel = (r: number) => (r === 0 ? "Tanpa batas" : `${num(r)}/menit`)

export function percent(used: number, quota: number): number {
  if (quota <= 0)
    return 0
  return Math.min(100, Math.round((used / quota) * 100))
}

export function duration(seconds: number): string {
  const d = Math.floor(seconds / 86400)
  const h = Math.floor((seconds % 86400) / 3600)
  const m = Math.floor((seconds % 3600) / 60)
  if (d > 0)
    return `${d} hari ${h} jam`
  if (h > 0)
    return `${h} jam ${m} menit`
  return `${m} menit`
}

export function bytes(n: number): string {
  if (n < 1024)
    return `${n} B`
  if (n < 1024 * 1024)
    return `${(n / 1024).toFixed(1)} KB`
  return `${(n / 1024 / 1024).toFixed(1)} MB`
}
