import { useState } from 'react'
import { Eye, Search } from 'lucide-react'
import { monitorApi } from '@/api'
import type { OperationLog } from '@/api/types'
import { useListQuery } from '@/hooks/use-list-query'
import { formatDateTime } from '@/lib/format'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Main } from '@/components/layout/main'
import { DataTable, type Column } from '@/components/pro/data-table'
import { FilterBar, PageHeader } from '@/components/pro/page-header'

function prettyJson(raw?: string | null) {
  if (!raw) return '-'
  try {
    return JSON.stringify(JSON.parse(raw), null, 2)
  } catch {
    return raw
  }
}

export function OperationLogsPage() {
  const [username, setUsername] = useState('')
  const [keyword, setKeyword] = useState('')
  const [detail, setDetail] = useState<OperationLog>()

  const list = useListQuery<{ username?: string; keyword?: string }, OperationLog>(
    'operation-logs',
    monitorApi.listOperationLogs,
    {}
  )

  const apply = () =>
    list.search({
      username: username.trim() || undefined,
      keyword: keyword.trim() || undefined,
    })

  const columns: Column<OperationLog>[] = [
    { key: 'username', title: '操作人', render: (l) => <span className='font-medium'>{l.username}</span> },
    {
      key: 'method',
      title: '方法',
      width: 'w-20',
      render: (l) => <Badge variant={l.method === 'DELETE' ? 'destructive' : 'outline'}>{l.method}</Badge>,
    },
    { key: 'path', title: '路径', render: (l) => <code className='text-xs'>{l.path}</code> },
    { key: 'operation', title: '操作', render: (l) => <code className='text-xs'>{l.operation}</code> },
    {
      key: 'bizCode',
      title: '状态',
      width: 'w-24',
      render: (l) =>
        l.bizCode === 0 ? (
          <Badge variant='default'>成功</Badge>
        ) : (
          <Badge variant='destructive'>{l.bizCode}</Badge>
        ),
    },
    { key: 'latencyMs', title: '耗时', width: 'w-20', render: (l) => `${l.latencyMs} ms` },
    { key: 'ip', title: 'IP' },
    { key: 'createdAt', title: '时间', render: (l) => formatDateTime(l.createdAt) },
    {
      key: 'actions',
      title: '操作',
      className: 'text-end',
      render: (l) => (
        <Button variant='ghost' size='sm' onClick={() => setDetail(l)}>
          <Eye /> 详情
        </Button>
      ),
    },
  ]

  return (
    <Main className='flex flex-1 flex-col gap-4'>
      <PageHeader title='操作日志' description='自动记录所有写操作接口的请求与结果（敏感字段已脱敏）' />
      <FilterBar>
        <Input
          placeholder='操作人账号'
          value={username}
          onChange={(e) => setUsername(e.target.value)}
          onKeyDown={(e) => e.key === 'Enter' && apply()}
          className='w-44'
        />
        <Input
          placeholder='路径 / 操作 / 权限码'
          value={keyword}
          onChange={(e) => setKeyword(e.target.value)}
          onKeyDown={(e) => e.key === 'Enter' && apply()}
          className='w-60'
        />
        <Button onClick={apply}>
          <Search /> 查询
        </Button>
        <Button
          variant='outline'
          onClick={() => {
            setUsername('')
            setKeyword('')
            list.search({})
          }}
        >
          重置
        </Button>
      </FilterBar>
      <DataTable
        columns={columns}
        data={list.data?.items}
        rowKey={(l) => l.id}
        loading={list.isFetching}
        pagination={list.pagination}
      />

      <Dialog open={!!detail} onOpenChange={(o) => !o && setDetail(undefined)}>
        <DialogContent className='sm:max-w-2xl'>
          <DialogHeader>
            <DialogTitle>操作日志详情</DialogTitle>
          </DialogHeader>
          {detail && (
            <div className='grid gap-3 text-sm'>
              <div className='grid grid-cols-2 gap-2'>
                <Info label='操作人' value={detail.username} />
                <Info label='时间' value={formatDateTime(detail.createdAt)} />
                <Info label='请求' value={`${detail.method} ${detail.path}`} />
                <Info label='操作 ID' value={detail.operation} />
                <Info label='权限码' value={detail.permission || '-'} />
                <Info label='状态 / 耗时' value={`HTTP ${detail.statusCode} / code ${detail.bizCode} / ${detail.latencyMs}ms`} />
                <Info label='IP' value={detail.ip} />
                <Info label='客户端' value={detail.userAgent || '-'} />
              </div>
              {detail.errorMessage && (
                <div>
                  <div className='mb-1 text-xs font-medium text-destructive'>错误信息</div>
                  <pre className='overflow-auto rounded-md border bg-destructive/5 p-2 text-xs whitespace-pre-wrap'>
                    {detail.errorMessage}
                  </pre>
                </div>
              )}
              <div>
                <div className='mb-1 text-xs font-medium text-muted-foreground'>请求体</div>
                <pre className='max-h-64 overflow-auto rounded-md border bg-muted/40 p-2 text-xs'>
                  {prettyJson(detail.requestBody)}
                </pre>
              </div>
            </div>
          )}
        </DialogContent>
      </Dialog>
    </Main>
  )
}

function Info({ label, value }: { label: string; value: string }) {
  return (
    <div className='min-w-0'>
      <div className='text-xs text-muted-foreground'>{label}</div>
      <div className='truncate font-medium' title={value}>
        {value}
      </div>
    </div>
  )
}
