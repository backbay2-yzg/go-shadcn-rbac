import { useQuery } from '@tanstack/react-query'
import { dictApi } from '@/api'
import type { DictOption } from '@/api/types'

/** 读取字典项（缓存 5 分钟） */
export function useDict(typeCode: string) {
  const { data } = useQuery({
    queryKey: ['dict', typeCode],
    queryFn: () => dictApi.getDictOptions(typeCode),
    staleTime: 5 * 60 * 1000,
  })
  return data ?? ([] as DictOption[])
}
