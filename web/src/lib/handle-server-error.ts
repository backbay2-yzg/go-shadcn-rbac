import type { FieldValues, Path, UseFormReturn } from 'react-hook-form'
import { i18n } from '@/i18n'
import { toast } from 'sonner'
import { ApiError } from '@/api/client'

function hasFormField<T extends FieldValues>(
  form: UseFormReturn<T>,
  field: string
): boolean {
  if (!field) return false
  let cur: unknown = form.getValues()
  for (const seg of field.split('.')) {
    if (cur === null || typeof cur !== 'object' || !(seg in cur)) {
      return false
    }
    cur = (cur as Record<string, unknown>)[seg]
  }
  return true
}

/**
 * 统一处理接口错误：匹配字段的 40000 校验错误回填到表单，无匹配表单项时回退提示首条字段明细。
 */
export function handleServerError<T extends FieldValues>(
  error: unknown,
  form?: UseFormReturn<T>
) {
  if (import.meta.env.DEV) {
    // eslint-disable-next-line no-console
    console.warn(error)
  }
  if (error instanceof ApiError) {
    let matchedField = false
    if (form && error.errors.length > 0) {
      for (const fe of error.errors) {
        if (hasFormField(form, fe.field)) {
          matchedField = true
          form.setError(fe.field as Path<T>, {
            type: 'server',
            message: fe.message,
          })
        }
      }
    }
    const detail =
      !matchedField && error.errors.length > 0 ? error.errors[0].message : ''
    toast.error(detail || error.message)
    return
  }
  toast.error(i18n.t('common.operationFailed'))
}
