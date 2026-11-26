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

import { act, render, screen, waitFor } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, test } from 'vitest'

import en from '@/i18n/locales/en.json'
import fr from '@/i18n/locales/fr.json'
import ja from '@/i18n/locales/ja.json'
import ru from '@/i18n/locales/ru.json'
import vi from '@/i18n/locales/vi.json'
import zhTW from '@/i18n/locales/zh-TW.json'
import zh from '@/i18n/locales/zh.json'
import { STATIC_I18N_KEYS } from '@/i18n/static-keys'

const { createInstance } = await import('i18next')
const { I18nextProvider } = await import('react-i18next')
const { QueryClient, QueryClientProvider } =
  await import('@tanstack/react-query')
const { api } = await import('@/lib/api')
const { OAuthConsent } = await import('../index')

// Map the backend's English scope title/description to distinct localized
// strings. If the consent screen renders these, it is keying t() off the
// server-supplied English copy (the project's localization convention) rather
// than printing the raw server string.
const i18n = createInstance()
await i18n.init({
  lng: 'en',
  resources: {
    en: {
      translation: {
        'Read your wallet': 'LOCALIZED_WALLET_TITLE',
        'View your wallet balance, top-up options and history, and available subscription plans':
          'LOCALIZED_WALLET_DESCRIPTION',
      },
    },
  },
})

const CONTEXT = {
  client: { name: 'Acme', description: '', logo: '', homepage: '' },
  scopes: [
    {
      name: 'openid',
      title: 'Sign you in',
      description: 'Verify your identity and sign you in',
      sensitive: false,
    },
    {
      name: 'profile',
      title: 'Basic profile',
      description: 'Your username and display name',
      sensitive: false,
    },
    {
      name: 'email',
      title: 'Email address',
      description: 'Your email address',
      sensitive: false,
    },
    {
      name: 'groups',
      title: 'Groups and role',
      description: 'Your account groups and role',
      sensitive: false,
    },
    {
      name: 'account.read',
      title: 'Read your account',
      description:
        'View your account summary, usage, subscription and check-in status, and your usage logs',
      sensitive: false,
    },
    {
      name: 'wallet.read',
      title: 'Read your wallet',
      description:
        'View your wallet balance, top-up options and history, and available subscription plans',
      sensitive: false,
    },
    {
      name: 'wallet.write',
      title: 'Write to your wallet',
      description:
        'Create top-up orders, redeem wallet codes, check in, and purchase subscriptions through supported payment providers',
      sensitive: true,
    },
    {
      name: 'assets.manage',
      title: 'Manage your account assets',
      description:
        'Transfer affiliate balance, purchase subscriptions with your wallet, change billing preferences, and use subscription reset cards',
      sensitive: true,
    },
    {
      name: 'apikeys.manage',
      title: 'Manage your API keys',
      description: 'Create, view, update and delete API keys on your account',
      sensitive: true,
    },
    {
      name: 'models.read',
      title: 'View available models',
      description: 'List the groups, models and pricing available to you',
      sensitive: false,
    },
    {
      name: 'models.invoke',
      title: 'Call models on your behalf',
      description: 'Send requests to the model API and spend your quota',
      sensitive: false,
    },
  ],
  // Keep the prompt interactive; already_authorized would auto-approve and
  // redirect before we could assert on the rendered scopes.
  already_authorized: false,
}

type ApiMethod = (url: string, config?: unknown) => Promise<{ data: unknown }>
type MockableApi = { get: ApiMethod }
const apiClient = api as unknown as MockableApi
const originalGet = apiClient.get
let activeClient: InstanceType<typeof QueryClient> | null = null

function installContextFixture() {
  // The consent query has no staleTime, so react-query refetches on mount and
  // the mocked transport must answer rather than rely solely on seeded data.
  apiClient.get = async (url) => {
    if (url === '/api/oauth-server/authorize/context') {
      return { data: { success: true, data: CONTEXT } }
    }
    throw new Error(`Unexpected GET ${url}`)
  }
}

function renderConsent() {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  activeClient = queryClient
  render(
    <QueryClientProvider client={queryClient}>
      <I18nextProvider i18n={i18n}>
        <OAuthConsent request='req-token' />
      </I18nextProvider>
    </QueryClientProvider>
  )
}

const originalGetAnimations = Object.getOwnPropertyDescriptor(
  Element.prototype,
  'getAnimations'
)

beforeEach(() => {
  Object.defineProperty(Element.prototype, 'getAnimations', {
    configurable: true,
    value: () => [],
  })
})

