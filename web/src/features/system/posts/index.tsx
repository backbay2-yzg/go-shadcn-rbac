import { useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { postApi, type PostQuery } from '@/api'
import { Pencil, Plus, Search, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import type { Post, Status } from '@/api/types'
import { formatDateTime } from '@/lib/format'
import { useListQuery } from '@/hooks/use-list-query'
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
import { PostFormDialog } from './post-form-dialog'

const QUERY_KEY = 'posts'

export function PostsPage() {
  const { t } = useTranslation()
  const qc = useQueryClient()
  const [keyword, setKeyword] = useState('')
  const [status, setStatus] = useState('all')
  const [editing, setEditing] = useState<Post | null | undefined>(undefined)

  const list = useListQuery<PostQuery, Post>(QUERY_KEY, postApi.listPosts, {})
  const refresh = () => {
    void qc.invalidateQueries({ queryKey: [QUERY_KEY] })
    void qc.invalidateQueries({ queryKey: ['post-options'] })
  }

  const apply = () =>
    list.search({
      keyword: keyword.trim() || undefined,
      status: status === 'all' ? undefined : (Number(status) as Status),
    })

  const deleteMut = useMutation({
    mutationFn: postApi.deletePost,
    onSuccess: () => {
      toast.success(t('common.deleted'))
      refresh()
    },
  })

  const columns: Column<Post>[] = [
    {
      key: 'code',
      title: t('posts.code'),
      render: (r) => <code className='text-xs'>{r.code}</code>,
    },
    {
      key: 'name',
      title: t('posts.name'),
      render: (r) => <span className='font-medium'>{r.name}</span>,
    },
    { key: 'sort', title: t('common.sort') },
    {
      key: 'status',
      title: t('common.status'),
      render: (r) => <StatusBadge status={r.status} />,
    },
    {
      key: 'remark',
      title: t('common.remark'),
      render: (r) => r.remark || '-',
    },
    {
      key: 'createdAt',
      title: t('common.createdAt'),
      render: (r) => formatDateTime(r.createdAt),
    },
    {
      key: 'actions',
      title: t('common.actions'),
      className: 'text-end',
      render: (r) => (
        <div className='flex justify-end gap-1'>
          <Can perm='system:post:update'>
            <Button
              size='icon'
              variant='ghost'
              title={t('common.edit')}
              onClick={() => setEditing(r)}
            >
              <Pencil className='size-4' />
            </Button>
          </Can>
          <Can perm='system:post:delete'>
            <ConfirmButton
              title={t('posts.deleteTitle')}
              description={t('posts.deleteDesc', { name: r.name })}
              destructive
              onConfirm={() => deleteMut.mutateAsync(r.id)}
            >
              <Button size='icon' variant='ghost' title={t('common.delete')}>
                <Trash2 className='size-4 text-destructive' />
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
        title={t('posts.title')}
        description={t('posts.description')}
        actions={
          <Can perm='system:post:create'>
            <Button onClick={() => setEditing(null)}>
              <Plus className='size-4' />
              {t('posts.create')}
            </Button>
          </Can>
        }
      />

      <FilterBar>
        <div className='relative'>
          <Search className='pointer-events-none absolute start-2.5 top-2.5 size-4 text-muted-foreground' />
          <Input
            className='w-64 ps-8'
            placeholder={t('posts.searchPlaceholder')}
            value={keyword}
            onChange={(e) => setKeyword(e.target.value)}
            onKeyDown={(e) => e.key === 'Enter' && apply()}
          />
        </div>
        <StatusFilterSelect
          value={status}
          onChange={(v) => {
            setStatus(v)
            list.search({
              keyword: keyword.trim() || undefined,
              status: v === 'all' ? undefined : (Number(v) as Status),
            })
          }}
        />
        <Button onClick={apply}>{t('common.search')}</Button>
        <Button
          variant='outline'
          onClick={() => {
            setKeyword('')
            setStatus('all')
            list.search({ keyword: undefined, status: undefined })
          }}
        >
          {t('common.reset')}
        </Button>
      </FilterBar>

      <DataTable
        columns={columns}
        data={list.data?.items ?? []}
        rowKey={(r) => r.id}
        loading={list.isFetching}
        pagination={list.pagination}
      />

      {editing !== undefined && (
        <PostFormDialog
          post={editing}
          onClose={() => setEditing(undefined)}
          onSaved={() => {
            setEditing(undefined)
            refresh()
          }}
        />
      )}
    </Main>
  )
}
