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

import { describe, expect, it } from 'vitest'

import { PERSONAL_CHANNEL_FIELD } from '../../constants'
import type { PersonalChannelMeta } from '../../types'
import { getPersonalChannelConfiguration } from '../configuration'
import type { PersonalChannelFormValues } from '../form'

const ALL_FIELDS = Object.values(PERSONAL_CHANNEL_FIELD)

function makeMeta(
  overrides: Partial<PersonalChannelMeta> = {}
): PersonalChannelMeta {
  return {
    enabled: true,
    group: 'byok_7',
    group_ratio: 1,
    allowed_channel_types: [{ id: 1, name: 'OpenAI', base_url: '' }],
    editable_fields: ALL_FIELDS,
    allow_custom_base_url: true,
    max_channels_per_user: 5,
    max_models_per_channel: 50,
    model_presets: [],
    default_models: '',
    default_test_model: '',
    default_priority: 0,
    default_weight: 0,
    default_force_format: false,
    default_thinking_to_content: false,
    field_presets: {},
    ...overrides,
  }
}

function makeValues(
  overrides: Partial<PersonalChannelFormValues> = {}
): PersonalChannelFormValues {
  return {
    name: 'mine',
    type: 1,
    base_url: '',
    key: 'sk-live',
    models: 'a,b',
    test_model: '',
    model_mapping: '',
    priority: 0,
    weight: 0,
    param_override: '',
    header_override: '',
    force_format: false,
    thinking_to_content: false,
    system_prompt: '',
    ...overrides,
  }
}

describe('getPersonalChannelConfiguration', () => {
  it('reports a configured connection for a complete new channel', () => {
    const config = getPersonalChannelConfiguration(
      makeValues(),
      makeMeta(),
      'create'
    )
    expect(config.statuses.connection).toBe('configured')
    expect(config.statuses.routing).toBe('idle')
    expect(config.statuses.request).toBe('idle')
    expect(config.statuses.other).toBe('idle')
    expect(config.badges.connection).toEqual({ count: 2, label: 'models' })
    expect(config.modelCount).toBe(2)
  })

  it('flags a missing name or model on the connection tab', () => {
    const config = getPersonalChannelConfiguration(
      makeValues({ name: '', models: ' , ' }),
      makeMeta(),
      'create'
    )
    expect(config.statuses.connection).toBe('error')
    expect(config.badges.connection).toBeUndefined()
  })

  it('flags a missing key only on create', () => {
    expect(
      getPersonalChannelConfiguration(
        makeValues({ key: '' }),
        makeMeta(),
        'create'
      ).statuses.connection
    ).toBe('error')
    expect(
      getPersonalChannelConfiguration(
        makeValues({ key: '' }),
        makeMeta(),
        'update'
      ).statuses.connection
    ).toBe('configured')
  })

  it('ignores fields the operator locked', () => {
    const meta = makeMeta({ editable_fields: ['key'] })
    const config = getPersonalChannelConfiguration(
      makeValues({ name: '', models: '' }),
      meta,
      'create'
    )
    expect(config.statuses.connection).toBe('configured')
  })

  it('marks routing and request as error on invalid JSON', () => {
    const config = getPersonalChannelConfiguration(
      makeValues({ model_mapping: '{oops' }),
      makeMeta(),
      'create'
    )
    expect(config.statuses.routing).toBe('error')
    expect(config.statuses.request).toBe('error')
  })

  it('marks routing configured when a mapping, test model or tuning is set', () => {
    expect(
      getPersonalChannelConfiguration(
        makeValues({ model_mapping: '{"a":"b"}' }),
        makeMeta(),
        'update'
      ).statuses.routing
    ).toBe('configured')
    expect(
      getPersonalChannelConfiguration(
        makeValues({ test_model: 'a' }),
        makeMeta(),
        'update'
      ).statuses.routing
    ).toBe('configured')
  })

  it('marks request configured when any request-level switch is on', () => {
    expect(
      getPersonalChannelConfiguration(
        makeValues({ force_format: true }),
        makeMeta(),
        'update'
      ).statuses.request
    ).toBe('configured')
    expect(
      getPersonalChannelConfiguration(
        makeValues({ system_prompt: 'hi' }),
        makeMeta(),
        'update'
      ).statuses.request
    ).toBe('configured')
  })
})
