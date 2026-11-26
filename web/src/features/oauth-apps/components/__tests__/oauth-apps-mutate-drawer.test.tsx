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

import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, test } from 'vitest'

import type { OAuthClient } from '../../types'

const { createInstance } = await import('i18next')
const { I18nextProvider, initReactI18next } = await import('react-i18next')
const { QueryClient, QueryClientProvider } =
  await import('@tanstack/react-query')
const { api } = await import('@/lib/api')
const { useAuthStore } = await import('@/stores/auth-store')
const { ROLE } = await import('@/lib/roles')
const { OAuthAppsProvider } = await import('../oauth-apps-provider')
const { OAuthAppsMutateDrawer } = await import('../oauth-apps-mutate-drawer')

// Empty resources: t() echoes its key, so we assert against the literal English
// labels the component passes to t().
const i18n = createInstance()
await i18n.use(initReactI18next).init({
  lng: 'en',
  resources: { en: { translation: {} } },
})

const SCOPES = [
  {
    name: 'openid',
    title: 'Sign you in',
    description: 'Verify your identity and sign you in',
    oidc: true,
    sensitive: false,
  },
  {
    name: 'profile',
    title: 'Basic profile',
    description: 'Your username and display name',
    oidc: true,
    sensitive: false,
  },
  {
    name: 'email',
    title: 'Email address',
    description: 'Your email address',
    oidc: true,
    sensitive: false,
  },
  {
    name: 'groups',
    title: 'Groups and role',
    description: 'Your account groups and role',
    oidc: false,
    sensitive: false,
  },
  {
    name: 'account.read',
    title: 'Read your account',
    description:
      'View your account summary, usage, subscription and check-in status, and your usage logs',
    oidc: false,
    sensitive: false,
  },
  {
    name: 'wallet.read',
    title: 'Read your wallet',
    description:
      'View your wallet balance, top-up options and history, and available subscription plans',
    oidc: false,
    sensitive: false,
  },
  {
    name: 'wallet.write',
    title: 'Write to your wallet',
    description:
      'Create top-up orders, redeem wallet codes, check in, and purchase subscriptions through supported payment providers',
    oidc: false,
    sensitive: true,
  },
  {
    name: 'assets.manage',
    title: 'Manage your account assets',
    description:
      'Transfer affiliate balance, purchase subscriptions with your wallet, change billing preferences, and use subscription reset cards',
    oidc: false,
    sensitive: true,
  },
  {
    name: 'apikeys.manage',
    title: 'Manage your API keys',
    description: 'Create, view, update and delete API keys on your account',
    oidc: false,
    sensitive: true,
  },
  {
    name: 'models.read',
    title: 'View available models',
    description: 'List the groups, models and pricing available to you',
    oidc: false,
    sensitive: false,
  },
  {
    name: 'models.invoke',
    title: 'Call models on your behalf',
    description: 'Send requests to the model API and spend your quota',
    oidc: false,
    sensitive: false,
  },
]

type ApiMethod = (url: string, config?: unknown) => Promise<{ data: unknown }>
type MockableApi = { get: ApiMethod; put: ApiMethod }
const apiClient = api as unknown as MockableApi
const originalGet = apiClient.get
const originalPut = apiClient.put
let activeClient: InstanceType<typeof QueryClient> | null = null

function installScopeFixture() {
  apiClient.get = async (url) => {
    if (url === '/api/oauth-server/scopes') {
      return { data: { success: true, data: SCOPES } }
    }
    throw new Error(`Unexpected GET ${url}`)
  }
}

function renderDrawerAs(role: number, currentRow?: OAuthClient) {
  useAuthStore.getState().auth.setUser({ id: 1, username: 'tester', role })
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  queryClient.setQueryData(
    ['oauth-server', 'scopes'],
    { success: true, data: SCOPES },
    { updatedAt: Date.now() + 60_000 }
  )
  activeClient = queryClient
  render(
    <QueryClientProvider client={queryClient}>
      <I18nextProvider i18n={i18n}>
        <OAuthAppsProvider>
          <OAuthAppsMutateDrawer
            open
            onOpenChange={() => undefined}
            currentRow={currentRow}
          />
        </OAuthAppsProvider>
      </I18nextProvider>
    </QueryClientProvider>
  )
}

afterEach(() => {
  apiClient.get = originalGet
  apiClient.put = originalPut
  useAuthStore.getState().auth.reset()
  if (activeClient) {
    activeClient.clear()
    activeClient = null
  }
  localStorage.clear()
})

describe('OAuth apps scope selection', () => {
  test('an existing client can select new scopes and save only the selected scope identifiers', async () => {
    const user = userEvent.setup()
    installScopeFixture()
    let saved: unknown
    apiClient.put = async (_url, payload) => {
      saved = payload
      return { data: { success: true } }
    }
    renderDrawerAs(ROLE.ADMIN, {
      id: 1,
      client_id: 'cli_test',
      name: 'Acme',
      description: '',
      logo: '',
      homepage: '',
      redirect_uris: ['https://app.example.com/callback'],
      scopes: ['openid'],
      is_public: false,
      trusted: true,
      status: 1,
      owner_user_id: 1,
      created_at: 1,
      updated_at: 1,
    })
    await screen.findByText('Update application')
    const selector = screen.getByRole('combobox', {
      name: 'Select the scopes this application may request',
    })
    await user.click(selector)
    expect(screen.getAllByRole('option')).toHaveLength(11)
    expect(
      screen.queryByRole('option', { name: 'Top up your wallet' })
    ).toBeNull()
    for (const title of [
      'Read your account',
      'Write to your wallet',
      'Manage your account assets',
    ]) {
      const option = screen.getByRole('option', { name: title })
      await user.click(option)
      expect(screen.getByRole('option', { name: title })).toHaveAttribute(
        'aria-selected',
        'true'
      )
    }
    expect(
      screen.getByRole('option', { name: 'Write to your wallet' })
    ).toHaveAttribute(
      'aria-description',
      expect.stringContaining('Requires a Trusted application')
    )
    await user.keyboard('{Escape}')
    expect(screen.getByText('Write to your wallet')).toBeVisible()
    expect(screen.getByText('Manage your account assets')).toBeVisible()
    await user.click(screen.getByRole('button', { name: 'Save changes' }))
    await waitFor(() =>
      expect(saved).toMatchObject({
        scopes: ['openid', 'account.read', 'wallet.write', 'assets.manage'],
        trusted: true,
      })
    )
    expect(useAuthStore.getState().auth.user?.role).toBe(ROLE.ADMIN)
  })
})

describe('OAuth apps mutate drawer — admin-only Trusted toggle', () => {
  test('an administrator sees the Trusted application toggle', async () => {
    installScopeFixture()
    renderDrawerAs(ROLE.ADMIN)
    expect(await screen.findByText('Trusted application')).toBeTruthy()
  })

  test('a common user never sees the Trusted application toggle', async () => {
    installScopeFixture()
    renderDrawerAs(ROLE.USER)
    // Wait for the drawer to mount, then assert the admin-only field is absent.
    await screen.findByText('Register application')
    expect(screen.queryByText('Trusted application')).toBeNull()
  })
})
