import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { KeyRound, Pencil, Plus, Search, Trash2 } from 'lucide-react'
import { toast } from 'sonner'
import { deptApi, userApi, type UserQuery } from '@/api'
import type { Dept, Status, User } from '@/api/types'
import { usePermission } from '@/hooks/use-permission'
import { useListQuery } from '@/hooks/use-list-query'
import { formatDateTime } from '@/lib/format'
import { cn } from '@/lib/utils'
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
import { FilterBar, PageHeader } from '@/components/pro/page-header'
import { ResetPasswordDialog } from './reset-password-dialog'
import { UserFormDialog } from './user-form-dialog'

const QUERY_KEY = 'users'

export function UsersPage() {
  const can = usePermission()
  const qc = useQueryClient()
  const [keyword, setKeyword] = useState('')
  const [status, setStatus] = useState<string>('all')
  const [deptId, setDeptId] = useState<string>()
  const [editing, setEditing] = useState<User | null | undefined>(undefined) // undefined=关闭, null=新增
  const [resetting, setResetting] = useState<User>()

  const list = useListQuery<UserQuery, User>(QUERY_KEY, userApi.listUsers, {})
  const refresh = () => qc.invalidateQueries({ queryKey: [QUERY_KEY] })

  const apply = (patch: Partial<UserQuery> = {}) =>
    list.search({
      keyword: keyword.trim() || undefined,
      status: status === 'all' ? undefined : (Number(status) as Status),
      deptId,
      ...patch,
    })

  const statusMut = useMutation({
    mutationFn: ({ id, status }: { id: string; status: Status }) => userApi.updateUserStatus(id, status),
    onSuccess: () => {
      toast.success('状态已更新')
      void refresh()
    },
  })
  const deleteMut = useMutation({
    mutationFn: userApi.deleteUser,
    onSuccess: () => {
      toast.success('已删除')
      void refresh()
    },
  })

  const columns: Column<User>[] = [
    { key: 'username', title: '账号', render: (u) => <span className='font-medium'>{u.username}</span> },
    { key: 'nickname', title: '昵称' },
    { key: 'deptName', title: '部门' },
    {
      key: 'roles',
      title: '角色',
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
    { key: 'phone', title: '手机号' },
    {
      key: 'status',
      title: '状态',
      render: (u) =>
        can('system:user:update') ? (
          <Switch
            checked={u.status === 1}
            onCheckedChange={(v) => statusMut.mutate({ id: u.id, status: v ? 1 : 2 })}
          />
        ) : (
          <StatusBadge status={u.status} />
        ),
    },
    { key: 'lastLoginAt', title: '最近登录', render: (u) => formatDateTime(u.lastLoginAt) },
    { key: 'createdAt', title: '创建时间', render: (u) => formatDateTime(u.createdAt) },
    {
      key: 'actions',
      title: '操作',
      className: 'text-end',
      render: (u) => (
        <div className='flex justify-end gap-1'>
          <Can perm='system:user:update'>
            <Button variant='ghost' size='sm' onClick={() => setEditing(u)}>
              <Pencil /> 编辑
            </Button>
          </Can>
          <Can perm='system:user:resetPwd'>
            <Button variant='ghost' size='sm' onClick={() => setResetting(u)}>
              <KeyRound /> 重置密码
            </Button>
          </Can>
          <Can perm='system:user:delete'>
            <ConfirmButton description={`确定删除用户「${u.username}」吗？`} onConfirm={() => deleteMut.mutateAsync(u.id)}>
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
        title='用户管理'
        description='管理系统用户、所属部门与角色'
        actions={
          <Can perm='system:user:create'>
            <Button onClick={() => setEditing(null)}>
              <Plus /> 新增用户
            </Button>
          </Can>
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
              placeholder='账号 / 昵称 / 手机 / 邮箱'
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
            <Button onClick={() => apply()}>
              <Search /> 查询
            </Button>
            <Button
              variant='outline'
              onClick={() => {
                setKeyword('')
                setStatus('all')
                setDeptId(undefined)
                list.search({})
              }}
            >
              重置
            </Button>
          </FilterBar>
          <DataTable
            columns={columns}
            data={list.data?.items}
            rowKey={(u) => u.id}
            loading={list.isFetching}
            pagination={list.pagination}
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
      {resetting && <ResetPasswordDialog user={resetting} onClose={() => setResetting(undefined)} />}
    </Main>
  )
}

/** 左侧部门树筛选 */
function DeptPanel({ value, onChange }: { value?: string; onChange: (id?: string) => void }) {
  const { data = [] } = useQuery({ queryKey: ['dept-options'], queryFn: deptApi.listDeptOptions })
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
      <div className='px-2 py-1 text-xs font-medium text-muted-foreground'>部门</div>
      <button
        type='button'
        onClick={() => onChange(undefined)}
        className={cn('rounded px-2 py-1.5 text-start text-sm hover:bg-muted', !value && 'bg-primary/10 font-medium text-primary')}
      >
        全部
      </button>
      {render(data, 0)}
    </Card>
  )
}
