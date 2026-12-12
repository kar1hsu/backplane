import type { TaskExecution, TaskQueue, TaskWorker } from './api'

export const queueStatus = {
  running: { label: '监听中', type: 'success' },
  unserved: { label: '无消费者', type: 'danger' },
  idle: { label: '空闲', type: 'info' },
  paused: { label: '已暂停', type: 'warning' },
} as const

export const executionStatus = {
  success: { label: '成功', type: 'success' },
  skipped: { label: '跳过', type: 'info' },
  failed: { label: '失败', type: 'danger' },
} as const

export function workerStatus(status: string) {
  switch (status) {
    case 'active': return '在线'
    case 'stopped': return '已停止'
    case 'closed': return '已关闭'
    default: return status || '未知'
  }
}

export function taskSummary(queues: TaskQueue[], workers: TaskWorker[]) {
  const online = workers.filter(worker => worker.status === 'active')
  return {
    online: online.length,
    concurrency: online.reduce((sum, worker) => sum + worker.concurrency, 0),
    activeCount: queues.reduce((sum, queue) => sum + (queue.active ?? 0), 0),
    // A worker that has stopped taking jobs can still be finishing one.
    active: workers.flatMap(worker => (worker.active ?? []).map(task => ({ ...task, worker: worker.id }))),
    unserved: queues.filter(queue => queue.status === 'unserved').map(queue => queue.name),
  }
}

export function deletedCount(value: TaskExecution['deleted']) {
  return value == null ? '—' : value.toLocaleString('zh-CN') + ' 条'
}
