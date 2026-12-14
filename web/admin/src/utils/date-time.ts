export function formatDateTime(value: string | null, timeZone: string | undefined) {
  if (!value) return '—'
  const date = new Date(value)
  if (!Number.isFinite(date.getTime())) return '—'
  if (!timeZone) return value
  try {
    return date.toLocaleString('zh-CN', {
      timeZone, year: 'numeric', month: '2-digit', day: '2-digit',
      hour: '2-digit', minute: '2-digit', second: '2-digit', hourCycle: 'h23',
    })
  } catch {
    // A server timezone name may be unavailable in the browser.
    return value
  }
}
