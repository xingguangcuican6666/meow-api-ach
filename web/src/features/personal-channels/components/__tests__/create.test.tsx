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

import { PERSONAL_CHANNEL_FIELD } from '../../constants'
import { PersonalChannelsDialogs } from '../personal-channels-dialogs'
import { PersonalChannelsPrimaryButtons } from '../personal-channels-primary-buttons'
import { PersonalChannelsProvider } from '../personal-channels-provider'

afterEach(() => {
  vi.restoreAllMocks()
})

it('opens the create drawer when the server returns null presets', async () => {
  const user = userEvent.setup()
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  vi.spyOn(api, 'get').mockResolvedValue({
    data: {
      success: true,
      data: {
        enabled: true,
        group: 'byok_7',
        group_ratio: 0,
        allowed_channel_types: [
          { id: 1, name: 'OpenAI', base_url: '' },
          { id: 14, name: 'Anthropic', base_url: '' },
        ],
        editable_fields: Object.values(PERSONAL_CHANNEL_FIELD),
        allow_custom_base_url: true,
        max_channels_per_user: 0,
        max_models_per_channel: 0,
        model_presets: null,
        field_presets: null,
        field_rules: {
          name: { mode: 'fixed', values: ['Managed'] },
          models: {
            mode: 'choices',
            values: ['allowed-model', 'second-model'],
          },
          auto_ban: { mode: 'free', values: [] },
        },
      },
    },
  })
  render(
    <QueryClientProvider client={client}>
      <PersonalChannelsProvider>
        <PersonalChannelsPrimaryButtons />
        <PersonalChannelsDialogs />
      </PersonalChannelsProvider>
    </QueryClientProvider>
  )
  await user.click(
    await screen.findByRole('button', { name: 'Add personal channel' })
  )
  expect(
    await screen.findByRole('dialog', { name: 'New personal channel' })
  ).toBeVisible()
  await user.click(screen.getByRole('button', { name: /Change provider/ }))
  expect(screen.getAllByRole('option')).toHaveLength(2)
  expect(
    screen.queryByRole('option', { name: /Gemini/ })
  ).not.toBeInTheDocument()
  await user.click(screen.getByRole('option', { name: /#1$/ }))
  expect(screen.queryByText('Models & Groups')).not.toBeInTheDocument()
  expect(screen.getByText('Managed')).toBeVisible()
  expect(screen.getByText('allowed-model')).toBeVisible()
  const autoBan = screen.getByRole('switch', { name: 'Auto Ban' })
  expect(autoBan).toBeChecked()
  await user.click(autoBan)
  expect(autoBan).not.toBeChecked()
  const post = vi
    .spyOn(api, 'post')
    .mockResolvedValue({ data: { success: true, data: ['second-model'] } })
  await user.type(
    screen.getByLabelText(/API Key/, { selector: 'input' }),
    'test-key'
  )
  await user.click(screen.getByRole('button', { name: 'Fetch from Upstream' }))
  expect(await screen.findByText('second-model')).toBeVisible()
  expect(post).toHaveBeenCalledWith('/api/user/personal_channels/models', {
    type: 1,
    base_url: '',
    key: 'test-key',
  })
})
