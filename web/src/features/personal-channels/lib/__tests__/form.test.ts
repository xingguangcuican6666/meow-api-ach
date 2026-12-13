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
import type { PersonalChannel, PersonalChannelMeta } from '../../types'
import {
  buildPersonalChannelFormDefaults,
  buildPersonalChannelPayload,
  getPersonalChannelFormSchema,
  isFieldEditable,
  isJsonObject,
  readChannelSettingFlags,
} from '../form'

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
    max_models_per_channel: 2,
    model_presets: ['gpt-4o', 'gpt-4o-mini'],
    default_models: 'gpt-4o',
    default_test_model: 'gpt-4o-mini',
    default_priority: 3,
    default_weight: 10,
    default_force_format: false,
    default_thinking_to_content: false,
    field_presets: {},
    ...overrides,
  }
}

function makeChannel(
  overrides: Partial<PersonalChannel> = {}
): PersonalChannel {
  return {
    id: 11,
    name: 'mine',
    type: 1,
    base_url: 'https://upstream.example.com',
    key_set: true,
    models: 'gpt-4o',
    test_model: '',
    model_mapping: '{"a":"b"}',
    priority: 2,
    weight: 4,
    status: 1,
    test_time: 0,
    response_time: 0,
    used_quota: 0,
    created_time: 0,
    setting:
      '{"force_format":true,"thinking_to_content":true,"system_prompt":"hi"}',
    param_override: '',
    header_override: '',
    group: 'byok_7',
    ...overrides,
  }
}

describe('isFieldEditable', () => {
  it('returns false when meta is missing', () => {
    expect(isFieldEditable(undefined, PERSONAL_CHANNEL_FIELD.NAME)).toBe(false)
  })

  it('reflects the operator whitelist', () => {
    const meta = makeMeta({ editable_fields: ['name'] })
    expect(isFieldEditable(meta, PERSONAL_CHANNEL_FIELD.NAME)).toBe(true)
    expect(isFieldEditable(meta, PERSONAL_CHANNEL_FIELD.KEY)).toBe(false)
  })
})

describe('isJsonObject', () => {
  it('accepts empty input', () => {
    expect(isJsonObject(undefined)).toBe(true)
    expect(isJsonObject('   ')).toBe(true)
  })

  it('accepts objects and rejects arrays, scalars and malformed JSON', () => {
    expect(isJsonObject('{"a":1}')).toBe(true)
    expect(isJsonObject('[1]')).toBe(false)
    expect(isJsonObject('1')).toBe(false)
    expect(isJsonObject('{oops')).toBe(false)
  })
})

describe('getPersonalChannelFormSchema', () => {
  it('requires a name and a key when both are editable on create', () => {
    const schema = getPersonalChannelFormSchema(makeMeta(), 'create')
    const result = schema.safeParse({ name: ' ', type: 1, key: ' ' })
    expect(result.success).toBe(false)
    if (!result.success) {
      const messages = result.error.issues.map((issue) => issue.message)
      expect(messages).toContain('Name is required')
      expect(messages).toContain('An upstream API key is required')
    }
  })

  it('does not require the key on update but still requires the name', () => {
    const schema = getPersonalChannelFormSchema(makeMeta(), 'update')
    expect(
      schema.safeParse({ name: 'n', type: 1, key: '', models: 'm' }).success
    ).toBe(true)
    expect(
      schema.safeParse({ name: '', type: 1, key: '', models: 'm' }).success
    ).toBe(false)
  })

  it('does not require a name when the operator locked it', () => {
    const meta = makeMeta({ editable_fields: ['key'] })
    const schema = getPersonalChannelFormSchema(meta, 'create')
    expect(schema.safeParse({ name: '', type: 1, key: 'sk-x' }).success).toBe(
      true
    )
  })

  it('enforces at least one model and the per-channel cap', () => {
    const schema = getPersonalChannelFormSchema(makeMeta(), 'create')
    const base = { name: 'n', type: 1, key: 'k' }
    expect(schema.safeParse({ ...base, models: ' , ' }).success).toBe(false)
    expect(schema.safeParse({ ...base, models: 'a,b' }).success).toBe(true)
    expect(schema.safeParse({ ...base, models: 'a,b,c' }).success).toBe(false)
  })

  it('treats a zero cap as unlimited', () => {
    const meta = makeMeta({ max_models_per_channel: 0 })
    const schema = getPersonalChannelFormSchema(meta, 'create')
    const models = Array.from({ length: 30 }, (_, i) => `m${i}`).join(',')
    expect(
      schema.safeParse({ name: 'n', type: 1, key: 'k', models }).success
    ).toBe(true)
  })

  it('validates the JSON text fields', () => {
    const schema = getPersonalChannelFormSchema(makeMeta(), 'create')
    const base = { name: 'n', type: 1, key: 'k', models: 'm' }
    expect(schema.safeParse({ ...base, model_mapping: '[]' }).success).toBe(
      false
    )
    expect(schema.safeParse({ ...base, param_override: 'nope' }).success).toBe(
      false
    )
    expect(
      schema.safeParse({ ...base, header_override: '{"X":"y"}' }).success
    ).toBe(true)
  })

  it('bounds priority and weight', () => {
    const schema = getPersonalChannelFormSchema(makeMeta(), 'create')
    const base = { name: 'n', type: 1, key: 'k', models: 'm' }
    expect(schema.safeParse({ ...base, priority: 1001 }).success).toBe(false)
    expect(schema.safeParse({ ...base, weight: -1 }).success).toBe(false)
    expect(
      schema.safeParse({ ...base, priority: -1000, weight: 1000 }).success
    ).toBe(true)
  })
})

