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
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import {
  createMemoryHistory,
  createRootRoute,
  createRouter,
  RouterProvider,
} from '@tanstack/react-router'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { useState } from 'react'
import { afterEach, expect, it, vi } from 'vitest'

import { api } from '@/lib/api'

import { SettingsPageProvider } from '../../components/settings-page-context'
import { LegalSection } from '../legal-section'

afterEach(() => {
  vi.restoreAllMocks()
})

function Fixture() {
  const [container, setContainer] = useState<HTMLDivElement | null>(null)
  return (
    <>
      <div ref={setContainer} />
      <SettingsPageProvider actionsContainer={container}>
        <LegalSection
          defaultValues={{
            legal: {
              agreement_template_enabled: false,
              privacy_policy_template_enabled: false,
              entity_name: '',
              contact_email: '',
              user_agreement: '',
              privacy_policy: '',
            },
          }}
        />
      </SettingsPageProvider>
    </>
  )
}

async function renderSection() {
  const actions = document.createElement('div')
  document.body.append(actions)
  const router = createRouter({
    routeTree: createRootRoute({ component: Fixture }),
    history: createMemoryHistory({ initialEntries: ['/'] }),
  })
  render(
    <QueryClientProvider
      client={
        new QueryClient({
          defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
        })
      }
    >
      <RouterProvider router={router} />
    </QueryClientProvider>
  )
  await screen.findByRole('textbox', { name: 'Legal entity' })
  return actions
}

it('saves the template switch, entity and contact without touching other options', async () => {
  const user = userEvent.setup()
  const put = vi
    .spyOn(api, 'put')
    .mockResolvedValue({ data: { success: true } })
  const actions = await renderSection()
  try {
    await user.click(screen.getByRole('switch', { name: 'Use user agreement template' }))
    await user.type(screen.getByRole('textbox', { name: 'Legal entity' }), 'MeowArch Inc.')
    await user.type(
      screen.getByRole('textbox', { name: 'Contact email' }),
      'legal@meowarch.example'
    )
    await user.click(screen.getByRole('button', { name: 'Save Changes' }))

    await waitFor(() => expect(put).toHaveBeenCalledTimes(3))
    expect(put).toHaveBeenCalledWith('/api/option/', {
      key: 'legal.agreement_template_enabled',
      value: true,
    })
    expect(put).toHaveBeenCalledWith('/api/option/', {
      key: 'legal.entity_name',
      value: 'MeowArch Inc.',
    })
    expect(put).toHaveBeenCalledWith('/api/option/', {
      key: 'legal.contact_email',
      value: 'legal@meowarch.example',
    })
  } finally {
    actions.remove()
  }
})

it('rejects a malformed contact email before saving', async () => {
  const user = userEvent.setup()
  const put = vi
    .spyOn(api, 'put')
    .mockResolvedValue({ data: { success: true } })
  const actions = await renderSection()
  try {
    await user.type(
      screen.getByRole('textbox', { name: 'Contact email' }),
      'not-an-email'
    )
    await user.click(screen.getByRole('button', { name: 'Save Changes' }))
    await waitFor(() =>
      expect(
        screen.getByText('Enter a valid email address')
      ).toBeInTheDocument()
    )
    expect(put).not.toHaveBeenCalled()
  } finally {
    actions.remove()
  }
})
