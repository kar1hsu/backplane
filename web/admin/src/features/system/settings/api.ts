import request, { type PageQuery, type PageResult } from '@/utils/request'

export const configTypes = ['string', 'int', 'float', 'bool', 'text', 'json', 'select'] as const
export type ConfigType = (typeof configTypes)[number]

export interface ConfigFields {
  name: string
  group: string
  type: ConfigType
  value: string
  dictionary_id: number | null
  remark: string
  sort: number
  enabled: boolean
}
export interface ConfigRecord extends ConfigFields {
  id: number
  key: string
  builtin: boolean
  editable: boolean
  revision: number
  cache_status: CacheStatus
}

export type CacheStatus = 'synced' | 'pending' | 'unknown'
export type ConfigWriteResult = { cache_status: 'pending' } | null
export interface ConfigTemplate {
  key: string
  name: string
  group: string
  type: ConfigType
  default_value: string
  fallback: string
  service: string
  effective_at: string
  remark: string
  cache_status: CacheStatus
}
export interface ConfigOverview {
  list: ConfigRecord[]
  templates: ConfigTemplate[]
  cache_available: boolean
  orphan_count: number
}
export interface ConfigChange {
  id: number
  key: string
  value: string
  revision: number
}

export type ConfigOption = Pick<DictionaryItem, 'value' | 'label'>
export interface ConfigDictionary {
  id: number
  code: string
  name: string
  items: ConfigOption[]
}

export const configTypeLabel = (type: ConfigType) => type === 'select' ? '字典单选' : type

const configs = '/admin/configs'
const inlineError = { suppressErrorToast: true }
export const listConfigDictionaries = () => request.get<ConfigDictionary[]>(`${configs}/dictionaries`, inlineError)
export const listConfigs = () => request.get<ConfigOverview>(configs, { ...inlineError, params: { view: 'overview' } })
export const createConfig = (body: ConfigFields & { key: string }) => request.post<ConfigWriteResult>(configs, body, inlineError)
export const updateConfig = (id: number, body: ConfigFields & { revision: number }) =>
  request.put<ConfigWriteResult>(`${configs}/${id}`, body, inlineError)
export const batchUpdateConfigs = (items: ConfigChange[]) => request.put<ConfigWriteResult>(configs, { items }, inlineError)
export const deleteConfig = (record: ConfigRecord) =>
  request.delete<ConfigWriteResult>(`${configs}/${record.id}`, { params: { revision: record.revision } })
export const refreshConfig = (key?: string) => request.post<null>(`${configs}/refresh`, null, { params: { key } })

export interface DictionaryItem {
  value: string
  label: string
  sort: number
  enabled: boolean
}
export interface DictionaryFields {
  name: string
  description: string
  enabled: boolean
}
export interface DictionaryRecord extends DictionaryFields {
  id: number
  code: string
  revision: number
  item_count: number
}
export interface DictionaryDetail {
  record: DictionaryRecord
  items: DictionaryItem[]
  references?: {
    total: number
    item_counts: Record<string, number>
    configs: { name: string; key: string; enabled: boolean; item?: string }[] | null
  }
}
export interface DictionaryQuery extends PageQuery {
  keyword?: string
  enabled?: boolean
}
type DictionaryBody = DictionaryFields & { items: DictionaryItem[] }
const dictionaries = '/admin/dictionaries'
export const listDictionaries = (params: DictionaryQuery) =>
  request.get<PageResult<DictionaryRecord>>(dictionaries, { ...inlineError, params })
export const getDictionary = (id: number) => request.get<DictionaryDetail>(`${dictionaries}/${id}`, inlineError)
export const createDictionary = (body: DictionaryBody & { code: string }) =>
  request.post<DictionaryDetail>(dictionaries, body, inlineError)
export const updateDictionary = (record: DictionaryRecord, body: DictionaryBody) =>
  request.put<DictionaryDetail>(`${dictionaries}/${record.id}`, { ...body, revision: record.revision }, inlineError)
export const deleteDictionary = (record: DictionaryRecord) =>
  request.delete<null>(`${dictionaries}/${record.id}`, { params: { revision: record.revision } })
