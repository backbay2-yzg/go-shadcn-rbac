import { useState } from 'react'
import { z } from 'zod'
import { useForm, useWatch } from 'react-hook-form'
import { zodResolver } from '@hookform/resolvers/zod'
import '@/i18n'
import '@/styles/index.css'
import { describe, expect, it } from 'vitest'
import { render } from 'vitest-browser-react'
import { page, userEvent } from 'vitest/browser'
import { Form } from '@/components/ui/form'
import {
  NumberField,
  SelectField,
  StatusField,
  SwitchField,
  TextField,
} from './form-fields'

function PackageRowFixture() {
  const form = useForm({
    defaultValues: { name: '', maxUsers: 0, status: 1 },
  })
  return (
    <Form {...form}>
      <form className='w-[624px] p-4'>
        <div data-testid='pkg-grid' className='grid grid-cols-3 gap-4'>
          <TextField
            control={form.control}
            name='name'
            label='套餐名称'
            required
          />
          <NumberField
            control={form.control}
            name='maxUsers'
            label='账号上限'
            description='0 表示不限制账号数量'
          />
          <StatusField control={form.control} name='status' label='状态' />
        </div>
      </form>
    </Form>
  )
}

function NarrowStorageRowFixture() {
  const form = useForm({
    defaultValues: {
      name: 'Local Storage',
      driver: 's3',
      status: 1,
      isDefault: true,
    },
  })
  return (
    <Form {...form}>
      <form
        data-testid='storage-form'
        className='grid w-[464px] gap-3 overflow-x-auto'
      >
        <div className='grid grid-cols-2 gap-3'>
          <TextField
            control={form.control}
            name='name'
            label='配置名称'
            required
          />
          <SelectField
            control={form.control}
            name='driver'
            label='存储驱动'
            options={[
              { label: '本地存储 (Local)', value: 'local' },
              { label: 'S3 兼容协议 (S3 / MinIO / OSS / R2)', value: 's3' },
            ]}
          />
        </div>
        <div className='grid grid-cols-2 gap-3'>
          <StatusField control={form.control} name='status' label='状态' />
          <SwitchField
            control={form.control}
            name='isDefault'
            label='设为默认存储'
          />
        </div>
      </form>
    </Form>
  )
}

