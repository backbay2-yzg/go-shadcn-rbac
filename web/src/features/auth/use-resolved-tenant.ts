import { useQuery } from '@tanstack/react-query'
import { publicApi } from '@/api'

/** 根据当前域名自动解析子域名绑定的租户信息（供登录、注册、找回密码页共用） */
export function useResolvedTenant(tenantEnabled: boolean) {
  const host = typeof window !== 'undefined' ? window.location.host : ''
  const query = useQuery({
    queryKey: ['tenant-resolve', host],
    queryFn: () => publicApi.resolveTenant({ host }),
    enabled: tenantEnabled && Boolean(host),
    staleTime: Infinity,
  })
  const resolved = query.data
  const bySubdomain = Boolean(
    resolved?.matched && resolved.source === 'subdomain'
  )
  return {
    resolved,
    bySubdomain,
    subdomainCode: bySubdomain ? (resolved?.tenantCode ?? '') : '',
    subdomainName: bySubdomain ? (resolved?.tenantName ?? '') : '',
  }
}