describe('buildPersonalChannelFormDefaults', () => {
  it('seeds a new channel from the operator defaults', () => {
    const defaults = buildPersonalChannelFormDefaults(makeMeta())
    expect(defaults.type).toBe(1)
    expect(defaults.models).toBe('gpt-4o')
    expect(defaults.test_model).toBe('gpt-4o-mini')
    expect(defaults.priority).toBe(3)
    expect(defaults.weight).toBe(10)
    expect(defaults.key).toBe('')
  })

  it('falls back to type 1 when no channel types are allowed', () => {
    const meta = makeMeta({ allowed_channel_types: [] })
    expect(buildPersonalChannelFormDefaults(meta).type).toBe(1)
  })

  it('never fills the stored credential back into the form', () => {
    const defaults = buildPersonalChannelFormDefaults(makeMeta(), makeChannel())
    expect(defaults.key).toBe('')
    expect(defaults.name).toBe('mine')
    expect(defaults.force_format).toBe(true)
    expect(defaults.thinking_to_content).toBe(true)
    expect(defaults.system_prompt).toBe('hi')
  })

  it('seeds editable fields from the operator prefills', () => {
    const meta = makeMeta({
      default_base_url: 'https://prefill.example.com',
      default_model_mapping: '{"a":"b"}',
      default_system_prompt: 'be brief',
      default_force_format: true,
      default_thinking_to_content: true,
    })
    const defaults = buildPersonalChannelFormDefaults(meta)
    expect(defaults.base_url).toBe('https://prefill.example.com')
    expect(defaults.model_mapping).toBe('{"a":"b"}')
    expect(defaults.system_prompt).toBe('be brief')
    expect(defaults.force_format).toBe(true)
    expect(defaults.thinking_to_content).toBe(true)
  })

  it('ignores prefills for fields the operator locked', () => {
    const meta = makeMeta({
      editable_fields: [PERSONAL_CHANNEL_FIELD.NAME],
      default_base_url: 'https://locked.example.com',
      default_model_mapping: '{"a":"b"}',
      default_force_format: true,
    })
    const defaults = buildPersonalChannelFormDefaults(meta)
    expect(defaults.base_url).toBe('')
    expect(defaults.model_mapping).toBe('')
    expect(defaults.force_format).toBe(false)
  })
})

describe('readChannelSettingFlags', () => {
  it('returns empty flags for blank or malformed settings', () => {
    expect(readChannelSettingFlags('')).toEqual({
      force_format: false,
      thinking_to_content: false,
      system_prompt: '',
    })
    expect(readChannelSettingFlags('{oops')).toEqual({
      force_format: false,
      thinking_to_content: false,
      system_prompt: '',
    })
  })

  it('only accepts booleans and strings of the right type', () => {
    const flags = readChannelSettingFlags(
      '{"force_format":"yes","thinking_to_content":1,"system_prompt":2}'
    )
    expect(flags).toEqual({
      force_format: false,
      thinking_to_content: false,
      system_prompt: '',
    })
  })
})

