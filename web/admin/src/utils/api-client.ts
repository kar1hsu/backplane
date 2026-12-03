import { isAxiosError, type AxiosInstance, type AxiosRequestConfig, type AxiosResponse, type Method } from 'axios'

export interface ApiResponse<T> {
  code: number
  message: string
  data: T
}

export interface PageQuery {
  page: number
  page_size: number
}

export type PageResult<T> = {
  list: T[] | null
  total: number
  page: number
} & ({ size: number; page_size?: never } | { page_size: number; size?: never })

export type ApiErrorKind =
  | 'conflict'
  | 'validation'
  | 'forbidden'
  | 'unauthorized'
  | 'network'
  | 'server'
  | 'business'
  | 'invalid_response'
  | 'unknown'

export class ApiError extends Error {
  readonly kind: ApiErrorKind
  readonly code?: number
  readonly status?: number

  constructor(message: string, kind: ApiErrorKind, code?: number, status?: number) {
    super(message)
    this.name = 'ApiError'
    this.kind = kind
    this.code = code
    this.status = status
  }
}

export interface ApiRequestOptions extends Omit<
  AxiosRequestConfig<unknown>,
  'url' | 'method' | 'data' | 'params' | 'validateStatus' | 'responseType' | 'transformResponse'
> {
  params?: object
  suppressErrorToast?: boolean
}

const fallbackMessages: Record<ApiErrorKind, string> = {
  conflict: '数据版本已变更，请重新加载后再试',
  validation: '请求参数有误，请检查后重试',
  forbidden: '无访问权限',
  unauthorized: '登录状态已失效',
  network: '网络连接失败，请稍后重试',
  server: '服务暂不可用，请稍后重试',
  business: '请求失败，请重试',
  invalid_response: '服务响应格式有误，请稍后重试',
  unknown: '请求失败，请重试',
}

function isEnvelope(value: unknown): value is ApiResponse<unknown> {
  return typeof value === 'object' && value !== null
    && 'code' in value && typeof value.code === 'number' && Number.isInteger(value.code)
    && 'message' in value && typeof value.message === 'string'
    && 'data' in value
}

function errorKind(status: number, code?: number): ApiErrorKind {
  if (status === 401) return 'unauthorized'
  if (status === 403) return 'forbidden'
  if (status === 409) return 'conflict'
  if (status >= 500) return 'server'
  if (code === 401 || code === 10003 || code === 30001 || code === 30002) return 'unauthorized'
  if (code === 403 || code === 10004) return 'forbidden'
  if (code === 409) return 'conflict'
  if (code === 10001 || status === 400 || status === 422) return 'validation'
  if (code === 10000 || (code !== undefined && code >= 500 && code < 600)) return 'server'
  return 'business'
}

function responseError(status: number, body: unknown): ApiError {
  const envelope = isEnvelope(body) ? body : undefined
  const kind = errorKind(status, envelope?.code)
  return new ApiError(envelope?.message.trim() || fallbackMessages[kind], kind, envelope?.code, status)
}

function normalizeError(cause: unknown): ApiError {
  if (cause instanceof ApiError) return cause
  if (isAxiosError<unknown>(cause)) {
    if (cause.response) return responseError(cause.response.status, cause.response.data)
    return new ApiError(fallbackMessages.network, 'network')
  }
  return new ApiError(fallbackMessages.unknown, 'unknown')
}

export function createApiClient(transport: AxiosInstance, onError: (error: ApiError, suppressToast: boolean) => void) {
  async function send<T>(method: Method, url: string, data?: unknown, options: ApiRequestOptions = {}): Promise<ApiResponse<T>> {
    const { suppressErrorToast = false, ...config } = options
    try {
      const response = await transport.request<unknown, AxiosResponse<unknown>, unknown>({ ...config, method, url, data })
      const body = response.data
      if (response.status < 200 || response.status >= 300) throw responseError(response.status, body)
      if (!isEnvelope(body)) throw new ApiError(fallbackMessages.invalid_response, 'invalid_response', undefined, response.status)
      if (body.code !== 0) throw responseError(response.status, body)
      return body as ApiResponse<T>
    } catch (cause) {
      const error = normalizeError(cause)
      onError(error, suppressErrorToast)
      throw error
    }
  }

  return {
    get: <T = unknown>(url: string, options?: ApiRequestOptions) => send<T>('GET', url, undefined, options),
    post: <T = unknown>(url: string, data?: unknown, options?: ApiRequestOptions) => send<T>('POST', url, data, options),
    put: <T = unknown>(url: string, data?: unknown, options?: ApiRequestOptions) => send<T>('PUT', url, data, options),
    patch: <T = unknown>(url: string, data?: unknown, options?: ApiRequestOptions) => send<T>('PATCH', url, data, options),
    delete: <T = unknown>(url: string, options?: ApiRequestOptions) => send<T>('DELETE', url, undefined, options),
  }
}