describe('Pro FormFields layout', () => {
  it('aligns labels and controls in a multi-column row when one field has a description', async () => {
    await page.viewport(800, 600)
    const screen = await render(<PackageRowFixture />)
    const grid = screen.getByTestId('pkg-grid').element()
    const items = Array.from(
      grid.querySelectorAll<HTMLElement>('[data-slot="form-item"]')
    )
    expect(items).toHaveLength(3)

    const labels = items.map((item) =>
      item.querySelector<HTMLElement>('[data-slot="form-label"]')!
    )
    const controls = items.map((item) =>
      item.querySelector<HTMLElement>('input, button[role="combobox"]')!
    )

    const labelTops = labels.map((el) => el.getBoundingClientRect().top)
    const controlTops = controls.map((el) => el.getBoundingClientRect().top)
    const controlBottoms = controls.map(
      (el) => el.getBoundingClientRect().bottom
    )

    expect(Math.abs(labelTops[0]! - labelTops[1]!)).toBeLessThanOrEqual(1)
    expect(Math.abs(labelTops[1]! - labelTops[2]!)).toBeLessThanOrEqual(1)
    expect(Math.abs(controlTops[0]! - controlTops[1]!)).toBeLessThanOrEqual(1)
    expect(Math.abs(controlTops[1]! - controlTops[2]!)).toBeLessThanOrEqual(1)
    expect(
      Math.abs(controlBottoms[0]! - controlBottoms[1]!)
    ).toBeLessThanOrEqual(1)
    expect(
      Math.abs(controlBottoms[1]! - controlBottoms[2]!)
    ).toBeLessThanOrEqual(1)
  })

  it('truncates long SelectField values inside narrow grid columns without overflow', async () => {
    await page.viewport(800, 600)
    const screen = await render(<NarrowStorageRowFixture />)
    const form = screen.getByTestId('storage-form').element()
    const triggers = form.querySelectorAll<HTMLElement>(
      'button[role="combobox"]'
    )
    expect(triggers.length).toBe(2)

    const driverTrigger = triggers[0]!
    const valueEl = driverTrigger.querySelector<HTMLElement>(
      '[data-slot="select-value"]'
    )!
    const chevronEl = driverTrigger.querySelector<SVGSVGElement>('svg')!

    const formRect = form.getBoundingClientRect()
    const triggerRect = driverTrigger.getBoundingClientRect()
    const valueRect = valueEl.getBoundingClientRect()
    const chevronRect = chevronEl.getBoundingClientRect()

    // No horizontal overflow on form container
    expect(form.scrollWidth).toBeLessThanOrEqual(form.clientWidth)
    // Trigger stays within its half-width column and container right edge
    expect(triggerRect.right).toBeLessThanOrEqual(formRect.right + 1)
    // Value text and chevron remain inside trigger bounds
    expect(valueRect.right).toBeLessThanOrEqual(chevronRect.left + 1)
    expect(chevronRect.right).toBeLessThanOrEqual(triggerRect.right)
    // Truncation CSS is active on select value
    const valueStyle = getComputedStyle(valueEl)
    expect(valueStyle.overflowX).toBe('hidden')
    expect(valueStyle.textOverflow).toBe('ellipsis')

    // SwitchField card keeps matching height with sibling StatusField
    const secondRow = form.children[1] as HTMLElement
    const statusItem = secondRow.children[0] as HTMLElement
    const switchCard = secondRow.children[1]!.firstElementChild as HTMLElement
    expect(
      Math.abs(
        switchCard.getBoundingClientRect().height -
          statusItem.getBoundingClientRect().height
      )
    ).toBeLessThanOrEqual(1)
  })

  it('NumberField keeps strict Zod v4 z.number() valid while clearing/editing decimals', async () => {
    function DecimalFormFixture() {
      const [submitted, setSubmitted] = useState<number | null>(null)
      const schema = z.object({ amount: z.number() })
      const form = useForm<{ amount: number }>({
        resolver: zodResolver(schema),
        defaultValues: { amount: 10 },
      })
      return (
        <Form {...form}>
          <form onSubmit={form.handleSubmit((v) => setSubmitted(v.amount))}>
            <NumberField control={form.control} name='amount' label='Amount' />
            <button type='submit'>Submit</button>
            <div data-testid='submitted'>
              {submitted === null ? '' : String(submitted)}
            </div>
          </form>
        </Form>
      )
    }

    const screen = await render(<DecimalFormFixture />)
    const input = screen.getByLabelText('Amount')
    await userEvent.clear(input)
    await userEvent.fill(input, '12.5')
    await userEvent.click(screen.getByRole('button', { name: 'Submit' }))
    await expect
      .element(screen.getByTestId('submitted'))
      .toHaveTextContent('12.5')

    await userEvent.clear(input)
    await userEvent.tab()
    await expect.element(input).toHaveValue(0)
  })

  it('NumberField resyncs on external form.reset while focused and commits 0 on Enter after clearing', async () => {
    function FocusedResetFixture() {
      const [submitted, setSubmitted] = useState<number | null>(null)
      const schema = z.object({ amount: z.number() })
      const form = useForm<{ amount: number }>({
        resolver: zodResolver(schema),
        defaultValues: { amount: 10 },
      })
      const watchedAmount = useWatch({ control: form.control, name: 'amount' })
      return (
        <Form {...form}>
          <form onSubmit={form.handleSubmit((v) => setSubmitted(v.amount))}>
            <NumberField control={form.control} name='amount' label='Amount' />
            <button
              type='button'
              onMouseDown={(e) => e.preventDefault()}
              onClick={() => form.reset({ amount: 42 })}
            >
              External Reset
            </button>
            <button type='submit'>Submit</button>
            <div data-testid='submitted'>
              {submitted === null ? '' : String(submitted)}
            </div>
            <div data-testid='watched'>{String(watchedAmount)}</div>
          </form>
        </Form>
      )
    }

    const screen = await render(<FocusedResetFixture />)
    const input = screen.getByLabelText('Amount')

    // 1. Focus and edit value, then trigger external form.reset while input stays focused
    await userEvent.click(input)
    await userEvent.clear(input)
    await userEvent.fill(input, '99')
    await expect.element(input).toHaveValue(99)

    await userEvent.click(
      screen.getByRole('button', { name: 'External Reset' })
    )
    expect(document.activeElement).toBe(input.element())
    await expect.element(input).toHaveValue(42)

    // Blurring afterwards must not overwrite the reset value with stale draft
    await userEvent.tab()
    await expect.element(input).toHaveValue(42)
    await expect.element(screen.getByTestId('watched')).toHaveTextContent('42')

    // 2. Clear input and press Enter without blurring -> commits & submits 0
    await userEvent.click(input)
    await userEvent.clear(input)
    await userEvent.keyboard('{Enter}')
    await expect.element(screen.getByTestId('submitted')).toHaveTextContent('0')
    await expect.element(input).toHaveValue(0)
  })
})