describe('buildPersonalChannelPayload', () => {
  const values = {
    name: ' mine ',
    type: 14,
    base_url: ' https://x.example ',
    key: ' sk-live ',
    models: ' a , b ',
    test_model: ' a ',
    model_mapping: '{"a":"b"}',
    priority: 0,
    weight: 0,
    param_override: '',
    header_override: '',
    force_format: false,
    thinking_to_content: true,
    system_prompt: ' hi ',
  }

  it('sends every exposed field on create', () => {
    const payload = buildPersonalChannelPayload(values, makeMeta(), 'create')
    expect(payload).toEqual({
      name: 'mine',
      type: 14,
      base_url: 'https://x.example',
      key: 'sk-live',
      models: 'a , b',
      test_model: 'a',
      model_mapping: '{"a":"b"}',
      priority: 0,
      weight: 0,
      param_override: '',
      header_override: '',
      force_format: false,
      thinking_to_content: true,
      system_prompt: ' hi ',
    })
  })

  it('drops locked fields entirely', () => {
    const meta = makeMeta({ editable_fields: ['models'] })
    const payload = buildPersonalChannelPayload(values, meta, 'update')
    expect(payload).toEqual({ models: 'a , b' })
  })

  it('omits the type on update', () => {
    const payload = buildPersonalChannelPayload(values, makeMeta(), 'update')
    expect(payload).not.toHaveProperty('type')
  })

  it('keeps the stored key when the input is left empty', () => {
    const payload = buildPersonalChannelPayload(
      { ...values, key: '   ' },
      makeMeta(),
      'update'
    )
    expect(payload).not.toHaveProperty('key')
  })

  it('sends exposed switches even when off', () => {
    const payload = buildPersonalChannelPayload(
      { ...values, force_format: false, thinking_to_content: false },
      makeMeta(),
      'update'
    )
    expect(payload.force_format).toBe(false)
    expect(payload.thinking_to_content).toBe(false)
  })

  it('sends empty strings for cleared text fields', () => {
    const payload = buildPersonalChannelPayload(
      { ...values, base_url: '', models: '  ', model_mapping: '' },
      makeMeta(),
      'update'
    )
    expect(payload.base_url).toBe('')
    expect(payload.models).toBe('')
    expect(payload.model_mapping).toBe('')
  })
})

it('adapts stale saved values to current choices and omits all fixed fields on save', () => {
  const meta = makeMeta({
    field_rules: {
      name: { mode: 'fixed', values: ['managed'] },
      priority: { mode: 'choices', values: ['0', '-1'] },
      models: { mode: 'choices', values: ['allowed', 'second'] },
      force_format: { mode: 'fixed', values: ['false'] },
      auto_ban: { mode: 'fixed', values: ['false'] },
      http_protocol: { mode: 'choices', values: ['http1', 'auto'] },
      pass_through_body_enabled: { mode: 'free', values: [] },
    },
  })
  const defaults = buildPersonalChannelFormDefaults(
    meta,
    makeChannel({
      models: 'old,second',
      priority: 55,
      options: { http_protocol: 'obsolete' },
    })
  )
  expect(defaults).toMatchObject({
    name: 'managed',
    models: 'second',
    priority: 0,
    force_format: false,
    options: {
      auto_ban: 'false',
      http_protocol: 'http1',
      pass_through_body_enabled: 'false',
    },
  })
  const payload = buildPersonalChannelPayload(defaults, meta, 'update')
  expect(payload).not.toHaveProperty('name')
  expect(payload).not.toHaveProperty('force_format')
  expect(payload.options).toEqual({
    http_protocol: 'http1',
    pass_through_body_enabled: 'false',
  })
})

it('accepts the owner key on creation even when later rotation is locked', () => {
  const meta = makeMeta({ editable_fields: ['models'] })
  const values = { ...buildPersonalChannelFormDefaults(meta), key: 'user-key' }
  expect(buildPersonalChannelPayload(values, meta, 'create').key).toBe(
    'user-key'
  )
  expect(
    buildPersonalChannelPayload(values, meta, 'update')
  ).not.toHaveProperty('key')
})
