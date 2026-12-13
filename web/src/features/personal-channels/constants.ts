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

export const personalOptions: Record<
  string,
  { label: string; area: string; kind: string }
> = {
  status: { label: 'Enabled Status', area: 'connection', kind: 'bool' },
  other: { label: 'Other', area: 'connection', kind: 'text' },
  is_enterprise_account: {
    label: 'Enterprise Account',
    area: 'connection',
    kind: 'bool',
  },
  upstream_model_update_check_enabled: {
    label: 'Detect model updates',
    area: 'quick',
    kind: 'bool',
  },
  upstream_model_update_auto_sync_enabled: {
    label: 'Auto Sync Upstream Models',
    area: 'other',
    kind: 'bool',
  },
  upstream_model_update_ignored_models: {
    label: 'Ignored upstream models',
    area: 'other',
    kind: 'text',
  },
  auto_ban: { label: 'Auto Ban', area: 'quick', kind: 'bool' },
  responses_websocket_enabled: {
    label: 'Responses WebSocket',
    area: 'quick',
    kind: 'bool',
  },
  pass_through_body_enabled: {
    label: 'Pass Through Body',
    area: 'quick',
    kind: 'bool',
  },
  openai_organization: {
    label: 'OpenAI Organization',
    area: 'connection',
    kind: 'text',
  },
  remark: { label: 'Remark', area: 'other', kind: 'text' },
  status_code_mapping: {
    label: 'Status Code Mapping',
    area: 'routing',
    kind: 'json',
  },
  system_prompt_override: {
    label: 'System Prompt Concatenation',
    area: 'request',
    kind: 'bool',
  },
  http_protocol: { label: 'HTTP Protocol', area: 'other', kind: 'protocol' },
  http2_connection_shards: {
    label: 'HTTP/2 Connection Shards',
    area: 'other',
    kind: 'shards',
  },
  azure_responses_version: {
    label: 'Responses API Version',
    area: 'other',
    kind: 'text',
  },
  vertex_key_type: {
    label: 'Vertex AI Key Format',
    area: 'other',
    kind: 'vertex',
  },
  aws_key_type: { label: 'AWS Key Format', area: 'other', kind: 'aws' },
  allow_service_tier: {
    label: 'Allow service_tier passthrough',
    area: 'request',
    kind: 'bool',
  },
  disable_store: {
    label: 'Disable store passthrough',
    area: 'request',
    kind: 'bool',
  },
  allow_safety_identifier: {
    label: 'Allow safety_identifier passthrough',
    area: 'request',
    kind: 'bool',
  },
  allow_include_obfuscation: {
    label: 'Allow include usage obfuscation passthrough',
    area: 'request',
    kind: 'bool',
  },
  allow_inference_geo: {
    label: 'Allow inference_geo passthrough',
    area: 'request',
    kind: 'bool',
  },
  allow_speed: {
    label: 'Allow speed passthrough',
    area: 'request',
    kind: 'bool',
  },
  claude_beta_query: {
    label: 'Allow Claude beta query passthrough',
    area: 'request',
    kind: 'bool',
  },
  ollama_openai_chat: {
    label: 'Use OpenAI-compatible Ollama chat API',
    area: 'other',
    kind: 'bool',
  },
  disable_task_polling_sleep: {
    label: 'Skip async task polling delay',
    area: 'other',
    kind: 'bool',
  },
  empty_response_retry_override_enabled: {
    label: 'Empty response retry override',
    area: 'other',
    kind: 'bool',
  },
  empty_response_retry_enabled: {
    label: 'Retry empty responses',
    area: 'other',
    kind: 'bool',
  },
  empty_response_retry_in_place: {
    label: 'Retry on the same channel',
    area: 'other',
    kind: 'bool',
  },
  runtime_automatic_disable_override_enabled: {
    label: 'Runtime auto-disable rules',
    area: 'other',
    kind: 'bool',
  },
  automatic_retry_override_enabled: {
    label: 'Channel forced retry rules',
    area: 'other',
    kind: 'bool',
  },
  runtime_automatic_disable_status_codes: {
    label: 'Runtime error status codes',
    area: 'other',
    kind: 'text',
  },
  runtime_automatic_disable_keywords: {
    label: 'Runtime error keywords',
    area: 'other',
    kind: 'text',
  },
  automatic_retry_status_codes: {
    label: 'Forced retry status codes',
    area: 'other',
    kind: 'text',
  },
  automatic_retry_keywords: {
    label: 'Forced retry keywords',
    area: 'other',
    kind: 'text',
  },
}

export const fieldChoices: Record<string, string[]> = {
  bool: ['false', 'true'],
  protocol: ['auto', 'http1'],
  aws: ['ak_sk', 'api_key'],
  vertex: ['json', 'api_key'],
  shards: ['1', '2', '3', '4', '5', '6', '7', '8'],
}
