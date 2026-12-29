import { useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Pencil, Plus, Search, Trash2 } from 'lucide-react'
import { toast } from 'sonner'
import { tenantApi } from '@/api'
import type { TenantPackage } from '@/api/types'
import { useListQuery } from '@/hooks/use-list-query'
import { formatDateTime } from '@/lib/format'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Can } from '@/components/auth/can'
import { Main } from '@/components/layout/main'
import { StatusBadge } from '@/components/pro/badges'
import { DataTable, type Column } from '@/components/pro/data-table'
import { ConfirmButton } from '@/components/pro/dialogs'
import { FilterBar, PageHeader } from '@/components/pro/page-header'
import { PackageFormDialog } from './package-form-dialog'

const QUERY_KEY = 'tenant-packages'

export function TenantPackagesPage() {
  const qc = useQueryClient()
  const [keyword, setKeyword] = useState('')
  const [editing, setEditing] = useState<TenantPackage | null | undefined>(undefined)

  const list = useListQuery<{ keyword?: string }, TenantPackage>(
    QUERY_KEY,
    tenantApi.listTenantPackages,
    {}
  )
  const refresh = () => {
    void qc.invalidateQueries({ queryKey: [QUERY_KEY] })
    void qc.invalidateQueries({ queryKey: ['tenant-package-options'] })
  }

  const apply = () => list.search({ keyword: keyword.trim() || undefined })

  const deleteMut = useMutation({
    mutationFn: tenantApi.deleteTenantPackage,
    onSuccess: () => {
      toast.success('已删除')
      refresh()
    },
  })

  const columns: Column<TenantPackage>[] = [
    { key: 'name', title: '套餐名称', render: (p) => <span className='font-medium'>{p.name}</span> },
    {
      key: 'permissionIds',
      title: '包含权限',
      render: (p) => <Badge variant='secondary'>{p.permissionIds.length} 项</Badge>,
    },
    { key: 'status', title: '状态', width: 'w-20', render: (p) => <StatusBadge status={p.status} /> },
    { key: 'remark', title: '备注' },
    { key: 'createdAt', title: '创建时间', render: (p) => formatDateTime(p.createdAt) },
    {
      key: 'actions',
      title: '操作',
      className: 'text-end',
      render: (p) => (
        <div className='flex justify-end gap-1'>
          <Can perm='tenant:package:update'>
            <Button variant='ghost' size='sm' onClick={() => setEditing(p)}>
              <Pencil /> 编辑
            </Button>
          </Can>
          <Can perm='tenant:package:delete'>
            <ConfirmButton
              description={`确定删除套餐「${p.name}」吗？已被租户使用时不可删除。`}
              onConfirm={() => deleteMut.mutateAsync(p.id)}
            >
              <Button variant='ghost' size='sm' className='text-destructive'>
                <Trash2 /> 删除
              </Button>
            </ConfirmButton>
          </Can>
        </div>
      ),
    },
  ]

  return (
    <Main className='flex flex-1 flex-col gap-4'>
      <PageHeader
        title='租户套餐'
        description='定义租户可用的权限上限；修改套餐收缩权限时，对应租户的角色权限会同步收回'
        actions={
          <Can perm='tenant:package:create'>
            <Button onClick={() => setEditing(null)}>
              <Plus /> 新增套餐
            </Button>
          </Can>
        }
      />
      <FilterBar>
        <Input
          placeholder='套餐名称'
          value={keyword}
          onChange={(e) => setKeyword(e.target.value)}
          onKeyDown={(e) => e.key === 'Enter' && apply()}
          className='w-60'
        />
        <Button onClick={apply}>
          <Search /> 查询
        </Button>
        <Button
          variant='outline'
          onClick={() => {
            setKeyword('')
            list.search({})
          }}
        >
          重置
        </Button>
      </FilterBar>
      <DataTable
        columns={columns}
        data={list.data?.items}
        rowKey={(p) => p.id}
        loading={list.isFetching}
        pagination={list.pagination}
      />

      {editing !== undefined && (
        <PackageFormDialog
          pkg={editing}
          onClose={() => setEditing(undefined)}
          onSaved={() => {
            setEditing(undefined)
            refresh()
          }}
        />
      )}
    </Main>
  )
}
