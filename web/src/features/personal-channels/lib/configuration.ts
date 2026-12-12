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

import type {
  ChannelConfigurationSection,
  ChannelConfigurationStatus,
} from '@/features/channels/lib/channel-configuration'

import { PERSONAL_CHANNEL_FIELD } from '../constants'
import type { PersonalChannelMeta } from '../types'
import {
  isFieldEditable,
  isJsonObject,
  type PersonalChannelFormMode,
  type PersonalChannelFormValues,
} from './form'

export type PersonalChannelConfiguration = {
  statuses: Record<ChannelConfigurationSection, ChannelConfigurationStatus>
  badges: Partial<
    Record<ChannelConfigurationSection, { count: number; label: string }>
  >
  modelCount: number
}

function countModels(value: string | undefined): number {
  return (value ?? '')
    .split(',')
    .map((model) => model.trim())
    .filter((model) => model.length > 0).length
}

function resolveStatus(
  invalid: boolean,
  configured: boolean
): ChannelConfigurationStatus {
  if (invalid) return 'error'
  if (configured) return 'configured'
  return 'idle'
}

/**
 * Per-tab status for the shared configuration tabs. The admin channel page
 * computes this from its full ChannelFormValues; a personal channel has no
 * group, status or transport fields, so the relevant conditions are re-derived
 * here from the BYOK form alone.
 */
export function getPersonalChannelConfiguration(
  values: PersonalChannelFormValues,
  meta: PersonalChannelMeta | undefined,
  mode: PersonalChannelFormMode
): PersonalChannelConfiguration {
  const modelCount = countModels(values.models)
  const connectionInvalid =
    (isFieldEditable(meta, PERSONAL_CHANNEL_FIELD.NAME) &&
      !(values.name ?? '').trim()) ||
    (mode === 'create' && !(values.key ?? '').trim()) ||
    (isFieldEditable(meta, PERSONAL_CHANNEL_FIELD.MODELS) && modelCount === 0)
  const connectionConfigured = Boolean(
    (values.name ?? '').trim() || (values.key ?? '').trim()
  )

  const mappingInvalid =
    !isJsonObject(values.model_mapping) ||
    !isJsonObject(values.param_override) ||
    !isJsonObject(values.header_override)
  // Priority and weight are always present in the form state (0 by default), so
  // only a non-zero value means the user actually tuned the routing.
  const routingConfigured = Boolean(
    (values.model_mapping ?? '').trim() ||
    (values.test_model ?? '').trim() ||
    values.priority ||
    values.weight
  )
  const requestConfigured = Boolean(
    (values.param_override ?? '').trim() ||
    (values.header_override ?? '').trim() ||
    values.force_format ||
    values.thinking_to_content ||
    (values.system_prompt ?? '').trim()
  )

  const statuses: PersonalChannelConfiguration['statuses'] = {
    connection: resolveStatus(connectionInvalid, connectionConfigured),
    routing: resolveStatus(mappingInvalid, routingConfigured),
    request: resolveStatus(mappingInvalid, requestConfigured),
    other: 'idle',
  }

  const badges: PersonalChannelConfiguration['badges'] = {}
  if (modelCount > 0) {
    badges.connection = { count: modelCount, label: 'models' }
  }

  return { statuses, badges, modelCount }
}
