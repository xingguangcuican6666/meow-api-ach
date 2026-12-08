/*
Copyright (C) 2023-2026 xingguangcuican6666

This file is part of new-api, which is licensed under the GNU Affero General
Public License v3.0. Original project: https://github.com/QuantumNous/new-api

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.
*/
import { cleanup, fireEvent, render, waitFor } from '@testing-library/react'
import { afterEach, beforeAll, describe, expect, it } from 'vitest'

import {
  RelayChannel,
  RelayCode,
  RelayKey,
  RelayModel,
  RelayQuota,
} from '@/components/relay-ui/elements'
import { RelayUiTable } from '@/components/relay-ui/table'

async function runtimeReady() {
  // The wrappers load the vendor script lazily in an effect; import it here so
  // the custom elements are registered before the first render.
  await import('@/components/relay-ui/vendor/relay.js')
  await waitFor(() => {
    expect(window.customElements.get('rg-model')).toBeDefined()
  })
}

const TABLE_MARKUP = `
  <rg-table searchable label="Plans" page-size="1">
    <table aria-label="Plans"><thead><tr><th scope="col">Name</th></tr></thead>
    <tbody>
      <tr data-id="a"><td>Alpha</td></tr>
      <tr data-id="b"><td>Beta</td></tr>
    </tbody></table>
  </rg-table>
`

beforeAll(runtimeReady)
afterEach(cleanup)

