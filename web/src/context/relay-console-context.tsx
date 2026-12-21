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
import { createContext, useContext, useState } from 'react'

/**
 * Shared state for the relay console frame.
 *
 * The relay console keeps navigation out of the page: the full route tree
 * lives in a single "index" sheet rendered once by the layout, while its
 * triggers sit wherever they are needed (rail, header). A context keeps the
 * triggers and the sheet in sync without adding global state.
 */
type RelayConsoleContextValue = {
  indexOpen: boolean
  setIndexOpen: (open: boolean) => void
}

const RelayConsoleContext = createContext<RelayConsoleContextValue | null>(null)

export function RelayConsoleProvider(props: { children: React.ReactNode }) {
  const [indexOpen, setIndexOpen] = useState(false)

  return (
    <RelayConsoleContext.Provider value={{ indexOpen, setIndexOpen }}>
      {props.children}
    </RelayConsoleContext.Provider>
  )
}

// eslint-disable-next-line react-refresh/only-export-components
export function useRelayConsole(): RelayConsoleContextValue {
  const context = useContext(RelayConsoleContext)
  if (!context) {
    throw new Error('useRelayConsole must be used within a RelayConsoleProvider')
  }
  return context
}
