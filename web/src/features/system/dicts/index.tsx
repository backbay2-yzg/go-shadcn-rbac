import { useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { dictApi } from '@/api'
import { translateDict } from '@/i18n'
import { Pencil, Plus, Search, SlidersHorizontal, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import type { DictData, DictType } from '@/api/types'
import { useAuthStore } from '@/stores/auth-store'
import { cn } from '@/lib/utils'
import { useListQuery } from '@/hooks/use-list-query'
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
  const { t } = useTranslation()
  const qc = useQueryClient()
  const isPlatform = useAuthStore((s) => !!s.me?.tenant.isPlatform)
  const [keyword, setKeyword] = useState('')
  const [selectedId, setSelectedId] = useState<string>()
  const [editingType, setEditingType] = useState<DictType | null | undefined>(
    undefined
  )
  const [editingData, setEditingData] = useState<DictData | null | undefined>(
    undefined
  )

  const types = useListQuery(
    'dict-types',
    dictApi.listDictTypes,
    { keyword: '' },
    { pageSize: 50 }
  )
  const activeType =
    types.data?.items.find((dt) => dt.id === selectedId) ?? types.data?.items[0]

  const items = useListQuery(
    `dict-data-${activeType?.code ?? ''}-${activeType?.inherited ? 'p' : 't'}`,
    (q) => dictApi.listDictData({ ...q, typeCode: activeType!.code }),
    {},
    { enabled: !!activeType }
  )

  const refreshTypes = () => {
    void qc.invalidateQueries({ queryKey: ['dict-types'] })
    void qc.invalidateQueries({ queryKey: ['dict'] })
    void qc.invalidateQueries({
      predicate: (q) =>
        typeof q.queryKey[0] === 'string' &&
        q.queryKey[0].startsWith('dict-data-'),
    })
  }
  const refreshData = () => {
    if (activeType) {
      void qc.invalidateQueries({
        queryKey: [
          `dict-data-${activeType.code}-${activeType.inherited ? 'p' : 't'}`,
        ],
      })
      void qc.invalidateQueries({ queryKey: ['dict'] })
    }
  }

  const overrideTypeMut = useMutation({
    mutationFn: dictApi.overrideDictType,
    onSuccess: (res) => {
      toast.success(t('dicts.overrideSuccess'))
      setSelectedId(res.id)
      refreshTypes()
    },
  })
  const deleteTypeMut = useMutation({
    mutationFn: dictApi.deleteDictType,
    onSuccess: (_res, id) => {
      toast.success(t('common.deleted'))
      if (selectedId === id) setSelectedId(undefined)
      refreshTypes()
    },
  })
  const deleteDataMut = useMutation({
    mutationFn: dictApi.deleteDictData,
    onSuccess: () => {
      toast.success(t('common.deleted'))
      refreshData()
    },
  })

  const dataColumns: Column<DictData>[] = [
    {
      key: 'label',
      title: t('dicts.label'),
      render: (d) => {
        const display = translateDict(d.label, d.i18nKey)
        return d.tagType ? (
          <Badge
            variant={
              d.tagType as 'default' | 'secondary' | 'destructive' | 'outline'
            }
          >
            {display}
          </Badge>
        ) : (
          <span className='font-medium'>{display}</span>
        )
      },
    },
    {
      key: 'value',
      title: t('dicts.value'),
      render: (d) => <code className='text-xs'>{d.value}</code>,
    },
    {
      key: 'i18nKey',
      title: t('dicts.i18nKey'),
      render: (d) =>
        d.i18nKey ? <code className='text-xs'>{d.i18nKey}</code> : '-',
    },
    { key: 'sort', title: t('common.sort'), width: 'w-16' },
    {
      key: 'status',
      title: t('common.status'),
      width: 'w-20',
      render: (d) => <StatusBadge status={d.status} />,
    },
    { key: 'remark', title: t('common.remark') },
    {
      key: 'actions',
      title: t('common.actions'),
      className: 'text-end',
      render: (d) =>
        d.inherited ? null : (
          <div className='flex justify-end gap-1'>
            <Can perm='system:dict:update'>
              <Button
                variant='ghost'
                size='sm'
                onClick={() => setEditingData(d)}
              >
                <Pencil /> {t('common.edit')}
              </Button>
            </Can>
            <Can perm='system:dict:delete'>
              <ConfirmButton
                description={t('dicts.deleteDataConfirm', {
                  label: translateDict(d.label, d.i18nKey),
                })}
                onConfirm={() => deleteDataMut.mutateAsync(d.id)}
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
        title={t('dicts.title')}
        description={
          isPlatform
            ? t('dicts.descriptionPlatform')
            : t('dicts.descriptionTenant')
        }
        actions={
          <Can perm='system:dict:create'>
            <Button onClick={() => setEditingType(null)}>
              <Plus /> {t('dicts.createType')}
            </Button>
          </Can>
        }
      />
      <div className='grid gap-4 lg:grid-cols-[340px_1fr]'>
        <Card className='flex h-fit flex-col gap-3 p-3'>
          <FilterBar>
            <Input
              placeholder={t('dicts.searchTypePlaceholder')}
              value={keyword}
              onChange={(e) => setKeyword(e.target.value)}
              onKeyDown={(e) =>
                e.key === 'Enter' && types.search({ keyword: keyword.trim() })
              }
              className='flex-1'
            />
            <Button
              size='icon'
              variant='outline'
              onClick={() => types.search({ keyword: keyword.trim() })}
            >
              <Search />
            </Button>
          </FilterBar>
          <div className='flex max-h-[60vh] flex-col gap-1 overflow-auto'>
            {(types.data?.items ?? []).map((dt) => {
              const active =
                activeType?.id === dt.id &&
                activeType?.inherited === dt.inherited
              return (
                <div
                  key={`${dt.inherited ? 'p' : 't'}-${dt.id}`}
                  onClick={() => {
                    setSelectedId(dt.id)
                    items.search({})
                  }}
                  className={cn(
                    'group flex cursor-pointer items-center justify-between gap-2 rounded-md border px-2.5 py-2 text-sm transition-colors',
                    active
                      ? 'border-primary/40 bg-primary/10'
                      : 'border-transparent hover:bg-muted'
                  )}
                >
                  <div className='min-w-0'>
                    <div className='flex flex-wrap items-center gap-1'>
                      <span className='truncate font-medium'>{dt.name}</span>
                      {dt.builtin && (
                        <Badge variant='outline'>{t('common.builtin')}</Badge>
                      )}
                      {isPlatform && dt.overridable && (
                        <Badge variant='secondary'>
                          {t('dicts.overridableBadge')}
                        </Badge>
                      )}
                      {!isPlatform && dt.inherited && !dt.builtin && (
                        <Badge variant='secondary'>
                          {t('dicts.inheritedBadge')}
                        </Badge>
                      )}
                      {!isPlatform && !dt.inherited && dt.overridden && (
                        <Badge variant='default'>
                          {t('dicts.overriddenBadge')}
                        </Badge>
                      )}
                      {!isPlatform && !dt.inherited && !dt.overridden && (
                        <Badge variant='outline'>
                          {t('dicts.tenantCustomBadge')}
                        </Badge>
                      )}
                      {dt.status === 2 && (
                        <Badge variant='destructive'>
                          {t('common.disabled')}
                        </Badge>
                      )}
                    </div>
                    <code className='block truncate text-xs text-muted-foreground'>
                      {dt.code}
                    </code>
                  </div>
                  <div
                    className='flex shrink-0 items-center opacity-0 transition-opacity group-hover:opacity-100'
                    onClick={(e) => e.stopPropagation()}
                  >
                    {dt.inherited ? (
                      dt.overridable && (
                        <Can perm='system:dict:create'>
                          <ConfirmButton
                            title={t('dicts.overrideAction')}
                            description={t('dicts.overrideConfirm', {
                              name: dt.name,
                            })}
                            destructive={false}
                            onConfirm={() =>
                              overrideTypeMut
                                .mutateAsync(dt.id)
                                .then(() => undefined)
                            }
                          >
                            <Button
                              variant='ghost'
                              size='icon'
                              className='size-7'
                              title={t('dicts.overrideAction')}
                            >
                              <SlidersHorizontal className='size-3.5' />
                            </Button>
                          </ConfirmButton>
                        </Can>
                      )
                    ) : (
                      <>
                        <Can perm='system:dict:update'>
                          <Button
                            variant='ghost'
                            size='icon'
                            className='size-7'
                            onClick={() => setEditingType(dt)}
                          >
                            <Pencil className='size-3.5' />
                          </Button>
                        </Can>
                        {!dt.builtin && (
                          <Can perm='system:dict:delete'>
                            <ConfirmButton
                              description={
                                dt.overridden
                                  ? t('dicts.deleteTypeRevertConfirm', {
                                      name: dt.name,
                                    })
                                  : t('dicts.deleteTypeConfirm', {
                                      name: dt.name,
                                    })
                              }
                              onConfirm={() => deleteTypeMut.mutateAsync(dt.id)}
                            >
                              <Button
                                variant='ghost'
                                size='icon'
                                className='size-7 text-destructive'
                              >
                                <Trash2 className='size-3.5' />
                              </Button>
                            </ConfirmButton>
                          </Can>
                        )}
                      </>
                    )}
                  </div>
                </div>
              )
            })}
            {(types.data?.items.length ?? 0) === 0 && (
              <p className='p-6 text-center text-sm text-muted-foreground'>
                {t('dicts.noTypes')}
              </p>
            )}
          </div>
        </Card>

        <div className='flex min-w-0 flex-col gap-3'>
          <div className='flex flex-wrap items-center justify-between gap-2'>
            <div>
              <h3 className='font-semibold'>
                {activeType
                  ? `${activeType.name} (${activeType.code})`
                  : t('dicts.selectTypePrompt')}
              </h3>
              {activeType?.inherited ? (
                <p className='text-xs text-muted-foreground'>
                  {t('dicts.readonlyHint')}
                </p>
              ) : (
                activeType?.remark && (
                  <p className='text-xs text-muted-foreground'>
                    {activeType.remark}
                  </p>
                )
              )}
            </div>
            {activeType &&
              (activeType.inherited ? (
                activeType.overridable && (
                  <Can perm='system:dict:create'>
                    <ConfirmButton
                      title={t('dicts.overrideAction')}
                      description={t('dicts.overrideConfirm', {
                        name: activeType.name,
                      })}
                      destructive={false}
                      onConfirm={() =>
                        overrideTypeMut
                          .mutateAsync(activeType.id)
                          .then(() => undefined)
                      }
                    >
                      <Button size='sm' variant='outline'>
                        <SlidersHorizontal /> {t('dicts.overrideAction')}
                      </Button>
                    </ConfirmButton>
                  </Can>
                )
              ) : (
                <Can perm='system:dict:create'>
                  <Button size='sm' onClick={() => setEditingData(null)}>
                    <Plus /> {t('dicts.createData')}
                  </Button>
                </Can>
              ))}
          </div>
          <DataTable
            columns={dataColumns}
            data={items.data?.items}
            rowKey={(d) => `${d.inherited ? 'p' : 't'}-${d.id}`}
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
