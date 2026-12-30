import { useMemo, useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { devtoolsApi } from '@/api'
import { getAppLocale } from '@/i18n'
import { Copy, Download, Play, Search } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { API_BASE_URL } from '@/api/client'
import type { OpenAPIEndpoint } from '@/api/types'
import { triggerBlobDownload } from '@/lib/download'
import { copyToClipboard } from '@/lib/format'
import { tokenStorage } from '@/lib/token'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { ScrollArea } from '@/components/ui/scroll-area'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { Textarea } from '@/components/ui/textarea'
import { Main } from '@/components/layout/main'
import { PageHeader } from '@/components/pro/page-header'

const METHOD_BADGE: Record<string, string> = {
  GET: 'bg-emerald-500/15 text-emerald-700 dark:text-emerald-300',
  POST: 'bg-blue-500/15 text-blue-700 dark:text-blue-300',
  PUT: 'bg-amber-500/15 text-amber-700 dark:text-amber-300',
  DELETE: 'bg-red-500/15 text-red-700 dark:text-red-300',
}

export function ApiDocsPage() {
  const { t } = useTranslation()
  const [keyword, setKeyword] = useState('')
  const [activeTag, setActiveTag] = useState('all')
  const [trying, setTrying] = useState<OpenAPIEndpoint | null>(null)
  const [tryPath, setTryPath] = useState('')
  const [tryBody, setTryBody] = useState('')
  const [tryResult, setTryResult] = useState('')
  const [running, setRunning] = useState(false)

  const { data: doc, isLoading } = useQuery({
    queryKey: ['devtools-openapi'],
    queryFn: devtoolsApi.getOpenAPIDocument,
  })

  const filtered = useMemo(() => {
    const kw = keyword.trim().toLowerCase()
    return (doc?.endpoints ?? []).filter((ep) => {
      if (activeTag !== 'all' && ep.tag !== activeTag) return false
      if (!kw) return true
      return (
        ep.path.toLowerCase().includes(kw) ||
        ep.summary.toLowerCase().includes(kw) ||
        ep.operationId.toLowerCase().includes(kw) ||
        ep.permission.toLowerCase().includes(kw)
      )
    })
  }, [doc, keyword, activeTag])

  const openTry = (ep: OpenAPIEndpoint) => {
    setTrying(ep)
    setTryPath(ep.path)
    setTryBody(ep.method === 'POST' || ep.method === 'PUT' ? '{\n  \n}' : '')
    setTryResult('')
  }

  const runTry = async () => {
    if (!trying) return
    const rawPath = tryPath.trim()
    if (
      !rawPath.startsWith('/') ||
      rawPath.startsWith('//') ||
      rawPath.startsWith('/\\') ||
      rawPath.includes('://')
    ) {
      setTryResult(t('devtools.apiDocs.invalidPath'))
      return
    }
    let normalizedPath: string
    try {
      const parsed = new URL(rawPath, 'http://localhost')
      if (parsed.origin !== 'http://localhost') {
        setTryResult(t('devtools.apiDocs.invalidPath'))
        return
      }
      normalizedPath = `${parsed.pathname}${parsed.search}`
    } catch {
      setTryResult(t('devtools.apiDocs.invalidPath'))
      return
    }
    setRunning(true)
    setTryResult('')
    try {
      const headers: Record<string, string> = {
        'Accept-Language': getAppLocale(),
      }
      const token = tokenStorage.getAccess()
      if (token && !trying.public) headers.Authorization = `Bearer ${token}`
      let body: string | undefined
      if (
        trying.method !== 'GET' &&
        trying.method !== 'DELETE' &&
        tryBody.trim()
      ) {
        headers['Content-Type'] = 'application/json'
        body = tryBody
      }
      const base = API_BASE_URL.replace(/\/+$/, '')
      const res = await fetch(`${base}${normalizedPath}`, {
        method: trying.method,
        headers,
        body,
      })
      const text = await res.text()
      try {
        setTryResult(
          `HTTP ${res.status}\n${JSON.stringify(JSON.parse(text), null, 2)}`
        )
      } catch {
        setTryResult(`HTTP ${res.status}\n${text}`)
      }
    } catch (e) {
      setTryResult(String(e))
    } finally {
      setRunning(false)
    }
  }

  const downloadYaml = () => {
    if (!doc?.rawYaml) return
    const blob = new Blob([doc.rawYaml], {
      type: 'application/yaml;charset=utf-8',
    })
    triggerBlobDownload(blob, 'openapi.yaml')
  }

  return (
    <Main className='flex flex-1 flex-col gap-4'>
      <PageHeader
        title={
          doc ? `${doc.title} (${doc.version})` : t('devtools.apiDocs.title')
        }
        description={t('devtools.apiDocs.description')}
        actions={
          <div className='flex items-center gap-2'>
            <Button
              variant='outline'
              size='sm'
              disabled={!doc}
              onClick={() => {
                if (doc?.rawYaml) {
                  void copyToClipboard(doc.rawYaml)
                }
              }}
            >
              <Copy className='size-4' />
              {t('devtools.apiDocs.copyYaml')}
            </Button>
            <Button
              variant='outline'
              size='sm'
              disabled={!doc}
              onClick={downloadYaml}
            >
              <Download className='size-4' />
              {t('devtools.apiDocs.downloadYaml')}
            </Button>
          </div>
        }
      />

      <Tabs defaultValue='endpoints'>
        <TabsList>
          <TabsTrigger value='endpoints'>
            {t('devtools.apiDocs.endpoints')} ({doc?.endpoints.length ?? 0})
          </TabsTrigger>
          <TabsTrigger value='yaml'>
            {t('devtools.apiDocs.rawYaml')}
          </TabsTrigger>
        </TabsList>

        <TabsContent value='endpoints' className='mt-3 grid gap-3'>
          <div className='flex flex-wrap items-center gap-2'>
            <div className='relative'>
              <Search className='pointer-events-none absolute start-2.5 top-2.5 size-4 text-muted-foreground' />
              <Input
                className='w-72 ps-8'
                placeholder={t('devtools.apiDocs.searchPlaceholder')}
                value={keyword}
                onChange={(e) => setKeyword(e.target.value)}
              />
            </div>
            <div className='flex flex-wrap gap-1.5'>
              <Button
                size='sm'
                variant={activeTag === 'all' ? 'default' : 'outline'}
                onClick={() => setActiveTag('all')}
              >
                {t('common.all')}
              </Button>
              {(doc?.tags ?? []).map((tg) => (
                <Button
                  key={tg.name}
                  size='sm'
                  variant={activeTag === tg.name ? 'default' : 'outline'}
                  onClick={() => setActiveTag(tg.name)}
                >
                  {tg.name}
                </Button>
              ))}
            </div>
          </div>

          <Card>
            <CardHeader className='py-3'>
              <CardTitle className='text-sm font-medium text-muted-foreground'>
                {isLoading
                  ? t('common.loading')
                  : t('devtools.apiDocs.showingCount', {
                      count: filtered.length,
                    })}
              </CardTitle>
            </CardHeader>
            <CardContent className='divide-y p-0'>
              {filtered.map((ep) => (
                <div
                  key={`${ep.method}:${ep.path}`}
                  className='flex flex-wrap items-center justify-between gap-2 px-4 py-2.5 text-sm hover:bg-muted/40'
                >
                  <div className='flex min-w-0 flex-wrap items-center gap-2'>
                    <span
                      className={`inline-flex w-16 justify-center rounded px-1.5 py-0.5 font-mono text-xs font-semibold ${METHOD_BADGE[ep.method] ?? 'bg-muted'}`}
                    >
                      {ep.method}
                    </span>
                    <code className='font-mono text-xs font-medium'>
                      {ep.path}
                    </code>
                    <span className='text-muted-foreground'>{ep.summary}</span>
                  </div>
                  <div className='flex flex-wrap items-center gap-1.5'>
                    {ep.public ? (
                      <Badge variant='outline'>PUBLIC</Badge>
                    ) : ep.permission ? (
                      <Badge
                        variant='secondary'
                        className='font-mono text-[11px]'
                      >
                        {ep.permission}
                      </Badge>
                    ) : (
                      <Badge variant='outline'>AUTH</Badge>
                    )}
                    {ep.feature && (
                      <Badge variant='outline'>feature:{ep.feature}</Badge>
                    )}
                    <Button
                      size='sm'
                      variant='ghost'
                      onClick={() => openTry(ep)}
                    >
                      <Play className='size-3.5' />
                      {t('devtools.apiDocs.tryIt')}
                    </Button>
                  </div>
                </div>
              ))}
            </CardContent>
          </Card>
        </TabsContent>

        <TabsContent value='yaml' className='mt-3'>
          <ScrollArea className='h-[70vh] rounded-md border bg-muted/20 p-4'>
            <pre className='font-mono text-xs'>{doc?.rawYaml ?? ''}</pre>
          </ScrollArea>
        </TabsContent>
      </Tabs>

      <Dialog open={!!trying} onOpenChange={(o) => !o && setTrying(null)}>
        <DialogContent className='sm:max-w-2xl'>
          <DialogHeader>
            <DialogTitle className='flex items-center gap-2 font-mono text-sm'>
              <span>{trying?.method}</span>
              <span>{trying?.path}</span>
            </DialogTitle>
          </DialogHeader>
          <div className='grid gap-3'>
            <Input
              value={tryPath}
              onChange={(e) => setTryPath(e.target.value)}
              className='font-mono text-xs'
            />
            {trying &&
              trying.method !== 'GET' &&
              trying.method !== 'DELETE' && (
                <Textarea
                  rows={6}
                  value={tryBody}
                  onChange={(e) => setTryBody(e.target.value)}
                  className='font-mono text-xs'
                />
              )}
            <Button onClick={() => void runTry()} disabled={running}>
              <Play className='size-4' />
              {t('devtools.apiDocs.sendRequest')}
            </Button>
            {tryResult && (
              <ScrollArea className='max-h-72 rounded-md border bg-muted/30 p-3'>
                <pre className='font-mono text-xs whitespace-pre-wrap'>
                  {tryResult}
                </pre>
              </ScrollArea>
            )}
          </div>
        </DialogContent>
      </Dialog>
    </Main>
  )
}
