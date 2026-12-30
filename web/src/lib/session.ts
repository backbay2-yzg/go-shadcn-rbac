import type { QueryClient } from '@tanstack/react-query'
import { authApi, socialApi } from '@/api'
import { i18n, isSupportedLocale, setAppLocale } from '@/i18n'
import type { CurrentUser, TokenPair } from '@/api/types'
import { useAuthStore } from '@/stores/auth-store'
import { useTabsStore } from '@/stores/tabs-store'
import { useUIPrefsStore } from '@/stores/ui-prefs-store'
import { SESSION_IDENTITY_KEY, tokenStorage } from '@/lib/token'
import { isSafeHttpUrl } from '@/components/layout/menu-utils'

export const IMPERSONATE_STORAGE_KEY = 'rbac.impersonate.returnTokens'
export const OAUTH_REDIRECT_STORAGE_KEY = 'rbac.oauth.redirect'
export const OAUTH_PROVIDER_STORAGE_KEY = 'rbac.oauth.provider'
export const OAUTH_MODE_STORAGE_KEY = 'rbac.oauth.mode'
export const SESSION_EXPIRED_TOAST_ID = 'auth-session-expired'

const AUTH_ROUTE_PATHS = [
  '/sign-in',
  '/sign-up',
  '/forgot-password',
  '/oauth/callback',
] as const

const NON_REDIRECT_PATHS = new Set<string>(['/401'])

function normalizePathname(pathname: string): string {
  if (pathname.length > 1 && pathname.endsWith('/')) {
    return pathname.slice(0, -1)
  }
  return pathname
}

/** 判断路径是否属于认证页面（登录、注册、找回密码、OAuth 回调） */
export function isAuthRoutePath(pathname: string): boolean {
  const normalized = normalizePathname(pathname)
  return AUTH_ROUTE_PATHS.some(
    (p) => normalized === p || normalized.startsWith(`${p}/`)
  )
}

/**
 * 清洗登录回跳地址：
 * 1. 仅允许站内相对路径（以 `/` 开头，拒绝 `//`、`/\` 及外站协议）；
 * 2. 拒绝回跳到认证页或 401 页；若目标本身是 `/sign-in?redirect=...`，递归解包最内层合法路径；
 * 3. 非法或嵌套超限时返回 `undefined`（由调用方回退 `/`）。
 */
export function sanitizeRedirect(
  raw?: string | null,
  maxDepth = 5
): string | undefined {
  if (!raw) return undefined
  const trimmed = raw.trim()
  if (
    !trimmed.startsWith('/') ||
    trimmed.startsWith('//') ||
    trimmed.startsWith('/\\')
  ) {
    return undefined
  }
  let url: URL
  try {
    url = new URL(trimmed, 'http://localhost')
  } catch {
    return undefined
  }
  if (url.origin !== 'http://localhost') return undefined

  const normalized = normalizePathname(url.pathname)
  if (isAuthRoutePath(normalized)) {
    if (normalized === '/sign-in' && maxDepth > 0) {
      const nested = url.searchParams.get('redirect')
      if (nested) return sanitizeRedirect(nested, maxDepth - 1)
    }
    return undefined
  }
  if (NON_REDIRECT_PATHS.has(normalized)) return undefined

  return `${url.pathname}${url.search}${url.hash}`
}

/** 生成跳转 `/sign-in` 时的 query 参数；目标为 `/` 或非法时省略 `redirect` */
export function buildSignInSearch(href?: string | null): { redirect?: string } {
  const safe = sanitizeRedirect(href)
  return safe && safe !== '/' ? { redirect: safe } : {}
}

interface SavedTokenPair {
  access: string
  refresh: string
}

function readImpersonateReturnTokens(): SavedTokenPair | null {
  try {
    const raw = sessionStorage.getItem(IMPERSONATE_STORAGE_KEY)
    if (!raw) return null
    const parsed = JSON.parse(raw) as Partial<SavedTokenPair>
    if (
      typeof parsed.access === 'string' &&
      typeof parsed.refresh === 'string' &&
      parsed.access
    ) {
      return { access: parsed.access, refresh: parsed.refresh }
    }
    return null
  } catch {
    return null
  }
}

export function hasImpersonateReturnTokens(): boolean {
  return readImpersonateReturnTokens() !== null
}

export function clearImpersonateReturnTokens() {
  try {
    sessionStorage.removeItem(IMPERSONATE_STORAGE_KEY)
  } catch {
    // 隐私模式或无 storage 环境忽略
  }
}

/**
 * 登录 / 注册 / OAuth 登录后统一建立会话：
 * 先清理查询缓存与旧状态、写入新令牌与会话身份标识，最后再解除锁屏，确保跨标签页顺序严密。
 */
export async function establishSession(
  tokens: Pick<TokenPair, 'accessToken' | 'refreshToken'>,
  queryClient: QueryClient
): Promise<CurrentUser | null> {
  clearImpersonateReturnTokens()
  await queryClient.cancelQueries()
  queryClient.clear()
  useTabsStore.getState().reset()
  tokenStorage.set(tokens.accessToken, tokens.refreshToken)
  try {
    await useAuthStore.getState().load({ skipUnauthorized: true })
  } catch (err) {
    clearSessionState(queryClient)
    throw err
  }
  const me = useAuthStore.getState().me
  if (me) {
    tokenStorage.setSessionIdentity(me.tenant.id, me.user.id)
    if (me.user.locale && isSupportedLocale(me.user.locale)) {
      await setAppLocale(me.user.locale)
    }
  }
  useUIPrefsStore.getState().setLocked(false)
  return me
}

