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
  createRouter,
  createRootRoute,
  createMemoryHistory,
  RouterContextProvider,
} from '@tanstack/react-router'
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import i18next from 'i18next'
import { useState } from 'react'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'

import { api } from '@/lib/api'

import { SettingsPageProvider } from '../../components/settings-page-context'
import { RoutingPolicySection } from '../routing-section'

const options = {
  'routing_setting.retry_times': '2',
  'channel_affinity_setting.enabled': 'false',
  'channel_affinity_setting.session_mode': '',
  'channel_affinity_setting.switch_on_success': 'true',
  'channel_affinity_setting.keep_on_channel_disabled': 'false',
  'channel_affinity_setting.max_entries': '100000',
  'channel_affinity_setting.default_ttl_seconds': '3600',
  'channel_affinity_setting.rules': '[]',
  AutomaticRetryStatusCodes: '429,500-503',
  'model_operator_setting.enabled': 'false',
  'model_operator_setting.model_channel_map': '{}',
  'multimodal_routing_setting.enabled': 'true',
  'multimodal_routing_setting.model_channel_map': '{}',
  'routing_setting.last_resort_mode': 'serve',
  'routing_setting.cooldown_enabled': 'true',
  'routing_setting.cooldown_failure_threshold': '5',
  'routing_setting.cooldown_base_seconds': '30',
  'routing_setting.cooldown_max_seconds': '1800',
  'routing_setting.slow_first_byte_seconds': '90',
  'routing_setting.model_missing_cooldown_seconds': '3600',
  'routing_setting.latency_weighting_enabled': 'true',
  'routing_setting.breaker_enabled': 'true',
  'routing_setting.breaker_failure_threshold': '5',
  'routing_setting.breaker_window_seconds': '300',
}
const multimodalChannels = [
  { id: 1, type: 1, name: 'Primary multimodal', status: 1 },
  { id: 2, type: 1, name: 'Backup multimodal', status: 1 },
  { id: 3, type: 1, name: 'Retired multimodal', status: 2 },
]
const multimodalModels = ['gpt-4o', 'gpt-4o-mini']
let currentOptions: Record<string, string>
let client: QueryClient

beforeEach(() => {
  client = new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  })
  currentOptions = { ...options }
  vi.spyOn(api, 'get').mockImplementation(async (url, config) => {
    const params = (config as { params?: { p?: number } } | undefined)?.params
    if (url === '/api/channel/models_enabled') {
      return { data: { success: true, data: [...multimodalModels] } }
    }
    if (url === '/api/channel') {
      return {
        data: {
          success: true,
          data: {
            items: params?.p === 1 ? multimodalChannels : [],
            total: multimodalChannels.length,
            page: params?.p ?? 1,
            page_size: 100,
          },
        },
      }
    }
    return {
      data: {
        success: true,
        data:
          url === '/api/option/request_policy'
            ? { options: currentOptions }
            : {
                enabled: false,
                total: 0,
                unknown: 0,
                by_rule_name: {},
                cache_capacity: 100000,
                cache_algo: 'lru',
              },
      },
    }
  })
  vi.spyOn(api, 'patch').mockImplementation(async (_url, request) => {
    currentOptions = {
      ...currentOptions,
      ...(request as { options: Record<string, string> }).options,
    }
    return { data: { success: true, data: { options: currentOptions } } }
  })
})

afterEach(async () => {
  cleanup()
  client.clear()
  vi.restoreAllMocks()
  await i18next.changeLanguage('en')
})

function Workspace() {
  const [container, setContainer] = useState<HTMLDivElement | null>(null)
  return (
    <>
      <div ref={setContainer} />
      <SettingsPageProvider actionsContainer={container}>
        <RoutingPolicySection />
      </SettingsPageProvider>
    </>
  )
}

function show() {
  const router = createRouter({
    routeTree: createRootRoute(),
    history: createMemoryHistory({ initialEntries: ['/'] }),
  })
  render(
    <QueryClientProvider client={client}>
      <RouterContextProvider router={router}>
        <Workspace />
      </RouterContextProvider>
    </QueryClientProvider>
  )
}

function section() {
  return screen.getByRole('region', { name: 'Multimodal routing mappings' })
}

async function findSection() {
  return screen.findByRole('region', { name: 'Multimodal routing mappings' })
}

function modelInputs() {
  return within(section()).getAllByRole('combobox', { name: 'Model' })
}

function channelInputs() {
  return within(section()).getAllByRole('combobox', {
    name: 'Preferred channel',
  })
}

async function pickPreferredChannel(index: number, channel: RegExp) {
  await userEvent.click(channelInputs()[index])
  await userEvent.click(await screen.findByRole('option', { name: channel }))
}

it('starts with no preference and an enabled switch', async () => {
  show()
  const region = await findSection()
  expect(
    screen.getByRole('switch', { name: 'Enable multimodal preferred routing' })
  ).toBeChecked()
  expect(
    within(region).getByText('No multimodal models configured yet')
  ).toBeVisible()
  expect(
    within(region).getByText(
      'Add a model and the channels that handle its multimodal requests.'
    )
  ).toBeVisible()
  expect(
    screen.getByText('channels preferred').closest('[class*="text-xs"]')
  ).toBeVisible()
  expect(api.patch).not.toHaveBeenCalled()
})

