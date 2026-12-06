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
import type { ChannelLastError, ChannelErrorGroup } from '../types'

/**
 * Groups rows by channel. Channels are ordered by their newest failure so the
 * freshest problem is on top; models inside a channel follow the same rule.
 */
export function groupChannelLastErrors(
  items: ChannelLastError[]
): ChannelErrorGroup[] {
  const groups = new Map<number, ChannelErrorGroup>()
  for (const item of items) {
    const existing = groups.get(item.channel_id)
    if (existing) {
      existing.entries.push(item)
      existing.channelName = existing.channelName || item.channel_name
    } else {
      groups.set(item.channel_id, {
        channelId: item.channel_id,
        channelName: item.channel_name || '',
        entries: [item],
      })
    }
  }
  const result = [...groups.values()]
  for (const group of result) {
    group.entries.sort(
      (a, b) => b.failed_at - a.failed_at || a.model.localeCompare(b.model)
    )
  }
  result.sort(
    (a, b) =>
      (b.entries[0]?.failed_at ?? 0) - (a.entries[0]?.failed_at ?? 0) ||
      a.channelId - b.channelId
  )
  return result
}
