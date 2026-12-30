import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { deptApi } from '@/api'
import { Pencil, Plus, Search, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import type { Dept, Status } from '@/api/types'
import { formatDateTime } from '@/lib/format'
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
import { DeptFormDialog, type DeptFormTarget } from './dept-form-dialog'

const QUERY_KEY = 'depts'

export function DeptsPage() {
  const { t } = useTranslation()
  const qc = useQueryClient()
  const [keyword, setKeyword] = useState('')
  const [status, setStatus] = useState('all')
  const [applied, setApplied] = useState<{ keyword?: string; status?: Status }>(
    {}
  )
  const [target, setTarget] = useState<DeptFormTarget>()

  const hasFilter = Boolean(applied.keyword || applied.status !== undefined)

  const { data: tree = [], isFetching } = useQuery({
    queryKey: [QUERY_KEY, applied],
    queryFn: () => deptApi.listDepts(applied),
  })
  const { data: fullTree = [] } = useQuery({
    queryKey: [QUERY_KEY, 'all'],
    queryFn: () => deptApi.listDepts(),
    enabled: Boolean(target) && hasFilter,
  })

  const refresh = () => {
    void qc.invalidateQueries({ queryKey: [QUERY_KEY] })
    void qc.invalidateQueries({ queryKey: ['dept-options'] })
  }

  const apply = () =>
    setApplied({
      keyword: keyword.trim() || undefined,
      status: status === 'all' ? undefined : (Number(status) as Status),
    })

  const deleteMut = useMutation({
    mutationFn: deptApi.deleteDept,
    onSuccess: () => {
      toast.success(t('common.deleted'))
      refresh()
    },
  })

  const columns: Column<Dept>[] = [
    {
      key: 'name',
      title: t('depts.name'),
      render: (d) => <span className='font-medium'>{d.name}</span>,
    },
    { key: 'leader', title: t('depts.leader') },
    { key: 'phone', title: t('depts.phone') },
    { key: 'email', title: t('depts.email') },
    { key: 'sort', title: t('common.sort'), width: 'w-16' },
    {
      key: 'status',
      title: t('common.status'),
      width: 'w-20',
      render: (d) => <StatusBadge status={d.status} />,
    },
    {
      key: 'createdAt',
      title: t('common.createdAt'),
      render: (d) => formatDateTime(d.createdAt),
    },
    {
      key: 'actions',
      title: t('common.actions'),
      className: 'text-end',
      render: (d) => (
        <div className='flex justify-end gap-1'>
          <Can perm='system:dept:create'>
            <Button
              variant='ghost'
              size='sm'
              onClick={() => setTarget({ mode: 'create', parentId: d.id })}
            >
              <Plus /> {t('depts.addChild')}
            </Button>
          </Can>
          <Can perm='system:dept:update'>
            <Button
              variant='ghost'
              size='sm'
              onClick={() => setTarget({ mode: 'edit', item: d })}
            >
              <Pencil /> {t('common.edit')}
            </Button>
          </Can>
          <Can perm='system:dept:delete'>
            <ConfirmButton
              description={t('depts.deleteConfirm', { name: d.name })}
              onConfirm={() => deleteMut.mutateAsync(d.id)}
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
        title={t('depts.title')}
        description={t('depts.description')}
        actions={
          <Can perm='system:dept:create'>
            <Button
              onClick={() => setTarget({ mode: 'create', parentId: '0' })}
            >
              <Plus /> {t('depts.create')}
            </Button>
          </Can>
        }
      />
      <FilterBar>
        <Input
          placeholder={t('depts.searchPlaceholder')}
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
            setApplied({})
          }}
        >
          {t('common.reset')}
        </Button>
      </FilterBar>
      <DataTable
        columns={columns}
        data={tree}
        rowKey={(d) => d.id}
        getChildren={(d) => d.children}
        loading={isFetching}
      />

      {target && (
        <DeptFormDialog
          target={target}
          tree={hasFilter ? fullTree : tree}
          onClose={() => setTarget(undefined)}
          onSaved={() => {
            setTarget(undefined)
            refresh()
          }}
        />
      )}
    </Main>
  )
}