describe('relay-ui element wrappers', () => {
  it('creates the vendored model element after the runtime loads', async () => {
    const { container } = render(
      <RelayModel model='gpt-4o' provider='OpenAI' />
    )

    await waitFor(() => {
      const node = container.querySelector('rg-model')
      expect(node).not.toBeNull()
      expect(node).toHaveAttribute('model', 'gpt-4o')
      expect(node).toHaveAttribute('provider', 'OpenAI')
      expect(node?.shadowRoot ?? node?.textContent).toBeTruthy()
    })
  })

  it('never puts a full key in a masked key element', () => {
    const { container } = render(<RelayKey suffix='abcd' />)
    const node = container.querySelector('rg-key')

    expect(node).not.toBeNull()
    expect(node).toHaveAttribute('suffix', 'abcd')
    expect(node).not.toHaveAttribute('value')
  })

  it('omits a limit when quota has no upper bound', () => {
    const { container } = render(<RelayQuota used={10} label='Used' />)
    const node = container.querySelector('rg-quota')

    expect(node).toHaveAttribute('used', '10')
    expect(node).not.toHaveAttribute('limit')
    expect(node).toHaveAttribute('label', 'Used')
  })

  it('drops latency for channels that were never tested', () => {
    const { container } = render(
      <RelayChannel name='primary' status='unknown' latency={undefined} />
    )
    const node = container.querySelector('rg-channel')

    expect(node).toHaveAttribute('name', 'primary')
    expect(node).toHaveAttribute('status', 'unknown')
    expect(node).not.toHaveAttribute('latency')
  })

  it('assigns code through the element value property', async () => {
    const { container } = render(
      <RelayCode language='cURL' code='curl https://example.com' />
    )

    await waitFor(() => {
      const node = container.querySelector('rg-code') as
        | (HTMLElement & { value?: string })
        | null
      expect(node).not.toBeNull()
      expect(node?.getAttribute('language')).toBe('cURL')
      expect(node?.value).toBe('curl https://example.com')
    })
  })

  it('renders table chrome with host-translated labels and locale', async () => {
    window.RelayUI?.configure({
      labels: {
        perPage: '每页',
        previousPage: '上一页',
        nextPage: '下一页',
        pageRange: '{from}–{to} / 共 {total} 条',
        searchRecords: '搜索记录',
      },
      locale: 'zh-CN',
    })
    const host = document.createElement('div')
    host.innerHTML = TABLE_MARKUP
    const { container } = render(
      <div ref={(node) => node?.append(...host.childNodes)} />
    )
    const table = container.querySelector('rg-table') as HTMLElement & {
      refresh: () => void
      selectedIds: string[]
    }
    table.refresh()

    await waitFor(() => {
      expect(container.querySelector('.rg-pager-range')).toHaveTextContent(
        '1–1 / 共 2 条'
      )
    })
    expect(container.querySelector('input[type="search"]')).toHaveAttribute(
      'placeholder',
      '搜索记录'
    )
    expect(container.querySelector('.rg-pager-size')).toHaveTextContent('每页')
    expect(container.querySelector('rg-pagination')).toHaveAttribute(
      'label',
      'Plans pagination'
    )

    const next = container.querySelector(
      '.rg-pager-controls .rg-button:last-child'
    )
    if (!(next instanceof HTMLElement)) throw new Error('next page missing')
    fireEvent.click(next)
    await waitFor(() => {
      expect(container.querySelector('.rg-pager-range')).toHaveTextContent(
        '2–2 / 共 2 条'
      )
    })
    const rows = [...table.querySelectorAll<HTMLElement>('tbody tr[data-id]')]
    expect(rows.find((row) => row.dataset.id === 'b')).not.toHaveAttribute(
      'hidden'
    )
    expect(rows.find((row) => row.dataset.id === 'a')).toHaveAttribute('hidden')
  })

  it('hosts native table markup in the vendored table element', async () => {
    const { container } = render(
      <RelayUiTable label='Plans' pageSize={5} searchable>
        <table aria-label='Plans'>
          <thead>
            <tr>
              <th scope='col' data-sort='text'>
                Name
              </th>
              <th scope='col' data-sort='number'>
                Price
              </th>
            </tr>
          </thead>
          <tbody>
            <tr data-id='pro'>
              <td>Pro</td>
              <td data-value='30'>$30.00</td>
            </tr>
            <tr data-id='basic'>
              <td>Basic</td>
              <td data-value='10'>$10.00</td>
            </tr>
          </tbody>
        </table>
      </RelayUiTable>
    )

    await waitFor(() => {
      const host = container.querySelector('rg-table')
      // The vendored component moves the table into its own scroll region.
      expect(host?.querySelector('.rg-table-scroll table')).not.toBeNull()
    })

    const host = container.querySelector('rg-table') as HTMLElement
    expect(host.querySelector('table')).toHaveAttribute('aria-label', 'Plans')
    expect(host.getAttribute('page-size')).toBe('5')
    expect(host.hasAttribute('searchable')).toBe(true)
    expect(host.querySelector('input[type="search"]')).not.toBeNull()
  })

  it('redraws the table chrome when the host changes the language', async () => {
    const host = document.createElement('div')
    host.innerHTML = TABLE_MARKUP
    const { container } = render(
      <div ref={(node) => node?.append(...host.childNodes)} />
    )
    const table = container.querySelector('rg-table') as HTMLElement & {
      refresh: () => void
    }
    table.refresh()

    await waitFor(() => {
      expect(container.querySelector('input[type="search"]')).not.toBeNull()
    })

    window.RelayUI?.configure({
      labels: {
        perPage: '每页',
        previousPage: '上一页',
        nextPage: '下一页',
        pageRange: '{from}–{to} / 共 {total} 条',
        searchRecords: '搜索记录',
      },
      locale: 'zh-CN',
    })

    // The pager and the search box are built once, so a later configure()
    // has to push the new strings into the already rendered chrome.
    await waitFor(() => {
      expect(container.querySelector('input[type="search"]')).toHaveAttribute(
        'placeholder',
        '搜索记录'
      )
      expect(container.querySelector('.rg-pager-size')).toHaveTextContent(
        '每页'
      )
      expect(
        container.querySelector('.rg-pager-controls .rg-button')
      ).toHaveTextContent('上一页')
      expect(container.querySelector('.rg-pager-range')).toHaveTextContent(
        '1–1 / 共 2 条'
      )
    })
  })
})