it('lists several preferred channels for one model in priority order and saves them', async () => {
  show()
  await findSection()
  const addModel = within(section()).getByRole('button', {
    name: 'Add Model',
  })
  await userEvent.click(addModel)
  await userEvent.type(modelInputs()[0], 'gpt-4o')
  await pickPreferredChannel(0, /#1 Primary multimodal/)
  await userEvent.click(addModel)
  await userEvent.type(modelInputs()[1], 'gpt-4o')
  await pickPreferredChannel(1, /#2 Backup multimodal/)
  await userEvent.click(screen.getByRole('button', { name: 'Save Changes' }))
  await waitFor(() => expect(api.patch).toHaveBeenCalledTimes(1))
  expect(vi.mocked(api.patch).mock.calls[0][1]).toEqual({
    options: {
      'multimodal_routing_setting.model_channel_map':
        '{\n  "gpt-4o": [\n    1,\n    2\n  ]\n}',
    },
  })
})

it('renders a stored map without marking the form dirty', async () => {
  currentOptions['multimodal_routing_setting.model_channel_map'] =
    JSON.stringify({ 'gpt-4o': [1, 2], 'gpt-4o-mini': [3] })
  show()
  await findSection()
  await waitFor(() => expect(modelInputs()).toHaveLength(3))
  expect(modelInputs()[0]).toHaveValue('gpt-4o')
  expect(modelInputs()[1]).toHaveValue('gpt-4o')
  expect(channelInputs()[2]).toHaveValue('#3 Retired multimodal')
  await userEvent.click(screen.getByRole('button', { name: 'Save Changes' }))
  await waitFor(() => expect(vi.mocked(api.patch)).not.toHaveBeenCalled())
})

it('blocks the save when a model lists the same channel twice', async () => {
  show()
  await findSection()
  await userEvent.click(
    within(section()).getByRole('button', { name: 'Add Model' })
  )
  await userEvent.click(within(section()).getByRole('tab', { name: 'JSON' }))
  fireEvent.input(
    await screen.findByRole('textbox', {
      name: 'Multimodal routing map JSON',
    }),
    { target: { value: '{"gpt-4o": [1, 1]}' } }
  )
  await userEvent.click(screen.getByRole('button', { name: 'Save Changes' }))
  expect(
    await screen.findByText('Channel 1 is listed twice for gpt-4o')
  ).toBeVisible()
  expect(api.patch).not.toHaveBeenCalled()
})

it('blocks the save when a model has no channel', async () => {
  show()
  await findSection()
  await userEvent.click(within(section()).getByRole('tab', { name: 'JSON' }))
  fireEvent.input(
    await screen.findByRole('textbox', {
      name: 'Multimodal routing map JSON',
    }),
    { target: { value: '{"gpt-4o": []}' } }
  )
  await userEvent.click(screen.getByRole('button', { name: 'Save Changes' }))
  expect(
    await screen.findByText('Add at least one channel for gpt-4o')
  ).toBeVisible()
  expect(api.patch).not.toHaveBeenCalled()
})

it('removes a preferred channel only after the confirmation', async () => {
  currentOptions['multimodal_routing_setting.model_channel_map'] =
    JSON.stringify({ 'gpt-4o': [1, 2] })
  show()
  await findSection()
  await waitFor(() => expect(modelInputs()).toHaveLength(2))
  await userEvent.click(
    within(section()).getAllByRole('button', { name: 'Delete Model' })[1]
  )
  const dialog = screen.getByRole('alertdialog')
  expect(dialog).toHaveTextContent('gpt-4o')
  await userEvent.click(within(dialog).getByRole('button', { name: 'Cancel' }))
  expect(modelInputs()).toHaveLength(2)
  await userEvent.click(
    within(section()).getAllByRole('button', { name: 'Delete Model' })[1]
  )
  await userEvent.click(
    within(screen.getByRole('alertdialog')).getByRole('button', {
      name: 'Delete',
    })
  )
  await waitFor(() => expect(modelInputs()).toHaveLength(1))
  await userEvent.click(screen.getByRole('button', { name: 'Save Changes' }))
  await waitFor(() => expect(api.patch).toHaveBeenCalledTimes(1))
  expect(vi.mocked(api.patch).mock.calls[0][1]).toEqual({
    options: {
      'multimodal_routing_setting.model_channel_map':
        '{\n  "gpt-4o": [\n    1\n  ]\n}',
    },
  })
})

it('turning the preference off keeps the map and only saves the switch', async () => {
  currentOptions['multimodal_routing_setting.model_channel_map'] =
    JSON.stringify({ 'gpt-4o': [1] })
  show()
  await findSection()
  await waitFor(() => expect(modelInputs()).toHaveLength(1))
  await userEvent.click(
    screen.getByRole('switch', { name: 'Enable multimodal preferred routing' })
  )
  expect(
    within(section()).getByRole('button', { name: 'Add Model' })
  ).toBeDisabled()
  await userEvent.click(screen.getByRole('button', { name: 'Save Changes' }))
  await waitFor(() => expect(api.patch).toHaveBeenCalledTimes(1))
  expect(vi.mocked(api.patch).mock.calls[0][1]).toEqual({
    options: { 'multimodal_routing_setting.enabled': 'false' },
  })
})
