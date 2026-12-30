import { useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { roleApi } from '@/api'
import { Search, UserMinus, UserPlus } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import type { PageParams, Role, RoleUserItem } from '@/api/types'
import { useListQuery } from '@/hooks/use-list-query'
import { usePermission } from '@/hooks/use-permission'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { StatusBadge } from '@/components/pro/badges'
import { DataTable, type Column } from '@/components/pro/data-table'

export function RoleUsersDialog({
  role,
  onClose,
}: {
  role: Role
  onClose: () => void
}) {
  const { t } = useTranslation()
  const can = usePermission()
  const canAssign = can('system:role:assign')
  const qc = useQueryClient()
  const [tab, setTab] = useState<'assigned' | 'unassigned'>('assigned')
  const [keyword, setKeyword] = useState('')
  const [selected, setSelected] = useState<string[]>([])

  const assigned = tab === 'assigned'
  const queryKey = `role-users-${role.id}-${tab}`
  const list = useListQuery<
    PageParams & { keyword?: string; assigned?: boolean },
    RoleUserItem
  >(queryKey, (q) => roleApi.listRoleUsers(role.id, { ...q, assigned }), {})

  const refreshAll = () => {
    setSelected([])
    void qc.invalidateQueries({ queryKey: [`role-users-${role.id}-assigned`] })
    void qc.invalidateQueries({
      queryKey: [`role-users-${role.id}-unassigned`],
    })
    void qc.invalidateQueries({ queryKey: ['users'] })
  }

  const assignMut = useMutation({
    mutationFn: (ids: string[]) => roleApi.assignRoleUsers(role.id, ids),
    onSuccess: () => {
      toast.success(t('roles.usersAssigned'))
      refreshAll()
    },
  })

  const unassignMut = useMutation({
    mutationFn: (ids: string[]) => roleApi.unassignRoleUsers(role.id, ids),
    onSuccess: () => {
      toast.success(t('roles.usersUnassigned'))
      refreshAll()
    },
  })

  const columns: Column<RoleUserItem>[] = [
    {
      key: 'username',
      title: t('users.username'),
      render: (u) => <span className='font-medium'>{u.username}</span>,
    },
    { key: 'nickname', title: t('users.nickname') },
    { key: 'deptName', title: t('users.dept') },
    { key: 'phone', title: t('users.phone') },
    {
      key: 'status',
      title: t('common.status'),
      render: (u) => <StatusBadge status={u.status} />,
    },
    ...(canAssign
      ? [
          {
            key: 'actions',
            title: t('common.actions'),
            className: 'text-end',
            render: (u: RoleUserItem) =>
              assigned ? (
                <Button
                  size='sm'
                  variant='ghost'
                  className='text-destructive'
                  onClick={() => unassignMut.mutate([u.id])}
                >
                  <UserMinus className='size-4' />
                  {t('roles.unassign')}
                </Button>
              ) : (
                <Button
                  size='sm'
                  variant='ghost'
                  onClick={() => assignMut.mutate([u.id])}
                >
                  <UserPlus className='size-4' />
                  {t('roles.assign')}
                </Button>
              ),
          },
        ]
      : []),
  ]

  const applySearch = () => {
    setSelected([])
    list.search({ keyword: keyword.trim() || undefined })
  }

  return (
    <Dialog open onOpenChange={(o) => !o && onClose()}>
      <DialogContent className='sm:max-w-4xl'>
        <DialogHeader>
          <DialogTitle>
            {t('roles.manageUsersTitle', { name: role.name })}
          </DialogTitle>
          <DialogDescription>{t('roles.manageUsersDesc')}</DialogDescription>
        </DialogHeader>
        <div className='flex flex-wrap items-center justify-between gap-2'>
          <Tabs
            value={tab}
            onValueChange={(v) => {
              setTab(v as 'assigned' | 'unassigned')
              setSelected([])
              setKeyword('')
              list.search({})
            }}
          >
            <TabsList>
              <TabsTrigger value='assigned'>
                {t('roles.assignedUsers')}
              </TabsTrigger>
              <TabsTrigger value='unassigned'>
                {t('roles.unassignedUsers')}
              </TabsTrigger>
            </TabsList>
          </Tabs>

          <div className='flex items-center gap-2'>
            <Input
              className='w-56'
              placeholder={t('users.searchPlaceholder')}
              value={keyword}
              onChange={(e) => setKeyword(e.target.value)}
              onKeyDown={(e) => e.key === 'Enter' && applySearch()}
            />
            <Button size='sm' onClick={applySearch}>
              <Search className='size-4' />
            </Button>
            {canAssign &&
              selected.length > 0 &&
              (assigned ? (
                <Button
                  size='sm'
                  variant='destructive'
                  onClick={() => unassignMut.mutate(selected)}
                >
                  <UserMinus className='size-4' />
                  {t('roles.batchUnassign')} ({selected.length})
                </Button>
              ) : (
                <Button size='sm' onClick={() => assignMut.mutate(selected)}>
                  <UserPlus className='size-4' />
                  {t('roles.batchAssign')} ({selected.length})
                </Button>
              ))}
          </div>
        </div>

        <DataTable
          columns={columns}
          data={list.data?.items ?? []}
          rowKey={(u) => u.id}
          loading={list.isFetching}
          pagination={{
            ...list.pagination,
            onChange: (p, s) => {
              setSelected([])
              list.pagination.onChange(p, s)
            },
          }}
          selectedKeys={canAssign ? selected : undefined}
          onSelectedKeysChange={canAssign ? setSelected : undefined}
        />
      </DialogContent>
    </Dialog>
  )
}
