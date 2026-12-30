import { translateDict } from '@/i18n'
import { useTranslation } from 'react-i18next'
import { useDict } from '@/hooks/use-dict'
import { Badge } from '@/components/ui/badge'

type Variant = 'default' | 'secondary' | 'destructive' | 'outline'

function toVariant(tag?: string): Variant {
  return tag === 'secondary' || tag === 'destructive' || tag === 'outline'
    ? tag
    : 'default'
}

/** 状态标签：1 启用 / 2 停用 */
export function StatusBadge({ status }: { status: number }) {
  const { t } = useTranslation()
  return status === 1 ? (
    <Badge variant='default'>{t('common.enabled')}</Badge>
  ) : (
    <Badge variant='destructive'>{t('common.disabled')}</Badge>
  )
}

/** 字典标签：按字典项的 tagType 显示样式，优先使用 i18nKey 翻译 */
export function DictBadge({
  type,
  value,
}: {
  type: string
  value: string | number
}) {
  useTranslation()
  const options = useDict(type)
  const opt = options.find((o) => o.value === String(value))
  if (!opt) return <span>{String(value)}</span>
  return (
    <Badge variant={toVariant(opt.tagType)}>
      {translateDict(opt.label, opt.i18nKey)}
    </Badge>
  )
}
