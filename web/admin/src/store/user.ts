import { defineStore } from 'pinia'
import { computed, ref } from 'vue'
import { login as loginApi, logout as logoutApi, getProfile, getUserMenuTree, getUserPermissions } from '@/api/auth'
import type { MenuNode } from '@/api/menu'
import type { UserRecord } from '@/api/user'

export const useUserStore = defineStore('user', () => {
  const token = ref(localStorage.getItem('token') || '')
  const userInfo = ref<UserRecord | null>(null)
  const isSuperAdmin = computed(() => userInfo.value?.roles?.some(role => role.code === 'admin' && role.status === 1) ?? false)
  const menuTree = ref<MenuNode[]>([])
  const permissions = ref<string[]>([])

  async function login(username: string, password: string) {
    const { data } = await loginApi({ username, password })
    token.value = data.token
    localStorage.setItem('token', data.token)
    return data
  }

  async function fetchProfile() {
    const { data } = await getProfile()
    userInfo.value = data
    return data
  }

  async function fetchMenus() {
    const { data } = await getUserMenuTree()
    menuTree.value = data || []
    return menuTree.value
  }

  async function fetchPermissions() {
    const { data } = await getUserPermissions()
    permissions.value = data || []
    return permissions.value
  }

  function hasPermission(perm: string): boolean {
    if (permissions.value.includes('*')) return true
    return permissions.value.includes(perm)
  }

  // clearAuth 只清前端登录态（不调登出接口），供 401 拦截器复用，避免递归。
  function clearAuth() {
    token.value = ''
    userInfo.value = null
    menuTree.value = []
    permissions.value = []
    localStorage.removeItem('token')
  }

  async function logout() {
    try {
      if (token.value) await logoutApi()
    } catch { /* ignore */ }
    clearAuth()
  }

  return { token, userInfo, isSuperAdmin, menuTree, permissions, login, fetchProfile, fetchMenus, fetchPermissions, hasPermission, clearAuth, logout }
})
