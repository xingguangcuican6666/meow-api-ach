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
import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useState,
} from 'react'

import { useTheme } from '@/context/theme-provider'
import {
  applyConsoleMode,
  readConsoleMode,
  type ConsoleMode,
  writeConsoleMode,
} from '@/lib/console-mode'

// The console switch has no visible entry point for now. This shortcut keeps
// it reachable so the new console can still be opened, and — because both
// modes register it — classic can always be restored from inside relay mode.
// Ctrl/⌘ + Shift + C is not a browser command; plain C in a field stays typing.
const CONSOLE_MODE_SHORTCUT_KEY = 'c'

type ConsoleModeContextValue = {
  mode: ConsoleMode
  isRelay: boolean
  setMode: (mode: ConsoleMode) => void
  toggleMode: () => void
}

const ConsoleModeContext = createContext<ConsoleModeContextValue>({
  mode: 'classic',
  isRelay: false,
  setMode: () => {},
  toggleMode: () => {},
})

export function ConsoleModeProvider(props: { children: React.ReactNode }) {
  const [mode, _setMode] = useState<ConsoleMode>(readConsoleMode)
  const { resolvedTheme } = useTheme()

  // The relay-ui stylesheet selects its tokens through `data-theme`, while the
  // project switches light/dark with a class. Mirror the resolved theme so both
  // selectors agree; the attribute is only meaningful in relay mode.
  useEffect(() => {
    applyConsoleMode(mode)
    const root = document.documentElement
    root.dataset.ui = mode
    if (mode === 'relay') {
      root.dataset.theme = resolvedTheme
    } else {
      delete root.dataset.theme
    }
  }, [mode, resolvedTheme])

  const setMode = useCallback((next: ConsoleMode) => {
    writeConsoleMode(next)
    _setMode(next)
  }, [])

  const toggleMode = useCallback(() => {
    setMode(readConsoleMode() === 'relay' ? 'classic' : 'relay')
  }, [setMode])

  // Ctrl/⌘ + Shift + C toggles the console. The listener sits on the document
  // capture phase so focused inputs, which usually handle keydown themselves,
  // do not swallow the shortcut.
  useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      if (!(event.ctrlKey || event.metaKey) || !event.shiftKey) return
      if (event.altKey || event.isComposing) return
      if (event.key.toLowerCase() !== CONSOLE_MODE_SHORTCUT_KEY) return
      event.preventDefault()
      toggleMode()
    }
    document.addEventListener('keydown', onKeyDown, true)
    return () => document.removeEventListener('keydown', onKeyDown, true)
  }, [toggleMode])

  const value = useMemo<ConsoleModeContextValue>(
    () => ({ mode, isRelay: mode === 'relay', setMode, toggleMode }),
    [mode, setMode, toggleMode]
  )

  return (
    <ConsoleModeContext.Provider value={value}>
      {props.children}
    </ConsoleModeContext.Provider>
  )
}

// eslint-disable-next-line react-refresh/only-export-components
export function useConsoleMode(): ConsoleModeContextValue {
  return useContext(ConsoleModeContext)
}

// eslint-disable-next-line react-refresh/only-export-components
export function useIsRelayUi(): boolean {
  return useContext(ConsoleModeContext).isRelay
}