afterEach(() => {
  if (originalGetAnimations) {
    Object.defineProperty(
      Element.prototype,
      'getAnimations',
      originalGetAnimations
    )
  } else {
    Reflect.deleteProperty(Element.prototype, 'getAnimations')
  }
  apiClient.get = originalGet
  if (activeClient) {
    activeClient.clear()
    activeClient = null
  }
  localStorage.clear()
})

describe('OAuth consent — scope rendering', () => {
  test('localizes scope copy by keying t() off the backend English strings', async () => {
    installContextFixture()
    renderConsent()
    expect(await screen.findByText('LOCALIZED_WALLET_TITLE')).toBeTruthy()
    expect(screen.getByText('LOCALIZED_WALLET_DESCRIPTION')).toBeTruthy()
    // The sensitive scope has no resource entry, so t() falls back to the
    // backend title verbatim — localization degrades gracefully.
    expect(screen.getByText('Write to your wallet')).toBeTruthy()
  })

  test('lets the whole consent card scroll without clipping content in a short layout', async () => {
    installContextFixture()
    renderConsent()

    const authorize = await screen.findByRole('button', { name: 'Authorize' })
    const card = authorize.closest('[data-slot="card"]')
    const shell = card?.parentElement
    expect(shell).toHaveClass('min-h-0', 'flex-1', 'overflow-y-auto')
    expect(card).toHaveClass('my-auto', 'shrink-0')
    expect(shell).not.toHaveClass('min-h-full', 'items-center')
    expect(card?.contains(screen.getByRole('heading', { level: 1 }))).toBe(true)
    expect(card?.contains(screen.getByRole('button', { name: 'Cancel' }))).toBe(
      true
    )
  })

  test('keeps a long permission list scrollable only on mobile and actions outside it', async () => {
    installContextFixture()
    renderConsent()

    const permissions = await screen.findByRole('region', {
      name: 'Requested permissions',
    })
    const viewport = permissions.querySelector(
      '[data-slot="scroll-area-viewport"]'
    )
    expect(permissions.classList.contains('max-sm:max-h-[40dvh]')).toBe(true)
    expect(
      permissions.classList.contains(
        'max-sm:[&_[data-slot=scroll-area-viewport]]:max-h-[40dvh]'
      )
    ).toBe(true)
    expect(
      permissions.classList.contains(
        'sm:[&_[data-slot=scroll-area-viewport]]:!overflow-visible'
      )
    ).toBe(true)
    expect(viewport?.contains(screen.getByRole('list'))).toBe(true)
    expect(
      permissions.contains(screen.getByRole('button', { name: 'Authorize' }))
    ).toBe(false)
    expect(
      permissions.contains(screen.getByRole('button', { name: 'Cancel' }))
    ).toBe(false)
  })

  test('localizes every catalog title and description in all seven languages', async () => {
    const resources = { en, zh, 'zh-TW': zhTW, fr, ru, ja, vi }
    const translated = createInstance()
    await translated.init({
      lng: 'en',
      fallbackLng: false,
      resources,
    })
    installContextFixture()
    const queryClient = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    })
    activeClient = queryClient
    render(
      <QueryClientProvider client={queryClient}>
        <I18nextProvider i18n={translated}>
          <OAuthConsent request='req-token' />
        </I18nextProvider>
      </QueryClientProvider>
    )
    await screen.findByRole('button', { name: 'Authorize' })

    for (const [language, resource] of Object.entries(resources)) {
      await act(async () => {
        await translated.changeLanguage(language)
      })
      const translations = resource.translation as Record<string, string>
      for (const scope of CONTEXT.scopes) {
        for (const key of [scope.title, scope.description]) {
          expect(translations[key], `${language}: ${key}`).toBeTruthy()
          expect(STATIC_I18N_KEYS).toContain(key)
          expect(screen.getByText(translations[key])).toBeVisible()
        }
      }
    }
  })

  test('does not describe requested scopes as already granted before authorization', async () => {
    installContextFixture()
    renderConsent()
    await screen.findByRole('button', { name: 'Authorize' })
    expect(
      screen.getByText('This will allow the application to:')
    ).toBeVisible()
    expect(screen.queryByText('Authorized')).not.toBeInTheDocument()
    expect(screen.getAllByRole('listitem')).toHaveLength(11)
  })

  test('warns when a requested scope is sensitive', async () => {
    installContextFixture()
    renderConsent()
    await screen.findByText('LOCALIZED_WALLET_TITLE')
    await waitFor(() =>
      expect(
        screen.queryByText(
          'This application is requesting sensitive permissions. Only continue if you trust it.'
        )
      ).not.toBeNull()
    )
  })
})
