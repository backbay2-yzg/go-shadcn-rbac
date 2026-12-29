import { useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Pencil, Plus, Search, Trash2 } from 'lucide-react'
import { toast } from 'sonner'
import { dictApi } from '@/api'
import type { DictData, DictType } from '@/api/types'
import { useListQuery } from '@/hooks/use-list-query'
import { cn } from '@/lib/utils'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Can } from '@/components/auth/can'
import { Main } from '@/components/layout/main'
import { StatusBadge } from '@/components/pro/badges'
import { DataTable, type Column } from '@/components/pro/data-table'
import { ConfirmButton } from '@/components/pro/dialogs'
import { FilterBar, PageHeader } from '@/components/pro/page-header'
import { DictDataFormDialog, DictTypeFormDialog } from './dict-form-dialogs'

export function DictsPage() {
  const qc = useQueryClient()
  const [keyword, setKeyword] = useState('')
  const [selectedId, setSelectedId] = useState<string>()
  const [editingType, setEditingType] = useState<DictType | null | undefined>(undefined)
  const [editingData, setEditingData] = useState<DictData | null | undefined>(undefined)

  const types = useListQuery('dict-types', dictApi.listDictTypes, { keyword: '' }, { pageSize: 50 })
  const activeType = types.data?.items.find((t) => t.id === selectedId) ?? types.data?.items[0]

  const items = useListQuery(
    `dict-data-${activeType?.code ?? ''}`,
    (q) => dictApi.listDictData({ ...q, typeCode: activeType!.code }),
    {},
    { enabled: !!activeType }
  )

  const refreshTypes = () => {
    void qc.invalidateQueries({ queryKey: ['dict-types'] })
    void qc.invalidateQueries({ queryKey: ['dict'] })
  }
  const refreshData = () => {
    if (activeType) {
      void qc.invalidateQueries({ queryKey: [`dict-data-${activeType.code}`] })
      void qc.invalidateQueries({ queryKey: ['dict', activeType.code] })
    }
  }

  const deleteTypeMut = useMutation({
    mutationFn: dictApi.deleteDictType,
    onSuccess: (_res, id) => {
      toast.success('已删除')
      if (selectedId === id) setSelectedId(undefined)
      refreshTypes()
    },
  })
  const deleteDataMut = useMutation({
    mutationFn: dictApi.deleteDictData,
    onSuccess: () => {
      toast.success('已删除')
      refreshData()
    },
  })

  const dataColumns: Column<DictData>[] = [
    {
      key: 'label',
      title: '标签',
      render: (d) =>
        d.tagType ? (
          <Badge variant={d.tagType as 'default' | 'secondary' | 'destructive' | 'outline'}>
            {d.label}
          </Badge>
        ) : (
          <span className='font-medium'>{d.label}</span>
        ),
    },
    { key: 'value', title: '键值', render: (d) => <code className='text-xs'>{d.value}</code> },
    { key: 'sort', title: '排序', width: 'w-16' },
    { key: 'status', title: '状态', width: 'w-20', render: (d) => <StatusBadge status={d.status} /> },
    { key: 'remark', title: '备注' },
    {
      key: 'actions',
      title: '操作',
      className: 'text-end',
      render: (d) => (
        <div className='flex justify-end gap-1'>
          <Can perm='system:dict:update'>
            <Button variant='ghost' size='sm' onClick={() => setEditingData(d)}>
              <Pencil /> 编辑
            </Button>
          </Can>
          <Can perm='system:dict:delete'>
            <ConfirmButton
              description={`确定删除字典项「${d.label}」吗？`}
              onConfirm={() => deleteDataMut.mutateAsync(d.id)}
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
        title='字典管理'
        description='维护全局枚举与选项字典，左侧选择类型、右侧维护字典项'
        actions={
          <Can perm='system:dict:create'>
            <Button onClick={() => setEditingType(null)}>
              <Plus /> 新增类型
            </Button>
          </Can>
        }
      />
      <div className='grid gap-4 lg:grid-cols-[320px_1fr]'>
        <Card className='flex h-fit flex-col gap-3 p-3'>
          <FilterBar>
            <Input
              placeholder='搜索类型名称 / 编码'
              value={keyword}
              onChange={(e) => setKeyword(e.target.value)}
              onKeyDown={(e) => e.key === 'Enter' && types.search({ keyword: keyword.trim() })}
              className='flex-1'
            />
            <Button size='icon' variant='outline' onClick={() => types.search({ keyword: keyword.trim() })}>
              <Search />
            </Button>
          </FilterBar>
          <div className='flex max-h-[60vh] flex-col gap-1 overflow-auto'>
            {(types.data?.items ?? []).map((t) => {
              const active = activeType?.id === t.id
              return (
                <div
                  key={t.id}
                  onClick={() => {
                    setSelectedId(t.id)
                    items.search({})
                  }}
                  className={cn(
                    'group flex cursor-pointer items-center justify-between gap-2 rounded-md border px-2.5 py-2 text-sm transition-colors',
                    active ? 'border-primary/40 bg-primary/10' : 'border-transparent hover:bg-muted'
                  )}
                >
                  <div className='min-w-0'>
                    <div className='flex items-center gap-1.5'>
                      <span className='truncate font-medium'>{t.name}</span>
                      {t.status === 2 && <Badge variant='destructive'>停用</Badge>}
                    </div>
                    <code className='block truncate text-xs text-muted-foreground'>{t.code}</code>
                  </div>
                  <div
                    className='flex shrink-0 items-center opacity-0 transition-opacity group-hover:opacity-100'
                    onClick={(e) => e.stopPropagation()}
                  >
                    <Can perm='system:dict:update'>
                      <Button variant='ghost' size='icon' className='size-7' onClick={() => setEditingType(t)}>
                        <Pencil className='size-3.5' />
                      </Button>
                    </Can>
                    <Can perm='system:dict:delete'>
                      <ConfirmButton
                        description={`确定删除字典类型「${t.name}」及其全部字典项吗？`}
                        onConfirm={() => deleteTypeMut.mutateAsync(t.id)}
                      >
                        <Button variant='ghost' size='icon' className='size-7 text-destructive'>
                          <Trash2 className='size-3.5' />
                        </Button>
                      </ConfirmButton>
                    </Can>
                  </div>
                </div>
              )
            })}
            {(types.data?.items.length ?? 0) === 0 && (
              <p className='p-6 text-center text-sm text-muted-foreground'>暂无字典类型</p>
            )}
          </div>
        </Card>

        <div className='flex min-w-0 flex-col gap-3'>
          <div className='flex items-center justify-between'>
            <div>
              <h3 className='font-semibold'>
                {activeType ? `${activeType.name}（${activeType.code}）` : '请选择字典类型'}
              </h3>
              {activeType?.remark && <p className='text-xs text-muted-foreground'>{activeType.remark}</p>}
            </div>
            {activeType && (
              <Can perm='system:dict:create'>
                <Button size='sm' onClick={() => setEditingData(null)}>
                  <Plus /> 新增字典项
                </Button>
              </Can>
            )}
          </div>
          <DataTable
            columns={dataColumns}
            data={items.data?.items}
            rowKey={(d) => d.id}
            loading={items.isFetching}
            pagination={items.pagination}
          />
        </div>
      </div>

      {editingType !== undefined && (
        <DictTypeFormDialog
          item={editingType}
          onClose={() => setEditingType(undefined)}
          onSaved={() => {
            setEditingType(undefined)
            refreshTypes()
          }}
        />
      )}
      {editingData !== undefined && activeType && (
        <DictDataFormDialog
          typeCode={activeType.code}
          item={editingData}
          onClose={() => setEditingData(undefined)}
          onSaved={() => {
            setEditingData(undefined)
            refreshData()
          }}
        />
      )}
    </Main>
  )
}
