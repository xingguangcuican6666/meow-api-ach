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
import { createInstance, type i18n } from 'i18next'
import { useState } from 'react'
import { I18nextProvider } from 'react-i18next'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import { api } from '@/lib/api'

import { SettingsPageProvider } from '../../components/settings-page-context'
import {
  OAuthServerSection,
  type OAuthServerSettings,
} from '../oauth-server-section'

const defaults: OAuthServerSettings = {
  'oauth_server.enabled': false,
  'oauth_server.issuer': '',
  'oauth_server.access_token_ttl': 86400,
  'oauth_server.refresh_token_ttl': 2592000,
  'oauth_server.authorization_code_ttl': 600,
  'oauth_server.allow_user_registration': false,
}

let testI18n: i18n

function Fixture(props: {
  values?: Partial<OAuthServerSettings>
  signingKeyId?: string
}) {
  const [container, setContainer] = useState<HTMLDivElement | null>(null)
  const [client] = useState(
    () => new QueryClient({ defaultOptions: { mutations: { retry: false } } })
  )

  return (
    <I18nextProvider i18n={testI18n}>
      <QueryClientProvider client={client}>
        <div ref={setContainer} />
        <SettingsPageProvider actionsContainer={container}>
          <OAuthServerSection
            defaultValues={{ ...defaults, ...props.values }}
            signingKeyId={props.signingKeyId ?? ''}
          />
        </SettingsPageProvider>
      </QueryClientProvider>
    </I18nextProvider>
  )
}

async function renderSettings(props?: Parameters<typeof Fixture>[0]) {
  const route = createRootRoute({
    component: () => <Fixture {...props} />,
  })
  const router = createRouter({
    routeTree: route,
    history: createMemoryHistory({ initialEntries: ['/'] }),
  })
  await router.load()
  render(<RouterProvider router={router} />)
}

beforeEach(async () => {
  testI18n = createInstance()
  await testI18n.init({
    lng: 'en',
    fallbackLng: 'en',
    resources: { en: { translation: {} } },
    interpolation: { escapeValue: false },
  })
  vi.spyOn(api, 'put').mockResolvedValue({ data: { success: true } })
})

describe('OAuth server settings', () => {
  it('renders stored defaults, including the read-only signing key ID', async () => {
    await renderSettings({
      values: {
        'oauth_server.enabled': true,
        'oauth_server.issuer': 'https://id.example.com',
        'oauth_server.access_token_ttl': 3600,
      },
      signingKeyId: 'key-42',
    })

    expect(
      screen.getByRole('switch', { name: 'Enable OAuth Server' })
    ).toBeChecked()
    expect(screen.getByRole('textbox', { name: 'Issuer' })).toHaveValue(
      'https://id.example.com'
    )
    expect(
      screen.getByRole('spinbutton', {
        name: 'Access token lifetime (seconds)',
      })
    ).toHaveValue(3600)
    expect(
      screen.getByRole('spinbutton', {
        name: 'Authorization code lifetime (seconds)',
      })
    ).toHaveValue(600)
    const signingKeyId = screen.getByRole('textbox', { name: 'Signing key ID' })
    expect(signingKeyId).toHaveValue('key-42')
    expect(signingKeyId).toHaveAttribute('readonly')
  })

  it('saves only the changed keys, using the dotted option names', async () => {
    const user = userEvent.setup()
    await renderSettings()

    await user.click(
      screen.getByRole('switch', {
        name: 'Allow users to register applications',
      })
    )
    await user.click(
      screen.getByRole('button', { name: 'Save OAuth server settings' })
    )

    await waitFor(() =>
      expect(api.put).toHaveBeenCalledWith('/api/option/', {
        key: 'oauth_server.allow_user_registration',
        value: true,
      })
    )
    expect(api.put).toHaveBeenCalledTimes(1)
  })

  it('saves numeric TTL changes as numbers', async () => {
    const user = userEvent.setup()
    await renderSettings()

    const ttl = screen.getByRole('spinbutton', {
      name: 'Refresh token lifetime (seconds)',
    })
    await user.clear(ttl)
    await user.type(ttl, '120')
    await user.click(
      screen.getByRole('button', { name: 'Save OAuth server settings' })
    )

    await waitFor(() =>
      expect(api.put).toHaveBeenCalledWith('/api/option/', {
        key: 'oauth_server.refresh_token_ttl',
        value: 120,
      })
    )
    expect(api.put).toHaveBeenCalledTimes(1)
  })

  it('never renders or submits the private signing key', async () => {
    const user = userEvent.setup()
    await renderSettings({ signingKeyId: 'key-42' })

    await user.click(
      screen.getByRole('switch', { name: 'Enable OAuth Server' })
    )
    await user.click(
      screen.getByRole('button', { name: 'Save OAuth server settings' })
    )
    await waitFor(() => expect(api.put).toHaveBeenCalledTimes(1))

    expect(
      vi
        .mocked(api.put)
        .mock.calls.some(([, body]) =>
          String((body as { key?: string }).key ?? '').endsWith('signing_key')
        )
    ).toBe(false)
    expect(document.body.textContent).not.toContain('signing_key')
  })
})
