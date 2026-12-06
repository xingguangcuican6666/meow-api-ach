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

export type MultimodalRoutingRow = {
  model: string
  channelId: number
}

// Rows are the editable view of the stored object map; the JSON tab edits the
// very same string, so both modes share one draft. A model may list several
// channels, and each channel becomes its own row in configured order.
export function parseMultimodalRows(json: string): MultimodalRoutingRow[] {
  let parsed: unknown
  try {
    parsed = JSON.parse(json)
  } catch {
    return []
  }
  if (typeof parsed !== 'object' || parsed === null || Array.isArray(parsed)) {
    return []
  }
  const rows: MultimodalRoutingRow[] = []
  for (const [model, channelIds] of Object.entries(parsed)) {
    if (!Array.isArray(channelIds)) {
      continue
    }
    // A row whose model is still blank is one the user is filling, so it stays
    // visible until the schema refuses the save. A malformed id on a named
    // model is left to the JSON tab and the schema instead of becoming an
    // unusable row here.
    for (const channelId of channelIds) {
      if (
        model.trim() === '' ||
        (typeof channelId === 'number' &&
          Number.isInteger(channelId) &&
          channelId > 0)
      ) {
        rows.push({
          model,
          channelId: typeof channelId === 'number' ? channelId : 0,
        })
      }
    }
  }
  return rows
}

// Consecutive rows that share a model keep their order, so the map holds the
// channels of a model in the priority order the administrator arranged.
export function serializeMultimodalRows(rows: MultimodalRoutingRow[]): string {
  const map: Record<string, number[]> = {}
  for (const row of rows) {
    const model = row.model.trim()
    map[model] ??= []
    map[model].push(row.channelId)
  }
  return JSON.stringify(map, null, 2)
}
