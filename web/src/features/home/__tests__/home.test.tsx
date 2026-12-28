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
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import {
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
  RouterProvider,
} from '@tanstack/react-router'
import { cleanup, render, screen } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { ConsoleShell } from '@/components/console-shell'
import { ConsoleModeProvider } from '@/context/console-mode-provider'
import { ThemeProvider } from '@/context/theme-provider'
import { Home } from '@/features/home'
import { CONSOLE_MODE_STORAGE_KEY } from '@/lib/console-mode'

// The landing page reads the admin's custom home page setting; an empty
// answer means the built-in page renders.
vi.mock('@/features/home/api', () => ({
  getHomePageContent: async () => ({ success: true, data: homeContent }),
}))

let homeContent = ''
function renderHome(mode: 'classic' | 'relay') {
  if (mode === 'relay') {
    localStorage.setItem(CONSOLE_MODE_STORAGE_KEY, mode)
  }
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  const root = createRootRoute()
  const home = createRoute({
    getParentRoute: () => root,
    path: '/',
    component: Home,
  })
  const router = createRouter({
    routeTree: root.addChildren([home]),
    history: createMemoryHistory({ initialEntries: ['/'] }),
  })

  return render(
    <QueryClientProvider client={queryClient}>
      <ThemeProvider>
        <ConsoleModeProvider>
          <ConsoleShell>
            <RouterProvider router={router} />
          </ConsoleShell>
        </ConsoleModeProvider>
      </ThemeProvider>
    </QueryClientProvider>
  )
}

function restoreDocumentState() {
  document.documentElement.classList.remove('light', 'dark')
  delete document.documentElement.dataset.ui
  delete document.documentElement.dataset.theme
  delete document.body.dataset.ui
}

beforeEach(() => {
  homeContent = 'meowarch:legacy'
  localStorage.clear()
  restoreDocumentState()
})

afterEach(() => {
  cleanup()
  localStorage.clear()
  restoreDocumentState()
})

describe('home page consoles', () => {
  it('renders the original classic sections when selected', async () => {
    const view = renderHome('classic')

    // The classic hero keeps its terminal demo; the relay hero does not.
    expect(
      await screen.findByRole('heading', {
        name: /Unified API Gateway for/,
      })
    ).toBeVisible()
    expect(view.container.querySelector('[data-console]')).toHaveAttribute(
      'data-console',
      'classic'
    )
    expect(view.container.querySelector('rg-table')).toBeNull()
  })

  it('rearranges the landing page into relay-ui sections in relay mode', async () => {
    const view = renderHome('relay')

    expect(
      await screen.findByRole('heading', {
        name: /Unified API Gateway for/,
      })
    ).toBeVisible()

    // The relay layout leads with a billing/usage table built from the
    // vendored element, not with the classic animated sections.
    const table = view.container.querySelector('rg-table')
    expect(table).not.toBeNull()
    expect(table?.querySelector('table')).not.toBeNull()
    expect(table?.getAttribute('label')).toBe('Pricing')

    expect(document.documentElement.dataset.ui).toBe('relay')
    expect(document.body.dataset.ui).toBe('relay')
    expect(view.container.querySelector('[data-console]')).toHaveAttribute(
      'data-console',
      'relay'
    )
    // The classic hero's announcement pill and terminal demo are not part of
    // the relay page; only the copy is carried over.
    expect(
      screen.queryByText('AI Application Infrastructure Foundation')
    ).toBeNull()
    expect(screen.queryByText('Authorization: Bearer sk-••••')).toBeNull()
  })
})

it.each(['classic', 'relay'] as const)(
  'shows the v5 gateway and real friend link in %s mode',
  async (mode) => {
    homeContent = ''
    renderHome(mode)
    expect(
      await screen.findByRole('link', { name: /亿信互联/ })
    ).toHaveAttribute('href', 'https://www.qiezic.com/')
    expect(screen.getByText(`${window.location.origin}/v1`)).toBeVisible()
    expect(screen.queryByText(/MODEL_ID/)).toBeNull()
    const signup = screen.getAllByRole('link', { name: 'Get Started' })
    expect(signup).toHaveLength(2)
    for (const link of signup) {
      expect(link).toHaveAttribute('href', '/sign-up')
      expect(link).toHaveClass('mh5-primary')
    }
    const pricing = screen.getAllByRole('link', { name: 'Pricing' })
    expect(pricing).toHaveLength(2)
    for (const link of pricing) {
      expect(link).toHaveAttribute('href', '/pricing')
      expect(link).not.toHaveClass('mh5-primary')
    }
  }
)
it('uses configured headings and hides empty friend lists', async () => {
  homeContent = `meowarch:v5\n${JSON.stringify({
    title: 'My gateway',
    accent: 'API',
    intro: 'Welcome',
    clients: [],
    friends: [],
  })}`
  renderHome('classic')
  expect(
    await screen.findByRole('heading', { name: /My gateway/ })
  ).toBeVisible()
  expect(screen.queryByText('亿信互联')).toBeNull()
})
it('keeps custom URL homepages', async () => {
  homeContent = 'https://example.org/'
  renderHome('classic')
  expect(await screen.findByTitle('Custom Home Page')).toHaveAttribute(
    'src',
    homeContent
  )
})
