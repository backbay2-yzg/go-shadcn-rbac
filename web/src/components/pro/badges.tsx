import { Badge } from '@/components/ui/badge'
import { useDict } from '@/hooks/use-dict'

type Variant = 'default' | 'secondary' | 'destructive' | 'outline'

function toVariant(tag?: string): Variant {
  return tag === 'secondary' || tag === 'destructive' || tag === 'outline'
    ? tag
    : 'default'
}

/** 状态标签：1 启用 / 2 停用 */
export function StatusBadge({ status }: { status: number }) {
  return status === 1 ? (
    <Badge variant='default'>启用</Badge>
  ) : (
    <Badge variant='destructive'>停用</Badge>
  )
}

/** 字典标签：按字典项的 tagType 显示样式 */
export function DictBadge({
  type,
  value,
}: {
  type: string
  value: string | number
}) {
  const options = useDict(type)
  const opt = options.find((o) => o.value === String(value))
  if (!opt) return <span>{String(value)}</span>
  return <Badge variant={toVariant(opt.tagType)}>{opt.label}</Badge>
}
