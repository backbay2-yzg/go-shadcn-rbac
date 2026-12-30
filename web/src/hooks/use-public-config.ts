import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { publicApi } from '@/api'
import type { PublicConfig } from '@/api/types'
import { useAuthStore } from '@/stores/auth-store'

/**
 * 获取后端公开配置（应用名称、版本、多租户状态、已开启的功能开关及公开参数）。
 * - 显式传入 `tenantCode`（登录/注册/找回密码页）：按当前域名与租户编码查询登录前配置；
 * - 未传入 `tenantCode`：若已登录，自动按当前会话租户拉取生效配置（平台租户读全局默认，普通租户/租户视角读租户覆盖）；未登录时按当前域名查询。
 */
export function usePublicConfig(tenantCode?: string) {
  const authTenant = useAuthStore((s) => s.me?.tenant ?? null)
  const host = typeof window !== 'undefined' ? window.location.host : ''

  const scope =
    tenantCode !== undefined
      ? 'public'
      : authTenant
        ? `auth:${authTenant.id}`
        : 'public'

  let params: { host?: string; code?: string } | undefined
  if (tenantCode !== undefined) {
    const code = tenantCode.trim()
    params = code ? { host, code } : { host }
  } else if (authTenant) {
    const code = authTenant.isPlatform ? '' : authTenant.code.trim()
    params = code ? { code } : undefined
  } else {
    params = { host }
  }

  return useQuery({
    queryKey: ['public-config', scope, params],
    queryFn: () => publicApi.getPublicConfig(params),
    staleTime: Infinity,
    placeholderData: keepPreviousData,
  })
}

/** 判断指定功能开关是否在给定的公开配置中开启 */
export function hasFeature(
  config: PublicConfig | undefined,
  feature: string
): boolean {
  const key = feature.trim().toLowerCase()
  if (!key) return true
  if (!config) return false
  if (key === 'tenant') {
    return config.features.includes('tenant') || config.tenantEnabled
  }
  return config.features.includes(key)
}

/**
 * 判断指定功能开关是否开启（空字符串始终返回 true；未知或未加载开关默认返回 false）。
 */
export function useFeature(feature: string): boolean {
  const { data } = usePublicConfig()
  return hasFeature(data, feature)
}
