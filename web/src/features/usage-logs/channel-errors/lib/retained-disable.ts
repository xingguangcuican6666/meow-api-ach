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
import type { ChannelErrorGroup } from '../types'

export type ChannelDisableEntry = {
  group: ChannelErrorGroup
}

/**
 * Fold a channel the operator just disabled into the list shown on this page.
 * The backend clears the channel's error rows on disable, but the card must
 * stay visible until the operator leaves the page: a disable is often a
 * mistake, and the card is the only place to undo it in place. Re-disabling
 * an already retained channel keeps the original entry (its rows are the
 * history the operator disabled it for).
 */
export function retainDisabledChannel(
  retained: Record<number, ChannelDisableEntry>,
  group: ChannelErrorGroup
): Record<number, ChannelDisableEntry> {
  if (retained[group.channelId]) {
    return retained
  }
  return {
    ...retained,
    [group.channelId]: { group },
  }
}

/**
 * Put the retained disabled cards back at the top of the live list. A channel
 * that raised new errors after being re-enabled is live again, so the retained
 * copy is dropped and the live rows win.
 */
export function mergeRetainedChannels(
  groups: ChannelErrorGroup[],
  retained: Readonly<Record<number, ChannelDisableEntry>>
): {
  groups: ChannelErrorGroup[]
  retained: Record<number, ChannelDisableEntry>
} {
  const retainedIds = Object.keys(retained).map(Number)
  if (retainedIds.length === 0) {
    return { groups, retained: {} }
  }
  const liveIds = new Set(groups.map((group) => group.channelId))
  const nextRetained: Record<number, ChannelDisableEntry> = {}
  for (const channelId of retainedIds) {
    const entry = retained[channelId]
    if (!entry) continue
    if (liveIds.has(channelId)) {
      continue
    }
    nextRetained[channelId] = entry
  }
  const retainedGroups = Object.keys(nextRetained)
    .map(Number)
    .sort((a, b) => a - b)
    .map((channelId) => nextRetained[channelId].group)
  return {
    groups: [...retainedGroups, ...groups],
    retained: nextRetained,
  }
}
