import request from '@/utils/request'

interface MenuFields {
  parent_id: number
  name: string
  path: string
  icon: string
  sort: number
  type: number
  permission: string
  visible: number
  status: number
}

export interface MenuAPI {
  id: number
  path: string
  method: string
  group: string
  description: string
  created_at: string
  updated_at: string
}

export interface MenuNode extends MenuFields {
  id: number
  revision: number
  apis?: MenuAPI[]
  children?: MenuNode[]
  created_at: string
  updated_at: string
}

export type CreateMenuBody = Partial<MenuFields> & Pick<MenuFields, 'name'> & { api_ids?: number[] }
export type UpdateMenuBody = Partial<MenuFields> & { revision: number; api_ids?: number[] }

export function getMenuTree() {
  return request.get<MenuNode[]>('/admin/menus/tree')
}

export function getMenuById(id: number, signal?: AbortSignal) {
  return request.get<MenuNode>(`/admin/menus/${id}`, { signal })
}

export function getAllMenuAPIs(signal?: AbortSignal) {
  return request.get<MenuAPI[]>('/admin/apis/all', { signal })
}

export function createMenu(data: CreateMenuBody) {
  return request.post<null>('/admin/menus', data)
}

export function updateMenu(id: number, data: UpdateMenuBody) {
  return request.put<null>(`/admin/menus/${id}`, data)
}

export function deleteMenu(id: number) {
  return request.delete<null>(`/admin/menus/${id}`)
}
