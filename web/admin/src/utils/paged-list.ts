import { onScopeDispose, ref, shallowRef } from 'vue'
import type { ApiResponse, PageQuery, PageResult } from './api-client'

export function usePagedList<T>(fetchPage: (query: PageQuery, signal: AbortSignal) => Promise<ApiResponse<PageResult<T>>>) {
  const page = ref(1)
  const pageSize = ref(10)
  const tableData = shallowRef<T[]>([])
  const total = ref(0)
  const loading = ref(false)
  let pending: AbortController | undefined
  let requested: PageQuery | undefined
  let displayed: PageQuery = { page: page.value, page_size: pageSize.value }

  async function fetchData(nextPage = page.value, nextPageSize = pageSize.value) {
    page.value = nextPage
    pageSize.value = nextPageSize
    requested = { page: nextPage, page_size: nextPageSize }

    pending?.abort()
    const request = new AbortController()
    pending = request
    loading.value = true
    try {
      const { data } = await fetchPage(requested, request.signal)
      if (request.signal.aborted) return
      tableData.value = data.list ?? []
      total.value = data.total
      displayed = requested
    } catch {
      if (request.signal.aborted) return
      // Restore the controls to match the rows. Ignore the pager's resulting
      // change event, but allow the failed request to be retried immediately.
      requested = nextPage === displayed.page && nextPageSize === displayed.page_size ? undefined : displayed
      page.value = displayed.page
      pageSize.value = displayed.page_size
    } finally {
      if (request === pending) {
        pending = undefined
        loading.value = false
      }
    }
  }

  function changePage(nextPage: number, nextPageSize: number) {
    // The pager also emits after a search or refresh changes the bound page.
    if (requested?.page === nextPage && requested.page_size === nextPageSize) return
    return fetchData(nextPage, nextPageSize)
  }

  onScopeDispose(() => pending?.abort())

  return { page, pageSize, tableData, total, loading, fetchData, changePage }
}
