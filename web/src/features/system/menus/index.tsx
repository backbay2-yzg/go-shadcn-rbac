import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Pencil, Plus, Search, Trash2 } from 'lucide-react'
import { toast } from 'sonner'
import { permissionApi } from '@/api'
import type { Permission, PermissionType, Status } from '@/api/types'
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
import { DynamicIcon } from '@/components/pro/icon-picker'
import { FilterBar, PageHeader } from '@/components/pro/page-header'
import { MenuFormDialog, type MenuFormTarget } from './menu-form-dialog'

const QUERY_KEY = 'permissions'

const TYPE_META: Record<
  PermissionType,
  { label: string; variant: 'default' | 'secondary' | 'outline' }
> = {
  dir: { label: '目录', variant: 'outline' },
  menu: { label: '菜单', variant: 'default' },
  button: { label: '按钮', variant: 'secondary' },
  link: { label: '外链', variant: 'outline' },
}

export function MenusPage() {
  const qc = useQueryClient()
  const [keyword, setKeyword] = useState('')
  const [status, setStatus] = useState('all')
  const [applied, setApplied] = useState<{ keyword?: string; status?: Status }>({})
  const [target, setTarget] = useState<MenuFormTarget>()

  const { data: tree = [], isFetching } = useQuery({
    queryKey: [QUERY_KEY, applied],
    queryFn: () => permissionApi.listPermissions(applied),
  })
  // 完整树供弹窗选择上级使用
  const { data: fullTree = [] } = useQuery({
    queryKey: [QUERY_KEY, 'all'],
    queryFn: () => permissionApi.listPermissions(),
  })

  const refresh = () => {
    void qc.invalidateQueries({ queryKey: [QUERY_KEY] })
    void qc.invalidateQueries({ queryKey: ['assignable-permissions'] })
  }

  const apply = () =>
    setApplied({
      keyword: keyword.trim() || undefined,
      status: status === 'all' ? undefined : (Number(status) as Status),
    })

  const deleteMut = useMutation({
    mutationFn: permissionApi.deletePermission,
    onSuccess: () => {
      toast.success('已删除')
      refresh()
    },
  })

  const columns: Column<Permission>[] = [
    {
      key: 'title',
      title: '名称',
      render: (p) => (
        <div className='flex items-center gap-1.5'>
          <DynamicIcon name={p.icon} className='size-4 text-muted-foreground' />
          <span className='font-medium'>{p.title}</span>
          {p.platformOnly && <Badge variant='outline'>平台</Badge>}
          {p.feature && <Badge variant='secondary'>{p.feature}</Badge>}
        </div>
      ),
    },
    {
      key: 'type',
      title: '类型',
      render: (p) => {
        const m = TYPE_META[p.type]
        return <Badge variant={m.variant}>{m.label}</Badge>
      },
    },
    {
      key: 'code',
      title: '权限码',
      render: (p) => (p.code ? <code className='text-xs'>{p.code}</code> : '-'),
    },
    {
      key: 'path',
      title: '路径',
      render: (p) => (p.path ? <code className='text-xs'>{p.path}</code> : '-'),
    },
    { key: 'sort', title: '排序', width: 'w-16' },
    {
      key: 'visible',
      title: '显示',
      width: 'w-16',
      render: (p) => (p.type === 'button' ? '-' : p.visible ? '是' : '隐藏'),
    },
    {
      key: 'status',
      title: '状态',
      width: 'w-20',
      render: (p) => <StatusBadge status={p.status} />,
    },
    {
      key: 'actions',
      title: '操作',
      className: 'text-end',
      render: (p) => (
        <div className='flex justify-end gap-1'>
          {(p.type === 'dir' || p.type === 'menu') && (
            <Can perm='system:menu:create'>
              <Button
                variant='ghost'
                size='sm'
                onClick={() =>
                  setTarget({
                    mode: 'create',
                    parentId: p.id,
                    defaultType: p.type === 'dir' ? 'menu' : 'button',
                    platformOnly: p.platformOnly,
                    feature: p.feature,
                  })
                }
              >
                <Plus /> 下级
              </Button>
            </Can>
          )}
          <Can perm='system:menu:update'>
            <Button variant='ghost' size='sm' onClick={() => setTarget({ mode: 'edit', item: p })}>
              <Pencil /> 编辑
            </Button>
          </Can>
          <Can perm='system:menu:delete'>
            <ConfirmButton
              description={`确定删除「${p.title}」吗？存在子项时不可删除。`}
              onConfirm={() => deleteMut.mutateAsync(p.id)}
            >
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
        title='菜单管理'
        description='维护全局菜单、按钮与权限码；菜单的权限码同时作为页面列表接口鉴权依据'
        actions={
          <Can perm='system:menu:create'>
            <Button onClick={() => setTarget({ mode: 'create', parentId: '0', defaultType: 'dir' })}>
              <Plus /> 新增菜单
            </Button>
          </Can>
        }
      />
      <FilterBar>
        <Input
          placeholder='名称 / 权限码 / 路径'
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
            setApplied({})
          }}
        >
          重置
        </Button>
      </FilterBar>
      <DataTable
        columns={columns}
        data={tree}
        rowKey={(p) => p.id}
        getChildren={(p) => p.children}
        defaultExpandDepth={1}
        loading={isFetching}
      />

      {target && (
        <MenuFormDialog
          target={target}
          tree={fullTree}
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
