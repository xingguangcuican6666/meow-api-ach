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

import { z } from 'zod'

import {
  fieldChoices,
  personalOptions,
  PERSONAL_CHANNEL_FIELD,
  type PersonalChannelField,
} from '../constants'
import type {
  PersonalChannel,
  PersonalChannelMeta,
  PersonalChannelRequest,
} from '../types'

// ============================================================================
// Editable-field gate
//
// The server re-derives every field's writability from byok_setting, so this
// gate only shapes the form: a locked field is rendered read-only and dropped
// from the payload. It is never a security boundary.
// ============================================================================

export function isFieldEditable(
  meta: PersonalChannelMeta | undefined,
  field: PersonalChannelField
): boolean {
  const rule = meta?.field_rules?.[field]
  if (rule) return rule.mode !== 'fixed'
  return meta?.editable_fields.includes(field) ?? false
}

export function isJsonObject(value: string | undefined): boolean {
  const trimmed = value?.trim()
  if (!trimmed) return true
  try {
    const parsed: unknown = JSON.parse(trimmed)
    return (
      typeof parsed === 'object' && parsed !== null && !Array.isArray(parsed)
    )
  } catch {
    return false
  }
}

// ============================================================================
// Form schema
// ============================================================================

export type PersonalChannelFormMode = 'create' | 'update'

/**
 * Build the schema for one drawer session. Locked fields fall back to
 * optional strings: they are displayed (or hidden) but never validated,
 * because the operator's value is what the channel keeps.
 */
export function getPersonalChannelFormSchema(
  meta: PersonalChannelMeta | undefined,
  mode: PersonalChannelFormMode
) {
  const modelsEditable = isFieldEditable(meta, PERSONAL_CHANNEL_FIELD.MODELS)
  // Creating always sends the credential: the server needs one to build the
  // channel, whether or not the operator lets the user change it later.
  const keyRequired = mode === 'create'
  const nameEditable = isFieldEditable(meta, PERSONAL_CHANNEL_FIELD.NAME)
  const maxModels = meta?.max_models_per_channel ?? 0
  return z.object({
    options: z.record(z.string(), z.string()).optional(),
    name: nameEditable
      ? z.string().trim().min(1, 'Name is required')
      : z.string().optional(),
    type: z.number().min(1, 'Select a channel type'),
    base_url: z.string().optional(),
    key: keyRequired
      ? z.string().trim().min(1, 'An upstream API key is required')
      : z.string().optional(),
    models: modelsEditable
      ? z
          .string()
          .refine(
            (value) =>
              value.split(',').some((model) => model.trim().length > 0),
            'Select at least one model'
          )
          .refine(
            (value) =>
              maxModels <= 0 ||
              value.split(',').filter((model) => model.trim().length > 0)
                .length <= maxModels,
            'Too many models selected'
          )
      : z.string().optional(),
    test_model: z.string().optional(),
    model_mapping: z
      .string()
      .optional()
      .refine(isJsonObject, 'Model mapping must be a JSON object'),
    priority: z
      .number()
      .int()
      .min(-1000, 'Priority must be between -1000 and 1000')
      .max(1000, 'Priority must be between -1000 and 1000')
      .optional(),
    weight: z
      .number()
      .int()
      .min(0, 'Weight must be between 0 and 1000')
      .max(1000, 'Weight must be between 0 and 1000')
      .optional(),
    param_override: z
      .string()
      .optional()
      .refine(isJsonObject, 'Parameter override must be a JSON object'),
    header_override: z
      .string()
      .optional()
      .refine(isJsonObject, 'Header override must be a JSON object'),
    force_format: z.boolean().optional(),
    thinking_to_content: z.boolean().optional(),
    system_prompt: z.string().optional(),
  })
}

export type PersonalChannelFormValues = z.infer<
  ReturnType<typeof getPersonalChannelFormSchema>
>

// ============================================================================
// Form defaults
// ============================================================================

