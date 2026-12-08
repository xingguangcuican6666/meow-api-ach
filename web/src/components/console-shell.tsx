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
import { useEffect } from 'react'

import { useConsoleMode } from '@/context/console-mode-provider'

/**
 * Page frame shared by both consoles. The classic frame is unchanged; the
 * relay frame mirrors it with the relay-ui 0.3.0 page contract (canvas
 * background, themed text, clipped horizontal overflow) and loads the vendored
 * Web Components so every relay page can use them. Routes stay mounted while
 * the console switches, so open pages, scroll positions and form state survive
 * the round trip.
 */
export function ConsoleShell(props: { children: React.ReactNode }) {
  const { isRelay } = useConsoleMode()

  // The runtime is only needed by the new console, and importing it lazily
  // keeps the classic console free of the extra script.
  useEffect(() => {
    if (!isRelay) return
    let cancelled = false
    void import('@/components/relay-ui/vendor/relay.js').then(() => {
      if (!cancelled) return
    })
    return () => {
      cancelled = true
    }
  }, [isRelay])

  return (
    <div
      data-console={isRelay ? 'relay' : 'classic'}
      className='bg-background text-foreground relative min-h-svh overflow-x-clip'
    >
      {props.children}
    </div>
  )
}
