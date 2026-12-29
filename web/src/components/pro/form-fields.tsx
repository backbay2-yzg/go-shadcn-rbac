/**
 * react-hook-form 字段封装：统一 label / 错误提示 / 布局，减少页面样板代码。
 *
 *   <TextField control={form.control} name='username' label='账号' />
 */
import type { ReactNode } from 'react'
import type { Control, FieldPath, FieldValues } from 'react-hook-form'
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

export function NumberField<T extends FieldValues>({
  control,
  name,
  label,
  required,
  className,
}: BaseProps<T>) {
  return (
    <FormField
      control={control}
      name={name}
      render={({ field }) => (
        <FormItem className={className}>
          <Label label={label} required={required} />
          <FormControl>
            <Input
              type='number'
              value={field.value ?? 0}
              onChange={(e) => field.onChange(e.target.value === '' ? 0 : Number(e.target.value))}
              onBlur={field.onBlur}
            />
          </FormControl>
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
            <PasswordInput placeholder={placeholder} autoComplete='new-password' {...field} />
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
            <Textarea placeholder={placeholder} {...field} value={field.value ?? ''} />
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
  placeholder = '请选择',
}: BaseProps<T> & { options: SelectOption[]; numeric?: boolean; placeholder?: string }) {
  return (
    <FormField
      control={control}
      name={name}
      render={({ field }) => (
        <FormItem className={className}>
          <Label label={label} required={required} />
          <Select
            value={field.value === undefined || field.value === null ? '' : String(field.value)}
            onValueChange={(v) => field.onChange(numeric ? Number(v) : v)}
          >
            <FormControl>
              <SelectTrigger className='w-full'>
                <SelectValue placeholder={placeholder} />
              </SelectTrigger>
            </FormControl>
            <SelectContent>
              {options.map((o) => (
                <SelectItem key={o.value} value={o.value} disabled={o.disabled}>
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

const STATUS_OPTIONS: SelectOption[] = [
  { label: '启用', value: '1' },
  { label: '停用', value: '2' },
]

/** 状态字段（1 启用 / 2 停用） */
export function StatusField<T extends FieldValues>(props: Omit<BaseProps<T>, 'label'> & { label?: ReactNode }) {
  return <SelectField {...props} label={props.label ?? '状态'} options={STATUS_OPTIONS} numeric />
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
        <FormItem className={className}>
          <div className='flex items-center justify-between gap-2 rounded-md border px-3 py-2'>
            <div className='space-y-0.5'>
              <FormLabel>{label}</FormLabel>
              {description && <FormDescription className='text-xs'>{description}</FormDescription>}
            </div>
            <FormControl>
              <Switch checked={!!field.value} onCheckedChange={field.onChange} />
            </FormControl>
          </div>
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
}: BaseProps<T> & { options: TreeOption[]; allowRoot?: string; placeholder?: string }) {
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
            <MultiSelect options={options} value={field.value ?? []} onChange={field.onChange} />
          </FormControl>
          <FormMessage />
        </FormItem>
      )}
    />
  )
}

export function IconField<T extends FieldValues>({ control, name, label, className }: BaseProps<T>) {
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
