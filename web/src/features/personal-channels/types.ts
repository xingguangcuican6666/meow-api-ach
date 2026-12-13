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

// ============================================================================
// Personal channel (BYOK) schema and types
//
// A personal channel is the row a regular user creates from their own upstream
// key. The server always pins its owner, its group (byok_<userId>) and its
// status, and it never returns the stored credential: `key_set` only says one
// is on file.
// ============================================================================

export const personalFieldRulesSchema = z.record(
  z.string(),
  z.object({
    mode: z.enum(['free', 'choices', 'fixed']),
    values: z
      .array(z.string())
      .nullish()
      .transform((values) => values ?? []),
  })
)
export type PersonalFieldRules = z.infer<typeof personalFieldRulesSchema>

export const personalChannelSchema = z.object({
  id: z.number(),
  name: z.string(),
  type: z.number(),
  base_url: z.string().default(''),
  options: z.record(z.string(), z.string()).optional(),
  key_set: z.boolean(),
  models: z.string().default(''),
  test_model: z.string().default(''),
  model_mapping: z.string().default(''),
  priority: z.number().default(0),
  weight: z.number().default(0),
  status: z.number(),
  test_time: z.number().default(0),
  response_time: z.number().default(0),
  used_quota: z.number().default(0),
  created_time: z.number().default(0),
  setting: z.string().default(''),
  param_override: z.string().default(''),
  header_override: z.string().default(''),
  group: z.string(),
})

export type PersonalChannel = z.infer<typeof personalChannelSchema>

export const personalChannelMetaSchema = z.object({
  field_rules: personalFieldRulesSchema.nullish(),
  enabled: z.boolean(),
  group: z.string(),
  group_ratio: z.number(),
  allowed_channel_types: z.array(
    z.object({
      id: z.number(),
      name: z.string(),
      base_url: z.string().default(''),
    })
  ),
  editable_fields: z
    .array(z.string())
    .nullish()
    .transform((value) => value ?? []),
  allow_custom_base_url: z.boolean(),
  max_channels_per_user: z.number(),
  max_models_per_channel: z.number(),
  model_presets: z
    .array(z.string())
    .nullish()
    .transform((value) => value ?? []),
  default_models: z.string().default(''),
  default_test_model: z.string().default(''),
  default_priority: z.number().default(0),
  default_weight: z.number().default(0),
  default_base_url: z.string().nullish(),
  default_model_mapping: z.string().nullish(),
  default_param_override: z.string().nullish(),
  default_header_override: z.string().nullish(),
  default_system_prompt: z.string().nullish(),
  default_force_format: z.boolean().default(false),
  default_thinking_to_content: z.boolean().default(false),
  field_presets: z
    .record(z.string(), z.array(z.string()))
    .nullish()
    .transform((value) => value ?? {}),
})

export type PersonalChannelMeta = z.infer<typeof personalChannelMetaSchema>

/**
 * Payload for create/update. Every field is optional because the server only
 * applies the ones the operator opened up in byok_setting.
 */
export type PersonalChannelRequest = {
  options?: Record<string, string>
  name?: string
  type?: number
  base_url?: string
  key?: string
  models?: string
  test_model?: string
  model_mapping?: string
  priority?: number
  weight?: number
  param_override?: string
  header_override?: string
  force_format?: boolean
  thinking_to_content?: boolean
  system_prompt?: string
}

export type PersonalChannelTestResult = {
  success: boolean
  message?: string
  time?: number
  error_code?: string
}
