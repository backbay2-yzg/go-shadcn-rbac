import { describe, expect, it } from 'vitest'
import { render } from 'vitest-browser-react'
import { DataTable, type Column } from './data-table'

interface Row {
  id: string
  code: string
  name: string
}

const columns: Column<Row>[] = [
  { key: 'code', title: 'Code' },
  { key: 'name', title: 'Name' },
]

const rows: Row[] = [
  { id: '1', code: 'A01', name: 'Alpha' },
  { id: '2', code: 'B02', name: 'Beta' },
]

describe('DataTable', () => {
  it('renders rows and toggles density toolbar button', async () => {
    const screen = await render(
      <DataTable columns={columns} data={rows} rowKey={(r) => r.id} />
    )
    await expect.element(screen.getByText('Alpha')).toBeVisible()
    await expect.element(screen.getByText('Beta')).toBeVisible()

    const densityBtn = screen.getByRole('button', { name: /default|默认/i })
    await densityBtn.click()
    await expect
      .element(screen.getByRole('button', { name: /compact|紧凑/i }))
      .toBeVisible()
  })

  it('sets header checkbox to indeterminate when only a subset of rows is selected', async () => {
    const screen = await render(
      <DataTable
        columns={columns}
        data={rows}
        rowKey={(r) => r.id}
        selectedKeys={['1']}
        onSelectedKeysChange={() => {}}
      />
    )
    const selectAll = screen.getByRole('checkbox', { name: /select all|全选/i })
    await expect
      .element(selectAll)
      .toHaveAttribute('data-state', 'indeterminate')
  })
})