/** Parse the setting JSON the server stores on the channel. */
export function readChannelSettingFlags(setting: string): {
  force_format: boolean
  thinking_to_content: boolean
  system_prompt: string
} {
  const flags = {
    force_format: false,
    thinking_to_content: false,
    system_prompt: '',
  }
  if (!setting.trim()) return flags
  try {
    const parsed: unknown = JSON.parse(setting)
    if (!parsed || typeof parsed !== 'object') return flags
    const record = parsed as Record<string, unknown>
    flags.force_format = record.force_format === true
    flags.thinking_to_content = record.thinking_to_content === true
    flags.system_prompt =
      typeof record.system_prompt === 'string' ? record.system_prompt : ''
  } catch {
    // A malformed stored setting is left for the server to reject on save.
  }
  return flags
}

export function buildPersonalChannelFormDefaults(
  meta: PersonalChannelMeta | undefined,
  channel?: PersonalChannel
): PersonalChannelFormValues {
  const values = initialPersonalChannelValues(meta, channel)
  for (const [name, rule] of Object.entries(meta?.field_rules ?? {})) {
    const option = personalOptions[name]
    if (option) {
      const valid = fieldChoices[option.kind]
      let value =
        channel?.options?.[name] ??
        (name === 'auto_ban' || name === 'status' ? 'true' : '')
      if (rule.mode === 'free' && valid && !valid.includes(value)) {
        value = valid[0]
      }
      if (
        rule.mode === 'fixed' ||
        (rule.mode === 'choices' && !rule.values.includes(value))
      ) {
        value = rule.values[0] ?? ''
      }
      values.options ??= {}
      values.options[name] = value
      continue
    }
    if (
      rule.mode === 'free' ||
      name === 'key' ||
      !Object.hasOwn(values, name)
    ) {
      continue
    }
    let value = rule.values[0] ?? ''
    if (rule.mode === 'choices') {
      if (name === 'models') {
        const allowed = values.models
          ?.split(',')
          .map((model) => model.trim())
          .filter((model) => rule.values.includes(model))
        if (allowed?.length) value = allowed.join(',')
      } else if (
        rule.values.includes(
          String(values[name as keyof PersonalChannelFormValues])
        )
      ) {
        continue
      }
    }
    if (name === 'priority' || name === 'weight') values[name] = Number(value)
    else if (name === 'force_format' || name === 'thinking_to_content') {
      values[name] = value === 'true'
    } else if (name !== 'type' && name !== 'options') {
      Object.assign(values, { [name]: value })
    }
  }
  return values
}

function initialPersonalChannelValues(
  meta: PersonalChannelMeta | undefined,
  channel?: PersonalChannel
): PersonalChannelFormValues {
  if (channel) {
    const flags = readChannelSettingFlags(channel.setting)
    return {
      name: channel.name,
      type: channel.type,
      base_url: channel.base_url,
      // The stored credential never leaves the server: the field starts empty
      // and an empty value on save keeps the existing key.
      key: '',
      models: channel.models,
      test_model: channel.test_model,
      model_mapping: channel.model_mapping,
      priority: channel.priority,
      weight: channel.weight,
      param_override: channel.param_override,
      header_override: channel.header_override,
      ...flags,
    }
  }
  const allowedTypes = meta?.allowed_channel_types ?? []
  // Operator prefills only seed fields the user may actually edit; a locked
  // field is rendered read-only from the server value instead.
  const prefill = (field: PersonalChannelField, value?: string | null) =>
    isFieldEditable(meta, field) ? (value ?? '') : ''
  return {
    name: '',
    type: allowedTypes[0]?.id ?? 1,
    base_url: prefill(PERSONAL_CHANNEL_FIELD.BASE_URL, meta?.default_base_url),
    key: '',
    models: meta?.default_models ?? '',
    test_model: meta?.default_test_model ?? '',
    model_mapping: prefill(
      PERSONAL_CHANNEL_FIELD.MODEL_MAPPING,
      meta?.default_model_mapping
    ),
    priority: meta?.default_priority ?? 0,
    weight: meta?.default_weight ?? 0,
    param_override: prefill(
      PERSONAL_CHANNEL_FIELD.PARAM_OVERRIDE,
      meta?.default_param_override
    ),
    header_override: prefill(
      PERSONAL_CHANNEL_FIELD.HEADER_OVERRIDE,
      meta?.default_header_override
    ),
    force_format: isFieldEditable(meta, PERSONAL_CHANNEL_FIELD.FORCE_FORMAT)
      ? (meta?.default_force_format ?? false)
      : false,
    thinking_to_content: isFieldEditable(
      meta,
      PERSONAL_CHANNEL_FIELD.THINKING_TO_CONTENT
    )
      ? (meta?.default_thinking_to_content ?? false)
      : false,
    system_prompt: prefill(
      PERSONAL_CHANNEL_FIELD.SYSTEM_PROMPT,
      meta?.default_system_prompt
    ),
  }
}

