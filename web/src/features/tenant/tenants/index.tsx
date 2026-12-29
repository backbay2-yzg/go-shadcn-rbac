import { useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Pencil, Plus, Search, Trash2 } from 'lucide-react'
import { toast } from 'sonner'
import { tenantApi } from '@/api'
import type { Status, Tenant } from '@/api/types'
import { useListQuery } from '@/hooks/use-list-query'
import { formatDate, formatDateTime } from '@/lib/format'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Can } from '@/components/auth/can'
import { Main } from '@/components/layout/main'
import { StatusBadge } from '@/components/pro/badges'
import { DataTable, type Column } from '@/components/pro/data-table'
import { ConfirmButton } from '@/components/pro/dialogs'
import { FilterBar, PageHeader } from '@/components/pro/page-header'
import { TenantFormDialog } from './tenant-form-dialog'

const QUERY_KEY = 'tenants'

export function TenantsPage() {
  const qc = useQueryClient()
  const [keyword, setKeyword] = useState('')
  const [status, setStatus] = useState('all')
  const [editing, setEditing] = useState<Tenant | null | undefined>(undefined)

  const list = useListQuery<{ keyword?: string; status?: Status }, Tenant>(
    QUERY_KEY,
    tenantApi.listTenants,
    {}
  )
  const refresh = () => qc.invalidateQueries({ queryKey: [QUERY_KEY] })

  const apply = () =>
    list.search({
      keyword: keyword.trim() || undefined,
      status: status === 'all' ? undefined : (Number(status) as Status),
    })

  const deleteMut = useMutation({
    mutationFn: tenantApi.deleteTenant,
    onSuccess: () => {
      toast.success('已删除，该租户下的所有会话已失效')
      void refresh()
    },
  })

  const columns: Column<Tenant>[] = [
    {
      key: 'name',
      title: '租户名称',
      render: (t) => (
        <div className='flex items-center gap-2'>
          <span className='font-medium'>{t.name}</span>
          {t.isPlatform && <Badge variant='outline'>平台</Badge>}
        </div>
      ),
    },
    { key: 'code', title: '租户编码', render: (t) => <code className='text-xs'>{t.code}</code> },
    { key: 'packageName', title: '套餐', render: (t) => (t.isPlatform ? '全部权限' : t.packageName || '-') },
    { key: 'contactName', title: '联系人' },
    { key: 'contactPhone', title: '联系电话' },
    { key: 'status', title: '状态', width: 'w-20', render: (t) => <StatusBadge status={t.status} /> },
    { key: 'expireAt', title: '过期时间', render: (t) => (t.expireAt ? formatDate(t.expireAt) : '永久') },
    { key: 'createdAt', title: '创建时间', render: (t) => formatDateTime(t.createdAt) },
    {
      key: 'actions',
      title: '操作',
      className: 'text-end',
      render: (t) => (
        <div className='flex justify-end gap-1'>
          <Can perm='tenant:tenant:update'>
            <Button variant='ghost' size='sm' onClick={() => setEditing(t)}>
              <Pencil /> 编辑
            </Button>
          </Can>
          {!t.isPlatform && (
            <Can perm='tenant:tenant:delete'>
              <ConfirmButton
                description={`确定删除租户「${t.name}」吗？该租户下的在线用户将被强制下线。`}
                onConfirm={() => deleteMut.mutateAsync(t.id)}
              >
                <Button variant='ghost' size='sm' className='text-destructive'>
                  <Trash2 /> 删除
                </Button>
              </ConfirmButton>
            </Can>
          )}
        </div>
      ),
    },
  ]

  return (
    <Main className='flex flex-1 flex-col gap-4'>
      <PageHeader
        title='租户列表'
        description='管理所有租户与套餐归属；租户编码同时作为子域名标识'
        actions={
          <Can perm='tenant:tenant:create'>
            <Button onClick={() => setEditing(null)}>
              <Plus /> 新增租户
            </Button>
          </Can>
        }
      />
      <FilterBar>
        <Input
          placeholder='名称 / 编码 / 联系人'
          value={keyword}
          onChange={(e) => setKeyword(e.target.value)}
          onKeyDown={(e) => e.key === 'Enter' && apply()}
          className='w-60'
        />
        <Select value={status} onValueChange={setStatus}>
          <SelectTrigger className='w-28'>
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value='all'>全部状态</SelectItem>
            <SelectItem value='1'>启用</SelectItem>
            <SelectItem value='2'>停用</SelectItem>
          </SelectContent>
        </Select>
        <Button onClick={apply}>
          <Search /> 查询
        </Button>
        <Button
          variant='outline'
          onClick={() => {
            setKeyword('')
            setStatus('all')
            list.search({})
          }}
        >
          重置
        </Button>
      </FilterBar>
      <DataTable
        columns={columns}
        data={list.data?.items}
        rowKey={(t) => t.id}
        loading={list.isFetching}
        pagination={list.pagination}
      />

      {editing !== undefined && (
        <TenantFormDialog
          tenant={editing}
          onClose={() => setEditing(undefined)}
          onSaved={() => {
            setEditing(undefined)
            void refresh()
          }}
        />
      )}
    </Main>
  )
}
