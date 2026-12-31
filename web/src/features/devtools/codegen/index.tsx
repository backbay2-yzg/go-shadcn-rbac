import { useEffect, useMemo, useRef, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  AlertTriangle,
  ArrowDown,
  ArrowUp,
  CheckCircle2,
  Code2,
  Copy,
  Download,
  FileCode2,
  History,
  Loader2,
  Play,
  Plus,
  RotateCcw,
  Terminal,
  Trash2,
  XCircle,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { copyToClipboard, formatDateTime, formatNumber } from '@/lib/format'
import { handleServerError } from '@/lib/handle-server-error'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import { Checkbox } from '@/components/ui/checkbox'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Switch } from '@/components/ui/switch'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { Main } from '@/components/layout/main'
import { ConfirmButton } from '@/components/pro/dialogs'
import { DynamicIcon } from '@/components/pro/icon-picker'
import { PageHeader } from '@/components/pro/page-header'
import {
  CODEGEN_ENABLED,
  codegenClient,
  type ApplyResponse,
  type CodegenFieldSpec,
  type CodegenSpec,
  type HistoryItem,
  type PlanResponse,
  type VerifyStepEvent,
} from './client'

const UNIQUE_ALLOWED_TYPES = new Set<CodegenFieldSpec['type']>([
  'string',
  'int',
  'bigint',
  'dict',
  'ref',
])

const FIELD_TYPES: CodegenFieldSpec['type'][] = [
  'string',
  'text',
  'int',
  'bigint',
  'decimal',
  'bool',
  'date',
  'datetime',
  'dict',
  'ref',
]

function snakeToPascal(s: string): string {
  return s
    .replace(/[^a-zA-Z0-9]+/g, ' ')
    .trim()
    .split(/\s+/)
    .filter(Boolean)
    .map((p) => p.charAt(0).toUpperCase() + p.slice(1))
    .join('')
}

function defaultSpec(): CodegenSpec {
  return {
    module: 'customer',
    entity: 'Customer',
    table: 'biz_customer',
    template: 'single',
    titleZh: '客户管理',
    titleEn: 'Customers',
    tenantScoped: true,
    dataScope: true,
    hasStatus: true,
    platformOnly: false,
    feature: '',
    parentDirId: 0,
    dirKey: 'crm',
    dirTitleZh: '客户中心',
    dirTitleEn: 'CRM',
    icon: 'Building2',
    fields: [
      {
        name: 'code',
        type: 'string',
        length: 64,
        required: true,
        unique: true,
        queryMode: 'like',
        listVisible: true,
        labelZh: '编码',
        labelEn: 'Code',
      },
      {
        name: 'name',
        type: 'string',
        length: 128,
        required: true,
        unique: false,
        queryMode: 'like',
        listVisible: true,
        labelZh: '名称',
        labelEn: 'Name',
      },
      {
        name: 'remark',
        type: 'text',
        required: false,
        unique: false,
        queryMode: 'none',
        listVisible: false,
        labelZh: '备注',
        labelEn: 'Remark',
      },
    ],
  }
}

export function CodegenStudioPage() {
  const { t } = useTranslation()

  if (!CODEGEN_ENABLED) {
    return (
      <Main className='flex flex-1 flex-col gap-4'>
        <PageHeader
          title={t('devtools.codegen.title')}
          description={t('devtools.codegen.description')}
        />
        <Card>
          <CardHeader>
            <CardTitle className='flex items-center gap-2'>
              <Terminal className='size-5' />
              {t('devtools.codegen.devOnlyTitle')}
            </CardTitle>
            <CardDescription>
              {t('devtools.codegen.devOnlyDesc')}
            </CardDescription>
          </CardHeader>
          <CardContent className='space-y-2 text-sm text-muted-foreground'>
            <p>{t('devtools.codegen.devOnlyHint')}</p>
            <pre className='rounded-md bg-muted p-3 font-mono text-xs text-foreground'>
              node tools/codegen/cli.mjs plan codegen/specs/&lt;module&gt;.yaml
            </pre>
          </CardContent>
        </Card>
      </Main>
    )
  }

  return <CodegenStudioWorkspace />
}

