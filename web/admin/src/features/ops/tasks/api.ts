import request, { type PageResult } from '@/utils/request'

export interface TaskSchedule {
  name: string
  type: string
  cron: string
  queue: string
  timezone: string
  next_run: string
  retry_window_seconds: number
  retention_seconds: number
}
export interface TaskQueue {
  name: string
  pending: number
  active: number
  scheduled: number
  retry: number
  archived: number
  completed: number
  latency_seconds: number
  paused: boolean
}
export interface FailedTask {
  id: string
  type: string
  state: 'retry' | 'archived'
  retried: number
  max_retry: number
  last_error: string
  last_failed_at: string | null
  next_process_at: string | null
}
export const getTasks = () => request.get<{ schedules: TaskSchedule[]; queues: TaskQueue[] }>('/admin/tasks', { suppressErrorToast: true })
export const getFailedTasks = (params: { queue: string; state: 'retry' | 'archived'; page: number; page_size: number }) =>
  request.get<PageResult<FailedTask>>('/admin/tasks/failures', { params, suppressErrorToast: true })
