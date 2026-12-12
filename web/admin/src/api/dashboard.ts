import request from '@/utils/request'
import type { OperationLog } from './operationLog'

export interface DashboardSnapshot {
  as_of: string
  timezone: string
  dependencies?: { database: 'up' | 'down'; redis: 'up' | 'down' }
  tasks?: {
    workers: number
    schedulers: number
    pending: number
    active: number
    retry: number
    archived: number
    unserved: number
  }
  operations?: { total: number; failed: number }
  logins?: Pick<OperationLog, 'username' | 'client_ip' | 'created_at' | 'success'>[]
  unavailable: string[]
}

export function getDashboard(signal: AbortSignal) {
  return request.get<DashboardSnapshot>('/admin/dashboard', { signal, suppressErrorToast: true })
}
