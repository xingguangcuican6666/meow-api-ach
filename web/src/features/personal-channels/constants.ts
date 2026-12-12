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

// ============================================================================
// React Query keys
// ============================================================================

export const PERSONAL_CHANNELS_QUERY_KEY = [
  'personal-channels',
  'list',
] as const
export const PERSONAL_CHANNEL_META_QUERY_KEY = [
  'personal-channels',
  'meta',
] as const

// ============================================================================
// Editable field names — must match byok_setting.editable_fields on the server
// ============================================================================

export const PERSONAL_CHANNEL_FIELD = {
  NAME: 'name',
  BASE_URL: 'base_url',
  KEY: 'key',
  MODELS: 'models',
  TEST_MODEL: 'test_model',
  MODEL_MAPPING: 'model_mapping',
  PRIORITY: 'priority',
  WEIGHT: 'weight',
  PARAM_OVERRIDE: 'param_override',
  HEADER_OVERRIDE: 'header_override',
  FORCE_FORMAT: 'force_format',
  THINKING_TO_CONTENT: 'thinking_to_content',
  SYSTEM_PROMPT: 'system_prompt',
} as const

export type PersonalChannelField =
  (typeof PERSONAL_CHANNEL_FIELD)[keyof typeof PERSONAL_CHANNEL_FIELD]

// ============================================================================
// Messages — value is the i18n key; render with t()
// ============================================================================

export const SUCCESS_MESSAGES = {
  CREATED: 'Personal channel created',
  UPDATED: 'Personal channel updated',
  DELETED: 'Personal channel deleted',
} as const

export const ERROR_MESSAGES = {
  LOAD_FAILED: 'Failed to load personal channels',
  META_FAILED: 'Failed to load personal channel settings',
  CREATE_FAILED: 'Failed to create the personal channel',
  UPDATE_FAILED: 'Failed to update the personal channel',
  DELETE_FAILED: 'Failed to delete the personal channel',
  TEST_FAILED: 'The upstream test did not pass',
  UNEXPECTED: 'Unexpected error. Please try again.',
  LIMIT_REACHED: 'You have reached the personal channel limit',
} as const
