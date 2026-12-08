/*
Copyright (C) 2023-2026 QuantumNous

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

For commercial licensing, please contact support@quantumnous.com
*/
import { cleanup, render, waitFor } from '@testing-library/react'
import { afterEach, beforeAll, describe, expect, it } from 'vitest'

import {
  RelayChannel,
  RelayCode,
  RelayKey,
  RelayModel,
  RelayQuota,
} from '@/components/relay-ui/elements'

async function runtimeReady() {
  // The wrappers load the vendor script lazily in an effect; import it here so
  // the custom elements are registered before the first render.
  await import('@/components/relay-ui/vendor/relay.js')
  await waitFor(() => {
    expect(window.customElements.get('rg-model')).toBeDefined()
  })
}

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
})
