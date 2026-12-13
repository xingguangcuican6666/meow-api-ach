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
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, expect, it, vi } from 'vitest'

import { api } from '@/lib/api'

import { PersonalChannelsPrimaryButtons } from '../personal-channels-primary-buttons'
import { PersonalChannelsProvider } from '../personal-channels-provider'

afterEach(() => {
  vi.restoreAllMocks()
})

it('downloads all personal configurations even when creation is disabled', async () => {
  const user = userEvent.setup()
  const client = new QueryClient()
  const get = vi
    .spyOn(api, 'get')
    .mockResolvedValueOnce({
      data: {
        success: true,
        data: {
          enabled: false,
          group: 'byok_7',
          group_ratio: 0,
          allowed_channel_types: [],
          allow_custom_base_url: true,
          max_channels_per_user: 0,
          max_models_per_channel: 0,
        },
      },
    })
    .mockResolvedValueOnce({
      data: {
        success: true,
        data: [1, 2].map((id) => ({
          id,
          name: `channel${id}`,
          type: 1,
          status: id,
          models: 'model',
          key: 'secret',
          group: 'byok_7',
        })),
      },
    })
  const click = vi
    .spyOn(HTMLAnchorElement.prototype, 'click')
    .mockImplementation(() => {})
  const url = vi.spyOn(URL, 'createObjectURL').mockReturnValue('blob:test')
  render(
    <QueryClientProvider client={client}>
      <PersonalChannelsProvider>
        <PersonalChannelsPrimaryButtons />
      </PersonalChannelsProvider>
    </QueryClientProvider>
  )
  await user.click(
    await screen.findByRole('button', { name: 'Download personal channels' })
  )
  await user.click(await screen.findByRole('button', { name: 'Download' }))
  expect(get).toHaveBeenLastCalledWith('/api/user/personal_channels')
  expect(click).toHaveBeenCalledOnce()
  const file = url.mock.calls[0][0] as Blob
  const data = JSON.parse(await file.text())
  expect(data).toMatchObject([
    { name: 'channel1', models: 'model' },
    { name: 'channel2', status: 2 },
  ])
  expect(data[0]).not.toHaveProperty('key')
  expect(data[0]).not.toHaveProperty('group')
  client.clear()
})
