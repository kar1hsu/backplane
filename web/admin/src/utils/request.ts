import axios from 'axios'
import { ElMessage } from 'element-plus'
import router from '@/router'
import { useUserStore } from '@/store/user'
import { createApiClient } from './api-client'

export { ApiError, type ApiErrorKind, type ApiRequestOptions, type ApiResponse, type PageQuery, type PageResult } from './api-client'

const transport = axios.create({
  baseURL: import.meta.env.VITE_API_BASE || '',
  timeout: 10000,
})

transport.interceptors.request.use((config) => {
  const token = localStorage.getItem('token')
  if (token) {
    config.headers.Authorization = `Bearer ${token}`
  }
  return config
})

// 并发请求同时遇到登录失效时，只提示一次、只跳转一次。
let redirectingToLogin = false

// 401：清空登录态（含 Pinia store）并跳回登录页。
// 直接 clearAuth 而不调用 logout 接口，避免登出请求再次 401 造成递归。
function handleUnauthorized(message: string) {
  if (redirectingToLogin) return
  useUserStore().clearAuth()
  if (router.currentRoute.value.name === 'Login') return
  redirectingToLogin = true
  ElMessage.error(message)
  void router.replace('/login').catch(() => {}).finally(() => {
    redirectingToLogin = false
  })
}

const request = createApiClient(transport, (error, suppressToast) => {
  if (error.kind === 'unauthorized') {
    handleUnauthorized(error.message)
  } else if (!suppressToast) {
    ElMessage.error(error.message)
  }
})

export default request
