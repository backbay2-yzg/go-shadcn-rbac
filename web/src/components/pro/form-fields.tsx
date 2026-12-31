/**
 * react-hook-form 字段封装：统一 label / 错误提示 / 布局，减少页面样板代码。
 *
 *   <TextField control={form.control} name='username' label='账号' />
 */
import { useState, type ComponentProps, type ReactNode } from 'react'
import type { Control, FieldPath, FieldValues } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { cn } from '@/lib/utils'
import {
  FormControl,
  FormDescription,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from '@/components/ui/form'
import { Input } from '@/components/ui/input'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Switch } from '@/components/ui/switch'
import { Textarea } from '@/components/ui/textarea'
import { PasswordInput } from '@/components/password-input'
import { IconPicker } from './icon-picker'
import { MultiSelect, type SelectOption } from './multi-select'
import { TreeSelect, type TreeOption } from './tree-select'

interface BaseProps<T extends FieldValues> {
  control: Control<T>
  name: FieldPath<T>
  label: ReactNode
  description?: ReactNode
  required?: boolean
  className?: string
}

function Label({ label, required }: { label: ReactNode; required?: boolean }) {
  return (
    <FormLabel>
      {required && <span className='text-destructive'>*</span>}
      {label}
    </FormLabel>
  )
}

export function TextField<T extends FieldValues>({
  control,
  name,
  label,
  description,
  required,
  className,
  placeholder,
  disabled,
  type = 'text',
}: BaseProps<T> & { placeholder?: string; disabled?: boolean; type?: string }) {
  return (
    <FormField
      control={control}
      name={name}
      render={({ field }) => (
        <FormItem className={className}>
          <Label label={label} required={required} />
          <FormControl>
            <Input
              type={type}
              placeholder={placeholder}
              disabled={disabled}
              {...field}
              value={field.value ?? ''}
            />
          </FormControl>
          {description && <FormDescription>{description}</FormDescription>}
          <FormMessage />
        </FormItem>
      )}
    />
  )
}

function NumberInputControl({
  value,
  onChange,
  onBlur,
  onFocus,
  onKeyDown,
  step = 'any',
  ...rest
}: Omit<
  ComponentProps<typeof Input>,
  'value' | 'onChange' | 'onBlur' | 'type'
> & {
  value: unknown
  onChange: (val: number) => void
  onBlur: () => void
  step?: string | number
}) {
  const numericValue =
    typeof value === 'number' && Number.isFinite(value) ? value : 0
  const [focused, setFocused] = useState(false)
  const [draftState, setDraftState] = useState(() => ({
    text: String(numericValue),
    syncedValue: numericValue,
  }))

  // 外部 form.reset() / form.setValue() 更新字段值时，即便仍处于聚焦态也同步回显，避免失焦写回旧草稿
  const activeDraft =
    draftState.syncedValue === numericValue
      ? draftState.text
      : String(numericValue)

  return (
    <Input
      {...rest}
      type='number'
      step={step}
      value={focused ? activeDraft : String(numericValue)}
      onFocus={(e) => {
        setDraftState({
          text: String(numericValue),
          syncedValue: numericValue,
        })
        setFocused(true)
        onFocus?.(e)
      }}
      onChange={(e) => {
        const raw = e.target.value
        if (raw.trim() === '' || raw === '-' || raw.endsWith('.')) {
          setDraftState({ text: raw, syncedValue: numericValue })
          return
        }
        const parsed = Number(raw)
        if (Number.isFinite(parsed)) {
          setDraftState({ text: raw, syncedValue: parsed })
          onChange(parsed)
        } else {
          setDraftState({ text: raw, syncedValue: numericValue })
        }
      }}
      onKeyDown={(e) => {
        if (e.key === 'Enter') {
          const trimmed = activeDraft.trim()
          if (trimmed === '') {
            setDraftState({ text: '0', syncedValue: 0 })
            onChange(0)
          } else {
            const parsed = Number(trimmed)
            if (Number.isFinite(parsed) && parsed !== numericValue) {
              setDraftState({ text: String(parsed), syncedValue: parsed })
              onChange(parsed)
            }
          }
        }
        onKeyDown?.(e)
      }}
      onBlur={() => {
        const trimmed = activeDraft.trim()
        const parsed = trimmed === '' ? 0 : Number(trimmed)
        const committed = Number.isFinite(parsed) ? parsed : numericValue
        if (committed !== value) {
          onChange(committed)
        }
        setDraftState({ text: String(committed), syncedValue: committed })
        setFocused(false)
        onBlur()
      }}
    />
  )
}

export function NumberField<T extends FieldValues>({
  control,
  name,
  label,
  description,
  required,
  className,
  step = 'any',
}: BaseProps<T> & { step?: string | number }) {
  return (
    <FormField
      control={control}
      name={name}
      render={({ field }) => (
        <FormItem className={className}>
          <Label label={label} required={required} />
          <FormControl>
            <NumberInputControl
              value={field.value}
              onChange={field.onChange}
              onBlur={field.onBlur}
              step={step}
            />
          </FormControl>
          {description && <FormDescription>{description}</FormDescription>}
          <FormMessage />
        </FormItem>
      )}
    />
  )
}

