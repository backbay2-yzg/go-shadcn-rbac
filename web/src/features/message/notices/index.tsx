import { useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { noticeApi, type NoticeQuery } from '@/api'
import { Paperclip, Pencil, Plus, Search, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import type { Notice, NoticeType, Status } from '@/api/types'
import { formatDateTime } from '@/lib/format'
import { useListQuery } from '@/hooks/use-list-query'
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
import { DataTable, type Column } from '@/components/pro/data-table'
import { ConfirmButton } from '@/components/pro/dialogs'
import { FilterBar, PageHeader } from '@/components/pro/page-header'
import { NoticeFormDialog } from './notice-form-dialog'

const QUERY_KEY = 'notices'

export function NoticesPage() {
  const { t } = useTranslation()
  const qc = useQueryClient()
  const [keyword, setKeyword] = useState('')
  const [noticeType, setNoticeType] = useState('all')
  const [status, setStatus] = useState('all')
  const [editing, setEditing] = useState<Notice | null | undefined>(undefined)

  const list = useListQuery<NoticeQuery, Notice>(
    QUERY_KEY,
    noticeApi.listNotices,
    {}
  )
  const refresh = () => {
    void qc.invalidateQueries({ queryKey: [QUERY_KEY] })
    void qc.invalidateQueries({ queryKey: ['published-notices'] })
  }

  const apply = () =>
    list.search({
      keyword: keyword.trim() || undefined,
      noticeType: noticeType === 'all' ? undefined : (noticeType as NoticeType),
      status: status === 'all' ? undefined : (Number(status) as Status),
    })

  const deleteMut = useMutation({
    mutationFn: noticeApi.deleteNotice,
    onSuccess: () => {
      toast.success(t('common.deleted'))
      refresh()
    },
  })

  const columns: Column<Notice>[] = [
    {
      key: 'title',
      title: t('notices.noticeTitle'),
      render: (r) => (
        <div className='flex items-center gap-2'>
          <span className='font-medium'>{r.title}</span>
          {r.attachments.length > 0 && (
            <Badge variant='outline' className='gap-1 text-xs'>
              <Paperclip className='size-3' />
              {r.attachments.length}
            </Badge>
          )}
        </div>
      ),
    },
    {
      key: 'noticeType',
      title: t('notices.type'),
      render: (r) => (
        <Badge variant='secondary'>{t(`notices.types.${r.noticeType}`)}</Badge>
      ),
    },
    {
      key: 'status',
      title: t('common.status'),
      render: (r) => (
        <Badge variant={r.status === 1 ? 'default' : 'outline'}>
          {r.status === 1
            ? t('notices.statusPublished')
            : t('notices.statusDraft')}
        </Badge>
      ),
    },
    {
      key: 'publishedAt',
      title: t('notices.publishedAt'),
      render: (r) => (r.publishedAt ? formatDateTime(r.publishedAt) : '-'),
    },
    {
      key: 'updatedAt',
      title: t('common.updatedAt'),
      render: (r) => formatDateTime(r.updatedAt),
    },
    {
      key: 'actions',
      title: t('common.actions'),
      className: 'text-end',
      render: (r) => (
        <div className='flex justify-end gap-1'>
          <Can perm='message:notice:update'>
            <Button
              size='icon'
              variant='ghost'
              title={t('common.edit')}
              onClick={() => setEditing(r)}
            >
              <Pencil className='size-4' />
            </Button>
          </Can>
          <Can perm='message:notice:delete'>
            <ConfirmButton
              title={t('notices.deleteTitle')}
              description={t('notices.deleteDesc', { name: r.title })}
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
        title={t('notices.title')}
        description={t('notices.description')}
        actions={
          <Can perm='message:notice:create'>
            <Button onClick={() => setEditing(null)}>
              <Plus className='size-4' />
              {t('notices.create')}
            </Button>
          </Can>
        }
      />

      <FilterBar>
        <div className='relative'>
          <Search className='pointer-events-none absolute start-2.5 top-2.5 size-4 text-muted-foreground' />
          <Input
            className='w-64 ps-8'
            placeholder={t('notices.searchPlaceholder')}
            value={keyword}
            onChange={(e) => setKeyword(e.target.value)}
            onKeyDown={(e) => e.key === 'Enter' && apply()}
          />
        </div>
        <Select value={noticeType} onValueChange={setNoticeType}>
          <SelectTrigger className='w-36'>
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value='all'>{t('notices.allTypes')}</SelectItem>
            <SelectItem value='announcement'>
              {t('notices.types.announcement')}
            </SelectItem>
            <SelectItem value='notice'>{t('notices.types.notice')}</SelectItem>
          </SelectContent>
        </Select>
        <Select value={status} onValueChange={setStatus}>
          <SelectTrigger className='w-32'>
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value='all'>{t('common.allStatus')}</SelectItem>
            <SelectItem value='1'>{t('notices.statusPublished')}</SelectItem>
            <SelectItem value='2'>{t('notices.statusDraft')}</SelectItem>
          </SelectContent>
        </Select>
        <Button onClick={apply}>{t('common.search')}</Button>
        <Button
          variant='outline'
          onClick={() => {
            setKeyword('')
            setNoticeType('all')
            setStatus('all')
            list.search({
              keyword: undefined,
              noticeType: undefined,
              status: undefined,
            })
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
        <NoticeFormDialog
          notice={editing}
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
