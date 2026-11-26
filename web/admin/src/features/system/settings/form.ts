import { isAxiosError } from 'axios'
import type { ConfigType, DictionaryItem } from './api'

export interface ConfigOption {
  label: string
  value: string
}

export function configOptions(raw: string): ConfigOption[] {
  try {
    // Quote numeric object fields before parsing so stored option values match Go's json.Number.
    // Match complete JSON strings first to leave labels and escaped quotes untouched.
    const source = raw.replace(/"(?:[^"\\]|\\.)*"|:[ \t\r\n]*(-?(?:0|[1-9]\d*)(?:\.\d+)?(?:[eE][+-]?\d+)?)/g,
      (token, number) => number === undefined ? token : ': "' + number + '"')
    const entries: unknown = JSON.parse(source)
    if (!Array.isArray(entries)) return []
    return entries.flatMap(entry => {
      if (typeof entry === 'string') return [{ label: entry, value: entry }]
      if (!entry || (typeof entry.value !== 'string' && typeof entry.value !== 'boolean')) return []
      const value = String(entry.value)
      const label = typeof entry.label === 'string' || typeof entry.label === 'boolean' ? String(entry.label) : value
      return [{ label, value }]
    })
  } catch {
    return []
  }
}

export function editorValue(type: ConfigType, value: string): string {
  if (type === 'bool') return value === 'true' || value === '1' ? 'true' : 'false'
  return value
}

export function validateValue(type: ConfigType, value: string, options: ConfigOption[]) {
  if (new TextEncoder().encode(value).length > 4096) return '配置值不能超过 4096 字节'
  if (type === 'int') {
    if (!/^[+-]?\d+$/.test(value)) return '请输入整数'
    const n = BigInt(value)
    if (n < -(2n ** 63n) || n >= 2n ** 63n) return '整数超出 64 位有符号整数范围'
  }
  if (type === 'float' && (!value.trim() || !Number.isFinite(Number(value))))
    return '请输入有效数字'
  if (type === 'bool' && value !== 'false' && value !== 'true') return '请选择布尔值'
  if (type === 'select' && !options.some(option => option.value === value)) return '请选择有效选项'
  if (type === 'json' && value !== '') {
    try { JSON.parse(value) } catch { return '请输入有效 JSON' }
  }
  return ''
}

export function validateItems(items: DictionaryItem[]) {
  const seen = new Set<string>()
  for (const [index, item] of items.entries()) {
    const prefix = `第 ${index + 1} 项`
    if (!item.value.trim() || item.value.trim() !== item.value || !item.label.trim())
      return prefix + '的值和显示标签必填，值不能包含首尾空格'
    if ([...item.value].length > 64 || [...item.label].length > 64) return prefix + '的值和显示标签最多 64 字'
    if (seen.has(item.value)) return prefix + '的值与其他项重复'
    if (!Number.isInteger(item.sort) || item.sort < 0 || item.sort > 9999) return prefix + '的排序须为 0–9999 的整数'
    seen.add(item.value)
  }
  return ''
}

export function messageOf(error: unknown) {
  if (isAxiosError(error) && typeof error.response?.data?.message === 'string') return error.response.data.message
  return error instanceof Error ? error.message : '请求失败，请重试'
}
