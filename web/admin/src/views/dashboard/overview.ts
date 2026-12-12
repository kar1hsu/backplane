import { onScopeDispose, ref, shallowRef } from 'vue'
import type { DashboardSnapshot } from '@/api/dashboard'
import type { MenuNode } from '@/api/menu'
import type { RoleRecord } from '@/api/role'

type Can = (permission: string) => boolean

export function enabledRoleNames(roles?: RoleRecord[] | null) {
  return roles?.filter(role => role.status === 1).map(role => role.name).join('、') || ''
}

export function dashboardMenus(tree: MenuNode[], can: Can) {
  const pages = new Map<string, MenuNode>()
  function visit(items: MenuNode[]) {
    for (const menu of items) {
      if (menu.status !== 1 || menu.visible !== 1) continue
      if (menu.children?.length) {
        visit(menu.children)
        continue
      }
      if (menu.type !== 1 || (menu.permission && !can(menu.permission))) continue
      const path = menu.path
      if (!path.startsWith('/') || path.startsWith('//') || ['/', '/dashboard', '/login'].includes(path)) continue
      if (!pages.has(path)) pages.set(path, menu)
    }
  }
  visit(tree)
  return pages
}

// An omitted section is hidden. A failed query stays visible as unavailable,
// even if a partial response also contains default-valued fields.
export function dashboardSections(data: DashboardSnapshot | undefined, can: Can) {
  function section<K extends 'operations' | 'tasks' | 'logins'>(key: K, permission: string) {
    if (!data || !can(permission)) return undefined
    return data.unavailable.includes(key) ? null : data[key]
  }
  return {
    dependencies: can('ops:task:read') ? data?.dependencies : undefined,
    tasks: section('tasks', 'ops:task:read'),
    operations: section('operations', 'system:operlog:list'),
    logins: section('logins', 'system:loginlog:list'),
  }
}

export function serviceStatus(name: string, value?: 'up' | 'down' | number) {
  if (value === 'up') return { name, text: '正常', tone: 'healthy' }
  if (value === 'down') return { name, text: '不可用', tone: 'danger' }
  if (value === 0) return { name, text: '暂无在线实例', tone: 'warning' }
  if (typeof value === 'number') return { name, text: value + ' 个在线', tone: 'healthy' }
  return { name, text: '无法确认', tone: 'unknown' }
}

export function useDashboard(request: (signal: AbortSignal) => Promise<{ data: DashboardSnapshot }>) {
  const snapshot = shallowRef<DashboardSnapshot>()
  const loading = ref(false)
  const error = ref('')
  let current: AbortController | undefined

  function clear() {
    current?.abort()
    current = undefined
    snapshot.value = undefined
    error.value = ''
    loading.value = false
  }

  async function refresh() {
    clear()
    const controller = new AbortController()
    current = controller
    loading.value = true
    try {
      const { data } = await request(controller.signal)
      if (controller.signal.aborted) return
      if (!data || !Array.isArray(data.unavailable)) {
        error.value = '概览数据格式有误，请重新加载'
        return
      }
      snapshot.value = data
    } catch {
      if (!controller.signal.aborted) error.value = '暂时无法获取系统概览，请稍后重试'
    } finally {
      if (current === controller) {
        current = undefined
        loading.value = false
      }
    }
  }

  onScopeDispose(clear)
  return { snapshot, loading, error, refresh, clear }
}
