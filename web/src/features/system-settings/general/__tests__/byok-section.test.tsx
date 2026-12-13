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
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, expect, it, vi } from 'vitest'

import { api } from '@/lib/api'

import { SettingsPageProvider } from '../../components/settings-page-context'
import { BYOKSection } from '../byok-section'

afterEach(() => {
  vi.restoreAllMocks()
})

it('saves per-field choices and fixed values without changing unrelated options', async () => {
  const user = userEvent.setup()
  const put = vi
    .spyOn(api, 'put')
    .mockResolvedValue({ data: { success: true } })
  const actions = document.createElement('div')
  document.body.append(actions)
  try {
    render(
      <QueryClientProvider client={new QueryClient()}>
        <SettingsPageProvider actionsContainer={actions}>
          <BYOKSection
            defaultValues={{
              'byok_setting.field_rules': '{}',
              'byok_setting.enabled': false,
              'byok_setting.allowed_channel_types': [1, 14, 24],
              'byok_setting.editable_fields': [
                'name',
                'key',
                'models',
                'test_model',
                'model_mapping',
              ],
              'byok_setting.allow_custom_base_url': true,
              'byok_setting.max_channels_per_user': 5,
              'byok_setting.max_models_per_channel': 50,
              'byok_setting.group_ratio': 1,
              'byok_setting.model_presets': [],
              'byok_setting.default_models': '',
              'byok_setting.default_test_model': '',
              'byok_setting.default_priority': 0,
              'byok_setting.default_weight': 0,
              'byok_setting.default_base_url': '',
              'byok_setting.default_model_mapping': '',
              'byok_setting.default_param_override': '',
              'byok_setting.default_header_override': '',
              'byok_setting.default_force_format': false,
              'byok_setting.default_thinking_to_content': false,
              'byok_setting.default_system_prompt': '',
              'byok_setting.base_url_presets': [],
              'byok_setting.test_model_presets': [],
              'byok_setting.system_prompt_presets': [],
            }}
          />
        </SettingsPageProvider>
      </QueryClientProvider>
    )
    await user.click(screen.getByRole('combobox', { name: 'Name · Mode' }))
    await user.click(await screen.findByRole('option', { name: 'Fixed value' }))
    await user.type(screen.getByRole('textbox', { name: 'Name' }), 'Managed')
    await user.click(screen.getByRole('combobox', { name: 'Models · Mode' }))
    await user.click(
      await screen.findByRole('option', { name: 'Only listed values' })
    )
    await user.type(
      screen.getByRole('textbox', { name: 'Models' }),
      'a{Enter}b'
    )
    await user.click(screen.getByRole('button', { name: 'Save Changes' }))
    await waitFor(() => expect(put).toHaveBeenCalledTimes(1))
    const saved = put.mock.calls[0][1] as { key: string; value: string }
    expect(saved.key).toBe('byok_setting.field_rules')
    expect(JSON.parse(saved.value)).toEqual({
      name: { mode: 'fixed', values: ['Managed'] },
      models: { mode: 'choices', values: ['a', 'b'] },
    })
  } finally {
    actions.remove()
  }
})
