import axios, { AxiosError, type AxiosRequestConfig } from 'axios'
import { tokenStorage } from '@/lib/token'
import type { Envelope, FieldError, TokenPair } from './types'

/** 接口前缀；切换后端只需修改 VITE_API_BASE_URL */
export const API_BASE_URL: string =
  import.meta.env.VITE_API_BASE_URL || '/api/v1'

/** 业务错误码（与契约 x-error-codes 一致） */
export const ErrorCode = {
  Validation: 40000,
  Business: 40001,
  Unauthorized: 40100,
  TokenExpired: 40101,
  SessionInvalid: 40102,
  BadCredentials: 40103,
  Forbidden: 40300,
  TenantDisabled: 40301,
  UserDisabled: 40302,
  NotFound: 40400,
  Conflict: 40900,
  TooManyRequests: 42900,
  Internal: 50000,
} as const

/** 统一的接口错误 */
export class ApiError extends Error {
  readonly code: number
  readonly status: number
  readonly errors: FieldError[]
  readonly requestId: string

  constructor(
    message: string,
    code: number,
    status: number,
    errors: FieldError[] = [],
    requestId = ''
  ) {
    super(message)
    this.name = 'ApiError'
    this.code = code
    this.status = status
    this.errors = errors
    this.requestId = requestId
  }
}

const http = axios.create({ baseURL: API_BASE_URL, timeout: 20_000 })

http.interceptors.request.use((config) => {
  const token = tokenStorage.getAccess()
  if (token) config.headers.Authorization = `Bearer ${token}`
  return config
})

// ---------------- 令牌刷新（并发请求共享同一次刷新） ----------------

let refreshing: Promise<string> | null = null

async function refreshAccessToken(): Promise<string> {
  const refreshToken = tokenStorage.getRefresh()
  if (!refreshToken) throw new Error('no refresh token')
  const res = await axios.post<Envelope<TokenPair>>(
    `${API_BASE_URL}/auth/refresh`,
    { refreshToken }
  )
  if (res.data.code !== 0) throw new Error(res.data.message)
  tokenStorage.set(res.data.data.accessToken, res.data.data.refreshToken)
  return res.data.data.accessToken
}

let unauthorizedHandler: (() => void) | null = null

/** 注册登录失效时的处理（由 main.tsx 设置为跳转登录页） */
export function onUnauthorized(handler: () => void) {
  unauthorizedHandler = handler
}

type RetryConfig = AxiosRequestConfig & { _retried?: boolean }

http.interceptors.response.use(undefined, async (error: AxiosError) => {
  const body = error.response?.data as Envelope<unknown> | undefined
  const config = error.config as RetryConfig | undefined

  if (body?.code === ErrorCode.TokenExpired && config && !config._retried) {
    try {
      refreshing ??= refreshAccessToken().finally(() => {
        refreshing = null
      })
      const token = await refreshing
      config._retried = true
      config.headers = { ...config.headers, Authorization: `Bearer ${token}` }
      return http.request(config)
    } catch {
      tokenStorage.clear()
      unauthorizedHandler?.()
    }
  } else if (
    body?.code === ErrorCode.Unauthorized ||
    body?.code === ErrorCode.SessionInvalid ||
    body?.code === ErrorCode.TokenExpired
  ) {
    tokenStorage.clear()
    unauthorizedHandler?.()
  }
  return Promise.reject(error)
})

function toApiError(error: unknown): ApiError {
  if (error instanceof ApiError) return error
  if (error instanceof AxiosError) {
    const body = error.response?.data as Envelope<unknown> | undefined
    if (body && typeof body.code === 'number') {
      return new ApiError(
        body.message,
        body.code,
        error.response?.status ?? 0,
        body.errors ?? [],
        body.requestId
      )
    }
    if (error.code === 'ECONNABORTED')
      return new ApiError('请求超时', -1, 0)
    return new ApiError('网络异常，请检查服务是否可用', -1, error.response?.status ?? 0)
  }
  return new ApiError(String(error), -1, 0)
}

/** 发送请求并解包统一响应体，成功返回 data，失败抛出 ApiError */
export async function request<T>(config: AxiosRequestConfig): Promise<T> {
  try {
    const res = await http.request<Envelope<T>>(config)
    if (res.data.code !== 0) {
      throw new ApiError(
        res.data.message,
        res.data.code,
        res.status,
        res.data.errors ?? [],
        res.data.requestId
      )
    }
    return res.data.data
  } catch (e) {
    throw toApiError(e)
  }
}

/** 去掉空字符串 / undefined / null 的查询参数 */
function clean(params?: object) {
  if (!params) return undefined
  return Object.fromEntries(
    Object.entries(params).filter(
      ([, v]) => v !== '' && v !== undefined && v !== null
    )
  )
}

export const api = {
  get: <T>(url: string, params?: object) =>
    request<T>({ method: 'GET', url, params: clean(params) }),
  post: <T>(url: string, data?: unknown) =>
    request<T>({ method: 'POST', url, data }),
  put: <T>(url: string, data?: unknown) =>
    request<T>({ method: 'PUT', url, data }),
  delete: <T>(url: string) => request<T>({ method: 'DELETE', url }),
}
