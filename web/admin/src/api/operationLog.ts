import request, { type PageQuery, type PageResult } from '@/utils/request'

export interface OperationLogQuery extends PageQuery {
  username?: string
  module?: string
  client_ip?: string
  success?: 'true' | 'false' | '1' | '0'
  keyword?: string
  start_time?: string
  end_time?: string
}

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
}

export function getOperationLogList(params: OperationLogQuery, signal?: AbortSignal) {
  return request.get<PageResult<OperationLog>>('/admin/operation-logs', { params, signal })
}

export function getOperationLogById(id: number) {
  return request.get<OperationLog>(`/admin/operation-logs/${id}`)
}

export function deleteOperationLog(id: number) {
  return request.delete<null>(`/admin/operation-logs/${id}`)
}

export function clearOperationLogs() {
  return request.delete<null>('/admin/operation-logs')
}
