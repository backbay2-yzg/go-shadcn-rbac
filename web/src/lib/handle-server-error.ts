import type { FieldValues, Path, UseFormReturn } from 'react-hook-form'
import { toast } from 'sonner'
import { ApiError } from '@/api/client'

/**
 * 统一处理接口错误：字段错误回填到表单，其余以 toast 提示。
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
    if (form && error.errors.length > 0) {
      for (const fe of error.errors) {
        form.setError(fe.field as Path<T>, { type: 'server', message: fe.message })
      }
    }
    toast.error(error.message)
    return
  }
  toast.error('操作失败，请稍后重试')
}