// ============================================================================
// Payload
// ============================================================================

function optionalText(value: string | undefined): string | undefined {
  const trimmed = value?.trim()
  return trimmed ? trimmed : undefined
}

/**
 * Build the request body. Only fields the operator opened up are sent, so a
 * stale form value in a locked field can never reach the server.
 */
export function buildPersonalChannelPayload(
  values: PersonalChannelFormValues,
  meta: PersonalChannelMeta | undefined,
  mode: PersonalChannelFormMode
): PersonalChannelRequest {
  const payload: PersonalChannelRequest = {}
  for (const [name, value] of Object.entries(values.options ?? {})) {
    const rule = meta?.field_rules?.[name]
    if (rule && rule.mode !== 'fixed' && personalOptions[name]) {
      payload.options ??= {}
      payload.options[name] = value
    }
  }
  if (isFieldEditable(meta, PERSONAL_CHANNEL_FIELD.NAME)) {
    payload.name = values.name?.trim() ?? ''
  }
  if (mode === 'create') {
    payload.type = values.type
  }
  if (isFieldEditable(meta, PERSONAL_CHANNEL_FIELD.BASE_URL)) {
    payload.base_url = optionalText(values.base_url) ?? ''
  }
  if (mode === 'create' || isFieldEditable(meta, PERSONAL_CHANNEL_FIELD.KEY)) {
    const key = values.key?.trim()
    if (key) payload.key = key
  }
  if (isFieldEditable(meta, PERSONAL_CHANNEL_FIELD.MODELS)) {
    payload.models = optionalText(values.models) ?? ''
  }
  if (isFieldEditable(meta, PERSONAL_CHANNEL_FIELD.TEST_MODEL)) {
    payload.test_model = optionalText(values.test_model) ?? ''
  }
  if (isFieldEditable(meta, PERSONAL_CHANNEL_FIELD.MODEL_MAPPING)) {
    payload.model_mapping = optionalText(values.model_mapping) ?? ''
  }
  if (isFieldEditable(meta, PERSONAL_CHANNEL_FIELD.PRIORITY)) {
    payload.priority = values.priority ?? 0
  }
  if (isFieldEditable(meta, PERSONAL_CHANNEL_FIELD.WEIGHT)) {
    payload.weight = values.weight ?? 0
  }
  if (isFieldEditable(meta, PERSONAL_CHANNEL_FIELD.PARAM_OVERRIDE)) {
    payload.param_override = optionalText(values.param_override) ?? ''
  }
  if (isFieldEditable(meta, PERSONAL_CHANNEL_FIELD.HEADER_OVERRIDE)) {
    payload.header_override = optionalText(values.header_override) ?? ''
  }
  // The three ChannelSettings switches travel together: the controller treats
  // the request as the complete desired state of whichever subset is exposed,
  // so every exposed switch is always sent, even when it is off.
  if (isFieldEditable(meta, PERSONAL_CHANNEL_FIELD.FORCE_FORMAT)) {
    payload.force_format = values.force_format === true
  }
  if (isFieldEditable(meta, PERSONAL_CHANNEL_FIELD.THINKING_TO_CONTENT)) {
    payload.thinking_to_content = values.thinking_to_content === true
  }
  if (isFieldEditable(meta, PERSONAL_CHANNEL_FIELD.SYSTEM_PROMPT)) {
    payload.system_prompt = values.system_prompt ?? ''
  }
  return payload
}
