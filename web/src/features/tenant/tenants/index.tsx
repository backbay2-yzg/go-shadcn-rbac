import { useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { tenantApi } from '@/api'
import { LogIn, Pencil, Plus, Search, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import type { Status, Tenant } from '@/api/types'
import { formatDate, formatDateTime, formatNumber } from '@/lib/format'
import { impersonateSession } from '@/lib/session'
import { useListQuery } from '@/hooks/use-list-query'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Can } from '@/components/auth/can'
import { Main } from '@/components/layout/main'
import { StatusBadge } from '@/components/pro/badges'
import { DataTable, type Column } from '@/components/pro/data-table'
import { ConfirmButton } from '@/components/pro/dialogs'
import {
  FilterBar,
  PageHeader,
  StatusFilterSelect,
} from '@/components/pro/page-header'
import { TenantFormDialog } from './tenant-form-dialog'

const QUERY_KEY = 'tenants'

export function TenantsPage() {
  const { t } = useTranslation()
  const navigate = useNavigate()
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
      toast.success(t('tenant.tenants.deletedTip'))
      void refresh()
    },
  })

  const impersonateMut = useMutation({
    mutationFn: async (item: Tenant) => {
      const tokens = await tenantApi.impersonateTenant(item.id)
      await impersonateSession(tokens, qc)
      toast.success(t('tenant.tenants.impersonatedTip', { name: item.name }))
      void navigate({ to: '/', replace: true })
    },
  })

  const columns: Column<Tenant>[] = [
    {
      key: 'name',
      title: t('tenant.tenants.name'),
      render: (item) => (
        <div className='flex items-center gap-2'>
          <span className='font-medium'>{item.name}</span>
          {item.isPlatform && (
            <Badge variant='outline'>{t('common.platform')}</Badge>
          )}
        </div>
      ),
    },
    {
      key: 'code',
      title: t('tenant.tenants.code'),
      render: (item) => <code className='text-xs'>{item.code}</code>,
    },
    {
      key: 'packageName',
      title: t('tenant.tenants.package'),
      render: (item) =>
        item.isPlatform
          ? t('tenant.tenants.allPermissions')
          : item.packageName || '-',
    },
    {
      key: 'userQuota',
      title: t('tenant.tenants.userQuota'),
      render: (item) => (
        <span className='font-mono text-xs'>
          {formatNumber(item.userCount)} /{' '}
          {item.effectiveMaxUsers > 0
            ? formatNumber(item.effectiveMaxUsers)
            : t('tenant.unlimited')}
        </span>
      ),
    },
    { key: 'contactName', title: t('tenant.tenants.contactName') },
    { key: 'contactPhone', title: t('tenant.tenants.contactPhone') },
    {
      key: 'status',
      title: t('common.status'),
      width: 'w-20',
      render: (item) => <StatusBadge status={item.status} />,
    },
    {
      key: 'expireAt',
      title: t('tenant.tenants.expireAt'),
      render: (item) =>
        item.expireAt ? formatDate(item.expireAt) : t('common.permanent'),
    },
    {
      key: 'createdAt',
      title: t('common.createdAt'),
      render: (item) => formatDateTime(item.createdAt),
    },
    {
      key: 'actions',
      title: t('common.actions'),
      className: 'text-end',
      render: (item) => (
        <div className='flex justify-end gap-1'>
          <Can perm='tenant:tenant:update'>
            <Button variant='ghost' size='sm' onClick={() => setEditing(item)}>
              <Pencil /> {t('common.edit')}
            </Button>
          </Can>
          {!item.isPlatform && item.status === 1 && (
            <Can perm='tenant:tenant:update'>
              <Button
                variant='ghost'
                size='sm'
                disabled={impersonateMut.isPending}
                onClick={() => impersonateMut.mutate(item)}
              >
                <LogIn /> {t('tenant.tenants.impersonate')}
              </Button>
            </Can>
          )}
          {!item.isPlatform && (
            <Can perm='tenant:tenant:delete'>
              <ConfirmButton
                description={t('tenant.tenants.deleteConfirm', {
                  name: item.name,
                })}
                onConfirm={() => deleteMut.mutateAsync(item.id)}
              >
                <Button variant='ghost' size='sm' className='text-destructive'>
                  <Trash2 /> {t('common.delete')}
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
        title={t('tenant.tenants.title')}
        description={t('tenant.tenants.description')}
        actions={
          <Can perm='tenant:tenant:create'>
            <Button onClick={() => setEditing(null)}>
              <Plus /> {t('tenant.tenants.create')}
            </Button>
          </Can>
        }
      />
      <FilterBar>
        <Input
          placeholder={t('tenant.tenants.searchPlaceholder')}
          value={keyword}
          onChange={(e) => setKeyword(e.target.value)}
          onKeyDown={(e) => e.key === 'Enter' && apply()}
          className='w-60'
        />
        <StatusFilterSelect value={status} onChange={setStatus} />
        <Button onClick={apply}>
          <Search /> {t('common.search')}
        </Button>
        <Button
          variant='outline'
          onClick={() => {
            setKeyword('')
            setStatus('all')
            list.search({})
          }}
        >
          {t('common.reset')}
        </Button>
      </FilterBar>
      <DataTable
        columns={columns}
        data={list.data?.items}
        rowKey={(item) => item.id}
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
