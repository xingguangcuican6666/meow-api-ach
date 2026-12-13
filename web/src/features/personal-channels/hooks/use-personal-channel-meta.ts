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

import { useQuery } from '@tanstack/react-query'
import { useCallback, useMemo } from 'react'

import { requireServerSuccess } from '@/lib/server-error-message'
import { useAuthStore } from '@/stores/auth-store'

import { getPersonalChannelMeta } from '../api'
import { PERSONAL_CHANNEL_META_QUERY_KEY } from '../constants'
import type { PersonalChannelMeta } from '../types'

/**
 * Load the operator's BYOK preconfiguration. Every form in this feature reads
 * allowed types, editable fields and model presets from this one object, so
 * the admin settings page and the user form can never disagree.
 */
export function usePersonalChannelMeta() {
  const userId = useAuthStore((state) => state.auth.user?.id)
  const query = useQuery({
    queryKey: [...PERSONAL_CHANNEL_META_QUERY_KEY, userId],
    queryFn: async () => requireServerSuccess(await getPersonalChannelMeta()),
    staleTime: 5 * 60 * 1000,
  })

  const meta: PersonalChannelMeta | undefined = query.data?.data

  const isEditable = useCallback(
    (field: string) => meta?.editable_fields.includes(field) ?? false,
    [meta]
  )

  return useMemo(
    () => ({
      meta,
      isEditable,
      enabled: meta?.enabled ?? false,
      allowedTypes: meta?.allowed_channel_types ?? [],
      modelPresets: meta?.model_presets ?? [],
      maxChannels: meta?.max_channels_per_user ?? 0,
      isLoading: query.isLoading,
      isError: query.isError,
      refetch: query.refetch,
    }),
    [meta, isEditable, query.isLoading, query.isError, query.refetch]
  )
}
