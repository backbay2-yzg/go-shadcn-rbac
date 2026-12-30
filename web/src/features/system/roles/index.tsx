import { useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { roleApi, type RoleQuery } from '@/api'
import {
  Database,
  Download,
  KeyRound,
  Pencil,
  Plus,
  Search,
  Trash2,
  Users,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import type { Role, Status } from '@/api/types'
import { formatDateTime } from '@/lib/format'
import { handleServerError } from '@/lib/handle-server-error'
import { useListQuery } from '@/hooks/use-list-query'
import { usePermission } from '@/hooks/use-permission'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Can } from '@/components/auth/can'
import { Main } from '@/components/layout/main'
import { DictBadge, StatusBadge } from '@/components/pro/badges'
import { DataTable, type Column } from '@/components/pro/data-table'
import { ConfirmButton } from '@/components/pro/dialogs'
import {
  FilterBar,
  PageHeader,
  StatusFilterSelect,
} from '@/components/pro/page-header'
import { RoleDataScopeDialog } from './role-data-scope-dialog'
import { RoleFormDialog } from './role-form-dialog'
import { RolePermissionDialog } from './role-permission-dialog'
import { RoleUsersDialog } from './role-users-dialog'

const QUERY_KEY = 'roles'
const ADMIN_CODES = ['super_admin', 'tenant_admin']

export function RolesPage() {
  const { t } = useTranslation()
  const can = usePermission()
  const qc = useQueryClient()
  const canAssignPerms = can('system:role:query') && can('system:role:assign')
  const [keyword, setKeyword] = useState('')
  const [status, setStatus] = useState('all')
  const [editing, setEditing] = useState<Role | null | undefined>(undefined)
  const [assigning, setAssigning] = useState<Role>()
  const [scoping, setScoping] = useState<Role>()
  const [managingUsers, setManagingUsers] = useState<Role>()

  const list = useListQuery<RoleQuery, Role>(QUERY_KEY, roleApi.listRoles, {})
  const refresh = () => {
    void qc.invalidateQueries({ queryKey: [QUERY_KEY] })
    void qc.invalidateQueries({ queryKey: ['role-options'] })
  }
  const apply = () =>
    list.search({
      keyword: keyword.trim() || undefined,
      status: status === 'all' ? undefined : (Number(status) as Status),
    })

  const deleteMut = useMutation({
    mutationFn: roleApi.deleteRole,
    onSuccess: () => {
      toast.success(t('common.deleted'))
      void refresh()
    },
  })

  const columns: Column<Role>[] = [
    {
      key: 'name',
      title: t('roles.name'),
      render: (r) => (
        <div className='flex items-center gap-2'>
          <span className='font-medium'>{r.name}</span>
          {r.builtin && <Badge variant='outline'>{t('common.builtin')}</Badge>}
        </div>
      ),
    },
    {
      key: 'code',
      title: t('roles.code'),
      render: (r) => <code className='text-xs'>{r.code}</code>,
    },
    {
      key: 'dataScope',
      title: t('roles.dataScope'),
      render: (r) => <DictBadge type='sys_data_scope' value={r.dataScope} />,
    },
    { key: 'sort', title: t('common.sort') },
    {
      key: 'status',
      title: t('common.status'),
      render: (r) => <StatusBadge status={r.status} />,
    },
    { key: 'remark', title: t('common.remark') },
    {
      key: 'createdAt',
      title: t('common.createdAt'),
      render: (r) => formatDateTime(r.createdAt),
    },
    {
      key: 'actions',
      title: t('common.actions'),
      className: 'text-end',
      render: (r) => {
        const isAdmin = ADMIN_CODES.includes(r.code)
        return (
          <div className='flex justify-end gap-1'>
            <Can perm='system:role:update'>
              <Button variant='ghost' size='sm' onClick={() => setEditing(r)}>
                <Pencil /> {t('common.edit')}
              </Button>
            </Can>
            {!isAdmin && canAssignPerms && (
              <>
                <Button
                  variant='ghost'
                  size='sm'
                  onClick={() => setAssigning(r)}
                >
                  <KeyRound /> {t('roles.assignPermissions')}
                </Button>
                <Button variant='ghost' size='sm' onClick={() => setScoping(r)}>
                  <Database /> {t('roles.dataPermission')}
                </Button>
              </>
            )}
            <Can perm='system:role:query'>
              <Button
                variant='ghost'
                size='sm'
                onClick={() => setManagingUsers(r)}
              >
                <Users /> {t('roles.manageUsers')}
              </Button>
            </Can>
            {!r.builtin && (
              <Can perm='system:role:delete'>
                <ConfirmButton
                  description={t('roles.deleteConfirm', { name: r.name })}
                  onConfirm={() => deleteMut.mutateAsync(r.id)}
                >
                  <Button
                    variant='ghost'
                    size='sm'
                    className='text-destructive'
                  >
                    <Trash2 /> {t('common.delete')}
                  </Button>
                </ConfirmButton>
              </Can>
            )}
          </div>
        )
      },
    },
  ]

  return (
    <Main className='flex flex-1 flex-col gap-4'>
      <PageHeader
        title={t('roles.title')}
        description={t('roles.description')}
        actions={
          <div className='flex items-center gap-2'>
            <Can perm='system:role:export'>
              <Button
                variant='outline'
                onClick={() =>
                  void roleApi
                    .exportRoles(list.filters)
                    .catch((e) => handleServerError(e))
                }
              >
                <Download /> {t('common.exportCsv')}
              </Button>
            </Can>
            <Can perm='system:role:create'>
              <Button onClick={() => setEditing(null)}>
                <Plus /> {t('roles.create')}
              </Button>
            </Can>
          </div>
        }
      />
      <FilterBar>
        <Input
          placeholder={t('roles.searchPlaceholder')}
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
        rowKey={(r) => r.id}
        loading={list.isFetching}
        pagination={list.pagination}
      />

      {editing !== undefined && (
        <RoleFormDialog
          role={editing}
          onClose={() => setEditing(undefined)}
          onSaved={() => {
            setEditing(undefined)
            void refresh()
          }}
        />
      )}
      {assigning && (
        <RolePermissionDialog
          role={assigning}
          onClose={() => setAssigning(undefined)}
        />
      )}
      {managingUsers && (
        <RoleUsersDialog
          role={managingUsers}
          onClose={() => setManagingUsers(undefined)}
        />
      )}
      {scoping && (
        <RoleDataScopeDialog
          role={scoping}
          onClose={() => setScoping(undefined)}
          onSaved={() => {
            setScoping(undefined)
            void refresh()
          }}
        />
      )}
    </Main>
  )
}