function CodegenStudioWorkspace() {
  const { t } = useTranslation()
  const qc = useQueryClient()
  const [topTab, setTopTab] = useState<'wizard' | 'history'>('wizard')
  const [step, setStep] = useState<number>(1)
  const [spec, setSpec] = useState<CodegenSpec>(defaultSpec)
  const [planResult, setPlanResult] = useState<PlanResponse | null>(null)
  const [selectedFile, setSelectedFile] = useState<string>('')
  const [viewMode, setViewMode] = useState<'code' | 'diff'>('code')
  const [forceDirty, setForceDirty] = useState(false)
  const [applyResult, setApplyResult] = useState<ApplyResponse | null>(null)
  const [verifySteps, setVerifySteps] = useState<VerifyStepEvent[]>([])
  const [verifyRunning, setVerifyRunning] = useState(false)
  const [verifyOk, setVerifyOk] = useState<boolean | null>(null)
  const [expandedStep, setExpandedStep] = useState<string | null>(null)
  const [revertedRunIds, setRevertedRunIds] = useState<Record<string, boolean>>(
    {}
  )
  const unsubRef = useRef<(() => void) | null>(null)

  useEffect(() => {
    return () => {
      unsubRef.current?.()
    }
  }, [])

  const { data: meta } = useQuery({
    queryKey: ['codegen-meta'],
    queryFn: () => codegenClient.getMeta(),
  })

  const { data: historyData, isLoading: historyLoading } = useQuery({
    queryKey: ['codegen-history'],
    queryFn: () => codegenClient.listHistory(),
  })

  const previewMut = useMutation({
    mutationFn: () => codegenClient.preview(spec),
    onSuccess: (res) => {
      setPlanResult(res)
      if (res.valid && res.files.length > 0) {
        setSelectedFile(res.files[0].path)
        setViewMode(res.files[0].action === 'modify' ? 'diff' : 'code')
        setStep(3)
      } else if (!res.valid) {
        toast.error(t('devtools.codegen.validationFailed'))
      }
    },
  })

  const applyMut = useMutation({
    mutationFn: () => codegenClient.apply(spec, forceDirty),
    onSuccess: (res) => {
      setApplyResult(res)
      setVerifySteps([])
      setVerifyRunning(true)
      setVerifyOk(null)
      setStep(4)
      unsubRef.current?.()
      unsubRef.current = codegenClient.subscribeRun(
        res.runId,
        (ev) => {
          setVerifySteps((prev) => {
            const idx = prev.findIndex((x) => x.id === ev.id)
            if (idx === -1) return [...prev, ev]
            const copy = [...prev]
            copy[idx] = ev
            return copy
          })
        },
        (ok) => {
          setVerifyRunning(false)
          setVerifyOk(ok)
          void qc.invalidateQueries({ queryKey: ['codegen-history'] })
          void qc.invalidateQueries({ queryKey: ['codegen-meta'] })
          if (ok) {
            toast.success(t('devtools.codegen.verifyPassed'))
          } else {
            toast.error(t('devtools.codegen.verifyFailed'))
          }
        }
      )
    },
  })

  const undoMut = useMutation({
    mutationFn: (runId: string) => codegenClient.undo(runId),
    onSuccess: (res) => {
      if (res.reverted || res.alreadyReverted) {
        setRevertedRunIds((prev) => ({ ...prev, [res.runId]: true }))
        toast.success(t('devtools.codegen.undoSuccess'))
        void qc.invalidateQueries({ queryKey: ['codegen-history'] })
        void qc.invalidateQueries({ queryKey: ['codegen-meta'] })
      } else {
        const msg = res.conflicts
          .map((c) => `${c.path}: ${c.reason}`)
          .join('; ')
        toast.error(`${t('devtools.codegen.undoConflict')}: ${msg}`)
      }
    },
  })

  const activeFile = useMemo(
    () =>
      planResult?.files.find((f) => f.path === selectedFile) ??
      planResult?.files[0] ??
      null,
    [planResult, selectedFile]
  )

  const groupedFiles = useMemo(() => {
    const groups = new Map<string, NonNullable<PlanResponse['files']>>()
    for (const f of planResult?.files ?? []) {
      const list = groups.get(f.layer) ?? []
      list.push(f)
      groups.set(f.layer, list)
    }
    return [...groups.entries()]
  }, [planResult])

  const updateField = (idx: number, patch: Partial<CodegenFieldSpec>) => {
    setSpec((prev) => ({
      ...prev,
      fields: prev.fields.map((f, i) => (i === idx ? { ...f, ...patch } : f)),
    }))
  }

  const moveField = (idx: number, dir: -1 | 1) => {
    setSpec((prev) => {
      const next = idx + dir
      if (next < 0 || next >= prev.fields.length) return prev
      const arr = [...prev.fields]
      ;[arr[idx], arr[next]] = [arr[next], arr[idx]]
      return { ...prev, fields: arr }
    })
  }

  const removeField = (idx: number) => {
    setSpec((prev) => ({
      ...prev,
      fields: prev.fields.filter((_, i) => i !== idx),
    }))
  }

  const addField = () => {
    setSpec((prev) => ({
      ...prev,
      fields: [
        ...prev.fields,
        {
          name: `field${prev.fields.length + 1}`,
          type: 'string',
          length: 128,
          required: false,
          unique: false,
          queryMode: 'none',
          listVisible: true,
          labelZh: '新字段',
          labelEn: 'New Field',
        },
      ],
    }))
  }

  const loadFromHistory = (item: HistoryItem) => {
    setSpec(item.spec)
    setPlanResult(null)
    setApplyResult(null)
    setStep(1)
    setTopTab('wizard')
    toast.success(t('devtools.codegen.loadedHistory', { module: item.module }))
  }

  const copyContent = (text: string) => copyToClipboard(text)

  const stepLabels = [
    t('devtools.codegen.step1'),
    t('devtools.codegen.step2'),
    t('devtools.codegen.step3'),
    t('devtools.codegen.step4'),
    t('devtools.codegen.step5'),
  ]

  return (
    <Main className='flex flex-1 flex-col gap-4'>
      <PageHeader
        title={t('devtools.codegen.title')}
        description={t('devtools.codegen.description')}
        actions={
          meta && (
            <div className='flex items-center gap-2 text-xs text-muted-foreground'>
              <Badge variant='outline'>
                {t('devtools.codegen.nextMigration')}:{' '}
                {meta.nextMigrationNumber}
              </Badge>
              <Badge variant='outline'>
                {t('devtools.codegen.nextPermBlock')}: {meta.nextBusinessDirId}+
              </Badge>
            </div>
          )
        }
      />

      <Tabs
        value={topTab}
        onValueChange={(v) => setTopTab(v as 'wizard' | 'history')}
      >
        <TabsList>
          <TabsTrigger value='wizard' className='gap-1.5'>
            <Code2 className='size-4' />
            {t('devtools.codegen.wizardTab')}
          </TabsTrigger>
          <TabsTrigger value='history' className='gap-1.5'>
            <History className='size-4' />
            {t('devtools.codegen.historyTab')} ({historyData?.items.length ?? 0}
            )
          </TabsTrigger>
        </TabsList>

        <TabsContent value='wizard' className='mt-4 space-y-4'>
          {/* Stepper Bar */}
          <div className='flex flex-wrap items-center gap-2 rounded-lg border bg-card p-3'>
            {stepLabels.map((label, i) => {
              const num = i + 1
              const active = step === num
              const done = step > num
              return (
                <button
                  key={num}
                  type='button'
                  onClick={() => {
                    if (
                      num <= 2 ||
                      (num === 3 && planResult?.valid) ||
                      (num >= 4 && applyResult)
                    ) {
                      setStep(num)
                    }
                  }}
                  className={`flex items-center gap-2 rounded-md px-3 py-1.5 text-sm transition-colors ${
                    active
                      ? 'bg-primary font-medium text-primary-foreground'
                      : done
                        ? 'bg-muted text-foreground'
                        : 'text-muted-foreground hover:bg-muted/50'
                  }`}
                >
                  <span className='inline-flex size-5 items-center justify-center rounded-full border text-xs'>
                    {num}
                  </span>
                  <span>{label}</span>
                </button>
              )
            })}
          </div>

          {planResult && !planResult.valid && (
            <Card className='border-destructive'>
              <CardHeader className='py-3'>
                <CardTitle className='flex items-center gap-2 text-sm text-destructive'>
                  <AlertTriangle className='size-4' />
                  {t('devtools.codegen.validationFailed')}
                </CardTitle>
              </CardHeader>
              <CardContent className='pb-3'>
                <ul className='list-disc space-y-1 ps-5 text-xs text-destructive'>
                  {planResult.errors.map((e, i) => (
                    <li key={i}>
                      <span className='font-mono font-medium'>{e.field}</span>:{' '}
                      {e.message}
                    </li>
                  ))}
                </ul>
              </CardContent>
            </Card>
          )}

          {/* Step 1: Basic Info */}
          {step === 1 && (
            <Card>
              <CardHeader>
                <CardTitle>{t('devtools.codegen.step1')}</CardTitle>
                <CardDescription>
                  {t('devtools.codegen.step1Desc')}
                </CardDescription>
              </CardHeader>
              <CardContent className='grid grid-cols-1 gap-4 md:grid-cols-3'>
                <div className='space-y-1.5'>
                  <Label>{t('devtools.codegen.module')}</Label>
                  <Input
                    value={spec.module}
                    onChange={(e) => {
                      const mod = e.target.value
                      setSpec((prev) => ({
                        ...prev,
                        module: mod,
                        entity: snakeToPascal(mod) || prev.entity,
                        table: mod ? `biz_${mod}` : prev.table,
                      }))
                    }}
                    placeholder='customer'
                  />
                </div>
                <div className='space-y-1.5'>
                  <Label>{t('devtools.codegen.entity')}</Label>
                  <Input
                    value={spec.entity}
                    onChange={(e) =>
                      setSpec((prev) => ({ ...prev, entity: e.target.value }))
                    }
                    placeholder='Customer'
                  />
                </div>
                <div className='space-y-1.5'>
                  <Label>{t('devtools.codegen.table')}</Label>
                  <Input
                    value={spec.table}
                    onChange={(e) =>
                      setSpec((prev) => ({ ...prev, table: e.target.value }))
                    }
                    placeholder='biz_customer'
                  />
                </div>

                <div className='space-y-1.5'>
                  <Label>{t('devtools.codegen.template')}</Label>
                  <Select
                    value={spec.template}
                    onValueChange={(v) =>
                      setSpec((prev) => ({
                        ...prev,
                        template: v as 'single' | 'tree',
                      }))
                    }
                  >
                    <SelectTrigger>
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                      <SelectItem value='single'>
                        {t('devtools.codegen.templateSingle')}
                      </SelectItem>
                      <SelectItem value='tree'>
                        {t('devtools.codegen.templateTree')}
                      </SelectItem>
                    </SelectContent>
                  </Select>
                </div>
                <div className='space-y-1.5'>
                  <Label>{t('devtools.codegen.titleZh')}</Label>
                  <Input
                    value={spec.titleZh}
                    onChange={(e) =>
                      setSpec((prev) => ({ ...prev, titleZh: e.target.value }))
                    }
                  />
                </div>
                <div className='space-y-1.5'>
                  <Label>{t('devtools.codegen.titleEn')}</Label>
                  <Input
                    value={spec.titleEn}
                    onChange={(e) =>
                      setSpec((prev) => ({ ...prev, titleEn: e.target.value }))
                    }
                  />
                </div>

                <div className='space-y-1.5'>
                  <Label>{t('devtools.codegen.parentDir')}</Label>
                  <Select
                    value={
                      spec.parentDirId === 0
                        ? '__new__'
                        : String(spec.parentDirId)
                    }
                    onValueChange={(v) => {
                      if (v === '__new__') {
                        setSpec((prev) => ({
                          ...prev,
                          parentDirId: 0,
                          dirKey: prev.module || 'biz',
                          apiBase: undefined,
                          menuPath: undefined,
                          permPrefix: undefined,
                        }))
                        return
                      }
                      const nextId = Number(v)
                      const matched = (meta?.dirs ?? []).find(
                        (d) => d.id === nextId
                      )
                      const derivedKey = matched?.path
                        ? matched.path.replace(/^\/+/, '').split('/')[0] || ''
                        : ''
                      setSpec((prev) => ({
                        ...prev,
                        parentDirId: nextId,
                        dirKey: derivedKey || prev.dirKey,
                        apiBase: undefined,
                        menuPath: undefined,
                        permPrefix: undefined,
                      }))
                    }}
                  >
                    <SelectTrigger>
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                      <SelectItem value='__new__'>
                        {t('devtools.codegen.newDirOption')}
                      </SelectItem>
                      {(meta?.dirs ?? []).map((d) => (
                        <SelectItem key={d.id} value={String(d.id)}>
                          {d.title} ({d.path})
                        </SelectItem>
                      ))}
                    </SelectContent>
                  </Select>
                </div>

                <div className='space-y-1.5'>
                  <Label>{t('devtools.codegen.icon')}</Label>
                  <Select
                    value={spec.icon}
                    onValueChange={(v) =>
                      setSpec((prev) => ({ ...prev, icon: v }))
                    }
                  >
                    <SelectTrigger>
                      <div className='flex items-center gap-2'>
                        <DynamicIcon name={spec.icon} className='size-4' />
                        <SelectValue />
                      </div>
                    </SelectTrigger>
                    <SelectContent className='max-h-64'>
                      {(
                        meta?.icons ?? ['Building2', 'FolderTree', 'Package']
                      ).map((ic) => (
                        <SelectItem key={ic} value={ic}>
                          <span className='flex items-center gap-2'>
                            <DynamicIcon name={ic} className='size-4' />
                            {ic}
                          </span>
                        </SelectItem>
                      ))}
                    </SelectContent>
                  </Select>
                </div>

                <div className='space-y-1.5'>
                  <Label>{t('devtools.codegen.feature')}</Label>
                  <Input
                    value={spec.feature}
                    onChange={(e) =>
                      setSpec((prev) => ({ ...prev, feature: e.target.value }))
                    }
                    placeholder={t('devtools.codegen.featurePlaceholder')}
                  />
                </div>

                {spec.parentDirId === 0 && (
                  <>
                    <div className='space-y-1.5'>
                      <Label>{t('devtools.codegen.dirKey')}</Label>
                      <Input
                        value={spec.dirKey}
                        onChange={(e) =>
                          setSpec((prev) => ({
                            ...prev,
                            dirKey: e.target.value,
                          }))
                        }
                        placeholder='crm'
                      />
                    </div>
                    <div className='space-y-1.5'>
                      <Label>{t('devtools.codegen.dirTitleZh')}</Label>
                      <Input
                        value={spec.dirTitleZh}
                        onChange={(e) =>
                          setSpec((prev) => ({
                            ...prev,
                            dirTitleZh: e.target.value,
                          }))
                        }
                      />
                    </div>
                    <div className='space-y-1.5'>
                      <Label>{t('devtools.codegen.dirTitleEn')}</Label>
                      <Input
                        value={spec.dirTitleEn}
                        onChange={(e) =>
                          setSpec((prev) => ({
                            ...prev,
                            dirTitleEn: e.target.value,
                          }))
                        }
                      />
                    </div>
                  </>
                )}

                <div className='flex flex-wrap items-center gap-6 pt-2 md:col-span-3'>
                  <label className='flex items-center gap-2 text-sm'>
                    <Switch
                      checked={spec.tenantScoped}
                      onCheckedChange={(v) =>
                        setSpec((prev) => ({
                          ...prev,
                          tenantScoped: v,
                          dataScope: v ? prev.dataScope : false,
                          platformOnly: v ? false : prev.platformOnly,
                        }))
                      }
                    />
                    {t('devtools.codegen.tenantScoped')}
                  </label>
                  <label className='flex items-center gap-2 text-sm'>
                    <Switch
                      checked={spec.tenantScoped && spec.dataScope}
                      disabled={!spec.tenantScoped}
                      onCheckedChange={(v) =>
                        setSpec((prev) => ({ ...prev, dataScope: v }))
                      }
                    />
                    {t('devtools.codegen.dataScope')}
                  </label>
                  {!spec.tenantScoped && (
                    <label className='flex items-center gap-2 text-sm'>
                      <Switch
                        checked={spec.platformOnly}
                        onCheckedChange={(v) =>
                          setSpec((prev) => ({ ...prev, platformOnly: v }))
                        }
                      />
                      {t('devtools.codegen.platformOnly')}
                    </label>
                  )}
                  <label className='flex items-center gap-2 text-sm'>
                    <Switch
                      checked={spec.hasStatus}
                      onCheckedChange={(v) =>
                        setSpec((prev) => ({ ...prev, hasStatus: v }))
                      }
                    />
                    {t('devtools.codegen.hasStatus')}
                  </label>
                </div>

                <div className='flex justify-end md:col-span-3'>
                  <Button onClick={() => setStep(2)}>
                    {t('devtools.codegen.nextStep')}
                  </Button>
                </div>
              </CardContent>
            </Card>
          )}

          {/* Step 2: Fields Designer */}
          {step === 2 && (
            <Card>
              <CardHeader className='flex flex-row items-center justify-between'>
                <div>
                  <CardTitle>{t('devtools.codegen.step2')}</CardTitle>
                  <CardDescription>
                    {t('devtools.codegen.step2Desc')}
                  </CardDescription>
                </div>
                <Button size='sm' variant='outline' onClick={addField}>
                  <Plus className='size-4' />
                  {t('devtools.codegen.addField')}
                </Button>
              </CardHeader>
              <CardContent className='space-y-4'>
                <div className='overflow-x-auto rounded-md border'>
                  <table className='w-full text-sm'>
                    <thead className='bg-muted/50 text-start text-xs'>
                      <tr>
                        <th className='p-2'>
                          {t('devtools.codegen.fieldName')}
                        </th>
                        <th className='p-2'>
                          {t('devtools.codegen.fieldType')}
                        </th>
                        <th className='p-2'>
                          {t('devtools.codegen.fieldDictType')}
                        </th>
                        <th className='w-20 p-2'>
                          {t('devtools.codegen.fieldLength')}
                        </th>
                        <th className='p-2'>
                          {t('devtools.codegen.fieldLabelZh')}
                        </th>
                        <th className='p-2'>
                          {t('devtools.codegen.fieldLabelEn')}
                        </th>
                        <th className='p-2'>
                          {t('devtools.codegen.fieldQuery')}
                        </th>
                        <th className='p-2 text-center'>
                          {t('devtools.codegen.fieldReq')}
                        </th>
                        <th className='p-2 text-center'>
                          {t('devtools.codegen.fieldUnique')}
                        </th>
                        <th className='p-2 text-center'>
                          {t('devtools.codegen.fieldList')}
                        </th>
                        <th className='p-2 text-end'>{t('common.actions')}</th>
                      </tr>
                    </thead>
                    <tbody className='divide-y'>
                      {spec.fields.map((f, idx) => (
                        <tr key={idx}>
                          <td className='p-1.5'>
                            <Input
                              className='h-8 w-32 font-mono text-xs'
                              value={f.name}
                              onChange={(e) =>
                                updateField(idx, { name: e.target.value })
                              }
                            />
                          </td>
                          <td className='p-1.5'>
                            <Select
                              value={f.type}
                              onValueChange={(v) => {
                                const nextType = v as CodegenFieldSpec['type']
                                updateField(idx, {
                                  type: nextType,
                                  unique: UNIQUE_ALLOWED_TYPES.has(nextType)
                                    ? f.unique
                                    : false,
                                  dictType:
                                    nextType === 'dict'
                                      ? f.dictType ||
                                        meta?.dictTypes[0]?.code ||
                                        ''
                                      : '',
                                })
                              }}
                            >
                              <SelectTrigger className='h-8 w-28 text-xs'>
                                <SelectValue />
                              </SelectTrigger>
                              <SelectContent>
                                {FIELD_TYPES.map((ft) => (
                                  <SelectItem key={ft} value={ft}>
                                    {ft}
                                  </SelectItem>
                                ))}
                              </SelectContent>
                            </Select>
                          </td>
                          <td className='p-1.5'>
                            {f.type === 'dict' ? (
                              meta?.dictTypes.length ? (
                                <Select
                                  value={f.dictType || '__none__'}
                                  onValueChange={(v) =>
                                    updateField(idx, {
                                      dictType: v === '__none__' ? '' : v,
                                    })
                                  }
                                >
                                  <SelectTrigger className='h-8 w-36 text-xs'>
                                    <SelectValue
                                      placeholder={t(
                                        'devtools.codegen.fieldDictPlaceholder'
                                      )}
                                    />
                                  </SelectTrigger>
                                  <SelectContent>
                                    <SelectItem value='__none__'>
                                      {t('common.pleaseSelect')}
                                    </SelectItem>
                                    {meta.dictTypes.map((dt) => (
                                      <SelectItem key={dt.code} value={dt.code}>
                                        {dt.name} ({dt.code})
                                      </SelectItem>
                                    ))}
                                  </SelectContent>
                                </Select>
                              ) : (
                                <Input
                                  className='h-8 w-36 font-mono text-xs'
                                  placeholder={t(
                                    'devtools.codegen.fieldDictPlaceholder'
                                  )}
                                  value={f.dictType ?? ''}
                                  onChange={(e) =>
                                    updateField(idx, {
                                      dictType: e.target.value,
                                    })
                                  }
                                />
                              )
                            ) : (
                              <span className='text-xs text-muted-foreground'>
                                -
                              </span>
                            )}
                          </td>
                          <td className='p-1.5'>
                            <Input
                              type='number'
                              className='h-8 w-20 text-xs'
                              disabled={f.type !== 'string'}
                              value={f.length ?? 128}
                              onChange={(e) =>
                                updateField(idx, {
                                  length: Number(e.target.value) || 128,
                                })
                              }
                            />
                          </td>
                          <td className='p-1.5'>
                            <Input
                              className='h-8 w-28 text-xs'
                              value={f.labelZh}
                              onChange={(e) =>
                                updateField(idx, { labelZh: e.target.value })
                              }
                            />
                          </td>
                          <td className='p-1.5'>
                            <Input
                              className='h-8 w-28 text-xs'
                              value={f.labelEn}
                              onChange={(e) =>
                                updateField(idx, { labelEn: e.target.value })
                              }
                            />
                          </td>
                          <td className='p-1.5'>
                            <Select
                              value={f.queryMode ?? 'none'}
                              onValueChange={(v) =>
                                updateField(idx, {
                                  queryMode: v as 'none' | 'eq' | 'like',
                                })
                              }
                            >
                              <SelectTrigger className='h-8 w-24 text-xs'>
                                <SelectValue />
                              </SelectTrigger>
                              <SelectContent>
                                <SelectItem value='none'>none</SelectItem>
                                <SelectItem value='like'>like</SelectItem>
                                <SelectItem value='eq'>eq</SelectItem>
                              </SelectContent>
                            </Select>
                          </td>
                          <td className='p-1.5 text-center'>
                            <Checkbox
                              checked={!!f.required}
                              onCheckedChange={(v) => {
                                const req = Boolean(v)
                                updateField(idx, {
                                  required: req,
                                  unique: req ? f.unique : false,
                                })
                              }}
                            />
                          </td>
                          <td className='p-1.5 text-center'>
                            <Checkbox
                              checked={!!f.unique}
                              disabled={
                                !UNIQUE_ALLOWED_TYPES.has(f.type) || !f.required
                              }
                              onCheckedChange={(v) =>
                                updateField(idx, { unique: Boolean(v) })
                              }
                            />
                          </td>
                          <td className='p-1.5 text-center'>
                            <Checkbox
                              checked={f.listVisible !== false}
                              onCheckedChange={(v) =>
                                updateField(idx, { listVisible: Boolean(v) })
                              }
                            />
                          </td>
                          <td className='p-1.5 text-end whitespace-nowrap'>
                            <Button
                              size='icon'
                              variant='ghost'
                              className='size-7'
                              onClick={() => moveField(idx, -1)}
                              disabled={idx === 0}
                            >
                              <ArrowUp className='size-3.5' />
                            </Button>
                            <Button
                              size='icon'
                              variant='ghost'
                              className='size-7'
                              onClick={() => moveField(idx, 1)}
                              disabled={idx === spec.fields.length - 1}
                            >
                              <ArrowDown className='size-3.5' />
                            </Button>
                            <Button
                              size='icon'
                              variant='ghost'
                              className='size-7'
                              onClick={() => removeField(idx)}
                              disabled={spec.fields.length <= 1}
                            >
                              <Trash2 className='size-3.5 text-destructive' />
                            </Button>
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>

                <div className='flex justify-between'>
                  <Button variant='outline' onClick={() => setStep(1)}>
                    {t('devtools.codegen.prevStep')}
                  </Button>
                  <Button
                    onClick={() => previewMut.mutate()}
                    disabled={previewMut.isPending}
                  >
                    {previewMut.isPending && (
                      <Loader2 className='size-4 animate-spin' />
                    )}
                    {t('devtools.codegen.generatePreview')}
                  </Button>
                </div>
              </CardContent>
            </Card>
          )}

          {/* Step 3: Code & Diff Preview */}
          {step === 3 && planResult?.valid && planResult.summary && (
            <div className='space-y-4'>
              <div className='grid grid-cols-2 gap-3 md:grid-cols-4'>
                <Card>
                  <CardContent className='pt-4'>
                    <div className='text-xs text-muted-foreground'>
                      {t('devtools.codegen.addedFiles')}
                    </div>
                    <div className='text-2xl font-bold text-emerald-600'>
                      +{planResult.summary.addedCount}
                    </div>
                  </CardContent>
                </Card>
                <Card>
                  <CardContent className='pt-4'>
                    <div className='text-xs text-muted-foreground'>
                      {t('devtools.codegen.modifiedFiles')}
                    </div>
                    <div className='text-2xl font-bold text-amber-600'>
                      ~{planResult.summary.modifiedCount}
                    </div>
                  </CardContent>
                </Card>
                <Card>
                  <CardContent className='pt-4'>
                    <div className='text-xs text-muted-foreground'>
                      {t('devtools.codegen.migrationLabel')}
                    </div>
                    <div className='font-mono text-lg font-semibold'>
                      {planResult.summary.migrationNumber}
                    </div>
                  </CardContent>
                </Card>
                <Card>
                  <CardContent className='pt-4'>
                    <div className='text-xs text-muted-foreground'>
                      {t('devtools.codegen.endpointsCount')}
                    </div>
                    <div className='text-2xl font-bold'>
                      {planResult.summary.endpoints.length}
                    </div>
                  </CardContent>
                </Card>
              </div>

              {planResult.summary.dirtyTargets.length > 0 && (
                <Card className='border-amber-500/60 bg-amber-50/40 dark:bg-amber-950/20'>
                  <CardContent className='flex flex-wrap items-center justify-between gap-2 py-3 text-sm'>
                    <div className='flex items-center gap-2'>
                      <AlertTriangle className='size-4 text-amber-600' />
                      <span>
                        {t('devtools.codegen.dirtyWarning')}:{' '}
                        <span className='font-mono text-xs'>
                          {planResult.summary.dirtyTargets.join(', ')}
                        </span>
                      </span>
                    </div>
                    <label className='flex items-center gap-2 text-xs'>
                      <Checkbox
                        checked={forceDirty}
                        onCheckedChange={(v) => setForceDirty(Boolean(v))}
                      />
                      {t('devtools.codegen.forceDirty')}
                    </label>
                  </CardContent>
                </Card>
              )}

              <div className='grid grid-cols-1 gap-4 lg:grid-cols-12'>
                <Card className='lg:col-span-4'>
                  <CardHeader className='py-3'>
                    <CardTitle className='text-sm'>
                      {t('devtools.codegen.fileTree')}
                    </CardTitle>
                  </CardHeader>
                  <CardContent className='max-h-[540px] space-y-3 overflow-y-auto pt-0'>
                    {groupedFiles.map(([layer, files]) => (
                      <div key={layer} className='space-y-1'>
                        <div className='text-xs font-semibold tracking-wide text-muted-foreground uppercase'>
                          {layer}
                        </div>
                        {files.map((f) => (
                          <button
                            key={f.path}
                            type='button'
                            onClick={() => {
                              setSelectedFile(f.path)
                              setViewMode(
                                f.action === 'modify' ? 'diff' : 'code'
                              )
                            }}
                            className={`flex w-full items-center justify-between gap-2 rounded px-2 py-1 text-start text-xs transition-colors ${
                              activeFile?.path === f.path
                                ? 'bg-primary text-primary-foreground'
                                : 'hover:bg-muted'
                            }`}
                          >
                            <span className='flex items-center gap-1.5 truncate font-mono'>
                              <FileCode2 className='size-3.5 shrink-0' />
                              <span className='truncate'>{f.path}</span>
                            </span>
                            <Badge
                              variant={
                                f.action === 'add' ? 'default' : 'secondary'
                              }
                              className='h-4 px-1 text-[10px]'
                            >
                              {f.action === 'add' ? 'A' : 'M'}
                            </Badge>
                          </button>
                        ))}
                      </div>
                    ))}
                  </CardContent>
                </Card>

                <Card className='lg:col-span-8'>
                  <CardHeader className='flex flex-row items-center justify-between gap-2 py-3'>
                    <div className='truncate font-mono text-xs'>
                      {activeFile?.path}
                    </div>
                    <div className='flex items-center gap-1.5'>
                      {activeFile?.action === 'modify' && (
                        <>
                          <Button
                            size='sm'
                            variant={
                              viewMode === 'diff' ? 'default' : 'outline'
                            }
                            className='h-7 text-xs'
                            onClick={() => setViewMode('diff')}
                          >
                            Diff
                          </Button>
                          <Button
                            size='sm'
                            variant={
                              viewMode === 'code' ? 'default' : 'outline'
                            }
                            className='h-7 text-xs'
                            onClick={() => setViewMode('code')}
                          >
                            {t('devtools.codegen.fullCode')}
                          </Button>
                        </>
                      )}
                      {activeFile && (
                        <Button
                          size='sm'
                          variant='outline'
                          className='h-7 text-xs'
                          onClick={() =>
                            void copyContent(
                              viewMode === 'diff' && activeFile.diff
                                ? activeFile.diff
                                : activeFile.content
                            )
                          }
                        >
                          <Copy className='size-3.5' />
                        </Button>
                      )}
                    </div>
                  </CardHeader>
                  <CardContent className='pt-0'>
                    <pre className='max-h-[500px] overflow-auto rounded-md bg-muted/60 p-3 font-mono text-xs leading-5'>
                      {activeFile
                        ? viewMode === 'diff' && activeFile.diff
                          ? activeFile.diff
                          : activeFile.content
                        : ''}
                    </pre>
                  </CardContent>
                </Card>
              </div>

              <div className='flex flex-wrap items-center justify-between gap-2'>
                <Button variant='outline' onClick={() => setStep(2)}>
                  {t('devtools.codegen.prevStep')}
                </Button>
                <div className='flex items-center gap-2'>
                  <Button
                    variant='outline'
                    onClick={() =>
                      void codegenClient
                        .downloadZip(spec)
                        .catch((e) => handleServerError(e))
                    }
                  >
                    <Download className='size-4' />
                    {t('devtools.codegen.downloadZip')}
                  </Button>
                  <Button
                    onClick={() => applyMut.mutate()}
                    disabled={
                      applyMut.isPending ||
                      (planResult.summary.dirtyTargets.length > 0 &&
                        !forceDirty)
                    }
                  >
                    {applyMut.isPending ? (
                      <Loader2 className='size-4 animate-spin' />
                    ) : (
                      <Play className='size-4' />
                    )}
                    {t('devtools.codegen.applyAndVerify')}
                  </Button>
                </div>
              </div>
            </div>
          )}

          {/* Step 4: Execution & Verification Timeline */}
          {step === 4 && applyResult && (
            <Card>
              <CardHeader className='flex flex-row items-center justify-between'>
                <div>
                  <CardTitle>{t('devtools.codegen.step4')}</CardTitle>
                  <CardDescription className='font-mono text-xs'>
                    Run ID: {applyResult.runId}
                  </CardDescription>
                </div>
                <div className='flex items-center gap-2'>
                  <ConfirmButton
                    title={t('devtools.codegen.undoRun')}
                    description={t('devtools.codegen.undoConfirm', {
                      runId: applyResult.runId,
                    })}
                    destructive
                    onConfirm={() => undoMut.mutateAsync(applyResult.runId)}
                  >
                    <Button
                      variant='outline'
                      size='sm'
                      disabled={
                        verifyRunning ||
                        undoMut.isPending ||
                        Boolean(revertedRunIds[applyResult.runId])
                      }
                    >
                      <RotateCcw className='size-4' />
                      {revertedRunIds[applyResult.runId]
                        ? t('devtools.codegen.statusReverted')
                        : t('devtools.codegen.undoRun')}
                    </Button>
                  </ConfirmButton>
                  {!verifyRunning && (
                    <Button size='sm' onClick={() => setStep(5)}>
                      {t('devtools.codegen.viewSummary')}
                    </Button>
                  )}
                </div>
              </CardHeader>
              <CardContent className='space-y-2'>
                {verifySteps.length === 0 && verifyRunning && (
                  <div className='flex items-center gap-2 text-sm text-muted-foreground'>
                    <Loader2 className='size-4 animate-spin' />
                    {t('devtools.codegen.startingVerify')}
                  </div>
                )}
                {verifySteps.map((st) => (
                  <div key={st.id} className='rounded-md border'>
                    <button
                      type='button'
                      onClick={() =>
                        setExpandedStep((cur) => (cur === st.id ? null : st.id))
                      }
                      className='flex w-full items-center justify-between p-3 text-start text-sm'
                    >
                      <span className='flex items-center gap-2 font-mono'>
                        {st.status === 'running' && (
                          <Loader2 className='size-4 animate-spin text-blue-500' />
                        )}
                        {st.status === 'passed' && (
                          <CheckCircle2 className='size-4 text-emerald-600' />
                        )}
                        {st.status === 'failed' && (
                          <XCircle className='size-4 text-destructive' />
                        )}
                        {st.status === 'skipped' && (
                          <AlertTriangle className='size-4 text-muted-foreground' />
                        )}
                        {st.label}
                      </span>
                      <span className='text-xs text-muted-foreground'>
                        {st.durationMs > 0
                          ? `${formatNumber(st.durationMs)} ms`
                          : st.status}
                      </span>
                    </button>
                    {(expandedStep === st.id || st.status === 'failed') &&
                      st.output && (
                        <pre className='max-h-60 overflow-auto border-t bg-muted/40 p-3 font-mono text-xs'>
                          {st.output}
                        </pre>
                      )}
                  </div>
                ))}
              </CardContent>
            </Card>
          )}

          {/* Step 5: Summary */}
          {step === 5 && applyResult && (
            <Card>
              <CardHeader>
                <CardTitle className='flex items-center gap-2'>
                  {verifyOk ? (
                    <CheckCircle2 className='size-5 text-emerald-600' />
                  ) : (
                    <AlertTriangle className='size-5 text-amber-600' />
                  )}
                  {t('devtools.codegen.step5')}
                </CardTitle>
                <CardDescription>
                  {verifyOk
                    ? t('devtools.codegen.summaryOk')
                    : t('devtools.codegen.summaryWarn')}
                </CardDescription>
              </CardHeader>
              <CardContent className='space-y-4 text-sm'>
                <div className='space-y-1'>
                  <div className='font-medium'>
                    {t('devtools.codegen.generatedEndpoints')}
                  </div>
                  <div className='space-y-1 rounded-md border p-2 font-mono text-xs'>
                    {applyResult.summary.endpoints.map((ep) => (
                      <div
                        key={ep.operationId}
                        className='flex items-center gap-2'
                      >
                        <Badge variant='outline'>{ep.method}</Badge>
                        <span>{ep.path}</span>
                        <span className='text-muted-foreground'>
                          ({ep.permission})
                        </span>
                      </div>
                    ))}
                  </div>
                </div>

                <div className='space-y-1'>
                  <div className='font-medium'>
                    {t('devtools.codegen.nextCommands')}
                  </div>
                  <pre className='rounded-md bg-muted p-3 font-mono text-xs'>
                    {`cd backends/go && go run ./cmd/server migrate\ngo run ./cmd/server serve`}
                  </pre>
                </div>

                <div className='flex justify-between'>
                  <ConfirmButton
                    title={t('devtools.codegen.undoRun')}
                    description={t('devtools.codegen.undoConfirm', {
                      runId: applyResult.runId,
                    })}
                    destructive
                    onConfirm={() => undoMut.mutateAsync(applyResult.runId)}
                  >
                    <Button
                      variant='outline'
                      disabled={
                        undoMut.isPending ||
                        Boolean(revertedRunIds[applyResult.runId])
                      }
                    >
                      <RotateCcw className='size-4' />
                      {revertedRunIds[applyResult.runId]
                        ? t('devtools.codegen.statusReverted')
                        : t('devtools.codegen.undoRun')}
                    </Button>
                  </ConfirmButton>
                  <Button
                    onClick={() => {
                      setStep(1)
                      setPlanResult(null)
                      setApplyResult(null)
                    }}
                  >
                    {t('devtools.codegen.startNew')}
                  </Button>
                </div>
              </CardContent>
            </Card>
          )}
        </TabsContent>

        {/* History Tab */}
        <TabsContent value='history' className='mt-4'>
          <Card>
            <CardHeader>
              <CardTitle>{t('devtools.codegen.historyTab')}</CardTitle>
              <CardDescription>
                {t('devtools.codegen.historyDesc')}
              </CardDescription>
            </CardHeader>
            <CardContent>
              {historyLoading ? (
                <div className='py-6 text-center text-sm text-muted-foreground'>
                  {t('common.loading')}
                </div>
              ) : !historyData?.items.length ? (
                <div className='py-6 text-center text-sm text-muted-foreground'>
                  {t('common.noData')}
                </div>
              ) : (
                <div className='divide-y rounded-md border'>
                  {historyData.items.map((item) => (
                    <div
                      key={item.runId}
                      className='flex flex-wrap items-center justify-between gap-2 p-3 text-sm'
                    >
                      <div className='space-y-0.5'>
                        <div className='flex items-center gap-2 font-medium'>
                          <span>
                            {item.titleZh} / {item.titleEn}
                          </span>
                          <Badge variant='outline'>
                            {item.template === 'tree'
                              ? t('devtools.codegen.templateTree')
                              : t('devtools.codegen.templateSingle')}
                          </Badge>
                          <Badge
                            variant={
                              item.status === 'applied'
                                ? 'default'
                                : 'secondary'
                            }
                          >
                            {item.status === 'applied'
                              ? t('devtools.codegen.statusApplied')
                              : t('devtools.codegen.statusReverted')}
                          </Badge>
                        </div>
                        <div className='font-mono text-xs text-muted-foreground'>
                          {item.runId} · +{item.addedCount} / ~
                          {item.modifiedCount} ·{' '}
                          {formatDateTime(item.createdAt)}
                        </div>
                      </div>
                      <div className='flex items-center gap-2'>
                        <Button
                          size='sm'
                          variant='outline'
                          onClick={() => loadFromHistory(item)}
                        >
                          {t('devtools.codegen.loadSpec')}
                        </Button>
                        {item.status === 'applied' && (
                          <ConfirmButton
                            title={t('devtools.codegen.undoRun')}
                            description={t('devtools.codegen.undoConfirm', {
                              runId: item.runId,
                            })}
                            destructive
                            onConfirm={() => undoMut.mutateAsync(item.runId)}
                          >
                            <Button
                              size='sm'
                              variant='destructive'
                              disabled={
                                undoMut.isPending ||
                                Boolean(revertedRunIds[item.runId])
                              }
                            >
                              <RotateCcw className='size-3.5' />
                              {t('devtools.codegen.undoRun')}
                            </Button>
                          </ConfirmButton>
                        )}
                      </div>
                    </div>
                  ))}
                </div>
              )}
            </CardContent>
          </Card>
        </TabsContent>
      </Tabs>
    </Main>
  )
}