export function PasswordField<T extends FieldValues>({
  control,
  name,
  label,
  required,
  className,
  placeholder,
}: BaseProps<T> & { placeholder?: string }) {
  return (
    <FormField
      control={control}
      name={name}
      render={({ field }) => (
        <FormItem className={className}>
          <Label label={label} required={required} />
          <FormControl>
            <PasswordInput
              placeholder={placeholder}
              autoComplete='new-password'
              {...field}
            />
          </FormControl>
          <FormMessage />
        </FormItem>
      )}
    />
  )
}

export function TextareaField<T extends FieldValues>({
  control,
  name,
  label,
  required,
  className,
  placeholder,
}: BaseProps<T> & { placeholder?: string }) {
  return (
    <FormField
      control={control}
      name={name}
      render={({ field }) => (
        <FormItem className={className}>
          <Label label={label} required={required} />
          <FormControl>
            <Textarea
              placeholder={placeholder}
              {...field}
              value={field.value ?? ''}
            />
          </FormControl>
          <FormMessage />
        </FormItem>
      )}
    />
  )
}

/** 下拉单选；numeric 为 true 时字段值为数字 */
export function SelectField<T extends FieldValues>({
  control,
  name,
  label,
  required,
  className,
  options,
  numeric,
  placeholder,
  disabled,
}: BaseProps<T> & {
  options: SelectOption[]
  numeric?: boolean
  placeholder?: string
  disabled?: boolean
}) {
  const { t } = useTranslation()
  return (
    <FormField
      control={control}
      name={name}
      render={({ field }) => (
        <FormItem className={className}>
          <Label label={label} required={required} />
          <Select
            disabled={disabled}
            value={
              field.value === undefined || field.value === null
                ? ''
                : String(field.value)
            }
            onValueChange={(v) => field.onChange(numeric ? Number(v) : v)}
          >
            <FormControl>
              <SelectTrigger className='w-full'>
                <SelectValue
                  placeholder={placeholder ?? t('common.pleaseSelect')}
                />
              </SelectTrigger>
            </FormControl>
            <SelectContent>
              {options
                .filter((o) => o.value !== '')
                .map((o) => (
                  <SelectItem
                    key={o.value}
                    value={o.value}
                    disabled={o.disabled}
                  >
                    {o.label}
                  </SelectItem>
                ))}
            </SelectContent>
          </Select>
          <FormMessage />
        </FormItem>
      )}
    />
  )
}

/** 状态字段（1 启用 / 2 停用） */
export function StatusField<T extends FieldValues>(
  props: Omit<BaseProps<T>, 'label'> & { label?: ReactNode }
) {
  const { t } = useTranslation()
  const options: SelectOption[] = [
    { label: t('common.enabled'), value: '1' },
    { label: t('common.disabled'), value: '2' },
  ]
  return (
    <SelectField
      {...props}
      label={props.label ?? t('common.status')}
      options={options}
      numeric
    />
  )
}

export function SwitchField<T extends FieldValues>({
  control,
  name,
  label,
  description,
  className,
}: BaseProps<T>) {
  return (
    <FormField
      control={control}
      name={name}
      render={({ field }) => (
        <FormItem className={cn('content-stretch', className)}>
          <div className='flex items-center justify-between gap-2 rounded-md border px-3 py-2'>
            <div className='space-y-0.5'>
              <FormLabel>{label}</FormLabel>
              {description && (
                <FormDescription className='text-xs'>
                  {description}
                </FormDescription>
              )}
            </div>
            <FormControl>
              <Switch
                checked={!!field.value}
                onCheckedChange={field.onChange}
              />
            </FormControl>
          </div>
          <FormMessage />
        </FormItem>
      )}
    />
  )
}

export function TreeSelectField<T extends FieldValues>({
  control,
  name,
  label,
  required,
  className,
  options,
  allowRoot,
  placeholder,
}: BaseProps<T> & {
  options: TreeOption[]
  allowRoot?: string
  placeholder?: string
}) {
  return (
    <FormField
      control={control}
      name={name}
      render={({ field }) => (
        <FormItem className={className}>
          <Label label={label} required={required} />
          <FormControl>
            <TreeSelect
              options={options}
              value={field.value}
              onChange={field.onChange}
              allowRoot={allowRoot}
              placeholder={placeholder}
            />
          </FormControl>
          <FormMessage />
        </FormItem>
      )}
    />
  )
}

export function MultiSelectField<T extends FieldValues>({
  control,
  name,
  label,
  required,
  className,
  options,
}: BaseProps<T> & { options: SelectOption[] }) {
  return (
    <FormField
      control={control}
      name={name}
      render={({ field }) => (
        <FormItem className={className}>
          <Label label={label} required={required} />
          <FormControl>
            <MultiSelect
              options={options}
              value={field.value ?? []}
              onChange={field.onChange}
            />
          </FormControl>
          <FormMessage />
        </FormItem>
      )}
    />
  )
}

export function IconField<T extends FieldValues>({
  control,
  name,
  label,
  className,
}: BaseProps<T>) {
  return (
    <FormField
      control={control}
      name={name}
      render={({ field }) => (
        <FormItem className={className}>
          <FormLabel>{label}</FormLabel>
          <FormControl>
            <IconPicker value={field.value} onChange={field.onChange} />
          </FormControl>
          <FormMessage />
        </FormItem>
      )}
    />
  )
}
