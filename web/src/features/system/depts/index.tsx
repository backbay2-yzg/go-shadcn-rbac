import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Pencil, Plus, Search, Trash2 } from 'lucide-react'
import { toast } from 'sonner'
import { deptApi } from '@/api'
import type { Dept, Status } from '@/api/types'
import { formatDateTime } from '@/lib/format'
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
import { FilterBar, PageHeader } from '@/components/pro/page-header'
import { DeptFormDialog, type DeptFormTarget } from './dept-form-dialog'

const QUERY_KEY = 'depts'

export function DeptsPage() {
  const qc = useQueryClient()
  const [keyword, setKeyword] = useState('')
  const [status, setStatus] = useState('all')
  const [applied, setApplied] = useState<{ keyword?: string; status?: Status }>({})
  const [target, setTarget] = useState<DeptFormTarget>()

  const { data: tree = [], isFetching } = useQuery({
    queryKey: [QUERY_KEY, applied],
    queryFn: () => deptApi.listDepts(applied),
  })
  const { data: fullTree = [] } = useQuery({
    queryKey: [QUERY_KEY, 'all'],
    queryFn: () => deptApi.listDepts(),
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
      toast.success('已删除')
      refresh()
    },
  })

  const columns: Column<Dept>[] = [
    { key: 'name', title: '部门名称', render: (d) => <span className='font-medium'>{d.name}</span> },
    { key: 'leader', title: '负责人' },
    { key: 'phone', title: '联系电话' },
    { key: 'email', title: '邮箱' },
    { key: 'sort', title: '排序', width: 'w-16' },
    { key: 'status', title: '状态', width: 'w-20', render: (d) => <StatusBadge status={d.status} /> },
    { key: 'createdAt', title: '创建时间', render: (d) => formatDateTime(d.createdAt) },
    {
      key: 'actions',
      title: '操作',
      className: 'text-end',
      render: (d) => (
        <div className='flex justify-end gap-1'>
          <Can perm='system:dept:create'>
            <Button variant='ghost' size='sm' onClick={() => setTarget({ mode: 'create', parentId: d.id })}>
              <Plus /> 下级
            </Button>
          </Can>
          <Can perm='system:dept:update'>
            <Button variant='ghost' size='sm' onClick={() => setTarget({ mode: 'edit', item: d })}>
              <Pencil /> 编辑
            </Button>
          </Can>
          <Can perm='system:dept:delete'>
            <ConfirmButton
              description={`确定删除部门「${d.name}」吗？存在下级部门或用户时不可删除。`}
              onConfirm={() => deleteMut.mutateAsync(d.id)}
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
        title='部门管理'
        description='维护组织架构，供用户归属与数据权限使用'
        actions={
          <Can perm='system:dept:create'>
            <Button onClick={() => setTarget({ mode: 'create', parentId: '0' })}>
              <Plus /> 新增部门
            </Button>
          </Can>
        }
      />
      <FilterBar>
        <Input
          placeholder='部门名称 / 负责人'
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
        rowKey={(d) => d.id}
        getChildren={(d) => d.children}
        loading={isFetching}
      />

      {target && (
        <DeptFormDialog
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
