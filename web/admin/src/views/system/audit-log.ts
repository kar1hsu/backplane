import type { LogFilter } from '@/api/operationLog'

export function emptyLogFilter() {
  return {
    username: '', module: '', client_ip: '', success: undefined as LogFilter['success'],
    keyword: '', range: null as [Date, Date] | null,
  }
}

// The picker has second precision. A fractional end time would exclude
// records written later within the selected second.
function logTimestamp(value?: Date) {
  return value?.toISOString().replace(/\.\d{3}Z$/, 'Z')
}

export function logQuery(form: ReturnType<typeof emptyLogFilter>, configKey?: string): LogFilter {
  return {
    config_key: configKey || undefined,
    username: form.username.trim() || undefined,
    module: form.module.trim() || undefined,
    client_ip: form.client_ip.trim() || undefined,
    success: form.success || undefined,
    keyword: form.keyword.trim() || undefined,
    start_time: logTimestamp(form.range?.[0]),
    end_time: logTimestamp(form.range?.[1]),
  }
}

export function logDateRange(days: number, now = new Date()): [Date, Date] {
  const start = new Date(now)
  start.setDate(start.getDate() - days + 1)
  start.setHours(0, 0, 0, 0)
  const end = new Date(now)
  end.setHours(23, 59, 59, 0)
  return [start, end]
}

export function formatLogTime(value: string | null) {
  if (!value) return '—'
  return new Date(value).toLocaleString('zh-CN', {
    year: 'numeric', month: '2-digit', day: '2-digit',
    hour: '2-digit', minute: '2-digit', second: '2-digit', hour12: false,
  })
}

export function deviceName(agent: string) {
  if (!agent) return '—'
  const os = ['iPhone', 'iPad', 'Android', 'Windows', 'Macintosh', 'Linux'].find(name => agent.includes(name))
  const browser = /Edg(e|iOS|A)?\//.test(agent) ? 'Edge'
    : /Firefox|FxiOS/.test(agent) ? 'Firefox'
    : /Chrome|CriOS/.test(agent) ? 'Chrome'
    : agent.includes('Safari') ? 'Safari' : ''
  return [browser, os === 'Macintosh' ? 'macOS' : os].filter(Boolean).join(' · ') || agent
}

function empty(value: unknown): boolean {
  if (value == null || value === '') return true
  if (Array.isArray(value)) return value.length === 0
  return typeof value === 'object' && Object.values(value).every(empty)
}

function valueSize(value: unknown) {
  if (Array.isArray(value)) return value.length
  return value && typeof value === 'object' ? Object.keys(value).length : 1
}

// Captured JSON can contain a second JSON string inside body, or a plain
// text marker when capture was skipped. Keep both readable in the detail.
export function logParams(raw: string) {
  if (!raw) return null
  let value
  try { value = JSON.parse(raw) } catch { value = raw }
  if (typeof value?.body === 'string') {
    try { value.body = JSON.parse(value.body) } catch { /* Plain text. */ }
  }
  if (empty(value)) return null
  const summary = typeof value === 'object' && !Array.isArray(value)
    ? Object.entries(value).filter(([, item]) => !empty(item))
      .map(([key, item]) => `${key}：${valueSize(item)} 项`).join('，')
    : `${valueSize(value)} 项`
  return { summary, text: typeof value === 'string' ? value : JSON.stringify(value, null, 2) }
}
