import request, { type PageQuery, type PageResult } from '@/utils/request'

export type LogKind = 'operation' | 'login'
const logPaths = { operation: '/admin/operation-logs', login: '/admin/login-logs' }

export interface LogFilter {
  config_key?: string
  username?: string
  module?: string
  client_ip?: string
  success?: 'true' | 'false' | '1' | '0'
  keyword?: string
  start_time?: string
  end_time?: string
}

export type OperationLogQuery = LogFilter & PageQuery

export interface OperationLog {
  id: number
  trace_id: string
  user_id: number
  username: string
  role_codes: string
  module: string
  action: string
  method: string
  route: string
  path: string
  target_id: string
  req_params: string
  resp_params: string
  status: number
  biz_code: number
  success: boolean
  error_msg: string
  client_ip: string
  user_agent: string
  latency_ms: number
  created_at: string
  updated_at: string
  changes?: { field: string; before: string; after: string }[]
}

export interface RetentionPreview {
  enabled: boolean
  days: number
  cutoff: string | null
  count: number
}

export function getLogList(kind: LogKind, params: OperationLogQuery, signal?: AbortSignal) {
  return request.get<PageResult<OperationLog> & { timezone: string }>(logPaths[kind], { params, signal })
}

export function getLogById(kind: LogKind, id: number, signal?: AbortSignal) {
  return request.get<OperationLog>(`${logPaths[kind]}/${id}`, { signal })
}

export function exportLogs(kind: LogKind, params: LogFilter, signal?: AbortSignal) {
  return request.getCSV(`${logPaths[kind]}/export/csv`, { params, signal, timeout: 180000 })
}

export function previewLogRetention(days?: number, signal?: AbortSignal) {
  return request.get<RetentionPreview>('/admin/operation-logs/retention/preview', { params: { days }, signal })
}

export function deleteOperationLog(id: number) {
  return request.delete<null>(`/admin/operation-logs/${id}`)
}

export function clearOperationLogs() {
  return request.delete<null>('/admin/operation-logs')
}
