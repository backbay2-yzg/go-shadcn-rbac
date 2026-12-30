/** 令牌与会话身份存储（localStorage）。与 React 无关，供请求层与路由守卫直接使用。 */
export const ACCESS_TOKEN_KEY = 'rbac.accessToken'
export const REFRESH_TOKEN_KEY = 'rbac.refreshToken'
export const SESSION_IDENTITY_KEY = 'rbac.sessionIdentity'
const TENANT_KEY = 'rbac.lastTenantCode'

export function parseSessionIdentity(
  raw?: string | null
): { tenantId: string; userId: string } | null {
  if (!raw) return null
  const [tenantId, userId] = raw.split(':')
  if (!tenantId || !userId) return null
  return { tenantId, userId }
}

export function matchesSessionIdentity(
  raw?: string | null,
  tenantId?: string,
  userId?: string
): boolean {
  if (!tenantId || !userId) return false
  const parsed = parseSessionIdentity(raw)
  return Boolean(
    parsed && parsed.tenantId === tenantId && parsed.userId === userId
  )
}

export const tokenStorage = {
  getAccess: () => localStorage.getItem(ACCESS_TOKEN_KEY) ?? '',
  getRefresh: () => localStorage.getItem(REFRESH_TOKEN_KEY) ?? '',
  set(access: string, refresh: string) {
    localStorage.setItem(ACCESS_TOKEN_KEY, access)
    localStorage.setItem(REFRESH_TOKEN_KEY, refresh)
  },
  clear() {
    localStorage.removeItem(ACCESS_TOKEN_KEY)
    localStorage.removeItem(REFRESH_TOKEN_KEY)
    localStorage.removeItem(SESSION_IDENTITY_KEY)
  },
  getSessionIdentity: () => localStorage.getItem(SESSION_IDENTITY_KEY) ?? '',
  setSessionIdentity(tenantId: string, userId: string): string {
    const value = `${tenantId}:${userId}:${Date.now()}`
    localStorage.setItem(SESSION_IDENTITY_KEY, value)
    return value
  },
  clearSessionIdentity() {
    localStorage.removeItem(SESSION_IDENTITY_KEY)
  },
  /** 记住上次登录使用的租户编码 */
  getLastTenant: () => localStorage.getItem(TENANT_KEY) ?? '',
  setLastTenant: (code: string) => localStorage.setItem(TENANT_KEY, code),
}
