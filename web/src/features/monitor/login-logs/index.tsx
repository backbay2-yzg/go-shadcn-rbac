import { useState } from 'react'
import { Search } from 'lucide-react'
import { monitorApi } from '@/api'
import type { LoginLog } from '@/api/types'
import { useListQuery } from '@/hooks/use-list-query'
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
import { Main } from '@/components/layout/main'
import { DictBadge } from '@/components/pro/badges'
import { DataTable, type Column } from '@/components/pro/data-table'
import { FilterBar, PageHeader } from '@/components/pro/page-header'

export function LoginLogsPage() {
  const [username, setUsername] = useState('')
  const [status, setStatus] = useState('all')
  const list = useListQuery<{ username?: string; status?: number }, LoginLog>(
    'login-logs',
    monitorApi.listLoginLogs,
    {}
  )

  const apply = () =>
    list.search({
      username: username.trim() || undefined,
      status: status === 'all' ? undefined : Number(status),
    })

  const columns: Column<LoginLog>[] = [
    { key: 'username', title: '账号', render: (l) => <span className='font-medium'>{l.username}</span> },
    { key: 'status', title: '结果', width: 'w-20', render: (l) => <DictBadge type='sys_login_status' value={l.status} /> },
    { key: 'message', title: '说明' },
    { key: 'ip', title: 'IP 地址' },
    {
      key: 'userAgent',
      title: '客户端',
      render: (l) => (
        <span className='block max-w-72 truncate text-xs text-muted-foreground' title={l.userAgent}>
          {l.userAgent || '-'}
        </span>
      ),
    },
    { key: 'createdAt', title: '时间', render: (l) => formatDateTime(l.createdAt) },
  ]

  return (
    <Main className='flex flex-1 flex-col gap-4'>
      <PageHeader title='登录日志' description='记录账号的登录成功与失败明细' />
      <FilterBar>
        <Input
          placeholder='账号'
          value={username}
          onChange={(e) => setUsername(e.target.value)}
          onKeyDown={(e) => e.key === 'Enter' && apply()}
          className='w-56'
        />
        <Select value={status} onValueChange={setStatus}>
          <SelectTrigger className='w-28'>
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value='all'>全部结果</SelectItem>
            <SelectItem value='1'>成功</SelectItem>
            <SelectItem value='2'>失败</SelectItem>
          </SelectContent>
        </Select>
        <Button onClick={apply}>
          <Search /> 查询
        </Button>
        <Button
          variant='outline'
          onClick={() => {
            setUsername('')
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
        rowKey={(l) => l.id}
        loading={list.isFetching}
        pagination={list.pagination}
      />
    </Main>
  )
}
