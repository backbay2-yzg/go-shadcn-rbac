import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { fileApi } from '@/api'
import { Pencil, Plus, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import type { StorageConfig } from '@/api/types'
import { useAuthStore } from '@/stores/auth-store'
import { formatDateTime } from '@/lib/format'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Can } from '@/components/auth/can'
import { Main } from '@/components/layout/main'
import { StatusBadge } from '@/components/pro/badges'
import { DataTable, type Column } from '@/components/pro/data-table'
import { ConfirmButton } from '@/components/pro/dialogs'
import { PageHeader } from '@/components/pro/page-header'
import { StorageFormDialog } from './storage-form-dialog'

const QUERY_KEY = 'sys-storage-configs'

export function StorageConfigPage() {
  const { t } = useTranslation()
  const qc = useQueryClient()
  const isPlatform = useAuthStore((s) => !!s.me?.tenant.isPlatform)
  const [editing, setEditing] = useState<StorageConfig | null | undefined>(
    undefined
  )

  const { data = [], isFetching } = useQuery({
    queryKey: [QUERY_KEY],
    queryFn: fileApi.listStorageConfigs,
  })

  const refresh = () => void qc.invalidateQueries({ queryKey: [QUERY_KEY] })

  const deleteMut = useMutation({
    mutationFn: fileApi.deleteStorageConfig,
    onSuccess: () => {
      toast.success(t('common.deleted'))
      refresh()
    },
  })

  const columns: Column<StorageConfig>[] = [
    {
      key: 'name',
      title: t('storages.name'),
      render: (r) => (
        <div className='flex flex-wrap items-center gap-1.5'>
          <span className='font-medium'>{r.name}</span>
          {r.inherited ? (
            <Badge variant='secondary'>
              {t('storages.platformFallbackBadge')}
            </Badge>
          ) : (
            r.isDefault && <Badge>{t('storages.defaultBadge')}</Badge>
          )}
        </div>
      ),
    },
    {
      key: 'driver',
      title: t('storages.driver'),
      render: (r) => (
        <Badge variant='outline'>
          {t(`storages.drivers.${r.driver}`, { defaultValue: r.driver })}
        </Badge>
      ),
    },
    {
      key: 'target',
      title: t('storages.target'),
      render: (r) =>
        r.inherited ? (
          <span className='text-xs text-muted-foreground'>
            {t('storages.managedByPlatform')}
          </span>
        ) : r.driver === 'local' ? (
          <code className='text-xs'>{r.basePath || './uploads'}</code>
        ) : (
          <div className='text-xs'>
            <div className='font-medium'>
              {r.bucket}
              {r.keyPrefix ? (
                <span className='text-muted-foreground'>/{r.keyPrefix}</span>
              ) : null}
            </div>
            <div className='text-muted-foreground'>{r.endpoint}</div>
          </div>
        ),
    },
    {
      key: 'status',
      title: t('common.status'),
      render: (r) => <StatusBadge status={r.status} />,
    },
    {
      key: 'updatedAt',
      title: t('common.updatedAt'),
      render: (r) => formatDateTime(r.updatedAt),
    },
    {
      key: 'actions',
      title: t('common.actions'),
      className: 'text-end',
      render: (r) =>
        r.inherited ? null : (
          <div className='flex justify-end gap-1'>
            <Can perm='files:storage:update'>
              <Button
                size='icon'
                variant='ghost'
                title={t('common.edit')}
                onClick={() => setEditing(r)}
              >
                <Pencil className='size-4' />
              </Button>
            </Can>
            {(!r.isDefault || !isPlatform) && (
              <Can perm='files:storage:delete'>
                <ConfirmButton
                  title={t('storages.deleteTitle')}
                  description={
                    isPlatform
                      ? t('storages.deleteDesc', { name: r.name })
                      : t('storages.deleteDescTenant', { name: r.name })
                  }
                  destructive
                  onConfirm={() => deleteMut.mutateAsync(r.id)}
                >
                  <Button
                    size='icon'
                    variant='ghost'
                    title={t('common.delete')}
                  >
                    <Trash2 className='size-4 text-destructive' />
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
        title={t('storages.title')}
        description={
          isPlatform
            ? t('storages.description')
            : t('storages.descriptionTenant')
        }
        actions={
          <Can perm='files:storage:create'>
            <Button onClick={() => setEditing(null)}>
              <Plus className='size-4' />
              {t('storages.create')}
            </Button>
          </Can>
        }
      />

      <DataTable
        columns={columns}
        data={data}
        rowKey={(r) => `${r.inherited ? 'p' : 't'}-${r.id}`}
        loading={isFetching}
      />

      {editing !== undefined && (
        <StorageFormDialog
          item={editing}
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
