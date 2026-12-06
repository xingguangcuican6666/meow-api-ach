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
export const CHANNEL_ERRORS_COLLAPSED_STORAGE_KEY = 'channel-errors-collapsed'

/**
 * Collapsed channel ids are persisted so the state survives tab switches and
 * page reloads; a channel group is expanded unless it is listed here.
 */
export function readCollapsedChannelIds(): Set<number> {
  if (typeof window === 'undefined') return new Set()
  try {
    const raw = window.localStorage.getItem(
      CHANNEL_ERRORS_COLLAPSED_STORAGE_KEY
    )
    if (!raw) return new Set()
    const parsed: unknown = JSON.parse(raw)
    if (!Array.isArray(parsed)) return new Set()
    return new Set(
      parsed.filter(
        (value): value is number =>
          typeof value === 'number' && Number.isInteger(value)
      )
    )
  } catch {
    return new Set()
  }
}

export function writeCollapsedChannelIds(ids: ReadonlySet<number>): void {
  if (typeof window === 'undefined') return
  try {
    window.localStorage.setItem(
      CHANNEL_ERRORS_COLLAPSED_STORAGE_KEY,
      JSON.stringify([...ids])
    )
  } catch {
    // Collapse state is a convenience; storage may be blocked or full.
  }
}
