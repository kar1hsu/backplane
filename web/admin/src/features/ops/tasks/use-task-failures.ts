import { ref, shallowRef, watch } from 'vue'
import type { FailedTask, getFailedTasks, TaskQueue } from './api'

export function useTaskFailures(queues: () => TaskQueue[], active: () => boolean, fetchPage: typeof getFailedTasks) {
  const queue = ref('')
  const state = ref<FailedTask['state']>('retry')
  const page = ref(1)
  const pageSize = 20
  const total = ref(0)
  const rows = shallowRef<FailedTask[]>([])
  const error = ref('')
  const loading = ref(false)
  const reload = ref(0)

  watch([queues, active, queue, state, page, reload], async ([items, enabled, name, kind, current], previous, onCleanup) => {
    loading.value = false
    if (!enabled) return
    if (!items.length) {
      queue.value = ''
      rows.value = []
      total.value = 0
      error.value = ''
      return
    }
    if (!items.some(item => item.name === name)) {
      queue.value = (items.find(item => item[kind] > 0) ?? items[0]).name
      return
    }
    if (name !== previous[2] || kind !== previous[3]) {
      total.value = 0
      if (current !== 1) {
        page.value = 1
        return
      }
    }

    const request = new AbortController()
    onCleanup(() => request.abort())
    loading.value = true
    error.value = ''
    rows.value = []
    try {
      const { data } = await fetchPage({ queue: name, state: kind, page: current, page_size: pageSize }, request.signal)
      if (request.signal.aborted) return
      total.value = data.total
      // Tasks can leave the retry queue between page requests.
      const last = Math.max(1, Math.ceil(data.total / pageSize))
      if (current > last) {
        page.value = last
        return
      }
      rows.value = data.list ?? []
    } catch (cause) {
      if (!request.signal.aborted) error.value = cause instanceof Error ? cause.message : '失败任务加载失败'
    } finally {
      if (!request.signal.aborted) loading.value = false
    }
  }, { immediate: true })

  return { queue, state, page, pageSize, total, rows, error, loading, retry: () => { reload.value++ } }
}
