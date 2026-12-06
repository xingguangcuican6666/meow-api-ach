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
import { t } from 'i18next'

import { api } from '@/lib/api'
import { createServerError } from '@/lib/server-error-message'

import type { ChannelLastError } from './types'

export const channelLastErrorsQueryKey = ['channel-last-errors'] as const

type ChannelLastErrorsPayload = {
  success: boolean
  message?: string
  data?: {
    items?: ChannelLastError[]
    total?: number
  }
}

export async function getChannelLastErrors(): Promise<{
  items: ChannelLastError[]
  total: number
}> {
  const response = await api.get<ChannelLastErrorsPayload>(
    '/api/log/channel-errors'
  )
  const items = response.data.data?.items
  if (!response.data.success || !items) {
    throw createServerError(response.data, t('Failed to load channel errors'))
  }
  return { items, total: response.data.data?.total ?? items.length }
}
