import { isAxiosError } from 'axios'
import type { ConfigType, DictionaryItem } from './api'

export interface ConfigOption {
  label: string
  value: string
  numberSource?: string
}

export function configOptions(raw: string): ConfigOption[] {
  try {
    // Quote numeric object fields before parsing so stored option values match Go's json.Number.
    // Match complete JSON strings first to leave labels and escaped quotes untouched.
    const source = raw.replace(/"(?:[^"\\]|\\.)*"|:[ \t\r\n]*(-?(?:0|[1-9]\d*)(?:\.\d+)?(?:[eE][+-]?\d+)?)/g,
      (token, number) => number === undefined ? token : ': "' + number + '"')
    const exact: unknown = JSON.parse(source)
    const original: unknown = JSON.parse(raw)
    if (!Array.isArray(exact) || !Array.isArray(original)) return []
    return exact.flatMap((entry, index) => {
      if (typeof entry === 'string') return [{ label: entry, value: entry }]
      if (!entry || (typeof entry.value !== 'string' && typeof entry.value !== 'boolean')) return []
      const value = String(entry.value)
      const label = typeof entry.label === 'string' || typeof entry.label === 'boolean' ? String(entry.label) : value
      return [typeof original[index]?.value === 'number'
        ? { label, value, numberSource: value }
        : { label, value }]
    })
  } catch {
    return []
  }
}

function legacyNumberValue(value: number): string | undefined {
  if (!Number.isFinite(value)) return undefined
  if (Object.is(value, -0)) return '-0'
  // Match the old Go float64 formatter's decimal and exponent notation.
  const [significand, power] = value.toExponential().split('e')
  const exponent = Number(power)
  if (exponent >= -4 && exponent < 6) return String(value)
  return significand + 'e' + (exponent < 0 ? '-' : '+') + String(Math.abs(exponent)).padStart(2, '0')
}

function legacyNumberOption(options: ConfigOption[], storedValue: string): ConfigOption | undefined {
  if (options.some(option => option.value === storedValue)) return
  const matches = options.filter(option =>
    option.numberSource === option.value && legacyNumberValue(Number(option.value)) === storedValue)
  return matches.length === 1 ? matches[0] : undefined
}

export function optionsForStoredValue(options: ConfigOption[], storedValue: string, previous = options): ConfigOption[] {
  const match = legacyNumberOption(options, storedValue)
  if (!match || (previous !== options && legacyNumberOption(previous, storedValue)?.value !== match.value)) return options
  return options.map(option => option === match ? { ...option, value: storedValue } : option)
}

export function serializeConfigOptions(options: ConfigOption[]): string {
  const entries = options.map(({ label, value, numberSource }) => {
    const storedValue = numberSource === value ? value : JSON.stringify(value)
    return `{"value":${storedValue},"label":${JSON.stringify(label || value)}}`
  })
  return '[' + entries.join(',') + ']'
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