/**
 * 进入租户模拟视角：先取消并清空旧查询缓存、使用 skipUnauthorized 加载模拟会话（失败回滚原令牌），并更新跨标签页会话身份。
 */
export async function impersonateSession(
  tokens: Pick<TokenPair, 'accessToken' | 'refreshToken'>,
  queryClient: QueryClient
): Promise<CurrentUser | null> {
  const prev = {
    access: tokenStorage.getAccess(),
    refresh: tokenStorage.getRefresh(),
  }
  const prevIdentity = tokenStorage.getSessionIdentity()
  await queryClient.cancelQueries()
  queryClient.clear()
  tokenStorage.set(tokens.accessToken, tokens.refreshToken)
  try {
    await useAuthStore.getState().load({ skipUnauthorized: true })
  } catch (err) {
    tokenStorage.set(prev.access, prev.refresh)
    if (prevIdentity) {
      localStorage.setItem(SESSION_IDENTITY_KEY, prevIdentity)
    }
    throw err
  }
  const me = useAuthStore.getState().me
  if (me) {
    tokenStorage.setSessionIdentity(me.tenant.id, me.user.id)
  }
  sessionStorage.setItem(IMPERSONATE_STORAGE_KEY, JSON.stringify(prev))
  useTabsStore.getState().reset()
  return me
}

/**
 * 退出租户模拟：注销模拟会话，先取消并清空旧查询缓存、恢复原平台管理员令牌、写入身份并恢复界面语言。
 * 返回 true 表示已成功恢复原会话；false 表示原会话失效且已清理全部登录状态。
 */
export async function exitImpersonation(
  queryClient: QueryClient
): Promise<boolean> {
  const prev = readImpersonateReturnTokens()
  if (!prev) return false
  try {
    try {
      await authApi.logout()
    } catch {
      // 模拟会话可能已失效，忽略
    }
    await queryClient.cancelQueries()
    queryClient.clear()
    tokenStorage.set(prev.access, prev.refresh)
    await useAuthStore.getState().load({ skipUnauthorized: true })
    const me = useAuthStore.getState().me
    if (me) {
      tokenStorage.setSessionIdentity(me.tenant.id, me.user.id)
      if (me.user.locale && isSupportedLocale(me.user.locale)) {
        await setAppLocale(me.user.locale)
      }
    }
    clearImpersonateReturnTokens()
    useUIPrefsStore.getState().setLocked(false)
    useTabsStore.getState().reset()
    return true
  } catch {
    clearSessionState(queryClient)
    return false
  }
}

/** 统一发起三方 OAuth 授权跳转（校验 http(s) 协议并记录回调上下文） */
export async function startOAuthFlow(options: {
  providerKey: string
  mode: 'login' | 'bind'
  tenantCode?: string
  redirectTo?: string | null
}): Promise<void> {
  const { providerKey, mode, tenantCode, redirectTo } = options
  const redirectUri = `${window.location.origin}/oauth/callback?provider=${encodeURIComponent(providerKey)}`
  const res = await socialApi.getOAuthAuthorizeUrl(providerKey, {
    tenantCode: mode === 'login' ? tenantCode?.trim() || undefined : undefined,
    redirectUri,
  })
  if (!isSafeHttpUrl(res.authorizeUrl)) {
    throw new Error(i18n.t('common.invalidUrl'))
  }
  sessionStorage.setItem(OAUTH_PROVIDER_STORAGE_KEY, providerKey)
  sessionStorage.setItem(OAUTH_MODE_STORAGE_KEY, mode)
  if (mode === 'login') {
    const safeRedirect = sanitizeRedirect(redirectTo)
    if (safeRedirect && safeRedirect !== '/') {
      sessionStorage.setItem(OAUTH_REDIRECT_STORAGE_KEY, safeRedirect)
    } else {
      sessionStorage.removeItem(OAUTH_REDIRECT_STORAGE_KEY)
    }
  } else {
    sessionStorage.removeItem(OAUTH_REDIRECT_STORAGE_KEY)
  }
  window.location.assign(res.authorizeUrl)
}

/** 可在单测中 spy 的页面重载封装 */
export const browserNav = {
  reload: () => window.location.reload(),
}

/**
 * 仅清理当前标签页内存状态（不动 localStorage 令牌与锁屏持久化），用于跨标签页账号切换同步。
 */
export function resetInMemorySessionState(queryClient?: QueryClient) {
  useAuthStore.getState().resetMemory()
  useTabsStore.getState().reset()
  clearImpersonateReturnTokens()
  queryClient?.clear()
}

/**
 * 统一清理当前会话状态（令牌、租户模拟返回凭证、锁屏标记、标签页与查询缓存）。
 */
export function clearSessionState(queryClient?: QueryClient) {
  useAuthStore.getState().reset()
  useTabsStore.getState().reset()
  useUIPrefsStore.getState().setLocked(false)
  clearImpersonateReturnTokens()
  queryClient?.clear()
}
