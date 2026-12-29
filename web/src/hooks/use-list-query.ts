import { useState } from 'react'
import { keepPreviousData, useQuery } from '@tanstack/react-query'
import type { PageParams, PageResult } from '@/api/types'
import type { PaginationProps } from '@/components/pro/data-table'

/**
 * 分页列表查询：管理筛选条件、页码与请求。
 *
 *   const list = useListQuery('users', userApi.listUsers, { keyword: '' })
 *   <DataTable data={list.data?.items} pagination={list.pagination} />
 *   list.search({ keyword: 'abc' })
 */
export function useListQuery<F extends object, T>(
  key: string,
  fetcher: (q: F & PageParams) => Promise<PageResult<T>>,
  initialFilters: F,
  options?: { enabled?: boolean; pageSize?: number }
) {
  const [filters, setFilters] = useState<F>(initialFilters)
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(options?.pageSize ?? 20)

  const query = useQuery({
    queryKey: [key, filters, page, pageSize],
    queryFn: () => fetcher({ ...filters, page, pageSize }),
    placeholderData: keepPreviousData,
    enabled: options?.enabled ?? true,
  })

  const pagination: PaginationProps = {
    page,
    pageSize,
    total: query.data?.total ?? 0,
    onChange: (p, s) => {
      setPage(p)
      setPageSize(s)
    },
  }

  return {
    data: query.data,
    isLoading: query.isLoading,
    isFetching: query.isFetching,
    refetch: query.refetch,
    filters,
    /** 应用新的筛选条件并回到第一页 */
    search: (f: F) => {
      setFilters(f)
      setPage(1)
    },
    pagination,
  }
}
