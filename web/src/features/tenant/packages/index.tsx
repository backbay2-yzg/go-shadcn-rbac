import { useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { tenantApi } from '@/api'
import { Pencil, Plus, Search, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import type { TenantPackage } from '@/api/types'
import { formatDateTime, formatNumber } from '@/lib/format'
import { useListQuery } from '@/hooks/use-list-query'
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
  const { t } = useTranslation()
  const qc = useQueryClient()
  const [keyword, setKeyword] = useState('')
  const [editing, setEditing] = useState<TenantPackage | null | undefined>(
    undefined
  )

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
      toast.success(t('common.deleted'))
      refresh()
    },
  })

  const columns: Column<TenantPackage>[] = [
    {
      key: 'name',
      title: t('tenant.packages.name'),
      render: (p) => <span className='font-medium'>{p.name}</span>,
    },
    {
      key: 'permissionIds',
      title: t('tenant.packages.permissions'),
      render: (p) => (
        <Badge variant='secondary'>
          {t('common.itemsCount', { count: p.permissionIds.length })}
        </Badge>
      ),
    },
    {
      key: 'maxUsers',
      title: t('tenant.packages.maxUsers'),
      render: (p) =>
        p.maxUsers > 0 ? formatNumber(p.maxUsers) : t('tenant.unlimited'),
    },
    {
      key: 'status',
      title: t('common.status'),
      width: 'w-20',
      render: (p) => <StatusBadge status={p.status} />,
    },
    { key: 'remark', title: t('common.remark') },
    {
      key: 'createdAt',
      title: t('common.createdAt'),
      render: (p) => formatDateTime(p.createdAt),
    },
    {
      key: 'actions',
      title: t('common.actions'),
      className: 'text-end',
      render: (p) => (
        <div className='flex justify-end gap-1'>
          <Can perm='tenant:package:update'>
            <Button variant='ghost' size='sm' onClick={() => setEditing(p)}>
              <Pencil /> {t('common.edit')}
            </Button>
          </Can>
          <Can perm='tenant:package:delete'>
            <ConfirmButton
              description={t('tenant.packages.deleteConfirm', { name: p.name })}
              onConfirm={() => deleteMut.mutateAsync(p.id)}
            >
              <Button variant='ghost' size='sm' className='text-destructive'>
                <Trash2 /> {t('common.delete')}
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
        title={t('tenant.packages.title')}
        description={t('tenant.packages.description')}
        actions={
          <Can perm='tenant:package:create'>
            <Button onClick={() => setEditing(null)}>
              <Plus /> {t('tenant.packages.create')}
            </Button>
          </Can>
        }
      />
      <FilterBar>
        <Input
          placeholder={t('tenant.packages.searchPlaceholder')}
          value={keyword}
          onChange={(e) => setKeyword(e.target.value)}
          onKeyDown={(e) => e.key === 'Enter' && apply()}
          className='w-60'
        />
        <Button onClick={apply}>
          <Search /> {t('common.search')}
        </Button>
        <Button
          variant='outline'
          onClick={() => {
            setKeyword('')
            list.search({})
          }}
        >
          {t('common.reset')}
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
