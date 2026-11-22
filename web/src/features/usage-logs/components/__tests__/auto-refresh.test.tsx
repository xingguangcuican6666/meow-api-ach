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
  createRoute,
  createRouter,
  RouterProvider,
} from '@tanstack/react-router'
import { act, cleanup, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, expect, it, vi } from 'vitest'

import { api } from '@/lib/api'

import { CommonLogsHeaderActions } from '../common-logs-header-actions'
import { UsageLogsProvider } from '../usage-logs-provider'
import { UsageLogsTable } from '../usage-logs-table'

function LogsFixture() {
  return (
    <UsageLogsProvider>
      <CommonLogsHeaderActions />
      <UsageLogsTable logCategory='common' />
    </UsageLogsProvider>
  )
}

async function renderLogs() {
  vi.spyOn(api, 'get').mockImplementation(async (url) => {
    if (url.startsWith('/api/log/self/stat')) {
      return { data: { success: true, data: { quota: 0, rpm: 0, tpm: 0 } } }
    }
    if (url.startsWith('/api/log/self?')) {
      return { data: { success: true, data: { items: [], total: 0 } } }
    }
    if (url === '/api/user/self/groups') {
      return { data: { success: true, data: {} } }
    }
    if (url === '/api/user/self/subscription/full') {
      return { data: { success: true, data: { subscriptions: [] } } }
    }
    throw new Error(`Unexpected request: ${url}`)
  })
  const root = createRootRoute()
  const auth = createRoute({ getParentRoute: () => root, id: '_authenticated' })
  const logs = createRoute({
    getParentRoute: () => auth,
    path: '/usage-logs/$section',
    component: LogsFixture,
    validateSearch: (search: Record<string, unknown>) => search,
  })
  const router = createRouter({
    routeTree: root.addChildren([auth.addChildren([logs])]),
    history: createMemoryHistory({ initialEntries: ['/usage-logs/common'] }),
  })
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  render(
    <QueryClientProvider client={client}>
      <RouterProvider router={router} />
    </QueryClientProvider>
  )
  await screen.findByRole('switch', { name: 'Auto refresh' })
}

function logListRequests() {
  return vi
    .mocked(api.get)
    .mock.calls.filter(([url]) => String(url).startsWith('/api/log/self?'))
    .length
}

afterEach(() => {
  cleanup()
  vi.useRealTimers()
  vi.restoreAllMocks()
})

it('does not re-request logs while auto refresh is off', async () => {
  vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] })
  await renderLogs()
  expect(logListRequests()).toBe(1)
  await act(async () => {
    await vi.advanceTimersByTimeAsync(30_000)
  })
  expect(logListRequests()).toBe(1)
})

it('polls logs on the default interval while auto refresh is on and stops once it is turned off', async () => {
  vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] })
  const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime })
  await renderLogs()
  expect(screen.getByRole('switch', { name: 'Auto refresh' })).toHaveAttribute(
    'data-unchecked'
  )
  expect(logListRequests()).toBe(1)

  await user.click(screen.getByRole('switch', { name: 'Auto refresh' }))
  expect(screen.getByRole('switch', { name: 'Auto refresh' })).toHaveAttribute(
    'data-checked'
  )
  await act(async () => {
    await vi.advanceTimersByTimeAsync(10_000)
  })
  expect(logListRequests()).toBe(2)

  await user.click(screen.getByRole('switch', { name: 'Auto refresh' }))
  expect(logListRequests()).toBe(2)
  await act(async () => {
    await vi.advanceTimersByTimeAsync(30_000)
  })
  expect(logListRequests()).toBe(2)
})

it('polls at the interval entered by the user and clamps it to the supported bounds on blur', async () => {
  vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] })
  const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime })
  await renderLogs()
  await user.click(screen.getByRole('switch', { name: 'Auto refresh' }))
  const interval = screen.getByRole('spinbutton', {
    name: 'Auto refresh interval',
  })
  expect(interval).toHaveValue(10)

  await user.clear(interval)
  await user.type(interval, '30')
  await act(async () => {
    await vi.advanceTimersByTimeAsync(10_000)
  })
  expect(logListRequests()).toBe(1)
  await act(async () => {
    await vi.advanceTimersByTimeAsync(20_000)
  })
  expect(logListRequests()).toBe(2)

  await user.clear(interval)
  await user.type(interval, '1')
  await user.tab()
  expect(interval).toHaveValue(5)
  await user.clear(interval)
  await user.type(interval, '99999')
  await user.tab()
  expect(interval).toHaveValue(3600)
})
