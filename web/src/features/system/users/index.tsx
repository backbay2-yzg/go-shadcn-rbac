import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { deptApi, postApi, userApi, type UserQuery } from '@/api'
import {
  Download,
  KeyRound,
  Pencil,
  Plus,
  Search,
  ShieldOff,
  Trash2,
  Unlock,
  Upload,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import type { Dept, Status, User } from '@/api/types'
import { formatDateTime } from '@/lib/format'
import { handleServerError } from '@/lib/handle-server-error'
import { cn } from '@/lib/utils'
import { useListQuery } from '@/hooks/use-list-query'
import { usePermission } from '@/hooks/use-permission'
import { useFeature } from '@/hooks/use-public-config'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Switch } from '@/components/ui/switch'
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
import { ResetPasswordDialog } from './reset-password-dialog'
import { UserFormDialog } from './user-form-dialog'
import { UserImportDialog } from './user-import-dialog'

const QUERY_KEY = 'users'

export function UsersPage() {
  const { t } = useTranslation()
  const can = usePermission()
  const mfaEnabled = useFeature('mfa')
  const qc = useQueryClient()
  const [keyword, setKeyword] = useState('')
  const [status, setStatus] = useState<string>('all')
  const [postId, setPostId] = useState<string>('all')
  const [deptId, setDeptId] = useState<string>()
  const [editing, setEditing] = useState<User | null | undefined>(undefined)
  const [resetting, setResetting] = useState<User>()
  const [importing, setImporting] = useState(false)
  const [selected, setSelected] = useState<string[]>([])

  const { data: postOptions = [] } = useQuery({
    queryKey: ['post-options'],
    queryFn: postApi.listPostOptions,
  })

  const list = useListQuery<UserQuery, User>(QUERY_KEY, userApi.listUsers, {})
  const refresh = () => {
    setSelected([])
    return qc.invalidateQueries({ queryKey: [QUERY_KEY] })
  }

  const batchStatusMut = useMutation({
    mutationFn: ({ ids, status }: { ids: string[]; status: Status }) =>
      userApi.batchUpdateUserStatus(ids, status),
    onSuccess: () => {
      toast.success(t('common.statusUpdated'))
      void refresh()
    },
  })
  const batchDeleteMut = useMutation({
    mutationFn: userApi.batchDeleteUsers,
    onSuccess: () => {
      toast.success(t('common.deleted'))
      void refresh()
    },
  })

  const apply = (patch: Partial<UserQuery> = {}) => {
    setSelected([])
    list.search({
      keyword: keyword.trim() || undefined,
      status: status === 'all' ? undefined : (Number(status) as Status),
      deptId,
      postId: postId === 'all' ? undefined : postId,
      ...patch,
    })
  }

  const statusMut = useMutation({
    mutationFn: ({ id, status }: { id: string; status: Status }) =>
      userApi.updateUserStatus(id, status),
    onSuccess: () => {
      toast.success(t('common.statusUpdated'))
      void refresh()
    },
  })
  const deleteMut = useMutation({
    mutationFn: userApi.deleteUser,
    onSuccess: () => {
      toast.success(t('common.deleted'))
      void refresh()
    },
  })
  const unlockMut = useMutation({
    mutationFn: userApi.unlockUser,
    onSuccess: () => toast.success(t('users.unlocked')),
  })
  const resetMfaMut = useMutation({
    mutationFn: userApi.resetUserMFA,
    onSuccess: () => toast.success(t('mfa.resetUserMfaSuccess')),
  })

  const columns: Column<User>[] = [
    {
      key: 'username',
      title: t('users.username'),
      render: (u) => <span className='font-medium'>{u.username}</span>,
    },
    { key: 'nickname', title: t('users.nickname') },
    { key: 'deptName', title: t('users.dept') },
    {
      key: 'roles',
      title: t('users.roles'),
      render: (u) =>
        u.roles.length ? (
          <div className='flex flex-wrap gap-1'>
            {u.roles.map((r) => (
              <Badge key={r.id} variant='secondary'>
                {r.name}
              </Badge>
            ))}
          </div>
        ) : (
          '-'
        ),
    },
    {
      key: 'posts',
      title: t('users.posts'),
      render: (u) =>
        u.posts?.length ? (
          <div className='flex flex-wrap gap-1'>
            {u.posts.map((p) => (
              <Badge key={p.id} variant='outline'>
                {p.name}
              </Badge>
            ))}
          </div>
        ) : (
          '-'
        ),
    },
    { key: 'phone', title: t('users.phone') },
    {
      key: 'status',
      title: t('common.status'),
      render: (u) =>
        can('system:user:update') ? (
          <Switch
            checked={u.status === 1}
            onCheckedChange={(v) =>
              statusMut.mutate({ id: u.id, status: v ? 1 : 2 })
            }
          />
        ) : (
          <StatusBadge status={u.status} />
        ),
    },
    {
      key: 'lastLoginAt',
      title: t('users.lastLogin'),
      render: (u) => formatDateTime(u.lastLoginAt),
    },
    {
      key: 'createdAt',
      title: t('common.createdAt'),
      render: (u) => formatDateTime(u.createdAt),
    },
    {
      key: 'actions',
      title: t('common.actions'),
      className: 'text-end',
      render: (u) => (
        <div className='flex justify-end gap-1'>
          <Can perm='system:user:update'>
            <Button variant='ghost' size='sm' onClick={() => setEditing(u)}>
              <Pencil /> {t('common.edit')}
            </Button>
          </Can>
          <Can perm='system:user:resetPwd'>
            <Button variant='ghost' size='sm' onClick={() => setResetting(u)}>
              <KeyRound /> {t('users.resetPwd')}
            </Button>
          </Can>
          <Can perm='system:user:unlock'>
            <Button
              variant='ghost'
              size='sm'
              onClick={() => unlockMut.mutate(u.id)}
              disabled={unlockMut.isPending}
            >
              <Unlock /> {t('users.unlock')}
            </Button>
          </Can>
          {mfaEnabled && (
            <Can perm='system:user:resetMfa'>
              <ConfirmButton
                title={t('mfa.resetUserMfa')}
                description={t('mfa.resetUserMfaConfirm', {
                  username: u.username,
                })}
                destructive
                onConfirm={() => resetMfaMut.mutateAsync(u.id)}
              >
                <Button variant='ghost' size='sm'>
                  <ShieldOff /> {t('mfa.resetUserMfa')}
                </Button>
              </ConfirmButton>
            </Can>
          )}
          <Can perm='system:user:delete'>
            <ConfirmButton
              description={t('users.deleteConfirm', { username: u.username })}
              onConfirm={() => deleteMut.mutateAsync(u.id)}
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
        title={t('users.title')}
        description={t('users.description')}
        actions={
          <div className='flex flex-wrap items-center gap-2'>
            {selected.length > 0 && (
              <>
                <Can perm='system:user:update'>
                  <Button
                    variant='outline'
                    size='sm'
                    onClick={() =>
                      batchStatusMut.mutate({ ids: selected, status: 1 })
                    }
                  >
                    {t('common.batchEnable')} ({selected.length})
                  </Button>
                  <Button
                    variant='outline'
                    size='sm'
                    onClick={() =>
                      batchStatusMut.mutate({ ids: selected, status: 2 })
                    }
                  >
                    {t('common.batchDisable')} ({selected.length})
                  </Button>
                </Can>
                <Can perm='system:user:delete'>
                  <ConfirmButton
                    title={t('common.batchDelete')}
                    description={t('users.batchDeleteConfirm', {
                      count: selected.length,
                    })}
                    destructive
                    onConfirm={() => batchDeleteMut.mutateAsync(selected)}
                  >
                    <Button variant='destructive' size='sm'>
                      <Trash2 /> {t('common.batchDelete')} ({selected.length})
                    </Button>
                  </ConfirmButton>
                </Can>
              </>
            )}
            <Can perm='system:user:import'>
              <Button variant='outline' onClick={() => setImporting(true)}>
                <Upload /> {t('users.import')}
              </Button>
            </Can>
            <Can perm='system:user:export'>
              <Button
                variant='outline'
                onClick={() =>
                  void userApi
                    .exportUsers(list.filters)
                    .catch((e) => handleServerError(e))
                }
              >
                <Download /> {t('common.exportCsv')}
              </Button>
            </Can>
            <Can perm='system:user:create'>
              <Button onClick={() => setEditing(null)}>
                <Plus /> {t('users.create')}
              </Button>
            </Can>
          </div>
        }
      />
      <div className='flex flex-col gap-4 lg:flex-row'>
        <DeptPanel
          value={deptId}
          onChange={(id) => {
            setDeptId(id)
            apply({ deptId: id })
          }}
        />
        <div className='flex min-w-0 flex-1 flex-col gap-3'>
          <FilterBar>
            <Input
              placeholder={t('users.searchPlaceholder')}
              value={keyword}
              onChange={(e) => setKeyword(e.target.value)}
              onKeyDown={(e) => e.key === 'Enter' && apply()}
              className='w-60'
            />
            <StatusFilterSelect value={status} onChange={setStatus} />
            {postOptions.length > 0 && (
              <Select value={postId} onValueChange={setPostId}>
                <SelectTrigger className='w-36'>
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value='all'>{t('users.allPosts')}</SelectItem>
                  {postOptions.map((p) => (
                    <SelectItem key={p.id} value={p.id}>
                      {p.name}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            )}
            <Button onClick={() => apply()}>
              <Search /> {t('common.search')}
            </Button>
            <Button
              variant='outline'
              onClick={() => {
                setKeyword('')
                setStatus('all')
                setPostId('all')
                setDeptId(undefined)
                setSelected([])
                list.search({})
              }}
            >
              {t('common.reset')}
            </Button>
          </FilterBar>
          <DataTable
            columns={columns}
            data={list.data?.items}
            rowKey={(u) => u.id}
            loading={list.isFetching}
            pagination={{
              ...list.pagination,
              onChange: (p, s) => {
                setSelected([])
                list.pagination.onChange(p, s)
              },
            }}
            selectedKeys={
              can('system:user:delete') || can('system:user:update')
                ? selected
                : undefined
            }
            onSelectedKeysChange={
              can('system:user:delete') || can('system:user:update')
                ? setSelected
                : undefined
            }
          />
        </div>
      </div>

      {editing !== undefined && (
        <UserFormDialog
          user={editing}
          onClose={() => setEditing(undefined)}
          onSaved={() => {
            setEditing(undefined)
            void refresh()
          }}
        />
      )}
      {resetting && (
        <ResetPasswordDialog
          user={resetting}
          onClose={() => setResetting(undefined)}
        />
      )}
      {importing && (
        <UserImportDialog
          onClose={() => setImporting(false)}
          onImported={() => void refresh()}
        />
      )}
    </Main>
  )
}

/** 左侧部门树筛选 */
function DeptPanel({
  value,
  onChange,
}: {
  value?: string
  onChange: (id?: string) => void
}) {
  const { t } = useTranslation()
  const { data = [] } = useQuery({
    queryKey: ['dept-options'],
    queryFn: deptApi.listDeptOptions,
  })
  const render = (items: Dept[], depth: number) =>
    items.map((d) => (
      <div key={d.id}>
        <button
          type='button'
          onClick={() => onChange(value === d.id ? undefined : d.id)}
          className={cn(
            'w-full truncate rounded px-2 py-1.5 text-start text-sm hover:bg-muted',
            value === d.id && 'bg-primary/10 font-medium text-primary'
          )}
          style={{ paddingInlineStart: 8 + depth * 14 }}
        >
          {d.name}
        </button>
        {d.children?.length ? render(d.children, depth + 1) : null}
      </div>
    ))
  return (
    <Card className='h-fit w-full gap-1 p-2 lg:w-56'>
      <div className='px-2 py-1 text-xs font-medium text-muted-foreground'>
        {t('users.dept')}
      </div>
      <button
        type='button'
        onClick={() => onChange(undefined)}
        className={cn(
          'rounded px-2 py-1.5 text-start text-sm hover:bg-muted',
          !value && 'bg-primary/10 font-medium text-primary'
        )}
      >
        {t('common.all')}
      </button>
      {render(data, 0)}
    </Card>
  )
}
