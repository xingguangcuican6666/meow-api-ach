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
import { useRelayUiRuntime } from './runtime'

type RelayUiTableProps = {
  /** Accessible name for the table and its pagination group. */
  label: string
  pageSize?: number
  /** Page-size options offered by the vendored pager, e.g. `10,20,50`. */
  sizes?: string
  searchable?: boolean
  selectable?: boolean
  /** Native table markup: a single `table` with `thead` and `tbody`. */
  children: React.ReactNode
  className?: string
}

/**
 * Host for the vendored `rg-table`. The component owns search, sorting,
 * paging and selection; it counts rows from the `tbody` it is given, so the
 * caller passes native table markup and no row-count attribute. Plain JSX is
 * required inside the table — the vendored component reads the cells through
 * the DOM.
 */
export function RelayUiTable(props: RelayUiTableProps) {
  useRelayUiRuntime()

  return (
    <rg-table
      className={props.className}
      label={props.label}
      page-size={String(props.pageSize ?? 10)}
      sizes={props.sizes}
      searchable={props.searchable}
      selectable={props.selectable}
    >
      {props.children}
    </rg-table>
  )
}
