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

import type { ComboboxInputOption } from '@/components/ui/combobox-input'
import { getChannels } from '@/features/channels/api'
import { channelsQueryKeys } from '@/features/channels/lib/channel-actions'
import type { Channel } from '@/features/channels/types'
import { requireServerSuccess } from '@/lib/server-error-message'

import { CHANNEL_STATUS } from '../constants'

// The channel list endpoint caps page_size at 100 on the server, so the
// fallback target picker walks the pages itself instead of showing a truncated
// list that could hide a configured target.
const FALLBACK_CHANNEL_PAGE_SIZE = 100

const fallbackChannelPageKey = {
  id_sort: true,
  page_size: FALLBACK_CHANNEL_PAGE_SIZE,
} as const

export function multimodalFallbackChannelsQuery() {
  return {
    queryKey: channelsQueryKeys.list({ ...fallbackChannelPageKey, all: true }),
    queryFn: async (): Promise<Channel[]> => {
      const first = requireServerSuccess(
        await getChannels({ ...fallbackChannelPageKey, p: 1 })
      )
      const items = [...(first.data?.items ?? [])]
      const total = first.data?.total ?? items.length
      for (let page = 2; items.length < total; page += 1) {
        const next = requireServerSuccess(
          await getChannels({ ...fallbackChannelPageKey, p: page })
        )
        const pageItems = next.data?.items ?? []
        if (pageItems.length === 0) break
        items.push(...pageItems)
      }
      return items
    },
  }
}

/** Channel options for a fallback target. A channel the response no longer
 * contains (deleted, or outside the paged list) stays listed but disabled, so
 * the saved rule remains visible for correction instead of silently vanishing. */
export function buildFallbackChannelOptions(
  channels: Pick<Channel, 'id' | 'name' | 'status'>[],
  savedChannelIds: number[],
  labels: { unavailable: string; notFound: string }
): ComboboxInputOption[] {
  const options: ComboboxInputOption[] = channels.map((channel) => ({
    value: String(channel.id),
    label: `#${channel.id} ${channel.name}`,
    disabled: channel.status !== CHANNEL_STATUS.ENABLED,
    description:
      channel.status === CHANNEL_STATUS.ENABLED
        ? undefined
        : labels.unavailable,
  }))
  const known = new Set(options.map((option) => option.value))
  for (const channelId of savedChannelIds) {
    const value = String(channelId)
    if (channelId <= 0 || known.has(value)) continue
    known.add(value)
    options.push({
      value,
      label: `#${channelId}`,
      disabled: true,
      description: labels.notFound,
    })
  }
  return options
}
