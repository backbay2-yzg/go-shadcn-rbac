import { useRef, useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { fileApi, type FileQuery } from '@/api'
import { Download, Search, Trash2, Upload } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import type { FileItem } from '@/api/types'
import { triggerUrlDownload } from '@/lib/download'
import { formatBytes, formatDateTime } from '@/lib/format'
import { handleServerError } from '@/lib/handle-server-error'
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

const QUERY_KEY = 'sys-files'
const BIZ_TYPES = ['general', 'avatar', 'notice'] as const

export function FilesListPage() {
  const { t } = useTranslation()
  const qc = useQueryClient()
  const inputRef = useRef<HTMLInputElement>(null)

  const [keyword, setKeyword] = useState('')
  const [bizType, setBizType] = useState('all')

  const list = useListQuery<FileQuery, FileItem>(
    QUERY_KEY,
    fileApi.listFiles,
    {}
  )
  const refresh = () => void qc.invalidateQueries({ queryKey: [QUERY_KEY] })

  const apply = () =>
    list.search({
      keyword: keyword.trim() || undefined,
      bizType: bizType === 'all' ? undefined : bizType,
    })

  const uploadMut = useMutation({
    mutationFn: (file: File) => fileApi.uploadFile(file, 'general'),
    onSuccess: () => {
      toast.success(t('files.uploadSuccess'))
      refresh()
    },
  })

  const deleteMut = useMutation({
    mutationFn: fileApi.deleteFile,
    onSuccess: () => {
      toast.success(t('common.deleted'))
      refresh()
    },
  })

  const handleDownload = async (row: FileItem) => {
    try {
      const res = await fileApi.getFileDownloadUrl(row.id, true)
      triggerUrlDownload(res.url, row.originalName)
    } catch (e) {
      handleServerError(e)
    }
  }

  const columns: Column<FileItem>[] = [
    {
      key: 'originalName',
      title: t('files.fileName'),
      render: (r) => (
        <div className='max-w-72'>
          <div className='truncate font-medium' title={r.originalName}>
            {r.originalName}
          </div>
          <code
            className='block truncate text-xs text-muted-foreground'
            title={r.objectKey}
          >
            {r.objectKey}
          </code>
        </div>
      ),
    },
    {
      key: 'bizType',
      title: t('files.bizType'),
      render: (r) => (
        <Badge variant='secondary'>
          {t(`files.bizTypes.${r.bizType}`, { defaultValue: r.bizType })}
        </Badge>
      ),
    },
    {
      key: 'driver',
      title: t('files.driver'),
      render: (r) => <Badge variant='outline'>{r.driver.toUpperCase()}</Badge>,
    },
    {
      key: 'mimeType',
      title: t('files.mimeType'),
      render: (r) => <span className='text-xs'>{r.mimeType}</span>,
    },
    { key: 'size', title: t('files.size'), render: (r) => formatBytes(r.size) },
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
          <Can perm='files:file:download'>
            <Button
              size='icon'
              variant='ghost'
              title={t('files.download')}
              onClick={() => void handleDownload(r)}
            >
              <Download className='size-4' />
            </Button>
          </Can>
          <Can perm='files:file:delete'>
            <ConfirmButton
              title={t('files.deleteTitle')}
              description={t('files.deleteDesc', { name: r.originalName })}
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
        title={t('files.title')}
        description={t('files.description')}
        actions={
          <Can perm='files:file:upload'>
            <>
              <input
                ref={inputRef}
                type='file'
                className='hidden'
                onChange={(e) => {
                  const f = e.target.files?.[0]
                  if (f) uploadMut.mutate(f)
                  e.target.value = ''
                }}
              />
              <Button
                disabled={uploadMut.isPending}
                onClick={() => inputRef.current?.click()}
              >
                <Upload className='size-4' />
                {t('files.upload')}
              </Button>
            </>
          </Can>
        }
      />

      <FilterBar>
        <div className='relative'>
          <Search className='pointer-events-none absolute start-2.5 top-2.5 size-4 text-muted-foreground' />
          <Input
            className='w-64 ps-8'
            placeholder={t('files.searchPlaceholder')}
            value={keyword}
            onChange={(e) => setKeyword(e.target.value)}
            onKeyDown={(e) => e.key === 'Enter' && apply()}
          />
        </div>
        <Select
          value={bizType}
          onValueChange={(v) => {
            setBizType(v)
            list.search({
              keyword: keyword.trim() || undefined,
              bizType: v === 'all' ? undefined : v,
            })
          }}
        >
          <SelectTrigger className='w-40'>
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value='all'>{t('files.allBizTypes')}</SelectItem>
            {BIZ_TYPES.map((bt) => (
              <SelectItem key={bt} value={bt}>
                {t(`files.bizTypes.${bt}`)}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
        <Button onClick={apply}>{t('common.search')}</Button>
        <Button
          variant='outline'
          onClick={() => {
            setKeyword('')
            setBizType('all')
            list.search({ keyword: undefined, bizType: undefined })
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
    </Main>
  )
}
