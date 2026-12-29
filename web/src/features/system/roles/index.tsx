import { useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Database, KeyRound, Pencil, Plus, Search, Trash2 } from 'lucide-react'
import { toast } from 'sonner'
import { roleApi, type RoleQuery } from '@/api'
import type { Role, Status } from '@/api/types'
import { useListQuery } from '@/hooks/use-list-query'
import { formatDateTime } from '@/lib/format'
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
import { DictBadge, StatusBadge } from '@/components/pro/badges'
import { DataTable, type Column } from '@/components/pro/data-table'
import { ConfirmButton } from '@/components/pro/dialogs'
import { FilterBar, PageHeader } from '@/components/pro/page-header'
import { RoleDataScopeDialog } from './role-data-scope-dialog'
import { RoleFormDialog } from './role-form-dialog'
import { RolePermissionDialog } from './role-permission-dialog'

const QUERY_KEY = 'roles'
const ADMIN_CODES = ['super_admin', 'tenant_admin']

export function RolesPage() {
  const qc = useQueryClient()
  const [keyword, setKeyword] = useState('')
  const [status, setStatus] = useState('all')
  const [editing, setEditing] = useState<Role | null | undefined>(undefined)
  const [assigning, setAssigning] = useState<Role>()
  const [scoping, setScoping] = useState<Role>()

  const list = useListQuery<RoleQuery, Role>(QUERY_KEY, roleApi.listRoles, {})
  const refresh = () => qc.invalidateQueries({ queryKey: [QUERY_KEY] })
  const apply = () =>
    list.search({
      keyword: keyword.trim() || undefined,
      status: status === 'all' ? undefined : (Number(status) as Status),
    })

  const deleteMut = useMutation({
    mutationFn: roleApi.deleteRole,
    onSuccess: () => {
      toast.success('已删除')
      void refresh()
    },
  })

  const columns: Column<Role>[] = [
    {
      key: 'name',
      title: '角色名称',
      render: (r) => (
        <div className='flex items-center gap-2'>
          <span className='font-medium'>{r.name}</span>
          {r.builtin && <Badge variant='outline'>内置</Badge>}
        </div>
      ),
    },
    { key: 'code', title: '角色编码', render: (r) => <code className='text-xs'>{r.code}</code> },
    { key: 'dataScope', title: '数据范围', render: (r) => <DictBadge type='sys_data_scope' value={r.dataScope} /> },
    { key: 'sort', title: '排序' },
    { key: 'status', title: '状态', render: (r) => <StatusBadge status={r.status} /> },
    { key: 'remark', title: '备注' },
    { key: 'createdAt', title: '创建时间', render: (r) => formatDateTime(r.createdAt) },
    {
      key: 'actions',
      title: '操作',
      className: 'text-end',
      render: (r) => {
        const isAdmin = ADMIN_CODES.includes(r.code)
        return (
          <div className='flex justify-end gap-1'>
            <Can perm='system:role:update'>
              <Button variant='ghost' size='sm' onClick={() => setEditing(r)}>
                <Pencil /> 编辑
              </Button>
            </Can>
            {!isAdmin && (
              <Can perm='system:role:assign'>
                <Button variant='ghost' size='sm' onClick={() => setAssigning(r)}>
                  <KeyRound /> 分配权限
                </Button>
              </Can>
            )}
            {r.code !== 'super_admin' && (
              <Can perm='system:role:assign'>
                <Button variant='ghost' size='sm' onClick={() => setScoping(r)}>
                  <Database /> 数据权限
                </Button>
              </Can>
            )}
            {!r.builtin && (
              <Can perm='system:role:delete'>
                <ConfirmButton description={`确定删除角色「${r.name}」吗？`} onConfirm={() => deleteMut.mutateAsync(r.id)}>
                  <Button variant='ghost' size='sm' className='text-destructive'>
                    <Trash2 /> 删除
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
        title='角色管理'
        description='角色决定用户能访问的菜单、按钮（功能权限）以及能看到的数据范围（数据权限）'
        actions={
          <Can perm='system:role:create'>
            <Button onClick={() => setEditing(null)}>
              <Plus /> 新增角色
            </Button>
          </Can>
        }
      />
      <FilterBar>
        <Input
          placeholder='角色名称 / 编码'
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
      {assigning && <RolePermissionDialog role={assigning} onClose={() => setAssigning(undefined)} />}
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
