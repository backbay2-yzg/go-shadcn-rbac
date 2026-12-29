/** 令牌存储（localStorage）。与 React 无关，供请求层与路由守卫直接使用。 */
const ACCESS_KEY = 'rbac.accessToken'
const REFRESH_KEY = 'rbac.refreshToken'
const TENANT_KEY = 'rbac.lastTenantCode'

export const tokenStorage = {
  getAccess: () => localStorage.getItem(ACCESS_KEY) ?? '',
  getRefresh: () => localStorage.getItem(REFRESH_KEY) ?? '',
  set(access: string, refresh: string) {
    localStorage.setItem(ACCESS_KEY, access)
    localStorage.setItem(REFRESH_KEY, refresh)
  },
  clear() {
    localStorage.removeItem(ACCESS_KEY)
    localStorage.removeItem(REFRESH_KEY)
  },
  /** 记住上次登录使用的租户编码 */
  getLastTenant: () => localStorage.getItem(TENANT_KEY) ?? '',
  setLastTenant: (code: string) => localStorage.setItem(TENANT_KEY, code),
}
