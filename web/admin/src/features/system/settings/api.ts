import request from '@/utils/request'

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
  revision?: number
}
export interface ConfigChange {
  key: string
  value: string
  revision?: number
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
export const listConfigDictionaries = () => request.get<ConfigDictionary[]>(`${configs}/dictionaries`)
export const listConfigs = () => request.get<ConfigRecord[]>(configs)
export const createConfig = (body: ConfigFields & { key: string }) => request.post(configs, body)
export const updateConfig = (id: number, body: ConfigFields & { revision?: number }) =>
  request.put(`${configs}/${id}`, body)
export const batchUpdateConfigs = (items: ConfigChange[]) => request.put(configs, { items })
export const deleteConfig = (record: ConfigRecord) =>
  request.delete(`${configs}/${record.id}`, { params: { revision: record.revision } })
export const refreshConfig = (key?: string) => request.post(`${configs}/refresh`, null, { params: { key } })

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
}
export interface DictionaryQuery {
  page: number
  page_size: number
  keyword?: string
  enabled?: boolean
}
type DictionaryBody = DictionaryFields & { items: DictionaryItem[] }
const dictionaries = '/admin/dictionaries'
export const listDictionaries = (params: DictionaryQuery) =>
  request.get<{ list: DictionaryRecord[]; total: number }>(dictionaries, { params })
export const getDictionary = (id: number) => request.get<DictionaryDetail>(`${dictionaries}/${id}`)
export const createDictionary = (body: DictionaryBody & { code: string }) =>
  request.post<DictionaryDetail>(dictionaries, body)
export const updateDictionary = (record: DictionaryRecord, body: DictionaryBody) =>
  request.put<DictionaryDetail>(`${dictionaries}/${record.id}`, { ...body, revision: record.revision })
export const deleteDictionary = (record: DictionaryRecord) =>
  request.delete(`${dictionaries}/${record.id}`, { params: { revision: record.revision } })
