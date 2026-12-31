import axios, {
  AxiosError,
  AxiosHeaders,
  type AxiosRequestConfig,
  type RawAxiosHeaders,
} from 'axios'
import { getAppLocale, i18n } from '@/i18n'
import { triggerBlobDownload } from '@/lib/download'
import { tokenStorage } from '@/lib/token'
import type { Envelope, FieldError, TokenPair } from './types'

/** 接口前缀；切换后端只需修改 VITE_API_BASE_URL */
export const API_BASE_URL: string =
  import.meta.env.VITE_API_BASE_URL || '/api/v1'

const parsedTimeoutMs = Number(import.meta.env.VITE_API_TIMEOUT_MS)

/** 默认请求超时时间（毫秒）；免费云主机冷启动演示环境可通过 VITE_API_TIMEOUT_MS 适当调大（如 65000） */
export const API_TIMEOUT_MS: number =
  Number.isFinite(parsedTimeoutMs) && parsedTimeoutMs >= 1_000
    ? parsedTimeoutMs
    : 20_000

/** 业务错误码（与契约 x-error-codes 一致） */
export const ErrorCode = {
  Validation: 40000,
  Business: 40001,
  Unauthorized: 40100,
  TokenExpired: 40101,
  SessionInvalid: 40102,
  BadCredentials: 40103,
  InvalidCaptcha: 40104,
  MFARequired: 40105,
  Forbidden: 40300,
  TenantDisabled: 40301,
  UserDisabled: 40302,
  PasswordChangeRequired: 40303,
  MFASetupRequired: 40304,
  DemoMode: 40305,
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

/** 判断错误是否为需要重新登录的会话失效类错误（40100 / 40101 / 40102） */
export function isSessionExpiredError(error: unknown): boolean {
  return (
    error instanceof ApiError &&
    (error.code === ErrorCode.Unauthorized ||
      error.code === ErrorCode.TokenExpired ||
      error.code === ErrorCode.SessionInvalid)
  )
}

export interface RequestOptions {
  /** 为 true 时，收到 401 不触发全局登出与会话失效提示（由调用方自行处理） */
  skipUnauthorized?: boolean
  /** 可选单次请求超时时间（毫秒），默认取 API_TIMEOUT_MS */
  timeout?: number
}

type RetryConfig = AxiosRequestConfig &
  RequestOptions & {
    _retried?: boolean
    _sentAccessToken?: string
  }

const http = axios.create({ baseURL: API_BASE_URL, timeout: API_TIMEOUT_MS })

http.interceptors.request.use((config) => {
  const retryConfig = config as RetryConfig
  const token = tokenStorage.getAccess()
  if (token) {
    config.headers.Authorization = `Bearer ${token}`
    retryConfig._sentAccessToken = token
  } else {
    retryConfig._sentAccessToken = ''
  }
  config.headers['Accept-Language'] = getAppLocale()
  return config
})

// ---------------- 令牌刷新（并发请求共享同一次刷新，绑定发起时的 refreshToken） ----------------

let refreshing: Promise<string> | null = null
let refreshingForToken = ''

async function refreshAccessToken(refreshToken: string): Promise<string> {
  if (!refreshToken) throw new Error('no refresh token')
  const res = await axios.post<Envelope<TokenPair>>(
    `${API_BASE_URL}/auth/refresh`,
    { refreshToken },
    {
      timeout: API_TIMEOUT_MS,
      headers: { 'Accept-Language': getAppLocale() },
    }
  )
  if (res.data.code !== 0) throw new Error(res.data.message)
  // 若刷新在途期间已发生登出、切换账号或租户视角切换，严禁覆盖新会话令牌
  if (tokenStorage.getRefresh() !== refreshToken) {
    throw new Error('session changed during refresh')
  }
  tokenStorage.set(res.data.data.accessToken, res.data.data.refreshToken)
  return res.data.data.accessToken
}

/** 并发安全的单飞刷新访问令牌（供 axios 拦截器与 SSE 客户端共用） */
export function refreshAccessTokenSingleFlight(): Promise<string> {
  const currentRefresh = tokenStorage.getRefresh()
  if (refreshing && refreshingForToken === currentRefresh) {
    return refreshing
  }
  const tokenAtStart = currentRefresh
  const promise = refreshAccessToken(tokenAtStart).finally(() => {
    if (refreshing === promise) {
      refreshing = null
      refreshingForToken = ''
    }
  })
  refreshing = promise
  refreshingForToken = tokenAtStart
  return promise
}

let unauthorizedHandler: (() => void) | null = null

/** 注册登录失效时的处理（由 main.tsx 设置为跳转登录页） */
export function onUnauthorized(handler: () => void) {
  unauthorizedHandler = handler
}

let accessRestrictionHandler: ((code: number) => void) | null = null

/** 注册运行时强约束回调（如会话中途触发 40303 强制改密或 40304 强制 MFA） */
export function onAccessRestriction(handler: (code: number) => void) {
  accessRestrictionHandler = handler
}

function handleUnauthorized(config?: RetryConfig) {
  if (config?.skipUnauthorized) return
  const sentToken = config?._sentAccessToken ?? ''
  const currentToken = tokenStorage.getAccess()
  // 并发 401 已被首个响应清理，或旧请求返回时用户已刷新/重新登录换了新令牌：直接忽略，防重复弹窗与误清
  if (sentToken !== currentToken) return
  tokenStorage.clear()
  unauthorizedHandler?.()
}

async function parseErrorEnvelope(
  data: unknown
): Promise<Envelope<unknown> | undefined> {
  if (!data) return undefined
  if (typeof Blob !== 'undefined' && data instanceof Blob) {
    try {
      const text = await data.text()
      const parsed = JSON.parse(text) as Envelope<unknown>
      if (parsed && typeof parsed.code === 'number') return parsed
    } catch {
      return undefined
    }
    return undefined
  }
  if (
    typeof data === 'object' &&
    typeof (data as Envelope<unknown>).code === 'number'
  ) {
    return data as Envelope<unknown>
  }
  return undefined
}

http.interceptors.response.use(undefined, async (error: AxiosError) => {
  const body = await parseErrorEnvelope(error.response?.data)
  if (
    body &&
    error.response &&
    typeof Blob !== 'undefined' &&
    error.response.data instanceof Blob
  ) {
    error.response.data = body
  }
  const config = error.config as RetryConfig | undefined

  if (body?.code === ErrorCode.TokenExpired && config && !config._retried) {
    try {
      const token = await refreshAccessTokenSingleFlight()
      config._retried = true
      const headers = AxiosHeaders.from(
        config.headers as AxiosHeaders | RawAxiosHeaders | undefined
      )
      headers.set('Authorization', `Bearer ${token}`)
      config.headers = headers
      config._sentAccessToken = token
      return http.request(config)
    } catch {
      handleUnauthorized(config)
    }
  } else if (
    body?.code === ErrorCode.Unauthorized ||
    body?.code === ErrorCode.SessionInvalid ||
    body?.code === ErrorCode.TokenExpired
  ) {
    handleUnauthorized(config)
  } else if (
    body?.code === ErrorCode.PasswordChangeRequired ||
    body?.code === ErrorCode.MFASetupRequired
  ) {
    accessRestrictionHandler?.(body.code)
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
    if (error.code === 'ECONNABORTED') {
      return new ApiError(i18n.t('common.requestTimeout'), -1, 0)
    }
    return new ApiError(
      i18n.t('common.networkError'),
      -1,
      error.response?.status ?? 0
    )
  }
  return new ApiError(String(error), -1, 0)
}

/** 发送请求并解包统一响应体，成功返回 data，失败抛出 ApiError */
export async function request<T>(config: RetryConfig): Promise<T> {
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
  get: <T>(url: string, params?: object, options?: RequestOptions) =>
    request<T>({ method: 'GET', url, params: clean(params), ...options }),
  post: <T>(url: string, data?: unknown, options?: RequestOptions) =>
    request<T>({ method: 'POST', url, data, ...options }),
  upload: <T>(url: string, formData: FormData, options?: RequestOptions) =>
    request<T>({ method: 'POST', url, data: formData, ...options }),
  put: <T>(url: string, data?: unknown, options?: RequestOptions) =>
    request<T>({ method: 'PUT', url, data, ...options }),
  delete: <T>(url: string, params?: object, options?: RequestOptions) =>
    request<T>({ method: 'DELETE', url, params: clean(params), ...options }),
  downloadBlob: async (
    url: string,
    params: object | undefined,
    filename: string
  ) => {
    try {
      const res = await http.request<Blob>({
        method: 'GET',
        url,
        params: clean(params),
        responseType: 'blob',
      })
      triggerBlobDownload(res.data, filename)
    } catch (e) {
      throw toApiError(e)
    }
  },
}
