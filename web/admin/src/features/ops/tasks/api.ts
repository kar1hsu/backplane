import request, { type PageResult } from '@/utils/request'

export interface TaskSchedule {
  name: string
  type: string
  cron: string
  queue: string
  timezone: string
  next_run: string
  last_dispatched_at: string | null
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
  consumers: number
  status: 'paused' | 'unserved' | 'idle' | 'running'
}
export interface TaskWorker {
  id: string
  host: string
  pid: number
  concurrency: number
  status: string
  started_at: string
  queues: string[]
  active: { id: string; type: string; queue: string; started_at: string }[]
}
export interface TaskExecution {
  id: string
  type: string
  queue: string
  status: 'success' | 'failed' | 'skipped'
  reason: string
  started_at: string
  finished_at: string
  duration_ms: number
  deleted: number | null
  retried: number
}
export interface TaskOverview {
  timezone: string
  as_of: string
  scheduler_heartbeat_at: string | null
  schedulers: { id: string; heartbeat_at: string }[]
  schedules: TaskSchedule[]
  queues: TaskQueue[]
  workers: TaskWorker[]
  executions: TaskExecution[]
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
export const getTasks = (signal?: AbortSignal) =>
  request.get<TaskOverview>('/admin/tasks', { signal, suppressErrorToast: true })
export const getFailedTasks = (params: { queue: string; state: FailedTask['state']; page: number; page_size: number }, signal?: AbortSignal) =>
  request.get<PageResult<FailedTask>>('/admin/tasks/failures', { params, signal, suppressErrorToast: true })
