import type { LogFilter } from '@/api/operationLog'

export function emptyLogFilter() {
  return {
    username: '', module: '', client_ip: '', success: undefined as LogFilter['success'],
    keyword: '', range: null as [string, string] | null,
  }
}

// The picker emits system wall times to the second. Admin applies the
// configured timezone, including the offset in effect on the selected day.
export function logQuery(form: ReturnType<typeof emptyLogFilter>, configKey?: string): LogFilter {
  return {
    config_key: configKey || undefined,
    username: form.username.trim() || undefined,
    module: form.module.trim() || undefined,
    client_ip: form.client_ip.trim() || undefined,
    success: form.success || undefined,
    keyword: form.keyword.trim() || undefined,
    start_time: form.range?.[0],
    end_time: form.range?.[1],
  }
}

export function logDateRange(days: number, now = new Date(), timeZone?: string): [Date, Date] {
  // Element Plus reads local calendar fields from shortcut Dates.
  const parts = new Intl.DateTimeFormat('en', {
    timeZone, year: 'numeric', month: 'numeric', day: 'numeric',
  }).formatToParts(now)
  const part = (name: string) => Number(parts.find(p => p.type === name)?.value)
  const start = new Date(part('year'), part('month') - 1, part('day'))
  const end = new Date(start)
  start.setDate(start.getDate() - days + 1)
  end.setHours(23, 59, 59, 0)
  return [start, end]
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
