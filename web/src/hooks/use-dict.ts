import { useQuery } from '@tanstack/react-query'
import { dictApi } from '@/api'
import type { DictOption } from '@/api/types'
import { useAuthStore } from '@/stores/auth-store'

const EMPTY_DICT_OPTIONS: DictOption[] = []

/** 读取字典项（按租户隔离缓存 5 分钟） */
export function useDict(typeCode: string) {
  const tenantId = useAuthStore((s) => s.me?.tenant.id ?? '')
  const { data } = useQuery({
    queryKey: ['dict', tenantId, typeCode],
    queryFn: () => dictApi.getDictOptions(typeCode),
    enabled: Boolean(typeCode && tenantId),
    staleTime: 5 * 60 * 1000,
  })
  return data ?? EMPTY_DICT_OPTIONS
}
