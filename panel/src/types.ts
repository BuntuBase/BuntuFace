export interface Admin {
  id: number
  email: string
  name: string
  created_at: string
  last_login_at: string | null
}

export interface ApiKey {
  id: number
  name: string
  prefix: string
  rate_limit_per_minute: number
  monthly_quota: number
  active: boolean
  note: string
  expires_at: string | null
  last_used_at: string | null
  created_at: string
  updated_at: string
  used_this_period: number
}

export interface KeyWithSecret {
  key: ApiKey
  secret: string
}

export interface Summary {
  total: number
  success: number
  errors: number
  rate_limited: number
  quota_blocked: number
  unauthorized: number
  avg_latency_ms: number
  p95_latency_ms: number
}

export interface DayPoint {
  date: string
  success: number
  errors: number
  rate_limited: number
}

export interface EndpointStat {
  endpoint: string
  total: number
  success: number
  avg_latency_ms: number
}

export interface TopKey {
  id: number
  name: string
  prefix: string
  total: number
  errors: number
  monthly_quota: number
  used_this_period: number
}

export interface Stats {
  days: number
  timezone: string
  summary: Summary
  today: Summary
  series: DayPoint[]
  endpoints: EndpointStat[]
  top_keys: TopKey[]
  keys_total: number
  keys_active: number
  quota_used_this_period: number
}

export interface LogEntry {
  id: number
  api_key_id: number | null
  key_name: string | null
  key_prefix: string | null
  endpoint: string
  status: number
  latency_ms: number
  ip: string
  error: string
  created_at: string
}

export interface LogPage {
  items: LogEntry[]
  total: number
  page: number
  page_size: number
}

export interface ModelInfo {
  path: string
  sha256: string
  size_bytes: number
  input_name: string
  input_shape: string
  output_name: string
  output_shape: string
  embedding_dim: number
  onnxruntime_version: string
  workers: number
  intra_op_threads: number
}

export interface SystemInfo {
  version: string
  go_version: string
  started_at: string
  uptime_seconds: number
  timezone: string
  match_threshold: number
  max_upload_mb: number
  default_rate_limit_per_minute: number
  default_monthly_quota: number
  log_retention_days: number
  logs_dropped: number
  model: ModelInfo
}

export interface SettingField {
  key: string
  env: string
  group: string
  label: string
  description: string
  kind: "float" | "int" | "timezone" | "list" | "bool"
  min: number
  max: number
  step?: number
  unit?: string
  value: string
  default: string
  default_source: "env" | "builtin"
  overridden: boolean
  updated_at?: string
}
